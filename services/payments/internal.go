package payments

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/tenancy"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/payments/client), in
// process or over the private network: never on the public API. Each acts in the workspace the call's service token
// carries.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+paymentsclient.ChargesPath, s.chargesEndpoint)
	mux.HandleFunc("POST "+paymentsclient.PaymentLookupsPath, s.lookupsEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

func (s *Service) chargesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in paymentsclient.ChargeRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Key == "" ||
		len(in.Key) > 200 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	ws, ok := tenancy.FromContext(ctx)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	args := chargeArgs{ID: uuid.NewV7(), Customer: in.Customer.UUID(), Amount: in.Amount, Key: "client:" + in.Key,
		Description: in.Description, Reference: in.Reference}
	if in.Method != nil {
		m := in.Method.UUID()
		args.Method = &m
	}
	row, err := s.charge(ctx, ws, args)
	var se huma.StatusError
	switch {
	case errors.Is(err, errNoAccount) || errors.Is(err, errProviderOff):
		w.WriteHeader(http.StatusConflict)
		return
	case errors.Is(err, errNoMethod) || errors.As(err, &se) && se.GetStatus() == http.StatusUnprocessableEntity:
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	case err != nil:
		slog.ErrorContext(ctx, "taking a payment", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	s.writePayments(w, r, []store.PaymentsPayment{row}, true)
}

func (s *Service) lookupsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in paymentsclient.PaymentLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil ||
		len(in.IDs) > paymentsclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ids := make([]uuid.UUID, 0, len(in.IDs))
	for _, id := range in.IDs {
		ids = append(ids, id.UUID())
	}
	var rows []store.PaymentsPayment
	ctx := r.Context()
	err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.PaymentsByID(ctx, ids)
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "looking up payments", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	s.writePayments(w, r, rows, false)
}

// writePayments answers payments as other services read them: one alone, or a lookup's.
func (s *Service) writePayments(w http.ResponseWriter, r *http.Request, rows []store.PaymentsPayment, one bool) {
	ctx := r.Context()
	var shown []Payment
	err := s.run(ctx, func(q *store.Queries) (err error) {
		shown, err = present(ctx, q, rows)
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "showing payments", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := make([]paymentsclient.Payment, 0, len(shown))
	for _, p := range shown {
		out = append(out, paymentsclient.Payment{ID: p.ID, Customer: p.Customer, Method: p.Method,
			MethodKind: p.MethodKind, MethodLabel: p.MethodLabel, Amount: p.Amount, Status: p.Status,
			FailureCode: p.FailureCode, Decline: p.Decline, Reference: p.Reference})
	}
	w.Header().Set("Content-Type", "application/json")
	if one {
		_ = json.MarshalWrite(w, out[0])
		return
	}
	_ = json.MarshalWrite(w, paymentsclient.PaymentLookupAnswer{Payments: out})
}
