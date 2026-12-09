package identity_test

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/services/identity"
)

// inbox keeps every message sent, as a mail server would deliver them.
type inbox struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (i *inbox) Send(_ context.Context, m mail.Message) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.sent = append(i.sent, m)
	return nil
}

var codePattern = regexp.MustCompile(`\b\d{6}\b`)

// code is the code in the newest message to address, as its reader would find it.
func (i *inbox) code(t *testing.T, address string) string {
	t.Helper()
	i.mu.Lock()
	defer i.mu.Unlock()
	for j := len(i.sent) - 1; j >= 0; j-- {
		if strings.EqualFold(i.sent[j].To, address) {
			return codePattern.FindString(i.sent[j].Text)
		}
	}
	t.Fatalf("no mail to %s", address)
	return ""
}

// last is the newest message to address.
func (i *inbox) last(t *testing.T, address string) mail.Message {
	t.Helper()
	i.mu.Lock()
	defer i.mu.Unlock()
	for j := len(i.sent) - 1; j >= 0; j-- {
		if strings.EqualFold(i.sent[j].To, address) {
			return i.sent[j]
		}
	}
	t.Fatalf("no mail to %s", address)
	return mail.Message{}
}

func (i *inbox) count(address string) int {
	i.mu.Lock()
	defer i.mu.Unlock()
	n := 0
	for _, m := range i.sent {
		if strings.EqualFold(m.To, address) {
			n++
		}
	}
	return n
}

// pwned is a fake Pwned Passwords range API, answering as the real one does, padded: tests never call the real one.
type pwned struct {
	mu       sync.Mutex
	breached []string // the passwords it knows from breaches
	down     bool     // answers 503 to everything
	asked    []*http.Request
}

func newPwned(t *testing.T, breached ...string) (*pwned, identity.PwnedPasswords) {
	p := &pwned{breached: breached}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	return p, identity.PwnedPasswords{URL: srv.URL}
}

func (p *pwned) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, r)
	prefix, ok := strings.CutPrefix(r.URL.Path, "/range/")
	if p.down || !ok || len(prefix) != 5 {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	for _, password := range p.breached {
		sum := sha1.Sum([]byte(password))
		digest := strings.ToUpper(hex.EncodeToString(sum[:]))
		if digest[:5] == prefix {
			_, _ = io.WriteString(w, digest[5:]+":42\r\n")
		}
	}
	_, _ = io.WriteString(w, "0000000000000000000000000000000000A:0\r\n") // padding: never breached
}

func (p *pwned) setDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
}

// breachedPassword is one the fake knows from a breach, as the real service would.
const breachedPassword = "password1234567890"

type api struct {
	t      *testing.T
	h      http.Handler
	pool   *pgxpool.Pool
	inbox  *inbox
	pwned  *pwned
	client string // the address its requests come from
	svc    *identity.Service
}

// newAPI is the API as tests run it, its requests from a client of their own (newClient): the client limits count
// in the shared test database, across tests and runs.
func newAPI(t *testing.T) *api { return newAPIIn(t, config.EnvTest) }

func newAPIIn(t *testing.T, env config.Env) *api {
	t.Helper()
	box := &inbox{}
	pool := databasetest.Open(t, migrate.Source{Schema: identity.Name, FS: identity.New(nil, nil, identity.PwnedPasswords{}).Migrations()})
	fake, pwnedPasswords := newPwned(t, breachedPassword)
	svc := identity.New(pool, box, pwnedPasswords).WithLayout(mail.PreviewLayout)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := server.New(log, config.Config{Env: env}, server.Edge{Credentials: svc}, svc)
	return &api{t: t, h: h, pool: pool, inbox: box, pwned: fake, client: newClient(), svc: svc}
}

// newClient is an address in IPv6's documentation range, in a /64 no other test or run uses.
func newClient() string {
	id := uuid.NewV7()
	return netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, id[10], id[11], id[12], id[13], id[14], id[15], 0, 0, 0, 0,
		0, 1}).String()
}

func (a *api) do(token, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.doWith(nil, token, method, path, body)
}

// doWith makes a request with header's headers; without a Fly-Client-IP, from the connection at a.client.
func (a *api) doWith(header http.Header, token, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(a.client), 40000).String()
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

// address is an address no other test run uses: the test database is shared.
func address(name string) string { return name + "-" + uuid.NewV7().String() + "@example.test" }

func (a *api) askCode(email string) {
	a.t.Helper()
	if rec := a.do("", http.MethodPost, "/sign-in-codes", `{"email":"`+email+`"}`); rec.Code != http.StatusAccepted {
		a.t.Fatalf("asking a code for %s: %d %s", email, rec.Code, rec.Body)
	}
}

