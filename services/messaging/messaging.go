// Package messaging is the core's messaging (docs/engineering/messaging.md): everything a workspace sends the people
// it deals with, by email and text, and what they've agreed to receive. Every app, workflow and agent sends through
// it, never to a provider, so one gate checks every message the same way:
//
//   - A message goes to one address (an email address, or a phone number in E.164), from one of the workspace's
//     senders, for a purpose (informational or marketing), rendered from a template's version or written as it is,
//     about a record when it says ({object, id}), once per key when it has one.
//   - Nothing is sent in a request. Sending is the outbox's (messaging.send): when a message is due, the gate checks,
//     in order, consent, suppression, the sender's registration, what marketing must carry, the recipient's quiet
//     hours and the rules' limits on attempts (internal/jurisdiction, in the recipient's zone), and the workspace's
//     rate. A message that may go later is held until then, never dropped; one that may not go is blocked, with why.
//   - The consent ledger is appended, never changed: each address's agreements and revocations by channel and purpose,
//     with how, where and the words shown. A STOP reply revokes every text to its number at once.
//   - Providers are transports behind one interface (Transport): Resend for email, Twilio for text, and the log
//     transport, which records a message and marks it delivered without sending it, for local, tests and staging.
//     Their word about a message (delivered, bounced, failed) comes back signed to plain routes (callbacks.go).
//   - Every message's life is logged (message_events), and its outcomes are events on the spine: message.sent,
//     message.delivered, message.failed and message.held, and consent.changed for the ledger.
//
// Every record is offline-ready (docs/engineering/architecture.md#offline-ready-writes): client-made IDs,
// Idempotency-Key on every write, versions and If-Match, soft deletes and changes feeds.
package messaging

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

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jurisdiction"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/tenancy"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
)

// Name is the service's name and its schema's.
const Name = "messaging"

//go:embed migrations/*.sql
var migrations embed.FS

// Contacts is where a contact's name, addresses and numbers come from: the contacts service's client.
type Contacts interface {
	Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error)
}

// Service is the messaging service.
type Service struct {
	pool     *pgxpool.Pool
	keys     *idempotency.Keys
	box      *outbox.Box
	events   *events.Log
	rules    *jurisdiction.Rules
	contacts Contacts
	// email and sms are each channel's transport, nil where the install sends none.
	email, sms Transport
	// publicURL is the API's own address, where providers send their word and recipients unsubscribe.
	publicURL string
	// twilioToken checks the signatures of what Twilio sends; resendSecret what Resend sends.
	twilioToken  string
	resendSecret []byte
	// locator places a consent's address; nil is none.
	locator geoip.Locator
	now     func() time.Time
}

// New returns the service, querying through pool as the app role, sending nothing until its transports are set
// (WithTransports).
func New(pool *pgxpool.Pool) *Service {
	s := &Service{pool: pool, keys: idempotency.New(pool, Name), rules: jurisdiction.Default(), now: time.Now}
	s.box = outbox.New(pool, Name, outbox.Kind{Name: sendKind, Handler: s.deliver, Schedule: retrySchedule})
	s.events = events.NewLog(pool, Name, messagingclient.EventTypes()...)
	return s
}

// WithTransports sets each channel's transport: nil for a channel the install doesn't send.
func (s *Service) WithTransports(email, sms Transport) *Service {
	s.email, s.sms = email, sms
	return s
}

// WithContacts sets where contacts' addresses come from: the contacts service's client.
func (s *Service) WithContacts(c Contacts) *Service {
	s.contacts = c
	return s
}

// WithPublicURL sets the API's own address, which providers' callbacks and unsubscribe links are under.
func (s *Service) WithPublicURL(u string) *Service {
	s.publicURL = u
	return s
}

// WithSigning sets what checks the providers' callbacks: Twilio's auth token, and Resend's webhook signing secret
// (whsec_...). Without one, that provider's callbacks are refused.
func (s *Service) WithSigning(twilioAuthToken, resendWebhookSecret string) *Service {
	s.twilioToken = twilioAuthToken
	s.resendSecret = resendKey(resendWebhookSecret)
	return s
}

// WithLocator sets what places a consent's address, approximately, kept beside it as evidence. Without one, the
// address is kept alone.
func (s *Service) WithLocator(l geoip.Locator) *Service {
	s.locator = l
	return s
}

// WithClock sets the service's clock, for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithRules sets the jurisdiction rules the gate asks, for tests.
func (s *Service) WithRules(r *jurisdiction.Rules) *Service {
	s.rules = r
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

// Components implements service.Components: its outbox, which sends, and its events.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{outbox.Migrations(Name), events.Migrations(Name)}
}

// EventNamespaces implements service.Producer: message and consent, its alone.
func (s *Service) EventNamespaces() []string { return messagingclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// Outbox is the service's outbox: for tests, which wait for what it's sending (Box.Wait) or sweep it (SweepOnce).
func (s *Service) Outbox() *outbox.Box { return s.box }

// Background implements service.Background: the outbox's sweep, which sends what's due, and the events' relay.
func (s *Service) Background(ctx context.Context) error {
	var wg sync.WaitGroup
	var relayErr error
	wg.Go(func() { relayErr = s.events.Run(ctx) })
	err := s.box.Run(ctx)
	wg.Wait()
	return errors.Join(err, relayErr)
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// who is the person acting, or none: a workspace acting as itself, a provider, a job.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// manager refuses a member whose access doesn't hold permission: what a workspace sends from, and how, is for those
// who may change it. A workspace's own token acts as the workspace.
func manager(ctx context.Context, permission string) error {
	if _, ok := auth.MembershipFrom(ctx); !ok {
		return nil
	}
	if !access.Can(ctx, permission) {
		return huma.Error403Forbidden("Only the workspace's owners and admins change what it sends messages from, " +
			"and how.")
	}
	return nil
}

// logError logs what went wrong, never what a message says or who it's to.
func logError(ctx context.Context, what string, err error) {
	slog.ErrorContext(ctx, "messaging failed", "while", what, "error", err.Error())
}

// tags are every operation's: one, Messaging.
var tags = []string{"Messaging"}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Messaging",
		Description: "What a workspace sends the people it deals with, by email and text: messages, templates, " +
			"senders and sending settings, and the consent ledger of what each address has agreed to receive."})
	s.registerSettings(api)
	s.registerSenders(api)
	s.registerTemplates(api)
	s.registerMessages(api)
	s.registerConsents(api)
}

// workspacePath is where a workspace's collection is.
func workspacePath(collection string) string {
	return "/workspaces/{workspaceId}/" + collection
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
