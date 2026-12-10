package main

import (
	"fmt"
	"math"
	"net/http"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// sampleCustomers are made-up customers shaped as seed.DemoCustomers are, with IDs of their own, so each run of the
// test, in the shared test database, seeds its own.
func sampleCustomers(n int) []seed.Customer {
	out := make([]seed.Customer, 0, n)
	for i := range n {
		out = append(out, seed.Customer{ID: typeid.CustomerID(uuid.NewV7()), Name: fmt.Sprintf("Sample Person %d", i),
			Email: fmt.Sprintf("sample.person+%d@example.com", i), Phone: fmt.Sprintf("+1 302-555-01%02d", i),
			Place: seed.Place{ID: typeid.PlaceID(uuid.NewV7()), Lines: []string{fmt.Sprintf("%d Oak Lane", 10+i)},
				Locality: "Wilmington", Region: "DE", PostalCode: "19808", Country: "US",
				Point: seed.Point{Longitude: -75.695 + float64(i)*0.005, Latitude: 39.735}}})
	}
	return out
}

// The demo's customers, as `harbinger seed` seeds them: each held by its person, with its email and phone, its one
// place at its address and point, all at the seed's IDs. Missing leaves what changed; reset puts it back, out of the
// trash. Another workspace sees none of it.
func TestSeedTheDemoCustomers(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	demo, other := workspace("Demo"), workspace("Other")
	demo.SampleData = true
	people := a.seedPeople(t, map[string][]seed.Membership{
		"Owner": {{Workspace: demo, Role: auth.RoleOwner}}, "Stranger": {{Workspace: other, Role: auth.RoleOwner}}})
	owner, stranger := people["Owner"].Token, people["Stranger"].Token
	customers := sampleCustomers(3)
	pipeline := seed.Pipeline{ID: typeid.PipelineID(uuid.NewV7()), Name: "Service plans"}
	deals := []seed.Deal{
		{ID: typeid.DealID(uuid.NewV7()), Name: "Lawn care", Stage: "proposal", Value: 180000, ClosesIn: 10,
			Customer: customers[0], Notes: "Wants spring visits."},
		{ID: typeid.DealID(uuid.NewV7()), Name: "Pool service", Stage: "won", Customer: customers[2]},
	}
	accounts := []seed.Account{{ID: people["Owner"].ID, Memberships: []seed.Membership{
		{Workspace: demo, Role: auth.RoleOwner}}}}
	// Pipeline is installed from the registry: Harbinger's apps are published, as harbinger migrate does, rather than
	// left to whichever test publishes first.
	if err := a.p.apps.Publish(t.Context(), databasetest.Open(t, sources()...)); err != nil {
		t.Fatalf("publishing Harbinger's apps: %v", err)
	}
	run := func(mode seed.Mode) {
		t.Helper()
		if err := seed.Run(t.Context(), "test", mode, accounts,
			a.p.apps.Installs([]seed.Install{{Workspace: demo, Slug: "pipeline"}}), a.p.contacts.Seeder(demo, customers),
			a.p.customers.Seeder(demo, customers),
			a.p.sales.Seeder(demo, pipeline, deals, people["Owner"].ID)); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	run(seed.Missing)
	run(seed.Missing) // again: nothing to make

	ws := "/workspaces/" + demo.ID.String()
	c := customers[1]
	var customer struct {
		Name      string `json:"name"`
		ContactID string `json:"contact_id"`
		Currency  string `json:"currency"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/customers/"+c.ID.String(), ""), &customer)
	if customer.Name != c.Name || customer.ContactID != c.ContactID().String() || customer.Currency != "USD" {
		t.Errorf("the customer: %+v, want %s held by %s in USD", customer, c.Name, c.ContactID())
	}
	var contact struct {
		Kind   string `json:"kind"`
		Name   string `json:"name"`
		Emails []struct {
			Address string `json:"address"`
		} `json:"emails"`
		Phones []struct {
			Number string `json:"number"`
		} `json:"phones"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/contacts/"+c.ContactID().String(), ""), &contact)
	if contact.Kind != "person" || contact.Name != c.Name || len(contact.Emails) != 1 ||
		contact.Emails[0].Address != c.Email || len(contact.Phones) != 1 || contact.Phones[0].Number != "+13025550101" {
		t.Errorf("the holder: %+v, want %s with their email and phone", contact, c.Name)
	}
	var place struct {
		Label   string `json:"label"`
		Address struct {
			Lines    []string `json:"lines"`
			Locality string   `json:"locality"`
		} `json:"address"`
		Point struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"point"`
	}
	placePath := ws + "/customers/" + c.ID.String() + "/places/" + c.Place.ID.String()
	decodeJSON(t, a.do(owner, http.MethodGet, placePath, ""), &place)
	if place.Label != "Home" || place.Address.Locality != "Wilmington" || len(place.Address.Lines) != 1 ||
		place.Address.Lines[0] != c.Place.Lines[0] ||
		math.Abs(place.Point.Longitude-c.Place.Point.Longitude) > 1e-6 || math.Abs(place.Point.Latitude-c.Place.Point.Latitude) > 1e-6 {
		t.Errorf("the place: %+v, want home at %v", place, c.Place.Point)
	}

	// Changed and trashed: missing leaves them, reset puts them back.
	if rec := a.do(owner, http.MethodPatch, ws+"/customers/"+c.ID.String(), `{"name":"Renamed"}`); rec.Code != http.StatusOK {
		t.Fatalf("renaming: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(owner, http.MethodDelete, placePath, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing the place: %d %s", rec.Code, rec.Body)
	}
	run(seed.Missing)
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/customers/"+c.ID.String(), ""), &customer)
	if customer.Name != "Renamed" {
		t.Errorf("after missing: %q, want the change kept", customer.Name)
	}
	if rec := a.do(owner, http.MethodGet, placePath, ""); rec.Code != http.StatusNotFound {
		t.Errorf("after missing, the removed place: %d, want 404", rec.Code)
	}
	run(seed.Reset)
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/customers/"+c.ID.String(), ""), &customer)
	if customer.Name != c.Name {
		t.Errorf("after reset: %q, want %q", customer.Name, c.Name)
	}
	if rec := a.do(owner, http.MethodGet, placePath, ""); rec.Code != http.StatusOK {
		t.Errorf("after reset, the place: %d, want it back", rec.Code)
	}

	// The deals, in the pipeline's stages, with their customer, its holder and the owner.
	var dealList []struct {
		Name          string   `json:"name"`
		Stage         string   `json:"stage"`
		StageCategory string   `json:"stage_category"`
		CustomerID    string   `json:"customer_id"`
		ContactIDs    []string `json:"contact_ids"`
		OwnerID       string   `json:"owner_id"`
		Value         *struct {
			Amount int64 `json:"amount"`
		} `json:"value"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/deals?pipeline_id="+pipeline.ID.String(), ""), &dealList)
	if len(dealList) != 2 {
		t.Fatalf("deals: %+v, want 2", dealList)
	}
	for _, d := range dealList {
		if d.OwnerID != people["Owner"].ID.String() || len(d.ContactIDs) != 1 {
			t.Errorf("deal %+v: want the owner's, with the customer's holder on it", d)
		}
		switch d.Name {
		case "Lawn care":
			if d.Stage != "proposal" || d.Value == nil || d.Value.Amount != 180000 ||
				d.CustomerID != customers[0].ID.String() || d.ContactIDs[0] != customers[0].ContactID().String() {
				t.Errorf("deal %+v", d)
			}
		case "Pool service":
			if d.StageCategory != "won" || d.Value != nil {
				t.Errorf("deal %+v", d)
			}
		}
	}

	var list []struct{}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/customers", ""), &list)
	if len(list) != len(customers) {
		t.Errorf("%d customers, want %d", len(list), len(customers))
	}
	for _, path := range []string{"/customers/" + c.ID.String(), "/contacts/" + c.ContactID().String()} {
		if rec := a.do(stranger, http.MethodGet, "/workspaces/"+other.ID.String()+path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("another workspace's %s: %d, want 404", path, rec.Code)
		}
	}
}
