package messaging_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Twilio's signature is HMAC-SHA1
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/messaging"
)

// start is the tests' clock to begin with: a Tuesday, 15:00 UTC, 10 a.m. in New York.
var start = time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC)

const (
	twilioToken  = "twilio-auth-token"
	resendSecret = "whsec_" + "c2VjcmV0LXNpZ25pbmcta2V5LWZvci10ZXN0cw=="
	publicURL    = "https://api.example.test"
)

// clock is a test's clock, which it moves.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	c.at = t
	c.mu.Unlock()
}

// directory is the contacts service, faked: each workspace's contacts.
type directory struct {
	mu       sync.Mutex
	contacts map[uuid.UUID]map[uuid.UUID]contactsclient.Contact
}

func (d *directory) Lookup(_ context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact,
	error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[uuid.UUID]contactsclient.Contact{}
	for _, id := range ids {
		if c, ok := d.contacts[workspace][id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

// carrier is a provider's transport, faked: it reaches real phones, and answers as the test says.
type carrier struct {
	mu   sync.Mutex
	sent []messaging.Outgoing
	err  error
	n    int
}

func (c *carrier) Name() string  { return "twilio" }
func (c *carrier) Carrier() bool { return true }
func (c *carrier) Send(_ context.Context, m messaging.Outgoing) (messaging.Receipt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return messaging.Receipt{}, c.err
	}
	c.sent = append(c.sent, m)
	c.n++
	return messaging.Receipt{Provider: "twilio", ID: "SM" + strconv.Itoa(c.n) + m.ID.String()[:8]}, nil
}

type api struct {
	t     *testing.T
	svc   *messaging.Service
	mux   *http.ServeMux
	clock *clock
	email *messaging.LogTransport
	sms   messaging.Transport
	dir   *directory
	pool  *pgxpool.Pool
}

func newAPI(t *testing.T, sms messaging.Transport) *api {
	t.Helper()
	pool := databasetest.Open(t, outbox.Migrations(messaging.Name), events.Migrations(messaging.Name),
		migrate.Source{Schema: messaging.Name, FS: messaging.New(nil).Migrations()})
	c := &clock{at: start}
	email := messaging.NewLogTransport()
	if sms == nil {
		sms = messaging.NewLogTransport()
	}
	dir := &directory{contacts: map[uuid.UUID]map[uuid.UUID]contactsclient.Contact{}}
	svc := messaging.New(pool).WithClock(c.now).WithTransports(email, sms).WithContacts(dir).
		WithPublicURL(publicURL).WithSigning(twilioToken, resendSecret).WithLocator(locator(t))
	mux := http.NewServeMux()
	svc.Register(httpapi.New(mux, "", config.Sites{}))
	svc.Routes(mux)
	return &api{t: t, svc: svc, mux: mux, clock: c, email: email, sms: sms, dir: dir, pool: pool}
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	path = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	h := http.Header{}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	maps.Copy(req.Header, h)
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	a.svc.Outbox().Wait()
	return rec
}

// plain serves a plain route's request, as a provider or a recipient sends it: no workspace in its context.
func (a *api) plain(req *http.Request) *httptest.ResponseRecorder {
	a.t.Helper()
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	a.svc.Outbox().Wait()
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func (a *api) want(rec *httptest.ResponseRecorder, status int, what string) {
	a.t.Helper()
	if rec.Code != status {
		a.t.Fatalf("%s: %d %s, want %d", what, rec.Code, rec.Body, status)
	}
}

// workspace is a new workspace with a sender on each channel, its number registered for both purposes.
func (a *api) workspace() uuid.UUID {
	a.t.Helper()
	ws := databasetest.NewTenant()
	a.want(a.do(ws, http.MethodPost, "/message-senders", `{"channel":"email","name":"Acme Services",
		"address":"hello@acme.example","purposes":["informational","marketing"]}`), http.StatusCreated, "email sender")
	a.want(a.do(ws, http.MethodPost, "/message-senders", `{"channel":"sms","name":"Acme Services",
		"address":"+15005550006","registration":"approved","purposes":["informational","marketing"]}`),
		http.StatusCreated, "sms sender")
	return ws
}

// agree records that numbers gave themselves for the workspace's informational texts: prior express consent, which
// the rules ask of every text.
func (a *api) agree(ws uuid.UUID, numbers ...string) {
	a.t.Helper()
	for _, n := range numbers {
		a.want(a.do(ws, http.MethodPost, "/consents", `{"address":"`+n+`","channel":"sms","purpose":"informational",
			"action":"granted","method":"member","source":"booking call",
			"evidence":"Gave this number for updates about their visits."}`), http.StatusCreated, "consent")
	}
}

func (a *api) send(ws uuid.UUID, body string) messaging.Message {
	a.t.Helper()
	rec := a.do(ws, http.MethodPost, "/messages", body)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		a.t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	return a.message(ws, decode[messaging.Message](a.t, rec).ID)
}

func (a *api) message(ws uuid.UUID, id typeid.OutboundMessageID) messaging.Message {
	a.t.Helper()
	rec := a.do(ws, http.MethodGet, "/messages/"+id.String(), "")
	a.want(rec, http.StatusOK, "get message")
	return decode[messaging.Message](a.t, rec)
}

func reason(m messaging.Message) string {
	if m.Reason == nil {
		return ""
	}
	return *m.Reason
}

// Every record is its workspace's alone: another's message, template and sender are 404, and its lists are empty.
func TestTwoWorkspaces(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws, other := a.workspace(), a.workspace()
	a.want(a.do(ws, http.MethodPost, "/message-templates", `{"key":"reminder","name":"Reminder",
		"purpose":"informational","sms_body":"See you {{ day }}."}`), http.StatusCreated, "template")
	tpl := decode[[]messaging.Template](t, a.do(ws, http.MethodGet, "/message-templates", ""))[0]
	a.agree(ws, "+14155550123")
	m := a.send(ws, `{"channel":"sms","to":"+14155550123","template":"reminder","variables":{"day":"Thursday"},
		"time_zone":"America/New_York"}`)
	if m.Body != "See you Thursday." || m.State != messaging.StateDelivered {
		t.Fatalf("sent %+v", m)
	}
	for _, path := range []string{"/messages/" + m.ID.String(), "/messages/" + m.ID.String() + "/events",
		"/message-templates/" + tpl.ID.String(), "/message-senders/" + m.Sender.String()} {
		if rec := a.do(other, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("another workspace's %s: %d, want 404", path, rec.Code)
		}
	}
	if got := decode[[]messaging.Message](t, a.do(other, http.MethodGet, "/messages", "")); len(got) != 0 {
		t.Errorf("another workspace lists %d messages", len(got))
	}
	if rec := a.do(other, http.MethodPost, "/messages", `{"channel":"sms","to":"+14155550123","template":"reminder",
		"variables":{"day":"Thursday"}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another workspace's template: %d, want 422", rec.Code)
	}
	if rec := a.do(other, http.MethodPost, "/messages/"+m.ID.String()+"/cancellations", ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("cancelling another workspace's message: %d, want 404", rec.Code)
	}
}

// A send is made once: by its key, by the ID its caller made, and by its Idempotency-Key.
func TestSendsAreIdempotent(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	body := `{"channel":"email","to":"Ada@Example.com","subject":"Hello","body":"Hi.","key":"welcome:ada"}`
	first := a.do(ws, http.MethodPost, "/messages", body)
	a.want(first, http.StatusAccepted, "first send")
	again := a.do(ws, http.MethodPost, "/messages", `{"channel":"email","to":"ada@example.com","subject":"Other",
		"body":"Else.","key":"welcome:ada"}`)
	a.want(again, http.StatusOK, "the same key")
	if decode[messaging.Message](t, first).ID != decode[messaging.Message](t, again).ID {
		t.Error("the same key made a second message")
	}
	a.agree(ws, "+14155550123", "+14155550199")
	id := typeid.OutboundMessageID(uuid.NewV7()).String()
	withID := `{"id":"` + id + `","channel":"sms","to":"+14155550123","body":"On my way."}`
	a.want(a.do(ws, http.MethodPost, "/messages", withID), http.StatusAccepted, "a client's ID")
	a.want(a.do(ws, http.MethodPost, "/messages", withID), http.StatusOK, "the same ID again")
	a.want(a.do(ws, http.MethodPost, "/messages", `{"id":"`+id+`","channel":"sms","to":"+14155550123",
		"body":"Another."}`), http.StatusConflict, "the ID with another body")
	key := uuid.NewV7().String()
	x := a.do(ws, http.MethodPost, "/messages", `{"channel":"sms","to":"+14155550199","body":"Once."}`,
		"Idempotency-Key", key)
	y := a.do(ws, http.MethodPost, "/messages", `{"channel":"sms","to":"+14155550199","body":"Once."}`,
		"Idempotency-Key", key)
	if x.Code != http.StatusAccepted || y.Code != http.StatusAccepted ||
		decode[messaging.Message](t, x).ID != decode[messaging.Message](t, y).ID {
		t.Errorf("an Idempotency-Key sent again: %d %d", x.Code, y.Code)
	}
	if n := len(a.email.Sent()); n != 1 {
		t.Errorf("%d emails sent, want 1", n)
	}
}

// Marketing goes only to an address that agreed to it: blocked without, sent with, and blocked again once revoked.
// A marketing email carries the workspace's postal address and a one-click way out, which revokes it.
func TestConsentGatesMarketing(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	marketing := `{"channel":"email","to":"ada@example.com","subject":"Spring offer","body":"20% off.",
		"purpose":"marketing"}`
	if m := a.send(ws, marketing); m.State != messaging.StateBlocked || reason(m) != "consent_missing" {
		t.Errorf("marketing without consent: %s %s", m.State, reason(m))
	}
	a.want(a.do(ws, http.MethodPost, "/consents", `{"address":"ada@example.com","channel":"email",
		"purpose":"marketing","action":"granted","method":"form","source":"https://acme.example/offers",
		"evidence":"Send me offers."}`), http.StatusCreated, "grant")
	if m := a.send(ws, marketing); m.State != messaging.StateBlocked || reason(m) != "postal_address_missing" {
		t.Errorf("marketing without a postal address: %s %s", m.State, reason(m))
	}
	a.want(a.do(ws, http.MethodPatch, "/messaging-settings", `{"postal_address":"1 Main St, Springfield"}`),
		http.StatusOK, "settings")
	m := a.send(ws, marketing)
	if m.State != messaging.StateDelivered {
		t.Fatalf("marketing with consent: %s %s", m.State, reason(m))
	}
	sent := a.email.Sent()
	out := sent[len(sent)-1]
	link := strings.Trim(out.Headers["List-Unsubscribe"], "<>")
	if !strings.Contains(out.Body, "1 Main St, Springfield") || !strings.Contains(out.Body, link) ||
		out.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" || !strings.HasPrefix(link, publicURL) {
		t.Fatalf("a marketing email without its footer or headers: %+v", out)
	}
	path := strings.TrimPrefix(link, publicURL)
	if rec := a.plain(httptest.NewRequest(http.MethodGet, path, nil)); rec.Code != http.StatusOK {
		t.Errorf("the unsubscribe page: %d", rec.Code)
	}
	if m := a.send(ws, marketing); m.State != messaging.StateDelivered {
		t.Errorf("opening the page unsubscribed: %s %s", m.State, reason(m))
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("List-Unsubscribe=One-Click"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if rec := a.plain(req); rec.Code != http.StatusOK {
		t.Fatalf("one-click unsubscribe: %d %s", rec.Code, rec.Body)
	}
	if m := a.send(ws, marketing); m.State != messaging.StateBlocked || reason(m) != "consent_revoked" {
		t.Errorf("marketing after unsubscribing: %s %s", m.State, reason(m))
	}
	// Informational email needs no consent, and the unsubscribe was marketing's alone.
	if m := a.send(ws, `{"channel":"email","to":"ada@example.com","subject":"Receipt","body":"Paid."}`); m.State !=
		messaging.StateDelivered {
		t.Errorf("informational after unsubscribing from marketing: %s %s", m.State, reason(m))
	}
	states := decode[messaging.ConsentStates](t, a.do(ws, http.MethodGet, "/consent-states?address=ada@example.com",
		"")).States
	if len(states) != 2 || states[1].Purpose != "marketing" || states[1].State != "revoked" || states[1].Allowed ||
		states[0].State != "none" || !states[0].Allowed {
		t.Errorf("consent states %+v", states)
	}
	ledger := decode[[]messaging.Consent](t, a.do(ws, http.MethodGet, "/consents?address=ada@example.com", ""))
	if len(ledger) != 2 || ledger[0].Method != "unsubscribe" || ledger[0].Message == nil {
		t.Errorf("ledger %+v", ledger)
	}
}

// What isn't urgent waits for the recipient's hours, in their time zone: held until the window opens, then sent.
// Urgent informational messages go at any hour; a recipient whose zone nobody knows can't have a window checked.
func TestQuietHours(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	a.want(a.do(ws, http.MethodPost, "/message-templates", `{"key":"on_my_way","name":"On my way",
		"purpose":"informational","urgent":true,"sms_body":"{{ tech }} is on the way."}`), http.StatusCreated,
		"urgent template")
	a.agree(ws, "+14155550123")
	// 03:00 UTC on Wednesday.
	at := time.Date(2027, 1, 6, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, body, state, reason, until string
	}{
		{"New York, 10 p.m.", `"time_zone":"America/New_York"`, "held", "outside_window", "2027-01-06T13:00:00Z"},
		{"Los Angeles, 7 p.m.", `"time_zone":"America/Los_Angeles"`, "delivered", "", ""},
		{"Tokyo, noon", `"time_zone":"Asia/Tokyo"`, "delivered", "", ""},
		{"Kolkata, 8:30 a.m.", `"time_zone":"Asia/Kolkata"`, "delivered", "", ""},
		{"London, 3 a.m.", `"time_zone":"Europe/London"`, "held", "outside_window", "2027-01-06T08:00:00Z"},
		{"no zone", ``, "blocked", "time_zone_unknown", ""},
	} {
		a.clock.set(at)
		body := `{"channel":"sms","to":"+14155550123","body":"Your visit is tomorrow."`
		if tc.body != "" {
			body += "," + tc.body
		}
		m := a.send(ws, body+"}")
		if m.State != tc.state || reason(m) != tc.reason {
			t.Errorf("%s: %s %s, want %s %s", tc.name, m.State, reason(m), tc.state, tc.reason)
			continue
		}
		if tc.until != "" && m.NotBefore.Format(time.RFC3339) != tc.until {
			t.Errorf("%s: held until %s, want %s", tc.name, m.NotBefore.Format(time.RFC3339), tc.until)
		}
		if tc.state == "held" {
			// Due, it's checked again and sent.
			a.clock.set(m.NotBefore)
			if err := a.svc.DeliverNow(t.Context(), ws, m.ID.UUID(), ""); err != nil {
				t.Fatal(err)
			}
			if m := a.message(ws, m.ID); m.State != messaging.StateDelivered {
				t.Errorf("%s once due: %s %s", tc.name, m.State, reason(m))
			}
		}
	}
	// Urgent: at any hour, in any zone, or none.
	a.clock.set(at)
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","template":"on_my_way",
		"variables":{"tech":"Sam"},"time_zone":"America/New_York"}`); m.State != messaging.StateDelivered ||
		!m.Urgent {
		t.Errorf("urgent at night: %s %s", m.State, reason(m))
	}
	// The workspace's zone stands in for a recipient's unknown one, and its own window narrows the default.
	a.want(a.do(ws, http.MethodPatch, "/messaging-settings", `{"time_zone":"America/Chicago","window_start":"09:00",
		"window_end":"17:00"}`), http.StatusOK, "settings")
	a.clock.set(time.Date(2027, 1, 6, 14, 30, 0, 0, time.UTC)) // 8:30 a.m. in Chicago
	m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Your visit is tomorrow."}`)
	if m.State != messaging.StateHeld || m.NotBefore.Format(time.RFC3339) != "2027-01-06T15:00:00Z" {
		t.Errorf("before the workspace's window: %s until %s", m.State, m.NotBefore.Format(time.RFC3339))
	}
	// Held past its expiry, it's given up, never sent late.
	a.clock.set(time.Date(2027, 1, 6, 23, 30, 0, 0, time.UTC))
	exp := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Today at 6.","expires_at":"2027-01-07T01:00:00Z"}`)
	if exp.State != messaging.StateExpired {
		t.Errorf("a message that couldn't go before it expired: %s %s", exp.State, reason(exp))
	}
	log := decode[[]messaging.LogEntry](t, a.do(ws, http.MethodGet, "/messages/"+m.ID.String()+"/events", ""))
	if len(log) != 2 || log[0].Kind != "queued" || log[1].Kind != "held" || *log[1].Reason != "outside_window" {
		t.Errorf("a held message's log %+v", log)
	}
}

// twilioSign is Twilio's signature of a request to u with form.
func twilioSign(u string, form url.Values) string {
	keys := slices.Sorted(maps.Keys(form))
	var s strings.Builder
	s.WriteString(u)
	for _, k := range keys {
		s.WriteString(k + form.Get(k))
	}
	mac := hmac.New(sha1.New, []byte(twilioToken))
	mac.Write([]byte(s.String()))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func twilioRequest(path string, form url.Values, signature string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if signature == "" {
		signature = twilioSign(publicURL+path, form)
	}
	req.Header.Set("X-Twilio-Signature", signature)
	return req
}

// A STOP reply revokes every text to its number before it's acknowledged, once, however often it's sent; START agrees
// to informational texts again, never marketing; HELP says who's texting. An unsigned reply changes nothing.
func TestStopAndStart(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	path := "/messaging-callbacks/twilio/" + typeid.WorkspaceID(ws).String() + "/inbound"
	reply := func(body, sid, signature string) *httptest.ResponseRecorder {
		return a.plain(twilioRequest(path, url.Values{"From": {"+14155550123"}, "To": {"+15005550006"},
			"Body": {body}, "MessageSid": {sid}}, signature))
	}
	if rec := reply("STOP", "SM1", "forged"); rec.Code != http.StatusForbidden {
		t.Errorf("an unsigned STOP: %d, want 403", rec.Code)
	}
	// A text needs the number's consent, informational or not.
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Reminder.","time_zone":"America/New_York"}`); m.State !=
		messaging.StateBlocked || reason(m) != "consent_missing" {
		t.Fatalf("a text without consent: %s %s", m.State, reason(m))
	}
	a.agree(ws, "+14155550123")
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Reminder.","time_zone":"America/New_York"}`); m.State !=
		messaging.StateDelivered {
		t.Fatalf("before STOP: %s %s", m.State, reason(m))
	}
	rec := reply(" stop. ", "SM2", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "unsubscribed") ||
		!strings.Contains(rec.Body.String(), "Acme Services") {
		t.Fatalf("STOP: %d %s", rec.Code, rec.Body)
	}
	if rec := reply(" stop. ", "SM2", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<Message>") {
		t.Errorf("the same STOP again: %d %s, want no second reply", rec.Code, rec.Body)
	}
	ledger := decode[[]messaging.Consent](t, a.do(ws, http.MethodGet, "/consents?address=%2B14155550123", ""))
	if len(ledger) != 3 || ledger[0].Action != "revoked" || ledger[0].Method != "keyword" || ledger[0].Message == nil {
		t.Errorf("STOP's ledger %+v", ledger)
	}
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Reminder.","time_zone":"America/New_York"}`); m.State !=
		messaging.StateBlocked || reason(m) != "consent_revoked" {
		t.Errorf("after STOP: %s %s", m.State, reason(m))
	}
	if rec := reply("Help", "SM3", ""); !strings.Contains(rec.Body.String(), "Reply STOP") {
		t.Errorf("HELP: %s", rec.Body)
	}
	if rec := reply("START", "SM4", ""); !strings.Contains(rec.Body.String(), "subscribed to texts again") {
		t.Errorf("START: %s", rec.Body)
	}
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Reminder.","time_zone":"America/New_York"}`); m.State !=
		messaging.StateDelivered {
		t.Errorf("informational after START: %s %s", m.State, reason(m))
	}
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Offer.","purpose":"marketing",
		"time_zone":"America/New_York"}`); m.State != messaging.StateBlocked || reason(m) != "consent_revoked" {
		t.Errorf("marketing after START: %s %s", m.State, reason(m))
	}
}

// What a provider reports is taken only signed: Twilio's by its auth token, over the URL and the form; Resend's by its
// signing secret, over the ID, the time and the body, and only while it's fresh.
func TestProviderCallbacks(t *testing.T) {
	t.Parallel()
	sms := &carrier{}
	a := newAPI(t, sms)
	ws := a.workspace()
	a.agree(ws, "+14155550123", "+14155550177")
	m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Reminder.","time_zone":"America/New_York"}`)
	if m.State != messaging.StateSent || m.Provider == nil || *m.Provider != "twilio" {
		t.Fatalf("sent through the carrier: %+v", m)
	}
	if out := sms.sent[0]; out.StatusCallback != publicURL+"/messaging-callbacks/twilio/"+
		typeid.WorkspaceID(ws).String()+"/status" || out.From != "+15005550006" {
		t.Errorf("handed to the carrier as %+v", out)
	}
	status := "/messaging-callbacks/twilio/" + typeid.WorkspaceID(ws).String() + "/status"
	// The provider's ID is what the fake carrier answered with.
	providerID := "SM1" + m.ID.UUID().String()[:8]
	form := url.Values{"MessageSid": {providerID}, "MessageStatus": {"delivered"}}
	if rec := a.plain(twilioRequest(status, form, "forged")); rec.Code != http.StatusForbidden {
		t.Errorf("a forged status: %d", rec.Code)
	}
	other := "/messaging-callbacks/twilio/" + typeid.WorkspaceID(databasetest.NewTenant()).String() + "/status"
	if rec := a.plain(twilioRequest(status, form, twilioSign(publicURL+other, form))); rec.Code != http.StatusForbidden {
		t.Errorf("a status signed for another URL: %d", rec.Code)
	}
	if m := a.message(ws, m.ID); m.State != messaging.StateSent {
		t.Fatalf("after forged reports: %s", m.State)
	}
	if rec := a.plain(twilioRequest(status, form, "")); rec.Code != http.StatusNoContent {
		t.Fatalf("a signed status: %d %s", rec.Code, rec.Body)
	}
	if m := a.message(ws, m.ID); m.State != messaging.StateDelivered || m.DeliveredAt == nil {
		t.Errorf("after a signed delivered: %s", m.State)
	}
	// A number the carrier reports unreachable is suppressed: nothing more is sent to it.
	m2 := a.send(ws, `{"channel":"sms","to":"+14155550177","body":"Reminder.","time_zone":"America/New_York"}`)
	form = url.Values{"MessageSid": {"SM2" + m2.ID.UUID().String()[:8]}, "MessageStatus": {"undelivered"},
		"ErrorCode": {"30003"}}
	a.want(a.plain(twilioRequest(status, form, "")), http.StatusNoContent, "undelivered")
	if m2 := a.message(ws, m2.ID); m2.State != messaging.StateFailed || *m2.ErrorCode != "30003" {
		t.Errorf("undelivered: %s", m2.State)
	}
	if m := a.send(ws, `{"channel":"sms","to":"+14155550177","body":"Again.","time_zone":"America/New_York"}`); m.State !=
		messaging.StateBlocked || reason(m) != "suppressed" {
		t.Errorf("to a suppressed number: %s %s", m.State, reason(m))
	}

	// Resend: the log transport delivers, so a bounce is reported on an email sent through a provider ID of its own.
	email := a.send(ws, `{"channel":"email","to":"ada@example.com","subject":"Receipt","body":"Paid."}`)
	if email.Provider == nil || *email.Provider != "log" {
		t.Fatalf("email %+v", email)
	}
	logID := "log_" + email.ID.UUID().String()
	body := `{"type":"email.bounced","created_at":"2027-01-05T15:00:00Z","data":{"email_id":"` + logID +
		`","tags":{"workspace":"` + typeid.WorkspaceID(ws).String() + `","message":"` + email.ID.String() + `"}}}`
	resend := func(body, id string, at time.Time, secret string) *httptest.ResponseRecorder {
		ts := strconv.FormatInt(at.Unix(), 10)
		key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(id + "." + ts + "." + body))
		req := httptest.NewRequest(http.MethodPost, "/messaging-callbacks/resend", strings.NewReader(body))
		req.Header.Set("svix-id", id)
		req.Header.Set("svix-timestamp", ts)
		req.Header.Set("svix-signature", "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		return a.plain(req)
	}
	if rec := resend(body, "msg_1", a.clock.now(), "whsec_"+base64.StdEncoding.EncodeToString([]byte("wrong"))); rec.Code !=
		http.StatusForbidden {
		t.Errorf("Resend signed with another secret: %d", rec.Code)
	}
	if rec := resend(body, "msg_1", a.clock.now().Add(-10*time.Minute), resendSecret); rec.Code != http.StatusForbidden {
		t.Errorf("a stale Resend event: %d", rec.Code)
	}
	if rec := resend(body, "msg_1", a.clock.now(), resendSecret); rec.Code != http.StatusNoContent {
		t.Fatalf("a signed Resend event: %d %s", rec.Code, rec.Body)
	}
	// Delivered by the log already, a bounce still fails it, and suppresses the address.
	if m := a.message(ws, email.ID); m.State != messaging.StateFailed || reason(m) != "bounced" {
		t.Errorf("after a bounce: %s %s", m.State, reason(m))
	}
	states := decode[messaging.ConsentStates](t, a.do(ws, http.MethodGet, "/consent-states?address=ada@example.com", "")).States
	if len(states) != 2 || states[0].Suppressed == nil || *states[0].Suppressed != "bounced" || states[0].Allowed {
		t.Errorf("a bounced address's states %+v", states)
	}
}

// A number sends through a carrier only once its registration is approved, and only for the purposes it lists; the log
// transport, which reaches no one, needs none.
func TestSenderRegistration(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &carrier{})
	ws := databasetest.NewTenant()
	rec := a.do(ws, http.MethodPost, "/message-senders", `{"channel":"sms","name":"Acme","address":"+15005550006"}`)
	a.want(rec, http.StatusCreated, "sender")
	sender := decode[messaging.Sender](t, rec)
	if sender.Registration != "pending" || !sender.IsDefault || !slices.Equal(sender.Purposes, []string{"informational"}) {
		t.Errorf("a new number %+v", sender)
	}
	a.agree(ws, "+14155550123")
	body := `{"channel":"sms","to":"+14155550123","body":"Hi.","time_zone":"America/New_York"}`
	if m := a.send(ws, body); m.State != messaging.StateBlocked || reason(m) != "sender_not_registered" {
		t.Errorf("from a pending number: %s %s", m.State, reason(m))
	}
	a.want(a.do(ws, http.MethodPatch, "/message-senders/"+sender.ID.String(), `{"registration":"approved"}`,
		"If-Match", `"1"`), http.StatusOK, "approve")
	if m := a.send(ws, body); m.State != messaging.StateSent {
		t.Errorf("from an approved number: %s %s", m.State, reason(m))
	}
	a.want(a.do(ws, http.MethodPatch, "/message-senders/"+sender.ID.String(), `{"name":"Acme Co"}`,
		"If-Match", `"1"`), http.StatusPreconditionFailed, "a stale If-Match")
	a.want(a.do(ws, http.MethodPost, "/consents", `{"address":"+14155550123","channel":"sms","purpose":"marketing",
		"action":"granted","level":"prior_express_written","names_seller":true,"method":"signed_agreement",
		"source":"in person","evidence":"Signed."}`), http.StatusCreated, "written consent")
	if m := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Offer.","purpose":"marketing",
		"time_zone":"America/New_York"}`); m.State != messaging.StateBlocked || reason(m) != "sender_purpose" {
		t.Errorf("marketing from an informational number: %s %s", m.State, reason(m))
	}
}

// The log transport records what it's given and marks it delivered, and the message's log has every step; the
// workspace's rate holds what's over it.
func TestLogTransportAndRate(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	ct := contactsclient.Contact{ID: typeid.ContactID(uuid.NewV7()), Kind: "person", Name: "Ada",
		Emails: []string{"ada@example.com"}, Phones: []string{"+14155550123"}}
	a.dir.contacts[ws] = map[uuid.UUID]contactsclient.Contact{ct.ID.UUID(): ct}
	a.agree(ws, "+14155550123", "+14155550124")
	m := a.send(ws, `{"channel":"sms","contact_id":"`+ct.ID.String()+`","body":"Héllo — on my way.",
		"record":{"object":"scheduling.visit","id":"visit_1"},"time_zone":"America/New_York"}`)
	if m.State != messaging.StateDelivered || m.To != "+14155550123" || m.Contact == nil || *m.Segments != 1 {
		t.Fatalf("to a contact: %+v", m)
	}
	logged, ok := a.sms.(*messaging.LogTransport)
	if !ok {
		t.Fatal("the harness's texts aren't the log transport")
	}
	sent := logged.Sent()
	if len(sent) != 1 || sent[0].Body != "Héllo — on my way." || sent[0].To != "+14155550123" {
		t.Errorf("the log transport has %+v", sent)
	}
	log := decode[[]messaging.LogEntry](t, a.do(ws, http.MethodGet, "/messages/"+m.ID.String()+"/events", ""))
	var kinds []string
	for _, e := range log {
		kinds = append(kinds, e.Kind)
	}
	if strings.Join(kinds, ",") != "queued,sending,sent,delivered" {
		t.Errorf("log %v", kinds)
	}
	byRecord := decode[[]messaging.Message](t, a.do(ws, http.MethodGet,
		"/messages?record_object=scheduling.visit&record_id=visit_1", ""))
	byContact := decode[[]messaging.Message](t, a.do(ws, http.MethodGet, "/messages?contact_id="+ct.ID.String(), ""))
	if len(byRecord) != 1 || len(byContact) != 1 {
		t.Errorf("by record %d, by contact %d", len(byRecord), len(byContact))
	}
	if rec := a.do(ws, http.MethodPost, "/messages", `{"channel":"sms","contact_id":"`+
		typeid.ContactID(uuid.NewV7()).String()+`","body":"Hi."}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("to another workspace's contact: %d", rec.Code)
	}
	states := decode[messaging.ConsentStates](t, a.do(ws, http.MethodGet, "/consent-states?contact_id="+
		ct.ID.String(), "")).States
	if len(states) != 4 {
		t.Errorf("a contact's states %+v", states)
	}
	a.want(a.do(ws, http.MethodPatch, "/messaging-settings", `{"rate_per_minute":1}`), http.StatusOK, "rate")
	if m := a.send(ws, `{"channel":"sms","to":"+14155550124","body":"Hi.","time_zone":"America/New_York"}`); m.State !=
		messaging.StateHeld || reason(m) != "rate_limited" {
		t.Errorf("over the rate: %s %s", m.State, reason(m))
	}
}

// A message not yet gone can be cancelled, and is never sent; one that failed can be sent again, through every check.
func TestCancelAndResend(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	a.agree(ws, "+14155550123")
	later := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Tomorrow.","not_before":"2027-01-06T15:00:00Z",
		"time_zone":"America/New_York"}`)
	if later.State != messaging.StateQueued {
		t.Fatalf("for later: %s", later.State)
	}
	rec := a.do(ws, http.MethodPost, "/messages/"+later.ID.String()+"/cancellations", "")
	a.want(rec, http.StatusOK, "cancel")
	a.clock.set(time.Date(2027, 1, 6, 15, 0, 0, 0, time.UTC))
	if err := a.svc.DeliverNow(t.Context(), ws, later.ID.UUID(), ""); err != nil {
		t.Fatal(err)
	}
	if m := a.message(ws, later.ID); m.State != messaging.StateCancelled {
		t.Errorf("cancelled, then due: %s", m.State)
	}
	a.want(a.do(ws, http.MethodPost, "/messages/"+later.ID.String()+"/cancellations", ""), http.StatusConflict,
		"cancel again")
	blocked := a.send(ws, `{"channel":"sms","to":"+14155550123","body":"Hi."}`)
	if blocked.State != messaging.StateBlocked {
		t.Fatalf("no zone: %s", blocked.State)
	}
	rec = a.do(ws, http.MethodPost, "/messages/"+later.ID.String()+"/resends", `{}`)
	a.want(rec, http.StatusAccepted, "resend")
	again := a.message(ws, decode[messaging.Message](t, rec).ID)
	if again.ResendOf == nil || *again.ResendOf != later.ID || again.Body != "Tomorrow." ||
		again.State != messaging.StateDelivered {
		t.Errorf("resent %+v", again)
	}
}

// Templates are versioned: a change to their words is a new version, and a message keeps the one it was made from.
func TestTemplatesAreVersioned(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := a.workspace()
	rec := a.do(ws, http.MethodPost, "/message-templates", `{"key":"reminder","name":"Reminder",
		"purpose":"informational","email_subject":"Your visit {{ day }}","email_body":"See you {{ day }}, {{ name }}.",
		"sms_body":"See you {{ day }}."}`)
	a.want(rec, http.StatusCreated, "template")
	tpl := decode[messaging.Template](t, rec)
	if !slices.Equal(tpl.Variables, []string{"day", "name"}) || tpl.CurrentVersion != 1 {
		t.Errorf("template %+v", tpl)
	}
	a.want(a.do(ws, http.MethodPost, "/message-templates", `{"key":"reminder","name":"Again","purpose":"informational",
		"sms_body":"x"}`), http.StatusConflict, "a key in use")
	a.want(a.do(ws, http.MethodPost, "/message-templates", `{"key":"offer","name":"Offer","purpose":"marketing",
		"urgent":true,"sms_body":"x"}`), http.StatusUnprocessableEntity, "urgent marketing")
	if rec := a.do(ws, http.MethodPost, "/messages", `{"channel":"email","to":"ada@example.com","template":"reminder",
		"variables":{"day":"Thursday"}}`); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "name") {
		t.Errorf("a missing variable: %d %s", rec.Code, rec.Body)
	}
	a.agree(ws, "+14155550123")
	first := a.send(ws, `{"channel":"email","to":"ada@example.com","template":"reminder",
		"variables":{"day":"Thursday","name":"Ada"}}`)
	rec = a.do(ws, http.MethodPatch, "/message-templates/"+tpl.ID.String(), `{"sms_body":"Visit {{ day }}."}`)
	a.want(rec, http.StatusOK, "change")
	if got := decode[messaging.Template](t, rec); got.CurrentVersion != 2 || got.EmailBody != tpl.EmailBody {
		t.Errorf("changed %+v", got)
	}
	second := a.send(ws, `{"channel":"sms","to":"+14155550123","template":"reminder","variables":{"day":"Friday"},
		"time_zone":"America/New_York"}`)
	if *first.TemplateVersion != 1 || *second.TemplateVersion != 2 || second.Body != "Visit Friday." ||
		first.Subject != "Your visit Thursday" {
		t.Errorf("versions %d %d, %q %q", *first.TemplateVersion, *second.TemplateVersion, first.Subject, second.Body)
	}
	versions := decode[[]messaging.TemplateVersion](t, a.do(ws, http.MethodGet, "/message-templates/"+tpl.ID.String()+
		"/versions", ""))
	if len(versions) != 2 || versions[0].Number != 2 {
		t.Errorf("versions %+v", versions)
	}
	a.want(a.do(ws, http.MethodDelete, "/message-templates/"+tpl.ID.String(), ""), http.StatusNoContent, "delete")
	// The feed reads only what every transaction before it has finished, in the whole cluster: other packages' tests
	// share it, and under the race detector theirs can run for seconds.
	var feed []messaging.TemplateChange
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		if feed = decode[[]messaging.TemplateChange](t, a.do(ws, http.MethodGet, "/message-templates/changes",
			"")); len(feed) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(feed) != 1 || feed[0].DeletedAt == nil {
		t.Errorf("feed %+v", feed)
	}
}
