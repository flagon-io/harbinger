package webhooks

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// Delivery runs on the platform's job runner (internal/jobs, docs/engineering/architecture.md#background-jobs): each
// delivery is a one-off job, webhooks.deliver, in the service's own queue (webhooks.jobs), keyed by the delivery's ID
// and enqueued in the transaction that makes the delivery. Its handler calls deliver, the one seam between what's due
// and sending it, which makes an attempt and settles the delivery, or says when its next attempt is due. The runner's
// claims, leases, backoff, pacing and draining are delivery's: machines never claim the same delivery at once, one a
// stopped machine held is claimed again once its lease ends, and a stopping machine hands back what it hasn't
// finished.

const (
	// deliverKind is the job kind sending a delivery.
	deliverKind = "webhooks.deliver"
	// Concurrency is how many deliveries a machine sends at once.
	Concurrency = 16
)

// UserAgent is the User-Agent every delivery is sent with.
const UserAgent = "Harbinger-Webhooks/1"

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// Components implements service.Components: its job queue's table, its import ledger's, and its subscriptions'
// cursors and parked events, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), export.LedgerMigrations(Name), events.FollowerMigrations(Name)}
}

// Background implements service.Background: its job runner, paced to its database, sending deliveries, re-sealing
// secrets, and removing deliveries past their time (retention.go).
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

// runner is the service's job runner, waiting on pacer (nil: never): every workspace's jobs, or only those
// WithWorkspaces names.
func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	// An attempt is bounded by Timeout, well within the lease, which the runner renews anyway. A handler's error is
	// the database's, never the receiver's (whose failures are the delivery's own schedule): retried soon.
	r.Register(jobs.Kind{Name: deliverKind, Handler: s.deliverJob, Concurrency: Concurrency, Lease: time.Minute,
		Backoff: 5 * time.Second, MaxBackoff: 5 * time.Minute},
		jobs.Kind{Name: resealKind, Handler: s.resealJob, Lease: time.Minute},
		jobs.Kind{Name: retentionKind, Handler: s.retentionJob, Concurrency: 2, Lease: time.Minute})
	for _, ws := range s.only {
		r.Only = append(r.Only, map[string]string{"workspace_id": ws.String()})
	}
	return r
}

// deliveryJob is a delivery's job's payload: IDs alone.
type deliveryJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Delivery  uuid.UUID `json:"delivery_id"`
}

// scheduleDelivery enqueues a delivery's job in tx, the transaction that makes the delivery: due now.
func scheduleDelivery(ctx context.Context, tx pgx.Tx, workspace, delivery uuid.UUID) error {
	_, err := queue.Enqueue(ctx, tx, deliverKind, deliveryJob{Workspace: workspace, Delivery: delivery},
		jobs.Key(delivery.String()))
	return err
}

