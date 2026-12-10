package webhooks_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"io"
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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/webhooks"
)

// receiver stands in for a workspace's server: every delivery to any URL reaches its handler, answering as answer
// says, and it keeps each request it's sent. It sends as the guarded fetcher does, never following a redirect and
// cutting a long answer, but to the test's own machine, which the fetcher rightly refuses.
type receiver struct {
	srv    *httptest.Server
	mu     sync.Mutex
	got    []received
	answer func(w http.ResponseWriter, r *http.Request)
}

type received struct {
	url    string
	header http.Header
	body   []byte
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{answer: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.got = append(r.got, received{url: req.Header.Get("X-Test-Url"), header: req.Header.Clone(), body: body})
		answer := r.answer
		r.mu.Unlock()
		answer(w, req)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *receiver) Post(ctx context.Context, rawURL string, header http.Header, body []byte) (*fetch.Response,
	error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.srv.URL+u.Path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header = header.Clone()
	req.Header.Set("X-Test-Url", rawURL)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	got, _ := io.ReadAll(io.LimitReader(res.Body, webhooks.MaxResponseBody+1))
	out := &fetch.Response{Status: res.StatusCode, Header: res.Header, Body: got}
	if len(got) > webhooks.MaxResponseBody {
		out.Body, out.Truncated = got[:webhooks.MaxResponseBody], true
	}
	return out, nil
}

func (r *receiver) requests() []received {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

func (r *receiver) answerWith(fn func(w http.ResponseWriter, r *http.Request)) {
	r.mu.Lock()
	r.answer = fn
	r.mu.Unlock()
}

// clock is a time a test moves on by hand.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }

func (c *clock) advance(d time.Duration) { c.mu.Lock(); c.at = c.at.Add(d); c.mu.Unlock() }

// api is the service's routes against the test database, and its worker, for the workspaces a test makes: a request
// acts as a person in one of them, with a role, as the edge makes it from their membership.
type api struct {
	t     *testing.T
	pool  *pgxpool.Pool
	svc   *webhooks.Service
	mux   *http.ServeMux
	recv  *receiver
	clock *clock
	user  uuid.UUID
}

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	svc := webhooks.New(nil)
	return databasetest.Open(t, securitylog.Source(), migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
}

func newAPI(t *testing.T, workspaces ...uuid.UUID) *api {
	t.Helper()
	pool := open(t)
	a := &api{t: t, pool: pool, recv: newReceiver(t), clock: &clock{at: time.Now()}, user: uuid.NewV7()}
	a.svc = webhooks.New(pool).WithSender(a.recv).WithClock(a.clock.now).WithWorkspaces(workspaces...)
	a.mux = http.NewServeMux()
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

func (a *api) do(workspace uuid.UUID, role auth.Role, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.doWith(workspace, role, method, path, body, nil)
}

// doWith sends a request in workspace as a member with role. path is within the workspace (/webhooks...), except
// one that starts elsewhere.
func (a *api) doWith(workspace uuid.UUID, role auth.Role, method, path, body string,
	headers http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	if strings.HasPrefix(path, "/webhooks") {
		path = "/workspaces/" + typeid.WorkspaceID(workspace).String() + path
	}
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	maps.Copy(req.Header, headers)
	ctx := tenancy.WithTenant(auth.WithUser(req.Context(), a.user), workspace)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: workspace, Role: role})
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

type created struct {
	webhooks.Webhook
	Secret string `json:"secret"`
}

func (a *api) create(workspace uuid.UUID, body string) created {
	a.t.Helper()
	rec := a.do(workspace, auth.RoleAdmin, http.MethodPost, "/webhooks", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /webhooks: %d %s", rec.Code, rec.Body)
	}
	var c created
	decode(a.t, rec, &c)
	if want := "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/webhooks/" + c.ID.String(); rec.Header().Get("Location") != want {
		a.t.Errorf("Location %q, want %s", rec.Header().Get("Location"), want)
	}
	return c
}

// deliveries lists a webhook's deliveries, newest first.
func (a *api) deliveries(workspace uuid.UUID, webhook string) []webhooks.Delivery {
	a.t.Helper()
	rec := a.do(workspace, auth.RoleOwner, http.MethodGet, "/webhooks/"+webhook+"/deliveries", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET deliveries: %d %s", rec.Code, rec.Body)
	}
	var out []webhooks.Delivery
	decode(a.t, rec, &out)
	return out
}

// send runs the worker's claim once, as every API process does, and says how many it claimed.
func (a *api) send() int {
	a.t.Helper()
	n, err := a.svc.SendDue(a.t.Context())
	if err != nil {
		a.t.Fatalf("SendDue: %v", err)
	}
	return n
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
}

// verify reports whether one of the request's signatures is secret's over its ID, its timestamp and its body, as a
// receiver checks, written out here rather than calling Sign.
func verify(r received, secret string) bool {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(r.header.Get("webhook-id") + "." + r.header.Get("webhook-timestamp") + "."))
	mac.Write(r.body)
	want := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return slices.Contains(strings.Split(r.header.Get("webhook-signature"), " "), want)
}

func TestWebhooks(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)

	hook := a.create(ws, `{"url":"https://hooks.example.com/a","description":"  Order sync "}`)
	if !strings.HasPrefix(hook.Secret, "whsec_") || hook.SecretHint != "whsec_…"+hook.Secret[len(hook.Secret)-4:] ||
		hook.Description != "Order sync" || !hook.Active || hook.EventTypes == nil || len(hook.EventTypes) != 0 ||
		hook.PreviousSecretExpiresAt != nil {
		t.Errorf("created %+v", hook)
	}

	rec := a.do(ws, auth.RoleAdmin, http.MethodGet, "/webhooks/"+hook.ID.String(), "")
	var got webhooks.Webhook
	decode(t, rec, &got)
	if rec.Code != http.StatusOK || got.ID != hook.ID || got.SecretHint != hook.SecretHint ||
		strings.Contains(rec.Body.String(), hook.Secret) {
		t.Errorf("GET: %d %s", rec.Code, rec.Body)
	}

	second := a.create(ws, `{"url":"https://hooks.example.com/b","active":false}`)
	var list []webhooks.Webhook
	decode(t, a.do(ws, auth.RoleOwner, http.MethodGet, "/webhooks", ""), &list)
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != hook.ID || list[0].Active {
		t.Errorf("list %+v", list)
	}

	rec = a.do(ws, auth.RoleAdmin, http.MethodPatch, "/webhooks/"+hook.ID.String(),
		`{"url":"https://hooks.example.com/c","description":null,"active":false}`)
	decode(t, rec, &got)
	if rec.Code != http.StatusOK || got.URL != "https://hooks.example.com/c" || got.Description != "" || got.Active {
		t.Errorf("PATCH: %d %s", rec.Code, rec.Body)
	}
	// Switched off, its pending ping failed unsent, and pinging it is refused.
	if d := a.deliveries(ws, hook.ID.String()); len(d) != 1 || d[0].State != "failed" || d[0].AttemptCount != 0 {
		t.Errorf("deliveries once switched off: %+v", d)
	}
	if a.send() != 0 || len(a.recv.requests()) != 0 {
		t.Error("an inactive webhook was sent something")
	}
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/webhooks/"+hook.ID.String()+"/pings", ""); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("pinging an inactive webhook: %d", rec.Code)
	}

	for range 2 {
		if rec := a.do(ws, auth.RoleAdmin, http.MethodDelete, "/webhooks/"+hook.ID.String(), ""); rec.Code !=
			http.StatusNoContent {
			t.Errorf("DELETE: %d", rec.Code)
		}
	}
	if rec := a.do(ws, auth.RoleAdmin, http.MethodGet, "/webhooks/"+hook.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET after DELETE: %d", rec.Code)
	}

	// Each change is in the workspace's security log, naming the webhook and never its URL or secret.
	var actions []string
	err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), `SELECT action || ' ' || (subjects->>'webhook_id')
			FROM securitylog.workspace_events ORDER BY id`)
		if err != nil {
			return err
		}
		actions, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	want := []string{securitylog.WebhookCreated + " " + hook.ID.UUID().String(), securitylog.WebhookCreated + " " + second.ID.UUID().String(),
		securitylog.WebhookUpdated + " " + hook.ID.UUID().String(), securitylog.WebhookDeleted + " " + hook.ID.UUID().String()}
	if err != nil || !slices.Equal(actions, want) {
		t.Errorf("security log %v, %v, want %v", actions, err, want)
	}
}

