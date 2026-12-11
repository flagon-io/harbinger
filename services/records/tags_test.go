package records_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/records"
)

// owner is a record owner for the tests: the records each workspace has, by ID, with their names.
type owner struct {
	mu   sync.Mutex
	recs map[uuid.UUID]map[uuid.UUID]string
}

func (o *owner) add(ws, id uuid.UUID, name string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.recs[ws] == nil {
		o.recs[ws] = map[uuid.UUID]string{}
	}
	o.recs[ws][id] = name
}

func (o *owner) Readable(_ context.Context, ws uuid.UUID, _ string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if name, ok := o.recs[ws][id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

type tagsAPI struct {
	t     *testing.T
	mux   *http.ServeMux
	owner *owner
}

func newTagsAPI(t *testing.T) *tagsAPI {
	t.Helper()
	r := records.New(nil)
	sources := append(r.Components(), migrate.Source{Schema: r.Name(), FS: r.Migrations()})
	pool := databasetest.Open(t, sources...)
	o := &owner{recs: map[uuid.UUID]map[uuid.UUID]string{}}
	dir := recordref.NewDirectory(recordref.Object{Key: "customers.customer", Prefix: "customer", Owner: o})
	mux := http.NewServeMux()
	records.New(pool).WithDirectory(dir).Register(httpapi.New(mux, "", config.Sites{}))
	return &tagsAPI{t: t, mux: mux, owner: o}
}

func (a *tagsAPI) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, "/workspaces/"+typeid.WorkspaceID(tenant).String()+path,
		strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func (a *tagsAPI) tag(tenant uuid.UUID, body string) records.Tag {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/tags", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /tags: %d %s", rec.Code, rec.Body)
	}
	return decodeAs[records.Tag](a.t, rec)
}

func customerPath(id uuid.UUID) string {
	return "/objects/customers.customer/records/" + typeid.CustomerID(id).String()
}

func TestTags(t *testing.T) {
	t.Parallel()
	a := newTagsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()

	dog := a.tag(ws, `{"name":"Dog on site","color":"amber"}`)
	if dog.Color != "amber" || dog.Version != 1 || dog.Archived {
		t.Errorf("made %+v", dog)
	}
	gate := a.tag(ws, `{"name":"Gate code"}`)
	if gate.Color != "gray" {
		t.Errorf("default color: %+v", gate)
	}

	// A name is the workspace's once, case aside; another workspace's is its own.
	if rec := a.do(ws, http.MethodPost, "/tags", `{"name":"  DOG ON SITE "}`); rec.Code != http.StatusConflict {
		t.Errorf("a taken name: %d %s", rec.Code, rec.Body)
	}
	a.tag(other, `{"name":"Dog on site"}`)
	if rec := a.do(ws, http.MethodPatch, "/tags/"+gate.ID.String(), `{"name":"dog on site"}`); rec.Code != http.StatusConflict {
		t.Errorf("renaming to a taken name: %d %s", rec.Code, rec.Body)
	}

	// A create with the client's ID, sent again, is the same tag; with another body, a conflict.
	id := typeid.TagID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","name":"Allergies","color":"red"}`
	first, again := a.do(ws, http.MethodPost, "/tags", body), a.do(ws, http.MethodPost, "/tags", body)
	if first.Code != http.StatusCreated || again.Code != http.StatusOK {
		t.Errorf("a create sent again: %d, %d %s", first.Code, again.Code, again.Body)
	}
	if rec := a.do(ws, http.MethodPost, "/tags", `{"id":"`+id.String()+`","name":"Other"}`); rec.Code != http.StatusConflict {
		t.Errorf("an ID taken by another body: %d", rec.Code)
	}

	list := decodeAs[[]records.Tag](t, a.do(ws, http.MethodGet, "/tags", ""))
	if len(list) != 3 || list[0].Name != "Allergies" || list[1].Name != "Dog on site" || list[2].Name != "Gate code" {
		t.Errorf("by name: %+v", list)
	}

	// If-Match: a stale version is 412.
	if rec := a.do(ws, http.MethodPatch, "/tags/"+gate.ID.String(), `{"color":"blue"}`, "If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("stale If-Match: %d", rec.Code)
	}
	changed := decodeAs[records.Tag](t, a.do(ws, http.MethodPatch, "/tags/"+gate.ID.String(), `{"color":"blue"}`,
		"If-Match", `"1"`))
	if changed.Color != "blue" || changed.Version != 2 {
		t.Errorf("changed %+v", changed)
	}

	// Another workspace's tag is 404.
	if rec := a.do(other, http.MethodGet, "/tags/"+dog.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another's tag: %d", rec.Code)
	}
}

