package main

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/purge"
	"github.com/flagon-io/harbinger/internal/seed"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Deleting a workspace empties it out of every service: each follows tenants' workspace.deleted and purges every
// tenant-owned table in its schema, then confirms to tenants. Afterwards no table in any service's schema keeps a row
// of it, but the log of events, left to its retention; and the workspace beside it keeps everything.
func TestDeletingAWorkspacePurgesItEverywhere(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIWith(t, nil)
	doomed, kept := workspace("Doomed"), workspace("Kept")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: doomed, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: kept, Role: auth.RoleOwner}},
		"Eve":   nil,
	})
	alice, bob, eve := ps["Alice"], ps["Bob"], ps["Eve"]
	// Data in several services, in each workspace: an invitation and a token in tenants, a webhook and its ping in
	// webhooks.
	for owner, w := range map[string]seed.Workspace{alice.Token: doomed, bob.Token: kept} {
		if status, _ := a.invite(owner, w, `{"email":"`+eve.Email+`","role":"member"}`); status != http.StatusCreated {
			t.Fatalf("inviting to %s: %d", w.Name, status)
		}
		if status, _ := a.makeToken(owner, w, "Deploys", "members:read"); status != http.StatusCreated {
			t.Fatalf("a token in %s: %d", w.Name, status)
		}
		if rec := a.do(owner, http.MethodPost, "/workspaces/"+w.ID.String()+"/webhooks",
			`{"url":"https://hooks.example.com/`+w.Slug+`"}`); rec.Code != http.StatusCreated {
			t.Fatalf("a webhook in %s: %d %s", w.Name, rec.Code, rec.Body)
		}
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	defer cancel()
	running := make(chan struct{}, 8)
	var run []func()
	run = append(run, func() { _ = a.p.tenants.EventLog().Run(ctx) })
	for _, name := range purged(a.p.services()) {
		pr := purge.New(a.p.pools.of(name), name, a.p.tenantsClient.Events(), tenantsclient.WorkspaceDeleted.Declared(),
			a.p.tenantsClient.ConfirmPurge).WithPacer(nil)
		run = append(run, func() { _ = pr.Run(ctx) })
	}
	for _, fn := range run {
		go func() { fn(); running <- struct{}{} }()
	}
	defer func() {
		cancel()
		for range run {
			<-running
		}
	}()
	// A subscription with no cursor yet starts at the producer's head, as a service deployed today does: a deletion
	// relayed before a purger first claims its cursor is behind it, and never purged. In production every cursor is
	// made long before a workspace is deleted; here, the database is new, so the test waits for each one.
	owed := purged(a.p.services())
	deadline := time.Now().Add(30 * time.Second)
	for _, name := range owed {
		for {
			var claimed bool
			if err := a.p.pools.of(name).QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM `+
				pgx.Identifier{name, "event_subscriptions"}.Sanitize()+` WHERE name = $1)`,
				"platform.workspace_purges").Scan(&claimed); err != nil {
				t.Fatal(err)
			}
			if claimed {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s's purger never made its cursor", name)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	if rec := a.do(alice.Token, http.MethodDelete, "/workspaces/"+doomed.ID.String()+"?confirm="+doomed.Slug,
		""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting Doomed: %d %s", rec.Code, rec.Body)
	}
	deadline = time.Now().Add(60 * time.Second)
	for {
		var confirmed []string
		rows, err := a.p.pools.of("tenants").Query(t.Context(), `SELECT service FROM tenants.workspace_purges
			WHERE workspace_id = $1 AND purged_at IS NOT NULL ORDER BY service`, doomed.ID.UUID())
		if err == nil {
			confirmed, err = pgx.CollectRows(rows, pgx.RowTo[string])
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(confirmed) == len(owed) {
			break
		}
		if time.Now().After(deadline) {
			purgeDiagnosis(t, a, owed, doomed.ID.UUID())
			t.Fatalf("purges confirmed by %v, want every one of %v", confirmed, owed)
		}
		time.Sleep(200 * time.Millisecond)
	}

	left := rowsOf(t, owed, doomed.ID.UUID())
	for table, n := range left {
		if n != 0 {
			t.Errorf("%s keeps %d of the deleted workspace's rows", table, n)
		}
	}
	if kept := rowsOf(t, owed, kept.ID.UUID()); kept["tenants.memberships"] == 0 || kept["tenants.invitations"] == 0 ||
		kept["webhooks.endpoints"] == 0 || kept["tenants.workspace_access_tokens"] == 0 {
		t.Errorf("the workspace beside it lost its rows: %v", kept)
	}
}

// rowsOf counts a workspace's rows in every tenant-owned table of schemas, but the log of events, as a superuser,
// past every policy.
func rowsOf(t *testing.T, schemas []string, workspace uuid.UUID) map[string]int {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), databasetest.SuperuserURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(t.Context())) }()
	rows, err := conn.Query(t.Context(), `SELECT n.nspname, c.relname FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		WHERE n.nspname = ANY($1) AND c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relname <> 'events'`,
		schemas)
	if err != nil {
		t.Fatal(err)
	}
	type table struct{ schema, name string }
	tables, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (table, error) {
		var tb table
		return tb, r.Scan(&tb.schema, &tb.name)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(tables, func(tb table) bool { return tb.schema == "webhooks" }) {
		t.Fatalf("found tables %v, want every service's", tables)
	}
	out := map[string]int{}
	for _, tb := range tables {
		var n int
		if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM `+pgx.Identifier{tb.schema, tb.name}.Sanitize()+
			` WHERE tenant_id = $1`, workspace).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[tb.schema+"."+tb.name] = n
	}
	return out
}

// purgeDiagnosis logs, for a purge that never finished, where the workspace's deletion got to: tenants' log, then each
// service's subscription to it and its purge job. Tenants' outbox and log are read as a superuser, past their policies,
// which hide every workspace's rows from a reader in none.
func purgeDiagnosis(t *testing.T, a *platformAPI, owed []string, workspace uuid.UUID) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	db, err := pgx.Connect(ctx, databasetest.SuperuserURL())
	if err != nil {
		t.Logf("tenants: connecting as a superuser: %v", err)
		return
	}
	defer func() { _ = db.Close(ctx) }()
	var head, horizon, outbox, deleted int64
	err = db.QueryRow(ctx, `SELECT (SELECT position FROM tenants.event_head), (SELECT position FROM tenants.event_horizon),
		(SELECT count(*) FROM tenants.event_outbox),
		(SELECT coalesce(max(position), -1) FROM tenants.events WHERE type = 'workspace.deleted' AND tenant_id = $1)`,
		workspace).Scan(&head, &horizon, &outbox, &deleted)
	t.Logf("tenants: head %d, horizon %d, outbox %d, the deletion at %d (-1: not in the log) (%v)",
		head, horizon, outbox, deleted, err)
	for _, name := range owed {
		var pos int64
		var state, by, until, job string
		err := a.p.pools.of(name).QueryRow(ctx, `SELECT position, state, coalesce(leased_by, ''),
			coalesce(to_char(leased_until - now(), 'SS.MS'), ''),
			coalesce((SELECT status || ' attempts ' || attempts FROM `+name+`.jobs
				WHERE kind = $2 AND key = $3 ORDER BY created_at DESC LIMIT 1), 'none')
			FROM `+name+`.event_subscriptions WHERE name = $1`,
			"platform.workspace_purges", purge.Kind, workspace.String()).Scan(&pos, &state, &by, &until, &job)
		t.Logf("%s: cursor %d %s, leased by %q for %ss, job %s (%v)", name, pos, state, by, until, job, err)
	}
}
