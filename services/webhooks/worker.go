package webhooks

import (
	"context"
	"encoding/json/v2"
	"errors"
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
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// The worker's pace.
const (
	// Batch is how many deliveries a worker claims at once, and sends side by side.
	Batch = 10
	// Lease is how long a claimed delivery is the claiming worker's: longer than an attempt can take, so it's never
	// sent twice at once, and short enough that one a stopped worker held is soon claimed again.
	Lease = 2 * time.Minute
	// PollInterval is how often a worker looks for what's due, when nothing in its own process says there's
	// something now.
	PollInterval = 5 * time.Second
)

// UserAgent is the User-Agent every delivery is sent with.
const UserAgent = "Harbinger-Webhooks/1"

// Work sends due deliveries until ctx ends: a batch at a time, as soon as one is due in this process, and otherwise
// every PollInterval, so another process's deliveries are sent too. Every API process runs one; they share the work
// through the queue's claims (SendDue). When ctx ends, it claims nothing more, lets the attempts it's making finish,
// within Timeout, and returns.
func (s *Service) Work(ctx context.Context) {
	for {
		n, err := s.SendDue(ctx)
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "webhooks: claiming due deliveries", "error", err.Error())
		}
		if ctx.Err() != nil {
			return
		}
		if n == Batch && err == nil {
			continue // there may be more due
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-time.After(PollInterval):
		}
	}
}

// SendDue claims up to Batch deliveries due now, from any workspace, and makes an attempt at each, side by side,
// returning once all are made, with how many it claimed. Two workers at once never claim the same delivery: the claim
// skips rows another is claiming (SKIP LOCKED) and leases each it takes (Lease).
func (s *Service) SendDue(ctx context.Context) (int, error) {
	now := s.now()
	claimed, err := store.New(s.pool).ClaimDue(ctx, store.ClaimDueParams{Now: now, LeaseUntil: now.Add(Lease),
		RowLimit: Batch, WorkspaceIds: s.only})
	if err != nil {
		return 0, err
	}
	// An attempt started is let finish, its outcome recorded, even as the process stops: Timeout bounds it.
	sending := context.WithoutCancel(ctx)
	done := make(chan struct{}, len(claimed))
	for _, c := range claimed {
		go func() {
			defer func() { done <- struct{}{} }()
			if err := s.deliver(sending, c.WorkspaceID, c.DeliveryID); err != nil {
				slog.ErrorContext(ctx, "webhooks: attempting a delivery", "delivery_id", typeid.DeliveryID(c.DeliveryID).String(),
					"error", err.Error())
			}
		}()
	}
	for range claimed {
		<-done
	}
	return len(claimed), nil
}

// deliver makes one attempt at a claimed delivery, in its workspace: reads it, signs it, sends it through the
// guarded fetcher, and records what came of it, with when the next is due, if any. A delivery gone meanwhile (its
// webhook removed), or no longer pending, comes off the queue unsent; one whose webhook was switched off fails unsent.
//
// It's the one seam between what's due and sending it: the poller above (Work, SendDue and the queue's claims) only
// decides when to call it. When the platform's job runner (internal/jobs) lands, delivery moves onto it by swapping
// the poller for a job kind that calls this, and nothing here changes (docs/engineering/open-work.md).
func (s *Service) deliver(ctx context.Context, workspace, id uuid.UUID) error {
	var row store.DeliveryToSendRow
	var secrets []string
	send := false
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		row, err = q.DeliveryToSend(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return q.Unqueue(ctx, id) // gone with its webhook: the queue's row went with it, or goes now
		}
		if err != nil {
			return err
		}
		d := row.WebhooksDelivery
		if d.State != "pending" {
			return q.Unqueue(ctx, id)
		}
		if !row.Active {
			if err := q.SettleDelivery(ctx, store.SettleDeliveryParams{ID: id, State: "failed",
				Attempts: d.Attempts}); err != nil {
				return err
			}
			return q.Unqueue(ctx, id)
		}
		live, err := q.LiveSecrets(ctx, store.LiveSecretsParams{EndpointIds: []uuid.UUID{d.EndpointID},
			Now: s.now()})
		for _, sec := range live {
			secrets = append(secrets, sec.Secret)
		}
		send = err == nil
		return err
	})
	if err != nil || !send {
		return err
	}
	d := row.WebhooksDelivery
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
	var next time.Time
	if attempt.Outcome == "failed" && int(made) < len(Schedule) {
		next = s.now().Add(Schedule[made])
		settle.State, settle.NextAttemptAt = "pending", &next
	}
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.CreateAttempt(ctx, attempt); err != nil {
			return err
		}
		if err := q.SettleDelivery(ctx, settle); err != nil {
			return err
		}
		if settle.State == "pending" {
			return q.Enqueue(ctx, store.EnqueueParams{DeliveryID: id, DueAt: next})
		}
		return q.Unqueue(ctx, id)
	})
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
