package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// Contacts import is one-shot: the account's contacts read whole, mapped to Contacts' fields, previewed (dry_run),
// then written through Contacts' API (ContactsImporter, Contacts' client), which decides what's new and what matches
// someone it has. Nothing read is kept here: a preview is answered and forgotten, and an import's activity says how
// many, never who.

// ImportedContact is a contact as an import hands it to Contacts.
type ImportedContact struct {
	Name    string
	Email   string
	Phone   string
	Company string
	// Source says where it came from, as the connector names it (google-contacts), and its ID there, so importing
	// again matches rather than doubles.
	Source     string
	ExternalID string
	// Test marks it as test data: from a test provider, never a real person.
	Test bool
}

// ImportResult is what Contacts did with an import.
type ImportResult struct {
	Created int
	Matched int
	Skipped int
}

// ContactsImporter is Contacts' side of an import: its client.
type ContactsImporter interface {
	ImportContacts(ctx context.Context, workspace, user uuid.UUID, contacts []ImportedContact) (ImportResult, error)
}

// maxImport is how many contacts one import reads.
const maxImport = 10000

func (s *Service) registerContacts(api huma.API) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-contact-import", Security: auth.User(scope.ConnectionsWrite),
		Extensions: httpapi.Permission("connectors:manage", httpapi.Tool()),
		Method:     http.MethodPost, Path: connections + "/{connectionId}/contact-imports", Tags: []string{"Connections"},
		Middlewares: httpapi.NoStore(),
		Summary:     "Import contacts",
		Description: "Imports a contacts connection's contacts into the workspace's Contacts, for its owners and " +
			"admins. With `dry_run` true (send it first) nothing is written: the answer is how many it read, how " +
			"many it would import, how many it would skip and why (no name and no address; the same address twice), " +
			"and the first 25 as they'd be imported. Without it, they're written through Contacts, which matches " +
			"people it already has by address rather than adding them twice, and the answer says how many were " +
			"added and matched. Where Contacts isn't available yet, `available` is false and only the preview runs. " +
			"Nothing read is kept beyond the answer; the activity keeps the counts alone.",
	}), s.importContacts)
}

// PreviewContact is a contact as it would be imported.
type PreviewContact struct {
	Name    string `json:"name" doc:"Their name, or empty." example:"Dana Whitfield"`
	Email   string `json:"email" doc:"Their address, or empty." example:"dana@example.com"`
	Phone   string `json:"phone" doc:"Their phone number, or empty." example:"+1 555 0100"`
	Company string `json:"company" doc:"Their company, or empty." example:"Whitfield Rentals"`
}

// ContactImport is an import's result, or its preview's.
type ContactImport struct {
	DryRun     bool `json:"dry_run" doc:"Whether it was a preview: nothing written." example:"true"`
	Test       bool `json:"test" doc:"Whether these are test data, from a test provider: never real people." example:"false"`
	Available  bool `json:"available" doc:"Whether Contacts can take them: false where Contacts isn't available in this workspace yet, and only a preview runs." example:"true"`
	Read       int  `json:"read" doc:"How many contacts the account has." example:"212"`
	Importable int  `json:"importable" doc:"How many would be imported, or were." example:"198"`
	// Skipped are those with nothing to know them by, and duplicates those whose address came already.
	SkippedEmpty      int              `json:"skipped_empty" doc:"How many are skipped for having neither a name nor an address." example:"9"`
	SkippedDuplicates int              `json:"skipped_duplicates" doc:"How many are skipped for an address that came already." example:"5"`
	Created           int              `json:"created" doc:"For an import, how many Contacts added." example:"180"`
	Matched           int              `json:"matched" doc:"For an import, how many matched someone Contacts already had." example:"18"`
	Sample            []PreviewContact `json:"sample" nullable:"false" doc:"For a preview, the first 25 as they'd be imported."`
	Message           string           `json:"message" doc:"The result in a sentence." example:"198 of 212 contacts are ready to import."`
}

type importInput struct {
	ConnectionPath
	Body struct {
		DryRun bool `json:"dry_run" doc:"Preview without writing anything." example:"true"`
	}
}

type importOutput struct {
	Body ContactImport
}

