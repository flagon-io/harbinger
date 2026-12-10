package webhooks

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// A webhook's signing secrets are sealed at rest (internal/secretbox, docs/engineering/secrets.md): signing needs the
// key itself, not a hash, so each is sealed under the install's key (ENCRYPTION_KEY), its workspace's and its own ID
// the associated data, and opened only to sign a delivery. A copy of the database alone signs nothing.
//
// Each workspace with a secret has a re-sealing job (webhooks.reseal), weekly, which seals again under the current key
// whatever another key sealed, so a key rotated out can be dropped; `harbinger reseal` runs every workspace's at once.

const (
	// resealKind is the job kind re-sealing a workspace's secrets.
	resealKind = "webhooks.reseal"
	// resealEvery is how often each workspace's secrets are looked over.
	resealEvery = 7 * 24 * time.Hour
	// resealPage is how many secrets a re-sealing reads at a time.
	resealPage = 100
)

// WithSecrets returns the service sealing signing secrets with keys (ENCRYPTION_KEY). Without them, adding a webhook,
// rotating its secret, or sending to it fails: there's nothing to seal or open with.
func (s *Service) WithSecrets(keys *secretbox.Keys) *Service {
	s.secrets = keys
	return s
}

var errNoSecretBox = errors.New("webhooks: no encryption keys (WithSecrets)")

// sealContext is what a secret is sealed with besides the key: its workspace's and its own IDs, so a sealed value
// moved to another row doesn't open.
func sealContext(workspace, secret uuid.UUID) [][]byte {
	return [][]byte{workspace[:], secret[:]}
}

// newSecret makes an endpoint a fresh signing secret, sealed, in tx, scheduling the workspace's re-sealing: its row,
// and the secret itself, to show this once.
func (s *Service) newSecret(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace, endpoint uuid.UUID) (
	store.WebhooksSecret, string, error) {
	if s.secrets == nil {
		return store.WebhooksSecret{}, "", errNoSecretBox
	}
	secret, err := NewSecret()
	if err != nil {
		return store.WebhooksSecret{}, "", err
	}
	id := uuid.NewV7()
	hint := secretHint(secret)
	row, err := q.CreateSecret(ctx, store.CreateSecretParams{ID: id, EndpointID: endpoint,
		SealedSecret: s.secrets.Seal([]byte(secret), sealContext(workspace, id)...), SecretHint: &hint})
	if err != nil {
		return row, "", err
	}
	return row, secret, scheduleReseal(ctx, tx, workspace)
}

// openSecret is a secret row's secret: opened, or, written before secrets were sealed, as it was stored.
func (s *Service) openSecret(workspace uuid.UUID, row store.WebhooksSecret) (string, error) {
	if row.SealedSecret == nil {
		if row.Secret == nil {
			return "", errSecret
		}
		return *row.Secret, nil
	}
	if s.secrets == nil {
		return "", errNoSecretBox
	}
	plain, err := s.secrets.Open(row.SealedSecret, sealContext(workspace, row.ID)...)
	if err != nil {
		return "", errors.New("webhooks: a signing secret didn't open: sealed under a key ENCRYPTION_KEY no longer " +
			"holds, or not for its row")
	}
	return string(plain), nil
}

// hintOf is a secret row's hint: kept beside it, or, written before secrets were sealed, made from it.
func hintOf(row store.WebhooksSecret) string {
	switch {
	case row.SecretHint != nil:
		return *row.SecretHint
	case row.Secret != nil:
		return secretHint(*row.Secret)
	}
	return SecretPrefix + "…"
}

// resealPayload is a re-sealing's payload: the workspace's ID alone.
type resealPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// scheduleReseal makes sure the workspace's secrets are looked over every resealEvery, in tx: the transaction that
// seals one.
func scheduleReseal(ctx context.Context, tx pgx.Tx, workspace uuid.UUID) error {
	return queue.Schedule(ctx, tx, resealKind, workspace.String(), resealPayload{Workspace: workspace}, resealEvery)
}

// Reseal seals again, under the current key, each of the workspace's secrets another key sealed, and seals each
// stored before secrets were sealed, clearing it: a page at a time, pacing between pages. A secret that doesn't open
// is counted and left as it is.
func (s *Service) Reseal(ctx context.Context, workspace uuid.UUID) (secretbox.Count, error) {
	var count secretbox.Count
	if s.secrets == nil {
		return count, errNoSecretBox
	}
	prefix := secretbox.Prefix(s.secrets.Current())
	var after uuid.UUID
	for {
		var rows []store.WebhooksSecret
		var page secretbox.Count
		err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
			q := store.New(tx)
			var err error
			rows, err = q.SecretsToReseal(ctx, store.SecretsToResealParams{Prefix: prefix, After: after,
				RowLimit: resealPage})
			if err != nil {
				return err
			}
			page = secretbox.Count{}
			for _, r := range rows {
				after = r.ID
				params := store.ResealSecretParams{ID: r.ID}
				switch {
				case r.SealedSecret != nil:
					sealed, _, err := s.secrets.Reseal(r.SealedSecret, sealContext(workspace, r.ID)...)
					if errors.Is(err, secretbox.ErrOpen) {
						page.Unopened++
						continue
					}
					params.SealedSecret = sealed
				case r.Secret != nil:
					hint := secretHint(*r.Secret)
					params.SealedSecret = s.secrets.Seal([]byte(*r.Secret), sealContext(workspace, r.ID)...)
					params.SecretHint = &hint
				default:
					continue
				}
				if err := q.ResealSecret(ctx, params); err != nil {
					return err
				}
				page.Resealed++
			}
			return nil
		})
		if err != nil {
			return count, err
		}
		count = count.Add(page)
		if len(rows) < resealPage {
			return count, nil
		}
		if err := jobs.Pace(ctx); err != nil {
			return count, err
		}
	}
}

// ResealAll re-seals the secrets of every workspace that keeps any (each with a re-sealing job), one after another:
// what `harbinger reseal` runs, or only those WithWorkspaces names. It says how many workspaces it looked over.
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
			if err != nil || (s.only != nil && !slices.Contains(s.only, workspace)) {
				continue // not a key this kind ever wrote, or a workspace another test's
			}
			c, err := s.Reseal(ctx, workspace)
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

// resealJob is a re-sealing's handler: the workspace's secrets re-sealed; its schedule ended once it has none.
func (s *Service) resealJob(ctx context.Context, j jobs.Job) error {
	var p resealPayload
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	count, err := s.Reseal(ctx, p.Workspace)
	if err != nil {
		return err
	}
	if count.Unopened > 0 {
		slog.WarnContext(ctx, "webhooks: signing secrets that didn't open, left as they are", "workspace_id",
			p.Workspace.String(), "unopened", count.Unopened)
	}
	var left bool
	err = database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
		left, err = store.New(tx).HasSecrets(ctx)
		return err
	})
	if err != nil {
		return err
	}
	if !left {
		return jobs.ErrStop // every webhook removed: nothing left to re-seal
	}
	return nil
}
