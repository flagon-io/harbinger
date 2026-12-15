package webhooks_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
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

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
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

// api is the service's routes against the test database, and its job runner, for the workspaces a test makes: a
// request acts as a person in one of them, with a role, as the edge makes it from their membership.
type api struct {
	t          *testing.T
	pool       *pgxpool.Pool
	svc        *webhooks.Service
	keys       *secretbox.Keys
	mux        *http.ServeMux
	recv       *receiver
	clock      *clock
	user       uuid.UUID
	workspaces []uuid.UUID
}

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	svc := webhooks.New(nil)
	return databasetest.Open(t, append(append([]migrate.Source{securitylog.Source()}, svc.Components()...),
		migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})...)
}

func newAPI(t *testing.T, workspaces ...uuid.UUID) *api {
	t.Helper()
	pool := open(t)
	a := &api{t: t, pool: pool, recv: newReceiver(t), clock: &clock{at: time.Now()}, user: uuid.NewV7(),
		keys: secretbox.Ephemeral(), workspaces: workspaces}
	a.svc = webhooks.New(pool).WithSender(a.recv).WithClock(a.clock.now).WithSecrets(a.keys).
		WithProducers(webhooks.Producer{Types: tenantsclient.EventTypes()}).
		WithWorkspaces(workspaces...)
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
	// The access the edge would compile from the membership.
	ctx = access.WithAccess(ctx, access.Builtin(role))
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

// send runs the test's workspaces' delivery jobs, as every API machine's runner does, as if each were due by now: a
// test moves its own clock, which a job's due time, the database's, doesn't follow. It says how many attempts reached
// the receiver.
func (a *api) send() int {
	a.t.Helper()
	before := len(a.recv.requests())
	a.due()
	if _, err := a.svc.RunDue(a.t.Context(), 100); err != nil {
		a.t.Fatalf("RunDue: %v", err)
	}
	return len(a.recv.requests()) - before
}

// due makes the test's workspaces' queued delivery jobs due now.
func (a *api) due() {
	a.t.Helper()
	ids := make([]string, 0, len(a.workspaces))
	for _, ws := range a.workspaces {
		ids = append(ids, ws.String())
	}
	if _, err := a.pool.Exec(a.t.Context(), `UPDATE webhooks.jobs SET run_at = now()
		WHERE kind = 'webhooks.deliver' AND status = 'queued' AND payload->>'workspace_id' = ANY($1)`, ids); err != nil {
		a.t.Fatal(err)
	}
}

// job is how a delivery's job stands: its status and last error, or "" when there's none.
func (a *api) job(delivery typeid.DeliveryID) (status string, lastError *string) {
	a.t.Helper()
	err := a.pool.QueryRow(a.t.Context(), `SELECT status, last_error FROM webhooks.jobs
		WHERE kind = 'webhooks.deliver' AND key = $1 ORDER BY created_at DESC LIMIT 1`, delivery.UUID().String()).
		Scan(&status, &lastError)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		a.t.Fatal(err)
	}
	return status, lastError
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
	for _, types := range []string{`["ping"]`, `["workspace.created"]`, `["nope"]`} {
		if rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks",
			`{"url":"https://hooks.example.com/a","event_types":`+types+`}`); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("event_types %s: %d %s", types, rec.Code, rec.Body)
		}
	}
	rec := a.do(ws, auth.RoleOwner, http.MethodGet, "/webhook-event-types", "")
	var catalog []webhooks.EventTypeOut
	decode(t, rec, &catalog)
	if rec.Code != http.StatusOK || len(catalog) < 2 || catalog[0].Name != "ping" || !catalog[0].Always ||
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
	// Out of attempts, its job is kept failed, for an operator to see beside the delivery's own record.
	d := a.deliveries(ws, hook.ID.String())[0]
	if status, lastError := a.job(d.ID); status != "failed" || lastError == nil ||
		!strings.Contains(*lastError, "attempts failed") {
		t.Errorf("the delivery's job: %q %v", status, lastError)
	}
}

