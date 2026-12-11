package automation_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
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
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/automation"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// receiver stands in for a workspace's server: every call to any URL reaches it, answering as answer says, and it
// keeps each request it's sent. It sends as the guarded fetcher does, but to the test's own machine, which the
// fetcher rightly refuses.
type receiver struct {
	srv    *httptest.Server
	mu     sync.Mutex
	got    []received
	status int
}

type received struct {
	url    string
	header http.Header
	body   []byte
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{status: http.StatusNoContent}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.got = append(r.got, received{url: req.Header.Get("X-Test-Url"), header: req.Header.Clone(), body: body})
		status := r.status
		r.mu.Unlock()
		w.WriteHeader(status)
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
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	got, _ := io.ReadAll(res.Body)
	return &fetch.Response{Status: res.StatusCode, Header: res.Header, Body: got}, nil
}

func (r *receiver) answer(status int) {
	r.mu.Lock()
	r.status = status
	r.mu.Unlock()
}

func (r *receiver) requests() []received {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

// clock is a time a test moves on by hand.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }

// api is the service's routes against the test database, and its job runner, for the workspaces a test makes.
type api struct {
	t          *testing.T
	pool       *pgxpool.Pool
	svc        *automation.Service
	mux        *http.ServeMux
	recv       *receiver
	clock      *clock
	user       uuid.UUID
	workspaces []uuid.UUID
}

func newAPI(t *testing.T, workspaces ...uuid.UUID) *api {
	t.Helper()
	svc := automation.New(nil)
	pool := databasetest.Open(t, append(append([]migrate.Source{securitylog.Source()}, svc.Components()...),
		migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})...)
	a := &api{t: t, pool: pool, recv: newReceiver(t), clock: &clock{at: time.Now()}, user: uuid.NewV7(),
		workspaces: workspaces}
	a.svc = automation.New(pool).WithSender(a.recv).WithClock(a.clock.now).WithWorkspaces(workspaces...).
		WithProducers(automation.Producer{Types: tenantsclient.EventTypes()})
	a.mux = http.NewServeMux()
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

// do sends a request in workspace as a member with role; path is within the workspace (/workflows...).
func (a *api) do(workspace uuid.UUID, role auth.Role, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	path = "/workspaces/" + typeid.WorkspaceID(workspace).String() + path
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	ctx := tenancy.WithTenant(auth.WithUser(req.Context(), a.user), workspace)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: workspace, Role: role})
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
}

func (a *api) create(workspace uuid.UUID, body string) automation.Workflow {
	a.t.Helper()
	rec := a.do(workspace, auth.RoleAdmin, http.MethodPost, "/workflows", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /workflows: %d %s", rec.Code, rec.Body)
	}
	var w automation.Workflow
	decode(a.t, rec, &w)
	return w
}

// apply applies e as the subscription does: in its workspace's transaction.
func (a *api) apply(e events.Event) {
	a.t.Helper()
	if err := database.InTenant(a.t.Context(), a.pool, e.Workspace, func(tx pgx.Tx) error {
		return a.svc.ApplyEvent(a.t.Context(), tx, e)
	}); err != nil {
		a.t.Fatal(err)
	}
}

// work makes the test's workspaces' queued jobs due now, as if their time had come, and runs them.
func (a *api) work() {
	a.t.Helper()
	ids := make([]string, 0, len(a.workspaces))
	for _, ws := range a.workspaces {
		ids = append(ids, ws.String())
	}
	if _, err := a.pool.Exec(a.t.Context(), `UPDATE automation.jobs SET run_at = now()
		WHERE status = 'queued' AND kind <> 'automation.retention' AND payload->>'workspace_id' = ANY($1)`, ids); err != nil {
		a.t.Fatal(err)
	}
	if _, err := a.svc.RunDue(a.t.Context(), 100); err != nil {
		a.t.Fatal(err)
	}
}

