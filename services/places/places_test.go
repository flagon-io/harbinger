package places_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/places"
	placesclient "github.com/flagon-io/harbinger/services/places/client"
)

// api is the places service's routes and its client, on a geocoder of the test's own, at a time the test sets.
type api struct {
	t      *testing.T
	svc    *places.Service
	mux    *http.ServeMux
	client *placesclient.Client
	coder  *geo.Fake
	mu     sync.Mutex
	now    time.Time
}

func newAPI(t *testing.T, coder *geo.Fake) *api {
	t.Helper()
	pool := databasetest.Open(t, jobs.Migrations(places.Name),
		migrate.Source{Schema: places.Name, FS: places.New(nil).Migrations()})
	a := &api{t: t, mux: http.NewServeMux(), coder: coder, now: time.Now().UTC()}
	a.svc = places.New(pool).WithClock(a.clock)
	if coder != nil {
		a.svc.WithGeocoder(coder)
	}
	a.svc.Register(httpapi.New(a.mux, "", config.Sites{}))
	a.client = placesclient.New(rpc.InProcess("places", a.svc.Internal(), servicetoken.Ephemeral()))
	return a
}

func (a *api) clock() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.now
}

func (a *api) advance(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.now = a.now.Add(d)
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...http.Header) *httptest.ResponseRecorder {
	a.t.Helper()
	path = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for _, h := range headers {
		maps.Copy(req.Header, h)
	}
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func (a *api) add(tenant uuid.UUID, body string, want int) places.Address {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/addresses", body)
	if rec.Code != want {
		a.t.Fatalf("POST /addresses %s: %d %s", body, rec.Code, rec.Body)
	}
	var out places.Address
	decode(a.t, rec, &out)
	return out
}

func (a *api) get(tenant uuid.UUID, id typeid.AddressID) places.Address {
	a.t.Helper()
	rec := a.do(tenant, http.MethodGet, "/addresses/"+id.String(), "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}
	var out places.Address
	decode(a.t, rec, &out)
	return out
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%d %q: %v", rec.Code, rec.Body, err)
	}
}

const kingStreet = `{"country":"us","lines":["  1000 North King Street "],"unit":"Suite 200","locality":"Wilmington","region":"DE","postal_code":"19801"}`

// One address per place in a workspace, however it's written; another workspace's is its own, and 404 here.
func TestAddressesByMatchKey(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{})
	one, two := databasetest.NewTenant(), databasetest.NewTenant()

	first := a.add(one, kingStreet, http.StatusCreated)
	if first.Country != "US" || first.Lines[0] != "1000 North King Street" || first.Unit == nil || *first.Unit != "Suite 200" ||
		first.Version < 1 {
		t.Errorf("added %+v", first)
	}
	// The seed geocode, in the request: the building, the radius it allows, and the zone there.
	if first.Location == nil || first.Location.Precision != "rooftop" || first.Location.Source != "fake" ||
		first.PinRadiusMetres != 50 || first.Zone == nil || *first.Zone != "America/New_York" ||
		first.Validation != "validated" || first.PlaceRef == nil || first.Standardized == nil {
		t.Fatalf("placed %+v", first)
	}
	calls := a.coder.Calls()
	again := a.add(one, `{"country":"US","lines":["1000 N. King St."],"unit":"Ste 200"}`, http.StatusOK)
	if again.ID != first.ID || a.coder.Calls() != calls {
		t.Errorf("the same place written another way: %s, not %s (%d geocodes)", again.ID, first.ID, a.coder.Calls()-calls)
	}
	// Another unit is another address.
	if other := a.add(one, `{"country":"US","lines":["1000 N King St"],"unit":"Suite 300"}`, http.StatusCreated); other.ID == first.ID {
		t.Error("another unit, the same address")
	}
	// The other workspace's is its own, and this one's is 404 there.
	theirs := a.add(two, kingStreet, http.StatusCreated)
	if theirs.ID == first.ID {
		t.Error("two workspaces share an address")
	}
	if rec := a.do(two, http.MethodGet, "/addresses/"+first.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's: %d", rec.Code)
	}
	if rec := a.do(two, http.MethodGet, "/addresses/"+first.ID.String()+"/geocodes", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's geocodes: %d", rec.Code)
	}
	var listed []places.Address
	decode(t, a.do(two, http.MethodGet, "/addresses", ""), &listed)
	if len(listed) != 1 || listed[0].ID != theirs.ID {
		t.Errorf("their list: %+v", listed)
	}

	// Two saving one new place at once end up on one row.
	var wg sync.WaitGroup
	ids := make([]typeid.AddressID, 8)
	for i := range ids {
		wg.Go(func() {
			got, err := a.client.Resolve(context.Background(), one, placesclient.Entered{Country: "US",
				Lines: []string{"220 South Main Street"}, Locality: "Newark"}, nil)
			if err != nil {
				t.Error(err)
			}
			ids[i] = got.ID
		})
	}
	wg.Wait()
	for _, id := range ids[1:] {
		if id != ids[0] {
			t.Fatalf("concurrent resolves: %v", ids)
		}
	}

	// A client's ID: kept for a new address; another's ID is 409.
	mine := typeid.AddressID(uuid.NewV7())
	made := a.add(one, `{"id":"`+mine.String()+`","country":"US","lines":["5500 Limestone Rd"]}`, http.StatusCreated)
	if made.ID != mine {
		t.Errorf("client ID %s, got %s", mine, made.ID)
	}
	if rec := a.do(one, http.MethodPost, "/addresses", `{"id":"`+mine.String()+`","country":"US","lines":["1 Other Rd"]}`); rec.Code != http.StatusConflict {
		t.Errorf("an ID taken: %d %s", rec.Code, rec.Body)
	}
	// Bad addresses are 422.
	for _, bad := range []string{`{"country":"USA","lines":["1 Main St"]}`, `{"country":"US","lines":[" "]}`,
		`{"country":"US","lines":[]}`} {
		if rec := a.do(one, http.MethodPost, "/addresses", bad); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	// An Idempotency-Key: a retry answers the first answer.
	key := http.Header{"Idempotency-Key": {uuid.NewV7().String()}}
	r1 := a.do(one, http.MethodPost, "/addresses", `{"country":"US","lines":["7234 Lancaster Pike"]}`, key)
	r2 := a.do(one, http.MethodPost, "/addresses", `{"country":"US","lines":["7234 Lancaster Pike"]}`, key)
	if r1.Code != http.StatusCreated || r2.Code != http.StatusCreated || r1.Body.String() != r2.Body.String() {
		t.Errorf("retried: %d %d", r1.Code, r2.Code)
	}
}

// Precision and source: a street-level seed allows a wider pin, an address no geocoder knows is placed by a person and
// asserted, a person's pin wins over a provider's, and a pin where a provider placed it already is refused unless on
// site.
func TestPrecisionAndSource(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{})
	ws := databasetest.NewTenant()

	street := a.add(ws, `{"country":"US","lines":["12 Elm Street"],"postal_code":"19801"}`, http.StatusCreated)
	if street.Location == nil || street.Location.Precision != "street" || street.PinRadiusMetres != 300 {
		t.Errorf("street %+v", street)
	}

	// New construction: nothing knows it, so no point, until a person pins it.
	fresh := a.add(ws, `{"country":"US","lines":["0 Newbuild Way"],"locality":"Bear","region":"DE"}`, http.StatusCreated)
	if fresh.Location != nil || fresh.Validation != "unvalidated" || fresh.PinRadiusMetres != 0 {
		t.Fatalf("unknown %+v", fresh)
	}
	rec := a.do(ws, http.MethodPatch, "/addresses/"+fresh.ID.String(), `{"pin":{"latitude":39.6301234567,"longitude":-75.6588}}`,
		http.Header{"If-Match": {httpapi.VersionTag(fresh.Version)}})
	var pinned places.Address
	decode(t, rec, &pinned)
	if rec.Code != http.StatusOK || pinned.Location == nil || pinned.Location.Source != "person_pin" ||
		pinned.Location.Point.Latitude != 39.630123 || pinned.Validation != "customer_asserted" ||
		pinned.Zone == nil || *pinned.Zone != "America/New_York" || pinned.Version != fresh.Version+1 {
		t.Fatalf("pinned: %d %+v", rec.Code, pinned)
	}
	// The job asks again: still unknown, still asserted, the pin kept.
	if err := a.svc.Geocode(tenancy.WithTenant(context.Background(), ws), fresh.ID.UUID(), false); err != nil {
		t.Fatal(err)
	}
	if got := a.get(ws, fresh.ID); got.Location == nil || got.Location.Source != "person_pin" ||
		got.Validation != "customer_asserted" {
		t.Errorf("after the job: %+v", got)
	}

	// A pin where a geocoder placed it is the use's, not the address's, unless a person there confirms it.
	if rec := a.do(ws, http.MethodPatch, "/addresses/"+street.ID.String(), `{"pin":{"latitude":39.7,"longitude":-75.6}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("pin over a geocode: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(ws, http.MethodPatch, "/addresses/"+street.ID.String(),
		`{"pin":{"latitude":39.70,"longitude":-75.60},"on_site":true}`)
	var confirmed places.Address
	decode(t, rec, &confirmed)
	if rec.Code != http.StatusOK || confirmed.Location.Source != "person_pin" || confirmed.Location.Precision != "rooftop" ||
		confirmed.Location.Point != (places.Point{Latitude: 39.7, Longitude: -75.6}) {
		t.Errorf("on site: %d %+v", rec.Code, confirmed)
	}
	// Its observations: the pin and the geocoder's, newest first.
	var obs []places.Geocode
	decode(t, a.do(ws, http.MethodGet, "/addresses/"+street.ID.String()+"/geocodes", ""), &obs)
	if len(obs) != 2 || obs[0].Source != "person_pin" || obs[1].Source != "fake" || !obs[1].Keepable {
		t.Errorf("observations %+v", obs)
	}
	// A stale If-Match is 412.
	if rec := a.do(ws, http.MethodPatch, "/addresses/"+street.ID.String(), `{"pin":{"latitude":39.7,"longitude":-75.6},"on_site":true}`,
		http.Header{"If-Match": {`"1"`}}); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("stale: %d", rec.Code)
	}

	// The client checks a use's entrance pin against its address's radius.
	found, err := a.client.Lookup(context.Background(), ws, []uuid.UUID{fresh.ID.UUID(), street.ID.UUID()})
	if err != nil || len(found) != 2 {
		t.Fatalf("lookup %v %v", found, err)
	}
	near := geo.Point{Latitude: 39.7002, Longitude: -75.6}
	if err := found[street.ID.UUID()].CheckPin(near); err != nil {
		t.Errorf("a pin 22 m away: %v", err)
	}
	if err := found[street.ID.UUID()].CheckPin(geo.Point{Latitude: 39.71, Longitude: -75.6}); !errors.Is(err, placesclient.ErrPinTooFar) {
		t.Errorf("a pin 1 km away: %v", err)
	}
	// Another workspace's lookup finds nothing.
	if other, err := a.client.Lookup(context.Background(), databasetest.NewTenant(), []uuid.UUID{street.ID.UUID()}); err != nil || len(other) != 0 {
		t.Errorf("another workspace's lookup: %v %v", other, err)
	}

	// The geocoder changing the postal code wants a person's review; overriding it keeps theirs.
	review := a.add(ws, `{"country":"US","lines":["1000 N King St"],"postal_code":"19899"}`, http.StatusCreated)
	if review.Validation != "needs_review" || review.Standardized == nil || review.Standardized.Address.PostalCode == nil ||
		*review.Standardized.Address.PostalCode != "19801" {
		t.Fatalf("review %+v", review)
	}
	rec = a.do(ws, http.MethodPatch, "/addresses/"+review.ID.String(), `{"validation":"overridden"}`)
	var kept places.Address
	decode(t, rec, &kept)
	if rec.Code != http.StatusOK || kept.Validation != "overridden" {
		t.Errorf("overridden: %d %+v", rec.Code, kept)
	}
	if rec := a.do(ws, http.MethodPatch, "/addresses/"+street.ID.String(), `{"validation":"overridden"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("overriding a validated one: %d", rec.Code)
	}
}

// A geocoder that doesn't answer leaves the address to the job, which places it once it does; the job works out the
// jurisdictions at the point, apart from the postal locality.
func TestTheJobPlacesWhatTheRequestCouldnt(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{})
	ws := databasetest.NewTenant()
	ctx := tenancy.WithTenant(context.Background(), ws)
	down := a.add(ws, `{"country":"US","lines":["500 Down Rd"]}`, http.StatusCreated)
	if down.Location != nil || down.Validation != "unvalidated" {
		t.Fatalf("down %+v", down)
	}
	if err := a.svc.Geocode(ctx, down.ID.UUID(), false); !errors.Is(err, geo.ErrUnavailable) {
		t.Errorf("still down: %v", err)
	}
	known := a.add(ws, `{"country":"US","lines":["1000 N King St"],"locality":"Wilmington"}`, http.StatusCreated)
	if known.Jurisdiction != nil {
		t.Errorf("jurisdiction before the job: %+v", known.Jurisdiction)
	}
	if err := a.svc.Geocode(ctx, known.ID.UUID(), true); err != nil {
		t.Fatal(err)
	}
	got := a.get(ws, known.ID)
	if got.Jurisdiction == nil || got.Jurisdiction.County != "New Castle County" || got.Jurisdiction.Region != "DE" ||
		got.Jurisdiction.Municipality != "Wilmington" {
		t.Errorf("jurisdiction %+v", got.Jurisdiction)
	}
	// Placing it again learns nothing new, and bumps no version.
	if err := a.svc.Geocode(ctx, known.ID.UUID(), true); err != nil {
		t.Fatal(err)
	}
	if again := a.get(ws, known.ID); again.Version != got.Version {
		t.Errorf("version %d, then %d", got.Version, again.Version)
	}
}