// The guard holds at each attempt, not only when a URL is given: a webhook whose host has come to name an address off
// the public internet is sent nothing, and the attempt says why.
func TestGuardedAtEachAttempt(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	guarded := webhooks.New(a.pool).WithClock(a.clock.now).WithSecrets(a.keys).WithWorkspaces(ws) // the guarded fetcher
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	// As if its name now resolved to the machine's own: the API checks a name only by resolving it, at each attempt.
	err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE webhooks.endpoints SET url = 'https://127.0.0.1/in'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := guarded.RunDue(t.Context(), 10); n != 1 || err != nil {
		t.Fatalf("RunDue: %d, %v", n, err)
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

// A client that works offline names the webhook it adds: sent again, the same ID is the same webhook, answered as it
// is with 200 and without its secret, never a second. The ID is the workspace's own: another workspace may add a
// webhook with it, unaware of the first. An ID that isn't a UUIDv7's is refused. Each change is its next version, its
// ETag, and a change or removal at a version it no longer has is 412.
func TestCreateWithItsID(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, acme, globex)
	id := typeid.WebhookID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","url":"https://hooks.example.com/in","active":false}`
	made := a.create(acme, body)
	if made.ID != id || made.Version != 1 || made.Secret == "" {
		t.Fatalf("added: %+v, want %s at version 1, with its secret", made, id)
	}
	rec := a.do(acme, auth.RoleAdmin, http.MethodPost, "/webhooks", body)
	var again created
	decode(t, rec, &again)
	if rec.Code != http.StatusOK || again.ID != id || again.Secret != "" || again.SecretHint != made.SecretHint {
		t.Errorf("sent again: %d %s, want 200 and the webhook as it is, without its secret", rec.Code, rec.Body)
	}
	if rec := a.do(acme, auth.RoleAdmin, http.MethodPost, "/webhooks", `{"id":"`+id.String()+
		`","url":"https://hooks.example.com/elsewhere","active":false}`); rec.Code != http.StatusConflict {
		t.Errorf("sent again, changed: %d %s, want 409", rec.Code, rec.Body)
	}
	var list []webhooks.Webhook
	decode(t, a.do(acme, auth.RoleAdmin, http.MethodGet, "/webhooks", ""), &list)
	if len(list) != 1 {
		t.Errorf("Acme's webhooks: %d, want 1", len(list))
	}
	if theirs := a.create(globex, body); theirs.ID != id || theirs.Secret == made.Secret {
		t.Errorf("Globex's webhook with the same ID: %+v", theirs)
	}
	rec = a.doWith(acme, auth.RoleAdmin, http.MethodPatch, "/webhooks/"+id.String(), `{"description":"Sync"}`,
		http.Header{"If-Match": {`"1"`}})
	var changed webhooks.Webhook
	decode(t, rec, &changed)
	if rec.Code != http.StatusOK || changed.Version != 2 || rec.Header().Get("ETag") != `"2"` {
		t.Errorf("changed at version 1: %d %s, want version 2", rec.Code, rec.Body)
	}
	// The add, sent again after the change, is still the add that made it.
	if rec := a.do(acme, auth.RoleAdmin, http.MethodPost, "/webhooks", body); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"description":"Sync"`) {
		t.Errorf("sent again after a change: %d %s, want 200 and the webhook as it is", rec.Code, rec.Body)
	}
	if rec := a.do(acme, auth.RoleAdmin, http.MethodGet, "/webhooks/"+id.String(), ""); rec.Header().Get("ETag") !=
		`"2"` {
		t.Errorf("its ETag: %q, want \"2\"", rec.Header().Get("ETag"))
	}
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		if rec := a.doWith(acme, auth.RoleAdmin, method, "/webhooks/"+id.String(), `{"description":"Stale"}`,
			http.Header{"If-Match": {`"1"`}}); rec.Code != http.StatusPreconditionFailed {
			t.Errorf("%s at a version it no longer has: %d %s, want 412", method, rec.Code, rec.Body)
		}
	}
	for range 2 { // and removed again, gone already, is 204 too
		if rec := a.doWith(acme, auth.RoleAdmin, http.MethodDelete, "/webhooks/"+id.String(), "",
			http.Header{"If-Match": {`"2"`}}); rec.Code != http.StatusNoContent {
			t.Errorf("removed at its version: %d %s, want 204", rec.Code, rec.Body)
		}
	}
	if theirs := a.do(globex, auth.RoleAdmin, http.MethodGet, "/webhooks/"+id.String(), ""); theirs.Code !=
		http.StatusOK {
		t.Errorf("Globex's webhook with the same ID, after Acme's went: %d, want 200", theirs.Code)
	}
	rec = a.do(acme, auth.RoleAdmin, http.MethodPost, "/webhooks",
		`{"id":"`+typeid.WebhookID(uuid.NewV4()).String()+`","url":"https://hooks.example.com/v4"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"errors":{"id":`) {
		t.Errorf("a UUIDv4's ID: %d %s, want 422 on id", rec.Code, rec.Body)
	}
}

// Two runners at once, as on two API machines, never send one delivery twice: each claims what the other hasn't.
func TestRunnersShareTheWork(t *testing.T) {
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
	other := webhooks.New(a.pool).WithSender(a.recv).WithClock(a.clock.now).WithSecrets(a.keys).WithWorkspaces(ws)
	var wg sync.WaitGroup
	for _, svc := range []*webhooks.Service{a.svc, other} {
		wg.Go(func() {
			for {
				n, err := svc.RunDue(t.Context(), 5)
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

// The service's runner, as every API machine runs it, sends a delivery soon after it's made, and stops when it's
// told to.
func TestBackgroundSendsAndStops(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		if err := a.svc.Background(ctx); err != nil {
			t.Error(err)
		}
		close(done)
	}()
	a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	deadline := time.Now().Add(10 * time.Second)
	for len(a.recv.requests()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(a.recv.requests()) != 1 {
		t.Error("the ping wasn't sent")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Error("the runner didn't stop")
	}
}

// What the code before delivery's jobs puts on webhooks.queue, as it may while it still runs beside this code, becomes
// the delivery's job, and is sent.
func TestTheOldQueueGoesToJobs(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	ping := a.deliveries(ws, hook.ID.String())[0]
	if _, err := a.pool.Exec(t.Context(), `DELETE FROM webhooks.jobs WHERE kind = 'webhooks.deliver' AND key = $1`,
		ping.ID.UUID().String()); err != nil {
		t.Fatal(err)
	}
	err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO webhooks.queue (delivery_id, workspace_id, due_at)
			VALUES ($1, current_setting('app.tenant_id')::uuid, now())
			ON CONFLICT (delivery_id) DO UPDATE SET due_at = excluded.due_at`, ping.ID.UUID())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM webhooks.queue WHERE delivery_id = $1`,
		ping.ID.UUID()).Scan(&queued); err != nil || queued != 0 {
		t.Errorf("left on the old queue: %d (%v)", queued, err)
	}
	if status, _ := a.job(ping.ID); status != "queued" {
		t.Errorf("its job: %q, want queued", status)
	}
	if n := a.send(); n != 1 {
		t.Errorf("sent %d, want the ping", n)
	}
}

// secretRow is a signing secret as it's stored.
type secretRow struct {
	id     uuid.UUID
	secret *string
	sealed []byte
	hint   *string
}

func (a *api) secretRows(workspace uuid.UUID) []secretRow {
	a.t.Helper()
	var out []secretRow
	err := database.InTenant(a.t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		rows, err := tx.Query(a.t.Context(), `SELECT id, secret, sealed_secret, secret_hint FROM webhooks.secrets
			ORDER BY id`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (secretRow, error) {
			var r secretRow
			err := row.Scan(&r.id, &r.secret, &r.sealed, &r.hint)
			return r, err
		})
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return out
}

// A signing secret is stored sealed, never as it is: its hint beside it, and the secret shown once still signs.
func TestSecretsAreSealed(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	hook := a.create(ws, `{"url":"https://hooks.example.com/in"}`)
	rows := a.secretRows(ws)
	if len(rows) != 1 || rows[0].secret != nil || rows[0].sealed == nil ||
		bytes.Contains(rows[0].sealed, []byte(strings.TrimPrefix(hook.Secret, "whsec_"))) ||
		secretbox.SealedBy(rows[0].sealed) != a.keys.Current() || rows[0].hint == nil || *rows[0].hint != hook.SecretHint {
		t.Fatalf("stored: %+v", rows)
	}
	a.send()
	if got := a.recv.requests(); len(got) != 1 || !verify(got[0], hook.Secret) {
		t.Error("the ping isn't signed by the secret shown")
	}
	// Without keys, nothing is sealed or opened.
	keyless := webhooks.New(a.pool).WithSender(a.recv).WithWorkspaces(ws)
	mux := http.NewServeMux()
	keyless.Register(httpapi.New(mux, "", config.Sites{}))
	a.mux = mux
	if rec := a.do(ws, auth.RoleOwner, http.MethodPost, "/webhooks", `{"url":"https://hooks.example.com/b"}`); rec.Code !=
		http.StatusInternalServerError {
		t.Errorf("adding one without keys: %d", rec.Code)
	}
}

// Re-sealing moves a workspace's secrets onto the current key: one an old key sealed, and one stored before secrets
// were sealed, which is cleared as it's sealed. Every secret signs as it did; another workspace's are its own job's.
func TestReseal(t *testing.T) {
	t.Parallel()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, acme, globex)
	first, second, third := keySetting("first"), keySetting("second"), keySetting("third")
	a.keys = keys(t, first)
	a.svc.WithSecrets(a.keys)
	sealedHook := a.create(acme, `{"url":"https://hooks.example.com/sealed"}`)
	oldHook := a.create(acme, `{"url":"https://hooks.example.com/old"}`)
	a.create(globex, `{"url":"https://hooks.example.com/theirs"}`)
	a.send()
	// As the code before sealing stored it.
	err := database.InTenant(t.Context(), a.pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE webhooks.secrets SET secret = $1, sealed_secret = NULL, secret_hint = NULL
			WHERE endpoint_id = $2`, oldHook.Secret, oldHook.ID.UUID())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var got webhooks.Webhook
	decode(t, a.do(acme, auth.RoleOwner, http.MethodGet, "/webhooks/"+oldHook.ID.String(), ""), &got)
	if got.SecretHint != oldHook.SecretHint {
		t.Errorf("an unsealed secret's hint: %q, want %q", got.SecretHint, oldHook.SecretHint)
	}

	// A new key first, the old one after it, only opening.
	rotated := keys(t, second+","+first)
	svc := webhooks.New(a.pool).WithSender(a.recv).WithClock(a.clock.now).WithSecrets(rotated).WithWorkspaces(acme)
	count, err := svc.Reseal(t.Context(), acme)
	if err != nil || count.Resealed != 2 || count.Unopened != 0 {
		t.Fatalf("resealing: %+v %v", count, err)
	}
	for _, r := range a.secretRows(acme) {
		if r.secret != nil || secretbox.SealedBy(r.sealed) != "second" || r.hint == nil {
			t.Errorf("after resealing: %+v", r)
		}
	}
	if again, err := svc.Reseal(t.Context(), acme); err != nil || again.Resealed != 0 {
		t.Errorf("resealing again: %+v %v", again, err)
	}
	if r := a.secretRows(globex); secretbox.SealedBy(r[0].sealed) != a.keys.Current() {
		t.Error("another workspace's secret was resealed")
	}

	// The old key dropped, acme's secrets still sign.
	only := webhooks.New(a.pool).WithSender(a.recv).WithClock(a.clock.now).WithSecrets(keys(t, second)).WithWorkspaces(acme)
	for _, hook := range []created{sealedHook, oldHook} {
		if rec := a.do(acme, auth.RoleOwner, http.MethodPost, "/webhooks/"+hook.ID.String()+"/pings", ""); rec.Code !=
			http.StatusCreated {
			t.Fatalf("ping: %d", rec.Code)
		}
	}
	a.due()
	if n, err := only.RunDue(t.Context(), 10); err != nil || n != 2 {
		t.Fatalf("sending with the new key alone: %d %v", n, err)
	}
	reqs := a.recv.requests()
	signed := map[string]bool{}
	for _, r := range reqs[len(reqs)-2:] {
		signed[r.url] = verify(r, sealedHook.Secret) || verify(r, oldHook.Secret)
	}
	if !signed["https://hooks.example.com/sealed"] || !signed["https://hooks.example.com/old"] {
		t.Errorf("signed after resealing: %v", signed)
	}

	// globex's own re-sealing job, as its runner runs it, and every workspace's at once, as `harbinger reseal` does.
	if _, err := a.pool.Exec(t.Context(), `UPDATE webhooks.jobs SET run_at = now()
		WHERE kind = 'webhooks.reseal' AND key = $1`, globex.String()); err != nil {
		t.Fatal(err)
	}
	theirSvc := webhooks.New(a.pool).WithSecrets(rotated).WithWorkspaces(globex)
	if n, err := theirSvc.RunDue(t.Context(), 10); err != nil || n != 1 {
		t.Fatalf("globex's re-sealing job: %d %v", n, err)
	}
	if r := a.secretRows(globex); secretbox.SealedBy(r[0].sealed) != "second" {
		t.Errorf("globex's secret after its job: by %q", secretbox.SealedBy(r[0].sealed))
	}
	all := webhooks.New(a.pool).WithSecrets(keys(t, third+","+second)).WithWorkspaces(acme, globex)
	n, total, err := all.ResealAll(t.Context())
	if err != nil || n != 2 || total.Resealed != 3 || total.Unopened != 0 {
		t.Errorf("resealing every workspace: %d %+v %v", n, total, err)
	}
}

// keySetting is a key as ENCRYPTION_KEY holds one: its name and 32 random bytes, in base64.
func keySetting(name string) string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return name + ":" + base64.StdEncoding.EncodeToString(raw)
}

