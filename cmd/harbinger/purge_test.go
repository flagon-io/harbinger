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

	if rec := a.do(alice.Token, http.MethodDelete, "/workspaces/"+doomed.ID.String()+"?confirm="+doomed.Slug,
		""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting Doomed: %d %s", rec.Code, rec.Body)
	}
	owed := purged(a.p.services())
	deadline := time.Now().Add(60 * time.Second)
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
