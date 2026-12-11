package reporting

// The reports, each a named definition, defined once here and nowhere else: every dashboard card and every CSV of a
// number computes it as its definition says (docs: the playbook's one definition per metric). A definition's version
// changes whenever what any of its measures counts changes, and every answer carries it.

// Units say how a measure's numbers read: a count; money, in the answer's currency's minor units; a ratio, 0 to 1;
// seconds; or a quantity in the unit its row names.
const (
	unitCount    = "count"
	unitMoney    = "money"
	unitRatio    = "ratio"
	unitSeconds  = "seconds"
	unitQuantity = "quantity"
)

// Measure is one number a report gives for each row, and in all.
type Measure struct {
	Key   string `json:"key" doc:"The measure's key, in each row's values." example:"revenue"`
	Label string `json:"label" doc:"What it's called." example:"Revenue"`
	Unit  string `json:"unit" enum:"count,money,ratio,seconds,quantity" doc:"How its numbers read: money is in the answer's currency's minor units, a ratio 0 to 1." example:"money"`
	// Definition says what it counts, from what, on which clock, and what it leaves out.
	Definition string `json:"definition" doc:"What it counts, from what, on which clock, and what it leaves out." example:"The visits' prices, before tax, in the answer's currency."`
}

// Choice is a grouping or a filter a report allows.
type Choice struct {
	Key   string `json:"key" doc:"Its key, as the query names it." example:"technician"`
	Label string `json:"label" doc:"What it's called." example:"Technician"`
}

// Definition is a report: what it measures, how it may be grouped and filtered, and whether its sources are there.
type Definition struct {
	Key            string    `json:"key" doc:"The report's key, in its path." example:"production"`
	Name           string    `json:"name" doc:"What it's called." example:"Production"`
	Description    string    `json:"description" doc:"What it answers." example:"Visits done and what they earned, by day, technician or service."`
	Version        string    `json:"version" doc:"The definition's version, stamped on every answer: it changes whenever what a measure counts does." example:"production/1"`
	Measures       []Measure `json:"measures" nullable:"false" doc:"The numbers it gives, for each row and in all."`
	GroupBys       []Choice  `json:"group_bys" nullable:"false" doc:"What its rows may be grouped by."`
	DefaultGroupBy string    `json:"default_group_by" doc:"Its rows' grouping unless group_by says." example:"day"`
	Filters        []Choice  `json:"filters" nullable:"false" doc:"What it may be narrowed to, each a query parameter."`
	Chart          string    `json:"chart" enum:"bar,line" doc:"How it's best drawn: bars, or a line over time." example:"bar"`
	Available      bool      `json:"available" doc:"Whether it can be asked: false while what it reads isn't built, or isn't running in this install." example:"true"`
	// UnavailableReason says why it can't be asked, empty when it can.
	UnavailableReason string `json:"unavailable_reason" doc:"Why it can't be asked, empty when it can." example:""`
	// source is the producer it reads: "" for none built yet.
	source string
}

var (
	byDay        = Choice{"day", "Day"}
	byWeek       = Choice{"week", "Week"}
	byMonth      = Choice{"month", "Month"}
	byTechnician = Choice{"technician", "Technician"}
	byService    = Choice{"service", "Service"}
	byReason     = Choice{"reason", "Reason"}
	byProduct    = Choice{"product", "Product"}

	technicianFilter = Choice{"technician_id", "Technician"}
	serviceFilter    = Choice{"service", "Service"}
)

// The sources a report reads, by the producer whose events build it.
const (
	sourceVisits       = "visits" // Agreements' visits, and Field service's jobs
	sourceAgreements   = "agreements"
	sourceRoutes       = "routes"
	sourceApplications = "applications"
)

