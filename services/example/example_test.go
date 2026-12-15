package example_test

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
)

// api is the service's routes against the test database, with a request acting for whichever tenant a test names, as
// the edge does from the caller's membership of the workspace in the path (TestThroughTheEdge goes through it).
type api struct {
	t    *testing.T
	pool *pgxpool.Pool
	mux  *http.ServeMux
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := example.New(nil)
	pool := databasetest.Open(t, sources(svc)...)
	mux := http.NewServeMux()
	example.New(pool).Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, pool: pool, mux: mux}
}

// do sends a request acting for tenant, or for none when tenant is the nil UUID.
func (a *api) do(tenant uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.doWith(tenant, method, path, body, nil)
}

// doWith sends a request as do does, with headers. path is within the tenant's workspace (/notes...), except a
// Link's, which is whole already.
func (a *api) doWith(tenant uuid.UUID, method, path, body string, headers http.Header) *httptest.ResponseRecorder {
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
	maps.Copy(req.Header, headers)
	if tenant != uuid.Nil() {
		// A member, with a member's access: every note in reach (the record level's own tests narrow it).
		ctx := access.WithAccess(tenancy.WithTenant(req.Context(), tenant), access.Builtin(auth.RoleMember))
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

// sources are the service's migrations, its components' first, as harbinger migrate applies them.
func sources(svc *example.Service) []migrate.Source {
	return append(svc.Components(), migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
}

func (a *api) create(tenant uuid.UUID, body string) example.Note {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/notes", `{"body":`+quote(body)+`}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /notes: %d %s", rec.Code, rec.Body)
	}
	var n example.Note
	decode(a.t, rec, &n)
	if loc, want := rec.Header().Get("Location"), workspace(tenant)+"/notes/"+n.ID.String(); loc != want {
		a.t.Errorf("Location %q, want %s", loc, want)
	}
	return n
}

// workspace is the path of the workspace whose ID is the tenant's.
func workspace(tenant uuid.UUID) string { return "/workspaces/" + typeid.WorkspaceID(tenant).String() }

func TestNotes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()

	first := a.create(tenant, "first")
	second := a.create(tenant, "second")
	if first.Body != "first" || first.CreatedAt.IsZero() || first.CreatedAt.Location().String() != "UTC" {
		t.Errorf("created %+v", first)
	}

	rec := a.do(tenant, http.MethodGet, "/notes/"+first.ID.String(), "")
	var got example.Note
	decode(t, rec, &got)
	if rec.Code != http.StatusOK || !reflect.DeepEqual(got, first) {
		t.Errorf("GET: %d %+v, want %+v", rec.Code, got, first)
	}

	// Newest first.
	var list []example.Note
	decode(t, a.do(tenant, http.MethodGet, "/notes", ""), &list)
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Errorf("list %+v", list)
	}

	if rec := a.do(tenant, http.MethodDelete, "/notes/"+first.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodGet, "/notes/"+first.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET after DELETE: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodDelete, "/notes/"+first.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE again: %d, want 204: deleting is idempotent", rec.Code)
	}
}

// A tenant never sees, changes or learns of another's notes: each answer is exactly a missing note's, 404 for GET and
// 204 for the idempotent DELETE, which leaves the note be.
func TestAnotherTenantsNotesAreNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	note := a.create(owner, "mine")

	for method, status := range map[string]int{http.MethodGet: http.StatusNotFound, http.MethodDelete: http.StatusNoContent} {
		missing := a.do(other, method, "/notes/"+typeid.NoteID(uuid.NewV7()).String(), "")
		rec := a.do(other, method, "/notes/"+note.ID.String(), "")
		if rec.Code != status || missing.Code != status || rec.Body.String() != missing.Body.String() {
			t.Errorf("%s another tenant's note: %d %s, want what a missing note gets: %d %s",
				method, rec.Code, rec.Body, missing.Code, missing.Body)
		}
	}
	var list []example.Note
	decode(t, a.do(other, http.MethodGet, "/notes", ""), &list)
	if len(list) != 0 {
		t.Errorf("another tenant's list: %+v", list)
	}
	// And it's still there for its owner.
	if rec := a.do(owner, http.MethodGet, "/notes/"+note.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the owner's GET: %d", rec.Code)
	}
}

