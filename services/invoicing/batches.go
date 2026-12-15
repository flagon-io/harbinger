package invoicing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tax"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	invoicingclient "github.com/flagon-io/harbinger/services/invoicing/client"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
)

// jobLines are a done job's lines, at the prices they were added at.
func jobLines(lines []fieldserviceclient.Line) []draftLine {
	out := make([]draftLine, 0, len(lines))
	for _, l := range lines {
		d := draftLine{kind: "item", description: l.Name, quantity: l.Quantity, unitPrice: l.UnitPrice,
			amount: l.Amount.Amount, taxCode: l.TaxCode, behavior: l.TaxBehavior}
		if d.behavior == "" {
			d.behavior = tax.Exclusive
		}
		if !l.ItemID.IsZero() {
			id := l.ItemID.UUID()
			d.item = &id
		} else {
			d.kind = "free"
		}
		out = append(out, d)
	}
	return out
}

// oneOf is a line of one, at amount.
func oneOf(description string, amount money.Amount, kind string) draftLine {
	return draftLine{kind: kind, description: description, quantity: money.Quantity{Value: "1", Unit: "each"},
		unitPrice: money.Rate{Amount: fmt.Sprint(amount.Amount), Currency: amount.Currency, Per: "each"},
		amount:    amount.Amount, behavior: tax.Exclusive}
}

const batchesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/invoice-batches"

// Batch is what a batch made.
type Batch struct {
	Source   string             `json:"source" enum:"jobs,visits,agreements,late_fees" doc:"What it billed." example:"jobs"`
	Created  []typeid.InvoiceID `json:"created" nullable:"false" doc:"The invoices it made."`
	Skipped  int                `json:"skipped" doc:"How many were invoiced already, or couldn't be: each is billed once." example:"2"`
	Failures []string           `json:"failures" nullable:"false" doc:"Why any couldn't be, one each." example:"[\"job_01kc54x3swfmn9p7jcbnq7z2mv: the customer has no currency\"]"`
}

func (s *Service) registerBatches(api huma.API) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invoice-batch", Method: http.MethodPost, Path: batchesPath, Tags: tags,
		Security:   auth.Workspace(scope.InvoicesWrite),
		Extensions: httpapi.Permission("invoicing.invoice:create", httpapi.App(App), httpapi.Tool()),
		Summary:    "Invoice everything billable in a span",
		Description: "Makes an invoice for each thing billable in [from, until) not invoiced yet: `jobs`, every " +
			"done job; `visits`, every completed visit on an agreement billed by the visit; `agreements`, each " +
			"period of an agreement billed by the period that starts in the span; `late_fees`, a late fee on " +
			"each invoice past due by the workspace's days as of `until`, by its late fee rule. Each is billed " +
			"once, however often a batch runs. With `issue`, each is issued as it's made (and autopay charges). " +
			"Spans are at most 93 days.",
	}), s.createBatch)
}

type batchInput struct {
	httpapi.InWorkspace
	Body struct {
		Source string `json:"source" enum:"jobs,visits,agreements,late_fees" doc:"What to bill." example:"jobs"`
		From   string `json:"from" format:"date" doc:"The span's first day." example:"2026-12-01"`
		Until  string `json:"until" format:"date" doc:"The day after the span's last." example:"2027-01-01"`
		Issue  bool   `json:"issue,omitempty" required:"false" doc:"Issue each invoice as it's made." example:"true"`
	}
}

type batchOutput struct {
	Body Batch
}

func (s *Service) createBatch(ctx context.Context, in *batchInput) (*batchOutput, error) {
	from, err := time.Parse(time.DateOnly, in.Body.From)
	if err != nil {
		return nil, httpapi.Invalid("body.from", "must be a date, YYYY-MM-DD")
	}
	until, err := time.Parse(time.DateOnly, in.Body.Until)
	if err != nil || !from.Before(until) || until.Sub(from) > 93*24*time.Hour {
		return nil, httpapi.Invalid("body.until", "must be a date after from, at most 93 days on")
	}
	// Making the drafts is invoicing.invoice:create, the edge's; issuing them as they're made is issuing too.
	if in.Body.Issue {
		if err := access.Require(ctx, invoicingclient.IssueInvoices); err != nil {
			return nil, err
		}
	}
	b, err := s.batch(ctx, in.Body.Source, from, until, in.Body.Issue)
	if err != nil {
		return nil, err
	}
	return &batchOutput{Body: b}, nil
}

