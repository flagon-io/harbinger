package identity_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/seed"
)

// Making a token emails the person's primary address its name, its scopes and when, with what to do if it wasn't
// them, and never the token; a retry, replayed, sends nothing more.
func TestMakingATokenSendsWord(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	before := a.inbox.count(ada.User.Email)
	key := http.Header{"Idempotency-Key": {"tell-" + ada.User.ID.String()}}
	body := `{"name":"Nightly backup","scopes":["workspaces:read","user:read"],"expires_at":null}`
	rec, made := a.makeToken(ada.Token, body, key)
	if rec.Code != http.StatusCreated {
		t.Fatalf("making a token: %d %s", rec.Code, rec.Body)
	}
	a.makeToken(ada.Token, body, key)
	if n := a.inbox.count(ada.User.Email) - before; n != 1 {
		t.Fatalf("%d emails, want 1", n)
	}
	m := a.inbox.last(t, ada.User.Email)
	for _, want := range []string{"Nightly backup", "user:read, workspaces:read", made.CreatedAt.Format("2006"),
		"Never: it works until it's revoked", "never expires is a risk", "revoke it", "change your password"} {
		if !strings.Contains(m.Subject+m.Text, want) {
			t.Errorf("the email doesn't say %q: %s\n%s", want, m.Subject, m.Text)
		}
	}
	if strings.Contains(m.Text, made.Token) || strings.Contains(m.Text, made.Token[4:20]) {
		t.Error("the email carries the token")
	}
}

// Setting a password revokes every personal access token of the person's, and nobody else's.
func TestSettingAPasswordRevokesTokens(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts := seededAccounts()
	a.seed(seed.Missing, accounts)
	ada, bob := accounts[0], accounts[1]
	var tokens []string
	for _, acct := range []seed.Account{ada, bob} {
		_, s := a.passwordSignIn(acct.Email, acct.Password)
		_, made := a.makeToken(s.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil)
		if made.Token == "" {
			t.Fatalf("making %s's token", acct.Name)
		}
		tokens = append(tokens, made.Token)
	}

	a.seed(seed.Reset, accounts[:1]) // sets ada's password again
	if rec := a.do(tokens[0], http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("ada's token after her password was set: %d, want 401", rec.Code)
	}
	if rec := a.do(tokens[1], http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("bob's token after ada's password was set: %d, want 200", rec.Code)
	}
	var revoked bool
	if err := a.pool.QueryRow(t.Context(), `SELECT bool_and(revoked_at IS NOT NULL)
		FROM identity.personal_access_tokens WHERE user_id = $1`, ada.ID).Scan(&revoked); err != nil || !revoked {
		t.Errorf("ada's tokens revoked, rows kept: %v (%v)", revoked, err)
	}
}
