// Package invoicing is the Invoicing foundation app's service: invoices to a workspace's customers, their lines and
// taxes, payments applied to them, credit notes revising them, what each customer owes and how long it's been owed,
// and autopay, charging a customer's default payment method through the core's payments when an invoice is issued
// (services/invoicing/README.md).
//
// It bills what other apps did, through their clients, never their tables: a done job's lines (Field service), a
// completed visit or an agreement's period (Agreements), each billed once. Money is integer minor units with a
// currency; tax is worked out per line, rounded half to even, through the core's tax contract (internal/tax), with
// the workspace's own rate table as its provider.
package invoicing

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/sequence"
	"github.com/flagon-io/harbinger/internal/tax"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	invoicingclient "github.com/flagon-io/harbinger/services/invoicing/client"
	"github.com/flagon-io/harbinger/services/invoicing/internal/store"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
)

// Name is the service's name and its schema's.
const Name = "invoicing"

// App is the app the service belongs to.
const App = "invoicing"

//go:embed migrations/*.sql
var migrations embed.FS

var queue = jobs.NewQueue(Name)

// numbers are the workspace's gapless numbering: invoices and credit notes, each its own series.
var numbers = sequence.New(Name)

// Customers is what Invoicing reads of customers: their names, and their places, for tax.
type Customers interface {
	Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer, error)
	Places(ctx context.Context, workspace uuid.UUID, ids, customers []uuid.UUID) ([]customersclient.Place, error)
}

// Catalog is what Invoicing reads of the catalog: an item's name, price and tax code.
type Catalog interface {
	Items(ctx context.Context, ids []typeid.ItemID) (map[typeid.ItemID]catalogclient.Item, error)
}

// Payments is how Invoicing takes payments: the core's payments service.
type Payments interface {
	Charge(ctx context.Context, r paymentsclient.ChargeRequest) (paymentsclient.Payment, error)
	Payments(ctx context.Context, ids []typeid.PaymentID) (map[typeid.PaymentID]paymentsclient.Payment, error)
}

// Jobs is what Invoicing reads of Field service: done jobs, to bill.
type Jobs interface {
	Jobs(ctx context.Context, ids []typeid.JobID) (map[typeid.JobID]fieldserviceclient.Job, error)
	DoneJobs(ctx context.Context, from, until time.Time) ([]fieldserviceclient.Job, error)
}

// Agreements is what Invoicing reads of Agreements: what's billable in a span.
type Agreements interface {
	Billable(ctx context.Context, workspace typeid.WorkspaceID, from, until time.Time) (agreementsclient.Billables,
		error)
}

// Service is the invoicing service.
type Service struct {
	pool       *pgxpool.Pool
	keys       *idempotency.Keys
	events     *events.Log
	customers  Customers
	catalog    Catalog
	payments   Payments
	jobs       Jobs
	agreements Agreements
	// tax answers each line's rate: the workspace's rate table unless another provider is set.
	tax tax.Provider
	// now is the clock, for tests.
	now func() time.Time
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service {
	s := &Service{pool: pool, keys: idempotency.New(pool, Name),
		events: events.NewLog(pool, Name, invoicingclient.EventTypes()...), now: time.Now}
	s.tax = rateTable{s}
	return s
}

// Using returns the service reading and charging through the other services' clients.
func (s *Service) Using(c Customers, cat Catalog, p Payments, j Jobs, a Agreements) *Service {
	s.customers, s.catalog, s.payments, s.jobs, s.agreements = c, cat, p, j, a
	return s
}

// WithClock returns the service telling the time by now: for tests.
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
		panic(err)
	}
	return sub
}

// Components implements service.Components: its job queue's, event log's and numbering's tables.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{jobs.Migrations(Name), events.Migrations(Name), sequence.Migrations(Name)}
}

// EventNamespaces implements service.Producer.
func (s *Service) EventNamespaces() []string { return invoicingclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// Background implements service.Background: autopay's attempts, settling charges still processing, the scheduled
// runs billing agreements, and the event log's relay.
func (s *Service) Background(ctx context.Context) error {
	r := jobs.NewRunner(queue, s.pool, jobs.NewPacer(s.pool), slog.Default())
	r.Register(jobs.Kind{Name: autopayKind, Handler: s.autopayJob, Concurrency: 4, Lease: 2 * time.Minute,
		Backoff: time.Minute, MaxBackoff: time.Hour})
	r.Register(jobs.Kind{Name: settleKind, Handler: s.settleJob, Concurrency: 4, Lease: time.Minute,
		Backoff: time.Minute, MaxBackoff: 6 * time.Hour})
	r.Register(jobs.Kind{Name: agreementsKind, Handler: s.agreementsJob, Concurrency: 2, Lease: 10 * time.Minute,
		Backoff: 5 * time.Minute, MaxBackoff: 6 * time.Hour})
	var wg sync.WaitGroup
	var relayErr error
	wg.Go(func() { relayErr = s.events.Run(ctx) })
	err := r.Run(ctx)
	wg.Wait()
	return errors.Join(err, relayErr)
}

var tags = []string{"Invoicing"}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Invoicing",
		Description: "Invoices to the workspace's customers, with their lines and taxes, the payments applied to " +
			"them and the credit notes revising them; what each customer owes, and how long it's been owed; " +
			"autopay; and the workspace's invoicing settings and tax rates."})
	s.registerInvoices(api)
	s.registerActions(api)
	s.registerBatches(api)
	s.registerBalances(api)
	s.registerSettings(api)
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

func workspaceOf(ctx context.Context) uuid.UUID {
	t, _ := tenancy.FromContext(ctx)
	return t
}

// who is the person acting: none for a workspace acting as itself, or the service's own jobs.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// today is the date now, in UTC.
func (s *Service) today() time.Time {
	n := s.now().UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// settings are the workspace's, made with their defaults the first time they're read.
func settings(ctx context.Context, q *store.Queries) (store.InvoicingSetting, error) {
	if err := q.EnsureSettings(ctx); err != nil {
		return store.InvoicingSetting{}, err
	}
	return q.Settings(ctx)
}
