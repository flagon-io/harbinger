package tenants

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Looking domains' records up, and checking verified domains again (docs/engineering/single-sign-on.md#checking-again):
// each verified domain's record is looked for every day, at the domain's own time of day (a job in the service's own
// queue, internal/jobs). A check that doesn't find it counts a failure, emails the owners the first time, and checks
// again every 6 hours; once it's been gone for 72 hours and 4 checks or more, the domain stops being verified. A check
// DNS doesn't answer counts nothing: it's retried.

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
	// domainCheck is the job kind checking a verified domain's record again.
	domainCheck = "tenants.domain_check"
	// checkEvery is how often a verified domain's record is looked for.
	checkEvery = 24 * time.Hour
	// checkFailingEvery is how soon it's looked for again once a check hasn't found it.
	checkFailingEvery = 6 * time.Hour
	// failingFor and failedChecks are how long, and over how many checks in a row, a record must be gone before its
	// domain stops being verified: both, so neither a burst of checks nor a long gap between two unverifies it.
	failingFor   = 72 * time.Hour
	failedChecks = 4
	// lookupTimeout bounds one DNS lookup: a slow or unanswering name server is an answer, not a hang.
	lookupTimeout = 5 * time.Second
)

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// Components implements service.Components: its job queue's, its outbox's, its import ledger's and its event log's
// tables, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), outbox.Migrations(Name), export.LedgerMigrations(Name),
		events.Migrations(Name)}
}

// Background implements service.Background: its job runner, paced to its database, checking verified domains again,
// re-sealing single sign-on's client secrets (reseal.go), removing each workspace's security log past its time
// (retention.go) and lapsing complimentary grants at their ends (complimentary.go); and its outbox's sweep.
func (s *Service) Background(ctx context.Context) error {
	r := jobs.NewRunner(queue, s.pool, jobs.NewPacer(s.pool), slog.Default())
	r.Register(jobs.Kind{Name: domainCheck, Handler: s.checkDomain, Concurrency: 8, Lease: time.Minute,
		Backoff: time.Minute, MaxBackoff: time.Hour},
		jobs.Kind{Name: resealKind, Handler: s.resealJob, Lease: time.Minute},
		jobs.Kind{Name: retentionKind, Handler: s.retentionJob, Concurrency: 2, Lease: time.Minute},
		jobs.Kind{Name: lapseKind, Handler: s.lapse, Lease: time.Minute})
	var wg sync.WaitGroup
	var sweepErr, relayErr error
	wg.Go(func() { sweepErr = s.box.Run(ctx) })
	wg.Go(func() { relayErr = s.events.Run(ctx) })
	err := r.Run(ctx)
	wg.Wait()
	return errors.Join(err, sweepErr, relayErr)
}

// domainJob is a check's payload: IDs alone.
type domainJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Domain    uuid.UUID `json:"domain_id"`
}

// checkAttempts is how many times a check DNS doesn't answer is tried, backing off from a minute to an hour, before
// it waits for its next turn.
const checkAttempts = 8

// scheduleCheck starts checking a verified domain every day, in tx: the transaction that verifies it.
func scheduleCheck(ctx context.Context, tx pgx.Tx, workspace, domain uuid.UUID) error {
	return queue.Schedule(ctx, tx, domainCheck, domain.String(), domainJob{Workspace: workspace, Domain: domain},
		checkEvery, jobs.MaxAttempts(checkAttempts))
}

// recordFound looks the domain's record up, within lookupTimeout: whether its TXT records hold the token. An error
// is DNS not answering, which says nothing either way.
func (s *Service) recordFound(ctx context.Context, domain, token string) (bool, error) {
	found, _, err := s.lookUpRecord(ctx, domain, token)
	return found, err
}

// lookUpRecord is recordFound, saying too how many TXT records are at the record's name: the value of none is kept.
func (s *Service) lookUpRecord(ctx context.Context, domain, token string) (found bool, records int, err error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	var resolver Resolver = net.DefaultResolver
	if s.resolver != nil {
		resolver = s.resolver
	}
	values, err := resolver.LookupTXT(ctx, ChallengePrefix+domain)
	if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
		return false, 0, nil // no such name, or no TXT at it
	}
	if err != nil {
		return false, 0, err
	}
	for _, v := range values {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(v)), []byte(token)) == 1 {
			found = true
		}
	}
	return found, len(values), nil
}

// checkDomain is a verified domain's check: found, any failing is over; not found, a failure is counted, and past
// the grace the domain stops being verified; DNS not answering is an error, retried by the runner.
func (s *Service) checkDomain(ctx context.Context, j jobs.Job) error {
	var p domainJob
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	var row store.TenantsDomain
	err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).Domain(ctx, p.Domain)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return jobs.ErrStop // removed, or its workspace deleted
	}
	if err != nil {
		return err
	}
	if !row.VerifiedAt.Valid {
		return jobs.ErrStop
	}
	found, err := s.recordFound(ctx, row.Domain, row.Token)
	if err != nil {
		return err
	}
	if found {
		return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
			_, err := store.New(tx).DomainFound(ctx, p.Domain)
			return err
		})
	}
	var unverified, first bool
	err = database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if row, err = q.DomainMissing(ctx, p.Domain); err != nil {
			return err
		}
		first = row.FailedChecks == 1
		if row.FailedChecks >= failedChecks && time.Since(row.FailingSince.Time) >= failingFor {
			unverified = true
			if _, err := q.UnverifyDomain(ctx, p.Domain); err != nil {
				return err
			}
			return record(ctx, tx, p.Workspace, securitylog.Event{Action: securitylog.DomainUnverified,
				Subjects: map[string]uuid.UUID{"domain_id": p.Domain}})
		}
		if first {
			return record(ctx, tx, p.Workspace, securitylog.Event{Action: securitylog.DomainCheckFailed,
				Subjects: map[string]uuid.UUID{"domain_id": p.Domain}})
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return jobs.ErrStop
	}
	if err != nil {
		return err
	}
	switch {
	case unverified:
		s.tellOwners(ctx, p.Workspace, row.Domain, time.Time{})
		return jobs.ErrStop
	case first:
		s.tellOwners(ctx, p.Workspace, row.Domain, row.FailingSince.Time.Add(failingFor))
	}
	return jobs.Again(checkFailingEvery)
}

