package example_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
)

// The notes' list is the reference every object's list follows (internal/filter, docs/engineering/filters.md#proof):
// these tests go through the edge, as the API serves it, each with two workspaces holding the same notes.

// custom are the workspace's fields on notes in these tests: every one filterable, two restricted, one of them kept
// for owners.
var custom = []fields.Field{
	{Key: "code", Label: "Code", Type: fields.Text, Filterable: true},
	{Key: "summary", Label: "Summary", Type: fields.Text, Filterable: true,
		Settings: fields.Settings{MaxLength: 1000}},
	{Key: "priority", Label: "Priority", Type: fields.Number, Filterable: true},
	{Key: "due", Label: "Due", Type: fields.Date, Filterable: true},
	{Key: "stage", Label: "Stage", Type: fields.Select, Filterable: true, Settings: fields.Settings{
		Options: []fields.Option{{Key: "later", Label: "Later"}, {Key: "now", Label: "Now"}, {Key: "done", Label: "Done"}}}},
	{Key: "owner", Label: "Owner", Type: fields.Member, Filterable: true},
	{Key: "secret", Label: "Secret", Type: fields.Text, Filterable: true, Restricted: true},
	{Key: "pay", Label: "Pay", Type: fields.Number, Filterable: true, Restricted: true, OwnersOnly: true},
	{Key: "notes", Label: "Notes", Type: fields.LongText},
	// A reference to another note, within the service, and to another service's object (related_test.go).
	{Key: "parent", Label: "Parent", Type: fields.Reference, Filterable: true,
		Settings: fields.Settings{Targets: []string{exampleclient.Note.Key}}},
	{Key: "item", Label: "Item", Type: fields.Reference, Filterable: true,
		Settings: fields.Settings{Targets: []string{item.Key}}},
}

// definitions answers as the objects service would: the note with the workspace's fields, and the other service's
// object a note's filter reaches (related_test.go).
type definitions struct{}

func (definitions) Schema(_ context.Context, _ uuid.UUID, object string) (objectsclient.Schema, error) {
	prefixes := map[string]string{exampleclient.Note.Key: exampleclient.Note.Prefix, item.Key: item.Prefix}
	switch object {
	case exampleclient.Note.Key:
		obj := exampleclient.Note
		obj.Custom = custom
		return objectsclient.Schema{Object: obj, Prefixes: prefixes}, nil
	case item.Key:
		return objectsclient.Schema{Object: item, Prefixes: prefixes}, nil
	}
	return objectsclient.Schema{}, objectsclient.ErrNoObject
}

// everyone is in the workspace: what a member field's value points at.
type everyone struct{}

func (everyone) MissingRecords(context.Context, []fields.Ref) ([]fields.Ref, error) { return nil, nil }
func (everyone) MissingMembers(context.Context, []uuid.UUID) ([]uuid.UUID, error)   { return nil, nil }
func (everyone) MissingTeams(context.Context, []uuid.UUID) ([]uuid.UUID, error)     { return nil, nil }

// lists is the service through the edge, with a member in each of two workspaces, and an owner (carol) and an admin
// (dave) of the first, and erin, whose role is the workspace's own: she may read notes' secret, never change it.
type lists struct {
	t           *testing.T
	h           *server.Handler
	pool        *pgxpool.Pool
	alice, bob  uuid.UUID
	carol, dave uuid.UUID
	erin        uuid.UUID
	acme, glob  uuid.UUID
}

func newLists(t *testing.T) *lists {
	t.Helper()
	svc := example.New(nil)
	pool := databasetest.Open(t, sources(svc)...)
	l := &lists{t: t, pool: pool, alice: uuid.NewV7(), bob: uuid.NewV7(), carol: uuid.NewV7(), dave: uuid.NewV7(),
		erin: uuid.NewV7(),
		acme: databasetest.NewTenant(), glob: databasetest.NewTenant()}
	edge := staffed{members{l.alice: l.acme, l.bob: l.glob, l.carol: l.acme, l.dave: l.acme, l.erin: l.acme},
		map[uuid.UUID]auth.Role{l.carol: auth.RoleOwner, l.dave: auth.RoleAdmin},
		map[uuid.UUID]map[string]string{l.erin: {exampleclient.ReadNotes: "all", exampleclient.EditNotes: "all",
			"example.note.secret:read": "all"}}}
	l.h = server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: edge, Workspaces: edge}, example.New(pool).WithObjects(definitions{}, everyone{}))
	return l
}

