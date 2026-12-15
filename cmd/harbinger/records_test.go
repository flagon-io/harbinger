package main

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
	"github.com/flagon-io/harbinger/services/objects"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/records"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
)

// recordsAPI is the objects and records services, and an app keeping its own objects (services/example's notes),
// against the test database, as one process hosts them, each reaching the others through their clients.
type recordsAPI struct {
	t    *testing.T
	mux  *http.ServeMux
	api  huma.API
	recs *records.Service
	user uuid.UUID
}

func newRecordsAPI(t *testing.T) *recordsAPI {
	t.Helper()
	o, r, e := objects.New(nil), records.New(nil), example.New(nil)
	sources := append([]migrate.Source{{Schema: o.Name(), FS: o.Migrations()}}, r.Components()...)
	sources = append(append(sources, e.Components()...), migrate.Source{Schema: e.Name(), FS: e.Migrations()})
	pool := databasetest.Open(t, append(sources, migrate.Source{Schema: r.Name(), FS: r.Migrations()})...)
	o, r, e = objects.New(pool), records.New(pool), example.New(pool)
	if _, err := o.WithCatalog(exampleclient.App, exampleclient.Objects()...); err != nil {
		t.Fatal(err)
	}
	objectsClient := objectsclient.New(rpc.InProcess("objects", o.Internal(), servicetoken.Ephemeral()))
	r.WithObjects(objectsClient)
	e.WithObjects(objectsClient, recordsclient.Checker{
		Records: recordsclient.New(rpc.InProcess("records", r.Internal(), servicetoken.Ephemeral()))})
	a := &recordsAPI{t: t, mux: http.NewServeMux(), recs: r, user: uuid.NewV7()}
	h := httpapi.New(a.mux, "", config.Sites{})
	a.api = h
	o.Register(h)
	r.Register(h)
	e.Register(h)
	return a
}

// do sends a request in ws, as one of its admins, with header's name and value pairs.
func (a *recordsAPI) do(ws uuid.UUID, method, path, body string, header ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.doAs(auth.RoleAdmin, ws, method, path, body, header...)
}

// doAs sends a request in ws as one of its members with role, a built-in role, with header's name and value pairs.
func (a *recordsAPI) doAs(role auth.Role, ws uuid.UUID, method, path, body string,
	header ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") {
		path = "/workspaces/" + typeid.WorkspaceID(ws).String() + path
	}
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	ctx := tenancy.WithTenant(auth.WithPrincipal(req.Context(), auth.Principal{User: a.user, Kind: credential.Session,
		CredentialID: uuid.NewV7()}), ws)
	// Served without the edge: the context is as it would leave it, the role's membership and what it may do.
	ctx = access.WithAccess(auth.WithMembership(ctx, auth.Membership{Workspace: ws, Role: role}),
		access.Builtin(role))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func (a *recordsAPI) must(rec *httptest.ResponseRecorder, status int, what string) {
	a.t.Helper()
	if rec.Code != status {
		a.t.Fatalf("%s: %d %s, want %d", what, rec.Code, rec.Body, status)
	}
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
	return v
}

// define makes the workspace's client and project objects: a project numbers gaplessly, refers to a client, and
// keeps a dated budget.
func (a *recordsAPI) define(ws uuid.UUID) {
	a.t.Helper()
	a.must(a.do(ws, http.MethodPost, "/objects", `{"key": "custom.client", "label": "Client",
		"plural_label": "Clients", "display_field": "name",
		"fields": [{"key": "name", "label": "Name", "type": "text", "required": true, "unique": true}]}`),
		http.StatusCreated, "clients")
	a.must(a.do(ws, http.MethodPost, "/objects", `{"key": "custom.project", "label": "Project",
		"plural_label": "Projects", "display_field": "name", "numbering": {"format": "PRJ-{n:4}", "gapless": true},
		"fields": [
			{"key": "name", "label": "Name", "type": "text", "required": true},
			{"key": "client", "label": "Client", "type": "reference", "settings": {"targets": ["custom.client"]}},
			{"key": "budget", "label": "Budget", "type": "money", "effective_dated": true, "settings": {"currency": "USD"}},
			{"key": "size", "label": "Size", "type": "decimal", "filterable": true},
			{"key": "starts", "label": "Starts", "type": "date"},
			{"key": "kind", "label": "Kind", "type": "select", "settings": {"options": [{"key": "new", "label": "New"}]}}
		]}`), http.StatusCreated, "projects")
}

