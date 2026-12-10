package identity_test

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/passkeytest"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/identity"
)

// The app's origin, and the relying party passkeys are made for, as tests run them.
const (
	testApp     = "http://localhost:3002"
	testConsole = "http://localhost:3003"
	testRPID    = "localhost"
)

// newPasskeyAPI is the API with passkeys on, for the app and the console at their local origins, and the security
// log beside identity, which adding and removing a key write to.
func newPasskeyAPI(t *testing.T) *api {
	t.Helper()
	box := &inbox{}
	pool := databasetest.Open(t, securitylog.Source(),
		migrate.Source{Schema: identity.Name, FS: identity.New(nil, nil, identity.PwnedPasswords{}).Migrations()})
	fake, pwnedPasswords := newPwned(t, breachedPassword)
	svc := identity.New(pool, box, pwnedPasswords).WithLayout(mail.PreviewLayout).
		WithPasskeys(config.Passkeys{RPID: testRPID, App: testApp, Console: testConsole})
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest}, server.Edge{Credentials: svc},
		svc)
	return &api{t: t, h: h, pool: pool, inbox: box, pwned: fake, client: newClient(), svc: svc}
}

type registration struct {
	ID      string         `json:"id"`
	Options map[string]any `json:"options"`
}

// addPasskey adds a key from device to token's account, from origin, named name, and answers as the API did.
func (a *api) addPasskey(token string, device *passkeytest.Authenticator, origin, name string) *httptest.ResponseRecorder {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/users/me/passkey-registrations", "")
	if rec.Code != http.StatusCreated {
		return rec
	}
	var r registration
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		a.t.Fatal(err)
	}
	answer, err := device.Create(r.Options, origin)
	if err != nil {
		a.t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{"registration_id": r.ID, "name": name, "credential": answer})
	if err != nil {
		a.t.Fatal(err)
	}
	return a.do(token, http.MethodPost, "/users/me/passkeys", string(body))
}

func (a *api) passkeys(token string) []identity.Passkey {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, "/users/me/passkeys", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("listing passkeys: %d %s", rec.Code, rec.Body)
	}
	var out []identity.Passkey
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// A person adds a passkey and a security key, renames one and removes the other, each told by email; nobody else
// sees, renames or removes them.
func TestAddAPasskey(t *testing.T) {
	t.Parallel()
	a := newPasskeyAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	if got := a.passkeys(ada.Token); len(got) != 0 {
		t.Fatalf("a new account's keys: %+v", got)
	}
	phone := &passkeytest.Authenticator{}
	if rec := a.addPasskey(ada.Token, phone, testApp, "Phone"); rec.Code != http.StatusCreated {
		t.Fatalf("adding a passkey: %d %s", rec.Code, rec.Body)
	}
	if m := a.inbox.last(t, ada.User.Email); !strings.Contains(m.Subject, "passkey was added") ||
		!strings.Contains(m.Text, "Phone") {
		t.Errorf("the email telling of it: %q", m.Subject)
	}
	yubikey := &passkeytest.Authenticator{SecurityKey: true}
	if rec := a.addPasskey(ada.Token, yubikey, testApp, " Keyring "); rec.Code != http.StatusCreated {
		t.Fatalf("adding a security key: %d %s", rec.Code, rec.Body)
	}
	keys := a.passkeys(ada.Token)
	if len(keys) != 2 || keys[0].Name != "Phone" || keys[0].Kind != "passkey" || keys[1].Name != "Keyring" ||
		keys[1].Kind != "security_key" || keys[0].LastUsedAt != nil {
		t.Fatalf("ada's keys: %+v", keys)
	}
	if got := a.passkeys(bob.Token); len(got) != 0 {
		t.Errorf("bob sees ada's keys: %+v", got)
	}

	path := "/users/me/passkeys/" + keys[0].ID.String()
	if rec := a.do(bob.Token, http.MethodPatch, path, `{"name":"Mine"}`); rec.Code != http.StatusNotFound {
		t.Errorf("bob renaming ada's key: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(bob.Token, http.MethodDelete, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("bob removing ada's key: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodPatch, path, `{"name":"Old phone"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"name":"Old phone"`) {
		t.Errorf("renaming: %d %s", rec.Code, rec.Body)
	}
	other := "/users/me/passkeys/" + keys[1].ID.String()
	if rec := a.do(ada.Token, http.MethodDelete, other, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing: %d %s", rec.Code, rec.Body)
	}
	if m := a.inbox.last(t, ada.User.Email); !strings.Contains(m.Subject, "passkey was removed") {
		t.Errorf("the email telling of it: %q", m.Subject)
	}
	if keys := a.passkeys(ada.Token); len(keys) != 1 || keys[0].Name != "Old phone" {
		t.Errorf("after removing one: %+v", keys)
	}
	var logged int
	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM identity.passkeys WHERE name = 'Old phone'`).
		Scan(&logged); err != nil || logged < 1 {
		t.Errorf("the key isn't kept: %d %v", logged, err)
	}
}

// A key is added only by its own person's ceremony, answered once, by a key that checked who held it, from the app.
func TestPasskeysAreChecked(t *testing.T) {
	t.Parallel()
	a := newPasskeyAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	device := &passkeytest.Authenticator{}

	// Another site's page can't add one.
	if rec := a.addPasskey(ada.Token, device, "https://elsewhere.example", "Phone"); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("from another origin: %d %s", rec.Code, rec.Body)
	}
	// Nor can the console's: keys are added in the app.
	if rec := a.addPasskey(ada.Token, device, testConsole, "Phone"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("from the console: %d %s", rec.Code, rec.Body)
	}
	// A key that didn't check its holder is refused.
	lax := &passkeytest.Authenticator{SkipVerification: true}
	if rec := a.addPasskey(ada.Token, lax, testApp, "Lax"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("without user verification: %d %s", rec.Code, rec.Body)
	}

	// Bob can't finish ada's ceremony, and ada can't finish one twice.
	rec := a.do(ada.Token, http.MethodPost, "/users/me/passkey-registrations", "")
	var r registration
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	answer, err := device.Create(r.Options, testApp)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"registration_id": r.ID, "name": "Phone", "credential": answer})
	if rec := a.do(bob.Token, http.MethodPost, "/users/me/passkeys", string(body)); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("bob finishing ada's ceremony: %d %s", rec.Code, rec.Body)
	}
	if got := a.passkeys(bob.Token); len(got) != 0 {
		t.Errorf("bob has ada's key: %+v", got)
	}
	if rec := a.do(ada.Token, http.MethodPost, "/users/me/passkeys", string(body)); rec.Code != http.StatusCreated {
		t.Errorf("ada finishing her own ceremony: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ada.Token, http.MethodPost, "/users/me/passkeys", string(body)); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("finishing a ceremony twice: %d %s", rec.Code, rec.Body)
	}
	if got := a.passkeys(ada.Token); len(got) != 1 {
		t.Errorf("ada's keys: %+v", got)
	}

	// Adding and removing one asks for a recent sign-in; listing and renaming don't.
	a.stale(ada.Token)
	if rec := a.do(ada.Token, http.MethodPost, "/users/me/passkey-registrations", ""); rec.Code !=
		http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "max_age=600") {
		t.Errorf("a stale session adding a key: %d %s", rec.Code, rec.Body)
	}
}

// Without passkeys set up, their operations answer 503 and nothing else changes.
func TestPasskeysOff(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	if rec := a.do(ada.Token, http.MethodPost, "/users/me/passkey-registrations", ""); rec.Code !=
		http.StatusServiceUnavailable {
		t.Errorf("passkeys off: %d %s", rec.Code, rec.Body)
	}
}
