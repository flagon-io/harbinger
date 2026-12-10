package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// placeHold places a legal hold in w as token, and fails the test unless it's placed.
func (a *platformAPI) placeHold(token string, w seed.Workspace, body string) tenants.LegalHold {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/workspaces/"+w.ID.String()+"/legal-holds", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("placing a hold in %s: %d %s", w.Name, rec.Code, rec.Body)
	}
	var h tenants.LegalHold
	decodeJSON(a.t, rec, &h)
	if rec.Header().Get("Location") != "/workspaces/"+w.ID.String()+"/legal-holds/"+h.ID.String() {
		a.t.Errorf("a new hold's Location: %q", rec.Header().Get("Location"))
	}
	return h
}

// A workspace's legal holds are its owners' alone: placed, listed, read and released by them; an admin or a member is
// refused (403), and the owner of another workspace finds none of them, by its path or their own (404). Every change is
// in the workspace's log, and never another's.
func TestLegalHoldsAreTheirOwners(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, carol, dan, bob := ps["Alice"].Token, ps["Carol"].Token, ps["Dan"].Token, ps["Bob"].Token
	acmePath, globexPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+globex.ID.String()

	hold := a.placeHold(alice, acme, `{"name":"  Supplier dispute ","reason":"Counsel asked.",`+
		`"kinds":["webhook_deliveries","security_log"]}`)
	if hold.Name != "Supplier dispute" || !slices.Equal(hold.Kinds, []string{"security_log", "webhook_deliveries"}) ||
		!hold.InForce || hold.PlacedBy != ps["Alice"].ID || hold.ReleasedAt != nil {
		t.Errorf("the hold: %+v", hold)
	}
	theirs := a.placeHold(bob, globex, `{"name":"Everything","reason":"A subpoena."}`)
	if len(theirs.Kinds) != 0 {
		t.Errorf("a hold naming no kind: %v, want none: everything", theirs.Kinds)
	}

	for _, body := range []string{
		`{"name":"Bad","reason":"x","kinds":["sessions"]}`,
		`{"name":"Bad","reason":"x","kinds":["no_such_kind"]}`,
		`{"name":"   ","reason":"x"}`,
		`{"name":"Bad","reason":"  "}`,
	} {
		if rec := a.do(alice, http.MethodPost, acmePath+"/legal-holds", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("placing %s: %d %s, want 422", body, rec.Code, rec.Body)
		}
	}
	holdPath := acmePath + "/legal-holds/" + hold.ID.String()
	for _, token := range []string{carol, dan} {
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPost, acmePath + "/legal-holds", `{"name":"Sneaky","reason":"x"}`},
			{http.MethodGet, acmePath + "/legal-holds", ""},
			{http.MethodGet, holdPath, ""},
			{http.MethodPost, holdPath + "/releases", ""},
		} {
			if rec := a.do(token, tc.method, tc.path, tc.body); rec.Code != http.StatusForbidden {
				t.Errorf("an admin or a member, %s %s: %d %s, want 403", tc.method, tc.path, rec.Code, rec.Body)
			}
		}
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, acmePath + "/legal-holds"},
		{http.MethodGet, holdPath},
		{http.MethodPost, holdPath + "/releases"},
		// Acme's hold by Bob's own workspace's path: it isn't there.
		{http.MethodGet, globexPath + "/legal-holds/" + hold.ID.String()},
		{http.MethodPost, globexPath + "/legal-holds/" + hold.ID.String() + "/releases"},
	} {
		if rec := a.do(bob, tc.method, tc.path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("Bob, %s %s: %d %s, want 404", tc.method, tc.path, rec.Code, rec.Body)
		}
	}

	var list []tenants.LegalHold
	decodeJSON(t, a.do(alice, http.MethodGet, acmePath+"/legal-holds", ""), &list)
	if len(list) != 1 || list[0].ID != hold.ID {
		t.Errorf("Acme's holds: %+v, want its own alone", list)
	}
	// Releasing it: once, logged once; again, the same hold, nothing more.
	for range 2 {
		rec := a.do(alice, http.MethodPost, holdPath+"/releases", "")
		var released tenants.LegalHold
		decodeJSON(t, rec, &released)
		if rec.Code != http.StatusOK || released.InForce || released.ReleasedBy == nil ||
			*released.ReleasedBy != ps["Alice"].ID || released.ReleasedAt == nil {
			t.Errorf("releasing: %d %+v", rec.Code, released)
		}
	}
	for state, want := range map[string]int{"in_force": 0, "released": 1, "": 1} {
		decodeJSON(t, a.do(alice, http.MethodGet, acmePath+"/legal-holds?state="+state, ""), &list)
		if len(list) != want {
			t.Errorf("Acme's holds, state %q: %d, want %d", state, len(list), want)
		}
	}
	if got := a.securityEvents(alice, acmePath+"/security-events"); strings.Join(actions(got), " ") !=
		securitylog.LegalHoldReleased+" "+securitylog.LegalHoldPlaced {
		t.Errorf("Acme's log: %v, want the hold placed, then released", actions(got))
	}
	if got := a.securityEvents(bob, globexPath+"/security-events"); strings.Join(actions(got), " ") !=
		securitylog.LegalHoldPlaced {
		t.Errorf("Globex's log: %v, want its own hold alone", actions(got))
	}
}

