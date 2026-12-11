package catalog_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/catalog"
)

type api struct {
	t   *testing.T
	mux *http.ServeMux
	svc *catalog.Service
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := catalog.New(nil)
	pool := databasetest.Open(t, migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	mux := http.NewServeMux()
	s := catalog.New(pool)
	s.Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux, svc: s}
}

func workspace(tenant uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(tenant).String() }

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") {
		path = workspace(tenant) + path
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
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

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
	return v
}

const tuneUp = `{"kind":"service","name":"Furnace tune-up","unit_price":{"amount":"12500.00","currency":"USD","per":"each"},"duration":5400}`

func (a *api) create(tenant uuid.UUID, body string) catalog.Item {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/catalog-items", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /catalog-items: %d %s", rec.Code, rec.Body)
	}
	return decode[catalog.Item](a.t, rec)
}

func TestItems(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()

	item := a.create(tenant, tuneUp)
	if item.UnitPrice.Amount != "12500" || item.UnitPrice.Currency != "USD" || item.UnitPrice.Per != "each" ||
		item.TaxBehavior != "exclusive" || item.TaxCode != "general" || !item.Active || item.Version != 1 ||
		item.Duration == nil || *item.Duration != 5400 {
		t.Errorf("created %+v", item)
	}
	a.create(tenant, `{"kind":"product","name":"air filter","unit_price":{"amount":"0.35","currency":"USD","per":"each"}}`)

	list := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items", ""))
	if len(list) != 2 || list[0].Name != "air filter" || list[1].Name != "Furnace tune-up" {
		t.Errorf("by name, case aside: %+v", list)
	}
	services := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items?kind=service", ""))
	if len(services) != 1 || services[0].ID != item.ID {
		t.Errorf("services: %+v", services)
	}
	found := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items?q=FILTER", ""))
	if len(found) != 1 || found[0].Name != "air filter" {
		t.Errorf("q=FILTER: %+v", found)
	}

	rec := a.do(tenant, http.MethodPatch, "/catalog-items/"+item.ID.String(),
		`{"active":false,"duration":null,"unit_price":{"amount":"13000","currency":"USD","per":"each"}}`)
	changed := decode[catalog.Item](t, rec)
	if rec.Code != http.StatusOK || changed.Active || changed.Duration != nil || changed.UnitPrice.Amount != "13000" ||
		changed.Version != 2 || changed.Name != item.Name {
		t.Errorf("PATCH: %d %+v", rec.Code, changed)
	}
	inactive := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items?active=false", ""))
	if len(inactive) != 1 || inactive[0].ID != item.ID {
		t.Errorf("active=false: %+v", inactive)
	}
}

