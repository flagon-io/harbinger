package geo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

// One address written many ways is one key; a different number, unit or country is another.
func TestMatchKey(t *testing.T) {
	t.Parallel()
	base := Address{Country: "us", Lines: []string{"1000 North King Street"}, Unit: "Suite 200", Locality: "Wilmington"}
	same := []Address{
		{Country: "US", Lines: []string{"1000 N. King St."}, Unit: "Ste 200"},
		{Country: " US ", Lines: []string{"  1000  n king  ST ", ""}, Unit: "ste. 200", PostalCode: "19801"},
		{Country: "US", Lines: []string{"1000 N King St"}, Unit: "Ste. #200"},
	}
	want := MatchKey(base)
	if want != "us:1000 n king st ste 200" {
		t.Errorf("key %q", want)
	}
	for _, a := range same {
		if got := MatchKey(a); got != want {
			t.Errorf("MatchKey(%+v) = %q, want %q", a, got, want)
		}
	}
	for _, a := range []Address{
		{Country: "US", Lines: []string{"1002 N King St"}, Unit: "Suite 200"},
		{Country: "US", Lines: []string{"1000 N King St"}, Unit: "Suite 201"},
		{Country: "US", Lines: []string{"1000 N King St"}},
		{Country: "CA", Lines: []string{"1000 N King St"}, Unit: "Suite 200"},
	} {
		if MatchKey(a) == want {
			t.Errorf("MatchKey(%+v) matched %q", a, want)
		}
	}
	// A bare unit number says it's a unit.
	if a, b := MatchKey(Address{Country: "US", Lines: []string{"1 Main St"}, Unit: "4"}),
		MatchKey(Address{Country: "US", Lines: []string{"1 Main St"}, Unit: "Unit 4"}); a != b {
		t.Errorf("%q and %q", a, b)
	}
	// Decomposed and composed accents are one.
	if MatchKey(Address{Country: "FR", Lines: []string{"5 Rue de l'Église"}}) !=
		MatchKey(Address{Country: "FR", Lines: []string{"5 rue de l’Église"}}) {
		t.Error("NFC: accents differ")
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	a := Normalize(Address{Country: "us", Lines: []string{"  1  Main   St ", " ", "Floor 2"}, Locality: " Newark "})
	if a.Country != "US" || len(a.Lines) != 2 || a.Lines[0] != "1 Main St" || a.Locality != "Newark" {
		t.Errorf("%+v", a)
	}
}

// A pin moves within a radius sized by its address's precision, and anywhere around a point too coarse to hold one.
func TestCheckPin(t *testing.T) {
	t.Parallel()
	at := Point{Latitude: 39.7459, Longitude: -75.5466}
	near := Point{Latitude: 39.7462, Longitude: -75.5466} // about 33 metres north
	far := Point{Latitude: 39.7480, Longitude: -75.5466}  // about 233 metres north
	if d := Distance(at, near); d < 30 || d > 36 {
		t.Errorf("distance %f", d)
	}
	for _, c := range []struct {
		prec Precision
		pin  Point
		ok   bool
	}{
		{Rooftop, near, true}, {Rooftop, far, false}, {Parcel, far, false}, {Street, far, true},
		{Locality, Point{Latitude: 40, Longitude: -75}, true}, {PostalCode, Point{Latitude: 40, Longitude: -75}, true},
	} {
		err := CheckPin(c.pin, &at, c.prec)
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, ErrPinTooFar)) {
			t.Errorf("%s: %v", c.prec, err)
		}
	}
	if CheckPin(far, nil, "") != nil {
		t.Error("no point: any pin")
	}
	if PinRadius(Rooftop) != 50 || PinRadius(Parcel) != 100 || PinRadius(Street) != 300 || PinRadius(Locality) != 0 {
		t.Error("radii")
	}
	if !Street.Routable() || Locality.Routable() || Precision("nope").Routable() {
		t.Error("routable")
	}
}

