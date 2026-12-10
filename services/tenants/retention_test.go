package tenants_test

import (
	"errors"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// superuser is a connection past row-level security, for a test to make the past: entries the database made 100 days
// ago.
func superuser(t *testing.T) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(t.Context(), databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(t.Context()) })
	return c
}

// oldEntries writes the workspace's log three entries from 100 days ago and one from 10.
func oldEntries(t *testing.T, super *pgx.Conn, workspace uuid.UUID) {
	t.Helper()
	for _, ago := range []int{100, 100, 100, 10} {
		if _, err := super.Exec(t.Context(), `INSERT INTO securitylog.workspace_events (tenant_id, id, action, created_at)
			VALUES ($1, uuidv7(-make_interval(days => $2)), 'workspace.renamed', now() - make_interval(days => $2))`,
			workspace, ago); err != nil {
			t.Fatal(err)
		}
	}
}

// entries counts what's left of the workspace's log made before 90 days ago, and since.
func entries(t *testing.T, super *pgx.Conn, workspace uuid.UUID) (old, young int) {
	t.Helper()
	if err := super.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE created_at < now() - interval '90 days'),
		count(*) FILTER (WHERE created_at >= now() - interval '90 days')
		FROM securitylog.workspace_events WHERE tenant_id = $1`, workspace).Scan(&old, &young); err != nil {
		t.Fatal(err)
	}
	return old, young
}

func (a *api) placeHold(user, workspace uuid.UUID, body string) tenants.LegalHold {
	a.t.Helper()
	rec := a.do(user, http.MethodPost, "/workspaces/"+typeid.WorkspaceID(workspace).String()+"/legal-holds", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("placing a hold: %d %s", rec.Code, rec.Body)
	}
	var h tenants.LegalHold
	decode(a.t, rec, &h)
	return h
}

// Each workspace's retention removes its log past 90 days and keeps the rest; a legal hold covering the log keeps all
// of it, in its own workspace alone; a hold on another kind keeps none of it. Every workspace has its retention job
// from the moment it's made.
func TestRetentionKeepsWhatAHoldCovers(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	super := superuser(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme")).ID.UUID()
	globex := a.create(bob, "Globex", slug("globex")).ID.UUID()
	for _, ws := range []uuid.UUID{acme, globex} {
		var jobs int
		if err := super.QueryRow(t.Context(), `SELECT count(*) FROM tenants.jobs
			WHERE kind = 'tenants.retention' AND key = $1 AND every = interval '1 day' AND status = 'queued'`,
			ws.String()).Scan(&jobs); err != nil || jobs != 1 {
			t.Fatalf("%v's retention jobs: %d (%v), want 1, made with it", ws, jobs, err)
		}
		oldEntries(t, super, ws)
	}
	hold := a.placeHold(alice, acme, `{"name":"Supplier dispute","reason":"Counsel asked.","kinds":["security_log"]}`)
	a.placeHold(bob, globex, `{"name":"Deliveries","reason":"An audit.","kinds":["webhook_deliveries"]}`)
	for _, ws := range []uuid.UUID{acme, globex} {
		if err := a.svc.RetentionJob(t.Context(), ws); err != nil {
			t.Fatal(err)
		}
	}
	// Acme's log, held, is whole; Globex's, its hold on deliveries alone, keeps only what's younger than 90 days.
	if old, young := entries(t, super, acme); old != 3 || young < 2 {
		t.Errorf("Acme, held: %d old and %d young entries, want all kept: 3 old, the young and the hold's", old, young)
	}
	if old, young := entries(t, super, globex); old != 0 || young < 2 {
		t.Errorf("Globex, its hold on another kind: %d old and %d young entries, want the young alone", old, young)
	}
	// Released, Acme's hold keeps nothing.
	if err := database.InTenant(t.Context(), a.pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.legal_holds SET released_by = $1, released_at = now()
			WHERE id = $2`, alice, hold.ID.UUID())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, err := a.svc.SweepSecurityLog(t.Context(), acme, time.Now())
	if err != nil || res.Removed != 3 || res.HeldBy != nil {
		t.Errorf("Acme, released: %+v (%v), want its 3 old entries removed", res, err)
	}
}

// A hold placed while a sweep is about to remove a batch keeps it: the batch waits on the hold's transaction, then
// reads the hold and removes nothing. Two transactions on real Postgres, the hold's committed while the sweep waits.
func TestAHoldPlacedDuringASweepKeepsEverything(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	super := superuser(t)
	alice := uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme")).ID.UUID()
	oldEntries(t, super, acme)
	ctx := t.Context()
	placed, release := make(chan struct{}), make(chan struct{})
	placing := make(chan error, 1)
	go func() {
		placing <- database.InTenant(ctx, a.pool, acme, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('tenants.legal_holds:' ||
				current_setting('app.tenant_id'), 0))`); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO tenants.legal_holds (name, reason, placed_by)
				VALUES ('Everything', 'A subpoena.', $1)`, alice); err != nil {
				return err
			}
			close(placed)
			<-release
			return nil
		})
	}()
	<-placed
	type swept struct {
		res retention.Result
		err error
	}
	sweeping := make(chan swept, 1)
	go func() {
		res, err := a.svc.SweepSecurityLog(ctx, acme, time.Now())
		sweeping <- swept{res, err}
	}()
	// The sweep, which saw no hold when it asked, waits on the hold's lock to remove its batch.
	for deadline := time.Now().Add(10 * time.Second); ; {
		var waiting int
		if err := super.QueryRow(ctx, `SELECT count(*) FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND database = (SELECT oid FROM pg_database
			WHERE datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the sweep never waited on the hold's lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	if err := <-placing; err != nil {
		t.Fatal(err)
	}
	got := <-sweeping
	if got.err != nil || got.res.Removed != 0 {
		t.Errorf("the sweep: %+v (%v), want nothing removed", got.res, got.err)
	}
	if old, _ := entries(t, super, acme); old != 3 {
		t.Errorf("Acme's old entries: %d, want all 3 kept", old)
	}
}

// The database itself refuses to delete a workspace with a hold in force, whoever asks; released, it's deleted.
func TestTheDatabaseKeepsAHeldWorkspace(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme")).ID.UUID()
	globex := a.create(bob, "Globex", slug("globex")).ID.UUID()
	h := a.placeHold(alice, acme, `{"name":"Everything","reason":"A subpoena."}`)
	if len(h.Kinds) != 0 || !h.InForce {
		t.Errorf("the hold: %+v, want everything, in force", h)
	}
	del := func(ws uuid.UUID) error {
		return database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `DELETE FROM tenants.workspaces WHERE id = $1`, ws)
			return err
		})
	}
	err := del(acme)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.ConstraintName != "workspaces_legal_hold" {
		t.Errorf("deleting held Acme: %v, want refused by the hold", err)
	}
	if err := del(globex); err != nil {
		t.Errorf("deleting Globex, with no hold: %v", err)
	}
	if err := database.InTenant(t.Context(), a.pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.legal_holds SET released_by = $1, released_at = now()`, alice)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := del(acme); err != nil {
		t.Errorf("deleting Acme, its hold released: %v", err)
	}
}
