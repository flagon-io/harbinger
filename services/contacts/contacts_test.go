package contacts_test

import (
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/contacts"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
)

type api struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *contacts.Service
	mux  *http.ServeMux
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := contacts.New(nil)
	pool := databasetest.Open(t, migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	mux := http.NewServeMux()
	svc = contacts.New(pool)
	svc.Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, pool: pool, svc: svc, mux: mux}
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") {
		path = workspace(tenant) + path
	}
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	for _, h := range headers {
		maps.Copy(req.Header, h)
	}
	if tenant != uuid.Nil() {
		req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func (a *api) create(tenant uuid.UUID, body string) contacts.Contact {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/contacts", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /contacts %s: %d %s", body, rec.Code, rec.Body)
	}
	var c contacts.Contact
	decode(a.t, rec, &c)
	return c
}

func workspace(tenant uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(tenant).String() }

func TestContacts(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()

	org := a.create(tenant, `{"kind":"organization","name":"Brightwater Dental","website":"https://brightwater.example.com"}`)
	maya := a.create(tenant, `{"kind":"person","name":"Maya Okafor","title":"Operations lead","organization_id":"`+
		org.ID.String()+`","emails":[{"address":"Maya@Example.COM","label":"work"}],"phones":[{"number":"+14155550123"}]}`)
	if maya.Version != 1 || maya.OrganizationID == nil || *maya.OrganizationID != org.ID ||
		len(maya.Emails) != 1 || maya.Emails[0].Address != "Maya@example.com" || len(maya.Phones) != 1 ||
		maya.CustomFields == nil {
		t.Errorf("created %+v", maya)
	}

	rec := a.do(tenant, http.MethodGet, "/contacts/"+maya.ID.String(), "")
	if rec.Code != http.StatusOK || rec.Header().Get("ETag") != `"1"` {
		t.Errorf("GET: %d ETag %q", rec.Code, rec.Header().Get("ETag"))
	}

	// By name; by search on a name or an email's start; by kind; an organization's people; by ID.
	for query, want := range map[string]string{
		"":                                    "Brightwater Dental,Maya Okafor",
		"?q=okaf":                             "Maya Okafor",
		"?q=maya@ex":                          "Maya Okafor",
		"?q=example.com":                      "",
		"?kind=organization":                  "Brightwater Dental",
		"?organization_id=" + org.ID.String(): "Maya Okafor",
		"?id=" + org.ID.String():              "Brightwater Dental",
	} {
		var list []contacts.Contact
		decode(t, a.do(tenant, http.MethodGet, "/contacts"+query, ""), &list)
		var names []string
		for _, c := range list {
			names = append(names, c.Name)
		}
		if got := strings.Join(names, ","); got != want {
			t.Errorf("list %q: %s, want %s", query, got, want)
		}
	}

	// A merge patch: what's sent changes, null clears, the rest stays; the version moves.
	rec = a.do(tenant, http.MethodPatch, "/contacts/"+maya.ID.String(),
		`{"title":null,"phones":[{"number":"+442071234567","label":"office"}]}`)
	var patched contacts.Contact
	decode(t, rec, &patched)
	if rec.Code != http.StatusOK || patched.Title != nil || patched.Name != "Maya Okafor" || patched.Version != 2 ||
		len(patched.Phones) != 1 || patched.Phones[0].Number != "+442071234567" || len(patched.Emails) != 1 {
		t.Errorf("PATCH: %d %+v", rec.Code, patched)
	}
	// If-Match with a version it no longer has is 412, and changes nothing.
	stale := http.Header{"If-Match": {`"1"`}}
	if rec := a.do(tenant, http.MethodPatch, "/contacts/"+maya.ID.String(), `{"name":"Someone"}`, stale); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("PATCH with a stale If-Match: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodDelete, "/contacts/"+maya.ID.String(), "", stale); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("DELETE with a stale If-Match: %d", rec.Code)
	}
	current := http.Header{"If-Match": {`"2"`}}
	if rec := a.do(tenant, http.MethodPatch, "/contacts/"+maya.ID.String(), `{"name":"Maya O."}`, current); rec.Code != http.StatusOK {
		t.Errorf("PATCH with the current If-Match: %d %s", rec.Code, rec.Body)
	}

	if rec := a.do(tenant, http.MethodDelete, "/contacts/"+maya.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodGet, "/contacts/"+maya.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET a deleted contact: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodDelete, "/contacts/"+maya.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE again: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodPatch, "/contacts/"+maya.ID.String(), `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("PATCH a deleted contact: %d", rec.Code)
	}
}

// A create naming its own ID is idempotent on it: the same again is 200 with the contact as it is, another body 409.
// The ID is the workspace's own: another workspace makes a contact with it, unaware of the first, each its own.
func TestCreateWithClientID(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	id := typeid.ContactID(uuid.NewV7())
	body := `{"id":"` + id.String() + `","kind":"person","name":"Leo Park"}`
	first := a.create(tenant, body)
	if first.ID != id {
		t.Fatalf("created %s, want %s", first.ID, id)
	}
	again := a.do(tenant, http.MethodPost, "/contacts", body)
	var got contacts.Contact
	decode(t, again, &got)
	if again.Code != http.StatusOK || got.ID != id || got.Version != 1 {
		t.Errorf("the same create again: %d %+v", again.Code, got)
	}
	if rec := a.do(tenant, http.MethodPost, "/contacts", `{"id":"`+id.String()+`","kind":"person","name":"Other"}`); rec.Code != http.StatusConflict {
		t.Errorf("another create with the ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(other, http.MethodPost, "/contacts", `{"id":"`+id.String()+`","kind":"person","name":"Mia Park"}`); rec.Code != http.StatusCreated {
		t.Errorf("another workspace with the ID: %d %s, want 201", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodGet, "/contacts/"+id.String(), ""); !strings.Contains(rec.Body.String(),
		`"name":"Leo Park"`) {
		t.Errorf("the first workspace's, after another made one with its ID: %s", rec.Body)
	}
	v4 := typeid.ContactID(uuid.NewV4())
	if rec := a.do(tenant, http.MethodPost, "/contacts", `{"id":"`+v4.String()+`","kind":"person","name":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a UUIDv4 ID: %d", rec.Code)
	}
}

// Writes other than creates take an Idempotency-Key too: a retried change is replayed, not applied twice.
func TestRetriedPatchIsReplayed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	c := a.create(tenant, `{"kind":"person","name":"Ada"}`)
	key := http.Header{"Idempotency-Key": {uuid.NewV4().String()}}
	first := a.do(tenant, http.MethodPatch, "/contacts/"+c.ID.String(), `{"name":"Ada L."}`, key)
	retry := a.do(tenant, http.MethodPatch, "/contacts/"+c.ID.String(), `{"name":"Ada L."}`, key)
	if first.Code != http.StatusOK || retry.Body.String() != first.Body.String() ||
		retry.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("retry: %d %s", retry.Code, retry.Body)
	}
	var now contacts.Contact
	decode(t, a.do(tenant, http.MethodGet, "/contacts/"+c.ID.String(), ""), &now)
	if now.Version != 2 {
		t.Errorf("version %d after a change retried, want 2", now.Version)
	}
}