// takeOver checks at once the records of other workspaces' verified domains overlapping one the workspace has just
// proven it controls: if every one is gone, each stops being verified, and it returns true, so the prover may claim
// it. Any still there, false. An error is DNS not answering for one of them, which frees nothing.
func (s *Service) takeOver(ctx context.Context, prover uuid.UUID, domain string) (bool, error) {
	var holders []store.OverlappingClaimsRow
	err := database.InTenant(ctx, s.pool, prover, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if err := q.SetProvenDomain(ctx, domain); err != nil {
			return err
		}
		holders, err = q.OverlappingClaims(ctx, domain)
		return err
	})
	if err != nil {
		return false, err
	}
	for _, h := range holders {
		if found, err := s.recordFound(ctx, h.Domain, h.Token); err != nil || found {
			return false, err
		}
	}
	for _, h := range holders {
		var gone bool
		err := database.InTenant(ctx, s.pool, h.TenantID, func(tx pgx.Tx) error {
			q := store.New(tx)
			if _, err := q.UnverifyDomain(ctx, h.ID); errors.Is(err, pgx.ErrNoRows) {
				return nil // unverified meanwhile
			} else if err != nil {
				return err
			}
			gone = true
			if err := queue.Cancel(ctx, tx, domainCheck, h.ID.String()); err != nil {
				return err
			}
			return record(ctx, tx, h.TenantID, securitylog.Event{Action: securitylog.DomainUnverified,
				Subjects: map[string]uuid.UUID{"domain_id": h.ID}})
		})
		if err != nil {
			return false, err
		}
		if gone {
			s.tellOwners(ctx, h.TenantID, h.Domain, time.Time{})
		}
	}
	return true, nil
}

// tellOwners emails the workspace's owners about its domain: that its record wasn't found and it stops being
// verified at until, or, with until zero, that it no longer is. Security mail, sent through identity (POST
// /messages), which alone knows the owners' addresses: a verified domain decides who may join the workspace and sign
// in to it, so word of losing one always goes, to each owner's primary address, whatever they've set. A failure is
// logged: the change stands.
func (s *Service) tellOwners(ctx context.Context, workspace uuid.UUID, domain string, until time.Time) {
	if !s.hasLayout || s.people == nil {
		slog.WarnContext(ctx, "no mail to tell a workspace's owners about its domain with")
		return
	}
	var w store.TenantsWorkspace
	var owners []uuid.UUID
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if w, err = q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		owners, err = q.Owners(ctx)
		return err
	})
	if err == nil {
		m := domainMessage(s.layout, DomainEmail{Workspace: w.Name, Slug: w.Slug, Domain: unicodeDomain(domain),
			Until: until})
		about := typeid.WorkspaceID(workspace)
		for _, o := range owners {
			err = errors.Join(err, s.people.Tell(ctx, client.Message{User: typeid.UserID(o),
				Category: client.CategorySecurity, Workspace: &about, Subject: m.Subject, Text: m.Text, HTML: m.HTML}))
		}
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling a workspace's owners about its domain", "error", err.Error())
	}
}

// DomainEmail is what an email about a verified domain says: plain values, so a preview builds it from sample data.
// Identity fills its To.
type DomainEmail struct {
	Workspace, Slug, Domain string
	// Until is when the domain stops being verified if its record is still gone; zero, it has.
	Until time.Time
}

// domainMessage is the email to a workspace's owners about a verified domain whose record checks no longer find:
// that it will stop being verified, or that it has.
func domainMessage(l mail.Layout, e DomainEmail) mail.Message {
	button := mail.Button("See your domains", "/"+e.Slug+"/settings/domains")
	reason := "You got this email because you're an owner of " + e.Workspace + " on Harbinger."
	if e.Until.IsZero() {
		return l.Compose("", e.Domain+" is no longer verified for "+e.Workspace, mail.Email{
			Preheader: "Its DNS record is gone.",
			Blocks: []mail.Block{
				mail.Heading(e.Domain + " is no longer verified"),
				mail.Paragraph("The TXT record that proves " + e.Workspace + " owns " + e.Domain + " is gone from its " +
					"DNS, so it's no longer one of the workspace's verified domains, and another workspace may verify it."),
				button,
				mail.Paragraph("To verify it again, publish its record and verify it from your domains."),
			},
			Reason: reason,
		})
	}
	return l.Compose("", e.Domain+" will stop being verified for "+e.Workspace, mail.Email{
		Preheader: "Its DNS record wasn't found.",
		Blocks: []mail.Block{
			mail.Heading(e.Domain + "'s record wasn't found"),
			mail.Paragraph("We looked for the TXT record that proves " + e.Workspace + " owns " + e.Domain + ", and " +
				"it wasn't in its DNS. If it's still gone, the domain stops being verified for the workspace."),
			mail.Details(mail.Row{Label: "Domain", Value: e.Domain}, mail.Row{Label: "Stops being verified",
				Value: e.Until.UTC().Format("Monday 2 January 2006, 15:04 UTC")}),
			button,
			mail.Note("If the record is back by then, nothing changes: we keep looking every few hours."),
		},
		Reason: reason,
	})
}
