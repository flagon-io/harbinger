package fieldservice

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client
// (services/fieldservice/client), in process or over the private network: never on the public API. Each acts in the
// workspace the call's service token carries, as the request it's made for does.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+fieldserviceclient.JobLookupsPath, s.jobLookupsEndpoint)
	mux.HandleFunc("POST "+fieldserviceclient.DoneJobsPath, s.doneJobsEndpoint)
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
		views, err = loadLines(ctx, q, rows)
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
		views, err = loadLines(ctx, q, rows)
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
		cj := fieldserviceclient.Job{ID: j.ID, Summary: j.Summary, Status: j.Status, CustomerID: j.Customer.ID,
			PlaceID: j.Place.ID, Lines: make([]fieldserviceclient.Line, 0, len(j.Lines)), Version: j.Version}
		for _, l := range j.Lines {
			cj.Lines = append(cj.Lines, fieldserviceclient.Line{ID: l.ID, ItemID: l.ItemID, Name: l.Name,
				Kind: l.Kind, Quantity: l.Quantity, UnitPrice: l.UnitPrice, TaxBehavior: l.TaxBehavior,
				TaxCode: l.TaxCode, Amount: l.Amount})
		}
		out.Jobs = append(out.Jobs, cj)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
