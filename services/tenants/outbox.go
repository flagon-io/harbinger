package tenants

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// What tenants does outside its database because of a change goes through its outbox (internal/outbox, in
// tenants.outbox): written in the change's transaction, delivered right after the commit, and retried by the sweep
// until it's done. Today that's an invitation's email, enqueued by the transaction that makes or resends the
// invitation, keyed by it so a resend replaces the one waiting and a revocation drops it, and given up past the
// invitation's expiry, never sent with a link that no longer works.

// invitationEmail is the kind of message that emails an invitation, its payload the invitation's ID alone: the handler
// reads it, and its workspace, as they are when it runs.
const invitationEmail = "tenants.invitation_email"

func (s *Service) newOutbox() *outbox.Box {
	return outbox.New(s.pool, Name, outbox.Kind{Name: invitationEmail, Handler: s.deliverInvitation})
}

// Outbox is the service's outbox: for tests, which wait for what it's delivering (Box.Wait).
func (s *Service) Outbox() *outbox.Box { return s.box }

// invitationMessage is an invitation's email's payload: its ID alone.
type invitationJob struct {
	Invitation uuid.UUID `json:"invitation_id"`
}

// invitationKey is the outbox key of an invitation's email: one waiting an invitation.
func invitationKey(id uuid.UUID) string { return "invitation/" + id.String() + "/email" }

// enqueueInvitation enqueues inv's email in tx, the transaction that makes or resends it, replacing any waiting.
func (s *Service) enqueueInvitation(ctx context.Context, tx pgx.Tx, inv store.TenantsInvitation) error {
	_, err := s.box.Enqueue(ctx, tx, outbox.Message{Kind: invitationEmail, Key: invitationKey(inv.ID),
		Payload: invitationJob{Invitation: inv.ID}, NotAfter: inv.ExpiresAt})
	return err
}

// deliverInvitation emails an invitation, if it's still there: one accepted, declined or revoked since is done. Its
// call to identity carries the message's ID as its idempotency key, so a second delivery emails no one twice.
func (s *Service) deliverInvitation(ctx context.Context, d outbox.Delivery) error {
	var p invitationJob
	if err := d.Decode(&p); err != nil || p.Invitation == (uuid.UUID{}) || d.Workspace == (uuid.UUID{}) {
		return outbox.Permanent(errors.New("tenants: not an invitation's email this kind ever wrote"))
	}
	var inv store.TenantsInvitation
	var w store.TenantsWorkspace
	gone := false
	err := database.InTenant(ctx, s.pool, d.Workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		inv, err = q.Invitation(ctx, p.Invitation)
		if errors.Is(err, pgx.ErrNoRows) {
			gone = true
			return nil
		}
		if err != nil {
			return err
		}
		w, err = q.CurrentWorkspace(ctx)
		return err
	})
	if err != nil || gone {
		return err
	}
	return s.send(rpc.WithIdempotencyKey(ctx, d.ID.String()), w, inv)
}
