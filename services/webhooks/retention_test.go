package webhooks_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/retention"
)

// holdsOf is each workspace's legal holds as retention.Holds says them, which tenants keeps: the platform's
// interface, set by the test (cmd/harbinger checks tenants' own answers it, over the client).
type holdsOf struct {
	mu  sync.Mutex
	by  map[uuid.UUID][]retention.Hold
	err error
}

func (h *holdsOf) Holds(_ context.Context, workspace uuid.UUID) ([]retention.Hold, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.by[workspace], h.err
}

// sweep runs the test's workspaces' retention jobs, as if each were due by now.
func (a *api) sweep() error {
	a.t.Helper()
	ids := make([]string, 0, len(a.workspaces))
	for _, ws := range a.workspaces {
		ids = append(ids, ws.String())
	}
	if _, err := a.pool.Exec(a.t.Context(), `UPDATE webhooks.jobs SET run_at = now(), attempts = 0
		WHERE kind = 'webhooks.retention' AND status = 'queued' AND payload->>'workspace_id' = ANY($1)`,
		ids); err != nil {
		a.t.Fatal(err)
	}
	_, err := a.svc.RunDue(a.t.Context(), 100)
	return err
}

// retentionError is the last error of a workspace's retention job, or "".
func (a *api) retentionError(workspace uuid.UUID) string {
	a.t.Helper()
	var last *string
	if err := a.pool.QueryRow(a.t.Context(), `SELECT last_error FROM webhooks.jobs
		WHERE kind = 'webhooks.retention' AND key = $1 AND status IN ('queued', 'running')`, workspace.String()).
		Scan(&last); err != nil {
		a.t.Fatal(err)
	}
	if last == nil {
		return ""
	}
	return *last
}

// A workspace's deliveries go 30 days after they're made, unless a legal hold keeps them: one naming them, or naming
// nothing, keeps them in its workspace alone. With no way to ask for holds, or tenants not answering, nothing goes.
// Every workspace with a webhook has its retention job from its first.
func TestRetentionRemovesDeliveriesUnlessHeld(t *testing.T) {
	t.Parallel()
	acme, globex, initech := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	a := newAPI(t, acme, globex, initech)
	hooks, made := map[uuid.UUID]string{}, map[uuid.UUID]int{}
	for _, ws := range []uuid.UUID{acme, globex, initech} {
		hooks[ws] = a.create(ws, `{"url":"https://hooks.example.com/a"}`).ID.String()
		for range 2 {
			if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/webhooks/"+hooks[ws]+"/pings", ""); rec.Code !=
				http.StatusCreated {
				t.Fatalf("pinging: %d %s", rec.Code, rec.Body)
			}
		}
		made[ws] = len(a.deliveries(ws, hooks[ws]))
		var n int
		if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM webhooks.jobs
			WHERE kind = 'webhooks.retention' AND key = $1 AND every = interval '1 day'`, ws.String()).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%v's retention jobs: %d (%v), want 1, made with its first webhook", ws, n, err)
		}
	}
	a.send()
	a.clock.advance(31 * 24 * time.Hour)

	// No way to ask for holds: nothing goes, and the job says why.
	if err := a.sweep(); err != nil {
		t.Fatal(err)
	}
	for _, ws := range []uuid.UUID{acme, globex, initech} {
		if got := len(a.deliveries(ws, hooks[ws])); got != made[ws] || got < 2 {
			t.Errorf("with no holds to ask: %d deliveries, want all %d kept", got, made[ws])
		}
		if msg := a.retentionError(ws); msg == "" {
			t.Errorf("with no holds to ask: the job's error is empty, want why nothing went")
		}
	}
	// Tenants not answering: the same.
	h := &holdsOf{by: map[uuid.UUID][]retention.Hold{}, err: errors.New("tenants is down")}
	a.svc.WithHolds(h)
	if err := a.sweep(); err != nil {
		t.Fatal(err)
	}
	if got := len(a.deliveries(initech, hooks[initech])); got != made[initech] {
		t.Errorf("tenants down: %d deliveries, want all %d kept", got, made[initech])
	}
	// Acme held for its deliveries, Globex for everything, Initech for its security log alone.
	h.mu.Lock()
	h.err = nil
	h.by[acme] = []retention.Hold{{ID: uuid.NewV7(), Kinds: []string{retention.WebhookDeliveries}}}
	h.by[globex] = []retention.Hold{{ID: uuid.NewV7()}}
	h.by[initech] = []retention.Hold{{ID: uuid.NewV7(), Kinds: []string{retention.SecurityLog}}}
	h.mu.Unlock()
	if err := a.sweep(); err != nil {
		t.Fatal(err)
	}
	for ws, want := range map[uuid.UUID]int{acme: made[acme], globex: made[globex], initech: 0} {
		if got := len(a.deliveries(ws, hooks[ws])); got != want {
			t.Errorf("%v: %d deliveries, want %d", ws, got, want)
		}
	}
	// Released, Acme's go too.
	h.mu.Lock()
	delete(h.by, acme)
	h.mu.Unlock()
	if err := a.sweep(); err != nil {
		t.Fatal(err)
	}
	if got := len(a.deliveries(acme, hooks[acme])); got != 0 {
		t.Errorf("Acme, released: %d deliveries, want none", got)
	}
}

// Without a webhook, a workspace has no deliveries, and its retention job stops; its next webhook starts it again.
func TestRetentionStopsWithTheLastWebhook(t *testing.T) {
	t.Parallel()
	acme := uuid.NewV7()
	a := newAPI(t, acme)
	a.svc.WithHolds(&holdsOf{by: map[uuid.UUID][]retention.Hold{}})
	hook := a.create(acme, `{"url":"https://hooks.example.com/a"}`)
	if rec := a.do(acme, auth.RoleAdmin, http.MethodDelete, "/webhooks/"+hook.ID.String(), ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("deleting: %d %s", rec.Code, rec.Body)
	}
	if err := a.sweep(); err != nil {
		t.Fatal(err)
	}
	count := func() (open int) {
		if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM webhooks.jobs WHERE kind = 'webhooks.retention'
			AND key = $1 AND status IN ('queued', 'running')`, acme.String()).Scan(&open); err != nil {
			t.Fatal(err)
		}
		return open
	}
	if n := count(); n != 0 {
		t.Errorf("with no webhook left: %d retention jobs, want it stopped", n)
	}
	a.create(acme, `{"url":"https://hooks.example.com/b"}`)
	if n := count(); n != 1 {
		t.Errorf("a webhook again: %d retention jobs, want it back", n)
	}
}
