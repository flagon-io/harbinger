package connectors_test

import (
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/connectors"
	"github.com/flagon-io/harbinger/services/connectors/fake"
)

const redirect = "https://app.example.com/connections/callback"

var testApp = config.OAuthApp{ClientID: "client-under-test", ClientSecret: "secret-under-test"}

// api is the service against the test database, with Google and Microsoft both served by one fake over real HTTP.
type api struct {
	t          *testing.T
	pool       *pgxpool.Pool
	svc        *connectors.Service
	mux        *http.ServeMux
	fake       *fake.Fake
	srv        *httptest.Server
	workspaces []uuid.UUID
}

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	svc := connectors.New(nil)
	return databasetest.Open(t, append(append([]migrate.Source{securitylog.Source()}, svc.Components()...),
		migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})...)
}

func newAPI(t *testing.T, workspaces ...uuid.UUID) *api {
	t.Helper()
	a := &api{t: t, pool: open(t), workspaces: workspaces,
		fake: fake.New(fake.Account{ID: "acct-1", Email: "pat@example.com"})}
	a.fake.ClientID, a.fake.ClientSecret = testApp.ClientID, testApp.ClientSecret
	a.srv = httptest.NewServer(a.fake.Handler())
	t.Cleanup(a.srv.Close)
	base := a.srv.URL
	google := connectors.NewGoogle(testApp, connectors.GoogleURLs{Authorize: fake.GoogleAuthorize(base),
		Token: fake.GoogleToken(base), Revoke: fake.GoogleRevoke(base), UserInfo: fake.GoogleUserInfo(base),
		Calendar: fake.GoogleCalendar(base), People: fake.GooglePeople(base)})
	microsoft := connectors.NewMicrosoft(testApp, connectors.MicrosoftURLs{Authorize: fake.MicrosoftAuthorize(base),
		Token: fake.MicrosoftToken(base), Graph: fake.MicrosoftGraph(base)})
	a.svc = connectors.New(a.pool).WithProviders(google, microsoft).WithSecrets(secretbox.Ephemeral()).
		WithRedirectURI(redirect).WithWorkspaces(workspaces...)
	a.mux = http.NewServeMux()
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	return a
}

// do sends a request in workspace as user with role; a path starting with / but not /workspaces is within it.
func (a *api) do(workspace, user uuid.UUID, role auth.Role, method, path, body string,
	headers ...http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces") {
		path = "/workspaces/" + typeid.WorkspaceID(workspace).String() + path
	}
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range headers {
		maps.Copy(req.Header, h)
	}
	ctx := tenancy.WithTenant(auth.WithUser(req.Context(), user), workspace)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: workspace, Role: role})
	// The access the edge would compile from the membership.
	ctx = access.WithAccess(ctx, access.Builtin(role))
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

// connect runs the whole connect flow as user: the request, the browser at the provider's authorization endpoint
// (the fake's, over HTTP, following nothing), and the callback.
func (a *api) connect(ws, user uuid.UUID, role auth.Role, connector string) connectors.Connection {
	a.t.Helper()
	return a.connectBody(ws, user, role, `{"connector":"`+connector+`"}`)
}

// connectBody is connect with the request's body as given.
func (a *api) connectBody(ws, user uuid.UUID, role auth.Role, body string) connectors.Connection {
	a.t.Helper()
	rec := a.do(ws, user, role, http.MethodPost, "/connection-requests", body)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		a.t.Fatalf("request: %d %s", rec.Code, rec.Body)
	}
	var req struct {
		AuthorizeURL string `json:"authorize_url"`
		Binding      string `json:"binding"`
	}
	decode(a.t, rec, &req)
	u, _ := url.Parse(req.AuthorizeURL)
	back := u // a test provider approves itself: its authorization URL is already the way back
	if !strings.HasPrefix(req.AuthorizeURL, redirect) {
		if u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("redirect_uri") != redirect {
			a.t.Fatalf("authorize URL %s", req.AuthorizeURL)
		}
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		browser, err := http.NewRequestWithContext(a.t.Context(), http.MethodGet, req.AuthorizeURL, nil)
		if err != nil {
			a.t.Fatal(err)
		}
		res, err := client.Do(browser)
		if err != nil {
			a.t.Fatal(err)
		}
		_ = res.Body.Close()
		back, _ = url.Parse(res.Header.Get("Location"))
	}
	callback, _ := json.Marshal(map[string]string{"state": back.Query().Get("state"), "code": back.Query().Get("code"),
		"binding": req.Binding})
	rec = a.do(ws, user, role, http.MethodPost, "/connection-callbacks", string(callback))
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		a.t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	var c connectors.Connection
	decode(a.t, rec, &c)
	return c
}

