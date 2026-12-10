package identity_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/passkeytest"
)

// operatorAct takes an action as the operator signed in with token, confirmed with their key.
func (a *api) operatorAct(token string, key *passkeytest.Authenticator, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	h := http.Header{}
	h.Set(auth.ConfirmationHeader, a.confirm(token, key, testConsole, method, path, body))
	return a.doWith(h, token, method, path, body)
}

// operatorLog is how many entries of the operator log name operator, action and the person, since since.
func (a *api) operatorLog(operator, action, user string, since time.Time) int {
	a.t.Helper()
	var n int
	err := a.pool.QueryRow(context.Background(), `SELECT count(*) FROM securitylog.operator_events
		WHERE operator_id = $1::uuid AND action = $2 AND subjects->>'user_id' = $3 AND created_at >= $4`,
		operator, action, user, since).Scan(&n)
	if err != nil {
		a.t.Fatal(err)
	}
	return n
}

// mailTo is how many messages to address have this subject.
func (i *inbox) mailTo(address, subject string) int {
	i.mu.Lock()
	defer i.mu.Unlock()
	n := 0
	for _, m := range i.sent {
		if strings.EqualFold(m.To, address) && m.Subject == subject {
			n++
		}
	}
	return n
}

// Support finds a person by ID or by a whole address, never by part of one, and sees them with their addresses masked,
// their workspaces and their sessions; every read is in the operator log, never what was typed.
func TestOperatorsFindPeople(t *testing.T) {
	t.Parallel()
	a := newOperatorAPI(t, noGate)
	start := time.Now().Add(-time.Second)
	ada, key := a.keyed("ada")
	a.grant(ada.User.Email, auth.OperatorSupport)
	_, token := a.consoleSignIn(key, testConsole)
	bob := a.person("bob")
	bobID := bob.User.ID.String()

	search := func(q string) []map[string]any {
		t.Helper()
		rec := a.do(token, http.MethodGet, "/operator/people?q="+url.QueryEscape(q), "")
		if rec.Code != http.StatusOK {
			t.Fatalf("searching %q: %d %s", q, rec.Code, rec.Body)
		}
		var out []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, q := range []string{strings.ToUpper(bob.User.Email), bobID} {
		found := search(q)
		if len(found) != 1 || found[0]["id"] != bobID || found[0]["email"] != "b•••@example.test" ||
			fmt.Sprint(found[0]["locked"]) != "false" {
			t.Errorf("searching by %q: %v", q, found)
		}
		if strings.Contains(a.do(token, http.MethodGet, "/operator/people?q="+url.QueryEscape(q), "").Body.String(),
			bob.User.Email) {
			t.Errorf("a whole address in the search's answer")
		}
	}
	if found := search(bob.User.Email[:6]); len(found) != 0 {
		t.Errorf("part of an address finds: %v", found)
	}
	if found := search("nobody@example.test"); len(found) != 0 {
		t.Errorf("an address that's no one's: %v", found)
	}

	rec := a.do(token, http.MethodGet, "/operator/people/"+bobID, "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, bob.User.Email) || !strings.Contains(body, `"b•••@example.test"`) ||
		!strings.Contains(body, `"slug":"acme"`) || !strings.Contains(body, `"role":"owner"`) ||
		!strings.Contains(body, `"locked_at":null`) || !strings.Contains(body, `"passkeys":0`) {
		t.Errorf("bob, as support sees him: %d %s", rec.Code, body)
	}
	if rec := a.do(token, http.MethodGet, "/operator/people/user_00000000000000000000000000", ""); rec.Code != http.StatusNotFound {
		t.Errorf("someone who doesn't exist: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(token, http.MethodGet, "/operator/people/"+bobID+"/sessions", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sign_in_method":"email_code"`) ||
		strings.Contains(rec.Body.String(), "hbs_") {
		t.Errorf("bob's sessions: %d %s", rec.Code, rec.Body)
	}
	// A product session never reads people, however it's held.
	if rec := a.do(ada.Token, http.MethodGet, "/operator/people/"+bobID, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a product session reading a person: %d %s", rec.Code, rec.Body)
	}

	operator := ada.User.ID.UUID().String()
	if n := a.operatorLog(operator, "operator.search", bob.User.ID.UUID().String(), start); n != 4 {
		t.Errorf("the searches that found bob, in the operator log: %d", n)
	}
	if n := a.operatorLog(operator, "operator.person.viewed", bob.User.ID.UUID().String(), start); n != 1 {
		t.Errorf("viewing bob, in the operator log: %d", n)
	}
	var typed int
	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.operator_events
		WHERE operator_id = $1::uuid AND (reason LIKE '%example.test%' OR subjects::text LIKE '%example.test%')`,
		operator).Scan(&typed); err != nil || typed != 0 {
		t.Errorf("what was typed, in the operator log: %d %v", typed, err)
	}
}

// Support signs a person out and locks their account, each confirmed and with a reason; a locked account signs in
// nowhere and its sessions are gone; only an admin unlocks it. Each is in the operator log, the person's own security
// log, and an email to them.
func TestOperatorsLockPeople(t *testing.T) {
	t.Parallel()
	a := newOperatorAPI(t, noGate)
	start := time.Now().Add(-time.Second)
	ada, key := a.keyed("ada")
	a.grant(ada.User.Email, auth.OperatorSupport)
	_, token := a.consoleSignIn(key, testConsole)
	bob := a.person("bob")
	other := a.person("bob")
	people := "/operator/people/" + bob.User.ID.String()
	reason := `{"reason":"Ticket 4512: taken over"}`

	// A second session of his.
	a.askCode(bob.User.Email)
	_, again := a.signIn(bob.User.Email, a.inbox.code(t, bob.User.Email))
	sessions := a.do(token, http.MethodGet, people+"/sessions", "")
	var list []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(sessions.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("bob's two sessions: %s", sessions.Body)
	}
	if rec := a.do(token, http.MethodDelete, people+"/sessions/"+list[0].ID, reason); rec.Code != http.StatusUnauthorized {
		t.Errorf("ending a session without a confirmation: %d %s", rec.Code, rec.Body)
	}
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/sessions/"+list[0].ID, reason); rec.Code != http.StatusNoContent {
		t.Fatalf("ending one session: %d %s", rec.Code, rec.Body)
	}
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/sessions/"+list[0].ID, reason); rec.Code != http.StatusNotFound {
		t.Errorf("ending it again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/sessions", `{"reason":" "}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("without a reason: %d %s", rec.Code, rec.Body)
	}
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/sessions", reason); rec.Code != http.StatusNoContent {
		t.Fatalf("signing him out everywhere: %d %s", rec.Code, rec.Body)
	}
	for _, s := range []string{bob.Token, again.Token} {
		if rec := a.do(s, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("a session of his, after: %d", rec.Code)
		}
	}
	if a.inbox.mailTo(bob.User.Email, "You were signed out of Harbinger everywhere") != 1 {
		t.Error("bob wasn't told he was signed out")
	}

	// Locked: no sign-in, no session; another bob untouched.
	a.askCode(bob.User.Email)
	_, back := a.signIn(bob.User.Email, a.inbox.code(t, bob.User.Email))
	pat, _ := a.plantToken(bob.User.ID.String(), []string{"user:read"}, nil)
	if rec := a.operatorAct(token, key, http.MethodPost, people+"/locks", reason); rec.Code != http.StatusNoContent {
		t.Fatalf("locking him: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(back.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("his session, locked: %d", rec.Code)
	}
	if rec := a.do(pat, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("his token, locked: %d", rec.Code)
	}
	a.askCode(bob.User.Email)
	if rec, _ := a.signIn(bob.User.Email, a.inbox.code(t, bob.User.Email)); rec.Code != http.StatusForbidden {
		t.Errorf("signing in, locked: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(other.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("someone else, while bob is locked: %d", rec.Code)
	}
	if rec := a.do(token, http.MethodGet, people, ""); !strings.Contains(rec.Body.String(), `"locked_at":"`) {
		t.Errorf("bob, locked, as support sees him: %s", rec.Body)
	}
	if a.inbox.mailTo(bob.User.Email, "Your Harbinger account was locked") != 1 {
		t.Error("bob wasn't told his account was locked")
	}

	// Support can't unlock; an admin can, once.
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/locks/current", reason); rec.Code != http.StatusForbidden {
		t.Errorf("support unlocking: %d %s", rec.Code, rec.Body)
	}
	a.grant(ada.User.Email, auth.OperatorAdmin)
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/locks/current", reason); rec.Code != http.StatusNoContent {
		t.Fatalf("an admin unlocking: %d %s", rec.Code, rec.Body)
	}
	if rec := a.operatorAct(token, key, http.MethodDelete, people+"/locks/current", reason); rec.Code != http.StatusNotFound {
		t.Errorf("unlocking an account that isn't locked: %d %s", rec.Code, rec.Body)
	}
	a.askCode(bob.User.Email)
	if rec, _ := a.signIn(bob.User.Email, a.inbox.code(t, bob.User.Email)); rec.Code != http.StatusCreated {
		t.Errorf("signing in, unlocked: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(pat, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("his token, unlocked: %d", rec.Code)
	}

	operator, user := ada.User.ID.UUID().String(), bob.User.ID.UUID().String()
	for action, want := range map[string]int{"operator.person.sessions_revoked": 2, "operator.person.locked": 1,
		"operator.person.unlocked": 1} {
		if n := a.operatorLog(operator, action, user, start); n != want {
			t.Errorf("%s in the operator log: %d, want %d", action, n, want)
		}
	}
	var reasons int
	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.operator_events
		WHERE operator_id = $1::uuid AND reason = 'Ticket 4512: taken over'`, operator).Scan(&reasons); err != nil ||
		reasons != 4 {
		t.Errorf("the reasons kept: %d %v", reasons, err)
	}
	var byOperator int
	err := database.AsUser(t.Context(), a.pool, bob.User.ID.UUID(), func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM securitylog.user_events
			WHERE actor_operator_id = $1::uuid AND actor_user_id IS NULL
			  AND action IN ('account.sessions_revoked', 'account.locked', 'account.unlocked')`, operator).
			Scan(&byOperator)
	})
	if err != nil || byOperator != 4 {
		t.Errorf("in bob's own security log, by the operator: %d %v", byOperator, err)
	}
}
