package agreements_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
)

// now is the tests' today: a Monday morning in Delaware.
var now = time.Date(2027, 1, 4, 14, 0, 0, 0, time.UTC)

type api struct {
	t   *testing.T
	svc *agreements.Service
	mux *http.ServeMux
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pool := databasetest.Open(t, jobs.Migrations(agreements.Name), events.Migrations(agreements.Name),
		migrate.Source{Schema: agreements.Name, FS: agreements.New(nil).Migrations()})
	svc := agreements.New(pool).WithClock(func() time.Time { return now })
	mux := http.NewServeMux()
	svc.Register(httpapi.New(mux, "", config.Sites{}))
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
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

// quarterly is a quarterly exterior service on the second Tuesday, priced per visit, with an initial visit.
func quarterly(id string) string {
	idPart := ""
	if id != "" {
		idPart = `"id":"` + id + `",`
	}
	return `{` + idPart + `"customer":{"name":"Sample Customer"},
		"address":{"country":"US","lines":["1418  Larkspur Lane"],"locality":"Newark","region":"DE","postal_code":"19711"},
		"point":{"longitude":-75.75,"latitude":39.68},
		"service":{"name":"Quarterly exterior service","duration_seconds":2700},
		"recurrence":{"rule":"FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU","starts":"2027-01-12T09:00:00","zone":"America/New_York"},
		"initial":{"at":{"local":"2027-01-06T13:00:00","zone":"America/New_York"},"price":{"amount":14900,"currency":"USD"}},
		"price":{"amount":5900,"currency":"USD","per":"visit"},"horizon_days":200}`
}

func (a *api) create(tenant uuid.UUID, body string) agreements.Agreement {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/agreements", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /agreements: %d %s", rec.Code, rec.Body)
	}
	return decode[agreements.Agreement](a.t, rec)
}

func (a *api) visits(tenant uuid.UUID, ag agreements.Agreement) []agreements.Visit {
	a.t.Helper()
	rec := a.do(tenant, http.MethodGet, "/agreements/"+ag.ID.String()+"/visits", "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("visits: %d %s", rec.Code, rec.Body)
	}
	return decode[[]agreements.Visit](a.t, rec)
}

func statuses(vs []agreements.Visit) string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Scheduled.Local[:10]+" "+v.Kind+" "+v.Status)
	}
	return strings.Join(out, ", ")
}

// An agreement makes its initial visit and its recurrence's out to its horizon, priced as it says; making them again,
// by the daily roll, makes nothing twice.
func TestAgreementMakesItsVisits(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	ag := a.create(tenant, quarterly(""))
	if ag.Status != "active" || ag.Version != 1 || ag.StartsOn != "2027-01-12" || ag.Address.Country != "US" ||
		ag.Address.Lines[0] != "1418 Larkspur Lane" || ag.Customer.ID != nil {
		t.Errorf("created %+v", ag)
	}
	vs := a.visits(tenant, ag)
	want := "2027-01-06 initial scheduled, 2027-01-12 recurring scheduled, 2027-04-13 recurring scheduled, " +
		"2027-07-13 recurring scheduled"
	if got := statuses(vs); got != want {
		t.Fatalf("visits %s, want %s", got, want)
	}
	if vs[0].Price.Amount != 14900 || vs[1].Price.Amount != 5900 || vs[1].ScheduledAt.Format(time.RFC3339) != "2027-01-12T14:00:00Z" ||
		vs[1].Point == nil || vs[1].CustomerName != "Sample Customer" {
		t.Errorf("visits %+v", vs[:2])
	}
	made, err := a.svc.Roll(tenancy.WithTenant(context.Background(), tenant))
	if err != nil || made != 0 {
		t.Errorf("roll again: %d %v, want nothing made", made, err)
	}
	if got := len(a.visits(tenant, ag)); got != 4 {
		t.Errorf("%d visits after the roll", got)
	}
}

