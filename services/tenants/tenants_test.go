package tenants_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants"
)

// sessions stands in for identity: a token is its user's ID. It stands in for apps too: hba_<user>_<workspace> is an
// app's OAuth access token acting as the user, granted that one workspace.
type sessions struct{}

func (sessions) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if id, err := uuid.Parse(token); err == nil {
		return auth.Principal{User: id, Kind: credential.Session}, nil
	}
	if user, workspace, ok := strings.Cut(strings.TrimPrefix(token, "hba_"), "_"); ok {
		return auth.Principal{User: uuid.MustParse(user), Kind: credential.OAuthAccessToken,
			Scopes: []string{scope.WorkspacesRead}, Resource: auth.ResourceAPI,
			Workspaces: []uuid.UUID{uuid.MustParse(workspace)}}, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

type api struct {
	t    *testing.T
	h    http.Handler
	svc  *tenants.Service
	db   database.Beginner
	pool *pgxpool.Pool
}

func newAPI(t *testing.T) *api {
	t.Helper()
	// Its components (job queue, outbox, import ledger, event log), its own tables, and the workspace events it writes.
	sources := append(tenants.New(nil).Components(),
		migrate.Source{Schema: tenants.Name, FS: tenants.New(nil).Migrations()}, securitylog.Source())
	pool := databasetest.Open(t, sources...)
	svc := tenants.New(pool)
	log := slog.New(slog.DiscardHandler)
	h := server.New(log, config.Config{Env: config.EnvTest}, server.Edge{Credentials: sessions{}, Workspaces: svc}, svc)
	return &api{t: t, h: h, svc: svc, db: pool, pool: pool}
}

// do sends a request as user, or signed out when user is the nil UUID.
func (a *api) do(user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if user != uuid.Nil() {
		req.Header.Set("Authorization", "Bearer "+user.String())
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

// slug is a slug no other test run uses: the test database is shared.
func slug(prefix string) string {
	return prefix + "-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")
}

func (a *api) create(user uuid.UUID, name, slug string) tenants.Workspace {
	a.t.Helper()
	rec := a.do(user, http.MethodPost, "/workspaces", `{"name":"`+name+`","slug":"`+slug+`"}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("create %s: %d %s", slug, rec.Code, rec.Body)
	}
	var w tenants.Workspace
	decode(a.t, rec, &w)
	if rec.Header().Get("Location") != "/workspaces/"+w.ID.String() || w.Role != auth.RoleOwner || w.Slug != slug {
		a.t.Fatalf("create %s: %v %+v", slug, rec.Header(), w)
	}
	return w
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
}

// Two people, a workspace each: each sees their own, never the other's, through the API and in the database.
func TestWorkspacesAreTheirMembersAlone(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	alice, bob := uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	globex := a.create(bob, "Globex", slug("globex"))

	for _, tc := range []struct {
		user        uuid.UUID
		mine, other tenants.Workspace
	}{{alice, acme, globex}, {bob, globex, acme}} {
		rec := a.do(tc.user, http.MethodGet, "/workspaces", "")
		var list []tenants.Workspace
		decode(t, rec, &list)
		if len(list) != 1 || list[0].ID != tc.mine.ID {
			t.Errorf("%s's workspaces: %+v, want only %s", tc.user, list, tc.mine.Slug)
		}
		rec = a.do(tc.user, http.MethodGet, "/workspaces/"+tc.mine.ID.String(), "")
		var got tenants.Workspace
		decode(t, rec, &got)
		if rec.Code != http.StatusOK || got != tc.mine {
			t.Errorf("their own: %d %+v, want %+v", rec.Code, got, tc.mine)
		}
		// Another's and none at all: the one 404.
		for _, id := range []string{tc.other.ID.String(), typeid.WorkspaceID(uuid.NewV7()).String()} {
			rec = a.do(tc.user, http.MethodGet, "/workspaces/"+id, "")
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "There's no such workspace.") {
				t.Errorf("/workspaces/%s: %d %s, want 404", id, rec.Code, rec.Body)
			}
		}
		// What isn't a workspace's ID, their own slug, its bare UUID or another type's ID, is refused before
		// anything is looked up: 422, naming the parameter.
		for _, id := range []string{tc.mine.Slug, tc.mine.ID.UUID().String(),
			typeid.UserID(tc.mine.ID.UUID()).String()} {
			rec = a.do(tc.user, http.MethodGet, "/workspaces/"+id, "")
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"workspaceId"`) {
				t.Errorf("/workspaces/%s: %d %s, want 422", id, rec.Code, rec.Body)
			}
		}
		if _, err := a.svc.Membership(t.Context(), tc.user, tc.other.ID.UUID()); !errors.Is(err, auth.ErrNoWorkspace) {
			t.Errorf("membership of the other's: %v, want ErrNoWorkspace", err)
		}
	}

	// Postgres itself: as alice, the tables hold her workspace and membership alone; with no one set, a query errors,
	// rather than quietly seeing nothing.
	var workspaces, memberships int
	err := database.AsUser(t.Context(), a.db, alice, func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.workspaces`).Scan(&workspaces); err != nil {
			return err
		}
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.memberships`).Scan(&memberships)
	})
	if err != nil || workspaces != 1 || memberships != 1 {
		t.Errorf("as alice: %d workspaces, %d memberships (%v), want 1 and 1", workspaces, memberships, err)
	}
	for _, table := range []string{"tenants.workspaces", "tenants.memberships"} {
		var n int
		err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM `+table).Scan(&n)
		})
		if err == nil {
			t.Errorf("%s as no one: saw %d, want an error", table, n)
		}
	}
}

// Someone in two workspaces lists both, by name, to switch between.
func TestSeveralWorkspaces(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	carol := uuid.NewV7()
	b := a.create(carol, "Beta", slug("beta"))
	z := a.create(carol, "alpha", slug("alpha"))
	var list []tenants.Workspace
	decode(t, a.do(carol, http.MethodGet, "/workspaces", ""), &list)
	if len(list) != 2 || list[0].ID != z.ID || list[1].ID != b.ID {
		t.Errorf("carol's workspaces: %+v, want alpha then Beta", list)
	}
	m, err := a.svc.Membership(t.Context(), carol, b.ID.UUID())
	if err != nil || m.Workspace != b.ID.UUID() || m.Role != auth.RoleOwner {
		t.Errorf("membership: %+v, %v", m, err)
	}
}

// An app's token lists only the workspaces its grant reaches, among those its person belongs to: carol is in two, and
// her token granted one lists that one.
func TestAppsListTheWorkspacesTheyReach(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	carol := uuid.NewV7()
	b := a.create(carol, "Beta", slug("beta"))
	a.create(carol, "Alpha", slug("alpha"))
	req := httptest.NewRequest(http.MethodGet, "/workspaces", nil)
	req.Header.Set("Authorization", "Bearer hba_"+carol.String()+"_"+b.ID.UUID().String())
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	var list []tenants.Workspace
	decode(t, rec, &list)
	if rec.Code != http.StatusOK || len(list) != 1 || list[0].ID != b.ID {
		t.Errorf("by her app's token: %d %+v, want Beta alone", rec.Code, list)
	}
}

// A workspace is found by its slug among the caller's own alone: someone else's is never listed, whether or not it
// exists, and the filter's cursor is the filter's.
func TestWorkspacesBySlug(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ivy, jon := uuid.NewV7(), uuid.NewV7()
	acme, umbrella := a.create(ivy, "Acme", slug("acme")), a.create(ivy, "Umbrella", slug("umbrella"))
	globex := a.create(jon, "Globex", slug("globex"))

	for _, tc := range []struct {
		user  uuid.UUID
		query string
		want  []tenants.Workspace
	}{
		{ivy, acme.Slug, []tenants.Workspace{acme}},
		{ivy, umbrella.Slug + "," + acme.Slug, []tenants.Workspace{acme, umbrella}},
		{ivy, globex.Slug, nil},
		{ivy, acme.Slug + "," + globex.Slug, []tenants.Workspace{acme}},
		{ivy, slug("initech"), nil},
		{jon, globex.Slug, []tenants.Workspace{globex}},
		{jon, acme.Slug, nil},
	} {
		rec := a.do(tc.user, http.MethodGet, "/workspaces?slug="+tc.query, "")
		var list []tenants.Workspace
		decode(t, rec, &list)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) == "null" || len(list) != len(tc.want) {
			t.Errorf("%s's ?slug=%s: %d %s, want %d", tc.user, tc.query, rec.Code, rec.Body, len(tc.want))
			continue
		}
		for i, w := range tc.want {
			if list[i].ID != w.ID {
				t.Errorf("%s's ?slug=%s: %+v, want %+v", tc.user, tc.query, list, tc.want)
			}
		}
	}

	// A page of the filtered list links to the next with the filter kept, and its cursor is no good without it.
	rec := a.do(ivy, http.MethodGet, "/workspaces?limit=1&slug="+acme.Slug+","+umbrella.Slug, "")
	link := rec.Header().Get("Link")
	if !strings.Contains(link, "slug=") {
		t.Fatalf("the filtered list's Link %q keeps no filter", link)
	}
	next, _ := strings.CutPrefix(link, "<")
	next, _, _ = strings.Cut(next, ">")
	var page []tenants.Workspace
	decode(t, a.do(ivy, http.MethodGet, next, ""), &page)
	if len(page) != 1 || page[0].ID != umbrella.ID {
		t.Errorf("the next page: %+v, want %s", page, umbrella.Slug)
	}
	u, _ := url.Parse(next)
	q := u.Query()
	q.Del("slug")
	if rec := a.do(ivy, http.MethodGet, "/workspaces?"+q.Encode(), ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("its cursor without the filter: %d, want 422", rec.Code)
	}
}

// Creating a workspace retried with its Idempotency-Key gets the first answer again, and makes one workspace; the
// same key from someone else is theirs alone.
func TestRetriedCreateIsReplayed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	gina, hal := uuid.NewV7(), uuid.NewV7()
	key := uuid.NewV4().String()
	send := func(user uuid.UUID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/workspaces", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+user.String())
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		return rec
	}
	body := `{"name":"Retried","slug":"` + slug("retried") + `"}`
	first, retry := send(gina, body), send(gina, body)
	if first.Code != http.StatusCreated || retry.Code != http.StatusCreated ||
		retry.Body.String() != first.Body.String() || retry.Header().Get("Location") != first.Header().Get("Location") ||
		retry.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("retry: %d %v %s, want the first answer replayed", retry.Code, retry.Header(), retry.Body)
	}
	if rec := send(gina, `{"name":"Other","slug":"`+slug("other")+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("the same key, another body: %d, want 400", rec.Code)
	}
	if rec := send(hal, `{"name":"Hal's","slug":"`+slug("hals")+`"}`); rec.Code != http.StatusCreated {
		t.Errorf("someone else's same key: %d %s, want 201", rec.Code, rec.Body)
	}
	var list []tenants.Workspace
	decode(t, a.do(gina, http.MethodGet, "/workspaces", ""), &list)
	if len(list) != 1 {
		t.Errorf("gina has %d workspaces, want 1", len(list))
	}
}

