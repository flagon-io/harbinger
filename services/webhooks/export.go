package webhooks

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// Internal is the service's internal endpoints, for other services over HTTP (internal/rpc), in process or over the
// private network: never on the public API. So far, its part of a workspace's export, by the contract every part
// keeps (internal/export).
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	kinds := s.withImports(s.exportKinds())
	export.Mount(mux, kinds...)
	export.MountImports(mux, s.pool, Name, kinds...)
	return mux
}

// The service's part of a workspace's export: its webhooks, every delivery kept (30 days of them, Keep) and each
// delivery's attempts, with what each receiver answered. Never a signing secret, nor the headers an attempt sent,
// which carry its signature.

// ExportedWebhook is a webhook, as the export holds it: never its secret.
type ExportedWebhook struct {
	ID          typeid.WebhookID `json:"id"`
	URL         string           `json:"url"`
	Description string           `json:"description"`
	Active      bool             `json:"active"`
	EventTypes  []string         `json:"event_types"`
	CreatedBy   *typeid.UserID   `json:"created_by"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
	Version     int32            `json:"version"`
}

// ExportedDelivery is one event's delivery to one webhook, as the export holds it, with the event it sent.
type ExportedDelivery struct {
	ID            typeid.DeliveryID  `json:"id"`
	WebhookID     typeid.WebhookID   `json:"webhook_id"`
	EventID       typeid.EventID     `json:"event_id"`
	EventType     string             `json:"event_type"`
	Payload       jsontext.Value     `json:"payload"`
	RedeliveryOf  *typeid.DeliveryID `json:"redelivery_of"`
	State         string             `json:"state"`
	Attempts      int32              `json:"attempts"`
	NextAttemptAt *time.Time         `json:"next_attempt_at"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// ExportedAttempt is one attempt at a delivery, as the export holds it: what the receiver answered, never what was
// sent beyond the delivery's payload.
type ExportedAttempt struct {
	ID                    typeid.AttemptID  `json:"id"`
	DeliveryID            typeid.DeliveryID `json:"delivery_id"`
	AttemptedAt           time.Time         `json:"attempted_at"`
	ResponseStatus        *int32            `json:"response_status"`
	ResponseBody          *string           `json:"response_body"`
	ResponseBodyTruncated bool              `json:"response_body_truncated"`
	DurationMS            int32             `json:"duration_ms"`
	Outcome               string            `json:"outcome"`
	Error                 *string           `json:"error"`
}

// attemptKey is where a page of attempts ends: its last's delivery and ID.
type attemptKey struct {
	Delivery uuid.UUID `json:"d"`
	ID       uuid.UUID `json:"i"`
}

// exportKinds are the service's kinds.
func (s *Service) exportKinds() []export.Kind {
	return []export.Kind{
		{Name: "webhooks", Description: "A webhook: where events are sent. Never its " +
			"secret.", Columns: []string{"id", "url", "description", "active", "event_types", "created_by",
			"created_at", "updated_at", "version"}, Read: s.exportWebhooks},
		{Name: "deliveries", Description: "One event's delivery to one webhook, with the " +
			"event it sent: those of the last 30 days.", Columns: []string{"id", "webhook_id", "event_id", "event_type",
			"payload", "redelivery_of", "state", "attempts", "next_attempt_at", "created_at", "updated_at"},
			Read: s.exportDeliveries, MaxPage: deliveriesPage},
		{Name: "attempts", Description: "One attempt at a delivery, and what the " +
			"receiver answered.", Columns: []string{"id", "delivery_id", "attempted_at", "response_status",
			"response_body", "response_body_truncated", "duration_ms", "outcome", "error"},
			Read: s.exportAttempts, MaxPage: attemptsPage},
	}
}

// A page of deliveries, or of attempts, stays well under what an internal call answers (1 MiB): an event's payload,
// and a receiver's body of up to 4 KB, can each grow several times over as JSON escapes them.
const (
	deliveriesPage = 50
	attemptsPage   = 25
)

// inWorkspace runs fn with the queries in the workspace's transaction.
func (s *Service) inWorkspace(ctx context.Context, workspace uuid.UUID, fn func(q *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// afterID is a page's cursor as the ID it ends at, nil for the first page.
func afterID(cursor string) (*uuid.UUID, error) {
	var id uuid.UUID
	if ok, err := export.After(cursor, &id); err != nil || !ok {
		return nil, err
	}
	return &id, nil
}

func (s *Service) exportWebhooks(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	var rows []store.ExportEndpointsRow
	if err := s.inWorkspace(ctx, workspace, func(q *store.Queries) (err error) {
		rows, err = q.ExportEndpoints(ctx, store.ExportEndpointsParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
		return err
	}); err != nil {
		return nil, "", err
	}
	out := make([]ExportedWebhook, 0, len(rows))
	for _, r := range rows {
		w := ExportedWebhook{ID: typeid.WebhookID(r.ID), URL: r.Url, Description: r.Description, Active: r.Active,
			EventTypes: r.EventTypes, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), Version: r.Version}
		if r.CreatedBy != nil {
			by := typeid.UserID(*r.CreatedBy)
			w.CreatedBy = &by
		}
		out = append(out, w)
	}
	page, next := export.Rows(out, limit, func(w ExportedWebhook) any { return w.ID.UUID() })
	return page, next, nil
}

func (s *Service) exportDeliveries(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any,
	string, error) {
	after, err := afterID(cursor)
	if err != nil {
		return nil, "", err
	}
	var rows []store.ExportDeliveriesRow
	if err := s.inWorkspace(ctx, workspace, func(q *store.Queries) (err error) {
		rows, err = q.ExportDeliveries(ctx, store.ExportDeliveriesParams{After: after, RowLimit: int32(limit)}) //nolint:gosec // a page's size, at most export.MaxPage
		return err
	}); err != nil {
		return nil, "", err
	}
	out := make([]ExportedDelivery, 0, len(rows))
	for _, r := range rows {
		d := ExportedDelivery{ID: typeid.DeliveryID(r.ID), WebhookID: typeid.WebhookID(r.EndpointID),
			EventID: typeid.EventID(r.EventID), EventType: r.EventType, Payload: payloadOf(r.Payload), State: r.State,
			Attempts: r.Attempts, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
		if r.RedeliveryOf != nil {
			of := typeid.DeliveryID(*r.RedeliveryOf)
			d.RedeliveryOf = &of
		}
		if r.NextAttemptAt != nil {
			at := r.NextAttemptAt.UTC()
			d.NextAttemptAt = &at
		}
		out = append(out, d)
	}
	page, next := export.Rows(out, limit, func(d ExportedDelivery) any { return d.ID.UUID() })
	return page, next, nil
}

// payloadOf is a delivery's payload as JSON, as it was sent: every payload the service makes is a JSON object, and
// anything else is kept as a string of it.
func payloadOf(payload string) jsontext.Value {
	if v := jsontext.Value(payload); v.IsValid() {
		return v
	}
	quoted, _ := jsontext.AppendQuote(nil, payload)
	return quoted
}

func (s *Service) exportAttempts(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	params := store.ExportAttemptsParams{RowLimit: int32(limit)} //nolint:gosec // a page's size, at most export.MaxPage
	var key attemptKey
	if ok, err := export.After(cursor, &key); err != nil {
		return nil, "", err
	} else if ok {
		params.AfterDelivery, params.AfterID = &key.Delivery, &key.ID
	}
	var rows []store.ExportAttemptsRow
	if err := s.inWorkspace(ctx, workspace, func(q *store.Queries) (err error) {
		rows, err = q.ExportAttempts(ctx, params)
		return err
	}); err != nil {
		return nil, "", err
	}
	out := make([]ExportedAttempt, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExportedAttempt{ID: typeid.AttemptID(r.ID), DeliveryID: typeid.DeliveryID(r.DeliveryID),
			AttemptedAt: r.AttemptedAt.UTC(), ResponseStatus: r.ResponseStatus, ResponseBody: r.ResponseBody,
			ResponseBodyTruncated: r.ResponseBodyTruncated, DurationMS: r.DurationMs, Outcome: r.Outcome,
			Error: r.Error})
	}
	page, next := export.Rows(out, limit, func(a ExportedAttempt) any {
		return attemptKey{Delivery: a.DeliveryID.UUID(), ID: a.ID.UUID()}
	})
	return page, next, nil
}