// send sends a request as user: path is within their workspace, unless it's whole already (a Link's, a Location's).
func (l *lists) send(user uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	l.t.Helper()
	ws := l.acme
	if user == l.bob {
		ws = l.glob
	}
	if !strings.HasPrefix(path, "/workspaces/") {
		path = workspace(ws) + path
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+user.String())
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, req)
	return rec
}

// create makes a note as user, with custom values (JSON members, or "").
func (l *lists) create(user uuid.UUID, body, values string) example.Note {
	l.t.Helper()
	rec := l.send(user, http.MethodPost, "/notes", `{"body": `+quote(body)+`, "custom_fields": {`+values+`}}`)
	if rec.Code != http.StatusCreated {
		l.t.Fatalf("creating %q: %d %s", body, rec.Code, rec.Body)
	}
	var n example.Note
	decode(l.t, rec, &n)
	return n
}

// seed makes the same notes in both workspaces.
func (l *lists) seed() {
	l.t.Helper()
	for i := range 12 {
		values := []string{`"code": "N-` + strconv.Itoa(i) + `"`}
		if i%3 != 0 {
			values = append(values, `"priority": `+strconv.Itoa(i%4))
		}
		if i%4 != 0 {
			values = append(values, `"due": "2027-01-`+fmt.Sprintf("%02d", 1+i%5)+`"`)
		}
		values = append(values, `"stage": "`+[]string{"done", "now", "later"}[i%3]+`"`)
		for _, user := range []uuid.UUID{l.alice, l.bob} {
			owner := `, "owner": "` + typeid.UserID(user).String() + `"`
			l.create(user, "note "+strconv.Itoa(i), strings.Join(values, ", ")+owner)
		}
	}
}

// walk follows a list's pages from the first, by GET, QUERY or the override: each page's notes' bodies, and its
// answers.
func (l *lists) walk(user uuid.UUID, method, path, body string, between func(page int)) ([]string,
	[]*httptest.ResponseRecorder) {
	l.t.Helper()
	var seen []string
	var answers []*httptest.ResponseRecorder
	var headers []string
	if method == http.MethodPost {
		headers = []string{"X-HTTP-Method-Override", "QUERY"}
	}
	for page := 0; path != ""; page++ {
		if page > 40 {
			l.t.Fatalf("still paging %s after 40 pages", path)
		}
		rec := l.send(user, method, path, body, headers...)
		if rec.Code != http.StatusOK {
			l.t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
		}
		answers = append(answers, rec)
		var notes []example.Note
		decode(l.t, rec, &notes)
		for _, n := range notes {
			seen = append(seen, n.Body)
		}
		if between != nil {
			between(page)
		}
		path, method, body, headers = next(rec), http.MethodGet, "", nil
	}
	return seen, answers
}

// next is the page a Link names, or "".
func next(rec *httptest.ResponseRecorder) string {
	link := rec.Header().Get("Link")
	if link == "" {
		return ""
	}
	u, _, _ := strings.Cut(strings.TrimPrefix(link, "<"), ">")
	return u
}

