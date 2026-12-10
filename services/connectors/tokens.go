package connectors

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
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// A connection's tokens are sealed at rest (internal/secretbox, docs/engineering/secrets.md): each under the install's
// key, its workspace's and its connection's IDs and its purpose the associated data, opened only to call the provider.
// A copy of the database alone calls nothing. Each workspace with a connection has a weekly re-sealing job.

// The purposes a connection's sealed values are bound to, beside its IDs.
var (
	purposeAccess   = []byte("access_token")
	purposeRefresh  = []byte("refresh_token")
	purposeVerifier = []byte("code_verifier")
)

var errNoSecretBox = errors.New("connectors: no encryption keys (WithSecrets)")

func sealContext(workspace, id uuid.UUID, purpose []byte) [][]byte {
	return [][]byte{workspace[:], id[:], purpose}
}

func (s *Service) seal(workspace, id uuid.UUID, purpose []byte, plain string) []byte {
	if plain == "" {
		return nil
	}
	return s.secrets.Seal([]byte(plain), sealContext(workspace, id, purpose)...)
}

func (s *Service) open(workspace, id uuid.UUID, purpose, sealed []byte) (string, error) {
	if sealed == nil {
		return "", nil
	}
	if s.secrets == nil {
		return "", errNoSecretBox
	}
	plain, err := s.secrets.Open(sealed, sealContext(workspace, id, purpose)...)
	if err != nil {
		return "", errors.New("connectors: a token didn't open: sealed under a key ENCRYPTION_KEY no longer holds, " +
			"or not for its row")
	}
	return string(plain), nil
}

// refreshAhead is how long before an access token expires it's refreshed.
const refreshAhead = 2 * time.Minute

// access is a live connection's access token, refreshed first when it's expiring: the refresh holds the connection's
// row, so machines never refresh one at once and spend its refresh token twice. ErrRevoked marks the connection to be
// connected again, with our reason.
func (s *Service) access(ctx context.Context, workspace, id uuid.UUID) (string, error) {
	var token string
	var refreshErr error
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		r, err := q.LockConnection(ctx, id)
		if err != nil {
			return err
		}
		c, ok := connectorBySlug(r.Connector)
		if !ok {
			return errNoConnector
		}
		p := s.provider(c)
		if p == nil || !p.Configured() {
			return ErrNotConfigured
		}
		if r.Status == statusReauthorize {
			return ErrRevoked
		}
		token, err = s.open(workspace, id, purposeAccess, r.SealedAccessToken)
		if err != nil {
			return err
		}
		if token != "" && (r.AccessTokenExpiresAt == nil || r.AccessTokenExpiresAt.After(s.now().Add(refreshAhead))) {
			return nil
		}
		refresh, err := s.open(workspace, id, purposeRefresh, r.SealedRefreshToken)
		if err != nil {
			return err
		}
		if refresh == "" {
			refreshErr = ErrRevoked
			return q.MarkFailed(ctx, store.MarkFailedParams{ID: id, LastError: reasonOf(c, ErrRevoked),
				Reauthorize: true})
		}
		t, err := p.Refresh(ctx, refresh, r.Scopes)
		if err != nil {
			refreshErr = err
			if errors.Is(err, ErrRevoked) {
				return q.MarkFailed(ctx, store.MarkFailedParams{ID: id, LastError: reasonOf(c, err), Reauthorize: true})
			}
			return nil
		}
		token = t.Access
		params := store.SaveTokensParams{ID: id, SealedAccessToken: s.seal(workspace, id, purposeAccess, t.Access),
			SealedRefreshToken: s.seal(workspace, id, purposeRefresh, t.Refresh)}
		if !t.ExpiresAt.IsZero() {
			params.AccessTokenExpiresAt = &t.ExpiresAt
		}
		return q.SaveTokens(ctx, params)
	})
	if err != nil {
		return "", err
	}
	if refreshErr != nil {
		return "", refreshErr
	}
	return token, nil
}

const statusReauthorize = "reauthorize"

var errNoConnector = errors.New("connectors: a connection's connector isn't in the catalog")

// reasonOf is why a connection failed, in our words, naming the connector: what's kept as its last error and shown.
// Never what a provider sent.
func reasonOf(c Connector, err error) string {
	var pe *providerError
	switch {
	case errors.Is(err, ErrRevoked):
		return c.Name + " no longer accepts this connection's access: it was revoked, expired, or its password " +
			"changed. Connect it again."
	case errors.Is(err, ErrForbidden):
		return c.Name + " refused: the account hasn't granted what this connector needs. Connect it again and allow " +
			"everything it asks for."
	case errors.Is(err, ErrNotConfigured):
		return c.Name + " isn't configured on this server: its operator needs to set up its OAuth app."
	case errors.Is(err, errClient):
		return c.Name + " refused this server's OAuth app: its client ID or secret is wrong. Its operator needs to " +
			"check them."
	case errors.Is(err, errUnreachable):
		return c.Name + " couldn't be reached. It's tried again shortly."
	case errors.Is(err, errMalformed):
		return c.Name + " answered something unexpected. It's tried again shortly."
	case errors.As(err, &pe):
		if pe.Status == 429 {
			return c.Name + " asked us to slow down. It's tried again shortly."
		}
		if pe.Status >= 500 {
			return c.Name + " had a problem of its own. It's tried again shortly."
		}
		return c.Name + " refused the request. It's tried again shortly."
	}
	return "Something went wrong on our side. It's tried again shortly."
}