// Only owners and admins manage a workspace's webhooks: a member is told so, never shown one.
func TestMembersDontManageWebhooks(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	hook := a.create(ws, `{"url":"https://hooks.example.com/a"}`)
	for _, op := range []struct{ method, path, body string }{
		{http.MethodGet, "/webhooks", ""},
		{http.MethodPost, "/webhooks", `{"url":"https://hooks.example.com/b"}`},
		{http.MethodGet, "/webhooks/" + hook.ID.String(), ""},
		{http.MethodPatch, "/webhooks/" + hook.ID.String(), `{"active":false}`},
		{http.MethodDelete, "/webhooks/" + hook.ID.String(), ""},
		{http.MethodPost, "/webhooks/" + hook.ID.String() + "/secrets", ""},
		{http.MethodPost, "/webhooks/" + hook.ID.String() + "/pings", ""},
		{http.MethodGet, "/webhooks/" + hook.ID.String() + "/deliveries", ""},
	} {
		if rec := a.do(ws, auth.RoleMember, op.method, op.path, op.body); rec.Code != http.StatusForbidden {
			t.Errorf("a member's %s %s: %d %s", op.method, op.path, rec.Code, rec.Body)
		}
	}
}

// A workspace never sees, changes or sends to another's webhooks, nor reads their deliveries: each answer is a
// missing one's.
func TestAnotherWorkspacesWebhooksAreNotFound(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, acme, globex)
	hook := a.create(acme, `{"url":"https://hooks.example.com/a"}`)
	ping := a.deliveries(acme, hook.ID.String())[0]
	missing, missingDelivery := typeid.WebhookID(uuid.NewV7()).String(), typeid.DeliveryID(uuid.NewV7()).String()
	for _, op := range []struct{ method, path, missing, body string }{
		{http.MethodGet, "/webhooks/" + hook.ID.String(), "/webhooks/" + missing, ""},
		{http.MethodPatch, "/webhooks/" + hook.ID.String(), "/webhooks/" + missing, `{"active":false}`},
		{http.MethodPost, "/webhooks/" + hook.ID.String() + "/secrets", "/webhooks/" + missing + "/secrets", ""},
		{http.MethodPost, "/webhooks/" + hook.ID.String() + "/pings", "/webhooks/" + missing + "/pings", ""},
		{http.MethodGet, "/webhooks/" + hook.ID.String() + "/deliveries", "/webhooks/" + missing + "/deliveries", ""},
		{http.MethodGet, "/webhooks/" + hook.ID.String() + "/deliveries/" + ping.ID.String(),
			"/webhooks/" + hook.ID.String() + "/deliveries/" + missingDelivery, ""},
		{http.MethodPost, "/webhooks/" + hook.ID.String() + "/deliveries/" + ping.ID.String() + "/redeliveries",
			"/webhooks/" + hook.ID.String() + "/deliveries/" + missingDelivery + "/redeliveries", ""},
	} {
		rec := a.do(globex, auth.RoleOwner, op.method, op.path, op.body)
		gone := a.do(globex, auth.RoleOwner, op.method, op.missing, op.body)
		if rec.Code != http.StatusNotFound || gone.Code != http.StatusNotFound {
			t.Errorf("%s %s in another workspace: %d %s; a missing one: %d", op.method, op.path, rec.Code, rec.Body,
				gone.Code)
		}
	}
	if rec := a.do(globex, auth.RoleOwner, http.MethodDelete, "/webhooks/"+hook.ID.String(), ""); rec.Code !=
		http.StatusNoContent {
		t.Errorf("DELETE another workspace's: %d", rec.Code)
	}
	var list []webhooks.Webhook
	decode(t, a.do(globex, auth.RoleOwner, http.MethodGet, "/webhooks", ""), &list)
	if len(list) != 0 {
		t.Errorf("another workspace's list: %+v", list)
	}
	// Still there, unchanged, for its own.
	var got webhooks.Webhook
	decode(t, a.do(acme, auth.RoleOwner, http.MethodGet, "/webhooks/"+hook.ID.String(), ""), &got)
	if !got.Active || got.SecretHint != hook.SecretHint {
		t.Errorf("acme's webhook after globex's tries: %+v", got)
	}
	if d := a.deliveries(acme, hook.ID.String()); len(d) != 1 {
		t.Errorf("acme's deliveries after globex's tries: %+v", d)
	}
}

