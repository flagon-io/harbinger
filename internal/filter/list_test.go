package filter_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Thing is a record of the agreement test's object, as a list shows it: its ID alone.
type Thing struct {
	ID string `json:"id" example:"0194a7f3-2b11-7e80-9c3d-4e8f1a2b5c70"`
}

// things is the agreement test's records listed through filter.List, under a base condition and a budget the test
// chooses.
func things(t *testing.T, w *world, where string, budget time.Duration) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	api := httpapi.New(mux, "", config.Sites{})
	filter.List(api, filter.Listing[Thing]{
		Operation: huma.Operation{OperationID: "list-things", Path: "/workspaces/{workspaceId}/things",
			Summary: "List things", Description: "The things."},
		Definition: func(context.Context) (filter.Definition, error) {
			return filter.Definition{Object: w.def}, nil
		},
		From: "filtertest.things", Where: where, Table: w.table, Schema: schema, Sort: "id", Budget: budget,
		InTenant: func(ctx context.Context, fn func(pgx.Tx) error) error {
			tenant, _ := tenancy.FromContext(ctx)
			return database.InTenant(ctx, w.pool, tenant, fn)
		},
		Load: func(_ context.Context, _ pgx.Tx, _ filter.Definition, ids []uuid.UUID, _ string) ([]Thing, error) {
			out := make([]Thing, 0, len(ids))
			for _, id := range ids {
				out = append(out, Thing{ID: id.String()})
			}
			return out, nil
		},
		ID: func(t Thing) uuid.UUID { return uuid.MustParse(t.ID) },
	})
	return mux
}

func send(t *testing.T, mux *http.ServeMux, tenant uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+typeid.WorkspaceID(tenant).String()+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// A list past its budget is 422, never a 500, naming the condition most likely at fault: a pattern before an exact
// condition, since no index serves it.
func TestBudget(t *testing.T) {
	t.Parallel()
	w := setup(t)
	slow := things(t, w, "pg_sleep(0.05) IS NOT NULL", 20*time.Millisecond)
	rec := send(t, slow, w.ours, httpapi.QueryMethod, "/things", `{"filter": {"and": [
		{"field": "b_number", "op": "gte", "value": 0}, {"field": "c_text", "op": "contains", "value": "a"}]}}`)
	var e struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnprocessableEntity || len(e.Errors["filter/and/1"]) == 0 ||
		!strings.Contains(e.Message, "too broad") {
		t.Errorf("past the budget: %d %s, want 422 naming filter/and/1", rec.Code, rec.Body)
	}
	// By GET too, naming the shorthand's parameter.
	rec = send(t, slow, w.ours, http.MethodGet, "/things?b_text=Ada", "")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"b_text"`) {
		t.Errorf("GET past the budget: %d %s", rec.Code, rec.Body)
	}

	// Within it, the same filter answers.
	fast := things(t, w, "", 0)
	rec = send(t, fast, w.ours, httpapi.QueryMethod, "/things?count=true", `{"filter": {"and": [
		{"field": "b_number", "op": "gte", "value": 0}, {"field": "c_text", "op": "contains", "value": "a"}]}}`)
	var page []Thing
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK ||
		rec.Header().Get("Total-Count") != "2" || len(page) != 2 {
		t.Errorf("within the budget: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}