func (a *api) runs(workspace uuid.UUID, query string) []automation.Run {
	a.t.Helper()
	rec := a.do(workspace, auth.RoleMember, http.MethodGet, "/workflow-runs"+query, "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET /workflow-runs: %d %s", rec.Code, rec.Body)
	}
	var out []automation.Run
	decode(a.t, rec, &out)
	return out
}

func (a *api) run(workspace uuid.UUID, id typeid.WorkflowRunID) automation.RunDetail {
	a.t.Helper()
	rec := a.do(workspace, auth.RoleMember, http.MethodGet, "/workflow-runs/"+id.String(), "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET run: %d %s", rec.Code, rec.Body)
	}
	var out automation.RunDetail
	decode(a.t, rec, &out)
	return out
}

// memberAdded is tenants' event of someone joining workspace, with data as given.
func memberAdded(workspace, subject uuid.UUID, data string) events.Event {
	return events.Event{ID: uuid.NewV7(), Type: tenantsclient.WorkspaceMemberAdded.Name, Version: 1,
		Source: "tenants", Position: 42, Workspace: workspace, Actor: events.Actor{Kind: events.ActorSystem},
		Subject: "member/" + typeid.UserID(subject).String(), SubjectID: subject, SubjectVersion: 1,
		Subjects: map[string]uuid.UUID{"user_id": subject}, OccurredAt: time.Now().UTC().Truncate(time.Second),
		RequestID: "req-1", Data: jsontext.Value(data)}
}

const added = `"workspace.member.added"`

func webhookWorkflow(name, conditions string) string {
	return `{"name":"` + name + `","trigger":{"kind":"event","event_types":[` + added + `]},` +
		`"conditions":` + conditions + `,"actions":[{"type":"call_webhook","input":{"url":"https://hooks.example.com/{{ data.role }}"}}]}`
}