// A create with the client's ID is idempotent on it; a pause takes back the visits to come, with its reason kept;
// resuming brings them back; cancelling is for good.
func TestPauseResumeCancel(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	id := typeid.AgreementID(uuid.NewV7()).String()
	first := a.create(tenant, quarterly(id))
	rec := a.do(tenant, http.MethodPost, "/agreements", quarterly(id))
	again := decode[agreements.Agreement](t, rec)
	if rec.Code != http.StatusOK || again.ID != first.ID || again.Version != 1 {
		t.Errorf("the same ID again made %+v", again)
	}

	path := "/agreements/" + id
	if rec := a.do(tenant, http.MethodPost, path+"/status-changes", `{"status":"paused","reason":"Away for the winter"}`, "If-Match", `"7"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("pause against a stale version: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(tenant, http.MethodPost, path+"/status-changes", `{"status":"paused","reason":"Away for the winter","until":"2027-03-01"}`, "If-Match", `"1"`)
	paused := decode[agreements.Agreement](t, rec)
	if rec.Code != http.StatusOK || paused.Status != "paused" || *paused.StatusReason != "Away for the winter" ||
		*paused.PausedUntil != "2027-03-01" || paused.Version != 2 {
		t.Fatalf("pause: %d %s", rec.Code, rec.Body)
	}
	if got := statuses(a.visits(tenant, first)); !strings.Contains(got, "2027-01-12 recurring cancelled") {
		t.Errorf("paused visits %s", got)
	}
	if rec := a.do(tenant, http.MethodPost, path+"/status-changes", `{"status":"paused","reason":"again"}`); rec.Code != http.StatusConflict {
		t.Errorf("pause a paused agreement: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodPost, path+"/status-changes", `{"status":"active"}`); rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body)
	}
	if got := statuses(a.visits(tenant, first)); strings.Contains(got, "cancelled") {
		t.Errorf("resumed visits %s", got)
	}
	rec = a.do(tenant, http.MethodPost, path+"/status-changes", `{"status":"cancelled","reason":"Moved away"}`)
	if c := decode[agreements.Agreement](t, rec); rec.Code != http.StatusOK || c.Status != "cancelled" {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodPost, path+"/status-changes", `{"status":"active"}`); rec.Code != http.StatusConflict {
		t.Errorf("resume a cancelled agreement: %d", rec.Code)
	}
	hist := decode[[]agreements.HistoryEntry](t, a.do(tenant, http.MethodGet, path+"/events", ""))
	var kinds []string
	for _, h := range hist {
		kinds = append(kinds, h.Kind)
	}
	if strings.Join(kinds, ",") != "cancelled,resumed,paused,created" || *hist[2].Reason != "Away for the winter" {
		t.Errorf("history %v", kinds)
	}
}

// A change to the recurrence makes the visits again as it now says, keeping those already assigned.
func TestChangingTheRecurrence(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	ag := a.create(tenant, quarterly(""))
	vs := a.visits(tenant, ag)
	tech := typeid.UserID(uuid.NewV7()).String()
	rec := a.do(tenant, http.MethodPatch, "/visits/"+vs[1].ID.String(), `{"technician_id":"`+tech+`","route_position":2}`,
		"If-Match", strconv.FormatInt(vs[1].Version, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("assign: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(tenant, http.MethodPatch, "/agreements/"+ag.ID.String(),
		`{"recurrence":{"rule":"FREQ=MONTHLY;INTERVAL=2;BYDAY=1WE","starts":"2027-01-06T09:00:00","zone":"America/New_York"}}`,
		"If-Match", `"1"`)
	if rec.Code != http.StatusOK {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	got := statuses(a.visits(tenant, ag))
	want := "2027-01-06 initial scheduled, 2027-01-12 recurring scheduled, 2027-03-03 recurring scheduled, " +
		"2027-05-05 recurring scheduled, 2027-07-07 recurring scheduled"
	if got != want {
		t.Errorf("visits %s, want %s", got, want)
	}
}

// What's recorded at a visit is appended once, whatever the replays, and moves the visit along; a completed visit
// takes notes only.
func TestRecordingAVisit(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	v := a.visits(tenant, a.create(tenant, quarterly("")))[1]
	path := "/visits/" + v.ID.String() + "/events"
	start := `{"id":"` + typeid.VisitEventID(uuid.NewV7()).String() + `","kind":"started","recorded":{"at":"2027-01-12T14:05:00Z","point":{"longitude":-75.75,"latitude":39.68},"accuracy_meters":8}}`
	for i, want := range []int{http.StatusCreated, http.StatusOK} {
		if rec := a.do(tenant, http.MethodPost, path, start); rec.Code != want {
			t.Fatalf("start %d: %d %s, want %d", i+1, rec.Code, rec.Body, want)
		}
	}
	done := `{"kind":"completed","recorded":{"at":"2027-01-12T14:50:00Z"},"note":"All clear.","signed_by":"Sample Customer","signature":"data:image/png;base64,iVBORw0KGgo="}`
	if rec := a.do(tenant, http.MethodPost, path, done); rec.Code != http.StatusCreated {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodPost, path, done); rec.Code != http.StatusConflict {
		t.Errorf("complete again: %d", rec.Code)
	}
	visitEvents := decode[[]agreements.VisitEvent](t, a.do(tenant, http.MethodGet, path, ""))
	if len(visitEvents) != 2 || visitEvents[0].Recorded.Point == nil || visitEvents[1].SignedBy != "Sample Customer" {
		t.Errorf("events %+v", visitEvents)
	}
	got := decode[agreements.Visit](t, a.do(tenant, http.MethodGet, "/visits/"+v.ID.String(), ""))
	if got.Status != "completed" || got.StartedAt.Format(time.RFC3339) != "2027-01-12T14:05:00Z" ||
		got.CompletedAt.Format(time.RFC3339) != "2027-01-12T14:50:00Z" {
		t.Errorf("visit %+v", got)
	}
	if rec := a.do(tenant, http.MethodPost, path, `{"kind":"skipped","recorded":{"at":"2027-01-12T15:00:00Z"}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("skip without a reason: %d", rec.Code)
	}
}

// The changes feed hands out every change once, tombstones included, and always links where to ask next, an empty
// page meaning caught up. A create replayed with its ID answers the agreement unchanged (200), another body is 409,
// and a record's ETag is its version.
func TestChangesFeed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	one := a.create(tenant, quarterly(""))
	two := a.create(tenant, quarterly(""))
	rec := a.await(2, func() *httptest.ResponseRecorder { return a.do(tenant, http.MethodGet, "/agreements/changes", "") })
	feed := decode[[]agreements.Agreement](t, rec)
	if len(feed) != 2 || feed[0].ID != one.ID || feed[1].ID != two.ID {
		t.Fatalf("feed %+v", feed)
	}
	if rec := a.do(tenant, http.MethodDelete, "/agreements/"+two.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	deleted := rec
	rec = a.await(1, func() *httptest.ResponseRecorder { return a.follow(tenant, deleted) })
	next := decode[[]agreements.Agreement](t, rec)
	if len(next) != 1 || next[0].ID != two.ID || next[0].DeletedAt == nil {
		t.Fatalf("after the delete %+v", next)
	}
	link := rec.Header().Get("Link")
	rec = a.follow(tenant, rec)
	if empty := decode[[]agreements.Agreement](t, rec); len(empty) != 0 || rec.Header().Get("Link") != link {
		t.Errorf("nothing new %+v, link %q, want %q", empty, rec.Header().Get("Link"), link)
	}
	if rec := a.do(tenant, http.MethodGet, "/agreements/"+two.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted agreement: %d", rec.Code)
	}

	if rec := a.do(tenant, http.MethodPost, "/agreements", quarterly(one.ID.String())); rec.Code != http.StatusOK ||
		rec.Header().Get("ETag") != `"1"` {
		t.Errorf("the same create again: %d, ETag %s, want 200 and 1", rec.Code, rec.Header().Get("ETag"))
	}
	other := strings.Replace(quarterly(one.ID.String()), "Quarterly exterior service", "Interior treatment", 1)
	if rec := a.do(tenant, http.MethodPost, "/agreements", other); rec.Code != http.StatusConflict {
		t.Errorf("another create with its ID: %d %s", rec.Code, rec.Body)
	}
}

// await asks get until its page holds at least want items, for up to five seconds: a changes feed holds back what's
// newer than the oldest transaction still running, and the tests running beside this one keep some open.
func (a *api) await(want int, get func() *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	a.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		rec := get()
		var page []jsontext.Value
		if json.Unmarshal(rec.Body.Bytes(), &page) == nil && len(page) >= want || time.Now().After(deadline) {
			return rec
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// follow asks for the page rec's Link names.
func (a *api) follow(tenant uuid.UUID, rec *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	a.t.Helper()
	link := rec.Header().Get("Link")
	target, _, ok := strings.Cut(strings.TrimPrefix(link, "<"), ">")
	prefix := "/workspaces/" + typeid.WorkspaceID(tenant).String()
	if !ok || !strings.HasPrefix(target, prefix) {
		a.t.Fatalf("Link %q: want the next page in the workspace", link)
	}
	return a.do(tenant, http.MethodGet, strings.TrimPrefix(target, prefix), "")
}

// Another workspace's agreements and visits are 404, and its lists and feeds never show them.
func TestAnotherWorkspacesAreNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	ag := a.create(owner, quarterly(""))
	v := a.visits(owner, ag)[0]
	for _, path := range []string{"/agreements/" + ag.ID.String(), "/agreements/" + ag.ID.String() + "/visits",
		"/visits/" + v.ID.String(), "/visits/" + v.ID.String() + "/events"} {
		if rec := a.do(other, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	if rec := a.do(other, http.MethodPost, "/agreements/"+ag.ID.String()+"/status-changes", `{"status":"paused","reason":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("pause: %d", rec.Code)
	}
	if rec := a.do(other, http.MethodPost, "/visits/"+v.ID.String()+"/events", `{"kind":"note","recorded":{"at":"2027-01-12T14:00:00Z"},"note":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("record: %d", rec.Code)
	}
	if list := decode[[]agreements.Agreement](t, a.do(other, http.MethodGet, "/agreements", "")); len(list) != 0 {
		t.Errorf("list %d", len(list))
	}
	if feed := decode[[]agreements.Visit](t, a.do(other, http.MethodGet, "/visits/changes", "")); len(feed) != 0 {
		t.Errorf("feed %d", len(feed))
	}
	day := "/visits?from=2027-01-01T00:00:00Z&until=2027-02-01T00:00:00Z"
	if list := decode[[]agreements.Visit](t, a.do(other, http.MethodGet, day, "")); len(list) != 0 {
		t.Errorf("visits %d", len(list))
	}
	if list := decode[[]agreements.Visit](t, a.do(owner, http.MethodGet, day+"&unassigned=true", "")); len(list) != 2 {
		t.Errorf("owner's unassigned visits %d", len(list))
	}
	// An ID is unique in its workspace: another making one with the same ID makes its own, never reaching the first's.
	if rec := a.do(other, http.MethodPost, "/agreements", quarterly(ag.ID.String())); rec.Code != http.StatusCreated {
		t.Errorf("another's ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(owner, http.MethodGet, "/agreements/"+ag.ID.String(), ""); rec.Code != http.StatusOK ||
		decode[agreements.Agreement](t, rec).Version != ag.Version {
		t.Errorf("the first workspace's, after another made one with its ID: %d %s", rec.Code, rec.Body)
	}
}

// Another service makes an agreement through the client, in the workspace it names: as the public create makes one,
// its ID sent again the same agreement, and in that workspace alone.
func TestCreationsThroughTheClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	client := agreementsclient.New(rpc.InProcess("agreements", a.svc.Internal(), servicetoken.Ephemeral()))
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	id := typeid.AgreementID(uuid.NewV7())
	in := agreementsclient.Creation{Workspace: typeid.WorkspaceID(tenant), Agreement: agreementsclient.NewAgreement{
		ID: id, Customer: agreementsclient.Customer{Name: "Sample Customer"},
		Address: agreementsclient.Address{Country: "US", Lines: []string{"1 Example Way"}, Locality: "Newark",
			Region: "DE", PostalCode: "19711"},
		Service: agreementsclient.Service{Name: "Seasonal visit", DurationSeconds: 3600},
		Recurrence: recurrence.Rule{Rule: "FREQ=MONTHLY;INTERVAL=3", Starts: "2027-02-01T09:00:00",
			Zone: "America/New_York", Exclusions: []string{}, Additions: []string{}},
		Initial: &agreementsclient.Initial{
			At:    agreementsclient.LocalTime{Local: "2027-01-12T09:00:00", Zone: "America/New_York"},
			Price: agreementsclient.Amount{Amount: 8900, Currency: "USD"}},
		Price: agreementsclient.Price{Amount: 12900, Currency: "USD", Per: "visit"},
		Notes: "From quote Q-0001."}}
	ctx := context.Background()
	made, err := client.Create(ctx, in)
	if err != nil || made.ID != id {
		t.Fatalf("made %v: %v", made.ID, err)
	}
	if again, err := client.Create(ctx, in); err != nil || again.ID != id {
		t.Errorf("made again: %v %v", again.ID, err)
	}
	rec := a.do(tenant, http.MethodGet, "/agreements/"+id.String(), "")
	ag := decode[agreements.Agreement](t, rec)
	if rec.Code != http.StatusOK || ag.Notes != "From quote Q-0001." {
		t.Errorf("read back: %d %s", rec.Code, rec.Body)
	}
	if got := len(a.visits(tenant, ag)); got < 2 {
		t.Errorf("%d visits made, want the initial and the recurring", got)
	}
	if rec := a.do(other, http.MethodGet, "/agreements/"+id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("from another workspace: %d", rec.Code)
	}
	changed := in
	changed.Agreement.Price.Amount = 1
	if _, err := client.Create(ctx, changed); !errors.Is(err, agreementsclient.ErrTaken) {
		t.Errorf("its ID for another agreement: %v", err)
	}
	invalid := in
	invalid.Agreement.ID = typeid.AgreementID(uuid.NewV7())
	invalid.Agreement.Recurrence.Zone = "Nowhere/Else"
	if _, err := client.Create(ctx, invalid); !errors.Is(err, agreementsclient.ErrInvalid) {
		t.Errorf("an agreement that can't be: %v", err)
	}
}
