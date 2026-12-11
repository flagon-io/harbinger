package agreements

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/agreements/client),
// in process or over the private network: never on the public API. Invoicing reads what's billable here.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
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