// A workflow is made, read, listed, changed and deleted by owners and admins, with every write offline-ready: a
// client's ID, If-Match, a changes feed with tombstones. Members read it; another workspace never sees it.
func TestWorkflows(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)

	body := webhookWorkflow("Tell the hook", `[{"field":"data.role","op":"eq","value":"member"}]`)
	if rec := a.do(ws, auth.RoleMember, http.MethodPost, "/workflows", body); rec.Code != http.StatusForbidden {
		t.Errorf("a member making a workflow: %d", rec.Code)
	}
	id := typeid.WorkflowID(uuid.NewV7())
	withID := strings.Replace(body, `{"name"`, `{"id":"`+id.String()+`","name"`, 1)
	w := a.create(ws, withID)
	if w.ID != id || w.Status != "active" || w.DefinitionVersion != 1 || w.Version != 1 || len(w.Actions) != 1 ||
		len(w.Conditions) != 1 {
		t.Errorf("created %+v", w)
	}
	// The same ID again, the same body: the workflow it made, unchanged.
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/workflows", withID); rec.Code != http.StatusOK {
		t.Errorf("creating again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/workflows",
		strings.Replace(withID, "Tell the hook", "Another", 1)); rec.Code != http.StatusConflict {
		t.Errorf("creating another under its ID: %d %s", rec.Code, rec.Body)
	}
	// Another workspace may hold the same ID, and never sees this one.
	if rec := a.do(other, auth.RoleMember, http.MethodGet, "/workflows/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's GET: %d", rec.Code)
	}

	for name, bad := range map[string]string{
		"an unknown event type":  `{"name":"x","trigger":{"kind":"event","event_types":["nope.happened"]},"actions":[{"type":"call_webhook","input":{"url":"https://a.example.com"}}]}`,
		"an unknown action":      `{"name":"x","trigger":{"kind":"event","event_types":[` + added + `]},"actions":[{"type":"nope","input":{}}]}`,
		"a URL that isn't https": `{"name":"x","trigger":{"kind":"event","event_types":[` + added + `]},"actions":[{"type":"call_webhook","input":{"url":"http://a.example.com"}}]}`,
		"a missing input":        `{"name":"x","trigger":{"kind":"event","event_types":[` + added + `]},"actions":[{"type":"call_webhook","input":{}}]}`,
		"a bad condition":        webhookWorkflow("x", `[{"field":"Data.Role","op":"eq","value":1}]`),
		"a date with no field":   `{"name":"x","trigger":{"kind":"date","event_types":[` + added + `]},"actions":[{"type":"call_webhook","input":{"url":"https://a.example.com"}}]}`,
	} {
		if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/workflows", bad); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	// A stale If-Match is 412; a change to what it does numbers a new definition.
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPatch, "/workflows/"+id.String(), `{"name":"Renamed"}`,
		"If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale If-Match: %d", rec.Code)
	}
	rec := a.do(ws, auth.RoleAdmin, http.MethodPatch, "/workflows/"+id.String(),
		`{"status":"paused","conditions":null}`, "If-Match", `"1"`)
	decode(t, rec, &w)
	if rec.Code != http.StatusOK || w.Status != "paused" || len(w.Conditions) != 0 || w.DefinitionVersion != 2 ||
		w.Version != 2 || rec.Header().Get("ETag") != `"2"` {
		t.Errorf("PATCH: %d %s", rec.Code, rec.Body)
	}

	var list []automation.Workflow
	decode(t, a.do(ws, auth.RoleMember, http.MethodGet, "/workflows?status=paused", ""), &list)
	if len(list) != 1 || list[0].ID != id {
		t.Errorf("list %+v", list)
	}
	decode(t, a.do(other, auth.RoleMember, http.MethodGet, "/workflows", ""), &list)
	if len(list) != 0 {
		t.Errorf("another workspace lists %+v", list)
	}

	for range 2 {
		if rec := a.do(ws, auth.RoleAdmin, http.MethodDelete, "/workflows/"+id.String(), ""); rec.Code != http.StatusNoContent {
			t.Errorf("DELETE: %d", rec.Code)
		}
	}
	if rec := a.do(ws, auth.RoleMember, http.MethodGet, "/workflows/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET a deleted workflow: %d", rec.Code)
	}
	// The feed holds back what's newer than the oldest transaction still running anywhere, another test's included:
	// asked again until it's there.
	var changes []automation.Workflow
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		decode(t, a.do(ws, auth.RoleMember, http.MethodGet, "/workflows/changes", ""), &changes)
		if len(changes) > 0 || time.Now().After(deadline) {
			break
		}
	}
	if len(changes) != 1 || changes[0].ID != id || changes[0].DeletedAt == nil {
		t.Errorf("changes %+v", changes)
	}
}