func TestRecords(t *testing.T) {
	t.Parallel()
	a := newRecordsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.define(ws)
	a.define(other)

	rec := a.do(ws, http.MethodPost, "/objects/custom.client/records", `{"fields": {"name": "Acme"}}`)
	a.must(rec, http.StatusCreated, "a client")
	acme := decodeAs[records.Record](t, rec)
	a.must(a.do(ws, http.MethodPost, "/objects/custom.client/records", `{"fields": {"name": "Acme"}}`),
		http.StatusUnprocessableEntity, "a unique name again")
	a.must(a.do(ws, http.MethodPost, "/objects/custom.client/records", `{"fields": {"title": "Unknown"}}`),
		http.StatusUnprocessableEntity, "an unknown key")

	body := `{"fields": {"name": "Riverside", "client": {"object": "custom.client", "id": "` + acme.ID.String() + `"},
		"budget": {"amount": "1000", "currency": "USD"}, "size": "12.5", "starts": "2027-01-04", "kind": "new"}}`
	rec = a.do(ws, http.MethodPost, "/objects/custom.project/records", body)
	a.must(rec, http.StatusCreated, "a project")
	p := decodeAs[records.Record](t, rec)
	if p.Number == nil || *p.Number != "PRJ-0001" || p.Version != 1 || string(p.Fields["budget"]) !=
		`{"amount":"1000.00","currency":"USD"}` || !strings.Contains(string(p.Fields["client"]), acme.ID.String()) {
		t.Errorf("created %+v, fields %s", p, p.Fields)
	}

	// The other workspace can't see it, nor point at this one's client: no such record, as one that never was.
	a.must(a.do(other, http.MethodGet, "/objects/custom.project/records/"+p.ID.String(), ""), http.StatusNotFound,
		"another's")
	a.must(a.do(other, http.MethodPost, "/objects/custom.project/records", body), http.StatusUnprocessableEntity,
		"a reference into another workspace")
	if list := decodeAs[[]records.Record](t, a.do(other, http.MethodGet, "/objects/custom.project/records", "")); len(list) != 0 {
		t.Errorf("the other workspace's records: %+v", list)
	}

	// A change from a day in the future: today's budget stays, the future's is the new one, history holds both.
	rec = a.do(ws, http.MethodPatch, "/objects/custom.project/records/"+p.ID.String()+"?as_of=2099-01-01",
		`{"fields": {"budget": {"amount": "2000", "currency": "USD"}, "size": null}}`)
	a.must(rec, http.StatusOK, "a change")
	if changed := decodeAs[records.Record](t, rec); string(changed.Fields["budget"]) != `{"amount":"2000.00","currency":"USD"}` ||
		changed.Fields["size"] != nil || changed.Version != 2 {
		t.Errorf("changed %+v %s", changed, changed.Fields)
	}
	now := decodeAs[records.Record](t, a.do(ws, http.MethodGet, "/objects/custom.project/records/"+p.ID.String(), ""))
	if string(now.Fields["budget"]) != `{"amount":"1000.00","currency":"USD"}` {
		t.Errorf("today's budget: %s", now.Fields["budget"])
	}
	periods := decodeAs[[]records.Period](t, a.do(ws, http.MethodGet, "/objects/custom.project/records/"+
		p.ID.String()+"/fields/budget/periods", ""))
	if len(periods) != 2 || periods[0].ValidFrom != nil || *periods[0].ValidTo != "2099-01-01" ||
		*periods[1].ValidFrom != "2099-01-01" {
		t.Errorf("periods %+v", periods)
	}
	// A correction over this year: what was believed before it stays readable.
	a.must(a.do(ws, http.MethodPost, "/objects/custom.project/records/"+p.ID.String()+"/fields/budget/periods",
		`{"kind": "correction", "valid_from": "2026-01-01", "valid_to": "2027-01-01",
		"value": {"amount": "900", "currency": "USD"}}`), http.StatusCreated, "a correction")
	periods = decodeAs[[]records.Period](t, a.do(ws, http.MethodGet, "/objects/custom.project/records/"+
		p.ID.String()+"/fields/budget/periods", ""))
	if len(periods) != 4 {
		t.Errorf("after a correction: %+v", periods)
	}

	// The trash: a trashed client can't be pointed at, and comes back.
	a.must(a.do(ws, http.MethodDelete, "/objects/custom.client/records/"+acme.ID.String(), ""),
		http.StatusNoContent, "trash")
	a.must(a.do(ws, http.MethodPost, "/objects/custom.project/records", strings.Replace(body, "Riverside", "B", 1)),
		http.StatusUnprocessableEntity, "a reference to a trashed record")
	a.must(a.do(ws, http.MethodPost, "/objects/custom.client/records/"+acme.ID.String()+"/restorations", ""),
		http.StatusCreated, "restore")
	a.must(a.do(ws, http.MethodPost, "/objects/custom.project/records", strings.Replace(body, "Riverside", "B", 1)),
		http.StatusCreated, "after restoring")

	// The checker other apps use answers from the directory.
	c := recordsclient.New(rpc.InProcess("records", a.recs.Internal(), servicetoken.Ephemeral()))
	missing, err := c.Missing(t.Context(), other, []fields.Ref{{Object: "custom.client", ID: acme.ID.UUID()}})
	if err != nil || len(missing) != 1 {
		t.Errorf("another workspace's record through the client: %v %v", missing, err)
	}
}

