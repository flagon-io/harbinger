package ai

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/services/ai/internal/store"
)

// The limits on asking the assistant (docs/engineering/assistant.md#metering-and-limits). Setup and help aren't
// metered, so these are what keeps one person, or one workspace, from running up a bill nobody pays: each message a
// person sends counts against both.
const (
	// MessagesPerPerson is how many messages one person may send in a workspace an hour.
	MessagesPerPerson = 40
	// MessagesPerWorkspace is how many a workspace's members may send together a day.
	MessagesPerWorkspace = 400
)

// limit is a limit on messages: Limit a Window, in a burst of up to Limit, coming back one every Window/Limit (the
// generic cell rate algorithm), counted in Postgres (ai.limits), so every Machine counts the same.
type limit struct {
	name   string
	limit  int
	window time.Duration
}

var (
	byPerson    = limit{name: "person", limit: MessagesPerPerson, window: time.Hour}
	byWorkspace = limit{name: "workspace", limit: MessagesPerWorkspace, window: 24 * time.Hour}
)

// admit counts one message from the person against both limits, in their workspace's transaction, and refuses it
// past either: 429, with Retry-After saying when one more will be allowed. The person's is counted first, so one
// person past theirs never spends the workspace's.
func (s *Service) admit(ctx context.Context, a asker) error {
	for _, c := range []struct {
		l       limit
		counted string
		message string
	}{
		{byPerson, a.user.String(), "You've sent the assistant a lot of messages this hour. Try again in %s."},
		{byWorkspace, "", "Your workspace has sent the assistant a lot of messages today. Try again in %s."},
	} {
		wait, err := s.charge(ctx, c.l, c.counted)
		if err != nil {
			return err
		}
		if wait > 0 {
			return huma.ErrorWithHeaders(huma.Error429TooManyRequests(fmt.Sprintf(c.message, humanize(wait))),
				http.Header{"Retry-After": {strconv.Itoa(int(wait / time.Second))}})
		}
	}
	return nil
}

// charge counts one message against l for what it counts, and answers how long until one more is allowed: zero when
// this one was.
func (s *Service) charge(ctx context.Context, l limit, counted string) (time.Duration, error) {
	key := sha256.Sum256([]byte(l.name + "\x00" + counted))
	interval := l.window.Seconds() / float64(l.limit)
	var wait int32
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		_, err := q.ChargeLimit(ctx, store.ChargeLimitParams{Key: key[:], IntervalSeconds: interval,
			WindowSeconds: l.window.Seconds()})
		if !errors.Is(err, pgx.ErrNoRows) {
			return err // admitted, or a failure
		}
		wait, err = q.LimitRetryAfter(ctx, store.LimitRetryAfterParams{Key: key[:], IntervalSeconds: interval,
			WindowSeconds: l.window.Seconds()})
		if errors.Is(err, pgx.ErrNoRows) {
			wait, err = 1, nil // its row was just cleared: it may go again
		}
		return err
	})
	return time.Duration(wait) * time.Second, err
}

// humanize says a wait the way a person would: "1 minute", "3 hours".
func humanize(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "a moment"
	case d < time.Hour:
		return plural(int((d+time.Minute-1)/time.Minute), "minute")
	default:
		return plural(int((d+time.Hour-1)/time.Hour), "hour")
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}
