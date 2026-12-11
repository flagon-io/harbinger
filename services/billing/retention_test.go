package billing_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/jurisdiction"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/services/billing"
)

// holdsOf is each workspace's legal holds as retention.Holds says them, which tenants keeps: the platform's
// interface, set by the test (cmd/harbinger checks tenants' own answers it, over the client).
type holdsOf map[uuid.UUID][]retention.Hold

func (h holdsOf) Holds(_ context.Context, workspace uuid.UUID) ([]retention.Hold, error) {
	return h[workspace], nil
}

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	svc := billing.New(nil)
	return databasetest.Open(t, append(svc.Components(),
		migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})...)
}

// events counts what's left of the workspace's ledger.
func events(t *testing.T, pool *pgxpool.Pool, workspace uuid.UUID) int {
	t.Helper()
	var n int
	if err := database.InTenant(t.Context(), pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM billing.usage_events`).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// Usage goes once it's past the tax records' minimum, measured from the latest a return it supports is filed, and
// never sooner; a legal hold covering it keeps it, in its own workspace alone; with no way to ask for holds, nothing
// goes. Recording usage makes the workspace's retention job, which stops once the ledger is empty.
func TestRetentionKeepsUsageForItsMinimumUnlessHeld(t *testing.T) {
	t.Parallel()
	pool := open(t)
	acme, globex := uuid.NewV7(), uuid.NewV7()
	now := time.Now()
	for _, ws := range []uuid.UUID{acme, globex} {
		svc := billing.New(pool)
		for i, at := range []time.Time{now.AddDate(-7, 0, 0), now.AddDate(-7, 0, 1), now.AddDate(-1, 0, 0)} {
			if _, err := svc.Record(t.Context(), ws, "requests", "1", nil, "event-"+strconv.Itoa(i), at); err != nil {
				t.Fatal(err)
			}
		}
		var n int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM billing.jobs WHERE kind = 'billing.retention'
			AND key = $1 AND status = 'queued' AND every = interval '1 day'`, ws.String()).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%v's retention jobs: %d (%v), want 1, made by recording", ws, n, err)
		}
	}
	// No way to ask for holds: nothing goes.
	if _, err := billing.New(pool).SweepUsage(t.Context(), acme, now); !errors.Is(err, retention.ErrNoHolds) {
		t.Errorf("no holds to ask: %v, want ErrNoHolds", err)
	}
	if n := events(t, pool, acme); n != 3 {
		t.Errorf("no holds to ask: %d events left, want all 3", n)
	}
	held := holdsOf{acme: {{ID: uuid.NewV7(), Kinds: []string{retention.UsageEvents}}},
		globex: {{ID: uuid.NewV7(), Kinds: []string{retention.SecurityLog}}}}
	svc := billing.New(pool).WithHolds(held)
	for _, ws := range []uuid.UUID{acme, globex} {
		if err := svc.RetentionJob(t.Context(), ws); err != nil {
			t.Fatal(err)
		}
	}
	if n := events(t, pool, acme); n != 3 {
		t.Errorf("Acme, held: %d events left, want all 3", n)
	}
	if n := events(t, pool, globex); n != 1 {
		t.Errorf("Globex, its hold on another kind: %d events left, want the year-old one alone", n)
	}
	// Nothing's removed short of the minimum.
	policy, _ := retention.Lookup(retention.UsageEvents)
	if got := policy.Cutoff(jurisdiction.Default(), jurisdiction.Place{}, now); now.Sub(got) < 4*365*24*time.Hour {
		t.Errorf("usage's cutoff %v, want more than 4 years back: the minimum past its lead", got)
	}
	// Globex's last event, years on: gone, and its job stops with the ledger empty.
	if res, err := svc.SweepUsage(t.Context(), globex, now.AddDate(7, 0, 0)); err != nil || res.Removed != 1 {
		t.Errorf("Globex, years on: %+v (%v), want its last event removed", res, err)
	}
	if err := svc.RetentionJob(t.Context(), globex); !errors.Is(err, jobs.ErrStop) {
		t.Errorf("Globex's job with its ledger empty: %v, want it stopped", err)
	}
}