// keys are setting's keys, as ENCRYPTION_KEY holds them: the first sealing, the rest only opening.
func keys(t *testing.T, setting string) *secretbox.Keys {
	t.Helper()
	k, err := secretbox.Parse(setting)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// A workspace's re-sealing job ends once it has no secret left to re-seal.
func TestResealJobEnds(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	hook := a.create(ws, `{"url":"https://hooks.example.com/in","active":false}`)
	if rec := a.do(ws, auth.RoleOwner, http.MethodDelete, "/webhooks/"+hook.ID.String(), ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("DELETE: %d", rec.Code)
	}
	if _, err := a.pool.Exec(t.Context(), `UPDATE webhooks.jobs SET run_at = now()
		WHERE kind = 'webhooks.reseal' AND key = $1`, ws.String()); err != nil {
		t.Fatal(err)
	}
	if n, err := a.svc.RunDue(t.Context(), 10); err != nil || n != 1 {
		t.Fatalf("ran %d (%v)", n, err)
	}
	var status string
	if err := a.pool.QueryRow(t.Context(), `SELECT status FROM webhooks.jobs WHERE kind = 'webhooks.reseal' AND key = $1
		ORDER BY created_at DESC LIMIT 1`, ws.String()).Scan(&status); err != nil || status != "done" {
		t.Errorf("its job: %q (%v), want done", status, err)
	}
}
