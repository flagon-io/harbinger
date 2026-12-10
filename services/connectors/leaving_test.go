package connectors_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/jobs"
)

// members stands in for tenants' client: everyone is a member, but those who've left.
type members struct {
	mu   sync.Mutex
	left map[uuid.UUID]bool
}

func (m *members) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.left[user] {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return auth.Membership{Workspace: workspace, Role: auth.RoleMember}, nil
}

// A member who leaves the workspace loses the accounts they linked there, at the next sync: forgotten and revoked, as
// if they'd removed them. Another member's, and the same member's in another workspace, stay.
func TestLeavingRemovesAMembersAccounts(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	who := &members{left: map[uuid.UUID]bool{}}
	a.svc.WithMembers(who)
	pat, sam := uuid.NewV7(), uuid.NewV7()
	patHere := a.connect(ws, pat, auth.RoleMember, "google-calendar")
	samHere := a.connect(ws, sam, auth.RoleMember, "microsoft-calendar")
	patThere := a.connect(other, pat, auth.RoleMember, "google-calendar")
	a.run()
	revoked := a.fake.Revoked()

	// pat leaves ws (the stand-in can't tell workspaces apart, so the other workspace's sync isn't run here).
	who.mu.Lock()
	who.left[pat] = true
	who.mu.Unlock()
	if err := a.svc.Sync(t.Context(), ws, patHere.ID.UUID()); !errors.Is(err, jobs.ErrStop) {
		t.Fatalf("syncing a leaver's account ends its schedule: %v", err)
	}
	if err := a.svc.Sync(t.Context(), ws, samHere.ID.UUID()); err != nil {
		t.Fatalf("syncing another member's: %v", err)
	}
	if rec := a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connections/"+patHere.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("a leaver's account after the sync: %d %s", rec.Code, rec.Body)
	}
	if a.fake.Revoked() != revoked+1 {
		t.Fatalf("the leaver's grant wasn't revoked: %d, then %d", revoked, a.fake.Revoked())
	}
	if got := a.get(ws, sam, samHere); got.Health == "disconnected" {
		t.Fatalf("another member's account: %+v", got)
	}
	who.mu.Lock()
	who.left[pat] = false
	who.mu.Unlock()
	if got := a.get(other, pat, patThere); got.Health == "disconnected" {
		t.Fatalf("the leaver's account in another workspace: %+v", got)
	}
	for _, b := range a.busy(ws, pat) {
		if b.ConnectionID == patHere.ID {
			t.Fatalf("a leaver's busy times stayed: %+v", b)
		}
	}
}