// cancelDeliveries cancels the jobs of deliveries that won't be sent, in tx: their webhook's been switched off.
func cancelDeliveries(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	for _, id := range ids {
		if err := queue.Cancel(ctx, tx, deliverKind, id.String()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deliverJob(ctx context.Context, j jobs.Job) error {
	var p deliveryJob
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	return s.deliver(ctx, p.Workspace, p.Delivery)
}

// deliver makes one attempt at a delivery, in its workspace: reads it, signs it with its webhook's live secrets,
// sends it through the guarded fetcher, and records what came of it. It answers its job as the runner takes it: nil
// once the delivery is settled (succeeded, or nothing left to send: gone with its webhook, no longer pending, or
// failed unsent because its webhook was switched off), jobs.Again with when its next attempt is due, or jobs.Fail
// once the schedule has run out, so its job is kept failed for an operator to see beside the delivery's own record.
// Any other error is the database's, and the runner retries it.
func (s *Service) deliver(ctx context.Context, workspace, id uuid.UUID) error {
	var row store.DeliveryToSendRow
	var secrets []string
	send := false
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		row, err = q.DeliveryToSend(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // gone with its webhook
		}
		if err != nil {
			return err
		}
		d := row.WebhooksDelivery
		if d.State != "pending" {
			return nil
		}
		if !row.Active {
			return q.SettleDelivery(ctx, store.SettleDeliveryParams{ID: id, State: "failed", Attempts: d.Attempts})
		}
		live, err := q.LiveSecrets(ctx, store.LiveSecretsParams{EndpointIds: []uuid.UUID{d.EndpointID},
			Now: s.now()})
		if err != nil {
			return err
		}
		for _, sec := range live {
			key, err := s.openSecret(workspace, sec)
			if err != nil {
				return err
			}
			secrets = append(secrets, key)
		}
		send = true
		return nil
	})
	if err != nil || !send {
		return err
	}
	d := row.WebhooksDelivery
	// Never before it's due: its job may come early, handed back by a machine that stopped.
	if d.NextAttemptAt != nil {
		if wait := d.NextAttemptAt.Sub(s.now()); wait > 0 {
			return jobs.Again(wait)
		}
	}
	started := s.now()
	header, err := s.headers(d, secrets, started)
	if err != nil {
		return err
	}
	res, sendErr := s.send.Post(ctx, row.Url, header, []byte(d.Payload))
	took := s.now().Sub(started)
	attempt := store.CreateAttemptParams{DeliveryID: id, AttemptedAt: started, DurationMs: clamp(took.Milliseconds()),
		Outcome: "failed"}
	if attempt.RequestHeaders, err = json.Marshal(flatten(header)); err != nil {
		return err
	}
	if sendErr != nil {
		why := failure(sendErr)
		attempt.Error = &why
	} else {
		status := clamp(int64(res.Status))
		body := cleanText(string(res.Body))
		attempt.ResponseStatus, attempt.ResponseBody, attempt.ResponseBodyTruncated = &status, &body, res.Truncated
		if attempt.ResponseHeaders, err = json.Marshal(responseHeaders(res.Header)); err != nil {
			return err
		}
		if res.Status >= 200 && res.Status < 300 {
			attempt.Outcome = "succeeded"
		}
	}
	made := d.Attempts + 1
	settle := store.SettleDeliveryParams{ID: id, State: attempt.Outcome, Attempts: made}
	var wait time.Duration
	if attempt.Outcome == "failed" && int(made) < len(Schedule) {
		wait = Schedule[made]
		next := s.now().Add(wait)
		settle.State, settle.NextAttemptAt = "pending", &next
	}
	// What was sent is recorded even as the machine stops: the runner gives a job time to finish before it ends its
	// context, and an attempt made and not recorded would be made again.
	rec := context.WithoutCancel(ctx)
	err = database.InTenant(rec, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.CreateAttempt(rec, attempt); err != nil {
			return err
		}
		return q.SettleDelivery(rec, settle)
	})
	switch {
	case err != nil:
		return err
	case settle.State == "pending":
		return jobs.Again(wait)
	case settle.State == "failed":
		return jobs.Fail(fmt.Errorf("webhooks: each of the delivery's %d attempts failed", len(Schedule)))
	}
	return nil
}

// headers are a delivery's, as Standard Webhooks sends them: the event's ID, the attempt's time and the signatures,
// one by each live secret, with the body's type and who's sending.
func (s *Service) headers(d store.WebhooksDelivery, secrets []string, at time.Time) (http.Header, error) {
	ts := at.Unix()
	id := typeid.EventID(d.EventID).String()
	sig, err := Sign(secrets, id, ts, []byte(d.Payload))
	if err != nil {
		return nil, err
	}
	return http.Header{
		"Content-Type":      {"application/json"},
		"User-Agent":        {UserAgent},
		"Webhook-Id":        {id},
		"Webhook-Timestamp": {strconv.FormatInt(ts, 10)},
		"Webhook-Signature": {sig},
	}, nil
}

// failure says why an attempt had no answer, in words for the person reading the delivery: never the address it
// resolved to, nor anything of ours.
func failure(err error) string {
	switch {
	case errors.Is(err, fetch.ErrRefused):
		return "Not sent: the URL's host isn't on the public internet, or the URL isn't https on port 443."
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return "No answer within " + strconv.Itoa(int(Timeout.Seconds())) + " seconds."
	default:
		return "The connection failed before an answer came: the host couldn't be found or reached, or its " +
			"certificate wasn't valid."
	}
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

// flatten is a header as one value a name, lowercase, as it's shown.
func flatten(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for name, values := range h {
		out[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	return out
}

// The most of a receiver's headers kept: how many, and how long each value.
const (
	maxResponseHeaders = 50
	maxHeaderValue     = 1024
)

// responseHeaders are the receiver's headers as they're kept: up to 50, each value up to 1 KB, as valid text.
func responseHeaders(h http.Header) map[string]string {
	out := map[string]string{}
	for name, value := range flatten(h) {
		if len(out) == maxResponseHeaders {
			break
		}
		if len(value) > maxHeaderValue {
			value = value[:maxHeaderValue]
		}
		out[name] = cleanText(value)
	}
	return out
}

// cleanText is s as Postgres text keeps it: valid UTF-8, without NUL.
func cleanText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, string(utf8.RuneError)), "\x00", "")
}

// clamp is n as an int32 column keeps it: a duration in milliseconds, or a status, never past the column's range.
func clamp(n int64) int32 {
	return int32(min(max(n, 0), math.MaxInt32))
}
