package routing_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/routing"
)

// Routing serves alone here, with Field service and Scheduling stood in for (plans_test.go); cmd/harbinger's
// route_plans_test.go plans on the whole platform.

type api struct {
	t   *testing.T
	svc *routing.Service
	mux *http.ServeMux
}

// newAPI serves Routing alone.
func newAPI(t *testing.T) *api {
	t.Helper()
	pool := databasetest.Open(t, events.Migrations(routing.Name),
		migrate.Source{Schema: routing.Name, FS: routing.New(nil).Migrations()})
	svc := routing.New(pool)
	mux := http.NewServeMux()
	h := httpapi.New(mux, "", config.Sites{})
	svc.Register(h)
	return &api{t: t, svc: svc, mux: mux}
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
	}
	h := http.Header{}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	maps.Copy(req.Header, h)
	// Served without the edge: the context is as it would leave it for an owner, the tenant and what they may do.
	req = req.WithContext(access.WithAccess(tenancy.WithTenant(req.Context(), tenant),
		access.Builtin(auth.RoleOwner)))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

// await asks get until its page holds at least want items, for up to thirty seconds: a changes feed holds back what's
// newer than the oldest transaction still running, and the tests running beside this one keep some open.
func (a *api) await(want int, get func() *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	a.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		rec := get()
		var page []jsontext.Value
		if json.Unmarshal(rec.Body.Bytes(), &page) == nil && len(page) >= want || time.Now().After(deadline) {
			return rec
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

// A territory made with the client's ID is idempotent on it, in its workspace alone; it changes with If-Match (412
// when stale); a drawn area takes in the points inside it; deleting leaves a tombstone in the feed.
func TestTerritories(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	id := typeid.TerritoryID(uuid.NewV7()).String()
	body := `{"id":"` + id + `","name":"West","area":{"type":"Polygon","coordinates":[[[-75.72,39.70],[-75.66,39.70],
		[-75.66,39.76],[-75.72,39.76],[-75.72,39.70]]]},"route_days":[4,2,2]}`
	if rec := a.do(tenant, http.MethodPost, "/territories", body); rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	rec := a.do(tenant, http.MethodPost, "/territories", body)
	got := decode[routing.Territory](t, rec)
	if rec.Code != http.StatusOK || got.Version != 1 || len(got.RouteDays) != 2 || got.RouteDays[0] != 2 {
		t.Errorf("again: %d %+v", rec.Code, got)
	}
	if rec := a.do(tenant, http.MethodPost, "/territories", strings.Replace(body, "West", "East", 1)); rec.Code != http.StatusConflict {
		t.Errorf("its ID for another: %d", rec.Code)
	}
	// An ID is unique in its workspace: another workspace making one with it makes its own.
	other := databasetest.NewTenant()
	if rec := a.do(other, http.MethodPost, "/territories", strings.Replace(body, "West", "East", 1)); rec.Code != http.StatusCreated {
		t.Errorf("another workspace, the same ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodGet, "/territories/"+id, ""); decode[routing.Territory](t, rec).Name != "West" {
		t.Errorf("ours, after another workspace used its ID: %s", rec.Body)
	}
	if !got.Area.Contains(-75.69, 39.73) || got.Area.Contains(-75.60, 39.73) {
		t.Errorf("area %+v", got.Area)
	}
	if rec := a.do(tenant, http.MethodPatch, "/territories/"+id, `{"name":"Far West"}`, "If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("stale: %d", rec.Code)
	}
	rec = a.do(tenant, http.MethodPatch, "/territories/"+id, `{"name":"Far West","postal_codes":["19707"]}`, "If-Match", `"1"`)
	if got := decode[routing.Territory](t, rec); rec.Code != http.StatusOK || got.Name != "Far West" ||
		len(got.PostalCodes) != 1 || got.Area == nil || got.Version != 2 {
		t.Errorf("patch: %d %+v", rec.Code, got)
	}
	if rec := a.do(tenant, http.MethodDelete, "/territories/"+id, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	feed := decode[[]routing.Territory](t, a.await(1, func() *httptest.ResponseRecorder {
		return a.do(tenant, http.MethodGet, "/territories/changes", "")
	}))
	if len(feed) != 1 || feed[0].DeletedAt == nil {
		t.Errorf("feed %+v", feed)
	}
	if list := decode[[]routing.Territory](t, a.do(tenant, http.MethodGet, "/territories", "")); len(list) != 0 {
		t.Errorf("list %d", len(list))
	}
}
