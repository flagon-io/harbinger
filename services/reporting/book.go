package reporting

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/services/reporting/internal/store"
)

// The agreements and customers reports count the book of agreements on given days: which were active, which were
// made, which cancelled. Each agreement's status on a day is the status of its newest version made by then, so a
// past period is counted as it stood, not as the agreements stand now. A day ends at midnight UTC.

// book is the workspace's agreements made by the window's end, and each one's statuses, oldest first.
type book struct {
	agreements []store.ReportingAgreement
	statuses   map[uuid.UUID][]store.AgreementStatusesRow
}

func loadBook(ctx context.Context, q *store.Queries, until time.Time) (book, error) {
	agreements, err := q.AgreementsAsOf(ctx, until)
	if err != nil {
		return book{}, err
	}
	rows, err := q.AgreementStatuses(ctx, until)
	if err != nil {
		return book{}, err
	}
	b := book{agreements: agreements, statuses: map[uuid.UUID][]store.AgreementStatusesRow{}}
	for _, r := range rows {
		b.statuses[r.AgreementID] = append(b.statuses[r.AgreementID], r)
	}
	return b, nil
}

// statusAt is a's status at t: its newest version's made by then.
func (b book) statusAt(a store.ReportingAgreement, t time.Time) string {
	status := ""
	for _, s := range b.statuses[a.ID] {
		if s.At.After(t) {
			break
		}
		status = s.Status
	}
	if status == "" && !a.CreatedAt.After(t) {
		status = a.Status // made before its first event's time: as it is
	}
	return status
}

// activeAt is whether a was active (or paused) at t: made, started, not ended, not cancelled.
func (b book) activeAt(a store.ReportingAgreement, t time.Time) bool {
	day := dateOf(t.Add(-time.Nanosecond))
	if a.CreatedAt.After(t) || a.StartsOn.After(day) || a.EndsOn != nil && a.EndsOn.Before(day) {
		return false
	}
	s := b.statusAt(a, t)
	return s == "active" || s == "paused"
}

// cancelledIn is whether a was cancelled in [from, until): its first cancelled version in the window, after one that
// wasn't.
func (b book) cancelledIn(a store.ReportingAgreement, from, until time.Time) bool {
	before := ""
	for _, s := range b.statuses[a.ID] {
		if !s.At.Before(until) {
			break
		}
		if s.Status == "cancelled" && before != "cancelled" && !s.At.Before(from) {
			return true
		}
		before = s.Status
	}
	return false
}

// customerOf is who a's customer is, once: Customers' record, or its name where it names none.
func customerOf(a store.ReportingAgreement) string {
	if a.CustomerID != nil {
		return a.CustomerID.String()
	}
	return "name:" + strings.ToLower(strings.TrimSpace(a.CustomerName))
}

// period is one of a report's periods: [from, until), its key as the queries key it.
type period struct {
	key         string
	from, until time.Time
}

// periods are the window's periods by groupBy (day, week or month), each cut to the window.
func periods(groupBy string, from, to time.Time) []period {
	end := to.AddDate(0, 0, 1)
	var out []period
	for day := from; day.Before(end); {
		key := bucket(groupBy, day)
		next := day.AddDate(0, 0, 1)
		switch groupBy {
		case "week":
			for next.Before(end) && bucket(groupBy, next) == key {
				next = next.AddDate(0, 0, 1)
			}
		case "month":
			next = time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			if next.After(end) {
				next = end
			}
		}
		out = append(out, period{key: key, from: day, until: next})
		day = next
	}
	return out
}

// bookMeasures are the agreements report's measures over agreements in p.
func (b book) measures(agreements []store.ReportingAgreement, p period) (map[string]float64, string) {
	var active, made, cancelled, renewals, monthly float64
	currency := ""
	for _, a := range agreements {
		if b.activeAt(a, p.until) {
			active++
			monthly += float64(a.AnnualAmount) / 12
			if currency == "" {
				currency = a.Currency
			}
		}
		if !a.CreatedAt.Before(p.from) && a.CreatedAt.Before(p.until) {
			made++
		}
		if b.cancelledIn(a, p.from, p.until) {
			cancelled++
		}
		if a.EndsOn != nil && !a.EndsOn.Before(p.from) && a.EndsOn.Before(p.until) &&
			b.statusAt(a, p.until) != "cancelled" {
			renewals++
		}
	}
	return map[string]float64{"active": active, "new": made, "cancelled": cancelled, "renewals_due": renewals,
		"recurring_revenue": math.Round(monthly)}, currency
}

func agreementsReport(ctx context.Context, q *store.Queries, a asked) ([]Row, map[string]float64, string, error) {
	whole := period{key: "", from: a.from, until: a.to.AddDate(0, 0, 1)}
	b, err := loadBook(ctx, q, whole.until)
	if err != nil {
		return nil, nil, "", err
	}
	totals, currency := b.measures(b.agreements, whole)
	var rows []Row
	if a.groupBy == "service" {
		byService := map[string][]store.ReportingAgreement{}
		for _, ag := range b.agreements {
			byService[ag.ServiceName] = append(byService[ag.ServiceName], ag)
		}
		names := make([]string, 0, len(byService))
		for n := range byService {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			values, _ := b.measures(byService[n], whole)
			rows = append(rows, row(n, values))
		}
		return rows, totals, currency, nil
	}
	for _, p := range periods(a.groupBy, a.from, a.to) {
		values, _ := b.measures(b.agreements, p)
		rows = append(rows, row(p.key, values))
	}
	return rows, totals, currency, nil
}

// customers are the customers active at t, each once.
func (b book) customersAt(t time.Time) map[string]bool {
	out := map[string]bool{}
	for _, a := range b.agreements {
		if b.activeAt(a, t) {
			out[customerOf(a)] = true
		}
	}
	return out
}

func (b book) customerMeasures(first map[string]time.Time, p period) map[string]float64 {
	start, end := b.customersAt(p.from), b.customersAt(p.until)
	var made, churned float64
	for _, at := range first {
		if !at.Before(p.from) && at.Before(p.until) {
			made++
		}
	}
	for c := range start {
		if !end[c] {
			churned++
		}
	}
	return map[string]float64{"active_customers": float64(len(end)), "new_customers": made,
		"churned_customers": churned, "churn_rate": ratio(churned, float64(len(start))+made)}
}

func customersReport(ctx context.Context, q *store.Queries, a asked) ([]Row, map[string]float64, error) {
	whole := period{from: a.from, until: a.to.AddDate(0, 0, 1)}
	b, err := loadBook(ctx, q, whole.until)
	if err != nil {
		return nil, nil, err
	}
	// Each customer's first agreement: when they became one.
	first := map[string]time.Time{}
	for _, ag := range b.agreements {
		c := customerOf(ag)
		if at, ok := first[c]; !ok || ag.CreatedAt.Before(at) {
			first[c] = ag.CreatedAt
		}
	}
	var rows []Row
	for _, p := range periods(a.groupBy, a.from, a.to) {
		rows = append(rows, row(p.key, b.customerMeasures(first, p)))
	}
	return rows, b.customerMeasures(first, whole), nil
}