// billable is one thing to bill.
type billable struct {
	key  string
	args draftArgs
}

// batch bills what's billable from source in [from, until), each once.
func (s *Service) batch(ctx context.Context, source string, from, until time.Time, issue bool) (Batch, error) {
	out := Batch{Source: source, Created: []typeid.InvoiceID{}, Failures: []string{}}
	var todo []billable
	var kind string
	var err error
	switch source {
	case "jobs":
		kind = "job"
		todo, err = s.billableJobs(ctx, from, until)
	case "visits", "agreements":
		todo, kind, err = s.billableAgreements(ctx, source, from, until)
	case "late_fees":
		kind = "late_fee"
		todo, err = s.lateFees(ctx, until)
	default:
		return out, httpapi.Invalid("body.source", "must be jobs, visits, agreements or late_fees")
	}
	if err != nil {
		return out, err
	}
	keys := make([]string, 0, len(todo))
	for _, t := range todo {
		keys = append(keys, t.key)
	}
	var done []string
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		done, err = q.InvoicedSources(ctx, store.InvoicedSourcesParams{SourceKind: kind, SourceKeys: keys})
		return err
	}); err != nil {
		return out, err
	}
	invoiced := map[string]bool{}
	for _, k := range done {
		invoiced[k] = true
	}
	for _, t := range todo {
		if invoiced[t.key] {
			out.Skipped++
			continue
		}
		t.args.id, t.args.sourceKind, t.args.sourceKey = uuid.NewV7(), kind, t.key
		row, made, err := s.makeDraft(ctx, t.args)
		var se huma.StatusError
		switch {
		case errors.As(err, &se):
			out.Skipped++
			if se.GetStatus() != http.StatusConflict {
				out.Failures = append(out.Failures, t.key+": "+se.Error())
			}
			continue
		case err != nil:
			return out, err
		case !made:
			out.Skipped++
			continue
		}
		if issue {
			var v []view
			if err := s.run(ctx, func(q *store.Queries) (err error) {
				v, err = load(ctx, q, []store.InvoicingInvoice{row})
				return err
			}); err != nil {
				return out, err
			}
			if err := s.issue(ctx, v[0], s.today()); err != nil {
				return out, err
			}
		}
		out.Created = append(out.Created, typeid.InvoiceID(row.ID))
	}
	return out, nil
}

func (s *Service) billableJobs(ctx context.Context, from, until time.Time) ([]billable, error) {
	done, err := s.jobs.DoneJobs(ctx, from, until)
	if errors.Is(err, fieldserviceclient.ErrTooMany) {
		return nil, httpapi.Invalid("body.until", "more jobs were done in the span than a batch takes: bill a "+
			"shorter span")
	}
	if err != nil {
		return nil, err
	}
	out := make([]billable, 0, len(done))
	for _, j := range done {
		if len(j.Lines) == 0 {
			continue
		}
		a := draftArgs{customer: j.CustomerID.UUID(), prepriced: jobLines(j.Lines), memo: j.Summary}
		if !j.PlaceID.IsZero() {
			p := j.PlaceID.UUID()
			a.place = &p
		}
		out = append(out, billable{key: j.ID.String(), args: a})
	}
	return out, nil
}