// run makes the test's workspaces' queued jobs due now, and runs them, as the runner would, until none is left due.
func (a *api) run() {
	a.t.Helper()
	ids := make([]string, 0, len(a.workspaces))
	for _, ws := range a.workspaces {
		ids = append(ids, ws.String())
	}
	for range 5 {
		if _, err := a.pool.Exec(a.t.Context(), `UPDATE connectors.jobs SET run_at = now()
			WHERE status = 'queued' AND every IS NULL AND payload->>'workspace_id' = ANY($1)`, ids); err != nil {
			a.t.Fatal(err)
		}
		n, err := a.svc.RunDue(a.t.Context(), 100)
		if err != nil {
			a.t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
}

func (a *api) sync(ws, user uuid.UUID, c connectors.Connection) {
	a.t.Helper()
	if rec := a.do(ws, user, auth.RoleMember, http.MethodPost, "/connections/"+c.ID.String()+"/syncs", ""); rec.Code >= 300 {
		a.t.Fatalf("sync: %d %s", rec.Code, rec.Body)
	}
	a.run()
}

func (a *api) busy(ws, user uuid.UUID) []connectors.BusyTime {
	a.t.Helper()
	q := url.Values{"member_id": {typeid.UserID(user).String()},
		"start_at": {time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)},
		"end_at":   {time.Now().UTC().Add(30 * 24 * time.Hour).Format(time.RFC3339)}}
	rec := a.do(ws, user, auth.RoleMember, http.MethodGet, "/busy-times?"+q.Encode(), "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("busy: %d %s", rec.Code, rec.Body)
	}
	var out []connectors.BusyTime
	decode(a.t, rec, &out)
	return out
}

func (a *api) get(ws, user uuid.UUID, c connectors.Connection) connectors.Connection {
	a.t.Helper()
	rec := a.do(ws, user, auth.RoleMember, http.MethodGet, "/connections/"+c.ID.String(), "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	var out connectors.Connection
	decode(a.t, rec, &out)
	return out
}

func hour(h int) time.Time {
	return time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 2).Add(time.Duration(h) * time.Hour)
}

// The whole cycle, for each provider's protocol: connect, read busy times, follow the calendar's changes, write an
// entry out, put it back when someone changes it there, survive an expired cursor and a provider asking to slow down,
// test, and disconnect, in one workspace, which the other never sees.
func TestCalendarCycle(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ connector, prefix string }{
		{"google-calendar", "/google/calendar"}, {"microsoft-calendar", "/microsoft/graph/me/calendarView"},
	} {
		t.Run(c.connector, func(t *testing.T) {
			t.Parallel()
			ws, other := databasetest.NewTenant(), databasetest.NewTenant()
			a := newAPI(t, ws, other)
			pat := uuid.NewV7()
			meeting := a.fake.Put("acct-1", fake.Event{Title: "Planning", Start: hour(9), End: hour(10)})
			a.fake.Put("acct-1", fake.Event{Title: "Maybe", Start: hour(11), End: hour(12), Free: true})

			conn := a.connect(ws, pat, auth.RoleMember, c.connector)
			if conn.AccountEmail != "pat@example.com" || conn.Health != "working" {
				t.Fatalf("connected %+v", conn)
			}
			a.run()
			busy := a.busy(ws, pat)
			if len(busy) != 1 || !busy[0].StartAt.Equal(hour(9)) || busy[0].Test {
				t.Fatalf("busy after connecting: %+v", busy)
			}

			// Moved on the calendar: moved here. Removed there: gone here.
			a.fake.Put("acct-1", fake.Event{ID: meeting, Title: "Planning", Start: hour(13), End: hour(14)})
			a.sync(ws, pat, conn)
			if busy = a.busy(ws, pat); len(busy) != 1 || !busy[0].StartAt.Equal(hour(13)) {
				t.Fatalf("busy after moving: %+v", busy)
			}
			a.fake.Remove("acct-1", meeting)
			a.sync(ws, pat, conn)
			if busy = a.busy(ws, pat); len(busy) != 0 {
				t.Fatalf("busy after removing: %+v", busy)
			}

			// An entry, by the caller's own ID, goes out to the calendar, and its echo isn't read back as busy.
			entry := typeid.CalendarEntryID(uuid.NewV7()).String()
			body := `{"member_id":"` + typeid.UserID(pat).String() + `","title":"Furnace tune-up","location":"14 Elm St",` +
				`"start_at":"` + hour(15).Format(time.RFC3339) + `","end_at":"` + hour(16).Format(time.RFC3339) + `"}`
			rec := a.do(ws, pat, auth.RoleMember, http.MethodPut, "/calendar-entries/"+entry, body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("put entry: %d %s", rec.Code, rec.Body)
			}
			if again := a.do(ws, pat, auth.RoleMember, http.MethodPut, "/calendar-entries/"+entry, body); again.Code != http.StatusOK {
				t.Fatalf("put again: %d %s", again.Code, again.Body)
			}
			a.run()
			evs := a.fake.Events("acct-1")
			var written fake.Event
			for _, e := range evs {
				if e.Title == "Furnace tune-up" {
					written = e
				}
			}
			if written.ID == "" || !written.Start.Equal(hour(15)) {
				t.Fatalf("not written out: %+v", evs)
			}
			a.sync(ws, pat, conn)
			if busy = a.busy(ws, pat); len(busy) != 0 {
				t.Fatalf("our own entry came back as busy: %+v", busy)
			}

			// Someone moves it on their calendar: Harbinger's wins, and it's put back.
			moved := written
			moved.Start, moved.End = hour(17), hour(18)
			a.fake.Put("acct-1", moved)
			a.sync(ws, pat, conn)
			a.run()
			for _, e := range a.fake.Events("acct-1") {
				if e.ID == written.ID && !e.Start.Equal(hour(15)) {
					t.Fatalf("not put back: %+v", e)
				}
			}
			// Someone deletes it there: it's written again.
			a.fake.Remove("acct-1", written.ID)
			a.sync(ws, pat, conn)
			a.run()
			found := false
			for _, e := range a.fake.Events("acct-1") {
				found = found || e.Title == "Furnace tune-up"
			}
			if !found {
				t.Fatal("a deleted entry wasn't written again")
			}

			// The cursor expires (410 Gone): read whole again, with nothing lost.
			a.fake.Put("acct-1", fake.Event{Title: "Late", Start: hour(19), End: hour(20)})
			a.fake.ExpireSyncTokens()
			a.sync(ws, pat, conn)
			if busy = a.busy(ws, pat); len(busy) != 1 || !busy[0].StartAt.Equal(hour(19)) {
				t.Fatalf("busy after an expired cursor: %+v", busy)
			}

			// The provider asks to slow down: said plainly, and the sync runs again once it's waited, recovering.
			a.fake.Fail(c.prefix, http.StatusTooManyRequests, 2*time.Second)
			a.sync(ws, pat, conn)
			rec = a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connections/"+conn.ID.String()+"/activities", "")
			var activity []connectors.ActivityEntry
			decode(t, rec, &activity)
			if len(activity) < 2 || activity[1].Outcome != "failed" || !strings.Contains(activity[1].Summary, "slow down") ||
				activity[0].Outcome != "succeeded" {
				t.Fatalf("activity after a 429: %s", rec.Body)
			}
			got := a.get(ws, pat, conn)
			if got.Health != "working" {
				t.Fatalf("after a 429 and its retry: %+v", got)
			}
			// It fails: said plainly, and kept until the next sync works.
			a.fake.Fail(c.prefix, http.StatusBadGateway, 0)
			a.sync(ws, pat, conn)
			if got = a.get(ws, pat, conn); got.LastError == nil || !strings.Contains(*got.LastError, "problem of its own") {
				t.Fatalf("after a 502: %+v", got)
			}
			a.sync(ws, pat, conn)
			if got = a.get(ws, pat, conn); got.Health != "working" || got.LastError != nil {
				t.Fatalf("after recovering: %+v", got)
			}

			// The Test action passes every step, in words.
			rec = a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connections/"+conn.ID.String()+"/tests", "")
			var test connectors.ConnectionTest
			decode(t, rec, &test)
			if rec.Code != http.StatusOK || !test.Passed || len(test.Steps) < 5 || test.Summary == "" {
				t.Fatalf("test: %d %s", rec.Code, rec.Body)
			}

			// The other workspace sees none of it, and another member can't act on it.
			if rec := a.do(other, pat, auth.RoleOwner, http.MethodGet, "/connections/"+conn.ID.String(), ""); rec.Code != http.StatusNotFound {
				t.Fatalf("another workspace: %d", rec.Code)
			}
			if rec := a.do(ws, uuid.NewV7(), auth.RoleMember, http.MethodGet, "/connections/"+conn.ID.String(), ""); rec.Code != http.StatusNotFound {
				t.Fatalf("another member: %d", rec.Code)
			}

			// Disconnecting asks for the version you have, revokes where the provider can, and forgets its busy times.
			got = a.get(ws, pat, conn)
			stale := http.Header{"If-Match": {`"` + strconv.FormatInt(got.Version-1, 10) + `"`}}
			if rec := a.do(ws, pat, auth.RoleMember, http.MethodDelete, "/connections/"+conn.ID.String(), "", stale); rec.Code != http.StatusPreconditionFailed {
				t.Fatalf("stale delete: %d %s", rec.Code, rec.Body)
			}
			current := http.Header{"If-Match": {`"` + strconv.FormatInt(got.Version, 10) + `"`}}
			if rec := a.do(ws, pat, auth.RoleMember, http.MethodDelete, "/connections/"+conn.ID.String(), "", current); rec.Code != http.StatusNoContent {
				t.Fatalf("delete: %d %s", rec.Code, rec.Body)
			}
			if busy = a.busy(ws, pat); len(busy) != 0 {
				t.Fatalf("busy after disconnecting: %+v", busy)
			}
			if wantRevoked := c.connector == "google-calendar"; (a.fake.Revoked() == 1) != wantRevoked {
				t.Fatalf("revoked %d grants", a.fake.Revoked())
			}
			if rec := a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connections/"+conn.ID.String(), ""); rec.Code != http.StatusNotFound {
				t.Fatalf("after disconnecting: %d", rec.Code)
			}
		})
	}
}
