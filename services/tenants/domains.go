package tenants

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/net/idna"

	"github.com/flagon-io/harbinger/internal/auth"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A workspace's verified domains (docs/engineering/single-sign-on.md#verified-domains): an owner adds a domain,
// publishes the TXT record it's given, and verifies it, which looks the record up in DNS. A verified domain covers its
// subtree, and is claimed from every other workspace: no other may verify it, a domain under it or one above it
// (tenants.claimed_domains, by its trigger). It's checked again every day (domainchecks.go), and one whose record
// is gone stops being verified. Addresses at it, or under it, are invited without the 5-a-day limit on an address,
// and single sign-on is for them.

const (
	// ChallengePrefix is the label the TXT record that proves a domain is published under: _harbinger-challenge.<domain>.
	ChallengePrefix = "_harbinger-challenge."
	// maxDomains is how many domains a workspace may have, verified or not.
	maxDomains = 100
)

func (s *Service) registerDomains(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-domains", Extensions: httpapi.Permission("domains:see"), Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/domains", Tags: tags,
		Summary: "List a workspace's domains",
		Description: "The domains the workspace has added, verified or not, by name, for its owners and admins: each " +
			"with the TXT record that proves it, and, for a verified domain whose record checks no longer find, since " +
			"when (`failing_since`). A page at a time: `limit` of them (25 unless it says, 100 at most), and, when " +
			"there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listDomains)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-domain", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/domains", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a domain",
		Description: "Adds a domain to the workspace, unverified, for its owners: publish the TXT record in the " +
			"answer (`record`) at the domain's DNS, then verify it. Write it as people do, an internationalized one " +
			"in Unicode or in its xn-- form: it's kept as DNS has it (`domain`), and shown as people write it " +
			"(`unicode`). Any number of workspaces may add a domain, each with its own record; one at a time may " +
			"verify it. A workspace has up to 100. Send an `Idempotency-Key` to retry safely.",
	}), s.createDomain)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-domain-verification", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/domains/{domainId}/verifications", Tags: tags,
		DefaultStatus: http.StatusOK,
		Summary:       "Verify a domain",
		Description: "Looks the domain's TXT record up in DNS, for its owners: found, the domain is verified, with " +
			"every domain under it, and answered with `verified_at` set; it's checked again every day from then on. " +
			"Not found is 422, saying so: DNS can take a while to show a new record, so try again later. DNS that " +
			"doesn't answer is 503. Another workspace's verified domain that is this one, is under it or is above it " +
			"has its own record looked up at once: gone, it stops being that workspace's and this one is verified; " +
			"still there, 409, since a domain is verified by one workspace at a time. Only once this workspace's own " +
			"record is found is any of that said. A verified domain answers as it is. Send an `Idempotency-Key` to " +
			"retry safely.",
	}), s.verifyDomain)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-domain", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/domains/{domainId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a domain",
		Description: "Removes a domain from the workspace, for its owners. Verified, it's no longer, and another " +
			"workspace may verify it. Its TXT record may be taken down.",
	}, s.deleteDomain)
}

