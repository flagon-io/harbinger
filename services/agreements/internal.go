package agreements

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/agreements/client),
// in process or over the private network: never on the public API. Routing plans the visits and assigns them here.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+agreementsclient.PlanningVisitsPath, s.planningVisitsEndpoint)
	mux.HandleFunc("POST "+agreementsclient.AssignmentsPath, s.assignmentsEndpoint)
	mux.HandleFunc("POST "+agreementsclient.BillablesPath, s.billablesEndpoint)
	return mux
}

func (s *Service) billablesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in agreementsclient.BillablesQuery
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
		!in.From.Before(in.Until) || in.Until.Sub(in.From) > 93*24*time.Hour {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var agreements []store.AgreementsAgreement
	var visits []store.BillableVisitsRow
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		agreements, err = q.BillableAgreements(ctx, store.BillableAgreementsParams{FromOn: in.From, UntilOn: in.Until,
			RowLimit: agreementsclient.MaxBillables + 1})
		if err != nil {
			return err
		}
		visits, err = q.BillableVisits(ctx, store.BillableVisitsParams{FromAt: in.From, UntilAt: in.Until,
			RowLimit: agreementsclient.MaxBillables + 1})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "listing what's billable", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(agreements) > agreementsclient.MaxBillables || len(visits) > agreementsclient.MaxBillables {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	out := agreementsclient.Billables{Agreements: make([]agreementsclient.BillableAgreement, 0, len(agreements)),
		Visits: make([]agreementsclient.BillableVisit, 0, len(visits))}
	for _, a := range agreements {
		b := agreementsclient.BillableAgreement{ID: typeid.AgreementID(a.ID),
			CustomerID: typeid.CustomerID(*a.CustomerID), ServiceName: a.ServiceName,
			Price: money.Amount{Amount: a.PriceAmount, Currency: a.Currency}, Per: a.PricePer,
			StartsOn: a.StartsOn.Format(time.DateOnly)}
		if a.PlaceID != nil {
			b.PlaceID = new(typeid.PlaceID(*a.PlaceID))
		}
		if a.EndsOn != nil {
			b.EndsOn = a.EndsOn.Format(time.DateOnly)
		}
		out.Agreements = append(out.Agreements, b)
	}
	for _, v := range visits {
		b := agreementsclient.BillableVisit{ID: typeid.VisitID(v.ID), AgreementID: typeid.AgreementID(v.AgreementID),
			CustomerID: typeid.CustomerID(*v.CustomerID), ServiceName: v.ServiceName,
			Price: money.Amount{Amount: *v.PriceAmount, Currency: v.Currency}, CompletedAt: v.CompletedAt.UTC()}
		if v.PlaceID != nil {
			b.PlaceID = new(typeid.PlaceID(*v.PlaceID))
		}
		out.Visits = append(out.Visits, b)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

func (s *Service) planningVisitsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in agreementsclient.PlanningVisits
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
		!in.From.Before(in.Until) || in.Until.Sub(in.From) > 62*24*time.Hour {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var rows []store.AgreementsVisit
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListVisits(ctx, store.ListVisitsParams{FromAt: in.From, UntilAt: in.Until,
			Status: new("scheduled"), RowLimit: agreementsclient.MaxPlanningVisits + 1})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "listing the visits to plan", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(rows) > agreementsclient.MaxPlanningVisits {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	out := agreementsclient.PlannableVisits{Visits: make([]agreementsclient.PlannableVisit, 0, len(rows))}
	for _, v := range rows {
		var a AgreementAddress
		_ = json.Unmarshal(v.Address, &a) // written by us, always an address
		pv := agreementsclient.PlannableVisit{ID: typeid.VisitID(v.ID), AgreementID: typeid.AgreementID(v.AgreementID),
			Local: v.ScheduledLocal.Format(recurrence.LocalLayout), Zone: v.Zone, At: v.ScheduledAt.UTC(),
			DurationSeconds: v.DurationSeconds, CustomerName: v.CustomerName, ServiceName: v.ServiceName,
			PostalCode: a.PostalCode, AddressLine: a.OneLine(), Longitude: v.Longitude, Latitude: v.Latitude,
			RoutePosition: v.RoutePosition}
		if v.TechnicianID != nil {
			pv.TechnicianID = new(typeid.UserID(*v.TechnicianID))
		}
		out.Visits = append(out.Visits, pv)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

func (s *Service) assignmentsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in agreementsclient.Assignments
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<20), &in); err != nil || in.Workspace.IsZero() ||
		len(in.Assignments) > agreementsclient.MaxPlanningVisits {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := agreementsclient.Assigned{Skipped: []typeid.VisitID{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, a := range in.Assignments {
			cur, err := q.LockVisit(ctx, a.Visit.UUID())
			if errors.Is(err, pgx.ErrNoRows) {
				out.Skipped = append(out.Skipped, a.Visit)
				continue
			}
			if err != nil {
				return err
			}
			if cur.Status != "scheduled" {
				out.Skipped = append(out.Skipped, a.Visit)
				continue
			}
			loc, err := time.LoadLocation(cur.Zone)
			if err != nil {
				return err
			}
			at, err := recurrence.ParseLocal(a.Local, loc)
			if err != nil {
				return errBadAssignment
			}
			p := store.AssignVisitParams{ID: cur.ID, RoutePosition: a.RoutePosition, ScheduledLocal: wall(at),
				ScheduledAt: at.UTC()}
			if a.Technician != nil {
				p.TechnicianID = new(a.Technician.UUID())
			}
			if same(cur, p) { // assigned so already: a retry changes nothing more
				out.Assigned++
				continue
			}
			if _, err := q.AssignVisit(ctx, p); err != nil {
				return err
			}
			out.Assigned++
		}
		return nil
	})
	if errors.Is(err, errBadAssignment) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "assigning visits", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

var errBadAssignment = errors.New("agreements: an assignment's local time isn't one")

// same says whether p would leave v as it is.
func same(v store.AgreementsVisit, p store.AssignVisitParams) bool {
	eqU := (v.TechnicianID == nil) == (p.TechnicianID == nil) &&
		(v.TechnicianID == nil || *v.TechnicianID == *p.TechnicianID)
	eqP := (v.RoutePosition == nil) == (p.RoutePosition == nil) &&
		(v.RoutePosition == nil || *v.RoutePosition == *p.RoutePosition)
	return eqU && eqP && v.ScheduledAt.Equal(p.ScheduledAt)
}