// activity is one thing a connection did, to keep.
type activity struct {
	kind     string
	ok       bool
	summary  string
	duration time.Duration
	by       *uuid.UUID
}

// record keeps a in the connection's recent activity, pruned to its newest 50 from 30 days, and, by how it ended,
// when the connection last worked or why it didn't.
func (s *Service) record(ctx context.Context, q *store.Queries, connection uuid.UUID, a activity, failure string,
	reauthorize bool) error {
	outcome := "succeeded"
	if !a.ok {
		outcome = "failed"
	}
	if err := q.AddActivity(ctx, store.AddActivityParams{ConnectionID: connection, Kind: a.kind, Outcome: outcome,
		Summary: a.summary, DurationMs: int32(min(a.duration.Milliseconds(), 1<<30)), ByUser: a.by}); err != nil { //nolint:gosec // bounded
		return err
	}
	if err := q.PruneActivity(ctx, connection); err != nil {
		return err
	}
	if a.ok {
		return q.MarkWorked(ctx, store.MarkWorkedParams{ID: connection, Synced: a.kind == "sync"})
	}
	if failure != "" {
		return q.MarkFailed(ctx, store.MarkFailedParams{ID: connection, LastError: failure, Reauthorize: reauthorize})
	}
	return nil
}

// recordIn keeps a in its own transaction in the workspace.
func (s *Service) recordIn(ctx context.Context, workspace, connection uuid.UUID, a activity, failure string,
	reauthorize bool) {
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		return s.record(ctx, q, connection, a, failure, reauthorize)
	})
	if err != nil {
		slog.ErrorContext(ctx, "connectors: keeping a connection's activity", "error", err.Error())
	}
}

// The re-sealing job.
const (
	resealKind  = "connectors.reseal"
	resealEvery = 7 * 24 * time.Hour
	resealPage  = 100
)

type resealPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

func scheduleReseal(ctx context.Context, tx pgx.Tx, workspace uuid.UUID) error {
	return queue.Schedule(ctx, tx, resealKind, workspace.String(), resealPayload{Workspace: workspace}, resealEvery)
}

// Reseal seals again, under the current key, each of the workspace's tokens another key sealed. One that doesn't open
// is counted and left as it is.
func (s *Service) Reseal(ctx context.Context, workspace uuid.UUID) (secretbox.Count, error) {
	var count secretbox.Count
	if s.secrets == nil {
		return count, errNoSecretBox
	}
	prefix := secretbox.Prefix(s.secrets.Current())
	var after uuid.UUID
	for {
		var rows []store.SealedConnectionsRow
		var page secretbox.Count
		err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
			q := store.New(tx)
			var err error
			rows, err = q.SealedConnections(ctx, store.SealedConnectionsParams{After: after, Prefix: prefix,
				RowLimit: resealPage})
			if err != nil {
				return err
			}
			page = secretbox.Count{}
			for _, r := range rows {
				after = r.ID
				access, err1 := s.reseal(r.SealedAccessToken, sealContext(workspace, r.ID, purposeAccess))
				refresh, err2 := s.reseal(r.SealedRefreshToken, sealContext(workspace, r.ID, purposeRefresh))
				if err1 != nil || err2 != nil {
					page.Unopened++
					continue
				}
				if err := q.ResealTokens(ctx, store.ResealTokensParams{ID: r.ID, SealedAccessToken: access,
					SealedRefreshToken: refresh}); err != nil {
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

func (s *Service) reseal(sealed []byte, sealedFor [][]byte) ([]byte, error) {
	if sealed == nil {
		return nil, nil
	}
	out, _, err := s.secrets.Reseal(sealed, sealedFor...)
	return out, err
}

// ResealAll re-seals every workspace's that keeps any connection: what `harbinger reseal` runs.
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
				continue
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

func (s *Service) resealJob(ctx context.Context, j jobs.Job) error {
	var p resealPayload
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop
	}
	count, err := s.Reseal(ctx, p.Workspace)
	if err != nil {
		return err
	}
	if count.Unopened > 0 {
		slog.WarnContext(ctx, "connectors: tokens that didn't open, left as they are", "workspace_id",
			p.Workspace.String(), "unopened", count.Unopened)
	}
	var left bool
	err = s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		left, err = q.HasLiveConnections(ctx)
		return err
	})
	if err != nil {
		return err
	}
	if !left {
		return jobs.ErrStop
	}
	return nil
}