// billableAgreements are completed visits (source visits), or agreements' periods starting in the span (agreements).
func (s *Service) billableAgreements(ctx context.Context, source string, from, until time.Time) ([]billable, string,
	error) {
	b, err := s.agreements.Billable(ctx, typeid.WorkspaceID(workspaceOf(ctx)), from, until)
	if errors.Is(err, agreementsclient.ErrTooMany) {
		return nil, "", httpapi.Invalid("body.until", "more is billable in the span than a batch takes: bill a "+
			"shorter span")
	}
	if err != nil {
		return nil, "", err
	}
	var out []billable
	if source == "visits" {
		for _, v := range b.Occurrences {
			a := draftArgs{customer: v.CustomerID.UUID(), currency: v.Price.Currency,
				prepriced: []draftLine{oneOf(v.ServiceName+", "+v.CompletedAt.Format("January 2, 2006"), v.Price,
					"free")}}
			if v.PlaceID != nil {
				p := v.PlaceID.UUID()
				a.place = &p
			}
			out = append(out, billable{key: v.ID.String(), args: a})
		}
		return out, "visit", nil
	}
	for _, ag := range b.Agreements {
		for _, pd := range periods(ag.StartsOn, ag.EndsOn, ag.Per, from, until) {
			start, end := pd.start, pd.end
			a := draftArgs{customer: ag.CustomerID.UUID(), currency: ag.Price.Currency,
				prepriced: []draftLine{oneOf(ag.ServiceName+", "+start.Format("Jan 2, 2006")+" to "+
					end.AddDate(0, 0, -1).Format("Jan 2, 2006"), ag.Price, "free")}}
			if ag.PlaceID != nil {
				p := ag.PlaceID.UUID()
				a.place = &p
			}
			out = append(out, billable{key: ag.ID.String() + ":" + start.Format(time.DateOnly), args: a})
		}
	}
	return out, "agreement", nil
}

// months is how many months a period of per spans: P1M, P3M, P6M or P1Y; 0 for any other.
func months(per string) int {
	switch per {
	case "P1M":
		return 1
	case "P3M":
		return 3
	case "P6M":
		return 6
	case "P1Y":
		return 12
	}
	return 0
}

// addMonths is t n months on, on the same day of the month or the month's last day when it has fewer: a period from
// the 31st starts on the 28th in February and on the 31st again in March, never drifting.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

// period is one billing period of an agreement: [start, end).
type period struct{ start, end time.Time }

// periods are an agreement's periods, counted from startsOn every per, that start in [from, until) and before
// endsOn ("" for none). Each is counted from startsOn, never from the one before, so none drifts.
func periods(startsOn, endsOn, per string, from, until time.Time) []period {
	start, err := time.Parse(time.DateOnly, startsOn)
	step := months(per)
	if err != nil || step == 0 {
		return nil
	}
	var end time.Time
	if endsOn != "" {
		if end, err = time.Parse(time.DateOnly, endsOn); err != nil {
			return nil
		}
	}
	var out []period
	for i := range 1200 {
		t := addMonths(start, i*step)
		if !t.Before(until) || !end.IsZero() && !t.Before(end) {
			break
		}
		if !t.Before(from) {
			out = append(out, period{start: t, end: addMonths(start, (i+1)*step)})
		}
	}
	return out
}

// lateFees are a late fee for each open invoice past due by the workspace's days as of asOf, by its rule: a new
// invoice each, never a change to the late one.
func (s *Service) lateFees(ctx context.Context, asOf time.Time) ([]billable, error) {
	var set store.InvoicingSetting
	var late []store.InvoicingInvoice
	err := s.run(ctx, func(q *store.Queries) (err error) {
		if set, err = settings(ctx, q); err != nil {
			return err
		}
		before := asOf.AddDate(0, 0, -int(set.LateFeeAfterDays))
		late, err = q.OverdueInvoices(ctx, &before)
		return err
	})
	if err != nil || set.LateFeeKind == "none" {
		return nil, err
	}
	out := make([]billable, 0, len(late))
	for _, r := range late {
		fee, err := lateFee(set, balanceOf(r))
		if err != nil {
			return nil, err
		}
		if fee <= 0 {
			continue
		}
		number := ""
		if r.Number != nil {
			number = *r.Number
		}
		a := draftArgs{customer: r.CustomerID, currency: r.Currency, place: r.PlaceID,
			memo:      "Late fee on invoice " + number + ", past due since " + r.DueOn.Format("January 2, 2006"),
			prepriced: []draftLine{oneOf("Late fee on invoice "+number, money.Amount{Amount: fee, Currency: r.Currency}, "late_fee")}}
		a.prepriced[0].taxCode = "late_fee"
		out = append(out, billable{key: r.ID.String(), args: a})
	}
	return out, nil
}

