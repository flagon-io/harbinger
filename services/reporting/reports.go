package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/reporting/internal/store"
)

const reportsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/reports"

// The longest window a report covers: about three years by week or month, a year and a month by day.
const (
	maxDays      = 400
	maxLongDays  = 3*366 + 1
	defaultRange = 30
)

func (s *Service) registerReports(api huma.API) {
	tags := []string{"Reports"}
	huma.Register(api, huma.Operation{
		OperationID: "list-reports", Method: http.MethodGet, Path: reportsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("reports:read", httpapi.Tool()),
		Summary:    "List reports",
		Description: "Every report, each a versioned definition: its measures, each saying what it counts and on " +
			"which clock, the groupings and filters it allows, and whether it can be asked here (`available`, " +
			"with why not when it can't).",
	}, s.listReports)
	huma.Register(api, huma.Operation{
		OperationID: "get-report", Method: http.MethodGet, Path: reportsPath + "/{reportId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("reports:read", httpapi.Tool()),
		Summary: "Run a report",
		Description: "Answers a report over a window of days (`from` to `to`, both included; the last 30 days " +
			"unless it says), its rows grouped as `group_by` says (the report's default unless it does), narrowed " +
			"by the filters it allows. Each row has a value for every measure, and `totals` the window's in all. " +
			"Money is in `currency`'s minor units; a ratio is 0 to 1. The answer carries the definition's " +
			"`version`. A report that can't be asked here is 409; a grouping or filter it doesn't allow is 422.",
	}, s.getReport)
	huma.Register(api, huma.Operation{
		OperationID: "get-report-csv", Method: http.MethodGet, Path: reportsPath + "/{reportId}/report.csv",
		Tags: tags, Security: read,
		Extensions: httpapi.Permission("reports:export", httpapi.NotTool("a file to download, for a person to keep")),
		Summary:    "Download a report as CSV",
		Description: "The same report as `GET /reports/{reportId}` with the same query, as CSV (text/csv): a header " +
			"row, a row for each of the report's rows, then a Total row. Each measure is a column, its unit in " +
			"its header; money is in major units with its currency in the header; every row carries the " +
			"definition's version in its last column. Text that starts as a spreadsheet formula would is written " +
			"after an apostrophe.",
		Responses: map[string]*huma.Response{"200": {
			Description: "The report, as CSV with a header row.",
			Content: map[string]*huma.MediaType{"text/csv": {
				Schema:  &huma.Schema{Type: huma.TypeString},
				Example: "Day,Completed visits,Revenue (USD),Average ticket (USD),version\r\n",
			}},
		}},
	}, s.getReportCSV)
}

type listReportsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listReportsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Definition `nullable:"false"`
}

func (s *Service) listReports(ctx context.Context, in *listReportsInput) (*listReportsOutput, error) {
	out := make([]Definition, 0, len(definitions))
	for _, d := range definitions {
		out = append(out, s.available(d))
	}
	out, link, err := page(ctx, in.Page, out, func(_ int, d Definition) string { return d.Key })
	if err != nil {
		return nil, err
	}
	return &listReportsOutput{Link: link, Body: out}, nil
}