// The three doors are one list: the query string's shorthand by GET, the filter language by QUERY, and the same body
// by POST with the override, walked a page at a time, give the same notes in the same order, never the other
// workspace's.
func TestDoorsAgree(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.seed()
	for _, tc := range []struct{ get, query string }{
		{"?limit=4", `{}`},
		{"?limit=3&priority=1,2&sort=-priority", `{"filter": {"field": "priority", "op": "in", "value": [1, 2]},
			"sort": "-priority"}`},
		{"?limit=2&priority_gte=1&due_before=2027-01-04&sort=due,-priority",
			`{"filter": {"and": [{"field": "priority", "op": "gte", "value": 1},
				{"field": "due", "op": "lt", "value": "2027-01-04"}]}, "sort": "due,-priority"}`},
		{"?limit=5&stage=now&sort=code", `{"filter": {"field": "stage", "op": "eq", "value": "now"}, "sort": "code"}`},
		{"?limit=5&created_after=2000-01-01T00:00:00Z&sort=stage,-updated_at",
			`{"filter": {"field": "created_at", "op": "gt", "value": "2000-01-01T00:00:00Z"},
				"sort": "stage,-updated_at"}`},
		{"?limit=4&owner=" + typeid.UserID(l.alice).String(),
			`{"filter": {"field": "owner", "op": "eq", "value": "` + typeid.UserID(l.alice).String() + `"}}`},
	} {
		get, _ := l.walk(l.alice, http.MethodGet, "/notes"+tc.get, "", nil)
		limit, _, _ := strings.Cut(strings.TrimPrefix(tc.get, "?limit="), "&")
		query, _ := l.walk(l.alice, httpapiQuery, "/notes?limit="+limit, tc.query, nil)
		override, _ := l.walk(l.alice, http.MethodPost, "/notes?limit="+limit, tc.query, nil)
		if len(get) == 0 || !slices.Equal(get, query) || !slices.Equal(get, override) {
			t.Errorf("GET %s: %v\nQUERY: %v\nPOST: %v", tc.get, get, query, override)
		}
		theirs, _ := l.walk(l.bob, httpapiQuery, "/notes?limit="+limit, tc.query, nil)
		if strings.Contains(tc.get, "owner=") {
			if len(theirs) != 0 {
				t.Errorf("another workspace's member matched in bob's: %v", theirs)
			}
		} else if !slices.Equal(theirs, get) {
			t.Errorf("bob's workspace holds the same notes: %v, want %v", theirs, get)
		}
	}
}

const httpapiQuery = "QUERY"

// Paging walks every sort to the end, empty values included, while notes are added and deleted between pages: every
// note there throughout is seen once, in the order the whole list has, and nothing twice.
func TestPagingWalksEverySort(t *testing.T) {
	t.Parallel()
	for _, sort := range []string{"", "-created_at", "created_at", "priority", "-priority", "due,-priority",
		"-due,priority", "stage", "-stage,code", "code", "-updated_at", "id", "-id", "priority,-id"} {
		t.Run(sort, func(t *testing.T) {
			t.Parallel()
			l := newLists(t)
			l.seed()
			path := "/notes?limit=3"
			if sort != "" {
				path += "&sort=" + sort
			}
			var whole []string
			_, answers := l.walk(l.alice, http.MethodGet, strings.Replace(path, "limit=3", "limit=100", 1), "", nil)
			var all []example.Note
			decode(t, answers[0], &all)
			for _, n := range all {
				whole = append(whole, n.Body)
			}
			added, removed := map[string]bool{}, map[string]bool{}
			seen, _ := l.walk(l.alice, http.MethodGet, path, "", func(page int) {
				body := "added " + sort + " " + strconv.Itoa(page)
				l.create(l.alice, body, `"priority": `+strconv.Itoa(page%5)+`, "code": "A-`+strconv.Itoa(page)+`"`)
				added[body] = true
				// Delete one not yet seen, and one already seen, by whatever's in the list now.
				var now []example.Note
				decode(t, l.send(l.alice, http.MethodGet, "/notes?limit=100", ""), &now)
				for _, n := range now {
					if !added[n.Body] && !removed[n.Body] && strings.HasSuffix(n.Body, strconv.Itoa(page+2)) {
						l.send(l.alice, http.MethodDelete, "/notes/"+n.ID.String(), "")
						removed[n.Body] = true
						break
					}
				}
			})
			counts := map[string]int{}
			var survivors []string
			for _, b := range seen {
				counts[b]++
				if counts[b] > 1 {
					t.Errorf("%s twice", b)
				}
				if !added[b] && !removed[b] {
					survivors = append(survivors, b)
				}
			}
			var want []string
			for _, b := range whole {
				if !removed[b] {
					want = append(want, b)
				}
			}
			if !slices.Equal(survivors, want) {
				t.Errorf("walked %v\nwant   %v", survivors, want)
			}
			if len(removed) == 0 || len(added) < 3 || len(want) < 5 {
				t.Errorf("walked %d pages, removing %d and adding %d: too few to show anything", len(added),
					len(removed), len(added))
			}
		})
	}
}