// An event starts a run of each active workflow listening for it whose conditions hold, once however often it's
// applied, in its own workspace alone; the run calls the URL with the event and the step's idempotency key.
func TestEventsStartRuns(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	matching := a.create(ws, webhookWorkflow("Members", `[{"field":"data.role","op":"eq","value":"member"}]`))
	a.create(ws, webhookWorkflow("Owners", `[{"field":"data.role","op":"eq","value":"owner"}]`))
	paused := a.create(ws, webhookWorkflow("Paused", `[]`))
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPatch, "/workflows/"+paused.ID.String(), `{"status":"paused"}`); rec.Code != http.StatusOK {
		t.Fatalf("pausing: %d", rec.Code)
	}
	theirs := a.create(other, webhookWorkflow("Theirs", `[]`))

	e := memberAdded(ws, uuid.NewV7(), `{"user_id":"x","role":"member","via":"invitation"}`)
	a.apply(e)
	a.apply(e) // a replay: nothing more
	runs := a.runs(ws, "")
	if len(runs) != 1 || runs[0].WorkflowID != matching.ID || runs[0].Status != "queued" {
		t.Fatalf("runs %+v", runs)
	}
	if got := a.runs(other, "?workflow_id="+theirs.ID.String()); len(got) != 0 {
		t.Errorf("another workspace's workflow ran: %+v", got)
	}

	a.work()
	reqs := a.recv.requests()
	if len(reqs) != 1 || reqs[0].url != "https://hooks.example.com/member" ||
		reqs[0].header.Get("Idempotency-Key") != runs[0].ID.String()+":0" {
		t.Fatalf("sent %+v", reqs)
	}
	var sent struct {
		WorkflowID string         `json:"workflow_id"`
		Event      map[string]any `json:"event"`
	}
	if err := json.Unmarshal(reqs[0].body, &sent); err != nil || sent.WorkflowID != matching.ID.String() ||
		sent.Event["type"] != "workspace.member.added" || sent.Event["position"] != nil {
		t.Errorf("sent %s (%v)", reqs[0].body, err)
	}
	r := a.run(ws, runs[0].ID)
	if r.Status != "succeeded" || r.FinishedAt == nil || len(r.Steps) != 1 || r.Steps[0].Status != "succeeded" ||
		r.Steps[0].Attempts != 1 || !strings.Contains(string(r.Steps[0].Input), "/member") {
		t.Errorf("run %+v", r)
	}
	if rec := a.do(other, auth.RoleMember, http.MethodGet, "/workflow-runs/"+runs[0].ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's GET of the run: %d", rec.Code)
	}
}

// An action failing on what may pass is tried again on the schedule, under the same key; one failing on what won't
// fails the run, which owners and admins can retry from the action that failed.
func TestRetries(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.create(ws, webhookWorkflow("Hook", `[]`))
	a.recv.answer(http.StatusServiceUnavailable)
	a.apply(memberAdded(ws, uuid.NewV7(), `{"role":"member"}`))
	a.work()
	runs := a.runs(ws, "")
	if len(runs) != 1 || runs[0].Status != "retrying" || runs[0].Error == "" {
		t.Fatalf("after a 503: %+v", runs)
	}
	r := a.run(ws, runs[0].ID)
	if r.Steps[0].Status != "retrying" || r.Steps[0].Attempts != 1 || r.Steps[0].NextAttemptAt == nil {
		t.Errorf("step after a 503: %+v", r.Steps[0])
	}
	a.recv.answer(http.StatusOK)
	a.work()
	if r := a.run(ws, runs[0].ID); r.Status != "succeeded" || r.Steps[0].Attempts != 2 {
		t.Errorf("after it passed: %+v", r)
	}
	keys := map[string]bool{}
	for _, req := range a.recv.requests() {
		keys[req.header.Get("Idempotency-Key")] = true
	}
	if len(keys) != 1 {
		t.Errorf("attempts sent keys %v, want the one", slices.Collect(maps.Keys(keys)))
	}

	// A 400 fails the run at once; retried by hand, it runs that action again.
	a.recv.answer(http.StatusBadRequest)
	a.apply(memberAdded(ws, uuid.NewV7(), `{"role":"member"}`))
	a.work()
	failed := a.runs(ws, "?status=failed")
	if len(failed) != 1 || !strings.Contains(failed[0].Error, "400") {
		t.Fatalf("failed runs %+v", failed)
	}
	if rec := a.do(ws, auth.RoleMember, http.MethodPost, "/workflow-runs/"+failed[0].ID.String()+"/retries", ""); rec.Code != http.StatusForbidden {
		t.Errorf("a member retrying: %d", rec.Code)
	}
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/workflow-runs/"+runs[0].ID.String()+"/retries", ""); rec.Code != http.StatusConflict {
		t.Errorf("retrying a run that succeeded: %d", rec.Code)
	}
	a.recv.answer(http.StatusOK)
	if rec := a.do(ws, auth.RoleAdmin, http.MethodPost, "/workflow-runs/"+failed[0].ID.String()+"/retries", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("retrying: %d %s", rec.Code, rec.Body)
	}
	a.work()
	if r := a.run(ws, failed[0].ID); r.Status != "succeeded" || r.Error != "" {
		t.Errorf("after the retry: %+v", r)
	}
}