// Someone's workspaces come a page at a time, by name: following Link walks each once, someone else's never among
// them, and the last page has no Link.
func TestWorkspacesArePaged(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	erin, frank := uuid.NewV7(), uuid.NewV7()
	for _, name := range []string{"Delta", "alpha", "Charlie", "bravo", "Echo"} {
		a.create(erin, name, slug(strings.ToLower(name)))
	}
	a.create(frank, "Aardvark", slug("aardvark"))

	var seen []string
	path := "/workspaces?limit=2"
	for pages := 0; path != ""; pages++ {
		if pages > 3 {
			t.Fatalf("still paging after %d pages", pages)
		}
		rec := a.do(erin, http.MethodGet, path, "")
		var page []tenants.Workspace
		decode(t, rec, &page)
		if rec.Code != http.StatusOK || len(page) > 2 {
			t.Fatalf("GET %s: %d, %d workspaces", path, rec.Code, len(page))
		}
		for _, w := range page {
			seen = append(seen, w.Name)
		}
		path = ""
		if link := rec.Header().Get("Link"); link != "" {
			next, _ := strings.CutPrefix(link, "<")
			path, _, _ = strings.Cut(next, ">")
		}
	}
	if got := strings.Join(seen, ","); got != "alpha,bravo,Charlie,Delta,Echo" {
		t.Errorf("walked %s, want alpha,bravo,Charlie,Delta,Echo", got)
	}
	if rec := a.do(erin, http.MethodGet, "/workspaces?limit=101", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("limit=101: %d, want 422", rec.Code)
	}
}