// A cursor belongs to the result set that gave it: with another filter, sort, time_zone or as_of, or on another
// list, it's 422, never the wrong rows.
func TestCursorIsTheQuerys(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.seed()
	first := l.send(l.alice, http.MethodGet, "/notes?limit=2&priority_gte=1&sort=-priority", "")
	link := next(first)
	if first.Code != http.StatusOK || link == "" {
		t.Fatalf("first page: %d %s %q", first.Code, first.Body, link)
	}
	cursor := link[strings.Index(link, "cursor=")+len("cursor="):]
	cursor, _, _ = strings.Cut(cursor, "&")
	if rec := l.send(l.alice, http.MethodGet, link, ""); rec.Code != http.StatusOK {
		t.Errorf("the next page: %d %s", rec.Code, rec.Body)
	}
	for _, other := range []string{"priority_gte=2&sort=-priority", "priority_gte=1&sort=priority",
		"priority_gte=1&sort=-priority&time_zone=America/Chicago", "priority_gte=1&sort=-priority&as_of=2027-01-01",
		"sort=-priority"} {
		rec := l.send(l.alice, http.MethodGet, "/notes?limit=2&cursor="+cursor+"&"+other, "")
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "cursor") {
			t.Errorf("the cursor with %s: %d %s, want 422 naming it", other, rec.Code, rec.Body)
		}
	}
	// By QUERY, the same filter's cursor is good; another's isn't.
	body := `{"filter": {"field": "priority", "op": "gte", "value": 1}, "sort": "-priority"}`
	q := l.send(l.alice, httpapiQuery, "/notes?limit=2", body)
	qCursor := next(q)[strings.Index(next(q), "cursor=")+len("cursor="):]
	qCursor, _, _ = strings.Cut(qCursor, "&")
	if rec := l.send(l.alice, httpapiQuery, "/notes?limit=2&cursor="+qCursor, body); rec.Code != http.StatusOK {
		t.Errorf("QUERY with its own cursor: %d %s", rec.Code, rec.Body)
	}
	if rec := l.send(l.alice, httpapiQuery, "/notes?limit=2&cursor="+qCursor,
		`{"filter": {"field": "priority", "op": "gte", "value": 2}, "sort": "-priority"}`); rec.Code != 422 {
		t.Errorf("QUERY with another filter's cursor: %d %s", rec.Code, rec.Body)
	}
}

