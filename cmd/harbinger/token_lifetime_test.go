package main

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
)

// A workspace's maximum token lifetime: its owners alone set it; a token made to work longer, or forever, is 403 in
// that workspace, saying the policy, whether it's the workspace's own or a member's, and works in every other workspace
// as before. Nothing is revoked: lifting the policy lets it back in. A session isn't a token, and isn't held to it. The
// workspace's own tokens can't be made past it.
func TestMaxTokenLifetime(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}, {Workspace: globex, Role: auth.RoleMember}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice := ps["Alice"].Token
	acmeMembers, globexMembers := "/workspaces/"+acme.ID.String()+"/members", "/workspaces/"+globex.ID.String()+"/members"

	pat := func(expires string) string {
		t.Helper()
		rec := a.do(alice, http.MethodPost, "/personal-access-tokens",
			`{"name":"Script","scopes":["members:read"],"expires_at":`+expires+`}`)
		var out struct {
			Token string `json:"token"`
		}
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("making Alice's token: %d %s", rec.Code, rec.Body)
		}
		return out.Token
	}
	in := func(days int) string {
		return `"` + time.Now().Add(time.Duration(days)*24*time.Hour).UTC().Format(time.RFC3339) + `"`
	}
	forever, longPAT, shortPAT := pat("null"), pat(in(90)), pat(in(7))
	_, longHBW := a.makeToken(alice, acme, "Before the policy", "members:read") // 30 days

	// Only an owner sets it, within 1 to 366 days.
	if code, _ := a.patchWorkspace(ps["Carol"].Token, acme, `{"max_token_lifetime_days":7}`); code != http.StatusForbidden {
		t.Errorf("Carol, an admin, setting it: %d, want 403", code)
	}
	for _, bad := range []string{"0", "367"} {
		if code, _ := a.patchWorkspace(alice, acme, `{"max_token_lifetime_days":`+bad+`}`); code != http.StatusUnprocessableEntity {
			t.Errorf("setting it to %s days: %d, want 422", bad, code)
		}
	}
	if code, w := a.patchWorkspace(alice, acme, `{"max_token_lifetime_days":7}`); code != http.StatusOK ||
		w.MaxTokenLifetimeDays == nil || *w.MaxTokenLifetimeDays != 7 {
		t.Fatalf("Alice setting it to 7 days: %d %+v", code, w)
	}
	if got := a.bySlug(alice, acme.Slug); len(got) != 1 || got[0].MaxTokenLifetimeDays == nil {
		t.Errorf("Acme, listed: %+v, want its policy", got)
	}
	if got := a.bySlug(alice, globex.Slug); len(got) != 1 || got[0].MaxTokenLifetimeDays != nil {
		t.Errorf("Globex, listed: %+v, want none", got)
	}

	for name, token := range map[string]string{"never expiring": forever, "90-day": longPAT, "Acme's 30-day": longHBW.Token} {
		rec := a.do(token, http.MethodGet, acmeMembers, "")
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "policy") ||
			!strings.Contains(rec.Body.String(), "7 days") {
			t.Errorf("a %s token in Acme: %d %s, want 403 naming the policy", name, rec.Code, rec.Body)
		}
	}
	for name, token := range map[string]string{"never expiring": forever, "90-day": longPAT, "7-day": shortPAT} {
		if rec := a.do(token, http.MethodGet, globexMembers, ""); rec.Code != http.StatusOK {
			t.Errorf("a %s token in Globex, with no policy: %d", name, rec.Code)
		}
	}
	if rec := a.do(shortPAT, http.MethodGet, acmeMembers, ""); rec.Code != http.StatusOK {
		t.Errorf("a 7-day token in Acme: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(alice, http.MethodGet, acmeMembers, ""); rec.Code != http.StatusOK {
		t.Errorf("Alice's session in Acme: %d", rec.Code)
	}

	// Acme's own tokens are made within it, or not at all.
	path := "/workspaces/" + acme.ID.String() + "/access-tokens"
	for _, expires := range []string{"null", in(30)} {
		rec := a.do(alice, http.MethodPost, path, `{"name":"Long","scopes":["members:read"],"expires_at":`+expires+`}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "maximum token lifetime") {
			t.Errorf("making one of Acme's tokens expiring %s: %d %s, want 422", expires, rec.Code, rec.Body)
		}
	}
	rec := a.do(alice, http.MethodPost, path, `{"name":"Short","scopes":["members:read"],"expires_at":`+in(7)+`}`)
	var short madeToken
	if rec.Code != http.StatusCreated {
		t.Fatalf("making one within it: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &short)
	if rec := a.do(short.Token, http.MethodGet, acmeMembers, ""); rec.Code != http.StatusOK {
		t.Errorf("Acme's 7-day token: %d %s", rec.Code, rec.Body)
	}

	// Lifted, every token works again: nothing was revoked.
	if code, w := a.patchWorkspace(alice, acme, `{"max_token_lifetime_days":null}`); code != http.StatusOK ||
		w.MaxTokenLifetimeDays != nil {
		t.Fatalf("lifting it: %d %+v", code, w)
	}
	for name, token := range map[string]string{"never expiring": forever, "90-day": longPAT, "Acme's 30-day": longHBW.Token} {
		if rec := a.do(token, http.MethodGet, acmeMembers, ""); rec.Code != http.StatusOK {
			t.Errorf("a %s token in Acme, the policy lifted: %d %s", name, rec.Code, rec.Body)
		}
	}

	// Each change is in Acme's security log, and nothing of it in Globex's.
	if got := a.workspaceLog(acme.ID.UUID())[securitylog.TokenLifetimeChanged]; got != 2 {
		t.Errorf("Acme's log: %d changes, want 2", got)
	}
	if got := a.workspaceLog(globex.ID.UUID())[securitylog.TokenLifetimeChanged]; got != 0 {
		t.Errorf("Globex's log: %d changes, want none", got)
	}
}