// The changes feed gives every change once, in order, deletes as tombstones, and a Link that's always there.
func TestChangesFeed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	one := a.create(tenant, `{"kind":"person","name":"One"}`)
	two := a.create(tenant, `{"kind":"person","name":"Two"}`)
	a.create(other, `{"kind":"person","name":"Another's"}`)

	feed := func(path string) ([]contacts.Contact, string) {
		rec := a.do(tenant, http.MethodGet, path, "")
		var page []contacts.Contact
		decode(t, rec, &page)
		link := rec.Header().Get("Link")
		next, _, _ := strings.Cut(strings.TrimPrefix(link, "<"), ">")
		if rec.Code != http.StatusOK || next == "" {
			t.Fatalf("GET %s: %d Link %q", path, rec.Code, link)
		}
		return page, next
	}
	var page []contacts.Contact
	var next string
	for range 50 {
		if page, next = feed("/contacts/changes"); len(page) >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(page) != 2 || page[0].ID != one.ID || page[1].ID != two.ID {
		t.Fatalf("first page %+v", page)
	}
	page, next = feed(next)
	if len(page) != 0 {
		t.Errorf("caught up, got %+v", page)
	}
	a.do(tenant, http.MethodPatch, "/contacts/"+two.ID.String(), `{"name":"Two, again"}`)
	a.do(tenant, http.MethodDelete, "/contacts/"+one.ID.String(), "")
	// A change shows once every transaction older than it has finished: other tests' share the database, so wait a
	// moment for them.
	for range 50 {
		if page, _ = feed(next); len(page) >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(page) != 2 || page[0].Name != "Two, again" || page[1].ID != one.ID || page[1].DeletedAt == nil {
		t.Errorf("after a change and a delete: %+v", page)
	}
}

func TestAnotherTenantsContactsAreNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	c := a.create(owner, `{"kind":"organization","name":"Mine"}`)
	for _, r := range []struct {
		method, body string
		status       int
	}{
		{http.MethodGet, "", 404}, {http.MethodPatch, `{"name":"theirs"}`, 404}, {http.MethodDelete, "", 204},
	} {
		if rec := a.do(other, r.method, "/contacts/"+c.ID.String(), r.body); rec.Code != r.status {
			t.Errorf("%s another's contact: %d", r.method, rec.Code)
		}
	}
	var list []contacts.Contact
	decode(t, a.do(other, http.MethodGet, "/contacts?id="+c.ID.String(), ""), &list)
	if len(list) != 0 {
		t.Errorf("another's list: %+v", list)
	}
	if rec := a.do(other, http.MethodPost, "/contacts", `{"kind":"person","name":"x","organization_id":"`+c.ID.String()+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another's organization: %d", rec.Code)
	}
	if rec := a.do(owner, http.MethodGet, "/contacts/"+c.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the owner's GET after: %d", rec.Code)
	}
	// Underneath, Postgres keeps them apart: no tenant, no rows.
	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM contacts.contacts`).Scan(new(int)); err == nil {
		t.Error("read contacts without a tenant")
	}
	var n int
	err := database.InTenant(t.Context(), a.pool, other, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM contacts.contacts`).Scan(&n)
	})
	if err != nil || n != 0 {
		t.Errorf("another tenant sees %d (%v)", n, err)
	}
}

