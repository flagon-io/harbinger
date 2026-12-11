package seed

import (
	"fmt"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's regulated products and what was applied of them: two regulated products in its catalog (its items,
// -8003-N from 101), the jurisdiction its places are in (-8031-N), and a record of a product applied at each of its
// first done jobs (-8032-N), so the technician's form, the office's list and the report have something to show. Every
// ID is fixed, so seeding again finds what it made.

// RegulatedItem is a regulated product in a seeded catalog: the item, and what its label says identifies it.
type RegulatedItem struct {
	Item
	RegistrationNumber string
	ActiveIngredient   string
}

// DemoRegulatedItems are the demo's regulated products, in US dollars.
var DemoRegulatedItems = []RegulatedItem{
	{Item{typeid.ItemID(fixed(3, 101)), "product", "Surface treatment concentrate",
		"Mixed in the tank on site, by the label's rate.", "4500", "each", 0}, "12345-678", "Ingredient A 7.9%"},
	{Item{typeid.ItemID(fixed(3, 102)), "product", "Granular treatment",
		"Spread by hand or spreader, by the label's rate.", "3200", "each", 0}, "23456-789", "Ingredient B 0.5%"},
}

// Jurisdiction is a seeded jurisdiction: whose rules a workspace's application records are kept by.
type Jurisdiction struct {
	ID             typeid.JurisdictionID
	Code, Name     string
	RequiredFields []string
	RetentionYears int32
}

// DemoJurisdictions are the demo's: Delaware, where its places are.
var DemoJurisdictions = []Jurisdiction{{
	ID: typeid.JurisdictionID(fixed(0x31, 1)), Code: "US-DE", Name: "Delaware",
	RequiredFields: []string{"product.registration_number", "target", "location", "weather.wind_speed",
		"applicator.license_number"},
	RetentionYears: 3,
}}

// Application is a seeded application record: a regulated product applied at a job, by its technician.
type Application struct {
	ID           typeid.ApplicationRecordID
	Jurisdiction string
	Job          Job
	Product      RegulatedItem
	Applicator   Account
	License      string
	// Amount and Rate are decimals as written, each with its unit.
	Amount, AmountUnit, Rate, RateUnit string
	Target, Method, Location           string
	// TemperatureF and WindMPH are decimals as written; WindFrom a compass point.
	TemperatureF, WindMPH, WindFrom string
	AppliedAt                       time.Time
}

// DemoApplications are the records of what the demo's technicians applied at its first eight done jobs, half an hour
// into each visit, alternating the two products.
func DemoApplications(jobs []Job) []Application {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	spots := []string{"Back perimeter, along the fence", "Front beds", "Side yard, by the shed", "Garage threshold"}
	var out []Application
	for _, j := range jobs {
		if len(out) == 8 {
			break
		}
		if j.Status != "done" || j.Technician < 0 {
			continue
		}
		start, err := time.ParseInLocation("2006-01-02T15:04:05", j.Start, loc)
		if err != nil {
			continue
		}
		n := len(out) + 1
		p := DemoRegulatedItems[n%len(DemoRegulatedItems)]
		a := Application{
			ID: typeid.ApplicationRecordID(fixed(0x32, n)), Jurisdiction: "US-DE", Job: j, Product: p,
			Applicator: DemoResources[j.Technician].Person, License: fmt.Sprintf("DE-%05d", 48210+j.Technician),
			Amount: "1.5", AmountUnit: "fl oz", Rate: "0.75", RateUnit: "fl oz/gal",
			Target: "As named on the label", Method: "Spray", Location: spots[n%len(spots)],
			TemperatureF: fmt.Sprintf("%d", 55+n), WindMPH: fmt.Sprintf("%d", 2+n%5), WindFrom: "NW",
			AppliedAt: start.Add(30 * time.Minute).UTC(),
		}
		if p.Name == "Granular treatment" {
			a.Amount, a.AmountUnit, a.Rate, a.RateUnit, a.Method = "2.5", "lb", "2", "lb/1000 sq ft", "Spreader"
		}
		out = append(out, a)
	}
	return out
}
