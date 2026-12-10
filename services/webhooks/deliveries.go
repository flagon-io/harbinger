package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

func (s *Service) registerDeliveries(api huma.API) {
	tags := []string{"Webhooks"}
	deliveries := webhooks + "/{webhookId}/deliveries"
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-webhook-deliveries", Security: auth.User(scope.WebhooksRead),
		Method: http.MethodGet, Path: deliveries, Tags: tags,
		Summary: "List a webhook's deliveries",
		Description: "The webhook's deliveries, newest first, for the workspace's owners and admins: each event " +
			"sent, the body as sent, where it stands, and its last attempt, the request's headers and the " +
			"receiver's answer. Deliveries are kept 30 days. A page at a time: `limit` of them (25 unless it " +
			"says, 100 at most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listDeliveries)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-webhook-delivery", Security: auth.User(scope.WebhooksRead),
		Method: http.MethodGet, Path: deliveries + "/{deliveryId}", Tags: tags,
		Summary: "Get a delivery",
		Description: "One of the webhook's deliveries, with every attempt at it, first to last. Another webhook's, " +
			"or another workspace's, is 404.",
	}, s.getDelivery)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-webhook-delivery-redelivery", Security: auth.User(scope.WebhooksWrite),
		Method: http.MethodPost, Path: deliveries + "/{deliveryId}/redeliveries", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Redeliver an event",
		Description: "Sends a delivery's event to the webhook again, for owners and admins: a new delivery of the " +
			"same body, with the same `webhook-id`, so a receiver that handled it already can tell, and its own " +
			"attempts on the schedule. Answers with the new delivery, pending. An inactive webhook is 422. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.redeliver)
}

// Delivery is an event's delivery to a webhook as the API shows it.
type Delivery struct {
	ID            string     `json:"id" format:"uuid" doc:"The delivery's ID, a UUIDv7." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	WebhookID     string     `json:"webhook_id" format:"uuid" doc:"The webhook it's sent to." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c"`
	EventID       string     `json:"event_id" format:"uuid" doc:"The event's ID, sent as webhook-id: the same on every attempt and redelivery, for a receiver to tell one it's handled." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9d"`
	EventType     string     `json:"event_type" doc:"The event's type (GET /webhook-event-types)." example:"ping"`
	RedeliveryOf  *string    `json:"redelivery_of" nullable:"true" format:"uuid" doc:"The delivery this one sends again, when someone asked for it; otherwise null." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9e"`
	State         string     `json:"state" enum:"pending,succeeded,failed" doc:"Where it stands: pending, while an attempt is due; succeeded, once one was answered with 2xx; failed, once the schedule ran out, or the webhook was switched off." example:"succeeded"`
	AttemptCount  int        `json:"attempt_count" doc:"How many attempts have been made." example:"1"`
	NextAttemptAt *time.Time `json:"next_attempt_at" nullable:"true" doc:"When the next attempt is due, in UTC, while it's pending; otherwise null." example:"2026-12-08T09:35:00Z"`
	CreatedAt     time.Time  `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	RequestBody   string     `json:"request_body" doc:"The body sent, exactly as signed." example:"{\"type\":\"ping\",\"timestamp\":\"2026-12-08T09:30:00Z\",\"data\":{\"webhook_id\":\"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c\",\"workspace_id\":\"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9f\"}}"`
	LastAttempt   *Attempt   `json:"last_attempt,omitempty" required:"false" doc:"Its latest attempt: left out before the first."`
}

// Attempt is one attempt at a delivery.
type Attempt struct {
	ID                    string            `json:"id" format:"uuid" doc:"The attempt's ID, a UUIDv7." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8aa0"`
	AttemptedAt           time.Time         `json:"attempted_at" doc:"When it was sent, in UTC." example:"2026-12-08T09:30:01Z"`
	Outcome               string            `json:"outcome" enum:"succeeded,failed" doc:"succeeded: answered with 2xx; failed: anything else, or no answer." example:"succeeded"`
	RequestHeaders        map[string]string `json:"request_headers" doc:"The headers sent: the signature's among them, never the secret." example:"{\"content-type\":\"application/json\",\"webhook-id\":\"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9d\",\"webhook-timestamp\":\"1796722201\",\"webhook-signature\":\"v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=\"}"`
	ResponseStatus        *int              `json:"response_status" nullable:"true" doc:"The receiver's status, or null when there was no answer." example:"204"`
	ResponseHeaders       map[string]string `json:"response_headers" nullable:"true" doc:"The receiver's headers, or null when there was no answer." example:"{\"content-type\":\"text/plain\"}"`
	ResponseBody          *string           `json:"response_body" nullable:"true" doc:"The receiver's body, up to 4 KB, or null when there was no answer." example:"ok"`
	ResponseBodyTruncated bool              `json:"response_body_truncated" doc:"Whether the body was longer, and cut at 4 KB." example:"false"`
	DurationMS            int               `json:"duration_ms" doc:"How long it took, in milliseconds." example:"182"`
	Error                 *string           `json:"error" nullable:"true" doc:"Why there was no answer: the host isn't on the public internet, no answer in 10 seconds, or the connection failed; otherwise null." example:"No answer within 10 seconds."`
}

// DeliveryWithAttempts is a delivery with every attempt at it.
type DeliveryWithAttempts struct {
	Delivery
	Attempts []Attempt `json:"attempts" nullable:"false" doc:"Every attempt, first to last."`
}

