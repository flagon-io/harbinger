package scheduling_test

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
	"github.com/flagon-io/harbinger/services/scheduling"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

type api struct {
	t        *testing.T
	mux      *http.ServeMux
	internal http.Handler
	svc      *scheduling.Service
}

func newAPI(t *testing.T) *api {
	t.Helper()
	svc := scheduling.New(nil)
	pool := databasetest.Open(t, migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	mux := http.NewServeMux()
	s := scheduling.New(pool)
	s.Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, mux: mux, internal: s.Internal(), svc: s}
}

func (a *api) serve(h http.Handler, tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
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
	h.ServeHTTP(rec, req)
	return rec
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") {
		path = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	}
	return a.serve(a.mux, tenant, method, path, body, headers...)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
	return v
}

// weekdays is Monday to Friday, 8:00 to 17:00 in Denver (-07:00 in January).
const weekdays = `{"zone":"America/Denver","weekly":{"mon":[{"from":"08:00","to":"17:00"}],"tue":[{"from":"08:00","to":"17:00"}],"wed":[{"from":"08:00","to":"17:00"}],"thu":[{"from":"08:00","to":"17:00"}],"fri":[{"from":"08:00","to":"17:00"}]},"exceptions":[]}`

func (a *api) resource(tenant uuid.UUID, name string) scheduling.Resource {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/resources", `{"name":"`+name+`","calendar":`+weekdays+`}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /resources: %d %s", rec.Code, rec.Body)
	}
	return decode[scheduling.Resource](a.t, rec)
}

func booking(resource typeid.ResourceID, local, duration string) string {
	return `{"resource_id":"` + resource.String() + `","start_at":{"local":"` + local +
		`","zone":"America/Denver"},"duration":` + duration + `,"title":"Furnace tune-up"}`
}

func (a *api) book(tenant uuid.UUID, body string) scheduling.Booking {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/bookings", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /bookings: %d %s", rec.Code, rec.Body)
	}
	return decode[scheduling.Booking](a.t, rec)
}