func TestRetention(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if Forever.Until(now) != nil || !Forever.Keepable() {
		t.Error("forever")
	}
	month := Retention{Days: 30}
	if u := month.Until(now); u == nil || !u.Equal(now.AddDate(0, 0, 30)) || month.Keepable() {
		t.Errorf("30 days: %v", u)
	}
	if (Retention{Term: true}).Until(now) != nil || !(Retention{Term: true}).Keepable() {
		t.Error("term")
	}
	if (Retention{NoDerived: true}).Keepable() {
		t.Error("no derived works")
	}
}

// A circle's box holds the circle; an area holds what's inside it and not its holes.
func TestAreas(t *testing.T) {
	t.Parallel()
	at := Point{Latitude: 39.7459, Longitude: -75.5466}
	b := Around(at, 1000)
	for _, p := range []Point{at, {Latitude: 39.7548, Longitude: -75.5466}, {Latitude: 39.7459, Longitude: -75.5352}} {
		if !b.Contains(p) {
			t.Errorf("box %+v misses %+v", b, p)
		}
	}
	if b.Contains(Point{Latitude: 39.7700, Longitude: -75.5466}) {
		t.Error("box too big")
	}
	// Near a pole the box takes every longitude.
	if polar := Around(Point{Latitude: 89.99, Longitude: 10}, 5000); polar.MinLongitude != -180 ||
		polar.MaxLatitude != 90 {
		t.Errorf("polar %+v", polar)
	}
	a, err := ParseArea([]byte(`{"type":"Polygon","coordinates":[
		[[-75.60,39.70],[-75.50,39.70],[-75.50,39.80],[-75.60,39.80],[-75.60,39.70]],
		[[-75.56,39.74],[-75.54,39.74],[-75.54,39.76],[-75.56,39.76],[-75.56,39.74]]]}`))
	if err != nil {
		t.Fatal(err)
	}
	// A point that can't survive its coordinates swapped: inside as (lat, lng), far outside as (lng, lat).
	if !a.Contains(Point{Latitude: 39.72, Longitude: -75.58}) || a.Contains(Point{Latitude: -75.58, Longitude: 39.72}) {
		t.Error("inside")
	}
	if a.Contains(at) {
		t.Error("in the hole")
	}
	if bb := a.Bounds(); bb.MinLongitude != -75.60 || bb.MaxLatitude != 39.80 {
		t.Errorf("bounds %+v", bb)
	}
	multi, err := ParseArea([]byte(`{"type":"MultiPolygon","coordinates":[
		[[[0,0],[1,0],[1,1],[0,1],[0,0]]],[[[10,10],[11,10],[11,11],[10,11],[10,10]]]]}`))
	if err != nil || !multi.Contains(Point{Latitude: 10.5, Longitude: 10.5}) || multi.Contains(Point{Latitude: 5, Longitude: 5}) {
		t.Errorf("multi: %v", err)
	}
	for _, bad := range []string{`{"type":"Point","coordinates":[0,0]}`, `{"type":"Polygon","coordinates":[[[0,0],[1,0],[0,0]]]}`,
		`{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,1]]]}`, `{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,95],[0,0]]]}`,
		`{"type":"Polygon","coordinates":[]}`, `nope`} {
		if _, err := ParseArea([]byte(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

// The zone belongs to the place: each side of a zone's border, and the ocean.
func TestZone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		p    Point
		want string
	}{
		{Point{Latitude: 39.7459, Longitude: -75.5466}, "America/New_York"},
		{Point{Latitude: 39.7392, Longitude: -104.9903}, "America/Denver"},
		{Point{Latitude: 33.4484, Longitude: -112.0740}, "America/Phoenix"},
		{Point{Latitude: 51.5072, Longitude: -0.1276}, "Europe/London"},
		{Point{Latitude: -33.8688, Longitude: 151.2093}, "Australia/Sydney"},
	} {
		got, err := Zone(c.p)
		if err != nil || got != c.want {
			t.Errorf("Zone(%+v) = %q, %v; want %q", c.p, got, err, c.want)
		}
	}
}

// nominatim serves the fixtures in testdata/nominatim, each recorded from Nominatim's jsonv2 answers for the request
// it's named for, and records what it was asked.
func nominatim(t *testing.T) (*Nominatim, *[]url.URL) {
	t.Helper()
	var asked []url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, *r.URL)
		q := r.URL.Query()
		var name string
		switch {
		case r.URL.Path == "/reverse":
			name = "reverse.json"
		case q.Get("q") != "":
			name = "suggest.json"
		case q.Get("street") == "1000 N King St":
			name = "search-address.json"
		case q.Get("street") == "Delaware Ave":
			name = "search-street.json"
		case q.Get("street") == "500 Down St":
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		default:
			name = "search-none.json"
		}
		data, err := os.ReadFile(filepath.Join("testdata", "nominatim", name)) //nolint:gosec // a fixture named above
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return NewNominatim(srv.URL+"/", srv.Client()), &asked
}

// The Nominatim adapter keeps the contract: an address's point with its precision, source, license and reference,
// its form in the country's shape, the areas at a point, and suggestions, from Nominatim's own answers.
func TestNominatim(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	n, asked := nominatim(t)
	g, err := n.Geocode(ctx, Address{Country: "US", Lines: []string{"1000 N King St"}, Unit: "Suite 200",
		Locality: "Wilmington", Region: "DE", PostalCode: "19801"})
	if err != nil {
		t.Fatal(err)
	}
	if g.Point != (Point{Latitude: 39.745277, Longitude: -75.54678}) || g.Precision != Parcel || g.Source != "nominatim" ||
		g.PlaceRef != "W627708099" || !g.Keep.Keepable() || g.Standard == nil {
		t.Fatalf("geocode %+v", g)
	}
	if s := *g.Standard; s.Country != "US" || s.Lines[0] != "1000 North King Street" || s.Locality != "Wilmington" ||
		s.Region != "DE" || s.PostalCode != "19801" || s.DependentLocality != "" {
		t.Errorf("standard %+v", s)
	}
	q := (*asked)[0].Query()
	if q.Get("street") != "1000 N King St" || q.Get("city") != "Wilmington" || q.Get("postalcode") != "19801" ||
		q.Get("countrycodes") != "us" || q.Get("format") != "jsonv2" || q.Get("q") != "" {
		t.Errorf("asked %s", q.Encode())
	}

	if g, err := n.Geocode(ctx, Address{Country: "US", Lines: []string{"Delaware Ave"}, Locality: "Wilmington"}); err != nil ||
		g.Precision != Street {
		t.Errorf("street: %+v %v", g, err)
	}
	if _, err := n.Geocode(ctx, Address{Country: "US", Lines: []string{"12 Nonesuch Lane"}}); !errors.Is(err, ErrNoMatch) {
		t.Errorf("no match: %v", err)
	}
	if _, err := n.Geocode(ctx, Address{Country: "US", Lines: []string{"500 Down St"}}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("down: %v", err)
	}

	r, err := n.Reverse(ctx, Point{Latitude: 39.7459, Longitude: -75.5466})
	if err != nil || r.Address == nil || r.Address.Lines[0] != "1079 North King Street" ||
		r.Jurisdiction != (Jurisdiction{Country: "US", Region: "DE", County: "New Castle County", Municipality: "Wilmington"}) {
		t.Errorf("reverse %+v %v", r, err)
	}

	near := Point{Latitude: 39.74, Longitude: -75.55}
	s, err := n.Suggest(ctx, SuggestQuery{Text: "1000 N King St Wilmington", Country: "US", Near: &near})
	if err != nil || len(s) != 1 || s[0].Address.Lines[0] != "1000 North King Street" || s[0].PlaceRef != "W627708099" {
		t.Errorf("suggest %+v %v", s, err)
	}
	last := (*asked)[len(*asked)-1].Query()
	if last.Get("layer") != "address" || last.Get("viewbox") == "" || last.Get("limit") != "5" {
		t.Errorf("suggest asked %s", last.Encode())
	}
}

func TestNominatimPrecision(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		p    nominatimPlace
		want Precision
		ok   bool
	}{
		{nominatimPlace{Category: "building", PlaceRank: 30, Address: map[string]string{"house_number": "1"}}, Rooftop, true},
		{nominatimPlace{Category: "place", Type: "house", PlaceRank: 30, Address: map[string]string{"house_number": "1"}}, Parcel, true},
		{nominatimPlace{Category: "highway", PlaceRank: 26}, Street, true},
		{nominatimPlace{Category: "place", Type: "city", PlaceRank: 16}, Locality, true},
		{nominatimPlace{Category: "place", Type: "postcode", PlaceRank: 21}, PostalCode, true},
		{nominatimPlace{Category: "boundary", PlaceRank: 8}, "", false},
	} {
		got, ok := c.p.precision()
		if got != c.want || ok != c.ok {
			t.Errorf("%+v: %s %v", c.p, got, ok)
		}
	}
	// A country that writes the number after the street.
	de := nominatimPlace{Address: map[string]string{"house_number": "5", "road": "Hauptstraße", "city": "Berlin",
		"suburb": "Mitte", "country_code": "de", "postcode": "10117", "state": "Berlin"}}.address()
	if de.Lines[0] != "Hauptstraße 5" || de.DependentLocality != "Mitte" || de.Region != "Berlin" {
		t.Errorf("%+v", de)
	}
}

