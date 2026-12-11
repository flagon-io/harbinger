package geo

import (
	"context"
	"hash/fnv"
	"strings"
	"sync"
)

// FakeKey is the source of the fake geocoder's points.
const FakeKey = "fake"

// Fake is a Geocoder for local work and tests, never a deployment: it calls nothing. It knows a few addresses in the
// demo region (New Castle County, Delaware: docs/engineering/routing.md#the-region) at their buildings, and puts any
// other address on a street-level point in the region, worked out from its match key, so the same address always
// lands in the same place. An address whose first line starts with "0 " is one it doesn't know (ErrNoMatch), and one
// starting with "500 " fails as an unreachable provider does (ErrUnavailable), for the paths a real provider takes.
type Fake struct {
	// Keep is the license its answers carry: Forever unless set.
	Keep Retention

	mu    sync.Mutex
	calls int
}

// Calls is how many times the fake was asked to geocode.
func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Key implements Geocoder.
func (*Fake) Key() string { return FakeKey }

// Attribution implements Geocoder.
func (*Fake) Attribution() string { return "Made-up places, for trying Harbinger out" }

// fakePlace is one address the fake knows.
type fakePlace struct {
	address Address
	point   Point
	ref     string
}

// fakePlaces are the addresses the fake knows, at their buildings.
var fakePlaces = []fakePlace{
	{Address{Country: "US", Lines: []string{"1000 N King St"}, Locality: "Wilmington", Region: "DE", PostalCode: "19801"},
		Point{Latitude: 39.745900, Longitude: -75.546600}, "fake-1"},
	{Address{Country: "US", Lines: []string{"220 S Main St"}, Locality: "Newark", Region: "DE", PostalCode: "19711"},
		Point{Latitude: 39.683700, Longitude: -75.749700}, "fake-2"},
	{Address{Country: "US", Lines: []string{"5500 Limestone Rd"}, Locality: "Wilmington", Region: "DE",
		PostalCode: "19808"}, Point{Latitude: 39.732900, Longitude: -75.694400}, "fake-3"},
	{Address{Country: "US", Lines: []string{"7234 Lancaster Pike"}, Locality: "Hockessin", Region: "DE",
		PostalCode: "19707"}, Point{Latitude: 39.787600, Longitude: -75.696600}, "fake-4"},
	{Address{Country: "US", Lines: []string{"1601 Concord Pike"}, Locality: "Wilmington", Region: "DE",
		PostalCode: "19803"}, Point{Latitude: 39.800200, Longitude: -75.546800}, "fake-5"},
	{Address{Country: "US", Lines: []string{"100 Becks Woods Dr"}, Locality: "Bear", Region: "DE", PostalCode: "19701"},
		Point{Latitude: 39.629300, Longitude: -75.658200}, "fake-6"},
}

// Geocode implements Geocoder.
func (f *Fake) Geocode(_ context.Context, a Address) (Geocode, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	a = Normalize(a)
	if len(a.Lines) == 0 || strings.HasPrefix(a.Lines[0], "0 ") {
		return Geocode{}, ErrNoMatch
	}
	if strings.HasPrefix(a.Lines[0], "500 ") {
		return Geocode{}, ErrUnavailable
	}
	key := MatchKey(Address{Country: a.Country, Lines: a.Lines[:1]})
	for _, p := range fakePlaces {
		if MatchKey(p.address) == key {
			std := p.address
			return Geocode{Point: p.point, Precision: Rooftop, Source: FakeKey, Keep: f.Keep, PlaceRef: p.ref,
				Standard: &std}, nil
		}
	}
	// Anywhere else: a street-level point in the region, the same one every time for the same address.
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	sum := h.Sum64()
	pt := Point{Latitude: 39.62 + float64(sum%20000)/100000, Longitude: -75.80 + float64((sum>>20)%30000)/100000}
	return Geocode{Point: pt.Rounded(), Precision: Street, Source: FakeKey, Keep: f.Keep}, nil
}

// Reverse implements Geocoder: in the region, the county and state; the nearest known address within 50 metres.
func (f *Fake) Reverse(_ context.Context, p Point) (Reverse, error) {
	out := Reverse{Jurisdiction: Jurisdiction{Country: "US", Region: "DE", County: "New Castle County"}}
	for _, fp := range fakePlaces {
		if Distance(p, fp.point) <= 50 {
			a := fp.address
			out.Address = &a
			out.Jurisdiction.Municipality = a.Locality
		}
	}
	return out, nil
}

// Suggest implements Geocoder: the known addresses whose line or town holds every word typed.
func (f *Fake) Suggest(_ context.Context, q SuggestQuery) ([]Suggestion, error) {
	words := strings.Fields(strings.ToLower(q.Text))
	out := []Suggestion{}
	for _, p := range fakePlaces {
		if q.Country != "" && q.Country != p.address.Country {
			continue
		}
		hay := strings.ToLower(strings.Join(p.address.Lines, " ") + " " + p.address.Locality + " " +
			p.address.PostalCode)
		all := len(words) > 0
		for _, w := range words {
			all = all && strings.Contains(hay, w)
		}
		if all {
			out = append(out, Suggestion{Address: p.address, PlaceRef: p.ref, Source: FakeKey})
		}
	}
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}
