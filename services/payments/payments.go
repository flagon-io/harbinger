// Package payments is the core's payments: a workspace's account at a payment provider, its customers' payment
// methods on file, the payments taken from them and the refunds given back (docs/engineering/payments.md). It knows no
// domain: an app (Invoicing) asks it for a payment through its client, naming what it pays for in its own words.
//
// Card and bank details never reach Harbinger. A method is added in the provider's hosted fields in the person's
// browser, against a setup the provider opened, and what's kept is the provider's token and what's shown of it. Every
// payment is recorded before the provider is asked, with the key its request carries, so an answer lost on the way is
// asked about again with the same key and never taken twice. The provider's events are believed only signed with the
// account's own secret, and each is taken once.
//
// The provider is behind Provider: Stripe (stripe.go), with the workspace's own account in test mode, and a test
// provider (testprovider.go) that moves no money, for local work, tests and trying it out.
package payments

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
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
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/tenancy"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
	"github.com/flagon-io/harbinger/services/payments/internal/store"
)

// Name is the service's name and its schema's.
const Name = "payments"

//go:embed migrations/*.sql
var migrations embed.FS

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

// Service is the payments service.
type Service struct {
	pool    *pgxpool.Pool
	keys    *idempotency.Keys
	events  *events.Log
	secrets *secretbox.Keys
	// providers are the providers a workspace may connect, by name: Stripe always, the test provider where it's on.
	providers map[string]Provider
	publicURL string
	customers Customers
	mu        sync.Mutex
}

// New returns the service, querying through pool as the app role, with Stripe's own API and no test provider.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name),
		events:    events.NewLog(pool, Name, paymentsclient.EventTypes()...),
		secrets:   secretbox.Ephemeral(),
		providers: map[string]Provider{ProviderStripe: NewStripe("")}}
}

// WithSecrets returns the service sealing accounts' keys with keys: the install's (ENCRYPTION_KEY).
func (s *Service) WithSecrets(keys *secretbox.Keys) *Service {
	s.secrets = keys
	return s
}

// WithStripe returns the service calling Stripe's API at apiURL: stripe-mock's, outside production.
func (s *Service) WithStripe(p Provider) *Service {
	s.providers[ProviderStripe] = p
	return s
}

// WithTestProvider returns the service offering the test provider, which moves no money: never in production.
func (s *Service) WithTestProvider(on bool) *Service {
	if on {
		s.providers[ProviderTest] = TestProvider()
	} else {
		delete(s.providers, ProviderTest)
	}
	return s
}

// WithPublicURL returns the service telling each account where its provider sends events: under the API's public
// address.
func (s *Service) WithPublicURL(u string) *Service {
	s.publicURL = u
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

// EventNamespaces implements service.Producer.
func (s *Service) EventNamespaces() []string { return paymentsclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// Background implements service.Background: its job runner, asking the provider again about payments whose answer
// was lost or that are still processing, and its event log's relay.
func (s *Service) Background(ctx context.Context) error {
	r := jobs.NewRunner(queue, s.pool, jobs.NewPacer(s.pool), slog.Default())
	r.Register(jobs.Kind{Name: checkKind, Handler: s.checkJob, Concurrency: 4, Lease: time.Minute,
		Backoff: time.Minute, MaxBackoff: time.Hour})
	var wg sync.WaitGroup
	var relayErr error
	wg.Go(func() { relayErr = s.events.Run(ctx) })
	err := r.Run(ctx)
	wg.Wait()
	return errors.Join(err, relayErr)
}

// tags are the operations' tag.
var tags = []string{"Payments"}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Payments",
		Description: "The workspace's payment provider, its customers' cards and bank accounts on file (the " +
			"provider's tokens, never their numbers), and the payments taken from them and refunded."})
	s.registerAccounts(api)
	s.registerMethods(api)
	s.registerPayments(api)
	s.registerEvents(api)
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

// who is the person acting: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// The purposes an account's secrets are sealed for, each bound to its workspace and account too.
const (
	purposeSecretKey     = "payments.secret_key"
	purposeWebhookSecret = "payments.webhook_secret"
)

func sealContext(workspace, account uuid.UUID, purpose string) [][]byte {
	return [][]byte{[]byte(purpose), []byte(workspace.String()), []byte(account.String())}
}

// credentials unseals an account's keys for one call.
func (s *Service) credentials(a store.PaymentsAccount) (Credentials, error) {
	c := Credentials{Account: a.ID, Workspace: a.TenantID, PublishableKey: a.PublishableKey}
	hook, err := s.secrets.Open(a.SealedWebhookSecret, sealContext(a.TenantID, a.ID, purposeWebhookSecret)...)
	if err != nil {
		return Credentials{}, err
	}
	c.WebhookSecret = string(hook)
	if a.SealedSecretKey != nil {
		key, err := s.secrets.Open(a.SealedSecretKey, sealContext(a.TenantID, a.ID, purposeSecretKey)...)
		if err != nil {
			return Credentials{}, err
		}
		c.SecretKey = string(key)
	}
	return c, nil
}

// provider is the account's provider, or why it can't be used here.
func (s *Service) provider(a store.PaymentsAccount) (Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.providers[a.Provider]
	if !ok {
		return nil, errProviderOff
	}
	return p, nil
}

// connected is the workspace's live account, its provider and its keys.
func (s *Service) connected(ctx context.Context, q *store.Queries) (store.PaymentsAccount, Provider, Credentials,
	error) {
	a, err := q.LiveAccount(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, nil, Credentials{}, errNoAccount
	}
	if err != nil {
		return a, nil, Credentials{}, err
	}
	p, err := s.provider(a)
	if err != nil {
		return a, nil, Credentials{}, err
	}
	c, err := s.credentials(a)
	return a, p, c, err
}

// randomSecret is a secret of 32 random bytes, for the test provider's webhooks.
func randomSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	return "whsec_" + base64.RawURLEncoding.EncodeToString(b)
}

var (
	errNoAccount = huma.Error409Conflict("The workspace has no payment provider connected. An owner or admin " +
		"connects one in Settings, Payments.")
	errProviderOff = huma.Error409Conflict("The workspace's payment provider isn't available on this server.")
	errProvider    = httpapi.Unavailable("The payment provider couldn't be reached. Try again: nothing is " +
		"done twice.")
)
