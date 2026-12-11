package payments

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

func (s *Service) registerEvents(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "create-payment-event", Method: http.MethodPost, Path: "/payment-events/{paymentAccountId}",
		Tags: tags, Middlewares: append(huma.Middlewares{s.signedFirst(api)}, httpapi.NoStore()...),
		DefaultStatus: http.StatusNoContent,
		Extensions:    httpapi.Extensions(httpapi.NotTool("the payment provider's own call, signed with its secret")),
		Summary:       "Receive the payment provider's event",
		Description: "Where a workspace's payment provider sends its events, signed with the secret of the " +
			"account's webhook: a payment succeeded, failed or returned, a method added in the hosted fields, or " +
			"one taken off. The signature is checked over the body as sent before anything else: anything " +
			"unsigned, signed otherwise or more than five minutes old is 400, whatever its body, and so is one " +
			"sent to an account that isn't connected. Each event is taken once, by its ID: the same event again " +
			"is 204 and does nothing; and a payment only moves forward, so events out of order change nothing.",
	}, s.receiveEvent)
}

type eventInput struct {
	AccountID typeid.PaymentAccountID `path:"paymentAccountId" doc:"The account the event is for: its webhook address names it."`
	Body      struct {
		_    struct{}       `json:"-" additionalProperties:"true"` //nolint:revive // the schema's tags, which Huma reads from _
		ID   string         `json:"id" maxLength:"255" doc:"The event's ID at the provider." example:"evt_1QxExample"`
		Type string         `json:"type" maxLength:"255" doc:"What happened, as the provider names it: payment_intent.succeeded, payment_intent.payment_failed, setup_intent.succeeded and payment_method.detached are acted on, and every other is ignored." example:"payment_intent.succeeded"`
		Data map[string]any `json:"data,omitempty" required:"false" doc:"The object the event is about, as the provider sends it." example:"{\"object\":{\"id\":\"pi_1QxExample\",\"object\":\"payment_intent\"}}"`
	}
}

// received is an event, its signature checked, and the account it was sent to.
type received struct {
	account store.PaymentsAccount
	event   Event
}

type receivedKey struct{}

// maxEvent is the most of an event that's read: providers' are a few kilobytes.
const maxEvent = 1 << 20

var errNotSigned = "The event isn't signed by the payment provider, or is too old."

// signedFirst checks an event's signature over its bytes as sent, with the secret of the account its path names,
// before Huma parses or validates any of them.
func (s *Service) signedFirst(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		body, err := io.ReadAll(io.LimitReader(ctx.BodyReader(), maxEvent+1))
		if err != nil || len(body) > maxEvent {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, "The event couldn't be read.")
			return
		}
		id, err := typeid.Decode("payacct", ctx.Param("paymentAccountId"))
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, errNotSigned)
			return
		}
		a, err := s.eventAccount(ctx.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, errNotSigned)
			return
		}
		var p Provider
		var c Credentials
		if err == nil {
			if p, err = s.provider(a); err == nil {
				c, err = s.credentials(a)
			}
		}
		if err != nil || c.WebhookSecret == "" {
			if err != nil {
				slog.ErrorContext(ctx.Context(), "reading a payment event's account", "error", err.Error())
			}
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, errNotSigned)
			return
		}
		ev, err := p.ParseEvent(ctx.Context(), c, body, ctx.Header(p.SignatureHeader()))
		if err != nil {
			if !errors.Is(err, ErrSignature) {
				slog.WarnContext(ctx.Context(), "reading a payment event", "error", err.Error())
			}
			_ = huma.WriteErr(api, ctx, http.StatusBadRequest, errNotSigned)
			return
		}
		next(withBody{request: huma.WithValue(ctx, receivedKey{}, received{account: a, event: ev}), body: body})
	}
}

// eventAccount is the account an event was sent to, read for no workspace: the provider_event policy shows the
// account the transaction names, and nothing else.
func (s *Service) eventAccount(ctx context.Context, id uuid.UUID) (store.PaymentsAccount, error) {
	var a store.PaymentsAccount
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.NameEventAccount(ctx, id); err != nil {
			return err
		}
		var err error
		a, err = q.EventAccount(ctx, id)
		return err
	})
	return a, err
}

// withBody is a request's context with its body, already read, to read again.
type withBody struct {
	request
	body []byte
}

// request is huma.Context by another name, so withBody embeds it without a field named Context.
type request = huma.Context

func (c withBody) BodyReader() io.Reader { return bytes.NewReader(c.body) }

func (s *Service) receiveEvent(ctx context.Context, _ *eventInput) (*struct{}, error) {
	r, ok := ctx.Value(receivedKey{}).(received)
	if !ok {
		return nil, huma.Error400BadRequest(errNotSigned)
	}
	a, ev := r.account, r.event
	if ev.Kind == EventIgnored {
		return nil, nil
	}
	// A setup's method is read from the provider before the transaction, which only applies it.
	var method Method
	if ev.Kind == EventSetupSucceeded {
		p, err := s.provider(a)
		if err != nil {
			return nil, nil //nolint:nilerr // its provider is off here: the event is taken, and nothing done
		}
		c, err := s.credentials(a)
		if err != nil {
			return nil, err
		}
		if method, err = p.FinishSetup(ctx, c, ev.Ref, ""); err != nil {
			if errors.Is(err, ErrSetupIncomplete) {
				return nil, nil
			}
			slog.WarnContext(ctx, "reading a setup a payment event names", "error", err.Error())
			return nil, errProvider // sent again by the provider
		}
	}
	err := database.InTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := store.New(tx)
		took, err := q.TakeEvent(ctx, store.TakeEventParams{AccountID: a.ID, EventID: ev.ID, Kind: string(ev.Kind)})
		if err != nil || took == 0 {
			return err // taken before: nothing more
		}
		switch ev.Kind { //nolint:exhaustive // an ignored event is only taken, above
		case EventPaymentSucceeded, EventPaymentFailed:
			ref := ev.Ref
			pay, err := q.PaymentByRef(ctx, store.PaymentByRefParams{AccountID: a.ID, ProviderRef: &ref})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // not one of ours, or its answer not yet applied: the check job settles it
			}
			if err != nil {
				return err
			}
			charged := ev.Charged
			charged.Ref = ref
			_, err = s.settle(ctx, tx, pay.ID, charged, "provider", &ev.ID)
			return err
		case EventSetupSucceeded:
			st, err := q.SetupByRef(ctx, store.SetupByRefParams{AccountID: a.ID, ProviderRef: ev.Ref})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			_, _, err = s.addMethod(ctx, q, st, method)
			return err
		case EventMethodDetached:
			m, err := q.MethodByRef(ctx, store.MethodByRefParams{AccountID: a.ID, ProviderRef: ev.Ref})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			_, err = q.DeleteMethod(ctx, m.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		return nil
	})
	return nil, err
}