// A retried placing, with its Idempotency-Key, is the same hold, placed once; releasing asks for a recent sign-in.
func TestPlacingAHoldTwiceWithAKeyPlacesOne(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	alice := ps["Alice"].Token
	var first string
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/workspaces/"+acme.ID.String()+"/legal-holds",
			strings.NewReader(`{"name":"Everything","reason":"A subpoena."}`))
		req.RemoteAddr = "[" + a.client + "]:40000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+alice)
		req.Header.Set(idempotency.Header, "hold-once")
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("placing: %d %s", rec.Code, rec.Body)
		}
		if first == "" {
			first = rec.Body.String()
		} else if rec.Body.String() != first || rec.Header().Get(idempotency.ReplayedHeader) != "true" {
			t.Errorf("the retry: %s %v, want the first answer, replayed", rec.Body, rec.Header())
		}
	}
	var list []tenants.LegalHold
	decodeJSON(t, a.do(alice, http.MethodGet, "/workspaces/"+acme.ID.String()+"/legal-holds", ""), &list)
	if len(list) != 1 {
		t.Fatalf("holds: %d, want 1", len(list))
	}
	a.staleSession(alice)
	rec := a.do(alice, http.MethodPost, "/workspaces/"+acme.ID.String()+"/legal-holds/"+list[0].ID.String()+
		"/releases", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("releasing from a session an hour old: %d %s, want 401", rec.Code, rec.Body)
	}
}

// A legal hold keeps its workspace: its owner can't delete it, nor can its only member delete their account with it,
// until the hold is released. Another workspace, held by nothing, is deleted as ever.
func TestALegalHoldKeepsItsWorkspace(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, bob := ps["Alice"], ps["Bob"]
	hold := a.placeHold(alice.Token, acme, `{"name":"Everything","reason":"A subpoena."}`)
	a.placeHold(bob.Token, globex, `{"name":"Deliveries","reason":"An audit.","kinds":["webhook_deliveries"]}`)

	if rec := a.do(alice.Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"?confirm="+acme.Slug, ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "legal hold") {
		t.Errorf("deleting held Acme: %d %s, want 409", rec.Code, rec.Body)
	}
	if got := outcomes(a.deletionCheck(alice.Token)); got[acme.ID.String()] != tenantsclient.OutcomeHeld {
		t.Errorf("Alice's deletion check: %v, want Acme held", got)
	}
	if d := a.deletionCheck(alice.Token); d.Ready {
		t.Error("Alice's deletion is ready, with her only workspace held")
	}
	if rec := a.deleteAccount(alice.Token, alice.Email); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "legal hold") {
		t.Errorf("deleting Alice's account: %d %s, want 409 naming the hold", rec.Code, rec.Body)
	}
	// Globex's hold is on deliveries, but it keeps the workspace all the same: deleting it would delete them.
	if rec := a.do(bob.Token, http.MethodDelete, "/workspaces/"+globex.ID.String()+"?confirm="+globex.Slug, ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting Globex, held for its deliveries: %d %s, want 409", rec.Code, rec.Body)
	}

	if rec := a.do(alice.Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/legal-holds/"+hold.ID.String()+
		"/releases", ""); rec.Code != http.StatusOK {
		t.Fatalf("releasing: %d %s", rec.Code, rec.Body)
	}
	if got := outcomes(a.deletionCheck(alice.Token)); got[acme.ID.String()] != tenantsclient.OutcomeDeleted {
		t.Errorf("Alice's deletion check, released: %v, want Acme deleted with her", got)
	}
	if rec := a.do(alice.Token, http.MethodDelete, "/workspaces/"+acme.ID.String()+"?confirm="+acme.Slug, ""); rec.Code != http.StatusNoContent {
		t.Errorf("deleting Acme, released: %d %s", rec.Code, rec.Body)
	}
}

// Deleting an account makes the job that removes its log once it's past its time: 91 days on, since nobody can read it
// meanwhile and the install's walk over people no longer finds them.
func TestADeletedAccountsLogIsForgotten(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	alice := ps["Alice"]
	if rec := a.deleteAccount(alice.Token, alice.Email); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting Alice's account: %d %s", rec.Code, rec.Body)
	}
	var days float64
	if err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT extract(epoch FROM run_at - now()) / 86400 FROM identity.jobs
			WHERE kind = 'identity.forget_log' AND key = $1 AND status = 'queued'`, alice.ID.UUID().String()).
			Scan(&days)
	}); err != nil {
		t.Fatalf("Alice's log's job: %v", err)
	}
	if days < 90.9 || days > 91.1 {
		t.Errorf("Alice's log goes in %.2f days, want 91", days)
	}
}