// members stands in for identity and tenants, which a service never imports: a token is its user's ID, and each user
// belongs to one workspace.
type members map[uuid.UUID]uuid.UUID

func (members) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if id, err := uuid.Parse(token); err == nil {
		return auth.Principal{User: id, Kind: credential.Session}, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

func (m members) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	if m[user] != workspace {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return auth.Membership{Workspace: workspace, Role: auth.RoleMember}, nil
}

// staffed is members, each with the role roles gives them, a member's otherwise, or the workspace's own role granting
// what grants gives them.
type staffed struct {
	members
	roles  map[uuid.UUID]auth.Role
	grants map[uuid.UUID]map[string]string
}

func (s staffed) Membership(ctx context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	m, err := s.members.Membership(ctx, user, workspace)
	if err != nil {
		return m, err
	}
	if r, ok := s.roles[user]; ok {
		m.Role = r
	}
	if g, ok := s.grants[user]; ok {
		m.Role, m.Grants = "clerk", g
	}
	return m, nil
}

// Through the edge, as the API serves it: a signed-in member's request acts in the workspace its path names, and
// nobody else's does. The service as copied works there, not only in tests that hand it a tenant.
func TestThroughTheEdge(t *testing.T) {
	t.Parallel()
	svc := example.New(nil)
	pool := databasetest.Open(t, sources(svc)...)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	edge := members{alice: acme, bob: globex}
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: edge, Workspaces: edge}, example.New(pool))
	send := func(user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if user != uuid.Nil() {
			req.Header.Set("Authorization", "Bearer "+user.String())
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := send(alice, http.MethodPost, workspace(acme)+"/notes", `{"body":"Gate code is 4412."}`)
	var note example.Note
	decode(t, rec, &note)
	if rec.Code != http.StatusCreated || rec.Header().Get("Location") != workspace(acme)+"/notes/"+note.ID.String() {
		t.Fatalf("alice's create: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	mine := workspace(acme) + "/notes/" + note.ID.String()
	if rec := send(alice, http.MethodGet, mine, ""); rec.Code != http.StatusOK {
		t.Errorf("alice's own note: %d %s", rec.Code, rec.Body)
	}

	for _, tc := range []struct {
		name, method, path string
		user               uuid.UUID
		status             int
	}{
		{"signed out", http.MethodGet, workspace(acme) + "/notes", uuid.Nil(), 401},
		{"signed out, creating", http.MethodPost, workspace(acme) + "/notes", uuid.Nil(), 401},
		{"bob, in her workspace", http.MethodGet, mine, bob, 404},
		{"bob, listing hers", http.MethodGet, workspace(acme) + "/notes", bob, 404},
		{"bob, deleting hers", http.MethodDelete, mine, bob, 404},
		{"bob, her note in his own", http.MethodGet, workspace(globex) + "/notes/" + note.ID.String(), bob, 404},
		{"alice, no such workspace", http.MethodGet, workspace(uuid.NewV7()) + "/notes", alice, 404},
		{"alice, not a workspace ID", http.MethodGet, "/workspaces/acme/notes", alice, 422},
		{"alice, a note ID for a workspace's", http.MethodGet, "/workspaces/" + note.ID.String() + "/notes", alice, 422},
	} {
		if rec := send(tc.user, tc.method, tc.path, `{"body":"x"}`); rec.Code != tc.status {
			t.Errorf("%s: %s %s: %d %s, want %d", tc.name, tc.method, tc.path, rec.Code, rec.Body, tc.status)
		}
	}

	// Bob's workspace is his alone and empty; alice's note survived his tries.
	if rec := send(bob, http.MethodGet, workspace(globex)+"/notes", ""); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("bob's notes: %d %s, want []", rec.Code, rec.Body)
	}
	if rec := send(alice, http.MethodGet, mine, ""); rec.Code != http.StatusOK {
		t.Errorf("alice's note after bob: %d", rec.Code)
	}
}

// An empty list is [], never null.
func TestEmptyListIsAnArray(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	if rec := a.do(databasetest.NewTenant(), http.MethodGet, "/notes", ""); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("empty list: %s", rec.Body)
	}
}

// A list comes a page at a time: Link names the next page until the last, which has none, and following it walks
// every note once, newest first, while notes arriving at the top shift nothing.
func TestNotesArePaged(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	for _, body := range []string{"one", "two", "three", "four", "five"} {
		a.create(tenant, body)
	}
	a.create(other, "another tenant's")

	var seen []string
	path := "/notes?limit=2"
	for pages := 0; path != ""; pages++ {
		if pages > 3 {
			t.Fatalf("still paging after %d pages", pages)
		}
		rec := a.do(tenant, http.MethodGet, path, "")
		var page []example.Note
		decode(t, rec, &page)
		if rec.Code != http.StatusOK || len(page) > 2 {
			t.Fatalf("GET %s: %d, %d notes", path, rec.Code, len(page))
		}
		for _, n := range page {
			seen = append(seen, n.Body)
		}
		if pages == 0 {
			a.create(tenant, "six") // at the top: the next pages don't move
		}
		path = ""
		if link := rec.Header().Get("Link"); link != "" {
			next, ok := strings.CutPrefix(link, "<")
			next, rel, _ := strings.Cut(next, ">")
			if !ok || rel != `; rel="next"` || !strings.Contains(next, "limit=2") {
				t.Fatalf("Link %q", link)
			}
			path = next
		}
	}
	if got := strings.Join(seen, ","); got != "five,four,three,two,one" {
		t.Errorf("walked %s, want five,four,three,two,one", got)
	}

	// The default is 25, and one page is all there is: no Link.
	rec := a.do(tenant, http.MethodGet, "/notes", "")
	var all []example.Note
	decode(t, rec, &all)
	if len(all) != 6 || rec.Header().Get("Link") != "" {
		t.Errorf("default page: %d notes, Link %q", len(all), rec.Header().Get("Link"))
	}

	// Past the maximum is refused, never clamped; so is a cursor this list didn't give out (here, one naming
	// another list's operation).
	for _, path := range []string{"/notes?limit=101", "/notes?limit=0", "/notes?cursor=nonsense",
		"/notes?cursor=eyJrIjoiMSIsIm8iOiJsaXN0LXdvcmtzcGFjZXMifQ"} {
		rec := a.do(tenant, http.MethodGet, path, "")
		var e struct {
			Errors map[string][]string `json:"errors"`
		}
		decode(t, rec, &e)
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors) != 1 {
			t.Errorf("GET %s: %d %s, want 422 naming the parameter", path, rec.Code, rec.Body)
		}
	}
}

