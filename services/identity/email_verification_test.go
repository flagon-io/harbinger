package identity_test

import (
	"crypto/sha256"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/services/identity"
)

func (a *api) verify(token, id, code string) (*httptest.ResponseRecorder, identity.Email) {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/users/me/emails/"+id+"/verifications", `{"code":"`+code+`"}`)
	var e identity.Email
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec, e
}

func (a *api) resend(token, id string) *httptest.ResponseRecorder {
	a.t.Helper()
	client := *a
	client.client = newClient()
	return client.do(token, http.MethodPost, "/users/me/emails/"+id+"/verification-codes", "")
}

// sentLongAgo makes an address's code look sent long enough ago for another.
func (a *api) sentLongAgo(id string) {
	a.t.Helper()
	if _, err := a.pool.Exec(a.t.Context(), `UPDATE identity.unverified_emails
		SET code_sent_at = now() - interval '2 minutes' WHERE id = $1`, stored(id)); err != nil {
		a.t.Fatal(err)
	}
}

func otherCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

// The code sent to an added address verifies it: then it's listed as verified, signs its person in, and verifying it
// again answers the same. Nobody else can verify it.
func TestVerifyAnAddress(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	work := address("ada-work")
	_, added := a.addEmail(ada.Token, work, nil)
	code := a.inbox.code(t, work)

	if rec, _ := a.verify(bob.Token, added.ID.String(), code); rec.Code != http.StatusNotFound {
		t.Errorf("bob verifying ada's address: %d, want 404", rec.Code)
	}
	if rec, _ := a.verify(ada.Token, added.ID.String(), otherCode(code)); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), `"code"`) {
		t.Errorf("a wrong code: %d %s, want 422 on code", rec.Code, rec.Body)
	}
	rec, verified := a.verify(ada.Token, added.ID.String(), code)
	if rec.Code != http.StatusOK || verified.ID != added.ID || verified.VerifiedAt == nil || verified.IsPrimary {
		t.Fatalf("the code: %d %s", rec.Code, rec.Body)
	}
	if again, _ := a.verify(ada.Token, added.ID.String(), otherCode(code)); again.Code != http.StatusOK {
		t.Errorf("verifying it again: %d %s, want 200", again.Code, again.Body)
	}
	if list := a.emails(ada.Token); len(list) != 2 || list[1].VerifiedAt == nil {
		t.Errorf("her addresses: %+v", list)
	}
	a.askCode(work)
	if rec, s := a.signIn(work, a.inbox.code(t, work)); rec.Code != http.StatusCreated || s.User.ID != ada.User.ID ||
		len(s.User.Emails) != 2 {
		t.Errorf("signing in by the verified address: %d %s, want ada", rec.Code, rec.Body)
	}
	if rec, _ := a.addEmail(bob.Token, work, nil); rec.Code != http.StatusCreated || a.inbox.count(work) != 3 ||
		!strings.Contains(a.inbox.last(t, work).Subject, "tried to add") {
		t.Errorf("bob adding ada's verified address: %d, %d emails to it", rec.Code, a.inbox.count(work))
	}
}

// A verification code works for CodeAttempts tries: after them, even the right one fails, until a new one is sent,
// at most one a minute.
func TestVerificationCodesAreHardToGuess(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	work := address("ada-work")
	_, added := a.addEmail(ada.Token, work, nil)
	code := a.inbox.code(t, work)
	for range identity.CodeAttempts {
		a.verify(ada.Token, added.ID.String(), otherCode(code))
	}
	if rec, _ := a.verify(ada.Token, added.ID.String(), code); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("the right code after %d wrong: %d, want 422", identity.CodeAttempts, rec.Code)
	}

	rec := a.resend(ada.Token, added.ID.String())
	wait, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if rec.Code != http.StatusTooManyRequests || err != nil || wait < 1 || wait > 60 {
		t.Errorf("a new code at once: %d %q, want 429 within a minute", rec.Code, rec.Header().Get("Retry-After"))
	}
	a.sentLongAgo(added.ID.String())
	if rec := a.resend(ada.Token, added.ID.String()); rec.Code != http.StatusAccepted {
		t.Fatalf("a new code a minute on: %d %s", rec.Code, rec.Body)
	}
	fresh := a.inbox.code(t, work)
	if fresh != code {
		if rec, _ := a.verify(ada.Token, added.ID.String(), code); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("the old code: %d, want 422", rec.Code)
		}
	}
	if rec, _ := a.verify(ada.Token, added.ID.String(), fresh); rec.Code != http.StatusOK {
		t.Errorf("the new code: %d %s", rec.Code, rec.Body)
	}
	if rec := a.resend(ada.Token, added.ID.String()); rec.Code != http.StatusNotFound {
		t.Errorf("a code for a verified address: %d, want 404", rec.Code)
	}
}