func TestItemsRefuseWhatIsntMoney(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	for _, price := range []string{
		`{"amount":"12.5.0","currency":"USD","per":"each"}`,
		`{"amount":"-100","currency":"USD","per":"each"}`,
		`{"amount":"100","currency":"usd","per":"each"}`,
		`{"amount":"100","currency":"XXX","per":"each"}`,
		`{"amount":"100","currency":"USD","per":"bushel"}`,
		`{"amount":100,"currency":"USD","per":"each"}`,
	} {
		rec := a.do(tenant, http.MethodPost, "/catalog-items", `{"kind":"service","name":"x","unit_price":`+price+`}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("price %s: %d %s", price, rec.Code, rec.Body)
		}
	}
}

// Two workspaces: neither sees, changes nor deletes the other's items, nor finds them in its feed, and each answer
// is a missing item's.
func TestAnotherWorkspacesItemsAreNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	item := a.create(owner, tuneUp)
	missing := "/catalog-items/" + typeid.ItemID(uuid.NewV7()).String()

	for _, c := range []struct{ method, body string }{{http.MethodGet, ""}, {http.MethodPatch, `{"name":"Mine now"}`}} {
		rec := a.do(other, c.method, "/catalog-items/"+item.ID.String(), c.body)
		gone := a.do(other, c.method, missing, c.body)
		if rec.Code != http.StatusNotFound || rec.Body.String() != gone.Body.String() {
			t.Errorf("%s another's item: %d %s; a missing one's: %d %s", c.method, rec.Code, rec.Body, gone.Code, gone.Body)
		}
	}
	if rec := a.do(other, http.MethodDelete, "/catalog-items/"+item.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE another's: %d", rec.Code)
	}
	if list := decode[[]catalog.Item](t, a.do(other, http.MethodGet, "/catalog-items", "")); len(list) != 0 {
		t.Errorf("another's list: %+v", list)
	}
	if feed := decode[[]catalog.ItemChange](t, a.do(other, http.MethodGet, "/catalog-items/changes", "")); len(feed) != 0 {
		t.Errorf("another's feed: %+v", feed)
	}
	if rec := a.do(owner, http.MethodGet, "/catalog-items/"+item.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the owner's item after: %d", rec.Code)
	}
	// An ID is unique in its workspace: another workspace's holding it is no conflict, and changes nothing of theirs.
	rec := a.do(other, http.MethodPost, "/catalog-items",
		`{"id":"`+item.ID.String()+`","kind":"service","name":"x","unit_price":{"amount":"1","currency":"USD","per":"each"}}`)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "Furnace") {
		t.Errorf("creating with another's ID: %d %s", rec.Code, rec.Body)
	}
	if got := decode[catalog.Item](t, a.do(owner, http.MethodGet, "/catalog-items/"+item.ID.String(), "")); got.Name != "Furnace tune-up" {
		t.Errorf("the owner's item after another made one with its ID: %+v", got)
	}
}

// What a device offline relies on: IDs it makes, a create sent twice, If-Match, tombstones, and the feed.
func TestItemsOffline(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()

	id := typeid.ItemID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","kind":"product","name":"Thermostat","unit_price":{"amount":"8900","currency":"USD","per":"each"}}`
	first := a.create(tenant, body)
	sent := a.do(tenant, http.MethodPost, "/catalog-items", body)
	again := decode[catalog.Item](t, sent)
	if sent.Code != http.StatusOK || first.ID != id || again.ID != id || again.Version != 1 {
		t.Errorf("a create sent twice: %+v then %d %+v", first, sent.Code, again)
	}
	// The same ID with another body is a conflict, and changes nothing.
	if rec := a.do(tenant, http.MethodPost, "/catalog-items", strings.Replace(body, "8900", "9900", 1)); rec.Code != http.StatusConflict {
		t.Errorf("the same ID, another body: %d %s", rec.Code, rec.Body)
	}
	v4 := `{"id":"` + typeid.ItemID(uuid.New()).String() + `","kind":"product","name":"x","unit_price":{"amount":"1","currency":"USD","per":"each"}}`
	if rec := a.do(tenant, http.MethodPost, "/catalog-items", v4); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an ID over a UUIDv4: %d", rec.Code)
	}
	if list := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items", "")); len(list) != 1 {
		t.Errorf("one item after a create sent twice: %+v", list)
	}
	if rec := a.do(tenant, http.MethodPost, "/catalog-items", `{"id":"note_01kc54x3swfmn9p7jcbnq7z2mv","kind":"product","name":"x","unit_price":{"amount":"1","currency":"USD","per":"each"}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an ID of another type: %d", rec.Code)
	}

	path := "/catalog-items/" + id.String()
	if etag := a.do(tenant, http.MethodGet, path, "").Header().Get("ETag"); etag != `"1"` {
		t.Errorf("the item's ETag: %q, want its version", etag)
	}
	if rec := a.do(tenant, http.MethodPatch, path, `{"name":"Smart thermostat"}`, "If-Match", `"1"`); rec.Code != http.StatusOK {
		t.Fatalf("PATCH at the current version: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodPatch, path, `{"name":"Stale"}`, "If-Match", `"1"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("PATCH at a stale version: %d %s", rec.Code, rec.Body)
	}
	// An Idempotency-Key on an update: the retry gets the first answer, and nothing happens twice.
	k := "Idempotency-Key"
	r1 := a.do(tenant, http.MethodPatch, path, `{"description":"Wi-Fi"}`, k, "patch-1")
	r2 := a.do(tenant, http.MethodPatch, path, `{"description":"Wi-Fi"}`, k, "patch-1")
	if r1.Code != http.StatusOK || r2.Body.String() != r1.Body.String() || decode[catalog.Item](t, r2).Version != 3 {
		t.Errorf("a PATCH retried: %d %s, then %s", r1.Code, r1.Body, r2.Body)
	}

	other := a.create(tenant, tuneUp)
	if rec := a.do(tenant, http.MethodDelete, path, "", "If-Match", `"2"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("DELETE at a stale version: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodDelete, path, "", "If-Match", `"3"`); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET a deleted item: %d", rec.Code)
	}

	// The feed: every change in order, the deleted item's last as a tombstone, a page at a time. A change shows once
	// every transaction older than it has finished, and other tests' share the database, so it's read until it has
	// both.
	read := func() []catalog.ItemChange {
		var all []catalog.ItemChange
		next := "/catalog-items/changes?limit=1"
		for range 10 {
			rec := a.do(tenant, http.MethodGet, next, "")
			page := decode[[]catalog.ItemChange](t, rec)
			link := rec.Header().Get("Link")
			if link == "" {
				t.Fatal("a feed's page without a Link")
			}
			if len(page) == 0 {
				break
			}
			if len(page) != 1 {
				t.Fatalf("a page of one: %+v", page)
			}
			all = append(all, page...)
			next = strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="next"`)
		}
		return all
	}
	var all []catalog.ItemChange
	for range 50 {
		if all = read(); len(all) == 2 && all[1].DeletedAt != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Each record once, at its latest: the tune-up, then the thermostat's tombstone.
	if len(all) != 2 || all[0].ID != other.ID || all[0].DeletedAt != nil ||
		all[1].ID != id || all[1].DeletedAt == nil || all[1].Version != 4 {
		t.Errorf("the feed: %+v", all)
	}
}

