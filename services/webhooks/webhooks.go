// Package webhooks is the webhooks service: a workspace's own webhooks, the URLs its owners and admins add for events
// to be sent to, and the delivery of those events (README.md).
//
//   - Endpoints (webhooks, in the API): an https URL, what it's for, whether it's on, and the event types it
//     subscribes to, from the catalog (events.go), which lists only what's delivered.
//
//   - Signing, in the Standard Webhooks format (sign.go): each delivery carries webhook-id, webhook-timestamp and
//     webhook-signature, an HMAC-SHA256 by the endpoint's whsec_ secret. The secret is shown once, as the webhook is
//     added or its secret rotated; after a rotation the one before keeps signing beside it for a day. Secrets are
//     sealed at rest (seal.go).
//
//   - Delivery (deliver.go): at least once, in no promised order, through the guarded fetcher (internal/fetch), each
//     attempt recorded, retried on a schedule (Schedule) until it succeeds or the schedule runs out. Each delivery is
//     a job on the platform's runner (internal/jobs), which every API machine runs, so several machines never send
//     one twice at once.
//
//   - Events (follow.go): the service follows every producer's public events, and each active endpoint subscribed to
//     an event's type gets a delivery of it, made once in the subscription's transaction with its job.
package webhooks

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/secretbox"
	_ "github.com/flagon-io/harbinger/services/webhooks/client" // its permissions, registered as it loads
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// Name is the service's name and its schema's.
const Name = "webhooks"

//go:embed migrations/*.sql
var migrations embed.FS

// Sender sends a delivery: the guarded fetcher (internal/fetch), deployed.
type Sender interface {
	Post(ctx context.Context, url string, header http.Header, body []byte) (*fetch.Response, error)
}

// Service is the webhooks service.
type Service struct {
	pool *pgxpool.Pool
	keys *idempotency.Keys
	send Sender
	now  func() time.Time
	// secrets seal signing secrets (WithSecrets).
	secrets *secretbox.Keys
	// only are the workspaces whose jobs the service's runner claims: nil, deployed, for every one.
	only []uuid.UUID
	// holds are each workspace's legal holds, which retention asks for (WithHolds): nil, retention removes nothing.
	holds retention.Holds
	// producers are the services whose public events it delivers (WithProducers), and follower follows them.
	producers    []Producer
	follower     *events.Follower
	followerOnce sync.Once
}

// New returns the service, querying through pool as the app role, and sending through the guarded fetcher.
func New(pool *pgxpool.Pool) *Service {
	f := fetch.New(MaxResponseBody, Timeout)
	f.Truncate = true // a receiver's answer is kept to show, cut at the limit, never refused for its length
	return &Service{pool: pool, keys: idempotency.New(pool, Name), send: f, now: time.Now}
}

// WithSender returns the service sending through send instead of the guarded fetcher: for tests, which receive on
// their own machine, where the fetcher would rightly refuse.
func (s *Service) WithSender(send Sender) *Service {
	s.send = send
	return s
}

// WithClock returns the service telling the time by now: for tests of the schedule.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithWorkspaces returns the service's job runner claiming only these workspaces' jobs: for tests, which share one
// database side by side, so each sends only its own. Deployed, it claims every workspace's.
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

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Webhooks", Description: "A workspace's " +
		"webhooks: URLs its owners and admins add, each sent a signed POST when an event it subscribes to happens, " +
		"and each delivery's attempts."})
	s.registerEndpoints(api)
	s.registerDeliveries(api)
	s.registerEventTypes(api)
}

// The limits and times delivery keeps to.
const (
	// MaxEndpoints is how many webhooks a workspace may have.
	MaxEndpoints = 20
	// Timeout bounds an attempt, from resolving the host to the answer's last byte kept.
	Timeout = 10 * time.Second
	// MaxResponseBody is how much of a receiver's answer is kept, to show: past it, the body is cut.
	MaxResponseBody = 4 * 1024
	// RotationOverlap is how long a rotated secret keeps signing beside the new one.
	RotationOverlap = 24 * time.Hour
)

// Schedule is when a delivery's attempts are made, each after the one before: at once, then 5 seconds, 5 minutes,
// 30 minutes, 2 hours, 5 hours, 10 hours and 10 hours later, 8 attempts over about 28 hours, as Standard Webhooks
// suggests. An answer of 2xx ends it, delivered; anything else, a redirect included, or no answer, is a failure, and
// the next attempt is due. After the last, the delivery has failed, and only a redelivery sends it again.
var Schedule = []time.Duration{0, 5 * time.Second, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour,
	10 * time.Hour, 10 * time.Hour}

// manager is the caller of a webhook operation, refused unless the request's access holds permission. Anyone else
// is 403, since they know the workspace exists.
func manager(ctx context.Context, permission string) (auth.Membership, uuid.UUID, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return m, user, errSignIn
	}
	if !access.Can(ctx, permission) {
		return m, user, huma.Error403Forbidden("Only the workspace's owners and admins manage its webhooks.")
	}
	return m, user, nil
}

var errSignIn = huma.Error401Unauthorized("Sign in to continue.")

// inTenant runs fn with the queries in the workspace's transaction.
func (s *Service) inTenant(ctx context.Context, m auth.Membership, fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}