func TestFake(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := &Fake{}
	g, err := f.Geocode(ctx, Address{Country: "US", Lines: []string{"1000 North King Street"}})
	if err != nil || g.Precision != Rooftop || g.Source != FakeKey || g.PlaceRef != "fake-1" {
		t.Errorf("known: %+v %v", g, err)
	}
	a, _ := f.Geocode(ctx, Address{Country: "US", Lines: []string{"12 Elm St"}})
	b, _ := f.Geocode(ctx, Address{Country: "US", Lines: []string{"12 Elm Street"}})
	if a.Point != b.Point || a.Precision != Street || !(Box{39.62, 39.82, -75.80, -75.50}).Contains(a.Point) {
		t.Errorf("unknown: %+v %+v", a, b)
	}
	if _, err := f.Geocode(ctx, Address{Country: "US", Lines: []string{"0 New Rd"}}); !errors.Is(err, ErrNoMatch) {
		t.Error(err)
	}
	if _, err := f.Geocode(ctx, Address{Country: "US", Lines: []string{"500 Down Rd"}}); !errors.Is(err, ErrUnavailable) {
		t.Error(err)
	}
	if s, _ := f.Suggest(ctx, SuggestQuery{Text: "king wilm"}); len(s) != 1 {
		t.Errorf("suggest %+v", s)
	}
	if f.Calls() != 5 {
		t.Errorf("calls %d", f.Calls())
	}
}

func TestLoadConfig(t *testing.T) {
	t.Parallel()
	env := func(v string) func(string) string { return func(string) string { return v } }
	for _, c := range []struct {
		env   config.Env
		value string
		want  Config
		err   bool
	}{
		{config.EnvLocal, "", Config{Fake: true}, false},
		{config.EnvTest, "fake", Config{Fake: true}, false},
		{config.EnvStaging, "", Config{}, true},
		{config.EnvStaging, "fake", Config{}, true},
		{config.EnvProduction, "none", Config{}, false},
		{config.EnvStaging, "http://geocoder.internal:8080", Config{URL: "http://geocoder.internal:8080"}, false},
		{config.EnvStaging, "http://geocoder.internal:8080/search", Config{}, true},
		{config.EnvStaging, "ftp://geocoder", Config{}, true},
	} {
		got, err := LoadConfig(env(c.value), c.env)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("%s %q: %+v %v", c.env, c.value, got, err)
		}
	}
	if (Config{}).Geocoder(nil) != nil || (Config{Fake: true}).Geocoder(nil).Key() != FakeKey ||
		(Config{URL: "http://x"}).Geocoder(nil).Key() != NominatimKey {
		t.Error("geocoders")
	}
}