// Gapless numbers under concurrent creates: every one taken, none twice, none skipped.
func TestGaplessNumbers(t *testing.T) {
	t.Parallel()
	a := newRecordsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.define(ws)
	a.define(other)
	const n = 8
	var wg sync.WaitGroup
	numbers := make(chan string, n)
	for i := range n {
		wg.Go(func() {
			rec := a.do(ws, http.MethodPost, "/objects/custom.project/records",
				`{"fields": {"name": "P`+strconv.Itoa(i)+`"}}`)
			if rec.Code == http.StatusCreated {
				var r records.Record
				_ = json.Unmarshal(rec.Body.Bytes(), &r)
				numbers <- *r.Number
			} else {
				t.Errorf("create: %d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	close(numbers)
	seen := map[string]bool{}
	for num := range numbers {
		seen[num] = true
	}
	for i := 1; i <= n; i++ {
		if want := "PRJ-000" + string(rune('0'+i)); !seen[want] {
			t.Errorf("%s missing from %v", want, seen)
		}
	}
	// The other workspace counts from 1.
	rec := a.do(other, http.MethodPost, "/objects/custom.project/records", `{"fields": {"name": "First"}}`)
	if r := decodeAs[records.Record](t, rec); r.Number == nil || *r.Number != "PRJ-0001" {
		t.Errorf("the other workspace's first: %+v", r)
	}
}

// An app working offline: records made with its own IDs, writes against the version it saw, a feed of what changed
// since it last looked, and its queue sent as a batch. Two workspaces: neither's feed nor IDs reach the other.
func TestOfflineSync(t *testing.T) {
	t.Parallel()
	a := newRecordsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.define(ws)
	a.define(other)
	clients := "/objects/custom.client/records"

	// A create with the client's ID, sent twice: one record, the second answer 200 with it, unchanged.
	id := typeid.RecordID(uuid.NewV7()).String()
	body := `{"id": "` + id + `", "fields": {"name": "Acme"}, "recorded_at": "2026-12-09T08:00:00Z"}`
	rec := a.do(ws, http.MethodPost, clients, body)
	a.must(rec, http.StatusCreated, "a create with the client's ID")
	acme := decodeAs[records.Record](t, rec)
	if acme.ID.String() != id || acme.Version != 1 || acme.RecordedAt == nil ||
		!acme.RecordedAt.Equal(time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)) || acme.Change == 0 {
		t.Errorf("created %+v", acme)
	}
	rec = a.do(ws, http.MethodPost, clients, body)
	a.must(rec, http.StatusOK, "the same create again")
	if again := decodeAs[records.Record](t, rec); again.ID != acme.ID || again.Version != 1 {
		t.Errorf("again %+v", again)
	}
	a.must(a.do(ws, http.MethodPost, "/objects/custom.project/records", `{"id": "`+id+`", "fields": {"name": "P"}}`),
		http.StatusConflict, "the ID on another object")
	a.must(a.do(ws, http.MethodPost, clients, `{"id": "`+typeid.RecordID(uuid.New()).String()+`", "fields": {"name": "V4"}}`),
		http.StatusUnprocessableEntity, "an ID that isn't a UUIDv7")
	a.must(a.do(ws, http.MethodPost, clients, `{"id": "note_`+id[4:]+`", "fields": {"name": "Note"}}`),
		http.StatusUnprocessableEntity, "an ID of another type")
	// The other workspace's ID space is its own: the same ID there is its own record, and shows nothing of this one.
	rec = a.do(other, http.MethodPost, clients, `{"id": "`+id+`", "fields": {"name": "Theirs"}}`)
	a.must(rec, http.StatusCreated, "the same ID in another workspace")
	if theirs := decodeAs[records.Record](t, rec); string(theirs.Fields["name"]) != `"Theirs"` {
		t.Errorf("another workspace's %+v", theirs)
	}

	// Writes against a version: the one seen wins once; the stale one is 412, and changes nothing.
	path := clients + "/" + id
	a.must(a.do(ws, http.MethodPatch, path, `{"fields": {"name": "Acme Ltd"}}`, "If-Match", `"1"`), http.StatusOK,
		"a change against the version seen")
	a.must(a.do(ws, http.MethodPatch, path, `{"fields": {"name": "Acme Inc"}}`, "If-Match", `"1"`),
		http.StatusPreconditionFailed, "a change against a stale version")
	a.must(a.do(ws, http.MethodDelete, path, "", "If-Match", `"1"`), http.StatusPreconditionFailed, "a stale delete")
	rec = a.do(ws, http.MethodGet, path, "")
	if got := decodeAs[records.Record](t, rec); string(got.Fields["name"]) != `"Acme Ltd"` || got.Version != 2 {
		t.Errorf("after a stale change %+v", got)
	}
	// A GET's ETag is a hash of its body, not a version: it never matches.
	a.must(a.do(ws, http.MethodPatch, path, `{"fields": {"name": "Hash"}}`, "If-Match", rec.Header().Get("ETag")),
		http.StatusPreconditionFailed, "a body's hash as If-Match")

	// Two changes against the same version at once: exactly one lands.
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, name := range []string{"First", "Second"} {
		wg.Go(func() {
			codes <- a.do(ws, http.MethodPatch, path, `{"fields": {"name": "`+name+`"}}`, "If-Match", `"2"`).Code
		})
	}
	wg.Wait()
	close(codes)
	won := 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			won++
		case http.StatusPreconditionFailed:
		default:
			t.Errorf("a racing change: %d", code)
		}
	}
	if won != 1 {
		t.Errorf("%d racing changes landed, want 1", won)
	}

	// The feed: every change in order, a trashed record as a tombstone, nothing of the other workspace's.
	second := decodeAs[records.Record](t, a.do(ws, http.MethodPost, clients, `{"fields": {"name": "Beta"}}`))
	a.must(a.do(ws, http.MethodDelete, clients+"/"+second.ID.String(), ""), http.StatusNoContent, "trash")
	feed := decodeAs[[]records.Record](t, a.do(ws, http.MethodGet, "/objects/custom.client/record-changes", ""))
	if len(feed) != 2 || feed[0].ID != acme.ID || feed[1].ID != second.ID || feed[1].DeletedAt == nil ||
		feed[0].Change >= feed[1].Change {
		t.Fatalf("feed %+v", feed)
	}
	since := strconv.FormatInt(feed[1].Change, 10)
	if rest := decodeAs[[]records.Record](t, a.do(ws, http.MethodGet,
		"/objects/custom.client/record-changes?since="+since, "")); len(rest) != 0 {
		t.Errorf("nothing changed since: %+v", rest)
	}
	theirs := decodeAs[[]records.Record](t, a.do(other, http.MethodGet, "/objects/custom.client/record-changes", ""))
	if len(theirs) != 1 || string(theirs[0].Fields["name"]) != `"Theirs"` {
		t.Errorf("the other workspace's feed %+v", theirs)
	}
	// Paged: a page at a time, the next one's link carrying where it left off.
	rec = a.do(ws, http.MethodGet, "/objects/custom.client/record-changes?limit=1", "")
	if page := decodeAs[[]records.Record](t, rec); len(page) != 1 || rec.Header().Get("Link") == "" {
		t.Errorf("a page %+v, link %q", page, rec.Header().Get("Link"))
	}

	// The queue, sent as a batch: each write's result, a failing one alone rolled back, the key replaying it all.
	newID := typeid.RecordID(uuid.NewV7()).String()
	batch := `{"writes": [
		{"action": "create", "object": "custom.client", "id": "` + newID + `", "fields": {"name": "Gamma"}},
		{"action": "update", "object": "custom.client", "id": "` + newID + `", "if_match": 1, "fields": {"name": "Gamma Co"}},
		{"action": "update", "object": "custom.client", "id": "` + id + `", "if_match": 1, "fields": {"name": "Stale"}},
		{"action": "create", "object": "custom.client", "fields": {"name": "Gamma Co"}},
		{"action": "restore", "object": "custom.client", "id": "` + second.ID.String() + `"},
		{"action": "delete", "object": "custom.client", "id": "` + newID + `", "if_match": 2},
		{"action": "update", "object": "custom.client", "fields": {"name": "No ID"}}
	]}`
	rec = a.do(ws, http.MethodPost, "/record-batches", batch, "Idempotency-Key", "queue-1")
	a.must(rec, http.StatusOK, "a batch")
	var results struct {
		Results []records.BatchResult `json:"results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	want := []int{http.StatusCreated, http.StatusOK, http.StatusPreconditionFailed, http.StatusUnprocessableEntity,
		http.StatusCreated, http.StatusNoContent, http.StatusUnprocessableEntity}
	if len(results.Results) != len(want) {
		t.Fatalf("results %s", rec.Body)
	}
	for i, r := range results.Results {
		if r.Status != want[i] || (r.Status >= 400) != (r.Error != nil) {
			t.Errorf("write %d: %d %+v, want %d", i, r.Status, r.Error, want[i])
		}
	}
	if e := results.Results[3].Error; e == nil || len(e.Errors["fields.name"]) == 0 {
		t.Errorf("a unique value again, within its write: %+v", e)
	}
	if e := results.Results[6].Error; e == nil || len(e.Errors["id"]) == 0 {
		t.Errorf("an update without an ID: %+v", e)
	}
	replay := a.do(ws, http.MethodPost, "/record-batches", batch, "Idempotency-Key", "queue-1")
	if replay.Code != http.StatusOK || replay.Body.String() != rec.Body.String() ||
		replay.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("the batch again with its key: %d %s", replay.Code, replay.Header())
	}
	// Without the key, the creates with IDs still make nothing twice.
	rec = a.do(ws, http.MethodPost, "/record-batches", `{"writes": [
		{"action": "create", "object": "custom.client", "id": "`+newID+`", "fields": {"name": "Gamma"}}]}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil || results.Results[0].Status != http.StatusOK ||
		results.Results[0].Record.DeletedAt == nil {
		t.Errorf("a create again, in a batch: %s", rec.Body)
	}
	// The other workspace can't write this one's records through a batch: no such record.
	rec = a.do(other, http.MethodPost, "/record-batches", `{"writes": [
		{"action": "update", "object": "custom.client", "id": "`+second.ID.String()+`", "fields": {"name": "Mine"}}]}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil || results.Results[0].Status != http.StatusNotFound {
		t.Errorf("another workspace's record in a batch: %s", rec.Body)
	}
}

// An app's own object (services/example's notes, kept in its own table) takes the workspace's fields: values checked
// as a record's, references to the workspace's records, unique values, dated ones, and nothing of another workspace.
func TestAppObjectCustomFields(t *testing.T) {
	t.Parallel()
	a := newRecordsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.define(ws)
	a.define(other)
	a.must(a.do(ws, http.MethodPost, "/objects/example.note/fields", `{"key": "client", "label": "Client",
		"type": "reference", "settings": {"targets": ["custom.client"]}}`), http.StatusCreated, "a reference field")
	a.must(a.do(ws, http.MethodPost, "/objects/example.note/fields", `{"key": "code", "label": "Code", "type": "text",
		"unique": true}`), http.StatusCreated, "a unique field")
	a.must(a.do(ws, http.MethodPost, "/objects/example.note/fields", `{"key": "rate", "label": "Rate",
		"type": "money", "effective_dated": true, "settings": {"currency": "USD"}}`), http.StatusCreated, "a dated field")
	obj := decodeAs[objects.ObjectOut](t, a.do(ws, http.MethodGet, "/objects/example.note", ""))
	if len(obj.Fields) != 4 || !obj.Fields[0].BuiltIn || obj.Fields[0].Owner != "example" ||
		obj.Fields[1].Owner != "workspace" {
		t.Errorf("the note object %+v", obj.Fields)
	}

	acme := decodeAs[records.Record](t, a.do(ws, http.MethodPost, "/objects/custom.client/records",
		`{"fields": {"name": "Acme"}}`))
	ref := `{"object": "custom.client", "id": "` + acme.ID.String() + `"}`
	rec := a.do(ws, http.MethodPost, "/notes", `{"body": "Call back", "custom_fields": {"client": `+ref+`,
		"code": "N-1", "rate": {"amount": "90", "currency": "USD"}}}`)
	a.must(rec, http.StatusCreated, "a note with custom values")
	var note example.Note
	if err := json.Unmarshal(rec.Body.Bytes(), &note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(note.CustomFields["client"]), acme.ID.String()) ||
		string(note.CustomFields["rate"]) != `{"amount":"90.00","currency":"USD"}` {
		t.Errorf("the note's values %s", note.CustomFields)
	}
	a.must(a.do(ws, http.MethodPost, "/notes", `{"body": "Again", "custom_fields": {"code": "N-1"}}`),
		http.StatusUnprocessableEntity, "a unique value again")
	a.must(a.do(ws, http.MethodPost, "/notes", `{"body": "Typo", "custom_fields": {"cdoe": "N-2"}}`),
		http.StatusUnprocessableEntity, "an unknown field")
	// A dated change from the future leaves today's value.
	a.must(a.do(ws, http.MethodPatch, "/notes/"+note.ID.String()+"?as_of=2099-01-01",
		`{"custom_fields": {"rate": {"amount": "120", "currency": "USD"}}}`), http.StatusOK, "a dated change")
	rec = a.do(ws, http.MethodGet, "/notes/"+note.ID.String(), "")
	if err := json.Unmarshal(rec.Body.Bytes(), &note); err != nil || string(note.CustomFields["rate"]) !=
		`{"amount":"90.00","currency":"USD"}` {
		t.Errorf("today's rate after a future change: %s", rec.Body)
	}

	// The other workspace defined none of these fields, and can't point at this one's records.
	a.must(a.do(other, http.MethodPost, "/notes", `{"body": "Mine", "custom_fields": {"code": "N-1"}}`),
		http.StatusUnprocessableEntity, "a field the workspace doesn't have")
	a.must(a.do(other, http.MethodPost, "/objects/example.note/fields", `{"key": "client", "label": "Client",
		"type": "reference", "settings": {"targets": ["custom.client"]}}`), http.StatusCreated, "its own field")
	a.must(a.do(other, http.MethodPost, "/notes", `{"body": "Mine", "custom_fields": {"client": `+ref+`}}`),
		http.StatusUnprocessableEntity, "a reference into another workspace")
	// A client in the trash can't be pointed at.
	a.must(a.do(ws, http.MethodDelete, "/objects/custom.client/records/"+acme.ID.String(), ""), http.StatusNoContent,
		"trash")
	a.must(a.do(ws, http.MethodPost, "/notes", `{"body": "Late", "custom_fields": {"client": `+ref+`}}`),
		http.StatusUnprocessableEntity, "a reference to a trashed record")
}