// An address another account has verified is never verified here, even by the right code, and a new code for it
// sends nothing.
func TestAnotherAccountsAddressNeverVerifies(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	_, added := a.addEmail(ada.Token, bob.User.Email, nil)
	sum := sha256.Sum256([]byte(strings.ToLower(bob.User.Email) + "\x00123456"))
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.unverified_emails SET code_hash = $1 WHERE id = $2`,
		sum[:], added.ID); err != nil {
		t.Fatal(err)
	}
	if rec, _ := a.verify(ada.Token, added.ID.String(), "123456"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("the right code for bob's address: %d %s, want 422", rec.Code, rec.Body)
	}
	a.sentLongAgo(added.ID.String())
	before := a.inbox.count(bob.User.Email)
	if rec := a.resend(ada.Token, added.ID.String()); rec.Code != http.StatusAccepted || a.inbox.count(bob.User.Email) != before {
		t.Errorf("a new code for bob's address: %d, %d sent", rec.Code, a.inbox.count(bob.User.Email)-before)
	}
	if rec := a.resend(bob.Token, added.ID.String()); rec.Code != http.StatusNotFound {
		t.Errorf("bob asking for a code for ada's address: %d, want 404", rec.Code)
	}
}

// A verified address can be made primary: the one before is told, and every token is revoked. One not verified is
// 409, another's 404, and is_primary can only be set true.
func TestMakeAnAddressPrimary(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	_, token := a.makeToken(ada.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil)
	_, bobs := a.makeToken(bob.Token, `{"name":"x","scopes":["user:read"],"expires_at":null}`, nil)
	work := address("ada-work")
	_, added := a.addEmail(ada.Token, work, nil)
	patch := func(token, id, body string) *httptest.ResponseRecorder {
		return a.doWith(http.Header{"Content-Type": {"application/merge-patch+json"}}, token, http.MethodPatch,
			"/users/me/emails/"+id, body)
	}

	if rec := patch(ada.Token, added.ID.String(), `{"is_primary":true}`); rec.Code != http.StatusConflict {
		t.Errorf("an unverified address: %d %s, want 409", rec.Code, rec.Body)
	}
	a.verify(ada.Token, added.ID.String(), a.inbox.code(t, work))
	if rec := patch(bob.Token, added.ID.String(), `{"is_primary":true}`); rec.Code != http.StatusNotFound {
		t.Errorf("bob: %d, want 404", rec.Code)
	}
	for _, body := range []string{`{"is_primary":false}`, `{"is_primary":null}`} {
		if rec := patch(ada.Token, added.ID.String(), body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", body, rec.Code)
		}
	}
	before := a.inbox.count(ada.User.Email)
	rec := patch(ada.Token, added.ID.String(), `{"is_primary":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"is_primary":true`) {
		t.Fatalf("making it primary: %d %s", rec.Code, rec.Body)
	}
	if a.inbox.count(ada.User.Email) != before+1 || !strings.Contains(a.inbox.last(t, ada.User.Email).Text, work) {
		t.Errorf("the old primary's email: %d sent", a.inbox.count(ada.User.Email)-before)
	}
	if me := a.do(ada.Token, http.MethodGet, "/users/me", ""); !strings.Contains(me.Body.String(), `"email":"`+work+`"`) {
		t.Errorf("/users/me: %s", me.Body)
	}
	if list := a.emails(ada.Token); len(list) != 2 || list[0].ID != added.ID || list[1].IsPrimary {
		t.Errorf("her addresses: %+v", list)
	}
	if rec := a.do(token.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("her token: %d, want 401", rec.Code)
	}
	if rec := a.do(bobs.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("bob's token: %d, want 200", rec.Code)
	}
	again := a.inbox.count(ada.User.Email)
	if rec := patch(ada.Token, added.ID.String(), `{"is_primary":true}`); rec.Code != http.StatusOK ||
		a.inbox.count(ada.User.Email) != again {
		t.Errorf("making the primary primary: %d, %d emails", rec.Code, a.inbox.count(ada.User.Email)-again)
	}

	a.stale(ada.Token)
	if rec := patch(ada.Token, added.ID.String(), `{"is_primary":true}`); rec.Code != http.StatusUnauthorized ||
		rec.Header().Get("WWW-Authenticate") != httpapi.RecentSignInChallenge {
		t.Errorf("by a session an hour old: %d, want 401 asking for a sign-in", rec.Code)
	}
}