// A create retried with its Idempotency-Key gets the first answer again, and makes one note. The key is the tenant's
// alone: another tenant sending the same one makes its own note, and can't see the first's key, which row-level
// security keeps as it keeps the note.
func TestRetriedCreateIsReplayed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	key := http.Header{"Idempotency-Key": {uuid.NewV4().String()}}

	first := a.doWith(owner, http.MethodPost, "/notes", `{"body":"once"}`, key)
	retry := a.doWith(owner, http.MethodPost, "/notes", `{"body":"once"}`, key)
	if first.Code != http.StatusCreated || retry.Code != http.StatusCreated || retry.Body.String() != first.Body.String() ||
		retry.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("retry: %d %s, want the first answer, %d %s, replayed", retry.Code, retry.Body, first.Code, first.Body)
	}
	theirs := a.doWith(other, http.MethodPost, "/notes", `{"body":"once"}`, key)
	if theirs.Code != http.StatusCreated || theirs.Header().Get("Idempotent-Replayed") != "" ||
		theirs.Body.String() == first.Body.String() {
		t.Errorf("another tenant's same key: %d %s, want a note of its own", theirs.Code, theirs.Body)
	}
	for _, tenant := range []uuid.UUID{owner, other} {
		var notes []example.Note
		decode(t, a.do(tenant, http.MethodGet, "/notes", ""), &notes)
		var keys int
		err := database.InTenant(access.AsSystem(t.Context()), a.pool, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM example.idempotency_keys`).Scan(&keys)
		})
		if len(notes) != 1 || keys != 1 || err != nil {
			t.Errorf("tenant %s: %d notes, %d keys (%v), want 1 and 1", tenant, len(notes), keys, err)
		}
	}
}

// A request acting for no tenant is refused before it touches the database.
func TestNoTenantIsUnauthorized(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, r := range []struct{ method, path, body string }{
		{http.MethodPost, "/notes", `{"body":"x"}`},
		{http.MethodGet, "/notes", ""},
		{http.MethodGet, "/notes/" + typeid.NoteID(uuid.NewV7()).String(), ""},
		{http.MethodDelete, "/notes/" + typeid.NoteID(uuid.NewV7()).String(), ""},
	} {
		if rec := a.do(uuid.Nil(), r.method, r.path, r.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a tenant: %d", r.method, r.path, rec.Code)
		}
	}
}

func TestInvalidNotes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	secret := uuid.NewV7().String()
	cases := []struct {
		name, body string
		status     int
		field      string
	}{
		{"empty", `{"body":""}`, http.StatusUnprocessableEntity, "body"},
		{"missing", `{}`, http.StatusUnprocessableEntity, "body"},
		{"too long", `{"body":` + quote(strings.Repeat("é", example.MaxBody+1)) + `}`, http.StatusUnprocessableEntity, "body"},
		{"unknown field", `{"body":"x","tenant_id":"` + secret + `"}`, http.StatusUnprocessableEntity, "tenant_id"},
		{"not JSON", `{"body":`, http.StatusBadRequest, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rec := a.do(tenant, http.MethodPost, "/notes", c.body)
			var e struct {
				Message string              `json:"message"`
				Errors  map[string][]string `json:"errors"`
			}
			decode(t, rec, &e)
			if rec.Code != c.status || e.Message == "" || (c.field != "" && len(e.Errors[c.field]) == 0) {
				t.Errorf("%d %s, want %d naming %q", rec.Code, rec.Body, c.status, c.field)
			}
			// What the caller sent is never echoed back.
			if strings.Contains(rec.Body.String(), secret) || strings.Contains(rec.Body.String(), "éé") {
				t.Errorf("echoed the input: %s", rec.Body)
			}
		})
	}
	// At the limit is fine: it's characters, not bytes.
	a.create(tenant, strings.Repeat("é", example.MaxBody))
	// An ID that isn't a note's is refused, never matched against nothing: not an ID, or a workspace's.
	if rec := a.do(tenant, http.MethodGet, "/notes/"+typeid.WorkspaceID(tenant).String(), ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("GET /notes/<a workspace ID>: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodGet, "/notes/not-an-id", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("GET /notes/not-an-id: %d", rec.Code)
	}
}

// Underneath the routes, Postgres itself keeps tenants apart: as the app role, a query outside database.InTenant
// errors, rather than quietly seeing no rows, and can write nothing; with a tenant it sees only that tenant's. This is
// what holds even when code forgets.
func TestRowLevelSecurityFailsClosed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	note := a.create(owner, "secret")

	// On a connection that never had a tenant, and on one a past transaction set one on, which SET LOCAL leaves ''.
	fresh, err := pgx.Connect(t.Context(), databasetest.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Close(context.Background()) }()
	used, err := a.pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer used.Release()
	if err := database.InTenant(access.AsSystem(t.Context()), used, owner, func(pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var n int
	for name, conn := range map[string]interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}{"a fresh connection": fresh, "a used connection": used} {
		if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM example.notes`).Scan(&n); err == nil {
			t.Errorf("%s, without a tenant: saw %d notes, want an error", name, n)
		}
	}
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO example.notes (body) VALUES ('x')`); err == nil {
		t.Error("inserted a note without a tenant")
	}
	err = database.InTenant(access.AsSystem(t.Context()), a.pool, other, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM example.notes WHERE id = $1`, note.ID.UUID()).Scan(&n)
	})
	if err != nil || n != 0 {
		t.Errorf("another tenant saw the note: %d (%v)", n, err)
	}
	// Writing a row into another tenant is refused, not quietly moved.
	err = database.InTenant(access.AsSystem(t.Context()), a.pool, other, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO example.notes (tenant_id, body) VALUES ($1, 'x')`, owner)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("writing into another tenant: %v, want a row-level security violation", err)
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%d %q: %v", rec.Code, rec.Body, err)
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
