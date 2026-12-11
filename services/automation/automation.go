// Package automation is the core's workflows and automation (docs/engineering/workflows.md, README.md): when this
// happens, do that, without code. A workflow is a trigger, conditions and actions, in order:
//
//   - The trigger is an event (any public type a producer declares, from the event spine), or a date on a record:
//     some days before or after a date an event about the record carries, kept as a timer the record's later events
//     move (follow.go).
//   - Conditions compare the event's fields with values (definition.go): every one must hold for a run to start.
//   - Actions call other services only through their clients, never as Go and never their tables, or a URL through
//     the guarded fetcher (actions.go). Their inputs are templates over the event's fields.
//
// A run is one firing, pinned to the definition it started on, unique by its workflow and what started it, so an
// event read twice starts one run. Its actions run in order as a job on the service's queue (run.go), each attempt
// recorded with its input, outcome and error, each call carrying the step's own idempotency key, kept across retries;
// an action that fails on what may pass is retried with backoff, and one that fails on what won't fails the run. A
// workflow can be paused, which starts no more runs. Runs are kept 30 days.
package automation

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
)

// Name is the service's name and its schema's.
const Name = "automation"

//go:embed migrations/*.sql
var migrations embed.FS

// Sender posts to a URL: the guarded fetcher (internal/fetch), deployed.
type Sender interface {
	Post(ctx context.Context, url string, header http.Header, body []byte) (*fetch.Response, error)
}

// Service is the automation service.
type Service struct {
	pool *pgxpool.Pool
	keys *idempotency.Keys
	send Sender
	now  func() time.Time
	// only are the workspaces whose jobs the service's runner claims: nil, deployed, for every one.
	only []uuid.UUID
	// producers are the services whose public events can trigger workflows (WithProducers), and follower follows them.
	producers    []Producer
	follower     *events.Follower
	followerOnce sync.Once
	// clients are the services actions call, each through its client: nil until wired, and an action needing one
	// isn't offered without it.
	clients Clients
}

// New returns the service, querying through pool as the app role, and calling URLs through the guarded fetcher.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), send: fetch.New(MaxResponseBody, Timeout),
		now: time.Now}
}

// WithSender returns the service calling URLs through send instead of the guarded fetcher: for tests, which receive
// on their own machine, where the fetcher would rightly refuse.
func (s *Service) WithSender(send Sender) *Service {
	s.send = send
	return s
}

// WithClock returns the service telling the time by now: for tests of date triggers.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithWorkspaces returns the service's job runner claiming only these workspaces' jobs: for tests, which share one
// database side by side. Deployed, it claims every workspace's.
func (s *Service) WithWorkspaces(ids ...uuid.UUID) *Service {
	s.only = ids
	return s
}

// WithClients returns the service calling the services its actions use through these clients.
func (s *Service) WithClients(c Clients) *Service {
	s.clients = c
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

// Components implements service.Components: its job queue, and its subscriptions' cursors and parked events.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), events.FollowerMigrations(Name)}
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Workflows", Description: "A workspace's workflows: when an event happens, or a date on a " +
			"record comes, check the conditions, then do the actions, in order, without code."},
		&huma.Tag{Name: "Workflow runs", Description: "Each time a workflow ran: what started it, and how each of " +
			"its actions went."})
	s.registerWorkflows(api)
	s.registerRuns(api)
	s.registerCatalog(api)
}

// The limits and times automation keeps to.
const (
	// MaxWorkflows is how many workflows a workspace may have.
	MaxWorkflows = 200
	// Timeout bounds a call to a URL, from resolving its host to the answer's last byte.
	Timeout = 30 * time.Second
	// MaxResponseBody is how much of a URL's answer is read.
	MaxResponseBody = 64 << 10
	// RunRetention is how long a finished run is kept.
	RunRetention = 30 * 24 * time.Hour
	// LoopRuns and LoopWindow are the rate a loop is stopped at: a workflow starting more than LoopRuns runs for one
	// record within LoopWindow starts no more for it until the window has passed.
	LoopRuns   = 10
	LoopWindow = 10 * time.Minute
)

var queue = jobs.NewQueue(Name)

// The jobs the service runs.
const (
	runKind       = "automation.run"
	timerKind     = "automation.timer"
	retentionKind = "automation.retention"
)

// Background implements service.Background: its job runner, paced to its database.
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	// A run's actions call other services and URLs, each bounded, within the lease the runner renews anyway. A
	// handler's own error is the database's: retried soon. An action's failures are the run's own schedule (run.go).
	r.Register(jobs.Kind{Name: runKind, Handler: s.runJob, Concurrency: 8, Lease: time.Minute,
		Backoff: 5 * time.Second, MaxBackoff: 5 * time.Minute},
		jobs.Kind{Name: timerKind, Handler: s.timerJob, Concurrency: 4, Lease: time.Minute,
			Backoff: 5 * time.Second, MaxBackoff: 5 * time.Minute},
		jobs.Kind{Name: retentionKind, Handler: s.retentionJob, Lease: time.Minute})
	for _, ws := range s.only {
		r.Only = append(r.Only, map[string]string{"workspace_id": ws.String()})
	}
	return r
}

// RunDue runs the queue's due jobs once, up to limit of each kind: for tests and the seed.
func (s *Service) RunDue(ctx context.Context, limit int) (int, error) {
	return s.runner(nil).RunDue(ctx, limit)
}

type retentionJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// scheduleRetention makes the workspace's daily removal of runs past RunRetention, in tx: idempotent.
func scheduleRetention(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) error {
	return queue.Schedule(ctx, tx, retentionKind, tenant.String(), retentionJob{Workspace: tenant}, 24*time.Hour)
}

func (s *Service) retentionJob(ctx context.Context, j jobs.Job) error {
	var p retentionJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	for {
		var n int64
		err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
			n, err = storeOf(tx).DeleteOldRuns(ctx, new(s.now().Add(-RunRetention)))
			return err
		})
		if err != nil || n < 500 {
			return err
		}
		if err := jobs.Pace(ctx); err != nil {
			return err
		}
	}
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// manager is the caller of an operation that changes workflows, refused unless their role in the workspace manages
// them: owners and admins. Anyone else is 403, since they know the workspace exists.
func manager(ctx context.Context) (auth.Membership, *uuid.UUID, error) {
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !inWorkspace {
		return m, nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	if m.Role != auth.RoleOwner && m.Role != auth.RoleAdmin {
		return m, nil, huma.Error403Forbidden("Only the workspace's owners and admins manage its workflows.")
	}
	if u, ok := auth.UserFrom(ctx); ok {
		return m, &u, nil
	}
	return m, nil, nil
}
