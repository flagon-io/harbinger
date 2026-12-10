package tenants

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Re-sealing single sign-on's client secrets and signing keys (docs/engineering/secrets.md#rotating-a-key): each workspace with a
// connection has a job (tenants.reseal), weekly, which seals its secrets again under the current ENCRYPTION_KEY key
// whatever another key sealed, so a key rotated out can be dropped; `harbinger reseal` runs every workspace's at once.

const (
	// resealKind is the job kind re-sealing a workspace's client secrets.
	resealKind = "tenants.reseal"
	// resealEvery is how often each workspace's secrets are looked over.
	resealEvery = 7 * 24 * time.Hour
	// resealPage is how many workspaces ResealAll reads at a time.
	resealPage = 100
)

// resealPayload is a re-sealing's payload: the workspace's ID alone.
type resealPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// scheduleReseal makes sure the workspace's secrets are looked over every resealEvery, in tx: the transaction that
// seals one.
func scheduleReseal(ctx context.Context, tx pgx.Tx, workspace uuid.UUID) error {
	return queue.Schedule(ctx, tx, resealKind, workspace.String(), resealPayload{Workspace: workspace}, resealEvery)
}

// Reseal seals the workspace's connection's secrets again under the current key, when another key sealed them: its
// client secret, a pending one, and its private_key_jwt signing key; saying whether it has a connection. A secret
// that doesn't open is counted and left as it is.
func (s *Service) Reseal(ctx context.Context, workspace uuid.UUID) (secretbox.Count, bool, error) {
	var count secretbox.Count
	if s.secrets == nil {
		return count, false, errNoSecretBox
	}
	found := false
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		c, err := q.SSOConnection(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		count = secretbox.Count{}
		changed := false
		reseal := func(sealed []byte, data ...[]byte) []byte {
			if len(sealed) == 0 { // none: a key, or a SAML connection, which has no secret
				return sealed
			}
			out, did, err := s.secrets.Reseal(sealed, data...)
			if err != nil {
				count.Unopened++
				return sealed
			}
			if did {
				count.Resealed++
				changed = true
			}
			return out
		}
		secret := sealContext(workspace, c.ID)
		params := store.ResealSSOSecretsParams{
			ID:                  c.ID,
			ClientSecret:        reseal(c.ClientSecret, secret...),
			PendingClientSecret: reseal(c.PendingClientSecret, secret...),
			SigningKey:          reseal(c.SigningKey, append(sealContext(workspace, c.ID), keyPurpose)...),
		}
		if !changed {
			return nil
		}
		return q.ResealSSOSecrets(ctx, params)
	})
	return count, found, err
}

// ResealAll re-seals the client secrets of every workspace with a connection (each with a re-sealing job), one after
// another: what `harbinger reseal` runs. It says how many workspaces it looked over.
func (s *Service) ResealAll(ctx context.Context) (int, secretbox.Count, error) {
	var count secretbox.Count
	n := 0
	after := ""
	for {
		keys, err := queue.Keys(ctx, s.pool, resealKind, after, resealPage)
		if err != nil {
			return n, count, err
		}
		for _, key := range keys {
			after = key
			workspace, err := uuid.Parse(key)
			if err != nil {
				continue // not a key this kind ever wrote
			}
			c, _, err := s.Reseal(ctx, workspace)
			count = count.Add(c)
			if err != nil {
				return n, count, err
			}
			n++
		}
		if len(keys) < resealPage {
			return n, count, nil
		}
	}
}

// resealJob is a re-sealing's handler: the workspace's secrets re-sealed; its schedule ended once it has no
// connection.
func (s *Service) resealJob(ctx context.Context, j jobs.Job) error {
	var p resealPayload
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	count, found, err := s.Reseal(ctx, p.Workspace)
	if err != nil {
		return err
	}
	if count.Unopened > 0 {
		slog.WarnContext(ctx, "tenants: single sign-on client secrets that didn't open, left as they are",
			"workspace_id", p.Workspace.String(), "unopened", count.Unopened)
	}
	if !found {
		return jobs.ErrStop // its connection removed, or its workspace deleted
	}
	return nil
}