type session struct {
	Token string
	User  identity.User
}

func (a *api) signIn(email, code string) (*httptest.ResponseRecorder, session) {
	a.t.Helper()
	rec := a.do("", http.MethodPost, "/sessions", `{"email":"`+email+`","code":"`+code+`"}`)
	var s session
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec, s
}

// The whole flow, for two people: a code by email, traded for a session, which the edge then knows them by. A second
// sign-in, however the address is cased, is the same person.
func TestSignInBySignUp(t *testing.T) {
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	var users []string
	for _, email := range []string{ada, bob} {
		a.askCode(email)
		rec, s := a.signIn(email, a.inbox.code(t, email))
		if rec.Code != http.StatusCreated || s.Token == "" || s.User.Email != email || len(s.User.Emails) != 1 ||
			!s.User.Emails[0].IsPrimary {
			t.Fatalf("signing in %s: %d %s", email, rec.Code, rec.Body)
		}
		me := a.do(s.Token, http.MethodGet, "/users/me", "")
		if !strings.Contains(rec.Body.String(), `"is_primary":true`) {
			t.Errorf("a boolean is named for what it asks: want is_primary in %s", rec.Body)
		}
		if rec.Header().Get("Location") != "/sessions/current" {
			t.Errorf("a new session's Location: %q", rec.Header().Get("Location"))
		}
		if rec.Header().Get("Cache-Control") != "no-store" || me.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("a session and a person's details may be stored: %q, %q",
				rec.Header().Get("Cache-Control"), me.Header().Get("Cache-Control"))
		}
		var u identity.User
		_ = json.Unmarshal(me.Body.Bytes(), &u)
		if me.Code != http.StatusOK || u.ID != s.User.ID || u.Email != email {
			t.Errorf("%s's /users/me: %d %s", email, me.Code, me.Body)
		}
		users = append(users, s.User.ID)
	}
	if users[0] == users[1] {
		t.Fatal("two addresses, one person")
	}

	upper := strings.ToUpper(ada)
	a.askCode(upper)
	_, again := a.signIn(upper, a.inbox.code(t, upper))
	if again.User.ID != users[0] {
		t.Errorf("signing in again as %s: user %s, want %s", upper, again.User.ID, users[0])
	}
}

// A code works once, for its own address, and only a few wrong tries: after them, even the right code fails.
func TestCodesAreHardToGuess(t *testing.T) {
	a := newAPI(t)
	ada, eve := address("ada"), address("eve")
	a.askCode(ada)
	code := a.inbox.code(t, ada)

	if rec, _ := a.signIn(eve, code); rec.Code != http.StatusUnauthorized {
		t.Errorf("ada's code for eve's address: %d, want 401", rec.Code)
	}
	if rec, s := a.signIn(ada, code); rec.Code != http.StatusCreated || s.Token == "" {
		t.Fatalf("the code: %d %s", rec.Code, rec.Body)
	}
	if rec, _ := a.signIn(ada, code); rec.Code != http.StatusUnauthorized {
		t.Errorf("the code a second time: %d, want 401", rec.Code)
	}

	a.askCode(ada)
	code = a.inbox.code(t, ada)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range identity.CodeAttempts {
		if rec, _ := a.signIn(ada, wrong); rec.Code != http.StatusUnauthorized {
			t.Fatalf("a wrong code: %d, want 401", rec.Code)
		}
	}
	rec, _ := a.signIn(ada, code)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "wrong or has expired") {
		t.Errorf("the right code after %d wrong: %d %s, want 401", identity.CodeAttempts, rec.Code, rec.Body)
	}
}

// Asking again and again sends only so many codes, and the answer never changes.
func TestCodesAreLimited(t *testing.T) {
	a := newAPI(t)
	ada := address("ada")
	for range identity.CodesPerWindow + 3 {
		a.askCode(ada)
	}
	if n := a.inbox.count(ada); n != identity.CodesPerWindow {
		t.Errorf("%d codes sent, want %d", n, identity.CodesPerWindow)
	}
}

