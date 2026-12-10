package tenants_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// verified adds a domain to the workspace, publishes its record and verifies it.
func (a *api) verified(user uuid.UUID, w tenants.Workspace, records *dns, domain string) tenants.Domain {
	a.t.Helper()
	code, d := a.addDomain(user, w, domain)
	if code != http.StatusCreated {
		a.t.Fatalf("adding %s: %d", domain, code)
	}
	records.publish(d.Record)
	code, v := a.verify(user, w, d)
	if code != http.StatusOK || v.VerifiedAt == nil {
		a.t.Fatalf("verifying %s: %d %+v", domain, code, v)
	}
	return v
}

func (a *api) domain(user uuid.UUID, w tenants.Workspace, id typeid.DomainID) tenants.Domain {
	a.t.Helper()
	_, list := a.domains(user, w)
	for _, d := range list {
		if d.ID == id {
			return d
		}
	}
	a.t.Fatalf("%s isn't among %s's domains", id, w.Slug)
	return tenants.Domain{}
}

// events counts the workspace's security log entries with this action.
func (a *api) events(w tenants.Workspace, action string) int {
	a.t.Helper()
	var n int
	err := database.InTenant(a.t.Context(), a.db, w.ID.UUID(), func(tx pgx.Tx) error {
		return tx.QueryRow(a.t.Context(), `SELECT count(*) FROM securitylog.workspace_events WHERE action = $1`,
			action).Scan(&n)
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return n
}

// An internationalized domain is written in Unicode, kept as its A-label, and shown in Unicode.
func TestInternationalizedDomains(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice := uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	label := "bücher-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
	code, d := a.addDomain(alice, acme, "BÜCHER"+strings.TrimPrefix(label, "bücher")+".Example.")
	ascii, _ := tenants.NormalDomain(label + ".example")
	if code != 201 || d.Domain != ascii || !strings.HasPrefix(d.Domain, "xn--") || d.Unicode != label+".example" ||
		d.Record.Name != "_harbinger-challenge."+ascii {
		t.Fatalf("adding it in Unicode: %d %+v", code, d)
	}
	if code, _ := a.addDomain(alice, acme, ascii); code != 422 {
		t.Errorf("adding its A-label again: %d, want 422, added already", code)
	}
}

// A verified domain covers its subtree: no other workspace may verify a domain under it, nor one above it, while its
// record is published; its own workspace may. A sibling is unaffected.
func TestClaimsCoverSubdomains(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	records := newDNS()
	a.svc.WithResolver(records)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	globex := a.create(bob, "Globex", slug("globex"))
	parent := domainName("parent")
	a.verified(alice, acme, records, "mid."+parent)

	for _, d := range []string{"sub.mid." + parent, "deep.sub.mid." + parent, "mid." + parent, parent} {
		code, theirs := a.addDomain(bob, globex, d)
		if code != 201 {
			t.Fatalf("Globex adding %s: %d", d, code)
		}
		records.publish(theirs.Record)
		if code, _ := a.verify(bob, globex, theirs); code != 409 {
			t.Errorf("Globex verifying %s, overlapping Acme's mid.%s: %d, want 409", d, parent, code)
		}
	}
	a.verified(bob, globex, records, "other."+parent) // a sibling
	// Acme's own, under its own: verified.
	a.verified(alice, acme, records, "sub.mid."+parent)
	// Postgres refuses it whatever the code does: Globex's row for the parent, verified directly.
	err := database.InTenant(t.Context(), a.db, globex.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.domains SET verified_at = now() WHERE domain = $1`, parent)
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.ConstraintName != "claimed_domains_overlap" {
		t.Errorf("verifying the parent directly in Postgres: %v, want claimed_domains_overlap's refusal", err)
	}
}

// Someone who proves they control a domain another workspace verified, whose record is gone, takes it at once: the
// other's stops being verified, logged in its log. While the record is there, it's 409.
func TestTakingOverAGoneClaim(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	records := newDNS()
	a.svc.WithResolver(records)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	globex := a.create(bob, "Globex", slug("globex"))
	parent := domainName("sold")
	ours := a.verified(alice, acme, records, parent)

	code, theirs := a.addDomain(bob, globex, "shop."+parent)
	if code != 201 {
		t.Fatal(code)
	}
	if code, _ := a.verify(bob, globex, theirs); code != 422 {
		t.Errorf("Globex without its own record: %d, want 422, saying nothing of Acme's", code)
	}
	records.publish(theirs.Record)
	if code, _ := a.verify(bob, globex, theirs); code != 409 {
		t.Errorf("Globex while Acme's record is published: %d, want 409", code)
	}
	records.setDown(ours.Record.Name, true)
	if code, _ := a.verify(bob, globex, theirs); code != 503 {
		t.Errorf("Globex while DNS doesn't answer for Acme's: %d, want 503", code)
	}
	records.setDown(ours.Record.Name, false)
	records.unpublish(ours.Record)
	if code, v := a.verify(bob, globex, theirs); code != 200 || v.VerifiedAt == nil {
		t.Fatalf("Globex once Acme's record is gone: %d %+v", code, v)
	}
	if d := a.domain(alice, acme, ours.ID); d.VerifiedAt != nil {
		t.Errorf("Acme's, taken over: %+v, want unverified", d)
	}
	if n := a.events(acme, "workspace.domain.unverified"); n != 1 {
		t.Errorf("Acme's log has %d workspace.domain.unverified, want 1", n)
	}
	if n := a.events(globex, "workspace.domain.unverified"); n != 0 {
		t.Errorf("Globex's log has %d of Acme's entries", n)
	}
	// Acme publishing again doesn't take it back: Globex's record is there.
	records.publish(ours.Record)
	if code, _ := a.verify(alice, acme, ours); code != 409 {
		t.Errorf("Acme taking it back while Globex's record is there: %d, want 409", code)
	}
	// The proven domain was the takeover's transaction's alone: through the pooler, the server connections it ran on
	// show nothing to the next client.
	for range 10 {
		var proven string
		if err := a.pool.QueryRow(t.Context(), `SELECT coalesce(current_setting('app.proven_domain', true), '')`).
			Scan(&proven); err != nil || proven != "" {
			t.Fatalf("a later transaction sees the proven domain %q (%v)", proven, err)
		}
	}
}

// A verified domain is checked every day at its own time; a check that doesn't find its record counts a failure,
// logs the first, and comes again in 6 hours; found again, it's forgotten; gone for 72 hours and 4 checks, the domain
// stops being verified, its claim free and its checks over. DNS not answering counts nothing.
func TestCheckingDomainsAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	records := newDNS()
	a.svc.WithResolver(records)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	globex := a.create(bob, "Globex", slug("globex"))
	name := domainName("checked")
	d := a.verified(alice, acme, records, name)
	ws, id := acme.ID.UUID(), d.ID.UUID()

	var runAt time.Time
	if err := a.pool.QueryRow(t.Context(), `SELECT run_at FROM tenants.jobs WHERE kind = 'tenants.domain_check' AND key = $1`,
		id.String()).Scan(&runAt); err != nil {
		t.Fatalf("its check isn't scheduled: %v", err)
	}
	if want := jobs.Next(id.String(), 24*time.Hour, time.Now()); runAt.Sub(want).Abs() > 5*time.Second {
		t.Errorf("its check is at %v, want its own time of day %v", runAt, want)
	}

	if err := a.svc.CheckDomain(t.Context(), ws, id); err != nil {
		t.Errorf("a check finding it: %v", err)
	}
	records.setDown(d.Record.Name, true)
	if err := a.svc.CheckDomain(t.Context(), ws, id); err == nil {
		t.Error("a check DNS doesn't answer: nil, want an error, retried")
	}
	if got := a.domain(alice, acme, d.ID); got.FailingSince != nil {
		t.Errorf("DNS not answering counted a failure: %+v", got)
	}
	records.setDown(d.Record.Name, false)
	records.unpublish(d.Record)
	err := a.svc.CheckDomain(t.Context(), ws, id)
	if err == nil || !strings.Contains(err.Error(), "again in 6h") {
		t.Errorf("a check not finding it: %v, want to come again in 6 hours", err)
	}
	if got := a.domain(alice, acme, d.ID); got.FailingSince == nil || got.VerifiedAt == nil {
		t.Errorf("after one failure: %+v, want failing, still verified", got)
	}
	if n := a.events(acme, "workspace.domain.check_failed"); n != 1 {
		t.Errorf("%d workspace.domain.check_failed, want 1", n)
	}
	records.publish(d.Record)
	if err := a.svc.CheckDomain(t.Context(), ws, id); err != nil {
		t.Errorf("found again: %v", err)
	}
	if got := a.domain(alice, acme, d.ID); got.FailingSince != nil {
		t.Errorf("found again: %+v, want no longer failing", got)
	}

	// Gone again, for long enough: 3 checks within the 72 hours leave it verified; the 4th, past them, doesn't.
	records.unpublish(d.Record)
	for i := range 3 {
		_ = a.svc.CheckDomain(t.Context(), ws, id)
		if got := a.domain(alice, acme, d.ID); got.VerifiedAt == nil {
			t.Fatalf("unverified after %d failures", i+1)
		}
	}
	err = database.InTenant(t.Context(), a.db, ws, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.domains SET failing_since = now() - interval '73 hours'
			WHERE id = $1`, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.svc.CheckDomain(t.Context(), ws, id); !errors.Is(err, jobs.ErrStop) {
		t.Errorf("the 4th failure past 72 hours: %v, want its checks to stop", err)
	}
	if got := a.domain(alice, acme, d.ID); got.VerifiedAt != nil {
		t.Errorf("gone for 72 hours: %+v, want unverified", got)
	}
	if n := a.events(acme, "workspace.domain.unverified"); n != 1 {
		t.Errorf("%d workspace.domain.unverified, want 1", n)
	}
	// Its claim is free: Globex verifies it. Removing it ends its checks.
	theirs := a.verified(bob, globex, records, name)
	if rec := a.do(bob, http.MethodDelete, "/workspaces/"+globex.ID.String()+"/domains/"+theirs.ID.String(), ""); rec.Code != 204 {
		t.Fatalf("removing: %d", rec.Code)
	}
	if n := a.scheduled(theirs.ID.String()); n != 0 {
		t.Errorf("a removed domain still has %d checks scheduled", n)
	}
}

// scheduled counts the checks scheduled for a domain.
func (a *api) scheduled(id string) int {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRow(a.t.Context(), `SELECT count(*) FROM tenants.jobs WHERE kind = 'tenants.domain_check'
		AND key = $1`, id).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}
