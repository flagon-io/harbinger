// Package quotes is the Quotes app: priced offers to a customer, or a contact who isn't one yet, at one of its places,
// from the catalog, once or on a schedule, sent as a link the customer opens without signing in, and accepts and
// signs, or declines. Accepting makes what was sold: an agreement for each recurring line, through Agreements' client,
// and a job for the one-time work, through Field service's, when the workspace has it. It's installable, never on by
// default: its operations answer 404 in a workspace that hasn't installed it (httpapi.App).
//
// It owns its quotes and nothing else. The customer and the place are the Customers app's, the contact Contacts', the
// items the Catalog's, each read through its client, with what a quote must keep as it was offered (the customer's
// name, the address, each line's name and price) copied when it's set. A quote is numbered when it's first sent,
// gapless per workspace (internal/sequence); changing a sent quote is a new revision under the same number, and
// sending that one supersedes the last.
//
// Every write follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): a create takes the
// ID its caller made, every write an Idempotency-Key and If-Match, a delete leaves a tombstone, and quotes have a
// changes feed. Its events (services/quotes/client) say when a quote is sent, accepted or declined.
package quotes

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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/sequence"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	quotesclient "github.com/flagon-io/harbinger/services/quotes/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// Name is the service's name and its schema's.
const Name = "quotes"

// App is the first-party app its operations are part of: installed, they're on.
const App = quotesclient.App

// FieldServiceApp is the app whose jobs an accepted quote's one-time work becomes, when the workspace has it.
const FieldServiceApp = "field-service"

//go:embed migrations/*.sql
var migrations embed.FS

// The services it reads and makes things in, by their clients.
type (
	// Customers is the Customers app's client: who the customer is and where its places are.
	Customers interface {
		Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer,
			error)
		Places(ctx context.Context, workspace uuid.UUID, ids, customers []uuid.UUID) ([]customersclient.Place, error)
	}
	// Contacts is the Contacts app's client: a quote for someone who isn't a customer yet.
	Contacts interface {
		Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error)
	}
	// Catalog is the Catalog's client: what a line sells, and its price.
	Catalog interface {
		Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error)
	}
	// Agreements is Agreements' client: the agreement an accepted recurring line becomes.
	Agreements interface {
		Create(ctx context.Context, in agreementsclient.Creation) (agreementsclient.Made, error)
	}
	// Jobs is Field service's client: the job an accepted quote's one-time work becomes.
	Jobs interface {
		Create(ctx context.Context, in fieldserviceclient.JobCreation) (fieldserviceclient.Job, error)
	}
	// Apps is the apps service's client: whether the workspace has Field service.
	Apps interface {
		Installed(ctx context.Context, workspace uuid.UUID, app string) (bool, error)
	}
	// Documents is the documents service's client: an acceptance's documents, rendered as PDFs and kept in Files,
	// write-once.
	Documents interface {
		Render(ctx context.Context, r documentsclient.Render) (documentsclient.Rendered, error)
	}
	// Workspaces is the tenants service's client: the workspace's name, who a quote is from.
	Workspaces interface {
		WorkspaceName(ctx context.Context, workspace uuid.UUID) (name, slug string, err error)
	}
)

// Service is the quotes service.
type Service struct {
	pool       *pgxpool.Pool
	keys       *idempotency.Keys
	events     *events.Log
	counters   sequence.Counters
	sites      config.Sites
	now        func() time.Time
	customers  Customers
	contacts   Contacts
	catalog    Catalog
	agreements Agreements
	jobs       Jobs
	apps       Apps
	workspaces Workspaces
	documents  Documents
	locator    geoip.Locator
	// only is the workspaces whose jobs the runner claims, for tests: none claims every workspace's.
	only []uuid.UUID
}

// New returns the service, querying through pool as the app role. Its clients come with Using, and where its links
// point with WithSites.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), counters: sequence.New(Name), now: time.Now,
		events: events.NewLog(pool, Name, quotesclient.EventTypes()...)}
}

