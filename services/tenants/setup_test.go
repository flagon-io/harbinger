package tenants_test

import (
	"errors"
	"net/http"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// What's set up is told by the person's role: the workspace's own setup to its owners and admins alone, a member
// their role and nothing more, and nobody anything of a workspace they're not in.
func TestSetup(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob, admin, member := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	globex := a.create(bob, "Globex", slug("globex"))
	a.join(acme, admin, "admin")
	a.join(acme, member, "member")
	if code, _ := a.addDomain(alice, acme, domainName("acme")); code != http.StatusCreated {
		t.Fatalf("adding a domain: %d", code)
	}
	c := tenantsclient.New(rpc.InProcess("tenants", a.svc.Internal(), servicetoken.Ephemeral()))

	for _, user := range []uuid.UUID{alice, admin} {
		s, err := c.Setup(t.Context(), user, acme.ID.UUID())
		if err != nil || s.Name != "Acme" || s.Workspace == nil {
			t.Fatalf("an owner's or admin's setup: %+v %v", s, err)
		}
		w := *s.Workspace
		if w.Members != 3 || w.OpenInvitations != 0 || w.Domains != 1 || w.VerifiedDomains != 0 || w.SSOConfigured ||
			w.SSORequired || w.Plan == "" {
			t.Errorf("acme's setup: %+v", w)
		}
	}
	s, err := c.Setup(t.Context(), member, acme.ID.UUID())
	if err != nil || s.Role != string(auth.RoleMember) || s.Name != "Acme" || s.Workspace != nil {
		t.Errorf("a member's setup: %+v %v, want their role and nothing of the workspace's", s, err)
	}
	for _, tc := range []struct{ user, workspace uuid.UUID }{
		{alice, globex.ID.UUID()}, {bob, acme.ID.UUID()}, {alice, uuid.NewV7()},
	} {
		if _, err := c.Setup(t.Context(), tc.user, tc.workspace); !errors.Is(err, auth.ErrNoWorkspace) {
			t.Errorf("%v in %v: %v, want ErrNoWorkspace", tc.user, tc.workspace, err)
		}
	}
}
