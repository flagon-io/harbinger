// Package connectors is the connector framework (README.md, docs/engineering/connectors.md): a workspace's
// connections to the systems it already uses, and what each connector does over one.
//
//   - Connectors (catalog.go): what the install offers, each one an app of Harbinger's, by its slug, with what it asks
//     for at the other system and why. A connector whose OAuth app the install hasn't set up is listed as not available,
//     with why and the settings that make it available, and can't be connected: an optional integration is off, never
//     hidden and never a reason not to start.
//   - Connections (connections.go): one account at another system, connected by OAuth with PKCE, its tokens sealed
//     (internal/secretbox) and refreshed as they're used (tokens.go); a member's own, or the workspace's. Disconnecting
//     revokes them at the provider where it can, and leaves a tombstone.
//   - Every connection can be tested (tests.go): a Test action answered step by step, its recent activity, and when it
//     last worked (docs/engineering/architecture.md#every-connection-can-be-tested).
//   - The sync engine (syncengine/): cursors, external IDs and their versions, a rule for conflicts, and loop
//     prevention, so a change we wrote never comes back as theirs. Calendar sync (calendar.go) runs on it: a member's
//     busy times read in, the entries apps put on their calendar written out.
//   - Contacts import (contacts.go): a one-shot import, previewed first, written through Contacts' API.
//
// Records apps sync (connections, busy times, calendar entries) follow the API's offline rules: IDs a client may
// choose, idempotency keys on writes, versions checked by If-Match, tombstones, and a feed of changes since a cursor
// (feed.go).
package connectors

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/secretbox"
	connectorsclient "github.com/flagon-io/harbinger/services/connectors/client"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// Name is the service's name and its schema's.
const Name = "connectors"

//go:embed migrations/*.sql
var migrations embed.FS

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// Service is the connectors service.
type Service struct {
	pool      *pgxpool.Pool
	keys      *idempotency.Keys
	secrets   *secretbox.Keys
	providers map[string]Provider
	// redirect is where every provider sends a person back to: the app's /connections/callback.
	redirect string
	// notify is the origin providers notify of calendar changes at (WithNotifications), or "" for none.
	notify   string
	contacts ContactsImporter
	// members says who's still a member (tenants' client): a member's own connection goes once they leave.
	members auth.Workspaces
	now     func() time.Time
	only    []uuid.UUID
}

// New returns the service, querying through pool as the app role, with no provider configured: every connector is
// listed, and none can be connected, until WithConnectors gives it the install's OAuth apps.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), now: time.Now,
		providers: map[string]Provider{}}
}

// WithConnectors returns the service with the install's OAuth apps (config.Connectors): each provider's connectors are
// configured once its app is.
func (s *Service) WithConnectors(c config.Connectors) *Service {
	return s.WithProviders(NewGoogle(c.Google, GoogleEndpoints()), NewMicrosoft(c.Microsoft, MicrosoftEndpoints(c.MicrosoftTenant)))
}

// WithTestProviders adds the test provider and lists its connectors, when on (CONNECTORS_TEST_PROVIDERS).
func (s *Service) WithTestProviders(on bool) *Service {
	if on {
		return s.WithProviders(NewTestProvider())
	}
	return s
}

// WithProviders returns the service speaking to these providers, by their names: for tests, which speak to fakes.
func (s *Service) WithProviders(ps ...Provider) *Service {
	for _, p := range ps {
		s.providers[p.Name()] = p
	}
	return s
}

// WithRedirectURI returns the service sending people back to uri from every provider: the app's /connections/callback,
// registered with each provider's OAuth app.
func (s *Service) WithRedirectURI(uri string) *Service {
	s.redirect = uri
	return s
}

// WithSecrets returns the service sealing connections' tokens with keys (ENCRYPTION_KEY). Without them, nothing can
// be connected: there's nothing to seal with.
func (s *Service) WithSecrets(keys *secretbox.Keys) *Service {
	s.secrets = keys
	return s
}

