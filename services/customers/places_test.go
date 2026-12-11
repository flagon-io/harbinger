package customers_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/customers"
	placesclient "github.com/flagon-io/harbinger/services/places/client"
)

// atlas stands in for Places, which a service never imports: each workspace's addresses by match key, placed as
// Places places them, answered as its client answers a resolution.
type atlas struct {
	mu        sync.Mutex
	addresses map[uuid.UUID]map[string]placesclient.Address
}

// known are the points the stand-in knows, by first line: one to the rooftop, one only to the town.
var known = map[string]struct {
	point     geo.Point
	precision geo.Precision
}{
	"1 Rooftop Rd": {geo.Point{Latitude: 39.744701, Longitude: -75.546602}, geo.Rooftop},
	"2 Town Sq":    {geo.Point{Latitude: 39.6837, Longitude: -75.7497}, geo.Locality},
}

func (m *atlas) Resolve(_ context.Context, workspace uuid.UUID, a placesclient.Entered, _ *uuid.UUID) (placesclient.Address, error) {
	if len(a.Lines) == 0 || a.Lines[0] == "refused" {
		return placesclient.Address{}, placesclient.ErrInvalid
	}
	key := geo.MatchKey(geo.Address{Country: a.Country, Lines: a.Lines, Unit: a.Unit})
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.addresses[workspace] == nil {
		m.addresses[workspace] = map[string]placesclient.Address{}
	}
	if found, ok := m.addresses[workspace][key]; ok {
		return found, nil
	}
	out := placesclient.Address{ID: typeid.AddressID(uuid.NewV7()), Entered: a, Validation: "unvalidated"}
	if k, ok := known[a.Lines[0]]; ok {
		out.Point, out.Precision, out.Source, out.Zone = &k.point, k.precision, geo.FakeKey, "America/New_York"
		out.PinRadius = geo.PinRadius(k.precision)
	}
	m.addresses[workspace][key] = out
	return out, nil
}