func TestRecordTags(t *testing.T) {
	t.Parallel()
	a := newTagsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	home, shop := uuid.NewV7(), uuid.NewV7()
	a.owner.add(ws, home, "Avery Home")
	a.owner.add(ws, shop, "Shop")
	dog := a.tag(ws, `{"name":"Dog on site","color":"amber"}`)
	gate := a.tag(ws, `{"name":"Gate code"}`)

	for _, tag := range []records.Tag{dog, gate, dog} { // applying twice changes nothing
		if rec := a.do(ws, http.MethodPut, customerPath(home)+"/tags/"+tag.ID.String(), ""); rec.Code != http.StatusNoContent {
			t.Fatalf("PUT tag: %d %s", rec.Code, rec.Body)
		}
	}
	on := decodeAs[[]records.Tag](t, a.do(ws, http.MethodGet, customerPath(home)+"/tags", ""))
	if len(on) != 2 || on[0].ID != dog.ID || on[1].ID != gate.ID {
		t.Errorf("the record's tags: %+v", on)
	}
	// A page at a time.
	first := a.do(ws, http.MethodGet, customerPath(home)+"/tags?limit=1", "")
	link := first.Header().Get("Link")
	if got := decodeAs[[]records.Tag](t, first); len(got) != 1 || got[0].ID != dog.ID || link == "" {
		t.Errorf("the first page: %+v, %q", got, link)
	} else {
		path := strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`)
		_, path, _ = strings.Cut(path, typeid.WorkspaceID(ws).String())
		rest := a.do(ws, http.MethodGet, path, "")
		if got := decodeAs[[]records.Tag](t, rest); len(got) != 1 || got[0].ID != gate.ID || rest.Header().Get("Link") != "" {
			t.Errorf("the next page: %+v", got)
		}
	}

	// A record the owner doesn't have is 404, as one in another workspace; so is a record of an object nobody
	// answers for, or an ID of another type.
	for _, path := range []string{customerPath(uuid.NewV7()) + "/tags",
		"/objects/custom.nothing/records/" + typeid.CustomerID(home).String() + "/tags",
		"/objects/customers.customer/records/" + typeid.ContactID(home).String() + "/tags"} {
		if rec := a.do(ws, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	if rec := a.do(other, http.MethodGet, customerPath(home)+"/tags", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's record: %d", rec.Code)
	}
	// Another workspace can't put its tag on this one's record, nor this one's tag on its own.
	theirs := a.tag(other, `{"name":"Theirs"}`)
	if rec := a.do(ws, http.MethodPut, customerPath(home)+"/tags/"+theirs.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's tag: %d", rec.Code)
	}

	// The tagged records, and the tags on a page of records.
	a.do(ws, http.MethodPut, customerPath(shop)+"/tags/"+dog.ID.String(), "")
	tagged := decodeAs[[]recordref.Named](t, a.do(ws, http.MethodGet, "/tags/"+dog.ID.String()+"/records", ""))
	if len(tagged) != 2 {
		t.Errorf("the tag's records: %+v", tagged)
	}
	page := decodeAs[struct {
		Records []records.RecordTags `json:"records"`
	}](t, a.do(ws, http.MethodGet, "/objects/customers.customer/record-tags?record_id="+
		typeid.CustomerID(home).String()+"&record_id="+typeid.CustomerID(shop).String(), "")).Records
	if len(page) != 2 || len(page[0].TagIDs) != 2 || len(page[1].TagIDs) != 1 {
		t.Errorf("a page's tags: %+v", page)
	}

	// Archived: refused on a record, kept where it is.
	a.do(ws, http.MethodPatch, "/tags/"+gate.ID.String(), `{"archived":true}`)
	if rec := a.do(ws, http.MethodPut, customerPath(shop)+"/tags/"+gate.ID.String(), ""); rec.Code != http.StatusConflict {
		t.Errorf("an archived tag: %d", rec.Code)
	}

	// Removing, twice; deleting a tag takes it off every record, and its name is free again.
	for range 2 {
		if rec := a.do(ws, http.MethodDelete, customerPath(home)+"/tags/"+gate.ID.String(), ""); rec.Code != http.StatusNoContent {
			t.Errorf("DELETE tag: %d", rec.Code)
		}
	}
	if rec := a.do(ws, http.MethodDelete, "/tags/"+dog.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("deleting a tag: %d %s", rec.Code, rec.Body)
	}
	if on := decodeAs[[]records.Tag](t, a.do(ws, http.MethodGet, customerPath(home)+"/tags", "")); len(on) != 0 {
		t.Errorf("after deleting: %+v", on)
	}
	a.tag(ws, `{"name":"Dog on site"}`)

	// A change shows in the feed once every transaction older than it has finished, and other tests' share the
	// database, so it's read until it has them all.
	deleted, seen := 0, 0
	for range 100 {
		feed := decodeAs[[]records.TagChange](t, a.do(ws, http.MethodGet, "/tags/changes", ""))
		deleted, seen = 0, len(feed)
		for _, c := range feed {
			if c.DeletedAt != nil {
				deleted++
			}
		}
		if seen == 3 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if deleted != 1 || seen != 3 {
		t.Errorf("the feed: %d tombstones of %d", deleted, seen)
	}
}
