package tenants

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A workspace's verified domains (docs/engineering/workspaces.md#verified-domains): an owner adds a domain, publishes
// the TXT record it's given, and verifies it, which looks the record up in DNS. A domain is verified by one workspace
// at a time (tenants.claimed_domains). A verified domain lets the workspace invite addresses at it without the 5-a-day
// limit on an address, and is what single sign-on will be required of.

// Resolver looks up the TXT records at a name: DNS in production (a *net.Resolver), a fake in tests.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// WithResolver returns the service looking domains' records up with r. Without it, it asks DNS, as the host resolves.
func (s *Service) WithResolver(r Resolver) *Service {
	s.resolver = r
	return s
}

const (
	// ChallengePrefix is the label the TXT record that proves a domain is published under: _harbinger-challenge.<domain>.
	ChallengePrefix = "_harbinger-challenge."
	// maxDomains is how many domains a workspace may have, verified or not.
	maxDomains = 100
	// lookupTimeout bounds a verification's DNS lookup: a slow or unanswering name server is an answer, not a hang.
	lookupTimeout = 5 * time.Second
)

func (s *Service) registerDomains(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-domains", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/domains", Tags: tags,
		Summary: "List a workspace's domains",
		Description: "The domains the workspace has added, verified or not, by name, for its owners and admins: each " +
			"with the TXT record that proves it. A page at a time: `limit` of them (25 unless it says, 100 at most), " +
			"and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listDomains)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-domain", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/domains", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a domain",
		Description: "Adds a domain to the workspace, unverified, for its owners: publish the TXT record in the " +
			"answer (`record`) at the domain's DNS, then verify it. A domain is written as DNS has it, lowercase " +
			"ASCII, an internationalized one in its xn-- form. Any number of workspaces may add a domain, each with " +
			"its own record; one at a time may verify it. A workspace has up to 100. Send an `Idempotency-Key` to " +
			"retry safely.",
	}), s.createDomain)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-domain-verification", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/domains/{domainId}/verifications", Tags: tags,
		DefaultStatus: http.StatusOK,
		Summary:       "Verify a domain",
		Description: "Looks the domain's TXT record up in DNS, for its owners: found, the domain is verified, and " +
			"answered with `verified_at` set. Not found is 422, saying so: DNS can take a while to show a new record, " +
			"so try again later. DNS that doesn't answer is 503. A domain another workspace has verified is 409, " +
			"once this workspace's record is found: it's verified by one at a time. A verified domain answers as it " +
			"is. Send an `Idempotency-Key` to retry safely.",
	}), s.verifyDomain)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-domain", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/domains/{domainId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a domain",
		Description: "Removes a domain from the workspace, for its owners. Verified, it's no longer, and another " +
			"workspace may verify it. Its TXT record may be taken down.",
	}, s.deleteDomain)
}

// Domain is one of a workspace's domains, as the API shows it.
type Domain struct {
	ID         string     `json:"id" format:"uuid" doc:"The domain's ID, a UUIDv7." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	Domain     string     `json:"domain" doc:"The domain, lowercase ASCII." example:"example.com"`
	VerifiedAt *time.Time `json:"verified_at" nullable:"true" doc:"When its record was found, in UTC; null until it is." example:"2026-12-08T09:30:00Z"`
	Record     DNSRecord  `json:"record" doc:"The DNS record that proves it: keep it published."`
	CreatedAt  time.Time  `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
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
		Domain string `json:"domain" minLength:"4" maxLength:"253" doc:"The domain: lowercase ASCII, an internationalized one in its xn-- form. Case and a trailing dot don't matter." example:"example.com"`
	}
}