// A QUERY is kept as a stored query: its Location runs it again by GET, Link's next page points there, it's never
// kept by a cache, and the same query, written any way, is the same URL. Another workspace's is 404, and one unused
// for 24 hours is gone.
func TestStoredQueries(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.seed()
	body := `{"filter": {"and": [{"field": "priority", "op": "gte", "value": 1}]}, "sort": "-priority,code"}`
	rec := l.send(l.alice, httpapiQuery, "/notes?limit=3&count=true", body)
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusOK || !strings.HasPrefix(loc, workspace(l.acme)+"/notes?query_id=query_") ||
		rec.Header().Get("Cache-Control") != "private, no-store" || rec.Header().Get("Accept-Query") != "application/json" ||
		!strings.HasPrefix(next(rec), workspace(l.acme)+"/notes?") || !strings.Contains(next(rec), "query_id=query_") || rec.Header().Get("Total-Count") != "6" {
		t.Fatalf("QUERY: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	// The same query, in another order and spacing, is the same stored query; by the override too.
	again := l.send(l.alice, http.MethodPost, "/notes",
		` { "sort":"-priority,code" ,"filter":{"and":[{"value":1,"op":"gte","field":"priority"}]}}`,
		"X-HTTP-Method-Override", "query")
	if again.Code != http.StatusOK || again.Header().Get("Location") != loc ||
		again.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("the override, the same query: %d %v %s", again.Code, again.Header(), again.Body)
	}
	byQuery, _ := l.walk(l.alice, httpapiQuery, "/notes?limit=3", body, nil)
	byURL, answers := l.walk(l.alice, http.MethodGet, loc+"&limit=3", "", nil)
	if !slices.Equal(byQuery, byURL) || len(byURL) != 6 || answers[0].Header().Get("Accept-Query") != "application/json" {
		t.Errorf("the stored query: %v, want %v", byURL, byQuery)
	}
	// Not bob's: his own workspace's path to it, or hers, is 404.
	id := loc[strings.LastIndex(loc, "=")+1:]
	for _, path := range []string{"/notes?query_id=" + id, loc} {
		if rec := l.send(l.bob, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("bob's GET %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	// Gone after 24 hours unused.
	err := database.InTenant(access.AsSystem(t.Context()), l.pool, l.acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE example.stored_queries SET used_at = now() - interval '25 hours'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec := l.send(l.alice, http.MethodGet, loc, ""); rec.Code != http.StatusNotFound {
		t.Errorf("an expired stored query: %d %s", rec.Code, rec.Body)
	}
	// Another prefix's ID is 422, as every ID is.
	if rec := l.send(l.alice, http.MethodGet, "/notes?query_id="+typeid.NoteID(uuid.NewV7()).String(), ""); rec.Code != 422 {
		t.Errorf("a note's ID for a query's: %d", rec.Code)
	}
	// A stored query carries its own filter and sort: with another, it's 422.
	for _, extra := range []string{"&priority=1", "&sort=code", "&time_zone=UTC"} {
		if rec := l.send(l.alice, http.MethodGet, loc+extra, ""); rec.Code != 422 {
			t.Errorf("a stored query with %s: %d %s", extra, rec.Code, rec.Body)
		}
	}
}

// Only a POST may be overridden, and only into a QUERY: any other is 400, before anything runs.
func TestOnlyQueryOverrides(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	note := l.create(l.alice, "keep me", "")
	for _, tc := range []struct{ method, path, override string }{
		{http.MethodPost, "/notes/" + note.ID.String(), "DELETE"},
		{http.MethodPost, "/notes", "GET"},
		{http.MethodGet, "/notes", "QUERY"},
		{http.MethodPut, "/notes", "QUERY"},
	} {
		if rec := l.send(l.alice, tc.method, tc.path, `{}`, "X-HTTP-Method-Override", tc.override); rec.Code != 400 {
			t.Errorf("%s %s overridden to %s: %d %s", tc.method, tc.path, tc.override, rec.Code, rec.Body)
		}
	}
	if rec := l.send(l.alice, http.MethodGet, "/notes/"+note.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the note after the overrides: %d", rec.Code)
	}
	// QUERY is one of the path's methods: Allow says so where another isn't.
	if rec := l.send(l.alice, http.MethodPut, "/notes", `{}`); rec.Code != http.StatusMethodNotAllowed ||
		!strings.Contains(rec.Header().Get("Allow"), "QUERY") {
		t.Errorf("PUT /notes: %d Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

// Each limit is 422 just past it, and fine at it.
func TestListLimits(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.create(l.alice, "one", `"code": "x"`)
	cond := `{"field": "code", "op": "eq", "value": "x"}`
	conds := func(n int) string { return `{"filter": {"or": [` + strings.Repeat(cond+",", n-1) + cond + `]}}` }
	nest := func(n int) string {
		return `{"filter": ` + strings.Repeat(`{"not": `, n) + cond + strings.Repeat(`}`, n) + `}`
	}
	values := func(n int) string {
		return `{"filter": {"field": "code", "op": "in", "value": [` + strings.Repeat(`"x",`, n-1) + `"x"]}}`
	}
	text := func(n int) string {
		return `{"filter": {"field": "code", "op": "contains", "value": "` + strings.Repeat("x", n) + `"}}`
	}
	big := func(n int) string { // a filter of about n bytes
		return `{"filter": {"field": "code", "op": "in", "value": [` +
			strings.Repeat(`"`+strings.Repeat("y", 200)+`",`, n/203) + `"x"]}}`
	}
	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{"50 conditions", conds(50), 200}, {"51 conditions", conds(51), 422},
		{"5 deep", nest(5), 200}, {"6 deep", nest(6), 422},
		{"500 values", values(500), 200}, {"501 values", values(501), 422},
		{"1000 characters", text(1000), 200}, {"1001 characters", text(1001), 422},
		{"64 KB", big(60 << 10), 200}, {"past 64 KB", big(66 << 10), 422},
		{"5 sorts", `{"sort": "code,priority,due,stage,created_at"}`, 200},
		{"6 sorts", `{"sort": "code,priority,due,stage,created_at,updated_at"}`, 422},
	} {
		if rec := l.send(l.alice, httpapiQuery, "/notes", tc.body); rec.Code != tc.status {
			t.Errorf("%s: %d %.300s, want %d", tc.name, rec.Code, rec.Body, tc.status)
		}
	}
	for path, status := range map[string]int{"/notes?limit=100": 200, "/notes?limit=101": 422, "/notes?limit=0": 422} {
		if rec := l.send(l.alice, http.MethodGet, path, ""); rec.Code != status {
			t.Errorf("GET %s: %d, want %d", path, rec.Code, status)
		}
	}
}

// count=true counts what matches, up to 10,000, past which it's 10000+.
func TestCount(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.seed()
	for path, want := range map[string]string{"/notes?count=true": "12", "/notes?count=true&priority=1": "2",
		"/notes": ""} {
		if rec := l.send(l.alice, http.MethodGet, path, ""); rec.Header().Get("Total-Count") != want {
			t.Errorf("GET %s: Total-Count %q, want %q", path, rec.Header().Get("Total-Count"), want)
		}
	}
	err := database.InTenant(access.AsSystem(t.Context()), l.pool, l.glob, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO example.notes (body) SELECT 'bulk' FROM generate_series(1, 10001)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := l.send(l.bob, http.MethodGet, "/notes?count=true&limit=1", "")
	if rec.Header().Get("Total-Count") != "10000+" {
		t.Errorf("past 10,000: Total-Count %q", rec.Header().Get("Total-Count"))
	}
}

// Nothing a caller writes becomes part of the statement: field keys, sorts, values and patterns carrying quotes, %,
// _, backslashes and SQL are refused as fields that aren't, or matched as the text they are.
func TestListInjection(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.create(l.alice, "plain", `"code": "plain"`)
	l.create(l.alice, "percent", `"code": "50% off_now"`)
	l.create(l.alice, "quote", `"code": "it's \\ here"`)
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               []string
	}{
		{http.MethodGet, "/notes?code%27%3B+DROP+TABLE+example.notes%3B+--=x", "", 422, nil},
		{http.MethodGet, "/notes?sort=code%3B+DROP+TABLE+example.notes", "", 422, nil},
		{http.MethodGet, "/notes?sort=%22code%22", "", 422, nil},
		{http.MethodGet, "/notes?code=%27+OR+%271%27%3D%271", "", 200, []string{}},
		{httpapiQuery, "/notes", `{"filter": {"field": "code\"; DROP TABLE example.notes; --", "op": "eq", "value": "x"}}`,
			422, nil},
		{httpapiQuery, "/notes", `{"filter": {"field": "code", "op": "contains", "value": "%"}}`, 200, []string{"percent"}},
		{httpapiQuery, "/notes", `{"filter": {"field": "code", "op": "contains", "value": "f_n"}}`, 200, []string{"percent"}},
		{httpapiQuery, "/notes", `{"filter": {"field": "code", "op": "contains", "value": "_"}}`, 200, []string{"percent"}},
		{httpapiQuery, "/notes", `{"filter": {"field": "code", "op": "contains", "value": "\\"}}`, 200, []string{"quote"}},
		{httpapiQuery, "/notes", `{"filter": {"field": "code", "op": "eq", "value": "') OR TRUE --"}}`, 200, []string{}},
		{httpapiQuery, "/notes", `{"filter": {"field": "code", "op": "starts_with", "value": "it'"}}`, 200,
			[]string{"quote"}},
	} {
		rec := l.send(l.alice, tc.method, tc.path, tc.body)
		if rec.Code != tc.status {
			t.Errorf("%s %s %s: %d %s, want %d", tc.method, tc.path, tc.body, rec.Code, rec.Body, tc.status)
			continue
		}
		if tc.want == nil {
			continue
		}
		var notes []example.Note
		decode(t, rec, &notes)
		got := []string{}
		for _, n := range notes {
			got = append(got, n.Body)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s %s %s: %v, want %v", tc.method, tc.path, tc.body, got, tc.want)
		}
	}
	var n int
	err := database.InTenant(access.AsSystem(t.Context()), l.pool, l.acme, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT count(*) FROM example.notes`).Scan(&n)
	})
	if err != nil || n != 3 {
		t.Errorf("the notes after: %d (%v)", n, err)
	}
}

// What a list can't filter or sort by is 422, each problem keyed by where it is: a field the caller can't read, as if
// it weren't filterable, so its value can't be learned a condition at a time; a type only search filters; a field
// that isn't the object's.
func TestWhatAListRefuses(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	l.create(l.carol, "one", `"secret": "s3cret"`)
	for _, tc := range []struct{ method, path, body, key string }{
		{http.MethodGet, "/notes?secret=s3cret", "", "secret"},
		{http.MethodGet, "/notes?sort=secret", "", "sort"},
		{http.MethodGet, "/notes?sort=notes", "", "sort"},
		{http.MethodGet, "/notes?sort=body", "", "sort"},
		{http.MethodGet, "/notes?nope=1", "", "nope"},
		{http.MethodGet, "/notes?time_zone=Mars/Olympus", "", "time_zone"},
		{httpapiQuery, "/notes", `{"filter": {"and": [{"field": "code", "op": "eq", "value": "x"},
			{"field": "secret", "op": "eq", "value": "s3cret"}]}}`, "filter/and/1/field"},
		{httpapiQuery, "/notes", `{"filter": {"field": "notes", "op": "contains", "value": "x"}}`, "filter/field"},
		{httpapiQuery, "/notes", `{"filter": {"field": "priority", "op": "eq", "value": "high"}}`, "filter/value"},
		{httpapiQuery, "/notes", `{"sort": "secret"}`, "sort"},
		{httpapiQuery, "/notes", `{"as_of": "2027-02-30"}`, "as_of"},
	} {
		rec := l.send(l.alice, tc.method, tc.path, tc.body)
		var e struct {
			Errors map[string][]string `json:"errors"`
		}
		decode(t, rec, &e)
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors[tc.key]) == 0 {
			t.Errorf("%s %s %s: %d %s, want 422 at %s", tc.method, tc.path, tc.body, rec.Code, rec.Body, tc.key)
		}
		if strings.Contains(rec.Body.String(), "s3cret") {
			t.Errorf("echoed the value: %s", rec.Body)
		}
	}
}

// A custom text's contains, starts_with and ends_with read its whole value, not the index table's first 200
// characters.
func TestPatternsReadTheWholeValue(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	long := strings.Repeat("x", 300) + "needle"
	l.create(l.alice, "long", `"summary": "`+long+`"`)
	l.create(l.alice, "short", `"summary": "needle in a haystack"`)
	for _, tc := range []struct {
		path, body string
		want       []string
	}{
		{"", `{"filter": {"field": "summary", "op": "contains", "value": "NEEDLE"}, "sort": "created_at"}`,
			[]string{"long", "short"}},
		{"", `{"filter": {"field": "summary", "op": "eq", "value": "` + long + `"}}`, []string{"long"}},
		{"", `{"filter": {"not": {"field": "summary", "op": "contains", "value": "xneedle"}}}`, []string{"short"}},
	} {
		var notes []example.Note
		rec := l.send(l.alice, httpapiQuery, "/notes"+tc.path, tc.body)
		decode(t, rec, &notes)
		got := []string{}
		for _, n := range notes {
			got = append(got, n.Body)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %d %v, want %v", tc.body, rec.Code, got, tc.want)
		}
	}
}

// The list is in the document as every object's must be: its GET takes the sort and paging, its path documents the
// QUERY with the filter, and the stored query's GET is there.
func TestListIsDocumented(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	raw, err := json.Marshal(l.h.OpenAPI())
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]jsontext.Value `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	item := doc.Paths["/workspaces/{workspaceId}/notes"]
	if item["get"] == nil || item["x-query"] == nil || item["post"] == nil ||
		!strings.Contains(string(item["get"]), `"query_id"`) {
		t.Errorf("the notes' paths: %v", slices.Collect(maps.Keys(item)))
	}
	if !strings.Contains(string(item["x-query"]), `"query-notes"`) || !strings.Contains(string(item["x-query"]), "filter") {
		t.Errorf("x-query: %s", item["x-query"])
	}
}
