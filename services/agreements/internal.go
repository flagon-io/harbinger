package agreements

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/agreements/client),
// in process or over the private network: never on the public API. Its event log's feed, for followers; Quotes
// makes the agreement a customer accepted here; and Invoicing reads what's billable here.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+agreementsclient.CreationsPath, s.creationsEndpoint)
	mux.HandleFunc("POST "+agreementsclient.BillablesPath, s.billablesEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// creationsEndpoint makes an agreement in the workspace the call names, as the public create does: the same checks,
// the same history and occurrences, and the same answer to its ID sent again.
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

func (s *Service) billablesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in agreementsclient.BillablesQuery
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
		!in.From.Before(in.Until) || in.Until.Sub(in.From) > 93*24*time.Hour {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var agreements []store.AgreementsAgreement
	var occurrences []store.BillableOccurrencesRow
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		agreements, err = q.BillableAgreements(ctx, store.BillableAgreementsParams{FromOn: in.From, UntilOn: in.Until,
			RowLimit: agreementsclient.MaxBillables + 1})
		if err != nil {
			return err
		}
		occurrences, err = q.BillableOccurrences(ctx, store.BillableOccurrencesParams{FromAt: in.From,
			UntilAt: in.Until, RowLimit: agreementsclient.MaxBillables + 1})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "listing what's billable", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(agreements) > agreementsclient.MaxBillables || len(occurrences) > agreementsclient.MaxBillables {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	out := agreementsclient.Billables{Agreements: make([]agreementsclient.BillableAgreement, 0, len(agreements)),
		Occurrences: make([]agreementsclient.BillableOccurrence, 0, len(occurrences))}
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
	for _, o := range occurrences {
		b := agreementsclient.BillableOccurrence{ID: typeid.OccurrenceID(o.ID),
			AgreementID: typeid.AgreementID(o.AgreementID), CustomerID: typeid.CustomerID(*o.CustomerID),
			ServiceName: o.ServiceName, Price: money.Amount{Amount: *o.PriceAmount, Currency: o.Currency},
			CompletedAt: o.CompletedAt.UTC()}
		if o.PlaceID != nil {
			b.PlaceID = new(typeid.PlaceID(*o.PlaceID))
		}
		out.Occurrences = append(out.Occurrences, b)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