// The platform's hosts are never a workspace's slug, so a workspace's subdomain, once slugs are subdomains too, can
// never be one of them: each is refused as a taken slug is.
func TestHostNamesAreReserved(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	dave := uuid.NewV7()
	for _, name := range []string{"api", "app", "docs", "mcp", "www", "cdn", "status", "staging", "mail", "mta-sts"} {
		rec := a.do(dave, http.MethodPost, "/workspaces", `{"name":"X","slug":"`+name+`"}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "is taken: choose another") {
			t.Errorf("%s: %d %s, want 422, taken", name, rec.Code, rec.Body)
		}
	}
}

func TestCreateWorkspaceRefuses(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	dave := uuid.NewV7()
	taken := slug("taken")
	a.create(dave, "Taken", taken)
	for name, tc := range map[string]struct {
		user         uuid.UUID
		body         string
		status       int
		field, error string
	}{
		"signed out":        {uuid.Nil(), `{"name":"X","slug":"` + slug("x") + `"}`, 401, "", "Sign in to continue."},
		"a taken slug":      {dave, `{"name":"X","slug":"` + taken + `"}`, 422, "slug", "The slug is taken: choose another."},
		"reserved":          {dave, `{"name":"X","slug":"api"}`, 422, "slug", "The slug is taken: choose another."},
		"a page of www":     {dave, `{"name":"X","slug":"terms"}`, 422, "slug", "The slug is taken: choose another."},
		"a page of the app": {dave, `{"name":"X","slug":"workspaces"}`, 422, "slug", "The slug is taken: choose another."},
		"a double dash":     {dave, `{"name":"X","slug":"a--b"}`, 422, "slug", "The slug is taken: choose another."},
		"capitals":          {dave, `{"name":"X","slug":"Acme"}`, 422, "slug", ""},
		"too short":         {dave, `{"name":"X","slug":"ab"}`, 422, "slug", "The slug must be at least 3 characters."},
		"no name":           {dave, `{"slug":"` + slug("y") + `"}`, 422, "name", "The name is required."},
	} {
		rec := a.do(tc.user, http.MethodPost, "/workspaces", tc.body)
		if rec.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.status)
			continue
		}
		var body struct {
			Message string              `json:"message"`
			Errors  map[string][]string `json:"errors"`
		}
		decode(t, rec, &body)
		switch {
		case tc.field == "" && body.Message != tc.error:
			t.Errorf("%s: %q, want %q", name, body.Message, tc.error)
		case tc.field != "" && len(body.Errors[tc.field]) == 0:
			t.Errorf("%s: %+v, want an error on %s", name, body, tc.field)
		case tc.field != "" && tc.error != "" && body.Errors[tc.field][0] != tc.error:
			t.Errorf("%s: %q, want %q", name, body.Errors[tc.field][0], tc.error)
		}
	}
}