// lateFee is the fee on a balance by the workspace's rule: a flat amount, or a percent of the balance, rounded half to
// even.
func lateFee(set store.InvoicingSetting, balance int64) (int64, error) {
	switch set.LateFeeKind {
	case "flat":
		return set.LateFeeAmount, nil
	case "percent":
		p, err := money.ParseDecimal(set.LateFeePercent)
		if err != nil {
			return 0, err
		}
		return money.RoundHalfEven(new(big.Rat).Quo(new(big.Rat).Mul(p, big.NewRat(balance, 1)), big.NewRat(100, 1)))
	}
	return 0, nil
}

type agreementsPayload struct {
	Workspace uuid.UUID `json:"workspace"`
}

// agreementsJob is the daily run billing a workspace's agreements, while its settings say to: each period starting
// today, and each visit completed yesterday or today, issued.
func (s *Service) agreementsJob(ctx context.Context, j jobs.Job) error {
	var pl agreementsPayload
	if err := j.Decode(&pl); err != nil {
		return jobs.Fail(err)
	}
	ctx = tenancy.WithTenant(ctx, pl.Workspace)
	var on bool
	err := database.InTenant(ctx, s.pool, pl.Workspace, func(tx pgx.Tx) error {
		set, err := settings(ctx, store.New(tx))
		on = set.BillAgreements
		return err
	})
	if err != nil || !on {
		return err
	}
	today := s.today()
	for _, source := range []string{"agreements", "visits"} {
		from := today
		if source == "visits" {
			from = today.AddDate(0, 0, -1)
		}
		b, err := s.batch(ctx, source, from, today.AddDate(0, 0, 1), true)
		if err != nil {
			return err
		}
		if len(b.Failures) > 0 {
			slog.WarnContext(ctx, "billing agreements left some unbilled", "from", source,
				"failures", len(b.Failures))
		}
	}
	return nil
}

// scheduleAgreements makes, or stops, a workspace's daily run billing its agreements.
func scheduleAgreements(ctx context.Context, tx pgx.Tx, workspace uuid.UUID, on bool) error {
	key := "agreements:" + workspace.String()
	if !on {
		return queue.Cancel(ctx, tx, agreementsKind, key)
	}
	return queue.Schedule(ctx, tx, agreementsKind, key, agreementsPayload{Workspace: workspace}, 24*time.Hour)
}

// rateTable is the workspace's own tax rates, as a tax provider: the most particular rate on file for the place and
// the line's code, the region's before the country's, the code's before any code's.
type rateTable struct{ s *Service }

func (t rateTable) Rates(ctx context.Context, place tax.Place, _ string, lines []tax.Line) ([]tax.Rate, error) {
	out := make([]tax.Rate, len(lines))
	var rates []store.InvoicingTaxRate
	if place.Country != "" {
		err := t.s.run(ctx, func(q *store.Queries) (err error) {
			rates, err = q.RatesFor(ctx, store.RatesForParams{Country: strings.ToUpper(place.Country),
				Region: strings.ToUpper(place.Region)})
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	for i, l := range lines {
		best, score := (*store.InvoicingTaxRate)(nil), -1
		for k, r := range rates {
			if r.TaxCode != "" && r.TaxCode != l.Code {
				continue
			}
			sc := 0
			if r.Region != "" {
				sc += 2
			}
			if r.TaxCode != "" {
				sc++
			}
			if sc > score {
				best, score = &rates[k], sc
			}
		}
		switch {
		case best == nil:
			out[i] = tax.Rate{Reason: tax.NotRegistered}
		case isZero(best.Percent):
			out[i] = tax.Rate{Percent: best.Percent, Reason: tax.ZeroRated, Jurisdiction: jurisdiction(*best)}
		default:
			out[i] = tax.Rate{Percent: best.Percent, Reason: tax.Taxable, Jurisdiction: jurisdiction(*best)}
		}
	}
	return out, nil
}

func isZero(percent string) bool {
	r, err := money.ParseDecimal(percent)
	return err == nil && r.Sign() == 0
}

func jurisdiction(r store.InvoicingTaxRate) string {
	if r.Region == "" {
		return r.Country
	}
	return r.Country + "-" + r.Region
}
