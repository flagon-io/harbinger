package tenants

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

	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// limit is a limit on something a workspace does (invitations, its connections' checks and tests): Limit a Window, in a burst of up to Limit, coming back one every Window/Limit (the
// generic cell rate algorithm), counted in Postgres (tenants.invitation_limits), so every Machine counts the same.
type limit struct {
	name   string
	limit  int
	window time.Duration
	// refused is what 429 says, past the limit, before when to try again.
	refused string
}

var (
	// invitationsByWorkspace counts every invitation a workspace sends, resends included: a workspace can't be used to
	// send mail in bulk.
	invitationsByWorkspace = limit{name: "invitations-by-workspace", limit: 50, window: 24 * time.Hour,
		refused: "This workspace has sent as many invitations as it may for now."}
	// invitationsToAddress counts every invitation sent to one address, from every workspace together: nobody's inbox
	// can be flooded with them. Past it, nothing more is sent, and nothing says so.
	invitationsToAddress = limit{name: "invitations-to-address", limit: 5, window: 24 * time.Hour,
		refused: "This address has been sent as many invitations as it may for now."}
)

// charge counts one more against l for what it counts (a workspace's ID, an address), kept only as a hash with
// the limit's name, and refuses it past the limit: 429, with Retry-After saying when one more will be allowed.
func (s *Service) charge(ctx context.Context, l limit, counted string) error {
	key := sha256.Sum256([]byte(l.name + "\x00" + counted))
	interval := l.window.Seconds() / float64(l.limit)
	q := store.New(s.pool)
	_, err := q.ChargeInvitationLimit(ctx, store.ChargeInvitationLimitParams{Key: key[:],
		IntervalSeconds: interval, WindowSeconds: l.window.Seconds()})
	if !errors.Is(err, pgx.ErrNoRows) {
		return err // admitted, or a failure
	}
	wait, err := q.InvitationRetryAfter(ctx, store.InvitationRetryAfterParams{Key: key[:],
		IntervalSeconds: interval, WindowSeconds: l.window.Seconds()})
	if errors.Is(err, pgx.ErrNoRows) {
		wait, err = 1, nil // its row was just cleared: it may go again
	}
	if err != nil {
		return err
	}
	when := "a minute"
	if minutes := (wait + 59) / 60; minutes > 1 {
		when = fmt.Sprintf("%d minutes", minutes)
	}
	return huma.ErrorWithHeaders(huma.Error429TooManyRequests(l.refused+" Try again in "+when+"."),
		http.Header{"Retry-After": {strconv.Itoa(int(wait))}})
}
