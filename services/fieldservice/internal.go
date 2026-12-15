package fieldservice

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/tenancy"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client
// (services/fieldservice/client), in process or over the private network: never on the public API. Each acts in the
// workspace the call's service token carries, as the request it's made for does, but a creation, which names its own:
// it's made for a customer's acceptance, which comes with no session. Other services' lists' related conditions on
// jobs are answered as their caller (filter.ServeIDs).
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+filter.IDsPath, filter.ServeIDs(map[string]filter.IDs{
		fieldserviceclient.JobObject.Key: s.jobsList().Answer}))
	mux.HandleFunc("POST "+fieldserviceclient.JobLookupsPath, s.jobLookupsEndpoint)
	mux.HandleFunc("POST "+fieldserviceclient.DoneJobsPath, s.doneJobsEndpoint)
	mux.HandleFunc("POST "+fieldserviceclient.OccurrenceJobsPath, s.occurrenceJobsEndpoint)
	mux.HandleFunc("POST "+fieldserviceclient.JobCreationsPath, s.jobCreationsEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	mux.HandleFunc("POST "+fieldserviceclient.PlanningVisitsPath, s.planningVisitsEndpoint)
	mux.HandleFunc("POST "+fieldserviceclient.VisitAssignmentsPath, s.visitAssignmentsEndpoint)
	return mux
}