// WithMembers returns the service asking w (tenants' client) whether a connection's member is still one: a member's own
// connection is removed, its grant revoked, once they've left the workspace. Without it, nobody is asked.
func (s *Service) WithMembers(w auth.Workspaces) *Service {
	s.members = w
	return s
}

// WithContacts returns the service importing contacts through c: Contacts' client. Without it, an import can be
// previewed and not run.
func (s *Service) WithContacts(c ContactsImporter) *Service {
	s.contacts = c
	return s
}

// WithClock returns the service telling the time by now: for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithWorkspaces returns the service's job runner claiming only these workspaces' jobs: for tests, which share one
// database side by side.
func (s *Service) WithWorkspaces(ids ...uuid.UUID) *Service {
	s.only = ids
	return s
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// Components implements service.Components: its job queue's table, in its schema.
func (s *Service) Components() []migrate.Source { return []migrate.Source{jobs.Migrations(Name)} }

// Background implements service.Background: its job runner, syncing connections and writing calendar entries out.
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

// RunDue runs the jobs due now, up to limit, as the runner would: for tests.
func (s *Service) RunDue(ctx context.Context, limit int) (int, error) {
	return s.runner(nil).RunDue(ctx, limit)
}

func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	r.Register(
		jobs.Kind{Name: syncKind, Handler: s.syncJob, Concurrency: 8, Lease: 2 * time.Minute},
		jobs.Kind{Name: syncNowKind, Handler: s.syncJob, Concurrency: 8, Lease: 2 * time.Minute},
		jobs.Kind{Name: pushKind, Handler: s.pushJob, Concurrency: 8, Lease: time.Minute, Backoff: 10 * time.Second,
			MaxBackoff: 10 * time.Minute},
		jobs.Kind{Name: resealKind, Handler: s.resealJob, Lease: time.Minute},
	)
	for _, ws := range s.only {
		r.Only = append(r.Only, map[string]string{"workspace_id": ws.String()})
	}
	return r
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Connections", Description: "A workspace's connections to the systems it already uses, " +
			"through Harbinger's connectors: each one a member's own (their calendar) or the workspace's, connected " +
			"by OAuth, tested step by step, with its recent activity and when it last worked."},
		&huma.Tag{Name: "Calendars", Description: "Members' calendars as connectors sync them: when each member is " +
			"busy, read from their connected calendars, and the entries apps put on their calendars, written out to " +
			"them."})
	s.registerConnections(api)
	s.registerTests(api)
	s.registerCalendar(api)
	s.registerContacts(api)
	s.registerNotifications(api)
}

// inTenant runs fn with the queries in the workspace's transaction.
func (s *Service) inTenant(ctx context.Context, workspace uuid.UUID, fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

// caller is who's acting in which workspace: a member, with their role. Anyone else is 401.
func caller(ctx context.Context) (auth.Membership, uuid.UUID, error) {
	user, ok := auth.UserFrom(ctx)
	m, in := auth.MembershipFrom(ctx)
	if !ok || !in {
		return m, user, errSignIn
	}
	return m, user, nil
}

// manages says whether the request's access manages the workspace's connections (connectors:manage), as the edge
// compiled it from the membership.
func manages(ctx context.Context) bool { return access.Can(ctx, connectorsclient.ManageConnections) }

var errSignIn = huma.Error401Unauthorized("Sign in to continue.")

// idempotencyClaim claims the request's Idempotency-Key in tx, the write's transaction.
func idempotencyClaim(ctx context.Context, tx pgx.Tx) error { return idempotency.Claim(ctx, tx) }

// isRLSViolation says err is a row another workspace's: an ID taken there, which a policy refused.
func isRLSViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "42501"
}

// httpClient is how the service calls providers: plain HTTPS to their fixed hosts, bounded.
var httpClient = &http.Client{Timeout: 20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