// A URL the guarded fetcher would never send to is refused as it's given: not https, another port, credentials in
// it, or an address or name off the public internet.
func TestURLsRefused(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	for _, u := range []string{
		"http://hooks.example.com/a", "https://hooks.example.com:8443/a", "https://user:pw@hooks.example.com/a",
		"https://127.0.0.1/a", "https://10.0.0.1/a", "https://169.254.169.254/latest", "https://[::1]/a",
		"https://[fdaa::3]/a", "https://localhost/a", "https://db.internal/a", "ftp://hooks.example.com/a",
		"hooks.example.com/a", "https://hooks.example.com/a#frag",
	} {
		rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks", `{"url":"`+u+`"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", u, rec.Code, rec.Body)
		}
	}
	hook := a.create(ws, `{"url":"https://hooks.example.com/a"}`)
	if rec := a.do(ws, auth.RoleOwner, http.MethodPatch, "/webhooks/"+hook.ID.String(), `{"url":"https://10.0.0.1/a"}`); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("changing to a private address: %d", rec.Code)
	}
}

// Only the catalog's types are subscribed to, and never the ping, which every webhook gets anyway.
func TestEventTypes(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	for _, types := range []string{`["ping"]`, `["workspace.member.added"]`, `["nope"]`} {
		if rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks",
			`{"url":"https://hooks.example.com/a","event_types":`+types+`}`); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("event_types %s: %d %s", types, rec.Code, rec.Body)
		}
	}
	rec := a.do(ws, auth.RoleOwner, http.MethodGet, "/webhook-event-types", "")
	var catalog []webhooks.EventTypeOut
	decode(t, rec, &catalog)
	if rec.Code != http.StatusOK || len(catalog) != 1 || catalog[0].Name != "ping" || !catalog[0].Always ||
		!strings.HasPrefix(rec.Header().Get("Cache-Control"), "public") {
		t.Errorf("the catalog: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}

// A workspace may have 20 webhooks.
func TestEndpointLimit(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	for i := range webhooks.MaxEndpoints {
		a.create(ws, `{"url":"https://hooks.example.com/`+strconv.Itoa(i)+`","active":false}`)
	}
	if rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks", `{"url":"https://hooks.example.com/x"}`); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("the 21st: %d", rec.Code)
	}
}

// A new webhook is pinged: the worker sends it, signed as Standard Webhooks signs, and keeps what came of it.
func TestPingDelivered(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.recv.answerWith(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	if n := a.send(); n != 1 {
		t.Fatalf("claimed %d, want the ping", n)
	}
	got := a.recv.requests()
	if len(got) != 1 {
		t.Fatalf("received %d", len(got))
	}
	r := got[0]
	var body struct {
		Type string `json:"type"`
		Data struct {
			WebhookID   string `json:"webhook_id"`
			WorkspaceID string `json:"workspace_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(r.body, &body)
	ts, _ := strconv.ParseInt(r.header.Get("webhook-timestamp"), 10, 64)
	if r.url != "https://hooks.example.com/in" || r.header.Get("Content-Type") != "application/json" ||
		r.header.Get("User-Agent") != webhooks.UserAgent || !verify(r, hook.Secret) ||
		ts != a.clock.now().Unix() || body.Type != "ping" || body.Data.WebhookID != hook.ID.String() ||
		body.Data.WorkspaceID != typeid.WorkspaceID(ws).String() {
		t.Errorf("the ping: %s %v %s", r.url, r.header, r.body)
	}

	d := a.deliveries(ws, hook.ID.String())
	if len(d) != 1 || d[0].State != "succeeded" || d[0].AttemptCount != 1 || d[0].NextAttemptAt != nil ||
		d[0].EventID.String() != r.header.Get("webhook-id") || d[0].RequestBody != string(r.body) || d[0].LastAttempt == nil {
		t.Fatalf("its delivery: %+v", d)
	}
	last := d[0].LastAttempt
	if last.Outcome != "succeeded" || last.ResponseStatus == nil || *last.ResponseStatus != 200 ||
		last.ResponseBody == nil || *last.ResponseBody != "ok" || last.ResponseHeaders["content-type"] != "text/plain" ||
		last.RequestHeaders["webhook-signature"] != r.header.Get("webhook-signature") || last.Error != nil {
		t.Errorf("its attempt: %+v", last)
	}
	if a.send() != 0 {
		t.Error("a delivered ping was claimed again")
	}

	// Asked for again, it's a new delivery of the same event, with the same webhook-id.
	rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/webhooks/"+hook.ID.String()+"/deliveries/"+d[0].ID.String()+"/redeliveries", "")
	var again webhooks.Delivery
	decode(t, rec, &again)
	if rec.Code != http.StatusCreated || again.ID == d[0].ID || again.EventID != d[0].EventID ||
		again.RedeliveryOf == nil || *again.RedeliveryOf != d[0].ID || again.State != "pending" {
		t.Errorf("redelivery: %d %s", rec.Code, rec.Body)
	}
	a.send()
	if got := a.recv.requests(); len(got) != 2 || got[1].header.Get("webhook-id") != r.header.Get("webhook-id") ||
		!bytes.Equal(got[1].body, r.body) {
		t.Errorf("redelivered: %d requests", len(got))
	}

	// Its attempts, in full.
	rec = a.do(ws, auth.RoleAdmin, http.MethodGet, "/webhooks/"+hook.ID.String()+"/deliveries/"+again.ID.String(), "")
	var full webhooks.DeliveryWithAttempts
	decode(t, rec, &full)
	if rec.Code != http.StatusOK || len(full.Attempts) != 1 || full.State != "succeeded" {
		t.Errorf("GET the delivery: %d %s", rec.Code, rec.Body)
	}
}

// A failed attempt is tried again on the schedule, each after the one before, until the schedule runs out; a redirect
// is a failure, never followed.
func TestRetrySchedule(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.recv.answerWith(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://hooks.example.com/elsewhere", http.StatusTemporaryRedirect)
	})
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	for i := range webhooks.Schedule {
		if n := a.send(); n != 1 {
			t.Fatalf("attempt %d: claimed %d", i+1, n)
		}
		d := a.deliveries(ws, hook.ID.String())[0]
		if d.AttemptCount != i+1 || d.LastAttempt.Outcome != "failed" || *d.LastAttempt.ResponseStatus != 307 {
			t.Fatalf("after attempt %d: %+v", i+1, d)
		}
		if i == len(webhooks.Schedule)-1 {
			if d.State != "failed" || d.NextAttemptAt != nil {
				t.Errorf("after the last: %+v", d)
			}
			break
		}
		wait := webhooks.Schedule[i+1]
		if d.State != "pending" || d.NextAttemptAt == nil || !d.NextAttemptAt.Equal(a.clock.now().Add(wait).
			Truncate(time.Microsecond)) {
			t.Fatalf("after attempt %d: next %v, want %v later", i+1, d.NextAttemptAt, wait)
		}
		a.clock.advance(wait - time.Millisecond)
		if n := a.send(); n != 0 {
			t.Fatalf("before attempt %d is due: claimed %d", i+2, n)
		}
		a.clock.advance(time.Millisecond)
	}
	a.clock.advance(48 * time.Hour)
	if n := a.send(); n != 0 {
		t.Errorf("after the schedule ran out: claimed %d", n)
	}
	for _, r := range a.recv.requests() {
		if r.url != "https://hooks.example.com/in" {
			t.Errorf("a redirect was followed: %s", r.url)
		}
	}
	if got := len(a.recv.requests()); got != len(webhooks.Schedule) {
		t.Errorf("%d attempts, want %d", got, len(webhooks.Schedule))
	}
}

// The guard holds at each attempt, not only when a URL is given: a webhook whose host has come to name an address off
// the public internet is sent nothing, and the attempt says why.
func TestGuardedAtEachAttempt(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	guarded := webhooks.New(a.pool).WithClock(a.clock.now).WithWorkspaces(ws) // the guarded fetcher, as deployed
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	// As if its name now resolved to the machine's own: the API checks a name only by resolving it, at each attempt.
	err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE webhooks.endpoints SET url = 'https://127.0.0.1/in'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := guarded.SendDue(t.Context()); n != 1 || err != nil {
		t.Fatalf("SendDue: %d, %v", n, err)
	}
	d := a.deliveries(ws, hook.ID.String())[0]
	if d.State != "pending" || d.LastAttempt == nil || d.LastAttempt.ResponseStatus != nil ||
		d.LastAttempt.Error == nil || !strings.Contains(*d.LastAttempt.Error, "public internet") {
		t.Errorf("an attempt at a private address: %+v %+v", d, d.LastAttempt)
	}
}

// After a rotation, each delivery is signed by the new secret and the one before, until the one before expires; a
// second rotation stops the oldest at once.
func TestRotation(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	a.send() // the ping, by the first secret
	rotate := func() (string, *time.Time) {
		t.Helper()
		rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks/"+hook.ID.String()+"/secrets", "")
		var out struct {
			Secret                  string     `json:"secret"`
			PreviousSecretExpiresAt *time.Time `json:"previous_secret_expires_at"`
		}
		decode(t, rec, &out)
		if rec.Code != http.StatusCreated || !strings.HasPrefix(out.Secret, "whsec_") ||
			rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("rotating: %d %s", rec.Code, rec.Body)
		}
		return out.Secret, out.PreviousSecretExpiresAt
	}
	ping := func() received {
		t.Helper()
		if rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks/"+hook.ID.String()+"/pings", ""); rec.Code !=
			http.StatusCreated {
			t.Fatalf("ping: %d %s", rec.Code, rec.Body)
		}
		a.send()
		got := a.recv.requests()
		return got[len(got)-1]
	}

	second, expires := rotate()
	if expires == nil || !expires.Equal(a.clock.now().Add(webhooks.RotationOverlap).Truncate(time.Microsecond)) {
		t.Errorf("the first secret expires %v", expires)
	}
	r := ping()
	if sigs := strings.Split(r.header.Get("webhook-signature"), " "); len(sigs) != 2 || !verify(r, second) ||
		!verify(r, hook.Secret) {
		t.Errorf("while rotating: %v", r.header.Get("webhook-signature"))
	}
	var got webhooks.Webhook
	decode(t, a.do(ws, auth.RoleOwner, http.MethodGet, "/webhooks/"+hook.ID.String(), ""), &got)
	if got.SecretHint != "whsec_…"+second[len(second)-4:] || got.PreviousSecretExpiresAt == nil {
		t.Errorf("the webhook while rotating: %+v", got)
	}

	third, _ := rotate()
	if r := ping(); verify(r, hook.Secret) || !verify(r, second) || !verify(r, third) {
		t.Errorf("rotated again: %v", r.header.Get("webhook-signature"))
	}
	a.clock.advance(webhooks.RotationOverlap + time.Second)
	if r := ping(); strings.Contains(r.header.Get("webhook-signature"), " ") || !verify(r, third) {
		t.Errorf("once the one before expired: %v", r.header.Get("webhook-signature"))
	}
}

// A retried add, with the same Idempotency-Key, answers as the first did, without the secret, which is never shown
// twice, and adds nothing.
func TestCreateRetried(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	key := http.Header{idempotency.Header: {"add-" + uuid.NewV7().String()}}
	body := `{"url":"https://hooks.example.com/in","active":false}`
	first := a.doWith(ws, auth.RoleOwner, http.MethodPost, "/webhooks", body, key)
	again := a.doWith(ws, auth.RoleOwner, http.MethodPost, "/webhooks", body, key)
	var one, two created
	decode(t, first, &one)
	decode(t, again, &two)
	if first.Code != http.StatusCreated || again.Code != http.StatusCreated || one.ID != two.ID || one.Secret == "" ||
		two.Secret != "" || again.Header().Get(idempotency.ReplayedHeader) != "true" {
		t.Errorf("retried: %d %s; %d %s", first.Code, first.Body, again.Code, again.Body)
	}
}

// Two workers at once, as on two API machines, never send one delivery twice: each claims what the other hasn't.
func TestWorkersShareTheWork(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.recv.answerWith(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(5 * time.Millisecond) // long enough for the two to overlap
		w.WriteHeader(http.StatusNoContent)
	})
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	const pings = 40
	for range pings {
		if rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks/"+hook.ID.String()+"/pings", ""); rec.Code !=
			http.StatusCreated {
			t.Fatalf("ping: %d", rec.Code)
		}
	}
	other := webhooks.New(a.pool).WithSender(a.recv).WithClock(a.clock.now).WithWorkspaces(ws)
	var wg sync.WaitGroup
	for _, svc := range []*webhooks.Service{a.svc, other} {
		wg.Go(func() {
			for {
				n, err := svc.SendDue(t.Context())
				if err != nil {
					t.Error(err)
					return
				}
				if n == 0 {
					return
				}
			}
		})
	}
	wg.Wait()
	seen := map[string]int{}
	for _, r := range a.recv.requests() {
		seen[r.header.Get("webhook-id")]++
	}
	if len(seen) != pings+1 {
		t.Errorf("%d events received, want %d", len(seen), pings+1)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("event %s sent %d times", id, n)
		}
	}
}

// The worker runs until it's told to stop, sending a delivery as soon as one is made in its process.
func TestWorkStops(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		a.svc.Work(ctx)
		close(done)
	}()
	a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	deadline := time.Now().Add(webhooks.PollInterval - time.Second)
	for len(a.recv.requests()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(a.recv.requests()) != 1 {
		t.Error("the ping wasn't sent before the worker's next look")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the worker didn't stop")
	}
}