// A regulated product carries its registration number and active ingredients; regulated=true lists those alone, and
// another workspace's never.
func TestRegulatedProducts(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.create(tenant, tuneUp)
	product := a.create(tenant, `{"kind":"product","name":"Sample Concentrate","unit_price":{"amount":"4500",`+
		`"currency":"USD","per":"each"},"registration_number":" 12345-678 ","active_ingredient":"Ingredient A 7.9%"}`)
	if product.RegistrationNumber != "12345-678" || product.ActiveIngredient != "Ingredient A 7.9%" {
		t.Errorf("created %+v", product)
	}
	a.create(other, `{"kind":"product","name":"Theirs","unit_price":{"amount":"1","currency":"USD","per":"each"},`+
		`"registration_number":"999-1"}`)

	regulated := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items?regulated=true", ""))
	if len(regulated) != 1 || regulated[0].ID != product.ID {
		t.Errorf("regulated=true: %+v", regulated)
	}
	rest := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items?regulated=false", ""))
	if len(rest) != 1 || rest[0].Name != "Furnace tune-up" {
		t.Errorf("regulated=false: %+v", rest)
	}

	rec := a.do(tenant, http.MethodPatch, "/catalog-items/"+product.ID.String(),
		`{"active_ingredient":"Ingredient A 8%"}`)
	changed := decode[catalog.Item](t, rec)
	if rec.Code != http.StatusOK || changed.ActiveIngredient != "Ingredient A 8%" ||
		changed.RegistrationNumber != "12345-678" {
		t.Errorf("PATCH active_ingredient: %d %+v", rec.Code, changed)
	}
	rec = a.do(tenant, http.MethodPatch, "/catalog-items/"+product.ID.String(), `{"registration_number":null}`)
	if cleared := decode[catalog.Item](t, rec); rec.Code != http.StatusOK || cleared.RegistrationNumber != "" {
		t.Errorf("PATCH registration_number null: %d %+v", rec.Code, cleared)
	}
	left := decode[[]catalog.Item](t, a.do(tenant, http.MethodGet, "/catalog-items?regulated=true", ""))
	if len(left) != 0 {
		t.Errorf("regulated=true after clearing: %+v", left)
	}
}
