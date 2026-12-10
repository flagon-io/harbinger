package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
)

// addEmail adds an address by session, from a client of its own (the client limit on codes isn't what's tested), and
// returns the answer and the address it added.
func (a *api) addEmail(token, email string, header http.Header) (*httptest.ResponseRecorder, identity.Email) {
	a.t.Helper()
	client := *a
	client.client = newClient()
	rec := client.doWith(header, token, http.MethodPost, "/users/me/emails", `{"email":"`+email+`"}`)
	var e identity.Email
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec, e
}

func (a *api) emails(token string) []identity.Email {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/users/me/emails", "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "[") {
		a.t.Fatalf("listing addresses: %d %s, want 200 and a bare list", rec.Code, rec.Body)
	}
	var list []identity.Email
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		a.t.Fatal(err)
	}
	return list
}

// An address added waits to be verified: it's listed after the primary with no verified_at, a code goes to it, and
// the primary is told. Until it's verified it signs nobody into the account: its owner signing in by it gets an
// account of their own, and the wait is cleared.
func TestAddAnAddress(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	work := address("ada-work")
	rec, added := a.addEmail(ada.Token, " "+work+" ", nil)
	if rec.Code != http.StatusCreated || added.Email != work || added.VerifiedAt != nil || added.IsPrimary ||
		rec.Header().Get("Location") != "/users/me/emails/"+added.ID.String() || !strings.Contains(rec.Body.String(),
		`"verified_at":null`) {
		t.Fatalf("adding an address: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if code := a.inbox.code(t, work); len(code) != 6 {
		t.Errorf("the code sent to %s: %q", work, code)
	}
	if m := a.inbox.last(t, ada.User.Email); !strings.Contains(m.Text, work) || !strings.Contains(m.Subject, "added") {
		t.Errorf("the primary's email: %s\n%s", m.Subject, m.Text)
	}
	list := a.emails(ada.Token)
	if len(list) != 2 || !list[0].IsPrimary || list[0].VerifiedAt == nil || list[1].ID != added.ID {
		t.Errorf("her addresses: %+v", list)
	}
	if me := a.do(ada.Token, http.MethodGet, "/users/me", ""); strings.Contains(me.Body.String(), work) {
		t.Errorf("/users/me lists an address that isn't verified: %s", me.Body)
	}
	for _, again := range []string{work, strings.ToUpper(work), ada.User.Email} {
		if rec, _ := a.addEmail(ada.Token, again, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("adding %s again: %d %s, want 422", again, rec.Code, rec.Body)
		}
	}

	if rec, _ := a.passwordSignIn(work, "any password at all, really"); rec.Code != http.StatusUnauthorized {
		t.Errorf("a password by the unverified address: %d, want 401", rec.Code)
	}
	a.askCode(work)
	rec, owner := a.signIn(work, a.inbox.code(t, work))
	if rec.Code != http.StatusCreated || owner.User.ID == ada.User.ID {
		t.Fatalf("signing in by the unverified address: %d %s, want an account of its own", rec.Code, rec.Body)
	}
	if list := a.emails(ada.Token); len(list) != 1 {
		t.Errorf("ada's addresses once another proved hers: %+v", list)
	}
}

// An address another account has verified is answered as any other, and nobody can tell: no code goes to it, its
// owner is told someone tried, and it can't be verified.
func TestAddingAnotherAccountsAddress(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	before := a.inbox.count(bob.User.Email)
	rec, added := a.addEmail(ada.Token, bob.User.Email, nil)
	if rec.Code != http.StatusCreated || added.VerifiedAt != nil || added.Email != bob.User.Email {
		t.Fatalf("adding bob's address: %d %s, want 201 as any other", rec.Code, rec.Body)
	}
	if a.inbox.count(bob.User.Email) != before+1 {
		t.Fatalf("%d emails to bob, want 1", a.inbox.count(bob.User.Email)-before)
	}
	if m := a.inbox.last(t, bob.User.Email); !strings.Contains(m.Subject, "tried to add") ||
		strings.Contains(m.Text, ada.User.Email) || a.inbox.code(t, bob.User.Email) != "" {
		t.Errorf("bob's email: %s\n%s, want a notice with no code and nothing of ada", m.Subject, m.Text)
	}
	if list := a.emails(ada.Token); len(list) != 2 || list[1].VerifiedAt != nil {
		t.Errorf("ada's addresses: %+v", list)
	}
	if list := a.emails(bob.Token); len(list) != 1 || list[0].Email != bob.User.Email {
		t.Errorf("bob's addresses: %+v", list)
	}
}

// A person has at most EmailsPerUser addresses, verified or not.
func TestAddressesAreLimited(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	for i := 1; i < identity.EmailsPerUser; i++ {
		if rec, _ := a.addEmail(ada.Token, address("more"), nil); rec.Code != http.StatusCreated {
			t.Fatalf("address %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	if rec, _ := a.addEmail(ada.Token, address("one-too-many"), nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("address %d: %d %s, want 422", identity.EmailsPerUser+1, rec.Code, rec.Body)
	}
	if page := a.do(ada.Token, http.MethodGet, "/users/me/emails?limit=4", ""); page.Code != http.StatusOK ||
		!strings.Contains(page.Header().Get("Link"), `rel="next"`) {
		t.Errorf("a page of 4: %d %q", page.Code, page.Header().Get("Link"))
	}
}

// Adding an address asks for a recent sign-in and a session; a retry with its Idempotency-Key sends nothing more.
func TestAddingAnAddressIsGuarded(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	reader, _ := a.plantToken(ada.User.ID.String(), []string{"user:read"}, nil)
	if list := a.emails(reader); len(list) != 1 {
		t.Errorf("listing by a token holding user:read: %+v", list)
	}
	if rec, _ := a.addEmail(reader, address("ada-work"), nil); rec.Code != http.StatusForbidden {
		t.Errorf("adding by a token: %d, want 403", rec.Code)
	}

	work := address("ada-work")
	key := http.Header{"Idempotency-Key": {"add-" + ada.User.ID.String()}}
	first, _ := a.addEmail(ada.Token, work, key)
	again, _ := a.addEmail(ada.Token, work, key)
	if first.Code != http.StatusCreated || again.Code != http.StatusCreated ||
		again.Header().Get("Idempotent-Replayed") != "true" || a.inbox.count(work) != 1 {
		t.Errorf("a retry: %d, %d %q, %d codes sent", first.Code, again.Code,
			again.Header().Get("Idempotent-Replayed"), a.inbox.count(work))
	}

	a.stale(ada.Token)
	if rec, _ := a.addEmail(ada.Token, address("ada-late"), nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("adding by a session an hour old: %d, want 401", rec.Code)
	}
}

// Removing an address takes it off the person's list, never their primary (409) and never another person's.
func TestRemoveAnAddress(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	_, work := a.addEmail(ada.Token, address("ada-work"), nil)
	primary := a.emails(ada.Token)[0]

	if rec := a.do(ada.Token, http.MethodDelete, "/users/me/emails/"+primary.ID.String(), ""); rec.Code != http.StatusConflict {
		t.Errorf("removing her primary: %d %s, want 409", rec.Code, rec.Body)
	}
	for _, id := range []string{work.ID.String(), primary.ID.String(), typeid.EmailID(uuid.NewV7()).String()} {
		if rec := a.do(bob.Token, http.MethodDelete, "/users/me/emails/"+id, ""); rec.Code != http.StatusNoContent {
			t.Errorf("bob removing %s: %d, want 204", id, rec.Code)
		}
	}
	// What isn't an address's ID is refused: 422.
	for _, id := range []string{"not-an-id", uuid.NewV7().String(), typeid.UserID(work.ID.UUID()).String()} {
		if rec := a.do(bob.Token, http.MethodDelete, "/users/me/emails/"+id, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("bob removing %s: %d, want 422", id, rec.Code)
		}
	}
	if list := a.emails(ada.Token); len(list) != 2 {
		t.Fatalf("ada's addresses after bob tried: %+v", list)
	}
	for range 2 {
		if rec := a.do(ada.Token, http.MethodDelete, "/users/me/emails/"+work.ID.String(), ""); rec.Code != http.StatusNoContent {
			t.Errorf("removing her other address: %d %s, want 204", rec.Code, rec.Body)
		}
	}
	if list := a.emails(ada.Token); len(list) != 1 || list[0].ID != primary.ID {
		t.Errorf("her addresses: %+v", list)
	}
}
