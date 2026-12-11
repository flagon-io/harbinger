package agreements_test

import (
	"net/http"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
)

// demo puts the demo's customers and catalog in ws's Customers and Catalog, as their seeders do.
func (a *api) demo(ws uuid.UUID) {
	a.people.mu.Lock()
	a.people.people[ws] = map[uuid.UUID]customersclient.Customer{}
	for _, c := range seed.DemoCustomers {
		a.people.people[ws][c.ID.UUID()] = customersclient.Customer{ID: c.ID, Kind: "person", Name: c.Name}
		a.people.places[ws] = append(a.people.places[ws], customersclient.Place{ID: c.Place.ID, Customer: c.ID,
			Label: "Home", Address: customersclient.Address{Country: c.Place.Country, Lines: c.Place.Lines,
				Locality: c.Place.Locality, Region: c.Place.Region, PostalCode: c.Place.PostalCode},
			Point: &customersclient.Point{Longitude: c.Place.Point.Longitude, Latitude: c.Place.Point.Latitude}})
	}
	a.people.mu.Unlock()
	a.items.mu.Lock()
	a.items.items[ws] = map[typeid.ItemID]catalogclient.Item{}
	for _, it := range seed.DemoItems {
		d := it.Duration
		a.items.items[ws][it.ID] = catalogclient.Item{ID: it.ID, Kind: it.Kind, Name: it.Name, Duration: &d,
			Active: true, UnitPrice: money.Rate{Amount: it.Price, Currency: "USD", Per: it.Per}}
	}
	a.items.mu.Unlock()
}

// The demo's agreements are made as the API makes them: occurrences ahead, jobs for the near ones, and the paused
// and cancelled ones changed as a status change does, with their reasons. Seeding again leaves them as they are, in
// either mode; seed.Reset brings back one that was deleted. Another workspace sees none of it.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.demo(ws)
	a.demo(other)
	want := seed.DemoAgreements(start)[:13] // active ones, a paused one (7) and a cancelled one (12)
	sd := a.svc.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"},
		func() []seed.Agreement { return want })
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	got := decode[[]agreements.Agreement](t, a.do(ws, http.MethodGet, "/agreements?limit=100", ""))
	if len(got) != len(want) {
		t.Fatalf("%d agreements, want %d", len(got), len(want))
	}
	byID := map[typeid.AgreementID]agreements.Agreement{}
	for _, g := range got {
		byID[g.ID] = g
	}
	for _, w := range want {
		g, ok := byID[w.ID]
		if !ok || g.Status != w.Status {
			t.Errorf("%s: %+v, want %s", w.ID, g, w.Status)
			continue
		}
		if w.Status != "active" && (g.StatusReason == nil || *g.StatusReason != w.Reason) {
			t.Errorf("%s: %s with reason %v", w.ID, g.Status, g.StatusReason)
		}
		occ := a.occurrences(ws, g)
		ahead := 0
		for _, o := range occ {
			if o.Status != "cancelled" && o.Status != "skipped" {
				ahead++
			}
		}
		if w.Status == "active" && ahead == 0 || w.Status != "active" && ahead != 0 {
			t.Errorf("%s (%s): %d occurrences to come of %d", w.ID, w.Status, ahead, len(occ))
		}
	}
	a.fs.mu.Lock()
	made := len(a.fs.jobs[ws])
	a.fs.mu.Unlock()
	if made == 0 {
		t.Error("no jobs sent to Field service")
	}

	gone := want[0].ID.String()
	if rec := a.do(ws, http.MethodDelete, "/agreements/"+gone, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	before := byID[want[1].ID].Version
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(ws, http.MethodGet, "/agreements/"+gone, ""); rec.Code != http.StatusOK {
		t.Errorf("a deleted agreement after a reset: %d", rec.Code)
	}
	again := decode[agreements.Agreement](t, a.do(ws, http.MethodGet, "/agreements/"+want[1].ID.String(), ""))
	if again.Version != before {
		t.Errorf("a reset changed an agreement as the seed left it: version %d, was %d", again.Version, before)
	}
	if got := decode[[]agreements.Agreement](t, a.do(other, http.MethodGet, "/agreements", "")); len(got) != 0 {
		t.Errorf("another workspace sees %d agreements", len(got))
	}
}