// Using gives the service the clients of the services it calls.
func (s *Service) Using(customers Customers, contacts Contacts, catalog Catalog, agreements Agreements, made Jobs,
	apps Apps, workspaces Workspaces) *Service {
	s.customers, s.contacts, s.catalog, s.agreements, s.jobs, s.apps, s.workspaces = customers, contacts, catalog,
		agreements, made, apps, workspaces
	return s
}

// WithDocuments gives the service the documents service's client, which renders and keeps each acceptance's
// documents. Without it, they wait.
func (s *Service) WithDocuments(documents Documents) *Service { s.documents = documents; return s }

// WithWorkspaces returns the service's job runner claiming only these workspaces' jobs: for tests, which share one
// database side by side.
func (s *Service) WithWorkspaces(ids ...uuid.UUID) *Service { s.only = ids; return s }

// WithSites sets where the app is, which a quote's link opens.
func (s *Service) WithSites(sites config.Sites) *Service { s.sites = sites; return s }

// WithLocator sets what places an acceptance's address, approximately, kept beside it as evidence. Without one, the
// address is kept alone.
func (s *Service) WithLocator(l geoip.Locator) *Service { s.locator = l; return s }

// WithClock sets the clock, for tests: what's expired, and when.
func (s *Service) WithClock(now func() time.Time) *Service { s.now = now; return s }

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

// Components implements service.Components: its jobs, its log of events and its counters, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), events.Migrations(Name), sequence.Migrations(Name)}
}

// EventNamespaces implements service.Producer: quotes' events are named in quotes, theirs alone.
func (s *Service) EventNamespaces() []string { return quotesclient.EventNamespaces }

// EventLog implements service.Producer: quotes' log, of the types its client declares.
func (s *Service) EventLog() *events.Log { return s.events }

// Internal is the service's internal handler, for other services through its client: its log, which followers read.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

var queue = jobs.NewQueue(Name)

// Background implements service.Background: its job runner, which makes what accepted quotes sold and keeps their
// documents.
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	r.Register(jobs.Kind{Name: fulfilKind, Handler: s.fulfilJob, Lease: 2 * time.Minute},
		jobs.Kind{Name: keepKind, Handler: s.keepJob, Lease: 2 * time.Minute, Backoff: time.Minute,
			MaxBackoff: time.Hour})
	for _, ws := range s.only {
		r.Only = append(r.Only, map[string]string{"workspace_id": ws.String()})
	}
	return r
}

// RunDue runs the queue's due jobs once, for tests and the seed.
func (s *Service) RunDue(ctx context.Context) (int, error) { return s.runner(nil).RunDue(ctx, 100) }

// The paths of a workspace's quotes, and of a quote's link, which needs no session.
const (
	quotesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/quotes"
	quotePath  = quotesPath + "/{quoteId}"
	linkPath   = "/quote-links/{quoteLinkId}"
)

var tags = []string{"Quotes"}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Quotes",
		Description: "Priced offers to customers, from the catalog, once or on a schedule: sent as a link the " +
			"customer accepts and signs, or declines, without signing in. Accepting makes the agreement and the " +
			"job. On once the workspace installs Quotes."})
	s.registerQuotes(api)
	s.registerSending(api)
	s.registerLinks(api)
}

func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// write runs fn on the quote in the tenant's transaction, with the request's Idempotency-Key claimed, the quote locked
// and its version checked against If-Match.
func (s *Service) write(ctx context.Context, id uuid.UUID, pre httpapi.Precondition,
	fn func(pgx.Tx, *store.Queries, store.QuotesQuote) error) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockQuote(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if check && row.Version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(tx, q, row)
	})
}

// who is the person acting, for created_by and updated_by: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// errNotFound is the answer for a quote that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("We couldn't find that quote. It may have been deleted, or it's in another " +
	"workspace.")