func (s *Service) importContacts(ctx context.Context, in *importInput) (*importOutput, error) {
	m, user, r, err := s.load(ctx, in.ConnectionID.UUID())
	if err != nil {
		return nil, err
	}
	if !manages(ctx) {
		return nil, errManagersOnly
	}
	c, _ := connectorBySlug(r.Connector)
	if !c.Has(CapabilityContacts) {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, c.Name+" doesn't import contacts.")
	}
	started := s.now()
	access, err := s.access(ctx, m.Workspace, r.ID)
	if err == nil {
		var contacts []ImportedContact
		contacts, err = s.readContacts(ctx, c, access)
		if err == nil {
			return s.finishImport(ctx, m.Workspace, user, r, c, contacts, in.Body.DryRun, started)
		}
	}
	s.recordIn(ctx, m.Workspace, r.ID, activity{kind: "import", summary: reasonOf(c, err), by: &user,
		duration: s.now().Sub(started)}, reasonOf(c, err), errors.Is(err, ErrRevoked))
	return nil, httpapi.NewError(http.StatusBadGateway, reasonOf(c, err))
}

func (s *Service) readContacts(ctx context.Context, c Connector, access string) ([]ImportedContact, error) {
	p := s.provider(c)
	var out []ImportedContact
	page := ""
	for {
		list, next, err := p.Contacts(ctx, access, page)
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			out = append(out, ImportedContact{Name: strings.TrimSpace(e.Name), Email: cleanEmail(e.Email),
				Phone: strings.TrimSpace(e.Phone), Company: strings.TrimSpace(e.Company), Source: c.Slug,
				ExternalID: e.ExternalID, Test: c.Provider == providerTest})
		}
		if next == "" || len(out) >= maxImport {
			return out, nil
		}
		page = next
	}
}

// cleanEmail is an address as Contacts takes it, lowercased; or "" for something that isn't one.
func cleanEmail(s string) string {
	a, err := mail.ParseAddress(strings.TrimSpace(s))
	if err != nil {
		return ""
	}
	return strings.ToLower(a.Address)
}

func (s *Service) finishImport(ctx context.Context, workspace, user uuid.UUID, r conn, c Connector,
	all []ImportedContact, dryRun bool, started time.Time) (*importOutput, error) {
	took := s.now().Sub(started)
	out := ContactImport{DryRun: dryRun, Test: c.Provider == providerTest, Available: s.contacts != nil,
		Read: len(all), Sample: []PreviewContact{}}
	seen := map[string]bool{}
	var keep []ImportedContact
	for _, ct := range all {
		switch {
		case ct.Name == "" && ct.Email == "":
			out.SkippedEmpty++
			continue
		case ct.Email != "" && seen[ct.Email]:
			out.SkippedDuplicates++
			continue
		}
		if ct.Email != "" {
			seen[ct.Email] = true
		}
		keep = append(keep, ct)
	}
	out.Importable = len(keep)
	if dryRun || s.contacts == nil {
		out.DryRun = true
		for _, ct := range keep[:min(25, len(keep))] {
			out.Sample = append(out.Sample, PreviewContact{Name: ct.Name, Email: ct.Email, Phone: ct.Phone,
				Company: ct.Company})
		}
		out.Message = fmt.Sprintf("%d of %s ready to import.", out.Importable, plural(out.Read, "contact is",
			"contacts are"))
		if s.contacts == nil {
			out.Message += " Contacts isn't available in this workspace yet, so this is a preview: nothing is " +
				"imported."
		}
		return &importOutput{Body: out}, nil
	}
	res, err := s.contacts.ImportContacts(ctx, workspace, user, keep)
	if err != nil {
		s.recordIn(ctx, workspace, r.ID, activity{kind: "import", by: &user, duration: took,
			summary: "The import didn't finish: Contacts couldn't take it. Nothing was half-imported; try again."},
			"", false)
		return nil, httpapi.NewError(http.StatusBadGateway, "Contacts couldn't take the import just now: try again.")
	}
	out.Created, out.Matched = res.Created, res.Matched
	out.Message = fmt.Sprintf("Imported %s: %d new, %d matched people already in Contacts.",
		plural(res.Created+res.Matched, "contact", "contacts"), res.Created, res.Matched)
	err = s.inTenant(ctx, workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotencyClaim(ctx, tx); err != nil {
			return err
		}
		if err := s.record(ctx, q, r.ID, activity{kind: "import", ok: true, summary: out.Message, by: &user, duration: took}, "",
			false); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, workspace, securitylog.Event{Action: securitylog.ContactsImported,
			User: user, Subjects: map[string]uuid.UUID{"connection_id": r.ID}})
	})
	if err != nil {
		return nil, err
	}
	return &importOutput{Body: out}, nil
}