// A workflow starting too many runs for one record in a short time stops: a loop doesn't run away.
func TestLoopsStop(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.create(ws, webhookWorkflow("Hook", `[]`))
	subject := uuid.NewV7()
	for range automation.LoopRuns + 5 {
		a.apply(memberAdded(ws, subject, `{"role":"member"}`))
	}
	if n := len(a.runs(ws, "?limit=100")); n != automation.LoopRuns {
		t.Errorf("%d runs for one record, want %d", n, automation.LoopRuns)
	}
}

// A date trigger keeps a timer per record at the date its events carry, offset; moved by a later event, kept by one
// carrying no date, and fired once due, when its conditions hold of the record's latest event.
func TestDateTriggers(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	w := a.create(ws, `{"name":"Day before","trigger":{"kind":"date","event_types":[`+added+`],`+
		`"date_field":"data.due_on","offset_days":-1,"time_of_day":"08:30","zone":"America/New_York"},`+
		`"conditions":[{"field":"data.role","op":"neq","value":"owner"}],`+
		`"actions":[{"type":"call_webhook","input":{"url":"https://hooks.example.com/remind"}}]}`)
	subject := uuid.NewV7()
	day := time.Now().AddDate(0, 0, 10).Format(time.DateOnly)
	a.apply(memberAdded(ws, subject, `{"role":"member","due_on":"`+day+`"}`))
	a.apply(memberAdded(other, subject, `{"role":"member","due_on":"`+day+`"}`)) // no workflow there
	var firesAt time.Time
	if err := database.InTenant(t.Context(), a.pool, ws, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT fires_at FROM automation.date_timers WHERE workflow_id = $1`,
			w.ID.UUID()).Scan(&firesAt)
	}); err != nil {
		t.Fatal(err)
	}
	ny, _ := time.LoadLocation("America/New_York")
	d, _ := time.ParseInLocation(time.DateOnly, day, ny)
	if want := d.AddDate(0, 0, -1).Add(8*time.Hour + 30*time.Minute); !firesAt.Equal(want) {
		t.Errorf("fires at %s, want %s", firesAt, want)
	}
	// A later event with no date keeps the time; its role is what the run reads, and it no longer holds.
	a.apply(memberAdded(ws, subject, `{"role":"owner"}`))
	a.work()
	if runs := a.runs(ws, ""); len(runs) != 0 {
		t.Errorf("runs when the condition no longer held: %+v", runs)
	}
	// Set again and fired: one run.
	a.apply(memberAdded(ws, subject, `{"role":"member","due_on":"`+time.Now().AddDate(0, 0, 20).Format(time.DateOnly)+`"}`))
	a.work() // the timer fires, queuing the run
	a.work() // and the run runs
	runs := a.runs(ws, "")
	if len(runs) != 1 || runs[0].Status != "succeeded" || runs[0].WorkflowID != w.ID {
		t.Errorf("runs %+v", runs)
	}
	if got := a.runs(other, ""); len(got) != 0 {
		t.Errorf("another workspace's runs %+v", got)
	}
}

// The catalog lists the public event types a workflow can follow, and the actions it can take here.
func TestCatalog(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	var triggers []automation.TriggerType
	decode(t, a.do(ws, auth.RoleMember, http.MethodGet, "/automation-triggers?limit=100", ""), &triggers)
	if !slices.ContainsFunc(triggers, func(tt automation.TriggerType) bool { return tt.Name == "workspace.member.added" }) {
		t.Errorf("triggers %+v", triggers)
	}
	var actions []automation.ActionType
	decode(t, a.do(ws, auth.RoleMember, http.MethodGet, "/automation-actions", ""), &actions)
	if len(actions) != 1 || actions[0].Name != "call_webhook" || len(actions[0].Inputs) != 1 {
		t.Errorf("actions %+v", actions)
	}
}
