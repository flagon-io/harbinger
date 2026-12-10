package tenants_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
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