// definitions are every report, in the order they're listed.
var definitions = []Definition{
	{Key: "production", Name: "Production",
		Description: "Visits done and what they earned, by day, technician or service: an agreement's visits and " +
			"Field service's jobs alike, a job made from an agreement's visit counted once.",
		Version: "production/1", Chart: "bar", DefaultGroupBy: "day", source: sourceVisits,
		GroupBys: []Choice{byDay, byWeek, byMonth, byTechnician, byService},
		Filters:  []Choice{technicianFilter, serviceFilter},
		Measures: []Measure{
			{Key: "completed_visits", Label: "Completed visits", Unit: unitCount,
				Definition: "Visits completed (jobs done), counted on the day they fall on: an agreement's visit on " +
					"its planned local day, a job on the day it was done. Deleted ones are left out."},
			{Key: "revenue", Label: "Revenue", Unit: unitMoney,
				Definition: "The completed visits' prices before tax: an agreement's visit at its per-visit price, a " +
					"job at its lines' total. A visit of an agreement priced by the period adds nothing here."},
			{Key: "average_ticket", Label: "Average ticket", Unit: unitMoney,
				Definition: "Revenue divided by the completed visits that carry a price."},
		}},
	{Key: "completion", Name: "Completion rate",
		Description: "Visits due, and how each ended: completed, not completed (skipped, or still open after their " +
			"day) and cancelled, with why.",
		Version: "completion/1", Chart: "bar", DefaultGroupBy: "day", source: sourceVisits,
		GroupBys: []Choice{byDay, byWeek, byMonth, byTechnician, byService, byReason},
		Filters:  []Choice{technicianFilter, serviceFilter},
		Measures: []Measure{
			{Key: "completed", Label: "Completed", Unit: unitCount,
				Definition: "Visits due in the window, up to today, that were completed."},
			{Key: "not_completed", Label: "Not completed", Unit: unitCount,
				Definition: "Visits due in the window, up to today, that were skipped, or are still scheduled or " +
					"under way after their day."},
			{Key: "cancelled", Label: "Cancelled", Unit: unitCount,
				Definition: "Visits due in the window that were cancelled: counted apart, never in the rate."},
			{Key: "completion_rate", Label: "Completion rate", Unit: unitRatio,
				Definition: "Completed divided by completed and not completed. Cancelled visits are in neither, so " +
					"reschedules and cancellations are reported beside it, not hidden in it."},
		}},
	{Key: "route-efficiency", Name: "Route efficiency",
		Description: "Each technician's day as planned against as done: the stops in the day's applied route plan, " +
			"the visits completed, and the plan's driving and time at stops.",
		Version: "route-efficiency/1", Chart: "bar", DefaultGroupBy: "technician", source: sourceRoutes,
		GroupBys: []Choice{byTechnician, byDay, byWeek, byMonth},
		Filters:  []Choice{technicianFilter},
		Measures: []Measure{
			{Key: "planned_stops", Label: "Planned stops", Unit: unitCount,
				Definition: "Stops in each technician's route in the newest applied plan for the day."},
			{Key: "completed_stops", Label: "Completed stops", Unit: unitCount,
				Definition: "Agreement visits the technician completed on the day, planned or not."},
			{Key: "stop_completion", Label: "Stops completed", Unit: unitRatio,
				Definition: "Completed stops divided by planned stops, on the days that had a plan."},
			{Key: "planned_drive_seconds", Label: "Planned driving", Unit: unitSeconds,
				Definition: "Driving the plan expects, back to the depot included. Actual driving isn't recorded " +
					"yet."},
			{Key: "planned_service_seconds", Label: "Planned time at stops", Unit: unitSeconds,
				Definition: "Time at stops the plan expects."},
		}},
	{Key: "agreements", Name: "Agreements",
		Description: "The agreements book: active, new, cancelled, renewals coming due, and the recurring revenue " +
			"they're worth.",
		Version: "agreements/1", Chart: "line", DefaultGroupBy: "month", source: sourceAgreements,
		GroupBys: []Choice{byDay, byWeek, byMonth, byService},
		Measures: []Measure{
			{Key: "active", Label: "Active", Unit: unitCount,
				Definition: "Agreements active or paused at the end of the period: started, not ended, not " +
					"cancelled. A seasonal agreement in its quiet months is still active."},
			{Key: "new", Label: "New", Unit: unitCount,
				Definition: "Agreements made in the period."},
			{Key: "cancelled", Label: "Cancelled", Unit: unitCount,
				Definition: "Agreements cancelled in the period, counted once each, on the day the cancellation " +
					"was made."},
			{Key: "renewals_due", Label: "Renewals due", Unit: unitCount,
				Definition: "Agreements whose end date falls in the period, not cancelled."},
			{Key: "recurring_revenue", Label: "Monthly recurring revenue", Unit: unitMoney,
				Definition: "What the agreements active at the end of the period are worth a month: each one's year " +
					"at its price (a period's price times the periods in a year, or a visit's times the visits its " +
					"recurrence makes in its first year), divided by 12."},
		}},
	{Key: "customers", Name: "Customers and churn",
		Description: "Customers with an active agreement, those gained and those lost: churn counted by customer, " +
			"not by agreement.",
		Version: "customers/1", Chart: "line", DefaultGroupBy: "month", source: sourceAgreements,
		GroupBys: []Choice{byDay, byWeek, byMonth},
		Measures: []Measure{
			{Key: "active_customers", Label: "Active customers", Unit: unitCount,
				Definition: "Customers with at least one agreement active or paused at the end of the period, each " +
					"counted once (by Customers' record, or by name where an agreement names none)."},
			{Key: "new_customers", Label: "New customers", Unit: unitCount,
				Definition: "Customers whose first agreement was made in the period."},
			{Key: "churned_customers", Label: "Churned customers", Unit: unitCount,
				Definition: "Customers active at the start of the period with no agreement active at its end."},
			{Key: "churn_rate", Label: "Churn rate", Unit: unitRatio,
				Definition: "Churned customers divided by those active at the start of the period plus those new " +
					"in it. Agreements cancelled before they started aren't churn: their customers were never active."},
		}},
	{Key: "products-applied", Name: "Products applied",
		Description: "What was applied, from application records: how many applications and how much, by product " +
			"and unit, the newest of each correction alone.",
		Version: "products-applied/1", Chart: "bar", DefaultGroupBy: "product", source: sourceApplications,
		GroupBys: []Choice{byProduct},
		Measures: []Measure{
			{Key: "applications", Label: "Applications", Unit: unitCount,
				Definition: "Application records applied in the window, on the local day they were applied; a " +
					"corrected record counts as its newest correction."},
			{Key: "amount", Label: "Amount applied", Unit: unitQuantity,
				Definition: "The amounts applied added up, in the unit the row names: a product in two units is " +
					"two rows, never converted."},
		}},
	{Key: "receivables", Name: "Receivables aging",
		Description: "What customers owe, by how long it's been owed, and what's been collected.",
		Version:     "receivables/1", Chart: "bar", DefaultGroupBy: "age",
		GroupBys: []Choice{{"age", "Age"}, {"customer", "Customer"}},
		Measures: []Measure{
			{Key: "outstanding", Label: "Outstanding", Unit: unitMoney,
				Definition: "Unpaid invoice balances, aged from each invoice's due date."},
		},
		UnavailableReason: "Invoicing isn't built yet: this report reads its events once it is."},
	{Key: "payments", Name: "Payments received",
		Description: "Payments received, by day and method.",
		Version:     "payments/1", Chart: "bar", DefaultGroupBy: "day",
		GroupBys: []Choice{byDay, byWeek, byMonth, {"method", "Method"}},
		Measures: []Measure{
			{Key: "received", Label: "Received", Unit: unitMoney,
				Definition: "Payments settled, less refunds, on the day they settled."},
		},
		UnavailableReason: "Payments aren't built yet: this report reads their events once they are."},
}

