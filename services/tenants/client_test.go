package tenants_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// The client answers the edge's question as the service does, in process and remotely behind its service token:
// alice owns acme, bob globex, and neither is in the other's.
func TestClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob, carol, dave := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	acmeWorkspace := a.create(alice, "Acme Supply", slug("acme"))
	acme := acmeWorkspace.ID.UUID()
	globex := a.create(bob, "Globex", slug("globex")).ID.UUID()
	a.join(acmeWorkspace, carol, "admin")
	a.join(acmeWorkspace, dave, "member")

	keys := servicetoken.Ephemeral()
	srv := rpctest.Server(t, keys.Verifier, map[string]http.Handler{"tenants": a.svc.Internal()})
	for name, c := range map[string]*tenantsclient.Client{
		"in process": tenantsclient.New(rpc.InProcess("tenants", a.svc.Internal(), keys)),
		"remote":     tenantsclient.New(rpc.Remote("tenants", srv.URL, keys.Signer)),
	} {
		if m, err := c.Membership(t.Context(), alice, acme); err != nil || m.Workspace != acme || m.Role != auth.RoleOwner {
			t.Errorf("%s: alice in acme: %+v %v", name, m, err)
		}
		for _, tc := range []struct{ user, workspace uuid.UUID }{{alice, globex}, {bob, acme}, {alice, uuid.NewV7()}} {
			if _, err := c.Membership(t.Context(), tc.user, tc.workspace); !errors.Is(err, auth.ErrNoWorkspace) {
				t.Errorf("%s: %v in %v: %v, want ErrNoWorkspace", name, tc.user, tc.workspace, err)
			}
		}
		r, err := c.Roster(t.Context(), acme)
		managers := typeid.UUIDs(r.Managers)
		slices.SortFunc(managers, func(x, y uuid.UUID) int { return strings.Compare(x.String(), y.String()) })
		want := []uuid.UUID{alice, carol}
		slices.SortFunc(want, func(x, y uuid.UUID) int { return strings.Compare(x.String(), y.String()) })
		if err != nil || r.Name != "Acme Supply" || r.Slug != acmeWorkspace.Slug || len(r.Members) != 3 ||
			!slices.Equal(managers, want) {
			t.Errorf("%s: acme's roster: %+v %v, want its three members, alice and carol managing its apps", name,
				r, err)
		}
		names, err := c.WorkspaceNames(t.Context(), []uuid.UUID{acme, globex, uuid.NewV7()})
		if err != nil || len(names) != 2 || names[acme] != "Acme Supply" || names[globex] != "Globex" {
			t.Errorf("%s: workspaces' names: %v %v, want acme's and globex's alone", name, names, err)
		}
		if _, err := c.Roster(t.Context(), uuid.NewV7()); !errors.Is(err, auth.ErrNoWorkspace) {
			t.Errorf("%s: no workspace's roster: %v, want ErrNoWorkspace", name, err)
		}
		if ids, err := c.UserWorkspaces(t.Context(), bob); err != nil || len(ids) != 1 || ids[0] != globex {
			t.Errorf("%s: bob's workspaces: %v %v, want globex alone", name, ids, err)
		}
		if ids, err := c.UserWorkspaces(t.Context(), uuid.NewV7()); err != nil || ids == nil || len(ids) != 0 {
			t.Errorf("%s: nobody's workspaces: %v %v, want none", name, ids, err)
		}
	}
	if _, err := tenantsclient.New(rpc.Remote("tenants", srv.URL, servicetoken.Ephemeral().Signer)).
		Membership(t.Context(), alice, acme); err == nil || errors.Is(err, auth.ErrNoWorkspace) {
		t.Errorf("another key's token: %v, want a failure to tell", err)
	}
}

// The client says a workspace's legal holds in force as the service keeps them, in process and remotely: each
// workspace's own, none once released, none for a workspace that isn't there, and an error, never none, when the
// service can't be reached.
func TestClientSaysTheHolds(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme")).ID.UUID()
	globex := a.create(bob, "Globex", slug("globex")).ID.UUID()
	held := a.placeHold(alice, acme, `{"name":"Deliveries","reason":"An audit.","kinds":["webhook_deliveries"]}`)
	a.placeHold(alice, acme, `{"name":"Everything","reason":"A subpoena."}`)
	released := a.placeHold(bob, globex, `{"name":"Old","reason":"Settled."}`)
	if err := database.InTenant(t.Context(), a.pool, globex, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE tenants.legal_holds SET released_by = $1, released_at = now()
			WHERE id = $2`, bob, released.ID.UUID())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	keys := servicetoken.Ephemeral()
	srv := rpctest.Server(t, keys.Verifier, map[string]http.Handler{"tenants": a.svc.Internal()})
	for name, c := range map[string]*tenantsclient.Client{
		"in process": tenantsclient.New(rpc.InProcess("tenants", a.svc.Internal(), keys)),
		"remote":     tenantsclient.New(rpc.Remote("tenants", srv.URL, keys.Signer)),
	} {
		holds, err := c.Holds(t.Context(), acme)
		if err != nil || len(holds) != 2 || holds[0].ID != held.ID.UUID() ||
			!slices.Equal(holds[0].Kinds, []string{"webhook_deliveries"}) || len(holds[1].Kinds) != 0 {
			t.Errorf("%s: acme's holds: %+v %v, want its two, oldest first", name, holds, err)
		}
		for ws, what := range map[uuid.UUID]string{globex: "globex, its hold released", uuid.NewV7(): "nowhere"} {
			if holds, err := c.Holds(t.Context(), ws); err != nil || holds == nil || len(holds) != 0 {
				t.Errorf("%s: %s: %+v %v, want none", name, what, holds, err)
			}
		}
	}
	if _, err := tenantsclient.New(rpc.Remote("tenants", srv.URL, servicetoken.Ephemeral().Signer)).
		Holds(t.Context(), acme); err == nil {
		t.Error("another key's token: no error, want a failure to tell")
	}
}
