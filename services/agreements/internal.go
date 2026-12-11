package agreements

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/agreements/client),
// in process or over the private network: never on the public API. Routing plans the visits and assigns them here;
// Quotes makes the agreement a customer accepted.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+agreementsclient.PlanningVisitsPath, s.planningVisitsEndpoint)
	mux.HandleFunc("POST "+agreementsclient.AssignmentsPath, s.assignmentsEndpoint)
	mux.HandleFunc("POST "+agreementsclient.CreationsPath, s.creationsEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// creationsEndpoint makes an agreement in the workspace the call names, as the public create does: the same checks,
// the same history and visits, and the same answer to its ID sent again.
func (s *Service) creationsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Workspace typeid.WorkspaceID  `json:"workspace_id"`
		Agreement createAgreementBody `json:"agreement"`
	}
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil || in.Workspace.IsZero() ||
		in.Agreement.ID == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := tenancy.WithTenant(r.Context(), in.Workspace.UUID())
	out, err := s.createAgreement(ctx, &createAgreementInput{Body: in.Agreement})
	var refused huma.StatusError
	switch {
	case errors.As(err, &refused):
		w.WriteHeader(refused.GetStatus())
	case err != nil:
		slog.ErrorContext(ctx, "making an agreement", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(out.Status)
		_ = json.MarshalWrite(w, agreementsclient.Made{ID: out.Body.ID})
	}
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
	err := s.inWorkspace(ctx, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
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
	err := s.inWorkspace(ctx, in.Workspace.UUID(), func(tx pgx.Tx) error {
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