// With no geocoder, addresses are kept as entered, and people's pins place them.
func TestNoGeocoder(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := databasetest.NewTenant()
	addr := a.add(ws, kingStreet, http.StatusCreated)
	if addr.Location != nil || addr.Validation != "unvalidated" {
		t.Errorf("%+v", addr)
	}
	var s places.Suggestions
	decode(t, a.do(ws, http.MethodGet, "/address-suggestions?q=1000+King", ""), &s)
	if s.Suggestions == nil || len(s.Suggestions) != 0 || s.Attribution != "" {
		t.Errorf("suggestions %+v", s)
	}
}

// A license that lets a point be kept 30 days: the point is never the stored one, and the upkeep deletes it and its
// standardized form once the days are up.
func TestLicenseExpiry(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{Keep: geo.Retention{Days: 30}})
	ws := databasetest.NewTenant()
	ctx := tenancy.WithTenant(context.Background(), ws)
	addr := a.add(ws, kingStreet, http.StatusCreated)
	if addr.Location != nil || addr.Standardized == nil || addr.Standardized.Until == nil || addr.PlaceRef == nil {
		t.Fatalf("a 30-day answer: %+v", addr)
	}
	var obs []places.Geocode
	decode(t, a.do(ws, http.MethodGet, "/addresses/"+addr.ID.String()+"/geocodes", ""), &obs)
	if len(obs) != 1 || obs[0].Keepable || obs[0].KeepUntil == nil {
		t.Fatalf("observations %+v", obs)
	}
	// A day early, everything stays.
	a.advance(29 * 24 * time.Hour)
	if err := a.svc.Upkeep(ctx); err != nil {
		t.Fatal(err)
	}
	if got := a.get(ws, addr.ID); got.Standardized == nil {
		t.Error("deleted early")
	}
	a.advance(2 * 24 * time.Hour)
	if err := a.svc.Upkeep(ctx); err != nil {
		t.Fatal(err)
	}
	got := a.get(ws, addr.ID)
	if got.Standardized != nil || got.PlaceRef == nil || got.Lines[0] != "1000 North King Street" {
		t.Errorf("after 31 days: %+v", got)
	}
	decode(t, a.do(ws, http.MethodGet, "/addresses/"+addr.ID.String()+"/geocodes", ""), &obs)
	if len(obs) != 0 {
		t.Errorf("observations kept %+v", obs)
	}
}