func toDelivery(d store.WebhooksDelivery, last *store.WebhooksAttempt) Delivery {
	out := Delivery{ID: d.ID.String(), WebhookID: d.EndpointID.String(), EventID: d.EventID.String(),
		EventType: d.EventType, State: d.State, AttemptCount: int(d.Attempts), CreatedAt: d.CreatedAt.UTC(),
		RequestBody: d.Payload}
	if d.RedeliveryOf != nil {
		id := d.RedeliveryOf.String()
		out.RedeliveryOf = &id
	}
	if d.NextAttemptAt != nil {
		at := d.NextAttemptAt.UTC()
		out.NextAttemptAt = &at
	}
	if last != nil {
		a := toAttempt(*last)
		out.LastAttempt = &a
	}
	return out
}

func toAttempt(a store.WebhooksAttempt) Attempt {
	out := Attempt{ID: a.ID.String(), AttemptedAt: a.AttemptedAt.UTC(), Outcome: a.Outcome,
		RequestHeaders: map[string]string{}, ResponseBody: a.ResponseBody,
		ResponseBodyTruncated: a.ResponseBodyTruncated, DurationMS: int(a.DurationMs), Error: a.Error}
	_ = json.Unmarshal(a.RequestHeaders, &out.RequestHeaders)
	if a.ResponseStatus != nil {
		status := int(*a.ResponseStatus)
		out.ResponseStatus = &status
	}
	if a.ResponseHeaders != nil {
		out.ResponseHeaders = map[string]string{}
		_ = json.Unmarshal(a.ResponseHeaders, &out.ResponseHeaders)
	}
	return out
}

// DeliveryPath is the path of an operation on one of a webhook's deliveries.
type DeliveryPath struct {
	WebhookPath
	DeliveryID string `path:"deliveryId" doc:"The delivery's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
}

type listDeliveriesInput struct {
	WebhookPath
	httpapi.Page
}

type listDeliveriesOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Delivery `nullable:"false"`
}

type deliveryOutput struct {
	Location string `header:"Location" doc:"The delivery's path."`
	Body     Delivery
}

type deliveryWithAttemptsOutput struct {
	Body DeliveryWithAttempts
}

var errNoDelivery = huma.Error404NotFound("There's no such delivery.")

// deliveryPath is the delivery's path, under its webhook, in its workspace.
func deliveryPath(workspace, webhook, delivery uuid.UUID) string {
	return webhookPath(workspace, webhook) + "/deliveries/" + delivery.String()
}

// pathIDs reads the path's webhook and delivery IDs: either not a UUID names nothing, 404.
func pathIDs(in *DeliveryPath) (webhook, delivery uuid.UUID, err error) {
	if webhook, err = webhookID(in.WebhookID); err != nil {
		return webhook, delivery, err
	}
	if delivery, err = uuid.Parse(in.DeliveryID); err != nil {
		return webhook, delivery, errNoDelivery
	}
	return webhook, delivery, nil
}

func (s *Service) listDeliveries(ctx context.Context, in *listDeliveriesInput) (*listDeliveriesOutput, error) {
	m, _, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	id, err := webhookID(in.WebhookID)
	if err != nil {
		return nil, err
	}
	params := store.ListDeliveriesParams{EndpointID: id, RowLimit: in.Fetch()}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.WebhooksDelivery
	last := map[uuid.UUID]store.WebhooksAttempt{}
	err = s.inTenant(ctx, m, func(_ pgx.Tx, q *store.Queries) error {
		if _, err := q.GetEndpoint(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return errNoWebhook
		} else if err != nil {
			return err
		}
		var err error
		if rows, err = q.ListDeliveries(ctx, params); err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		attempts, err := q.LastAttempts(ctx, ids)
		for _, a := range attempts {
			last[a.DeliveryID] = a
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.WebhooksDelivery) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Delivery, 0, len(rows))
	for _, r := range rows {
		var a *store.WebhooksAttempt
		if l, ok := last[r.ID]; ok {
			a = &l
		}
		out = append(out, toDelivery(r, a))
	}
	return &listDeliveriesOutput{Link: link, Body: out}, nil
}

func (s *Service) getDelivery(ctx context.Context, in *DeliveryPath) (*deliveryWithAttemptsOutput, error) {
	m, _, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	webhook, id, err := pathIDs(in)
	if err != nil {
		return nil, err
	}
	var d store.WebhooksDelivery
	var attempts []store.WebhooksAttempt
	err = s.inTenant(ctx, m, func(_ pgx.Tx, q *store.Queries) (err error) {
		d, err = q.GetDelivery(ctx, store.GetDeliveryParams{EndpointID: webhook, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoDelivery
		}
		if err != nil {
			return err
		}
		attempts, err = q.Attempts(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := DeliveryWithAttempts{Attempts: make([]Attempt, 0, len(attempts))}
	for _, a := range attempts {
		out.Attempts = append(out.Attempts, toAttempt(a))
	}
	var last *store.WebhooksAttempt
	if len(attempts) > 0 {
		last = &attempts[len(attempts)-1]
	}
	out.Delivery = toDelivery(d, last)
	return &deliveryWithAttemptsOutput{Body: out}, nil
}

func (s *Service) redeliver(ctx context.Context, in *DeliveryPath) (*deliveryOutput, error) {
	m, _, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	webhook, id, err := pathIDs(in)
	if err != nil {
		return nil, err
	}
	var d store.WebhooksDelivery
	err = s.inTenant(ctx, m, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		e, _, err := s.endpoint(ctx, q, webhook)
		if err != nil {
			return err
		}
		original, err := q.GetDelivery(ctx, store.GetDeliveryParams{EndpointID: webhook, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoDelivery
		}
		if err != nil {
			return err
		}
		if !e.Active {
			return errInactive
		}
		d, err = s.enqueue(ctx, q, webhook, original.EventType, original.EventID, original.Payload, &original.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.nudge()
	return &deliveryOutput{Location: deliveryPath(m.Workspace, webhook, d.ID), Body: toDelivery(d, nil)}, nil
}