// DomainPath is the path of an operation on one of a workspace's domains.
type DomainPath struct {
	httpapi.InWorkspace
	DomainID string `path:"domainId" format:"uuid" doc:"The domain's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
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

// normalDomain is a domain as it's kept: trimmed, lowercase, without a trailing dot; or ok false if it isn't one.
func normalDomain(raw string) (string, bool) {
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if len(d) < 4 || len(d) > 253 || !domainName.MatchString(d) {
		return "", false
	}
	return d, true
}

func toDomain(r store.TenantsDomain) Domain {
	d := Domain{ID: r.ID.String(), Domain: r.Domain, CreatedAt: r.CreatedAt.UTC(),
		Record: DNSRecord{Type: "TXT", Name: ChallengePrefix + r.Domain, Value: r.Token}}
	if r.VerifiedAt.Valid {
		at := r.VerifiedAt.Time.UTC()
		d.VerifiedAt = &at
	}
	return d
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
	domain, ok := normalDomain(in.Body.Domain)
	if !ok {
		return nil, invalid("body.domain", "isn't a domain: write it as DNS has it, such as example.com")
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
	return &domainOutput{Location: "/workspaces/" + m.Workspace.String() + "/domains/" + row.ID.String(),
		Body: toDomain(row)}, nil
}

// randomBytes is 20 bytes from the system's secure source: 160 bits, the token a domain's record holds.
func randomBytes() []byte {
	b := make([]byte, 20)
	_, _ = rand.Read(b) // crypto/rand never fails: it crashes the program instead
	return b
}

func (s *Service) verifyDomain(ctx context.Context, in *DomainPath) (*domainOutput, error) {
	user, m, err := domainsCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.DomainID)
	if err != nil {
		return nil, errNoDomain
	}
	// The domain as it stands, outside any transaction: the lookup below may take seconds, and holds nothing open.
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
		if err := s.lookUp(ctx, row); err != nil {
			return nil, err
		}
	}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if row, err = q.Domain(ctx, id); err != nil {
			return err // removed meanwhile
		}
		if row.VerifiedAt.Valid {
			return nil // verified already, perhaps meanwhile: answered as it is
		}
		if row, err = q.VerifyDomain(ctx, id); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.DomainVerified, User: user,
			Subjects: map[string]uuid.UUID{"domain_id": row.ID}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoDomain
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "claimed_domains_pkey" {
		return nil, huma.Error409Conflict("Another workspace has verified " + row.Domain + ": a domain is verified " +
			"by one workspace at a time, so it has to be removed there before this one can verify it.")
	}
	if err != nil {
		return nil, err
	}
	return &domainOutput{Body: toDomain(row)}, nil
}

// lookUp finds the domain's record in DNS, holding its token, within lookupTimeout: nil when it's there, 422 when it
// isn't, and 503 when DNS doesn't answer.
func (s *Service) lookUp(ctx context.Context, d store.TenantsDomain) error {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	resolver := s.resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	values, err := resolver.LookupTXT(ctx, ChallengePrefix+d.Domain)
	if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
		err, values = nil, nil // no such name, or no TXT at it: not found, below
	}
	if err != nil {
		return huma.Error503ServiceUnavailable("DNS didn't answer for " + d.Domain + " just now. Try again in a " +
			"minute.")
	}
	for _, v := range values {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(v)), []byte(d.Token)) == 1 {
			return nil
		}
	}
	return huma.Error422UnprocessableEntity("The record isn't there yet: publish a TXT record named " +
		ChallengePrefix + d.Domain + " with the value given, then try again. DNS can take a while to show a new " +
		"record.")
}

func (s *Service) deleteDomain(ctx context.Context, in *DomainPath) (*struct{}, error) {
	user, m, err := domainsCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.DomainID)
	if err != nil {
		return nil, errNoDomain
	}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if n, err := q.DeleteDomain(ctx, id); err != nil {
			return err
		} else if n == 0 {
			return errNoDomain
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.DomainRemoved, User: user,
			Subjects: map[string]uuid.UUID{"domain_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// atVerifiedDomain reports whether the workspace has verified the domain address is at: exactly that domain, not one
// it's under.
func (s *Service) atVerifiedDomain(ctx context.Context, workspace uuid.UUID, address string) (bool, error) {
	_, after, found := strings.CutLast(address, "@")
	if !found {
		return false, nil
	}
	domain, ok := normalDomain(after)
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