func TestBookings(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	morgan := a.resource(tenant, "Morgan Hale")

	first := a.book(tenant, booking(morgan.ID, "2027-01-05T09:00:00", "5400"))
	if first.Period.StartAt.Format("15:04Z") != "16:00Z" || first.EndAt.Local != "2027-01-05T10:30:00" ||
		first.Duration != 5400 || first.Version != 1 {
		t.Errorf("the booking: %+v", first)
	}
	// Overlapping Morgan's 9:00 is 409; touching its end isn't.
	if rec := a.do(tenant, http.MethodPost, "/bookings", booking(morgan.ID, "2027-01-05T10:00:00", "3600")); rec.Code != http.StatusConflict {
		t.Errorf("an overlapping booking: %d %s", rec.Code, rec.Body)
	}
	a.book(tenant, booking(morgan.ID, "2027-01-05T10:30:00", "3600"))
	// Another resource at the same time is fine.
	priya := a.resource(tenant, "Priya Nair")
	a.book(tenant, booking(priya.ID, "2027-01-05T09:00:00", "5400"))

	// Moving Tuesday's 9:00 to Thursday at 14:00 keeps its length.
	path := "/bookings/" + first.ID.String()
	rec := a.do(tenant, http.MethodPatch, path, `{"start_at":{"local":"2027-01-07T14:00:00","zone":"America/Denver"}}`, "If-Match", `"1"`)
	moved := decode[scheduling.Booking](t, rec)
	if rec.Code != http.StatusOK || moved.EndAt.Local != "2027-01-07T15:30:00" || moved.Version != 2 {
		t.Errorf("a move: %d %s", rec.Code, rec.Body)
	}
	// Onto Priya's booking: 409, and nothing changes.
	if rec := a.do(tenant, http.MethodPatch, path, `{"resource_id":"`+priya.ID.String()+`","start_at":{"local":"2027-01-05T09:30:00","zone":"America/Denver"}}`); rec.Code != http.StatusConflict {
		t.Errorf("a move onto another booking: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodPatch, path, `{"title":"x"}`, "If-Match", `"1"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale move: %d", rec.Code)
	}

	// Thursday's bookings, Morgan's alone.
	thursday := "/bookings?from=2027-01-07T07:00:00Z&to=2027-01-08T07:00:00Z&resource_id=" + morgan.ID.String()
	if list := decode[[]scheduling.Booking](t, a.do(tenant, http.MethodGet, thursday, "")); len(list) != 1 || list[0].ID != first.ID {
		t.Errorf("Thursday's: %+v", list)
	}

	// A resource with bookings to come can't be deleted.
	if rec := a.do(tenant, http.MethodDelete, "/resources/"+morgan.ID.String(), ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting a booked resource: %d", rec.Code)
	}
	// Cancelling frees the time.
	if rec := a.do(tenant, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
		t.Errorf("cancel: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
		t.Errorf("cancel again: %d", rec.Code)
	}
	a.book(tenant, booking(morgan.ID, "2027-01-07T14:00:00", "5400"))
}

func TestBookingsRefuse(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	r := a.resource(tenant, "Diego Alvarez")
	for name, body := range map[string]string{
		"no end":           `{"resource_id":"` + r.ID.String() + `","start_at":{"local":"2027-01-05T09:00:00","zone":"America/Denver"}}`,
		"an unknown zone":  `{"resource_id":"` + r.ID.String() + `","start_at":{"local":"2027-01-05T09:00:00","zone":"Mars/Base"},"duration":3600}`,
		"an offset":        `{"resource_id":"` + r.ID.String() + `","start_at":{"local":"2027-01-05T09:00:00-07:00","zone":"America/Denver"},"duration":3600}`,
		"two zones":        `{"resource_id":"` + r.ID.String() + `","start_at":{"local":"2027-01-05T09:00:00","zone":"America/Denver"},"end_at":{"local":"2027-01-05T10:00:00","zone":"UTC"}}`,
		"an end before":    `{"resource_id":"` + r.ID.String() + `","start_at":{"local":"2027-01-05T09:00:00","zone":"America/Denver"},"end_at":{"local":"2027-01-05T08:00:00","zone":"America/Denver"}}`,
		"no such resource": booking(typeid.ResourceID(uuid.NewV7()), "2027-01-05T09:00:00", "3600"),
		"a bad subject":    `{"resource_id":"` + r.ID.String() + `","start_at":{"local":"2027-01-05T09:00:00","zone":"America/Denver"},"duration":3600,"subject":{"object":"Job","id":"x"}}`,
	} {
		if rec := a.do(tenant, http.MethodPost, "/bookings", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	bad := `{"name":"x","calendar":{"zone":"America/Denver","weekly":{"monday":[]},"exceptions":[]}}`
	if rec := a.do(tenant, http.MethodPost, "/resources", bad); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a calendar with a day that isn't: %d", rec.Code)
	}
}

func TestOpenSlots(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	morgan := a.resource(tenant, "Morgan Hale")
	a.book(tenant, booking(morgan.ID, "2027-01-05T08:30:00", "7200")) // 8:30 to 10:30
	// Tuesday from 8:00 to 12:00 in Denver, 90 minutes on the half hour: 8:00 to 8:30 is too short, and 10:30 to 12:00
	// is the one slot left.
	rec := a.do(tenant, http.MethodGet, "/open-slots?from=2027-01-05T15:00:00Z&to=2027-01-05T19:00:00Z&duration=5400&step=1800", "")
	slots := decode[[]scheduling.Slot](t, rec)
	if rec.Code != http.StatusOK || len(slots) != 1 || slots[0].StartAt.Local != "2027-01-05T10:30:00" ||
		slots[0].EndAt.Local != "2027-01-05T12:00:00" || slots[0].ResourceID != morgan.ID {
		t.Errorf("slots: %d %s", rec.Code, rec.Body)
	}
	// An hour, every 15 minutes, all day: 8:00 to 8:30 still too short, then 10:30 to 16:00.
	all := decode[[]scheduling.Slot](t, a.do(tenant, http.MethodGet, "/open-slots?from=2027-01-05T07:00:00Z&to=2027-01-06T07:00:00Z&duration=3600&limit=100", ""))
	if len(all) != 23 || all[0].StartAt.Local != "2027-01-05T10:30:00" || all[22].StartAt.Local != "2027-01-05T16:00:00" {
		t.Errorf("the day's slots: %d, %+v", len(all), all)
	}
	// None on a Sunday.
	if s := decode[[]scheduling.Slot](t, a.do(tenant, http.MethodGet, "/open-slots?from=2027-01-03T07:00:00Z&to=2027-01-04T07:00:00Z&duration=3600", "")); len(s) != 0 {
		t.Errorf("Sunday's: %+v", s)
	}
}

func TestAnotherWorkspacesScheduleIsNotFound(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	r := a.resource(owner, "Tess Okafor")
	b := a.book(owner, booking(r.ID, "2027-01-05T09:00:00", "3600"))
	if rec := a.do(other, http.MethodGet, "/resources/"+r.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another's resource: %d", rec.Code)
	}
	if rec := a.do(other, http.MethodGet, "/bookings/"+b.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another's booking: %d", rec.Code)
	}
	if rec := a.do(other, http.MethodPatch, "/bookings/"+b.ID.String(), `{"title":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("moving another's booking: %d", rec.Code)
	}
	if rec := a.do(other, http.MethodPost, "/bookings", booking(r.ID, "2027-01-06T09:00:00", "3600")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("booking another's resource: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]scheduling.Booking](t, a.do(other, http.MethodGet, "/bookings", "")); len(list) != 0 {
		t.Errorf("another's bookings: %+v", list)
	}
	if s := decode[[]scheduling.Slot](t, a.do(other, http.MethodGet, "/open-slots?from=2027-01-05T15:00:00Z&to=2027-01-05T23:00:00Z&duration=3600&resource_id="+r.ID.String(), "")); len(s) != 0 {
		t.Errorf("another's slots: %+v", s)
	}
	if feed := decode[[]scheduling.BookingChange](t, a.do(other, http.MethodGet, "/bookings/changes", "")); len(feed) != 0 {
		t.Errorf("another's feed: %+v", feed)
	}
	if rec := a.do(other, http.MethodDelete, "/bookings/"+b.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("cancelling another's: %d", rec.Code)
	}
	if rec := a.do(owner, http.MethodGet, "/bookings/"+b.ID.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the owner's booking after: %d", rec.Code)
	}
}

func TestBookingsOffline(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	r := a.resource(tenant, "Morgan Hale")
	id := typeid.BookingID(uuid.NewV7())
	body := strings.Replace(booking(r.ID, "2027-01-05T09:00:00", "3600"), "{", `{"id":"`+id.String()+`",`, 1)
	a.book(tenant, body)
	if rec := a.do(tenant, http.MethodPost, "/bookings", body); rec.Code != http.StatusOK {
		t.Errorf("a create sent again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(tenant, http.MethodPost, "/bookings", strings.Replace(body, "3600", "7200", 1)); rec.Code != http.StatusConflict {
		t.Errorf("the same ID, another body: %d", rec.Code)
	}
	if rec := a.do(tenant, http.MethodDelete, "/bookings/"+id.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d", rec.Code)
	}
	// A change shows in a feed once every transaction older than it has finished: other tests' share the database.
	var feed []scheduling.BookingChange
	for range 50 {
		if feed = decode[[]scheduling.BookingChange](t, a.do(tenant, http.MethodGet, "/bookings/changes", "")); len(feed) == 1 &&
			feed[0].DeletedAt != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(feed) != 1 || feed[0].ID != id || feed[0].DeletedAt == nil || feed[0].Version != 2 {
		t.Errorf("the feed: %+v", feed)
	}
	if res := decode[[]scheduling.ResourceChange](t, a.do(tenant, http.MethodGet, "/resources/changes", "")); len(res) != 1 {
		t.Errorf("the resources' feed: %+v", res)
	}
}

// Another service books through the internal endpoints, as its client calls them.
func TestInternal(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant := databasetest.NewTenant()
	r := a.resource(tenant, "Morgan Hale")
	id := typeid.BookingID(uuid.NewV7())
	in := `{"id":"` + id.String() + `","resource_id":"` + r.ID.String() +
		`","start_at":{"local":"2027-01-05T09:00:00","zone":"America/Denver"},"duration":3600,"title":"Job","subject":{"object":"fieldservice.job","id":"job_01kc54x3swfmn9p7jcbnq7z2mv"}}`
	for range 2 { // idempotent
		rec := a.serve(a.internal, tenant, http.MethodPost, schedulingclient.BookingsPath, in)
		if b := decode[schedulingclient.Booking](t, rec); rec.Code != http.StatusOK || b.ID != id {
			t.Fatalf("book: %d %s", rec.Code, rec.Body)
		}
	}
	got := decode[scheduling.Booking](t, a.do(tenant, http.MethodGet, "/bookings/"+id.String(), ""))
	if got.Subject == nil || got.Subject.ID != "job_01kc54x3swfmn9p7jcbnq7z2mv" {
		t.Errorf("its subject: %+v", got.Subject)
	}
	move := `{"id":"` + id.String() + `","start_at":{"local":"2027-01-06T13:00:00","zone":"America/Denver"}}`
	rec := a.serve(a.internal, tenant, http.MethodPost, schedulingclient.BookingMovesPath, move)
	if b := decode[schedulingclient.Booking](t, rec); rec.Code != http.StatusOK || b.EndAt.Local != "2027-01-06T14:00:00" {
		t.Errorf("move: %d %s", rec.Code, rec.Body)
	}
	other := `{"id":"` + typeid.BookingID(uuid.NewV7()).String() + `","resource_id":"` + r.ID.String() +
		`","start_at":{"local":"2027-01-06T13:30:00","zone":"America/Denver"},"duration":3600}`
	if rec := a.serve(a.internal, tenant, http.MethodPost, schedulingclient.BookingsPath, other); rec.Code != http.StatusConflict {
		t.Errorf("an overlapping book: %d", rec.Code)
	}
	lookup := `{"ids":["` + r.ID.String() + `"]}`
	rec = a.serve(a.internal, tenant, http.MethodPost, schedulingclient.ResourceLookupsPath, lookup)
	if res := decode[schedulingclient.Resources](t, rec); len(res.Resources) != 1 || res.Resources[0].Zone != "America/Denver" {
		t.Errorf("resource lookup: %s", rec.Body)
	}
	cancel := `{"id":"` + id.String() + `"}`
	if rec := a.serve(a.internal, tenant, http.MethodPost, schedulingclient.BookingCancellationsPath, cancel); rec.Code != http.StatusNoContent {
		t.Errorf("cancel: %d", rec.Code)
	}
}

// A resource's skills, licenses and home are written and changed through the API; a day's roster, as route planning
// asks for it through the client, gives each active resource its skills that day (a license only while it's valid),
// its home and its open hours, and a closed date none. Another workspace's are never on it.
func TestResourceAbilitiesAndRoster(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	member := typeid.UserID(uuid.NewV7())
	split := `{"zone":"America/Denver","weekly":{"tue":[{"from":"08:00","to":"12:00"},{"from":"12:30","to":"17:00"}]},` +
		`"exceptions":[{"on":"2027-01-12","hours":[]}]}`
	rec := a.do(tenant, http.MethodPost, "/resources", `{"name":"Morgan Hale","user_id":"`+member.String()+
		`","calendar":`+split+`,"skills":["ladder","ladder"," lift_certified "],"licenses":[{"skill":"restricted_use",`+
		`"number":"RU-204817","valid_from":"2026-01-01","valid_until":"2027-01-31"}],"home":{"longitude":-104.99,"latitude":39.74}}`)
	r := decode[scheduling.Resource](t, rec)
	if rec.Code != http.StatusCreated || len(r.Skills) != 2 || r.Skills[1] != "lift_certified" || len(r.Licenses) != 1 ||
		r.Licenses[0].Number != "RU-204817" || r.Home == nil || r.Home.Latitude != 39.74 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	for name, body := range map[string]string{
		"a skill with a space":    `{"skills":["two words"]}`,
		"a license ending early":  `{"licenses":[{"skill":"x","number":"1","valid_from":"2027-01-01","valid_until":"2026-01-01"}]}`,
		"a license with no start": `{"licenses":[{"skill":"x","number":"1","valid_from":"soon"}]}`,
		"a license with no skill": `{"licenses":[{"skill":"","number":"1","valid_from":"2027-01-01"}]}`,
	} {
		if rec := a.do(tenant, http.MethodPatch, "/resources/"+r.ID.String(), body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	theirs := a.resource(other, "Theirs") // another workspace's, never on ours
	roster := func(day string, resources ...typeid.ResourceID) schedulingclient.Roster {
		t.Helper()
		loc, _ := time.LoadLocation("America/Denver")
		d, _ := time.ParseInLocation(time.DateOnly, day, loc)
		body, _ := json.Marshal(schedulingclient.RosterQuery{UserIDs: []typeid.UserID{member}, ResourceIDs: resources,
			Day: day, From: d, Until: d.AddDate(0, 0, 1)})
		rec := a.serve(a.internal, tenant, http.MethodPost, schedulingclient.RosterPath, string(body))
		if rec.Code != http.StatusOK {
			t.Fatalf("roster %s: %d %s", day, rec.Code, rec.Body)
		}
		return decode[schedulingclient.Roster](t, rec)
	}
	got := roster("2027-01-05", theirs.ID).Resources
	if len(got) != 1 || got[0].ID != r.ID || got[0].Home == nil || len(got[0].Open) != 2 ||
		!got[0].Open[0].Start.Equal(time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC)) ||
		!got[0].Open[1].Start.Equal(time.Date(2027, 1, 5, 19, 30, 0, 0, time.UTC)) ||
		strings.Join(got[0].Skills, ",") != "ladder,lift_certified,restricted_use" {
		t.Errorf("a working Tuesday: %+v", got)
	}
	if got := roster("2027-01-12").Resources; len(got) != 1 || len(got[0].Open) != 0 {
		t.Errorf("a closed Tuesday: %+v, want no open hours", got)
	}
	if got := roster("2027-02-02").Resources; len(got) != 1 || strings.Join(got[0].Skills, ",") != "ladder,lift_certified" {
		t.Errorf("after the license ran out: %+v", got)
	}
	rec = a.do(tenant, http.MethodPatch, "/resources/"+r.ID.String(), `{"home":null,"skills":null,"active":false}`)
	if p := decode[scheduling.Resource](t, rec); rec.Code != http.StatusOK || p.Home != nil || len(p.Skills) != 0 ||
		len(p.Licenses) != 1 {
		t.Errorf("clearing: %d %s", rec.Code, rec.Body)
	}
	if got := roster("2027-01-05").Resources; len(got) != 0 {
		t.Errorf("an inactive resource is on the roster: %+v", got)
	}
}

// One object's bookings starting in a span, through the client, in its workspace alone.
func TestSubjectBookings(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	job := func(local string) string {
		return `,"start_at":{"local":"` + local + `","zone":"America/Denver"},"duration":3600,` +
			`"subject":{"object":"fieldservice.job","id":"` + typeid.JobID(uuid.NewV7()).String() + `"}}`
	}
	for _, ws := range []uuid.UUID{tenant, other} {
		r := a.resource(ws, "Morgan Hale")
		a.book(ws, `{"resource_id":"`+r.ID.String()+`"`+job("2027-01-05T09:00:00"))
		a.book(ws, booking(r.ID, "2027-01-05T11:00:00", "3600")) // for nothing
		a.book(ws, `{"resource_id":"`+r.ID.String()+`"`+job("2027-01-06T09:00:00"))
	}
	from := time.Date(2027, 1, 5, 7, 0, 0, 0, time.UTC)
	body, _ := json.Marshal(schedulingclient.SubjectBookingsQuery{Object: "fieldservice.job", From: from,
		Until: from.AddDate(0, 0, 1)})
	rec := a.serve(a.internal, tenant, http.MethodPost, schedulingclient.SubjectBookingsPath, string(body))
	got := decode[schedulingclient.Bookings](t, rec)
	if rec.Code != http.StatusOK || len(got.Bookings) != 1 || got.Bookings[0].Subject == nil ||
		got.Bookings[0].Subject.Object != "fieldservice.job" {
		t.Errorf("the day's jobs' bookings: %d %s", rec.Code, rec.Body)
	}
}