// definition is the report key names, and whether there's one.
func definition(key string) (Definition, bool) {
	for _, d := range definitions {
		if d.Key == key {
			return d, true
		}
	}
	return Definition{}, false
}

func (d Definition) allows(groupBy string) bool {
	for _, g := range d.GroupBys {
		if g.Key == groupBy {
			return true
		}
	}
	return false
}

func (d Definition) filters(key string) bool {
	for _, f := range d.Filters {
		if f.Key == key {
			return true
		}
	}
	return false
}

func (d Definition) measure(key string) (Measure, bool) {
	for _, m := range d.Measures {
		if m.Key == key {
			return m, true
		}
	}
	return Measure{}, false
}

// available is d as this install has it: a report reads only sources that are followed here.
func (s *Service) available(d Definition) Definition {
	var on bool
	switch d.source {
	case sourceVisits:
		on = s.sources.Agreements != nil || s.sources.FieldService != nil
	case sourceAgreements:
		on = s.sources.Agreements != nil
	case sourceRoutes:
		on = s.sources.Routing != nil
	case sourceApplications:
		on = s.sources.ApplicationRecords != nil
	}
	d.Available = on
	if !on && d.UnavailableReason == "" {
		d.UnavailableReason = "What it reads isn't running in this install."
	}
	if on {
		d.UnavailableReason = ""
	}
	return d
}