// ReportInput asks a report.
type ReportInput struct {
	httpapi.InWorkspace
	ReportKey    string `path:"reportId" doc:"The report's ID: its key." example:"production"`
	From         string `query:"from" format:"date" doc:"The window's first day: 29 days before to unless it says." example:"2026-12-01"`
	To           string `query:"to" format:"date" doc:"The window's last day: today (UTC) unless it says." example:"2026-12-31"`
	GroupBy      string `query:"group_by" doc:"What its rows are grouped by: one of the report's group_bys, its default unless it says." example:"technician"`
	TechnicianID string `query:"technician_id" doc:"Only this technician's: a member (user_) or a resource (resource_), where the report allows it." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Service      string `query:"service" maxLength:"200" doc:"Only this service's, by its name, where the report allows it." example:"Quarterly pest treatment"`
}

// Row is one of a report's rows: its group, and a value for each measure.
type Row struct {
	Key    string             `json:"key" doc:"The group: a day (2006-01-02), a week (its Monday), a month (2006-01), a technician's ID, a service's name, a reason." example:"2026-12-08"`
	Label  string             `json:"label" doc:"The group in words: a technician's name, where it's known." example:"2026-12-08"`
	Values map[string]float64 `json:"values" doc:"Each measure's value, by its key." example:"{\"completed_visits\":12,\"revenue\":70800}"`
}

// Report is a report's answer.
type Report struct {
	Report   string             `json:"report" doc:"The report's key." example:"production"`
	Name     string             `json:"name" doc:"What it's called." example:"Production"`
	From     string             `json:"from" format:"date" doc:"The window's first day." example:"2026-12-01"`
	To       string             `json:"to" format:"date" doc:"The window's last day." example:"2026-12-31"`
	GroupBy  string             `json:"group_by" doc:"What its rows are grouped by." example:"day"`
	Version  string             `json:"version" doc:"The definition's version that computed it." example:"production/1"`
	Currency string             `json:"currency" doc:"The currency money is in, in its minor units: empty when nothing priced is in it." example:"USD"`
	Measures []Measure          `json:"measures" nullable:"false" doc:"The measures, in order."`
	Rows     []Row              `json:"rows" nullable:"false" doc:"The rows, in order of their group."`
	Totals   map[string]float64 `json:"totals" doc:"Each measure over the whole window." example:"{\"completed_visits\":12,\"revenue\":70800}"`
	AsOf     *time.Time         `json:"as_of" doc:"When it was computed, in UTC." example:"2026-12-10T15:00:00Z"`
}

type reportOutput struct {
	Body Report
}

func (s *Service) getReport(ctx context.Context, in *ReportInput) (*reportOutput, error) {
	r, err := s.report(ctx, in)
	if err != nil {
		return nil, err
	}
	return &reportOutput{Body: r}, nil
}

// asked is a report's query, checked.
type asked struct {
	def        Definition
	from, to   time.Time
	groupBy    string
	technician *uuid.UUID
	// technicianKind is the filter's kind: user or resource.
	technicianKind string
	service        *string
	today          time.Time
}

// resource is the technician filter as a resource's ID, for what's planned and done by resources (route plans): a
// member's ID matches none of them.
func (a asked) resource() *uuid.UUID {
	if a.technician == nil || a.technicianKind == "resource" {
		return a.technician
	}
	return new(uuid.Nil())
}

func invalid(location, message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.",
		&huma.ErrorDetail{Location: location, Message: message})
}

// check reads in against its report's definition.
func (s *Service) check(in *ReportInput) (asked, error) {
	d, ok := definition(in.ReportKey)
	if !ok {
		return asked{}, huma.Error404NotFound("There's no such report.")
	}
	d = s.available(d)
	if !d.Available {
		return asked{}, huma.Error409Conflict(d.UnavailableReason)
	}
	a := asked{def: d, groupBy: d.DefaultGroupBy, today: dateOf(s.now().UTC())}
	a.to = a.today
	if in.To != "" {
		t, err := time.Parse(time.DateOnly, in.To)
		if err != nil {
			return a, invalid("query.to", "is a day, such as 2026-12-31")
		}
		a.to = t
	}
	a.from = a.to.AddDate(0, 0, -(defaultRange - 1))
	if in.From != "" {
		f, err := time.Parse(time.DateOnly, in.From)
		if err != nil {
			return a, invalid("query.from", "is a day, such as 2026-12-01")
		}
		a.from = f
	}
	if a.from.After(a.to) {
		return a, invalid("query.from", "is on or before to")
	}
	if in.GroupBy != "" {
		if !d.allows(in.GroupBy) {
			return a, invalid("query.group_by", "is one of the report's group_bys")
		}
		a.groupBy = in.GroupBy
	}
	days := int(a.to.Sub(a.from).Hours()/24) + 1
	if a.groupBy == "day" && days > maxDays || days > maxLongDays {
		return a, invalid("query.from", "is at most "+strconv.Itoa(maxDays)+" days before to by day, or "+
			strconv.Itoa(maxLongDays)+" by anything else")
	}
	if in.TechnicianID != "" {
		if !d.filters("technician_id") {
			return a, invalid("query.technician_id", "isn't a filter this report allows")
		}
		prefix, u, err := typeid.Split(in.TechnicianID)
		if err != nil || prefix != "user" && prefix != "resource" {
			return a, invalid("query.technician_id", "is a member's ID (user_) or a resource's (resource_)")
		}
		a.technician, a.technicianKind = &u, prefix
	}
	if in.Service != "" {
		if !d.filters("service") {
			return a, invalid("query.service", "isn't a filter this report allows")
		}
		a.service = &in.Service
	}
	return a, nil
}

// report computes the report in asks.
func (s *Service) report(ctx context.Context, in *ReportInput) (Report, error) {
	a, err := s.check(in)
	if err != nil {
		return Report{}, err
	}
	var rows []Row
	totals := map[string]float64{}
	currency := ""
	err = s.run(ctx, func(q *store.Queries) (err error) {
		switch a.def.Key {
		case "production":
			rows, totals, currency, err = production(ctx, q, a)
		case "completion":
			rows, totals, err = completion(ctx, q, a)
		case "route-efficiency":
			rows, totals, err = routeEfficiency(ctx, q, a)
		case "agreements":
			rows, totals, currency, err = agreementsReport(ctx, q, a)
		case "customers":
			rows, totals, err = customersReport(ctx, q, a)
		case "products-applied":
			rows, totals, err = productsApplied(ctx, q, a)
		}
		return err
	})
	if err != nil {
		return Report{}, err
	}
	if a.groupBy == "technician" {
		rows = s.labelTechnicians(ctx, rows)
	}
	rows = everyBucket(a, rows)
	if rows == nil {
		rows = []Row{}
	}
	now := s.now().UTC()
	return Report{Report: a.def.Key, Name: a.def.Name, From: a.from.Format(time.DateOnly),
		To: a.to.Format(time.DateOnly), GroupBy: a.groupBy, Version: a.def.Version, Currency: currency,
		Measures: a.def.Measures, Rows: rows, Totals: totals, AsOf: &now}, nil
}

// everyBucket puts every day, week or month of the window in a series, an empty one with zeros, in order, so a chart
// never joins two points across what was really a zero.
func everyBucket(a asked, rows []Row) []Row {
	if a.groupBy != "day" && a.groupBy != "week" && a.groupBy != "month" {
		return rows
	}
	had := map[string]Row{}
	for _, r := range rows {
		had[r.Key] = r
	}
	var out []Row
	for day := a.from; !day.After(a.to); day = day.AddDate(0, 0, 1) {
		key := bucket(a.groupBy, day)
		if len(out) > 0 && out[len(out)-1].Key == key {
			continue
		}
		r, ok := had[key]
		if !ok {
			values := make(map[string]float64, len(a.def.Measures))
			for _, m := range a.def.Measures {
				values[m.Key] = 0
			}
			r = row(key, values)
		}
		out = append(out, r)
	}
	return out
}

// row is a row keyed as a query keyed it, labelled as it reads.
func row(key string, values map[string]float64) Row { return Row{Key: key, Label: key, Values: values} }

// ratio is n over d, or 0 over nothing.
func ratio(n, d float64) float64 {
	if d == 0 {
		return 0
	}
	return math.Round(n/d*10000) / 10000
}

func production(ctx context.Context, q *store.Queries, a asked) ([]Row, map[string]float64, string, error) {
	got, err := q.Production(ctx, store.ProductionParams{GroupBy: a.groupBy, FromOn: a.from, ToOn: a.to,
		TechnicianID: a.technician, Service: a.service})
	if err != nil {
		return nil, nil, "", err
	}
	var rows []Row
	var done, revenue, priced float64
	currency := ""
	for _, g := range got {
		rows = append(rows, row(g.Key, map[string]float64{"completed_visits": float64(g.Completed),
			"revenue": float64(g.Revenue), "average_ticket": math.Round(ratio(float64(g.Revenue), float64(g.Priced)))}))
		done, revenue, priced = done+float64(g.Completed), revenue+float64(g.Revenue), priced+float64(g.Priced)
		if currency == "" {
			currency = g.Currency
		}
	}
	return rows, map[string]float64{"completed_visits": done, "revenue": revenue,
		"average_ticket": math.Round(ratio(revenue, priced))}, currency, nil
}

func completion(ctx context.Context, q *store.Queries, a asked) ([]Row, map[string]float64, error) {
	got, err := q.Completion(ctx, store.CompletionParams{GroupBy: a.groupBy, Today: a.today, FromOn: a.from,
		ToOn: a.to, TechnicianID: a.technician, Service: a.service})
	if err != nil {
		return nil, nil, err
	}
	var rows []Row
	var done, missed, cancelled float64
	for _, g := range got {
		c, n, x := float64(g.Completed), float64(g.NotCompleted), float64(g.Cancelled)
		rows = append(rows, row(g.Key, map[string]float64{"completed": c, "not_completed": n, "cancelled": x,
			"completion_rate": ratio(c, c+n)}))
		done, missed, cancelled = done+c, missed+n, cancelled+x
	}
	return rows, map[string]float64{"completed": done, "not_completed": missed, "cancelled": cancelled,
		"completion_rate": ratio(done, done+missed)}, nil
}

// bucket is the group a day falls in, as the queries key it.
func bucket(groupBy string, day time.Time) string {
	switch groupBy {
	case "week":
		offset := (int(day.Weekday()) + 6) % 7 // back to Monday, as date_trunc's weeks are
		return day.AddDate(0, 0, -offset).Format(time.DateOnly)
	case "month":
		return day.Format("2006-01")
	}
	return day.Format(time.DateOnly)
}

func routeEfficiency(ctx context.Context, q *store.Queries, a asked) ([]Row, map[string]float64, error) {
	planned, err := q.PlannedRoutes(ctx, store.PlannedRoutesParams{FromOn: a.from, ToOn: a.to,
		ResourceID: a.resource()})
	if err != nil {
		return nil, nil, err
	}
	done, err := q.DoneByTechnicianDay(ctx, store.DoneByTechnicianDayParams{FromOn: a.from, ToOn: a.to,
		ResourceID: a.resource()})
	if err != nil {
		return nil, nil, err
	}
	key := func(technician uuid.UUID, day time.Time) string {
		if a.groupBy == "technician" {
			return "resource:" + technician.String()
		}
		return bucket(a.groupBy, day)
	}
	type sums struct{ planned, plannedDone, completed, drive, service float64 }
	groups := map[string]*sums{}
	at := func(k string) *sums {
		if groups[k] == nil {
			groups[k] = &sums{}
		}
		return groups[k]
	}
	type day struct {
		technician uuid.UUID
		on         string
	}
	plannedDays := map[day]bool{}
	for _, p := range planned {
		g := at(key(p.ResourceID, p.Day))
		g.planned += float64(p.PlannedStops)
		g.drive += float64(p.TravelSeconds)
		g.service += float64(p.ServiceSeconds)
		plannedDays[day{p.ResourceID, p.Day.Format(time.DateOnly)}] = true
	}
	for _, d := range done {
		g := at(key(d.ResourceID, d.Day))
		g.completed += float64(d.Completed)
		if plannedDays[day{d.ResourceID, d.Day.Format(time.DateOnly)}] {
			g.plannedDone += float64(d.Completed)
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var rows []Row
	var t sums
	for _, k := range keys {
		g := groups[k]
		rows = append(rows, row(k, map[string]float64{"planned_stops": g.planned, "completed_stops": g.completed,
			"stop_completion": ratio(g.plannedDone, g.planned), "planned_drive_seconds": g.drive,
			"planned_service_seconds": g.service}))
		t.planned, t.plannedDone, t.completed = t.planned+g.planned, t.plannedDone+g.plannedDone, t.completed+g.completed
		t.drive, t.service = t.drive+g.drive, t.service+g.service
	}
	return rows, map[string]float64{"planned_stops": t.planned, "completed_stops": t.completed,
		"stop_completion": ratio(t.plannedDone, t.planned), "planned_drive_seconds": t.drive,
		"planned_service_seconds": t.service}, nil
}

func productsApplied(ctx context.Context, q *store.Queries, a asked) ([]Row, map[string]float64, error) {
	got, err := q.ProductsApplied(ctx, store.ProductsAppliedParams{GroupBy: "", FromOn: a.from, ToOn: a.to})
	if err != nil {
		return nil, nil, err
	}
	var rows []Row
	var applications float64
	for _, g := range got {
		amount, _ := strconv.ParseFloat(g.Amount, 64)
		r := row(g.ProductName+" ("+g.AmountUnit+")", map[string]float64{"applications": float64(g.Applications),
			"amount": amount})
		rows = append(rows, r)
		applications += float64(g.Applications)
	}
	// Amounts in different units don't add up: the total counts applications alone.
	return rows, map[string]float64{"applications": applications}, nil
}

type reportCSVOutput struct {
	ContentType        string `header:"Content-Type" doc:"text/csv, as UTF-8."`
	ContentDisposition string `header:"Content-Disposition" doc:"The report as a file to save, named for the report and its window."`
	Body               []byte
}

func (s *Service) getReportCSV(ctx context.Context, in *ReportInput) (*reportCSVOutput, error) {
	r, err := s.report(ctx, in)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	group := r.GroupBy
	if d, ok := definition(r.Report); ok {
		for _, g := range d.GroupBys {
			if g.Key == r.GroupBy {
				group = g.Label
			}
		}
	}
	header := []string{group}
	for _, m := range r.Measures {
		header = append(header, columnName(m, r.Currency))
	}
	_ = w.Write(append(header, "version"))
	line := func(label string, values map[string]float64) []string {
		out := []string{cell(label)}
		for _, m := range r.Measures {
			v, ok := values[m.Key]
			if !ok {
				out = append(out, "")
				continue
			}
			out = append(out, formatValue(m.Unit, r.Currency, v))
		}
		return append(out, r.Version)
	}
	for _, row := range r.Rows {
		_ = w.Write(line(row.Label, row.Values))
	}
	_ = w.Write(line("Total", r.Totals))
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	name := r.Report + "-" + strings.ReplaceAll(r.From, "-", "") + "-" + strings.ReplaceAll(r.To, "-", "") + ".csv"
	return &reportCSVOutput{ContentType: "text/csv; charset=utf-8",
		ContentDisposition: `attachment; filename="` + name + `"`, Body: buf.Bytes()}, nil
}

// columnName is a measure's CSV header: its label, and its unit where the number alone wouldn't say.
func columnName(m Measure, currency string) string {
	switch m.Unit {
	case unitMoney:
		if currency != "" {
			return m.Label + " (" + currency + ")"
		}
	case unitSeconds:
		return m.Label + " (seconds)"
	case unitRatio:
		return m.Label + " (0 to 1)"
	}
	return m.Label
}

// formatValue is a value as its CSV cell: money in its currency's major units, to its minor unit's places; the rest
// as they are.
func formatValue(unit, currency string, v float64) string {
	if unit == unitMoney {
		places, ok := money.Exponent(currency)
		if !ok {
			places = 2
		}
		return strconv.FormatFloat(v/math.Pow10(places), 'f', places, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// cell is text as a CSV cell, written after an apostrophe when it starts as a spreadsheet formula would.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