// Places in a radius and in a polygon, from the stored points, in the workspace alone.
func TestWithin(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{})
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	wilmington := a.add(ws, `{"country":"US","lines":["1000 N King St"]}`, http.StatusCreated)
	newark := a.add(ws, `{"country":"US","lines":["220 S Main St"]}`, http.StatusCreated)
	a.add(ws, `{"country":"US","lines":["0 Nowhere Ln"]}`, http.StatusCreated) // no point
	a.add(other, `{"country":"US","lines":["1000 N King St"]}`, http.StatusCreated)

	var near []places.Address
	rec := a.do(ws, http.MethodGet, "/addresses?near_latitude=39.7459&near_longitude=-75.5466&within_metres=2000", "")
	decode(t, rec, &near)
	if rec.Code != http.StatusOK || len(near) != 1 || near[0].ID != wilmington.ID {
		t.Errorf("near: %d %+v", rec.Code, near)
	}
	if rec := a.do(ws, http.MethodGet, "/addresses?near_latitude=39.7459", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("half a circle: %d", rec.Code)
	}
	// A box around Newark, and then one around both.
	var in []places.Address
	rec = a.do(ws, http.MethodPost, "/address-searches",
		`{"within":{"type":"Polygon","coordinates":[[[-75.80,39.65],[-75.70,39.65],[-75.70,39.72],[-75.80,39.72],[-75.80,39.65]]]}}`)
	decode(t, rec, &in)
	if rec.Code != http.StatusOK || len(in) != 1 || in[0].ID != newark.ID {
		t.Errorf("polygon: %d %+v", rec.Code, in)
	}
	rec = a.do(ws, http.MethodPost, "/address-searches?limit=1",
		`{"within":{"type":"MultiPolygon","coordinates":[[[[-75.80,39.65],[-75.70,39.65],[-75.70,39.72],[-75.80,39.72],[-75.80,39.65]]],[[[-75.60,39.70],[-75.50,39.70],[-75.50,39.80],[-75.60,39.80],[-75.60,39.70]]]]}}`)
	decode(t, rec, &in)
	if rec.Code != http.StatusOK || len(in) != 1 || rec.Header().Get("Link") == "" {
		t.Errorf("multipolygon's first page: %d %+v %q", rec.Code, in, rec.Header().Get("Link"))
	}
	if rec := a.do(ws, http.MethodPost, "/address-searches", `{"within":{"type":"Point","coordinates":[0,0]}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a point: %d", rec.Code)
	}
	// Through the client, as territories ask.
	found, err := a.client.Within(context.Background(), ws,
		[]byte(`{"type":"Polygon","coordinates":[[[-75.80,39.60],[-75.40,39.60],[-75.40,39.90],[-75.80,39.90],[-75.80,39.60]]]}`))
	if err != nil || len(found) != 2 {
		t.Errorf("within: %+v %v", found, err)
	}
	found, err = a.client.Near(context.Background(), other, geo.Point{Latitude: 39.6837, Longitude: -75.7497}, 1000)
	if err != nil || len(found) != 0 {
		t.Errorf("their Newark: %+v %v", found, err)
	}
}

// Suggestions while typing come from the geocoder, and keep nothing.
func TestSuggestions(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{})
	ws := databasetest.NewTenant()
	var found places.Suggestions
	rec := a.do(ws, http.MethodGet, "/address-suggestions?q=king+wilm&country=US&near_latitude=39.74&near_longitude=-75.55", "")
	decode(t, rec, &found)
	s := found.Suggestions
	if rec.Code != http.StatusOK || len(s) != 1 || s[0].Address.Lines[0] != "1000 N King St" || s[0].Source != "fake" ||
		found.Attribution == "" {
		t.Errorf("%d %+v", rec.Code, found)
	}
	if rec := a.do(ws, http.MethodGet, "/address-suggestions?q=ki", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("too short: %d", rec.Code)
	}
	var listed []places.Address
	decode(t, a.do(ws, http.MethodGet, "/addresses", ""), &listed)
	if len(listed) != 0 {
		t.Errorf("kept %+v", listed)
	}
}

// The changes feed has every address added or placed, in order.
func TestChanges(t *testing.T) {
	t.Parallel()
	a := newAPI(t, &geo.Fake{})
	ws := databasetest.NewTenant()
	first := a.add(ws, `{"country":"US","lines":["1 First St"]}`, http.StatusCreated)
	second := a.add(ws, `{"country":"US","lines":["2 Second St"]}`, http.StatusCreated)
	var feed []places.Address
	rec := a.do(ws, http.MethodGet, "/addresses/changes", "")
	decode(t, rec, &feed)
	if len(feed) != 2 || feed[0].ID != first.ID || feed[1].ID != second.ID || rec.Header().Get("Link") == "" {
		t.Errorf("feed %+v", feed)
	}
}

// The jobs the requests enqueue run from the queue: the jurisdictions arrive, and the workspace's upkeep is scheduled.
func TestQueue(t *testing.T) { //nolint:paralleltest // it runs the queue's due jobs, every test's, and waits for its own
	a := newAPI(t, &geo.Fake{})
	ws := databasetest.NewTenant()
	addr := a.add(ws, `{"country":"US","lines":["7234 Lancaster Pike"],"locality":"Hockessin"}`, http.StatusCreated)
	for range 3 {
		if _, err := a.svc.RunDue(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.get(ws, addr.ID); got.Jurisdiction == nil || got.Jurisdiction.County != "New Castle County" {
		t.Errorf("after the queue: %+v", got.Jurisdiction)
	}
}
