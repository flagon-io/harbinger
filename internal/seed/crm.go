package seed

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's contacts and customers: Contacts seeds each demo customer's holder, a person, with the customer's email
// and phone; Customers seeds the customer, held by them, and its one place, at its point. The IDs are fixed, so the
// apps that serve the demo's customers name them, and seeding again finds them.

// ContactID is the contact holding the customer: customer N's is 019b0000-5eed-7000-8003-N, as its own is 8001-N.
func (c Customer) ContactID() typeid.ContactID {
	id := c.ID.UUID()
	id[8], id[9] = 0x80, 0x03
	return typeid.ContactID(id)
}

// Labels are what its email, phone and place are labelled: a business's at work, at its office; a person's at home,
// their phone their mobile.
func (c Customer) Labels() (email, phone, place string) {
	if c.Organization {
		return "work", "work", "Office"
	}
	return "home", "mobile", "Home"
}

// E164 is the customer's phone as contacts keep it: E.164, "+13025550101".
func (c Customer) E164() string {
	return strings.NewReplacer(" ", "", "-", "").Replace(c.Phone)
}

// Digest is the create digest a seeded record is stored with: a create sent with its ID through the API is never the
// seed's, so it's told it's taken (409), as for anyone else's.
func Digest(id fmt.Stringer) []byte {
	sum := sha256.Sum256([]byte("seed:" + id.String()))
	return sum[:]
}

// Deal is one of the demo's deals, in its one pipeline (DemoPipeline), which Sales seeds where it's installed.
type Deal struct {
	ID    typeid.DealID
	Name  string
	Stage string
	// Value is in cents, USD; 0 is none.
	Value int64
	// ClosesIn is how many days after seeding it's expected to close; 0 is no day.
	ClosesIn int
	// Customer is the customer it's with (DemoCustomers), its holder the contact on it.
	Customer Customer
	Notes    string
}

// DemoPipeline is the demo's one pipeline, its stages Sales' defaults.
var DemoPipeline = Pipeline{ID: typeid.PipelineID(uuid.MustParse("019b0000-5eed-7000-8004-000000000001")),
	Name: "Service plans"}

// Pipeline is a seeded pipeline.
type Pipeline struct {
	ID   typeid.PipelineID
	Name string
}

// DemoDeals are the demo's deals across its pipeline's stages, service plans sold to its customers: deal N's ID is
// 019b0000-5eed-7000-8005-N.
var DemoDeals = demoDeals()

func demoDeals() []Deal {
	deals := []struct {
		name, stage string
		value       int64
		closes      int
		customer    int
		notes       string
	}{
		{"Lawn care, full season", "lead", 180000, 45, 3, ""},
		{"Gutter cleaning, twice a year", "lead", 42000, 30, 12, ""},
		{"Quarterly pest control", "qualified", 64000, 21, 18, "Asked about a pet-safe treatment."},
		{"Window washing plan", "qualified", 36000, 28, 27, ""},
		{"HVAC maintenance, two visits", "proposal", 38000, 14, 33, "Proposal sent; wants spring and autumn visits."},
		{"Lawn care and leaf removal", "proposal", 225000, 10, 41, ""},
		{"Pressure washing, house and deck", "negotiation", 85000, 7, 46, "Comparing it with another quote."},
		{"Snow removal season", "negotiation", 120000, 5, 52, ""},
		{"Monthly pool service", "won", 300000, 0, 8, "Signed for the year."},
		{"Quarterly pest control", "won", 64000, 0, 22, ""},
		{"Gutter guards and cleaning", "lost", 150000, 0, 37, "Chose a one-off install instead."},
		{"Window washing plan", "lead", 0, 0, 58, "Met at a community fair; no figure yet."},
	}
	out := make([]Deal, 0, len(deals))
	for i, d := range deals {
		out = append(out, Deal{ID: typeid.DealID(uuid.MustParse(fmt.Sprintf("019b0000-5eed-7000-8005-%012x", i+1))),
			Name: d.name, Stage: d.stage, Value: d.value, ClosesIn: d.closes, Customer: DemoCustomers[d.customer-1],
			Notes: d.notes})
	}
	return out
}