func TestInvalidContacts(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	person := a.create(tenant, `{"kind":"person","name":"P"}`)
	for name, c := range map[string]struct{ body, field string }{
		"no name":                 {`{"kind":"person","name":""}`, "name"},
		"unknown kind":            {`{"kind":"robot","name":"x"}`, "kind"},
		"bad email":               {`{"kind":"person","name":"x","emails":[{"address":"nope"}]}`, "emails.0.address"},
		"phone not E.164":         {`{"kind":"person","name":"x","phones":[{"number":"415 555 0123"}]}`, "phones.0.number"},
		"an organization's title": {`{"kind":"organization","name":"x","title":"CEO"}`, "title"},
		"a person's website":      {`{"kind":"person","name":"x","website":"https://x.example.com"}`, "website"},
		"a person as organization": {`{"kind":"person","name":"x","organization_id":"` + person.ID.String() + `"}`,
			"organization_id"},
	} {
		rec := a.do(tenant, http.MethodPost, "/contacts", c.body)
		var e struct {
			Errors map[string][]string `json:"errors"`
		}
		decode(t, rec, &e)
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors[c.field]) == 0 {
			t.Errorf("%s: %d %s, want 422 on %s", name, rec.Code, rec.Body, c.field)
		}
	}
	if rec := a.do(tenant, http.MethodPatch, "/contacts/"+person.ID.String(), `{"name":null}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("clearing the name: %d", rec.Code)
	}
}

// Other services find contacts through the client, in a workspace, never another's.
func TestClientLookup(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	org := a.create(tenant, `{"kind":"organization","name":"Northgate Supply"}`)
	gone := a.create(tenant, `{"kind":"person","name":"Gone"}`)
	a.do(tenant, http.MethodDelete, "/contacts/"+gone.ID.String(), "")
	c := contactsclient.New(rpc.InProcess("contacts", a.svc.Internal(), servicetoken.Ephemeral()))
	found, err := c.Lookup(t.Context(), tenant, []uuid.UUID{org.ID.UUID(), gone.ID.UUID(), uuid.NewV7()})
	if err != nil || len(found) != 2 || found[org.ID.UUID()].Kind != "organization" || !found[gone.ID.UUID()].Deleted {
		t.Errorf("lookup: %+v %v", found, err)
	}
	found, err = c.Lookup(t.Context(), other, []uuid.UUID{org.ID.UUID()})
	if err != nil || len(found) != 0 {
		t.Errorf("another workspace's lookup: %+v %v", found, err)
	}
	// With its addresses and numbers, the primary first: where a message to it goes.
	ada := a.create(tenant, `{"kind":"person","name":"Ada","emails":[{"address":"ada@example.com"},
		{"address":"ada@work.example.com"}],"phones":[{"number":"+14155550123"}]}`)
	found, err = c.Lookup(t.Context(), tenant, []uuid.UUID{ada.ID.UUID(), org.ID.UUID()})
	if got := found[ada.ID.UUID()]; err != nil || len(got.Emails) != 2 || got.Emails[0] != "ada@example.com" ||
		len(got.Phones) != 1 || got.Phones[0] != "+14155550123" || found[org.ID.UUID()].Emails == nil {
		t.Errorf("a person's addresses: %+v %v", found, err)
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%d %q: %v", rec.Code, rec.Body, err)
	}
}
