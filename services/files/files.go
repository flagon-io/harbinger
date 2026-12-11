// Package files is the core's files service (docs/engineering/records-life.md#files-and-attachments): files attached
// to any record, whatever its object, their versions, and what each is attached to. The bytes never pass through the
// API: a client asks to upload, puts the bytes straight into the private bucket by a presigned PUT for exactly that
// size and type, then says it's done, and the service checks what arrived (its size, its first bytes against its
// type, its SHA-256) before the version is ready. Only a ready version is read, by a link signed for five minutes:
// raster images and PDFs inline, everything else as a download. Nothing in the bucket is ever published.
//
// Every write follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): a file's ID may be
// the client's, every write takes an Idempotency-Key and If-Match, a delete is a tombstone in the files' changes feed,
// and the sweep deletes bytes later: uploads never completed after a day, files in the trash after 30 days.
package files

import (
	"context"
	"embed"
	"errors"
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
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/tenancy"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
)

// Name is the service's name and its schema's.
const Name = "files"

//go:embed migrations/*.sql
var migrations embed.FS

// The limits on files and their links.
const (
	// MaxSize is the largest file one upload takes: a single presigned PUT. Past it, a multipart upload, which isn't
	// offered yet.
	MaxSize = 64 << 20
	// UploadTTL is how long an upload's URL works.
	UploadTTL = 15 * time.Minute
	// LinkTTL is how long a link to a file's bytes works.
	LinkTTL = 5 * time.Minute
	// AbandonAfter is how long an upload may wait to be completed before the sweep deletes it, row and bytes.
	AbandonAfter = 24 * time.Hour
	// TrashFor is how long a file stays in the trash before the sweep purges it.
	TrashFor = 30 * 24 * time.Hour
)

// Objects is where an object's definitions in a workspace come from: the objects service's client, which says what
// prefix its records' IDs carry.
type Objects interface {
	Schema(ctx context.Context, workspace uuid.UUID, object string) (objectsclient.Schema, error)
}

// Records says which records of the records service's objects aren't a workspace's, or are in its trash: the records
// service's client.
type Records interface {
	Missing(ctx context.Context, workspace uuid.UUID, refs []fields.Ref) ([]fields.Ref, error)
}

// Service is the files service.
type Service struct {
	pool    *pgxpool.Pool
	keys    *idempotency.Keys
	events  *events.Log
	bucket  *storage.Bucket
	scanner Scanner
	objects Objects
	records Records
	// now is the clock the sweep reads, for its tests.
	now func() time.Time
}

// New returns the service, querying through pool as the app role. Without a bucket (WithBucket) every operation that
// touches bytes answers 503; without a scanner (WithScanner) a version waits in checking until there's one.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, filesclient.EventTypes()...), now: time.Now}
}

// WithBucket returns the service keeping files' bytes in bucket, the private one (storage.FilesFromEnv): never the
// public bucket. Without one, uploads and links answer 503.
func (s *Service) WithBucket(bucket *storage.Bucket) *Service {
	s.bucket = bucket
	return s
}

// WithScanner returns the service scanning each version with scanner once its bytes are checked: NoScanner, where an
// install chooses none and every version says it was skipped, or a daemon's (ParseScanner).
func (s *Service) WithScanner(scanner Scanner) *Service {
	s.scanner = scanner
	return s
}

// WithObjects returns the service checking the records files are attached to: their objects through the objects
// service's client, and the records service's own records through its client.
func (s *Service) WithObjects(objects Objects, records Records) *Service {
	s.objects, s.records = objects, records
	return s
}

// WithClock returns the service sweeping by now's time: a test's clock, to sweep as though days had passed.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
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

// Components implements service.Components: its job queue's and its event log's tables, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), events.Migrations(Name)}
}

// EventNamespaces implements service.Producer: files' events are named in file, theirs alone.
func (s *Service) EventNamespaces() []string { return filesclient.EventNamespaces }

// EventLog implements service.Producer: files' log, of the types its client declares.
func (s *Service) EventLog() *events.Log { return s.events }

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// The kinds of job: scanning one version, and each workspace's sweep.
const (
	scanKind  = "files.scan"
	sweepKind = "files.sweep"
)

// Background implements service.Background: its job runner, scanning versions and sweeping each workspace's
// abandoned uploads and trash, and its event log's relay.
func (s *Service) Background(ctx context.Context) error {
	r := jobs.NewRunner(queue, s.pool, jobs.NewPacer(s.pool), slog.Default())
	r.Register(jobs.Kind{Name: scanKind, Handler: s.scanJob, Concurrency: 4, Lease: 5 * time.Minute,
		Backoff: time.Minute, MaxBackoff: time.Hour},
		jobs.Kind{Name: sweepKind, Handler: s.sweepJob, Concurrency: 2, Lease: 5 * time.Minute})
	var relayErr error
	var wg sync.WaitGroup
	wg.Go(func() { relayErr = s.events.Run(ctx) })
	err := r.Run(ctx)
	wg.Wait()
	return errors.Join(err, relayErr)
}

// Internal is the service's internal endpoints, for other services through its client (services/files/client):
// never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+filesclient.RecordFilesPath, s.recordFilesEndpoint)
	mux.HandleFunc("POST "+filesclient.KeepPath, s.keepEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// who is the person acting: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// errNotFound is the answer for a file that doesn't exist and for another workspace's, alike.
var errNotFound = huma.Error404NotFound("We couldn't find that file. It may have been deleted, or it's in another " +
	"workspace.")

// errNoFiles is every operation touching bytes while no private bucket is configured: files fail closed, and are
// never kept anywhere else.
var errNoFiles = httpapi.Unavailable("Files aren't available yet: this install has no bucket for them.")