// Domain is one of a workspace's domains, as the API shows it.
type Domain struct {
	ID           typeid.DomainID `json:"id" doc:"The domain's ID."`
	Domain       string          `json:"domain" doc:"The domain as DNS has it: lowercase ASCII, an internationalized one in its xn-- form." example:"xn--bcher-kva.example"`
	Unicode      string          `json:"unicode" doc:"The domain as people write it: an internationalized one in Unicode." example:"bücher.example"`
	VerifiedAt   *time.Time      `json:"verified_at" nullable:"true" doc:"When its record was found, in UTC; null until it is, and once it stops being verified." example:"2026-12-08T09:30:00Z"`
	CheckedAt    *time.Time      `json:"checked_at" nullable:"true" doc:"When its record was last looked for, in UTC." example:"2026-12-09T03:12:00Z"`
	FailingSince *time.Time      `json:"failing_since" nullable:"true" doc:"Verified, but its record not found by every check since then, in UTC: it stops being verified 72 hours after, if it's still gone. Null while checks find it." example:"2026-12-09T03:12:00Z"`
	Record       DNSRecord       `json:"record" doc:"The DNS record that proves it: keep it published."`
	// JoiningEnabled lets people with a verified address at it join the workspace without an invitation.
	JoiningEnabled bool      `json:"joining_enabled" doc:"Whether anyone with a verified address at it, or under it, may join the workspace as a member without an invitation: off until an owner turns it on, and only while it's verified." example:"false"`
	CreatedAt      time.Time `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
}

// DNSRecord is the record a workspace publishes to prove a domain.
type DNSRecord struct {
	Type  string `json:"type" enum:"TXT" doc:"The record's type." example:"TXT"`
	Name  string `json:"name" doc:"Its name: the domain under _harbinger-challenge." example:"_harbinger-challenge.example.com"`
	Value string `json:"value" doc:"Its value: random, and this workspace's alone." example:"7mzq4kqx2n5w3b6c8d9e2f3g4h5j6k7l"`
}

type listDomainsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listDomainsOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Domain `nullable:"false"`
}

type createDomainInput struct {
	httpapi.InWorkspace
	Body struct {
		Domain string `json:"domain" minLength:"3" maxLength:"253" doc:"The domain, as people write it: in Unicode, or its xn-- form. Case and a trailing dot don't matter." example:"example.com"`
	}
}

// DomainPath is the path of an operation on one of a workspace's domains.
type DomainPath struct {
	httpapi.InWorkspace
	DomainID typeid.DomainID `path:"domainId" doc:"The domain's ID."`
}

type domainOutput struct {
	Location string `header:"Location" doc:"The domain's path."`
	Body     Domain
}

var (
	errNoDomain = huma.Error404NotFound("There's no such domain.")
	// domainName is a domain as DNS compares it: lowercase ASCII labels, the last (its top-level domain) not a
	// number, so no IP address passes. tenants.domains checks the same.
	domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// tokens are 20 random bytes in lowercase base32: 32 characters, nothing a TXT record or a person mangles.
	tokens = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)
	// lookupProfile maps a domain as a browser does before looking it up (case, width, Unicode's compatibility
	// forms) and checks each label as IDNA 2008 and its letters-digits-hyphens rule have it.
	lookupProfile = idna.New(idna.MapForLookup(), idna.BidiRule(), idna.ValidateLabels(true), idna.StrictDomainName(true),
		idna.VerifyDNSLength(true), idna.Transitional(false))
)

// domainsCaller is the caller of a domain operation, with their membership: any owner or admin sees the domains
// (they invite people to them), and owners alone change them.
func domainsCaller(ctx context.Context, change bool) (uuid.UUID, auth.Membership, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	switch {
	case !ok || !inWorkspace:
		return user, m, errSignIn
	case change && !can(m.Role, manageDomains):
		return user, m, errForbidden("change its domains")
	case !can(m.Role, seeDomains):
		return user, m, errForbidden("see its domains")
	}
	return user, m, nil
}

// NormalDomain is a domain as it's kept, its A-label form: trimmed, without a trailing dot, mapped and checked as
// IDNA 2008 has it for looking a name up (so Unicode becomes xn--), lowercase; or ok false if it isn't one, of at least
// two labels, its last not a number.
func NormalDomain(raw string) (string, bool) {
	d := strings.TrimSuffix(strings.TrimSpace(raw), ".")
	a, err := lookupProfile.ToASCII(d)
	if err != nil {
		return "", false
	}
	a = strings.ToLower(a)
	if len(a) < 4 || len(a) > 253 || !domainName.MatchString(a) {
		return "", false
	}
	return a, true
}

// unicodeDomain is a kept domain as people write it: its Unicode form, or itself where that can't be had.
func unicodeDomain(d string) string {
	if u, err := idna.Display.ToUnicode(d); err == nil {
		return u
	}
	return d
}

func utc(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	at := t.Time.UTC()
	return &at
}

func toDomain(r store.TenantsDomain) Domain {
	return Domain{ID: typeid.DomainID(r.ID), Domain: r.Domain, Unicode: unicodeDomain(r.Domain), CreatedAt: r.CreatedAt.UTC(),
		VerifiedAt: utc(r.VerifiedAt), CheckedAt: utc(r.CheckedAt), FailingSince: utc(r.FailingSince),
		Record:         DNSRecord{Type: "TXT", Name: ChallengePrefix + r.Domain, Value: r.Token},
		JoiningEnabled: r.JoiningEnabled && r.VerifiedAt.Valid}
}

func (s *Service) listDomains(ctx context.Context, in *listDomainsInput) (*listDomainsOutput, error) {
	_, m, err := domainsCaller(ctx, false)
	if err != nil {
		return nil, err
	}
	params := store.DomainsParams{RowLimit: in.Fetch()}
	var after string
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.TenantsDomain
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Domains(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TenantsDomain) any { return r.Domain })
	if err != nil {
		return nil, err
	}
	out := make([]Domain, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDomain(r))
	}
	return &listDomainsOutput{Link: link, Body: out}, nil
}

func (s *Service) createDomain(ctx context.Context, in *createDomainInput) (*domainOutput, error) {
	user, m, err := domainsCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	domain, ok := NormalDomain(in.Body.Domain)
	if !ok {
		return nil, invalid("body.domain", "isn't a domain: write it as your addresses end, such as example.com")
	}
	token := tokens.EncodeToString(randomBytes())
	var row store.TenantsDomain
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.LockDomains(ctx); err != nil { // its domains are counted, so two adding at once take turns
			return err
		}
		if n, err := q.DomainCount(ctx); err != nil {
			return err
		} else if n >= maxDomains {
			return invalid("body.domain", "is one too many: a workspace has up to 100 domains, so remove one first")
		}
		if row, err = q.CreateDomain(ctx, store.CreateDomainParams{Domain: domain, Token: token}); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.DomainAdded, User: user,
			Subjects: map[string]uuid.UUID{"domain_id": row.ID}})
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "domains_tenant_id_domain_key" {
		return nil, invalid("body.domain", "is added already")
	}
	if err != nil {
		return nil, err
	}
	return &domainOutput{Location: "/workspaces/" + typeid.WorkspaceID(m.Workspace).String() + "/domains/" + typeid.DomainID(row.ID).String(),
		Body: toDomain(row)}, nil
}

// randomBytes is 20 bytes from the system's secure source: 160 bits, the token a domain's record holds.
func randomBytes() []byte {
	b := make([]byte, 20)
	_, _ = rand.Read(b) // crypto/rand never fails: it crashes the program instead
	return b
}

// claimTaken reports whether err is Postgres refusing a claim: the domain itself, or one above or below it, is
// verified by another workspace.
func claimTaken(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (pgErr.ConstraintName == "claimed_domains_pkey" || pgErr.ConstraintName == "claimed_domains_overlap")
}

func (s *Service) verifyDomain(ctx context.Context, in *DomainPath) (*domainOutput, error) {
	user, m, err := domainsCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	id := in.DomainID.UUID()
	// The domain as it stands, outside any transaction: the lookups below may take seconds, and hold nothing open.
	var row store.TenantsDomain
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).Domain(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoDomain
	}
	if err != nil {
		return nil, err
	}
	if !row.VerifiedAt.Valid {
		if found, err := s.recordFound(ctx, row.Domain, row.Token); err != nil {
			return nil, errDNSDown(row.Domain)
		} else if !found {
			return nil, huma.Error422UnprocessableEntity("The record isn't there yet: publish a TXT record named " +
				ChallengePrefix + row.Domain + " with the value given, then try again. DNS can take a while to show " +
				"a new record.")
		}
	}
	// Claimed, or, where another workspace's claim overlaps it, that workspace's record checked at once: gone, the
	// claim is this one's, on a second try.
	for try := 0; ; try++ {
		err = s.claim(ctx, user, m.Workspace, id, &row)
		if !claimTaken(err) {
			break
		}
		if try > 0 {
			return nil, errClaimed(row.Domain)
		}
		freed, err := s.takeOver(ctx, m.Workspace, row.Domain)
		if err != nil {
			return nil, errDNSDown(row.Domain)
		}
		if !freed {
			return nil, errClaimed(row.Domain)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoDomain
	}
	if err != nil {
		return nil, err
	}
	return &domainOutput{Body: toDomain(row)}, nil
}

func errClaimed(domain string) error {
	return huma.Error409Conflict("Another workspace has verified " + unicodeDomain(domain) + ", a domain it's " +
		"under, or one under it, and its record is still published: a domain is verified by one workspace at a " +
		"time, so it has to be removed there before this one can verify it.")
}

func errDNSDown(domain string) error {
	return huma.Error503ServiceUnavailable("DNS didn't answer for " + unicodeDomain(domain) + " just now. Try again " +
		"in a minute.")
}

// claim verifies the domain with this ID in the workspace, and schedules its checks, unless it's verified already:
// row becomes it as it is. A claim another workspace's overlaps is Postgres's refusal (claimTaken).
func (s *Service) claim(ctx context.Context, user, workspace, id uuid.UUID, row *store.TenantsDomain) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		current, err := q.Domain(ctx, id)
		if err != nil {
			return err // removed meanwhile
		}
		*row = current
		if current.VerifiedAt.Valid {
			return nil // verified already, perhaps meanwhile: answered as it is
		}
		verified, err := q.VerifyDomain(ctx, id)
		if err != nil {
			return err
		}
		*row = verified
		if err := scheduleCheck(ctx, tx, workspace, id); err != nil {
			return err
		}
		return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.DomainVerified, User: user,
			Subjects: map[string]uuid.UUID{"domain_id": row.ID}})
	})
}

func (s *Service) deleteDomain(ctx context.Context, in *DomainPath) (*struct{}, error) {
	user, m, err := domainsCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	id := in.DomainID.UUID()
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if n, err := q.DeleteDomain(ctx, id); err != nil {
			return err
		} else if n == 0 {
			return errNoDomain
		}
		if err := queue.Cancel(ctx, tx, domainCheck, id.String()); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.DomainRemoved, User: user,
			Subjects: map[string]uuid.UUID{"domain_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// atVerifiedDomain reports whether address is at a domain the workspace has verified, or one under it.
func (s *Service) atVerifiedDomain(ctx context.Context, workspace uuid.UUID, address string) (bool, error) {
	_, after, found := strings.CutLast(address, "@")
	if !found {
		return false, nil
	}
	domain, ok := NormalDomain(after)
	if !ok {
		return false, nil
	}
	var verified bool
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		verified, err = store.New(tx).DomainVerified(ctx, domain)
		return err
	})
	return verified, err
}
