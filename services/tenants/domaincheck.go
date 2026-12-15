package tenants

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Checking a verified domain now (docs/engineering/architecture.md#every-connection-can-be-tested): its record looked
// for at once, as the daily check looks, and the result explained. Found ends any failing, as a check finding it does;
// not found counts nothing, so checking often never hurries a domain's unverifying: the daily checks alone do that.

// domainChecksByDomain limits checking one domain now.
var domainChecksByDomain = limit{name: "domain-checks-by-domain", limit: 10, window: time.Hour,
	refused: "This domain has been checked as often as it may for now."}

func (s *Service) registerDomainChecks(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-domain-check", Extensions: httpapi.Permission("domains:see"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/domains/{domainId}/checks", Tags: tags,
		DefaultStatus: http.StatusOK,
		Summary:       "Check a verified domain now",
		Description: "Looks a verified domain's TXT record up in DNS at once, as its daily check does, for the " +
			"workspace's owners and admins, and says what it found: `found`, which ends any failing of its checks; " +
			"`missing`, with how many other TXT records are at its name (never their values), which counts no " +
			"failure, the daily checks alone doing that; or `dns_unavailable`, DNS not answering. The domain, as it " +
			"stands after, is in `domain`. A domain not yet verified is 422: verify it instead. Ten an hour for each " +
			"domain (429 past that).",
	}, s.checkDomainNow)
}

// DomainCheck is a check of a domain's record, made now, explained.
type DomainCheck struct {
	Result    string    `json:"result" enum:"found,missing,dns_unavailable" doc:"What it found: the record (found), not the record (missing), or no answer from DNS (dns_unavailable)." example:"found"`
	CheckedAt time.Time `json:"checked_at" doc:"When it looked, in UTC." example:"2026-12-09T03:12:00Z"`
	// Records counts the TXT records at the name: enough to tell a record missing from one mistyped.
	Records int    `json:"records" doc:"How many TXT records are at the record's name, this workspace's included: never their values." example:"1"`
	Message string `json:"message" doc:"What it found, in words." example:"The record is published: the domain stays verified."`
	Fix     string `json:"fix,omitempty" required:"false" doc:"For a record missing, or DNS not answering, what to do." example:"Try again in a minute. If it keeps not answering, check the domain's name servers."`
	Domain  Domain `json:"domain" doc:"The domain, as it stands after the check."`
}

type domainCheckOutput struct {
	Body DomainCheck
}

func (s *Service) checkDomainNow(ctx context.Context, in *DomainPath) (*domainCheckOutput, error) {
	_, m, err := domainsCaller(ctx, false)
	if err != nil {
		return nil, err
	}
	id := in.DomainID.UUID()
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
		return nil, huma.Error422UnprocessableEntity("This domain isn't verified yet: verify it, which looks its " +
			"record up.")
	}
	if err := s.charge(ctx, domainChecksByDomain, id.String()); err != nil {
		return nil, err
	}
	name := ChallengePrefix + unicodeDomain(row.Domain)
	found, records, answered := s.lookUpAnswered(ctx, row.Domain, row.Token)
	out := &domainCheckOutput{Body: DomainCheck{CheckedAt: time.Now().UTC(), Records: records}}
	if !answered {
		out.Body.Result = "dns_unavailable"
		out.Body.Message = "DNS didn't answer for " + name + " just now: nothing is counted either way."
		out.Body.Fix = "Try again in a minute. If it keeps not answering, check the domain's name servers."
		out.Body.Domain = toDomain(row)
		return out, nil
	}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if found {
			row, err = q.DomainFound(ctx, id)
		} else {
			row, err = q.DomainChecked(ctx, id)
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoDomain
	}
	if err != nil {
		return nil, err
	}
	out.Body.Domain = toDomain(row)
	switch {
	case found:
		out.Body.Result = "found"
		out.Body.Message = "The record is published at " + name + ": the domain stays verified, and any failing " +
			"of its checks is over."
	case records == 0:
		out.Body.Result = "missing"
		out.Body.Message = "There's no TXT record at " + name + "."
	default:
		out.Body.Result = "missing"
		n := strconv.Itoa(records) + " TXT records are"
		if records == 1 {
			n = "1 TXT record is"
		}
		out.Body.Message = n + " at " + name + ", none with this workspace's value."
	}
	if !found {
		out.Body.Fix = "Publish a TXT record named " + name + " with the value shown, and keep it published: if " +
			"the daily checks don't find it for 72 hours, the domain stops being verified."
	}
	return out, nil
}

// lookUpAnswered is lookUpRecord, with DNS not answering an answer of its own (answered false), not an error: it's
// what the check found.
func (s *Service) lookUpAnswered(ctx context.Context, domain, token string) (found bool, records int, answered bool) {
	found, records, err := s.lookUpRecord(ctx, domain, token)
	return found, records, err == nil
}
