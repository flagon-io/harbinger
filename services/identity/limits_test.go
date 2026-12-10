package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/identity"
)

// tooMany checks rec is the client limit's refusal: 429 in the API's error shape, with Retry-After.
func tooMany(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()
	var body struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	wait, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if rec.Code != http.StatusTooManyRequests || body.Message == "" || err != nil || wait < 1 ||
		wait > int(identity.ClientWindow.Seconds()) {
		t.Errorf("%s past the client's limit: %d, Retry-After %q, %s", what, rec.Code,
			rec.Header().Get("Retry-After"), rec.Body)
	}
}

func wrongCode(email string) string { return `{"email":"` + email + `","code":"000000"}` }

// One client may try to sign in only so often, whichever accounts it names, each of which is under its own limit;
// another client isn't held back by it.
func TestSignInsAreLimitedByClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for i := range identity.SignInsPerClient {
		if rec := a.do("", http.MethodPost, "/sessions", wrongCode(address("spray"))); rec.Code != http.StatusUnauthorized {
			t.Fatalf("try %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	tooMany(t, "a sign-in", a.do("", http.MethodPost, "/sessions", wrongCode(address("spray"))))

	// Another address in the same /64 is the same client.
	same := *a
	same.client = a.client[:len(a.client)-1] + "2"
	tooMany(t, "a sign-in from the same network", same.do("", http.MethodPost, "/sessions", wrongCode(address("spray"))))

	// Someone else, signing in for real, is not.
	b := newAPI(t)
	ada := address("ada")
	b.askCode(ada)
	if rec, _ := b.signIn(ada, b.inbox.code(t, ada)); rec.Code != http.StatusCreated {
		t.Errorf("another client signing in: %d %s", rec.Code, rec.Body)
	}
}

// One client may have only so many codes sent, by sign-up and sign-in together, whatever the addresses.
func TestCodesAreLimitedByClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for i := range identity.CodesPerClient {
		path, body := "/sign-in-codes", `{"email":"`+address("many")+`"}`
		if i%2 == 1 {
			path = "/sign-ups"
			body = `{"email":"` + address("many") + `","password":"correct horse battery staple","name":"Many"}`
		}
		if rec := a.do("", http.MethodPost, path, body); rec.Code != http.StatusAccepted {
			t.Fatalf("code %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	tooMany(t, "a code", a.do("", http.MethodPost, "/sign-in-codes", `{"email":"`+address("many")+`"}`))
	tooMany(t, "a sign-up", a.do("", http.MethodPost, "/sign-ups",
		`{"email":"`+address("many")+`","password":"correct horse battery staple","name":"Many"}`))
	a.inbox.mu.Lock()
	sent := len(a.inbox.sent)
	a.inbox.mu.Unlock()
	if sent != identity.CodesPerClient {
		t.Errorf("%d emails sent, want %d", sent, identity.CodesPerClient)
	}
}

// A client forging the header the app forwards people's addresses in buys nothing: without the internal token it's
// ignored, and the client is its connection. The app, with the token, is believed: each person it forwards is a
// client of their own.
func TestForwardedClientIsBelievedOnlyFromTheApp(t *testing.T) {
	t.Parallel()
	const token = "internal-token-0123456789abcdefghijkl"
	a := newAPIWith(t, config.Config{Env: config.EnvProduction, InternalToken: token})
	for i := range identity.SignInsPerClient + 1 {
		h := http.Header{}
		h.Set(server.ClientIPHeader, newClient()) // a different made-up person every time
		rec := a.doWith(h, "", http.MethodPost, "/sessions", wrongCode(address("forger")))
		if i < identity.SignInsPerClient && rec.Code != http.StatusUnauthorized {
			t.Fatalf("try %d: %d %s", i+1, rec.Code, rec.Body)
		}
		if i == identity.SignInsPerClient {
			tooMany(t, "a sign-in with a forged forwarded address", rec)
		}
	}

	app := newAPIWith(t, config.Config{Env: config.EnvProduction, InternalToken: token}) // a connection of its own
	person := newClient()
	for i := range identity.SignInsPerClient + 1 {
		h := http.Header{}
		h.Set(server.InternalTokenHeader, token)
		h.Set(server.ClientIPHeader, person)
		rec := app.doWith(h, "", http.MethodPost, "/sessions", wrongCode(address("person")))
		if i < identity.SignInsPerClient && rec.Code != http.StatusUnauthorized {
			t.Fatalf("the app's try %d for one person: %d %s", i+1, rec.Code, rec.Body)
		}
		if i == identity.SignInsPerClient {
			tooMany(t, "the person the app forwarded", rec)
		}
	}
	// The person's limit is theirs, not the app's: someone else, through the same app, signs in.
	h := http.Header{}
	h.Set(server.InternalTokenHeader, token)
	h.Set(server.ClientIPHeader, newClient())
	if rec := app.doWith(h, "", http.MethodPost, "/sessions", wrongCode(address("other"))); rec.Code != http.StatusUnauthorized {
		t.Errorf("another person through the app: %d %s", rec.Code, rec.Body)
	}
}

// A client whose allowance is full again needs no row: counting deletes such rows as it goes, so the table holds only
// clients within their window.
func TestClientLimitsClearAsTheyGo(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	pool := databasetest.Open(t, migrate.Source{Schema: identity.Name, FS: identity.New(nil, nil, identity.PwnedPasswords{}).Migrations()})
	stale := make([]byte, 32)
	copy(stale, uuid.NewV7().String())
	if _, err := pool.Exec(t.Context(), `INSERT INTO identity.client_limits (key, full_at)
		VALUES ($1, now() - interval '1 year')`, stale); err != nil {
		t.Fatal(err)
	}
	a.do("", http.MethodPost, "/sessions", wrongCode(address("clear")))
	var left int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM identity.client_limits WHERE key = $1`,
		stale).Scan(&left); err != nil || left != 0 {
		t.Errorf("a stale row: %d left, %v", left, err)
	}
}