func (s *Service) doneJobsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in fieldserviceclient.DoneJobsQuery
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		!in.From.Before(in.Until) || in.Until.Sub(in.From) > 93*24*time.Hour {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var views []view
	err := s.run(ctx, func(q *store.Queries) error {
		rows, err := q.DoneJobs(ctx, store.DoneJobsParams{FromAt: in.From, UntilAt: in.Until,
			RowLimit: fieldserviceclient.MaxDoneJobs + 1})
		if err != nil {
			return err
		}
		views, err = assemble(ctx, q, rows)
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "listing done jobs", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(views) > fieldserviceclient.MaxDoneJobs {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	s.writeJobs(w, r, views)
}

// jobCreationsEndpoint makes a job for work sold elsewhere, its lines at the prices they were sold at, in the
// workspace the call names: the customer's name and the place's address are copied as the public create copies them.
func (s *Service) jobCreationsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in fieldserviceclient.JobCreation
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 256<<10), &in); err != nil || in.Workspace.IsZero() ||
		in.ID.IsZero() || len(in.Lines) > 100 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := tenancy.WithTenant(r.Context(), in.Workspace.UUID())
	v, status, err := s.createSold(ctx, in)
	var refused huma.StatusError
	switch {
	case errors.As(err, &refused):
		w.WriteHeader(refused.GetStatus())
		return
	case err != nil:
		slog.ErrorContext(ctx, "making a job", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	j, err := toJob(v)
	if err != nil {
		slog.ErrorContext(ctx, "making a job", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, clientJob(j))
}

func (s *Service) createSold(ctx context.Context, in fieldserviceclient.JobCreation) (view, int, error) {
	summary := strings.TrimSpace(in.Summary)
	if summary == "" || len([]rune(summary)) > 200 {
		return view{}, 0, httpapi.Invalid("summary", "is 1 to 200 characters")
	}
	if err := httpapi.CheckClientID(in.ID.UUID(), "id"); err != nil {
		return view{}, 0, err
	}
	digest, err := httpapi.CreateDigest(in)
	if err != nil {
		return view{}, 0, err
	}
	id := in.ID.UUID()
	params := store.CreateJobParams{ID: &id, Summary: summary, Notes: in.Notes, CustomerID: in.CustomerID.UUID(),
		PlaceID: in.PlaceID.UUID(), CreateDigest: digest}
	at, err := s.locate(ctx, &in.CustomerID, in.PlaceID)
	if err != nil {
		return view{}, 0, err
	}
	params.CustomerName, params.PlaceLabel = at.customer.Name, at.place.Label
	if params.Address, err = at.address(); err != nil {
		return view{}, 0, err
	}
	if at.place.Point != nil {
		params.Longitude, params.Latitude = &at.place.Point.Longitude, &at.place.Point.Latitude
	}
	// A sold job comes with no promise of a time or a skill: route planning's defaults, as a create with none.
	w, err := checkWindows("arrival_windows", nil)
	if err != nil {
		return view{}, 0, err
	}
	params.ArrivalWindows, params.WindowFrom, params.WindowUntil = w.raw, w.from, w.until
	if params.RequiredSkills, err = checkSkills("required_skills", nil); err != nil {
		return view{}, 0, err
	}
	params.Priority = PriorityNormal
	lines := make([]store.AddLineParams, 0, len(in.Lines))
	for _, l := range in.Lines {
		quantity, err := money.Normalize(l.Quantity.Value)
		if err != nil || quantity == "0" {
			return view{}, 0, httpapi.Invalid("lines.quantity", "must be a decimal greater than 0")
		}
		price, err := money.Normalize(l.UnitPrice.Amount)
		if err != nil {
			return view{}, 0, httpapi.Invalid("lines.unit_price", "must be a decimal")
		}
		lid := l.ID.UUID()
		if err := httpapi.CheckClientID(lid, "lines.id"); err != nil {
			return view{}, 0, err
		}
		lines = append(lines, store.AddLineParams{ID: &lid, ItemID: l.ItemID.UUID(), Name: l.Name, Kind: l.Kind,
			Quantity: quantity, Unit: l.UnitPrice.Per, UnitPriceAmount: price, UnitPriceCurrency: l.UnitPrice.Currency,
			TaxBehavior: l.TaxBehavior, TaxCode: l.TaxCode, Duration: l.Duration})
	}
	return s.insertJob(ctx, params, lines, nil)
}

// clientJob is a job as another service reads it.
func clientJob(j Job) fieldserviceclient.Job {
	cj := fieldserviceclient.Job{ID: j.ID, Summary: j.Summary, Status: j.Status, CustomerID: j.Customer.ID,
		PlaceID: j.Place.ID, Lines: make([]fieldserviceclient.Line, 0, len(j.Lines)), Version: j.Version,
		Source: j.Source, AgreementID: j.AgreementID, OccurrenceID: j.OccurrenceID}
	for _, l := range j.Lines {
		cj.Lines = append(cj.Lines, fieldserviceclient.Line{ID: l.ID, ItemID: l.ItemID, Name: l.Name,
			Kind: l.Kind, Quantity: l.Quantity, UnitPrice: l.UnitPrice, TaxBehavior: l.TaxBehavior,
			TaxCode: l.TaxCode, Amount: l.Amount})
	}
	return cj
}

func (s *Service) jobLookupsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in fieldserviceclient.JobLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil ||
		len(in.IDs) > fieldserviceclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ids := make([]uuid.UUID, 0, len(in.IDs))
	for _, id := range in.IDs {
		ids = append(ids, id.UUID())
	}
	ctx := r.Context()
	var views []view
	err := s.run(ctx, func(q *store.Queries) error {
		if len(ids) == 0 {
			return nil
		}
		rows, err := q.ListJobs(ctx, store.ListJobsParams{Statuses: []string{}, Ids: ids, RowLimit: fieldserviceclient.MaxLookup})
		if err != nil {
			return err
		}
		views, err = assemble(ctx, q, rows)
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "looking up jobs", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	s.writeJobs(w, r, views)
}

// writeJobs answers jobs as other services read them.
func (s *Service) writeJobs(w http.ResponseWriter, r *http.Request, views []view) {
	ctx := r.Context()
	out := fieldserviceclient.JobLookupAnswer{Jobs: make([]fieldserviceclient.Job, 0, len(views))}
	for _, v := range views {
		j, err := toJob(v)
		if err != nil {
			slog.ErrorContext(ctx, "looking up jobs", "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		cj := clientJob(j)
		cj.Visit = visitState(v.latest())
		out.Jobs = append(out.Jobs, cj)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

var wants = []string{fieldserviceclient.WantOpen, fieldserviceclient.WantCancelled, fieldserviceclient.WantWithdrawn,
	fieldserviceclient.WantState}

func (s *Service) occurrenceJobsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in fieldserviceclient.OccurrenceJobs
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<20), &in); err != nil ||
		len(in.Jobs) > fieldserviceclient.MaxOccurrenceJobs {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	for _, it := range in.Jobs {
		bad := !slices.Contains(wants, it.Want) || it.ID.UUID() == uuid.Nil() || it.OccurrenceID.UUID() == uuid.Nil()
		if it.Want == fieldserviceclient.WantOpen {
			bad = bad || it.Summary == "" || it.Start.Validate() != nil || it.DurationSeconds < 60 ||
				it.DurationSeconds > 86400 || it.Window != nil && (it.Window.StartAt.Validate() != nil ||
				it.Window.EndAt.Validate() != nil || it.Window.StartAt.Zone != it.Start.Zone ||
				it.Window.EndAt.Zone != it.Start.Zone)
		}
		if bad {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	ctx := r.Context()
	states, err := s.occurrenceJobs(ctx, in.Jobs)
	if err != nil {
		slog.ErrorContext(ctx, "making occurrences' jobs", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, fieldserviceclient.OccurrenceJobsAnswer{Jobs: states})
}
