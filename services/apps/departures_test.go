package apps

import (
	"net/http"
	"slices"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
)

// A person leaving a workspace takes it from their grants for good, through the apps client, in process and remotely
// behind its service token. alice's grant to acme and globex keeps globex, and her token goes on working there;
// carol's grant to acme alone reaches nothing, so its tokens stop proving her. Each change is logged to the person and
// to acme, by who removed them; bob's grant to acme, someone else's, is left alone, and saying it twice changes nothing.
func TestDepartingTakesTheWorkspaceFromGrants(t *testing.T) {
	t.Parallel()
	c := newConsent(t)
	keys := servicetoken.Ephemeral()
	srv := rpctest.Server(t, keys.Verifier, map[string]http.Handler{"apps": c.svc.Internal()})
	for name, client := range map[string]*appsclient.Client{
		"in process": appsclient.New(rpc.InProcess("apps", c.svc.Internal(), keys)),
		"remote":     appsclient.New(rpc.Remote("apps", srv.URL, keys.Signer)),
	} {
		alice, bob, carol, admin := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
		acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
		aliceToken := c.pair(c.token(exchange(c.code(alice, nil, acme, globex), nil))).access
		bobToken := c.pair(c.token(exchange(c.code(bob, nil, acme), nil))).access
		carolToken := c.pair(c.token(exchange(c.code(carol, nil, acme), nil))).access

		for _, who := range []uuid.UUID{alice, carol} {
			for range 2 { // the second time changes nothing
				if err := client.Depart(t.Context(), appsclient.Departure{User: typeid.UserID(who), Workspace: typeid.WorkspaceID(acme),
					By: typeid.UserID(admin)}); err != nil {
					t.Fatalf("%s: departing: %v", name, err)
				}
			}
		}

		p, err := c.svc.authenticate(t.Context(), aliceToken)
		if err != nil || !slices.Equal(p.Workspaces, []uuid.UUID{globex}) {
			t.Errorf("%s: alice's token: %v %v, want it reaching globex alone", name, p.Workspaces, err)
		}
		if c.live(carolToken) {
			t.Errorf("%s: carol's token, whose grant reached acme alone, still proves her", name)
		}
		if p, err := c.svc.authenticate(t.Context(), bobToken); err != nil ||
			!slices.Equal(p.Workspaces, []uuid.UUID{acme}) {
			t.Errorf("%s: bob's token: %v %v, want it untouched", name, p.Workspaces, err)
		}

		removed := securitylog.AuthorizationWorkspaceRemoved
		if c.logged(alice, removed) != 1 || c.logged(carol, removed) != 1 || c.logged(bob, removed) != 0 {
			t.Errorf("%s: the people's logs: alice %d, carol %d, bob %d, want 1, 1 and 0", name,
				c.logged(alice, removed), c.logged(carol, removed), c.logged(bob, removed))
		}
		if c.inWorkspace(acme, removed) != 2 || c.inWorkspace(globex, removed) != 0 {
			t.Errorf("%s: the workspaces' logs: acme %d, globex %d, want 2 and 0", name,
				c.inWorkspace(acme, removed), c.inWorkspace(globex, removed))
		}
		// One email per grant changed, the first time alone, naming the app; none to bob, whose grant wasn't.
		for who, want := range map[uuid.UUID]int{alice: 1, carol: 1, bob: 0} {
			if got := c.departures(who); got != want {
				t.Errorf("%s: %d departure emails to %s, want %d: %v", name, got, who, want, c.letters.to(who))
			}
		}
	}
	if err := appsclient.New(rpc.Remote("apps", srv.URL, nil)).Depart(t.Context(), appsclient.Departure{User: typeid.UserID(uuid.NewV7()),
		Workspace: typeid.WorkspaceID(databasetest.NewTenant()), By: typeid.UserID(uuid.NewV7())}); err == nil {
		t.Error("without a service token: no failure")
	}
}

// departures counts the emails telling who that an app no longer reaches a workspace they left, or were removed from.
func (c *consent) departures(who uuid.UUID) int {
	n := 0
	for _, subject := range c.letters.to(who) {
		if subject == "An app no longer reaches a workspace you were in" {
			n++
		}
	}
	return n
}
