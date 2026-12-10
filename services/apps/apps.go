// Package apps is the apps service: the registry of apps that reach a person's workspaces, each an app with versions,
// every version a manifest (internal/manifest), and, as it grows, the OAuth 2.1 authorization server that grants
// them access. Its design is docs/engineering/apps.md.
//
// It never reads identity's or tenants' tables: it learns who's calling from the principal (internal/auth), and
// whether a person is in a workspace through auth.Workspaces, as the edge does.
package apps

import (
	"embed"
	"io/fs"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/signing"
)

// Name is the service's name and its schema's.
const Name = "apps"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the apps service.
type Service struct {
	pool      *pgxpool.Pool
	fetch     Getter
	publicURL string
	mcpURL    string
	sites     config.Sites
	members   Members
	teller    Teller
	keys      *idempotency.Keys
	// layout is where its emails link to (WithLayout): until it's set, composing one panics.
	layout mail.Layout
	// signer signs calls to apps' tools (WithSigner), and poster sends them (tools.go).
	signer *signing.Signer
	poster Poster
}

// WithLayout returns the service composing its emails on l: their links and wordmark on www in its environment.
func (s *Service) WithLayout(l mail.Layout) *Service {
	s.layout = l
	return s
}

// New returns the service, querying through pool as the app role, and fetching clients' metadata documents through
// the guarded fetcher.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, fetch: fetch.New(MaxDocument, FetchTimeout), keys: idempotency.New(pool, Name),
		poster: fetch.New(MaxToolResponse, ToolTimeout)}
}

// WithFetcher returns the service fetching metadata documents through g instead: a test's fixtures.
func (s *Service) WithFetcher(g Getter) *Service {
	s.fetch = g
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
	s.registerConsent(api)
	s.registerAuthorizedApps(api)
	s.registerApps(api)
	s.registerClientSecrets(api)
	s.registerInstallations(api)
	s.registerListings(api)
	s.registerTools(api)
	s.registerSetup(api)
}
