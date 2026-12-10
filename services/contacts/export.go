package contacts

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/contacts/internal/store"
)

// The service's part of a workspace's export and import (internal/export): its contacts, each with its emails and
// phones, organizations first. An import makes each through the writes the API makes, keeping its ID, so whatever
// names it (a person's organization, a customer, a deal) names it still; a contact the workspace has by that ID is
// brought to the row's fields. A delete is never exported: what's in the trash stays with its workspace.

// Components implements service.Components: its import ledger's tables, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{export.LedgerMigrations(Name)}
}

// ExportedContact is a contact, as the export holds it: as the API shows it, with its emails and phones.
type ExportedContact struct {
	ID             typeid.ContactID  `json:"id"`
	Kind           string            `json:"kind"`
	Name           string            `json:"name"`
	Title          *string           `json:"title"`
	OrganizationID *typeid.ContactID `json:"organization_id"`
	Website        *string           `json:"website"`
	Emails         []ContactEmail    `json:"emails"`
	Phones         []ContactPhone    `json:"phones"`
	OwnerID        *typeid.UserID    `json:"owner_id"`
	CustomFields   map[string]any    `json:"custom_fields"`
	Version        int32             `json:"version"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	CreatedBy      *typeid.UserID    `json:"created_by"`
	UpdatedBy      *typeid.UserID    `json:"updated_by"`
}

// contactKey is where a page of contacts ends: its last's kind and ID.
type contactKey struct {
	Kind string    `json:"k"`
	ID   uuid.UUID `json:"i"`
}

// exportKinds are the service's kinds.
func (s *Service) exportKinds() []export.Kind {
	return []export.Kind{{
		Name: "contacts", Description: "A contact: a person or an organization, with its emails and phones, the " +
			"first of each its primary. Organizations come first.",
		Columns: []string{"id", "kind", "name", "title", "organization_id", "website", "emails", "phones", "owner_id",
			"custom_fields", "version", "created_at", "updated_at", "created_by", "updated_by"},
		Import: export.ImportInfo{Imported: true, Fresh: []string{"custom_fields", "version", "created_at",
			"updated_at", "created_by", "updated_by"}, Note: "Each keeps its ID, so what names it still does. A " +
			"contact the workspace has by the same ID is updated to match. Custom fields come through once the " +
			"workspace defines its own."},
		Read:     s.exportContacts,
		Importer: &export.Importer{Source: export.SourceField("id"), Apply: s.importContact, Revert: s.revertContact},
	}}
}

func (s *Service) exportContacts(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	var after contactKey
	params := store.ExportContactsParams{RowLimit: int32(limit)} //nolint:gosec // a page's size, at most export.MaxPage
	if ok, err := export.After(cursor, &after); err != nil {
		return nil, "", err
	} else if ok {
		params.AfterKind, params.AfterID = &after.Kind, &after.ID
	}
	var out []Contact
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.ExportContacts(ctx, params)
		if err != nil {
			return err
		}
		out, err = s.loadAll(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	rows, next := export.Rows(out, limit, func(c Contact) any { return contactKey{Kind: c.Kind, ID: c.ID.UUID()} })
	for i, r := range rows {
		c := r.(Contact)
		rows[i] = ExportedContact{ID: c.ID, Kind: c.Kind, Name: c.Name, Title: c.Title,
			OrganizationID: c.OrganizationID, Website: c.Website, Emails: c.Emails, Phones: c.Phones, OwnerID: c.OwnerID,
			CustomFields: c.CustomFields, Version: c.Version, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
			CreatedBy: c.CreatedBy, UpdatedBy: c.UpdatedBy}
	}
	return rows, next, nil
}

// importedContact is a contact, as an import takes it and as its undo puts it back.
type importedContact struct {
	ID             typeid.ContactID  `json:"id"`
	Kind           string            `json:"kind"`
	Name           string            `json:"name"`
	Title          *string           `json:"title"`
	OrganizationID *typeid.ContactID `json:"organization_id"`
	Website        *string           `json:"website"`
	Emails         []ContactEmail    `json:"emails"`
	Phones         []ContactPhone    `json:"phones"`
	OwnerID        *typeid.UserID    `json:"owner_id"`
}

// check is c as the API keeps it, or the 422 the API answers it with.
func (c importedContact) check() (importedContact, error) {
	var details []error
	c.Name = strings.TrimSpace(c.Name)
	c.Title, c.Website = trimmed(c.Title), trimmed(c.Website)
	if c.Kind != contactsclient.KindPerson && c.Kind != contactsclient.KindOrganization {
		details = append(details, detail("body.kind", "must be person or organization"))
	}
	if c.Name == "" || utf8.RuneCountInString(c.Name) > MaxName {
		details = append(details, detail("body.name", "must be 1 to 200 characters"))
	}
	if c.Title != nil && utf8.RuneCountInString(*c.Title) > MaxName {
		details = append(details, detail("body.title", "must be at most 200 characters"))
	}
	if c.Website != nil && len(*c.Website) > MaxWebsite {
		details = append(details, detail("body.website", "must be at most 2048 characters"))
	}
	if len(c.Emails) > MaxEmails || len(c.Phones) > MaxPhones {
		details = append(details, detail("body.emails", "may list 20 emails and 20 phones at most"))
	}
	for i, e := range c.Emails {
		if e.Label != nil && utf8.RuneCountInString(*e.Label) > MaxLabel {
			details = append(details, detail("body.emails["+strconv.Itoa(i)+"].label", "must be at most 40 characters"))
		}
	}
	for i, p := range c.Phones {
		if p.Label != nil && utf8.RuneCountInString(*p.Label) > MaxLabel {
			details = append(details, detail("body.phones["+strconv.Itoa(i)+"].label", "must be at most 40 characters"))
		}
	}
	if len(details) > 0 {
		return c, httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.", details...)
	}
	var err error
	c.Emails, c.Phones, err = normalize(c.Kind, c.Title, c.Website, c.Emails, c.Phones)
	return c, err
}

func (s *Service) importContact(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedContact
	if err := json.Unmarshal(row.Data, &in); err != nil || in.ID.IsZero() {
		return export.Refused("It isn't a contact's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	in, err := in.check()
	if err != nil {
		return export.RefusedFor(err)
	}
	q := store.New(tx)
	// Its organization is one this import makes, or one the workspace has.
	if in.OrganizationID != nil {
		target, known, err := row.Resolve("contacts", in.OrganizationID.String())
		if err != nil {
			return export.Result{}, err
		}
		if known {
			if in.OrganizationID, err = parseContact(target); err != nil {
				return export.Result{}, err
			}
		}
		if !known || !row.DryRun {
			if err := checkOrganization(ctx, q, in.Kind, in.ID.UUID(), in.OrganizationID); err != nil {
				return export.RefusedFor(err)
			}
		}
	}
	// The contact it became before, or the one by its ID; a new ID when that's in the trash, or isn't a UUIDv7's.
	id := in.ID.UUID()
	if row.Target != "" {
		t, err := parseContact(row.Target)
		if err != nil {
			return export.Result{}, err
		}
		id = t.UUID()
	}
	have, err := q.GetContact(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if !typeid.IsV7(id) {
			id = uuid.NewV7()
		}
	case err != nil:
		return export.Result{}, err
	case have.DeletedAt.Valid:
		id = uuid.NewV7()
	default:
		return s.updateImported(ctx, q, row, have, in)
	}
	in.ID = typeid.ContactID(id)
	res := export.Result{Outcome: export.Create, Target: in.ID.String()}
	if row.DryRun {
		return res, nil
	}
	digest, err := httpapi.CreateDigest(contactBody{ID: &in.ID, Kind: in.Kind, Name: in.Name, Title: in.Title,
		OrganizationID: in.OrganizationID, Website: in.Website, Emails: in.Emails, Phones: in.Phones,
		OwnerID: in.OwnerID})
	if err != nil {
		return export.Result{}, err
	}
	if _, err := q.CreateContact(ctx, store.CreateContactParams{ID: id, Kind: in.Kind, Name: in.Name, Title: in.Title,
		OrganizationID: uuidOf(in.OrganizationID), Website: in.Website, OwnerID: userOf(in.OwnerID),
		CreateDigest: digest, CreatedBy: &row.Actor}); err != nil {
		return export.Result{}, err
	}
	return res, saveChannels(ctx, q, id, in.Emails, in.Phones)
}

// updateImported brings the workspace's contact, have, to the row's fields, in: or, in a dry run, says what it would
// change.
func (s *Service) updateImported(ctx context.Context, q *store.Queries, row export.Row, have store.ContactsContact,
	in importedContact) (export.Result, error) {
	loaded, err := s.load(ctx, q, have)
	if err != nil {
		return export.Result{}, err
	}
	before := importedContact{ID: loaded.ID, Kind: loaded.Kind, Name: loaded.Name, Title: loaded.Title,
		OrganizationID: loaded.OrganizationID, Website: loaded.Website, Emails: loaded.Emails, Phones: loaded.Phones,
		OwnerID: loaded.OwnerID}
	target := loaded.ID.String()
	if before.Kind != in.Kind {
		return export.Refused("Its kind, " + in.Kind + ", isn't that of the workspace's contact with its ID, " +
			before.Kind + ": a contact's kind never changes."), nil
	}
	diff := export.Diffs{}
	diff.Add("name", before.Name, in.Name)
	diff.Add("title", before.Title, in.Title)
	diff.Add("organization_id", before.OrganizationID, in.OrganizationID)
	diff.Add("website", before.Website, in.Website)
	diff.Add("emails", before.Emails, in.Emails)
	diff.Add("phones", before.Phones, in.Phones)
	diff.Add("owner_id", before.OwnerID, in.OwnerID)
	if len(diff) == 0 {
		return export.Result{Outcome: export.Unchanged, Target: target}, nil
	}
	res := export.Result{Outcome: export.Update, Target: target, Diff: diff, Before: export.Value(before)}
	if row.DryRun {
		return res, nil
	}
	return res, putContact(ctx, q, have.ID, in, row.Actor)
}

// putContact makes the contact of id what c is, as actor: what an import's update and its undo write.
func putContact(ctx context.Context, q *store.Queries, id uuid.UUID, c importedContact, actor uuid.UUID) error {
	if _, err := q.SaveContact(ctx, store.SaveContactParams{ID: id, Name: c.Name, Title: c.Title,
		OrganizationID: uuidOf(c.OrganizationID), Website: c.Website, OwnerID: userOf(c.OwnerID),
		UpdatedBy: &actor}); err != nil {
		return err
	}
	if err := q.ClearEmails(ctx, id); err != nil {
		return err
	}
	if err := q.ClearPhones(ctx, id); err != nil {
		return err
	}
	return saveChannels(ctx, q, id, c.Emails, c.Phones)
}

func (s *Service) revertContact(ctx context.Context, tx pgx.Tx, c export.Change) error {
	id, err := parseContact(c.Target)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		_, err := q.TrashContact(ctx, store.TrashContactParams{ID: id.UUID(), UpdatedBy: &c.Actor})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // in the trash already
		}
		return err
	}
	var before importedContact
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	err = putContact(ctx, q, id.UUID(), before, c.Actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted since: nothing to put back
	}
	return err
}

// parseContact is a contact's ID, as a row's target names it.
func parseContact(s string) (*typeid.ContactID, error) {
	id, err := typeid.Parse[typeid.ContactID](s)
	if err != nil {
		return nil, err
	}
	return &id, nil
}
