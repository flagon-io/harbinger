package seed

import (
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's quotes (Quotes'): one accepted, which made a quarterly maintenance agreement, one sent and waiting for
// its customer, and one draft. Their IDs are fixed: quotes 019b0000-5eed-7000-8009-N, their lines -800a-N, and the
// agreements accepting made -800b-N.

// Quote is one of the demo's quotes, for one of its customers at their home.
type Quote struct {
	ID       typeid.QuoteID
	Title    string
	Message  string
	Customer Customer
	// Status is draft, sent or accepted: an accepted one was signed by its customer, and made its agreements.
	Status string
	// ExpiresOn is the last day it may be accepted, in DemoZone.
	ExpiresOn time.Time
	Lines     []QuoteLine
}

// QuoteLine is a line of a demo quote: an item, how many, and its price ("" for the item's), and, for a recurring
// line, how often, from when, its first visit's price ("" for none), and the agreement accepting it made.
type QuoteLine struct {
	ID       typeid.QuoteLineID
	Item     Item
	Quantity string
	Price    string
	// EveryMonths is how many months apart a recurring line's visits are; 0 for a one-time line.
	EveryMonths int
	// Starts is its first regular visit, a local time in DemoZone; Initial its first visit apart from the rest.
	Starts, Initial time.Time
	InitialPrice    int64
	Agreement       typeid.AgreementID
}

// DemoQuotes are the demo's quotes, dated around now, in DemoZone.
func DemoQuotes(now time.Time) []Quote {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // DemoZone is in Go's zone database
	}
	y, m, d := now.In(loc).Date()
	day := func(days, hour int) time.Time { return time.Date(y, m, d+days, hour, 0, 0, 0, loc) }
	firstOfNext := func(months int) time.Time { return time.Date(y, m+time.Month(months), 1, 9, 0, 0, 0, loc) }
	visit, filter, thermostat, install := DemoItems[0], DemoItems[4], DemoItems[6], DemoItems[3]
	return []Quote{
		{ID: typeid.QuoteID(fixed(9, 1)), Title: "Quarterly maintenance plan", Status: "accepted",
			Message:  "Thanks for having us out. Here's the plan we talked about: a visit each season, first one next week.",
			Customer: DemoCustomers[0], ExpiresOn: day(30, 0),
			Lines: []QuoteLine{{ID: typeid.QuoteLineID(fixed(10, 1)), Item: visit, Quantity: "1", Price: "12900",
				EveryMonths: 3, Starts: firstOfNext(3), Initial: day(7, 9), InitialPrice: 8900,
				Agreement: typeid.AgreementID(fixed(11, 1))}}},
		{ID: typeid.QuoteID(fixed(9, 2)), Title: "Maintenance plan and a smart thermostat", Status: "sent",
			Message:  "As promised: the plan, and the thermostat fitted on the first visit.",
			Customer: DemoCustomers[11], ExpiresOn: day(21, 0),
			Lines: []QuoteLine{
				{ID: typeid.QuoteLineID(fixed(10, 2)), Item: visit, Quantity: "1", Price: "12900", EveryMonths: 3,
					Starts: firstOfNext(2), Initial: day(10, 9), InitialPrice: 8900},
				{ID: typeid.QuoteLineID(fixed(10, 3)), Item: thermostat, Quantity: "1"},
				{ID: typeid.QuoteLineID(fixed(10, 4)), Item: filter, Quantity: "2"},
			}},
		{ID: typeid.QuoteID(fixed(9, 3)), Title: "New unit installation", Status: "draft",
			Customer: DemoCustomers[24], ExpiresOn: day(30, 0),
			Lines: []QuoteLine{{ID: typeid.QuoteLineID(fixed(10, 5)), Item: install, Quantity: "1"}}},
	}
}