// A customer's place names its address in Places and takes its point from it, or from a person's pin within the
// address's radius; each workspace's addresses are its own.
func TestPlacesAddresses(t *testing.T) {
	t.Parallel()
	m := &atlas{addresses: map[uuid.UUID]map[string]placesclient.Address{}}
	a := newAPIWith(t, m)
	tenant, other := databasetest.NewTenant(), databasetest.NewTenant()
	var acct, theirs customers.Customer
	a.post(tenant, "/customers", `{"contact_id":"`+a.contact(tenant, "organization", "Mine").ID.String()+`"}`, &acct)
	a.post(other, "/customers", `{"contact_id":"`+a.contact(other, "organization", "Theirs").ID.String()+`"}`, &theirs)
	places := func(c customers.Customer) string { return "/customers/" + c.ID.String() + "/places" }

	// Without a pin, the place is on its address's point, with its precision, source and zone.
	var office customers.Place
	a.post(tenant, places(acct), `{"label":"Office","address":{"country":"US","lines":["1 Rooftop Rd"]}}`, &office)
	if office.AddressID == nil || office.Point == nil || office.Point.Latitude != 39.744701 ||
		office.PointPrecision == nil || *office.PointPrecision != "rooftop" || office.PointSource == nil ||
		*office.PointSource != geo.FakeKey || office.Zone == nil || *office.Zone != "America/New_York" {
		t.Fatalf("a place on its address: %+v", office)
	}
	// The same address again, written another way, is the same address in Places.
	var annex customers.Place
	a.post(tenant, places(acct), `{"label":"Annex","address":{"country":"US","lines":["1 rooftop road"]}}`, &annex)
	if annex.AddressID == nil || *annex.AddressID != *office.AddressID {
		t.Errorf("the same address twice: %v and %v", office.AddressID, annex.AddressID)
	}
	// Another workspace's same address is its own.
	var mine customers.Place
	a.post(other, places(theirs), `{"label":"Office","address":{"country":"US","lines":["1 Rooftop Rd"]}}`, &mine)
	if mine.AddressID == nil || *mine.AddressID == *office.AddressID {
		t.Errorf("another workspace's address: %v and %v", mine.AddressID, office.AddressID)
	}

	// A pin near the rooftop point is the place's, a person's; one too far is 422.
	var gate customers.Place
	a.post(tenant, places(acct), `{"label":"Gate","address":{"country":"US","lines":["1 Rooftop Rd"]},"point":{"latitude":39.7449,"longitude":-75.5466}}`, &gate)
	if gate.Point == nil || gate.Point.Latitude != 39.7449 || gate.PointSource == nil ||
		*gate.PointSource != geo.PersonPin || gate.AddressID == nil || *gate.AddressID != *office.AddressID {
		t.Errorf("a pin: %+v", gate)
	}
	if rec := a.do(tenant, http.MethodPost, places(acct), `{"label":"Far","address":{"country":"US","lines":["1 Rooftop Rd"]},"point":{"latitude":39.76,"longitude":-75.5466}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a pin a mile off: %d %s", rec.Code, rec.Body)
	}
	// An address Places refuses is 422; one it can't place yet has no point, and a pin goes anywhere.
	if rec := a.do(tenant, http.MethodPost, places(acct), `{"label":"x","address":{"country":"US","lines":["refused"]}}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an address refused: %d %s", rec.Code, rec.Body)
	}
	var farm customers.Place
	a.post(tenant, places(acct), `{"label":"Farm","address":{"country":"US","lines":["9 Back Ln"]}}`, &farm)
	if farm.AddressID == nil || farm.Point != nil || farm.PointPrecision != nil {
		t.Errorf("an address without a point: %+v", farm)
	}
	path := places(acct) + "/" + farm.ID.String()
	var pinned customers.Place
	decode(t, a.do(tenant, http.MethodPatch, path, `{"point":{"latitude":40.1,"longitude":-75.9}}`), &pinned)
	if pinned.Point == nil || pinned.PointSource == nil || *pinned.PointSource != geo.PersonPin {
		t.Errorf("a pin on an address without a point: %+v", pinned)
	}

	// The pin stays through changes that keep the address; a new address takes the place to its point, and null
	// puts it back on the address's.
	path = places(acct) + "/" + gate.ID.String()
	var kept, town, back customers.Place
	decode(t, a.do(tenant, http.MethodPatch, path, `{"address":{"country":"US","lines":["1 Rooftop Road"]}}`), &kept)
	if kept.Point == nil || kept.Point.Latitude != 39.7449 || *kept.PointSource != geo.PersonPin {
		t.Errorf("the pin through the same address: %+v", kept)
	}
	decode(t, a.do(tenant, http.MethodPatch, path, `{"address":{"country":"US","lines":["2 Town Sq"]}}`), &town)
	if town.Point == nil || town.Point.Latitude != 39.6837 || *town.PointPrecision != "locality" ||
		*town.AddressID == *office.AddressID {
		t.Errorf("a new address: %+v", town)
	}
	decode(t, a.do(tenant, http.MethodPatch, path, `{"address":{"country":"US","lines":["1 Rooftop Rd"]},"point":{"latitude":39.7449,"longitude":-75.5466}}`), &back)
	decode(t, a.do(tenant, http.MethodPatch, path, `{"point":null}`), &back)
	if back.Point == nil || back.Point.Latitude != 39.744701 || *back.PointSource != geo.FakeKey {
		t.Errorf("back on the address's point: %+v", back)
	}

	// Other services read where it is through the client.
	found, err := a.client.Places(t.Context(), tenant, []uuid.UUID{office.ID.UUID()}, nil)
	if err != nil || len(found) != 1 || found[0].AddressID == nil || found[0].Precision != "rooftop" ||
		found[0].Source != geo.FakeKey || found[0].Zone != "America/New_York" {
		t.Errorf("the client's place: %+v %v", found, err)
	}
}