// Asking at once, from many clients, sends no more: the limit counts and sends one request at a time per address.
func TestCodesAreLimitedAtOnce(t *testing.T) {
	a := newAPI(t)
	ada := address("ada")
	var wg sync.WaitGroup
	statuses := make(chan int, 4*identity.CodesPerWindow)
	for range cap(statuses) {
		client := *a
		client.client = newClient() // each its own client: the client limit isn't what stops them
		wg.Go(func() {
			statuses <- client.do("", http.MethodPost, "/sign-in-codes", `{"email":"`+ada+`"}`).Code
		})
	}
	wg.Wait()
	close(statuses)
	for status := range statuses {
		if status != http.StatusAccepted {
			t.Errorf("asking for a code: %d, want 202", status)
		}
	}
	if n := a.inbox.count(ada); n != identity.CodesPerWindow {
		t.Errorf("%d codes sent, want %d", n, identity.CodesPerWindow)
	}
}

// A session's token says what it is: hbs_, then 256 random bits. A token from before the prefix keeps working until its
// session ends; one of neither shape is refused.
func TestSessionTokensArePrefixed(t *testing.T) {
	a := newAPI(t)
	ada := address("ada")
	a.askCode(ada)
	_, s := a.signIn(ada, a.inbox.code(t, ada))
	if !regexp.MustCompile(`^hbs_[A-Za-z0-9_-]{43}$`).MatchString(s.Token) {
		t.Errorf("a token of %d characters starting %.4q: want hbs_ and 43 URL-safe characters", len(s.Token), s.Token)
	}

	// A token issued before the prefix, as it was kept: its SHA-256 hash.
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	old := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(old))
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO identity.sessions (token_hash, user_id, method, expires_at)
		VALUES ($1, $2, 'email_code', now() + interval '1 day')`, sum[:], s.User.ID); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(old, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("an unprefixed token from before the prefix: %d, want 200", rec.Code)
	}
	for _, token := range []string{"hbs_" + old, strings.TrimPrefix(s.Token, "hbs_"), "hbs_", old[:42]} {
		if rec := a.do(token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("a token that's no session's: %d, want 401", rec.Code)
		}
	}
}

// Signing out ends the session: its token never works again, for that person alone.
func TestSignOut(t *testing.T) {
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	a.askCode(ada)
	_, s1 := a.signIn(ada, a.inbox.code(t, ada))
	a.askCode(bob)
	_, s2 := a.signIn(bob, a.inbox.code(t, bob))

	if rec := a.do(s1.Token, http.MethodDelete, "/sessions/current", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("signing out: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(s1.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("after signing out: %d, want 401", rec.Code)
	}
	if rec := a.do(s2.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("bob, after ada signed out: %d, want 200", rec.Code)
	}
	if rec := a.do("", http.MethodDelete, "/sessions/current", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signing out, signed out: %d, want 401", rec.Code)
	}
}

func TestRefusesBadInput(t *testing.T) {
	a := newAPI(t)
	for body, field := range map[string]string{
		`{"email":"not an address"}`: "email",
		`{}`:                         "email",
	} {
		rec := a.do("", http.MethodPost, "/sign-in-codes", body)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"`+field+`"`) {
			t.Errorf("%s: %d %s, want 422 on %s", body, rec.Code, rec.Body, field)
		}
	}
	rec := a.do("", http.MethodPost, "/sessions", `{"email":"a@example.test","code":"12ab56"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "The code must be six digits.") {
		t.Errorf("a code that isn't six digits: %d %s", rec.Code, rec.Body)
	}
}

func (a *api) signUp(email, password, name string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.do("", http.MethodPost, "/sign-ups",
		`{"email":"`+email+`","password":"`+password+`","name":"`+name+`"}`)
}

func (a *api) passwordSignIn(email, password string) (*httptest.ResponseRecorder, session) {
	a.t.Helper()
	rec := a.do("", http.MethodPost, "/sessions", `{"email":"`+email+`","password":"`+password+`"}`)
	var s session
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec, s
}

// Signing up proves the address before the account exists: until the emailed code is traded, the password signs
// nobody in. After it, the password does, for that person alone, and a wrong one for either address reads the same.
func TestSignUpWithPassword(t *testing.T) {
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	if rec := a.signUp(ada, "correct horse battery staple", "Ada Lovelace"); rec.Code != http.StatusAccepted {
		t.Fatalf("signing up: %d %s", rec.Code, rec.Body)
	}
	if rec, _ := a.passwordSignIn(ada, "correct horse battery staple"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("the password before the code: %d, want 401", rec.Code)
	}
	rec, s := a.signIn(ada, a.inbox.code(t, ada))
	if rec.Code != http.StatusCreated || s.User.Name == nil || *s.User.Name != "Ada Lovelace" {
		t.Fatalf("the sign-up's code: %d %s", rec.Code, rec.Body)
	}

	rec, again := a.passwordSignIn(strings.ToUpper(ada), "correct horse battery staple")
	if rec.Code != http.StatusCreated || again.User.ID != s.User.ID {
		t.Fatalf("the password: %d %s", rec.Code, rec.Body)
	}
	wrong, _ := a.passwordSignIn(ada, "not the password at all")
	nobody, _ := a.passwordSignIn(bob, "not the password at all")
	if wrong.Code != http.StatusUnauthorized || nobody.Code != http.StatusUnauthorized ||
		wrong.Body.String() != nobody.Body.String() {
		t.Errorf("wrong password %d %s, no account %d %s: want the same 401", wrong.Code, wrong.Body, nobody.Code,
			nobody.Body)
	}
}

// Signing up again to an address that has an account signs into it, and never changes its password.
func TestSignUpNeverReplacesAPassword(t *testing.T) {
	a := newAPI(t)
	ada := address("ada")
	a.signUp(ada, "correct horse battery staple", "Ada")
	a.signIn(ada, a.inbox.code(t, ada))

	if rec := a.signUp(ada, "an attacker's new password", "Eve"); rec.Code != http.StatusAccepted {
		t.Fatalf("signing up again: %d %s", rec.Code, rec.Body)
	}
	rec, s := a.signIn(ada, a.inbox.code(t, ada))
	if rec.Code != http.StatusCreated || *s.User.Name != "Ada" {
		t.Fatalf("the second sign-up's code: %d %s", rec.Code, rec.Body)
	}
	if rec, _ := a.passwordSignIn(ada, "an attacker's new password"); rec.Code != http.StatusUnauthorized {
		t.Errorf("the second sign-up's password: %d, want 401", rec.Code)
	}
	if rec, _ := a.passwordSignIn(ada, "correct horse battery staple"); rec.Code != http.StatusCreated {
		t.Errorf("the first password: %d, want 201", rec.Code)
	}
}

// An account signed into only by codes has no password, and a sign-up never gives it one: anyone can sign up with
// anyone's address, so were the sign-up's password added, Eve could sign up as Ada, get Ada to enter the code, and
// have a password to Ada's account. The email says what the code is for, so Ada can tell.
func TestSignUpNeverAddsAPassword(t *testing.T) {
	a := newAPI(t)
	ada := address("ada")
	a.askCode(ada)
	if rec, _ := a.signIn(ada, a.inbox.code(t, ada)); rec.Code != http.StatusCreated {
		t.Fatalf("ada's first sign-in: %d %s", rec.Code, rec.Body)
	}

	if rec := a.signUp(ada, "eve's password, chosen by eve", "Eve"); rec.Code != http.StatusAccepted {
		t.Fatalf("eve signing up as ada: %d %s", rec.Code, rec.Body)
	}
	if last := a.inbox.last(t, ada); !strings.Contains(last.Text, "create your Harbinger account") {
		t.Errorf("a sign-up's email: %q, want it to say it creates an account", last.Text)
	}
	rec, s := a.signIn(ada, a.inbox.code(t, ada))
	if rec.Code != http.StatusCreated || s.User.Name != nil {
		t.Fatalf("ada entering the sign-up's code: %d %s, want her session and no name", rec.Code, rec.Body)
	}
	if rec, _ := a.passwordSignIn(ada, "eve's password, chosen by eve"); rec.Code != http.StatusUnauthorized {
		t.Errorf("eve's password: %d, want 401", rec.Code)
	}

	a.askCode(ada)
	if last := a.inbox.last(t, ada); !strings.Contains(last.Text, "sign in to Harbinger") {
		t.Errorf("a sign-in's email: %q, want it to say it signs in", last.Text)
	}
}

// Passwords are limited by address, whoever tries them and whether or not the address has an account: past the limit,
// even the right password is 429 with Retry-After, and the answer for an address with an account is exactly the one
// for an address without. A code still signs in, and another address isn't held back.
func TestPasswordsAreLimitedByAddress(t *testing.T) {
	a := newAPI(t)
	ada, nobody := address("ada"), address("nobody")
	a.signUp(ada, "correct horse battery staple", "Ada")
	a.signIn(ada, a.inbox.code(t, ada))

	refusals := map[string]*httptest.ResponseRecorder{}
	for _, email := range []string{ada, nobody} {
		for i := range identity.PasswordsPerAddress {
			client := *a
			client.client = newClient() // each try from a client of its own: the client limit isn't what stops them
			if rec, _ := client.passwordSignIn(email, "wrong wrong wrong wrong"); rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s, wrong password %d: %d %s, want 401", email, i+1, rec.Code, rec.Body)
			}
		}
		client := *a
		client.client = newClient()
		// However it's cased, it's the same address.
		rec, _ := client.passwordSignIn(strings.ToUpper(email), "correct horse battery staple")
		wait, err := strconv.Atoi(rec.Header().Get("Retry-After"))
		if rec.Code != http.StatusTooManyRequests || err != nil || wait < 1 ||
			wait > int(identity.AddressWindow.Seconds()) {
			t.Fatalf("%s past the limit: %d, Retry-After %q, %s", email, rec.Code, rec.Header().Get("Retry-After"),
				rec.Body)
		}
		refusals[email] = rec
	}
	if refusals[ada].Body.String() != refusals[nobody].Body.String() {
		t.Errorf("an account's refusal %s, no account's %s: want the same", refusals[ada].Body, refusals[nobody].Body)
	}

	a.askCode(ada)
	if rec, _ := a.signIn(ada, a.inbox.code(t, ada)); rec.Code != http.StatusCreated {
		t.Errorf("a code, past the address's password limit: %d, want 201", rec.Code)
	}
	bob := address("bob")
	a.signUp(bob, "correct horse battery staple", "Bob")
	a.signIn(bob, a.inbox.code(t, bob))
	if rec, _ := a.passwordSignIn(bob, "correct horse battery staple"); rec.Code != http.StatusCreated {
		t.Errorf("another address's password: %d %s, want 201", rec.Code, rec.Body)
	}
}

// A password is long, NIST's way: 15 characters or more, of any kinds, spaces included, and no composition rules.
// One known from a breach is refused, and only the first five characters of its SHA-1 hash ever leave the API.
func TestSignUpRefusesWeakPasswords(t *testing.T) {
	a := newAPI(t)
	for password, want := range map[string]string{
		"short1abc":               "The password must be at least 15 characters.",
		"fourteen chars":          "The password must be at least 15 characters.",
		strings.Repeat("x", 1025): "The password must be at most 1024 characters.",
		breachedPassword:          "The password has appeared in a data breach",
		"ÅÅÅÅÅÅÅÅÅÅÅÅÅÅ":          "The password must be at least 15 characters.", // 14 characters, 28 bytes
	} {
		rec := a.signUp(address("ada"), password, "Ada")
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%.20q: %d %s, want 422: %s", password, rec.Code, rec.Body, want)
		}
	}
	for _, password := range []string{"fifteen chars!!", "alllowercaseletters", "ÅÅÅÅÅÅÅÅÅÅÅÅÅÅÅ",
		strings.Repeat("x", 1024)} {
		if rec := a.signUp(address("ada"), password, "Ada"); rec.Code != http.StatusAccepted {
			t.Errorf("%.20q: %d %s, want 202", password, rec.Code, rec.Body)
		}
	}
	a.pwned.mu.Lock()
	defer a.pwned.mu.Unlock()
	if len(a.pwned.asked) == 0 {
		t.Fatal("no password was checked against breaches")
	}
	for _, r := range a.pwned.asked {
		prefix, _ := strings.CutPrefix(r.URL.Path, "/range/")
		if len(prefix) != 5 || r.URL.RawQuery != "" || r.Header.Get("Add-Padding") != "true" {
			t.Errorf("asked Pwned Passwords %s %q, Add-Padding %q: want /range/ and five characters, padded",
				r.Method, r.URL, r.Header.Get("Add-Padding"))
		}
	}
}

// When Pwned Passwords can't answer, a sign-up goes ahead on the length rule alone: failing open, since a sign-up
// isn't worth an outage of its own. The length rule still holds.
func TestSignUpFailsOpenWithoutPwnedPasswords(t *testing.T) {
	a := newAPI(t)
	a.pwned.setDown(true)
	if rec := a.signUp(address("ada"), breachedPassword, "Ada"); rec.Code != http.StatusAccepted {
		t.Errorf("a sign-up while Pwned Passwords is down: %d %s, want 202", rec.Code, rec.Body)
	}
	if rec := a.signUp(address("ada"), "short", "Ada"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a short password while Pwned Passwords is down: %d %s, want 422", rec.Code, rec.Body)
	}
}

func TestSessionNeedsCodeOrPassword(t *testing.T) {
	a := newAPI(t)
	rec := a.do("", http.MethodPost, "/sessions", `{"email":"a@example.test","code":"123456","password":"x"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a code and a password: %d %s, want 422", rec.Code, rec.Body)
	}
	if rec := a.do("", http.MethodPost, "/sessions", `{"email":"a@example.test"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("neither: %d %s, want 422", rec.Code, rec.Body)
	}
}
