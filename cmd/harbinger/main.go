// Command harbinger is Harbinger's API: one binary, with a subcommand for each thing it does.
//
//	harbinger serve        serve the API (the default)
//	harbinger migrate      apply every hosted service's migrations, as the owner role: production's release command,
//	                       run before a deploy's new code starts
//	harbinger seed         make the seeded accounts (internal/seed) as written, signing them out (--reset, the
//	                       default), or only those missing (--missing); never in production
//	harbinger release      migrate, then, where seeded accounts belong (staging), seed --missing: staging's release
//	                       command
//	harbinger emails       write the design system's email gallery (web/docs) from every hosted service's previews:
//	                       make generate
//	harbinger database-hosts
//	                       say which kind of host each database URL names (pooled, direct, local or other), never
//	                       the URL: run on a Machine, it checks the app's secrets (docs/engineering/deployment.md)
//	harbinger import-client-document <client_id>
//	                       record the metadata document on stdin as that client's, for one whose host refuses our
//	                       servers: it stands in while a live fetch fails (docs/engineering/apps.md)
//	harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none
//	                       grant a workspace capacity without payment, or take it back: an operator's, never the
//	                       workspace's own, recorded in its security log (docs/engineering/billing.md)
//	harbinger healthcheck  ask the API on this machine for /livez, for a container's health check (the image has
//	                       no shell or curl), and exit 0 if it answers 200
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/errortracking"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/ratelimit"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/services/apps"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/billing"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	"github.com/flagon-io/harbinger/services/identity"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/webhooks"
)

// platform is the services the API runs, every one but services/example (the reference no environment runs), on pool
// as the app role, sender sends their email, and pwned checks new passwords against known breaches. pool and sender
// are nil, and pwned empty, where nothing is queried or sent: migrating, and writing the OpenAPI document.
type platform struct {
	identity *identity.Service
	tenants  *tenants.Service
	webhooks *webhooks.Service
	apps     *apps.Service
	billing  *billing.Service
	limits   *ratelimit.Limiter
	// log serves the security log to those it belongs to, naming people through identity's client.
	log *securitylog.Reader
	// appsClient is the edge's way to the apps service: in process, unless APPS_URL says where it runs.
	appsClient *appsclient.Client
	// tenantsClient and identityClient are the edge's ways to the tenants and identity services, the same way.
	tenantsClient  *tenantsclient.Client
	identityClient *identityclient.Client
	// billingClient is tenants' way to the billing service, the same way.
	billingClient *billingclient.Client
}

func newPlatform(pool *pgxpool.Pool, sender mail.Sender, pwned identity.PwnedPasswords) platform {
	p := platform{identity: identity.New(pool, sender, pwned), tenants: tenants.New(pool), webhooks: webhooks.New(pool),
		apps: apps.New(pool), billing: billing.New(pool), limits: ratelimit.New(pool, ratelimit.Default),
		log: securitylog.NewReader(pool)}
	p.appsClient = appsclient.New(rpc.InProcess(p.apps.Internal()))
	p.tenantsClient = tenantsclient.New(rpc.InProcess(p.tenants.Internal()))
	p.identityClient = identityclient.New(rpc.InProcess(p.identity.Internal()))
	p.billingClient = billingclient.New(rpc.InProcess(p.billing.Internal()))
	p.wire()
	return p
}

// wire hands each service the clients of those it calls.
func (p platform) wire() {
	p.apps.WithPeople(p.tenantsClient, teller{p.identityClient})
	p.tenants.WithPeople(p.identityClient).WithApps(p.appsClient).WithPayments(p.billingClient)
	p.identity.WithWorkspaces(p.tenantsClient).WithApps(p.appsClient)
	p.billing.WithTenants(p.tenantsClient)
	p.log.WithPeople(people{p.identityClient}).WithTokens(p.tenantsClient)
}

func (p platform) services() []service.Service {
	return []service.Service{p.identity, p.tenants, p.webhooks, p.apps, p.billing}
}

// hosts is everything the API serves operations from: its services, and the platform's own (the security log's
// reader), which has a service's shape but is no service: its migrations are the platform's (sources).
func (p platform) hosts() []service.Service { return append(p.services(), p.log) }

// people is how the security log names who acted and whom it was done to (securitylog.People): the identity client.
type people struct{ identity *identityclient.Client }

func (p people) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]securitylog.Person, error) {
	found, err := p.identity.People(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]securitylog.Person, len(found))
	for id, person := range found {
		out[id] = securitylog.Person{Name: person.Name, Email: person.Email, AvatarURL: person.AvatarURL}
	}
	return out, nil
}

// edge wires the services that answer the edge's questions into it, each through its client: who a credential is,
// and whether its user is in a workspace. The platform never imports a service; this is where they meet.
func (p platform) edge() server.Edge {
	return server.Edge{Credentials: credentials{identity: p.identityClient, apps: p.appsClient,
		tenants: p.tenantsClient}, Workspaces: p.tenantsClient, Limits: p.limits}
}

// teller is apps' way to email a person, and to say who people are (apps.Teller): the identity client. Everything apps
// tells a person is about who can reach their account, so it's security mail: always sent, to their primary address.
type teller struct{ identity *identityclient.Client }

func (t teller) Tell(ctx context.Context, user uuid.UUID, m mail.Message) error {
	return t.identity.Tell(ctx, identityclient.Message{User: user, Category: identityclient.CategorySecurity,
		Subject: m.Subject, Text: m.Text, HTML: m.HTML})
}

func (t teller) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]apps.Person, error) {
	people, err := t.identity.People(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]apps.Person, len(people))
	for id, p := range people {
		out[id] = apps.Person{Name: p.Name, Email: p.Email, AvatarURL: p.AvatarURL}
	}
	return out, nil
}

// credentials routes a secret to the service that issued it, by its prefix: an OAuth access token (hba_) to apps, a
// workspace access token (hbw_) to tenants, each through its client; anything else, a session's token or a personal
// access token, to identity.
type credentials struct{ identity, apps, tenants auth.Credentials }

func (c credentials) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	switch {
	case strings.HasPrefix(secret, credential.AccessTokenPrefix):
		return c.apps.Authenticate(ctx, secret)
	case strings.HasPrefix(secret, credential.WorkspaceTokenPrefix):
		return c.tenants.Authenticate(ctx, secret)
	}
	return c.identity.Authenticate(ctx, secret)
}

// connect is p with its clients pointed at the services in.URLs names, remotely, with the internal token; the rest
// stay in process.
func (p platform) connect(in config.Internal) platform {
	if u := in.URLs["apps"]; u != "" {
		p.appsClient = appsclient.New(rpc.Remote(u, in.Token))
	}
	if u := in.URLs["tenants"]; u != "" {
		p.tenantsClient = tenantsclient.New(rpc.Remote(u, in.Token))
	}
	if u := in.URLs["identity"]; u != "" {
		p.identityClient = identityclient.New(rpc.Remote(u, in.Token))
	}
	if u := in.URLs["billing"]; u != "" {
		p.billingClient = billingclient.New(rpc.Remote(u, in.Token))
	}
	p.wire()
	return p
}

// internal is each service's internal handler, by name: what the internal listener serves (rpc.Serve).
func (p platform) internal() map[string]http.Handler {
	return map[string]http.Handler{"apps": p.apps.Internal(), "identity": p.identity.Internal(),
		"tenants": p.tenants.Internal(), "billing": p.billing.Internal()}
}

// run serves the API on cfg's address and, when in.Port is set, the services' internal endpoints on theirs, until ctx
// is done or either fails. A request's panic, or its 5xx's cause, is reported to tracker (nil: nowhere).
func run(ctx context.Context, log *slog.Logger, cfg config.Config, in config.Internal, p platform,
	tracker *errortracking.Tracker, services []service.Service) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	internalErr := make(chan error, 1)
	if in.Port == "" {
		internalErr <- nil
	} else {
		go func() {
			internalErr <- rpc.Serve(ctx, log, net.JoinHostPort(cfg.Host, in.Port), in.Token, p.internal())
			cancel()
		}()
	}
	// The webhooks' worker sends what's due until the API stops, then lets its attempts in flight finish.
	working := make(chan struct{})
	go func() {
		defer close(working)
		p.webhooks.Work(ctx)
	}()
	// Each service's background work (its job runner, over its own queue), on every machine: it stops claiming once
	// the server stops, and drains what's running beside the server's own draining.
	var background sync.WaitGroup
	for _, svc := range services {
		if b, ok := svc.(service.Background); ok {
			background.Go(func() {
				if err := b.Background(ctx); err != nil {
					log.ErrorContext(ctx, "a service's background work stopped", "service", svc.Name(),
						"error", err.Error())
				}
			})
		}
	}
	// New builds the handler, and each request it serves brings its own context.
	h := server.New(log, cfg, p.edge(), services...).ReportTo(tracker) //nolint:contextcheck // ctx isn't a request's
	err := server.Run(ctx, log, cfg.Addr(), h)
	cancel()
	<-working
	background.Wait()
	if ierr := <-internalErr; err == nil {
		err = ierr
	}
	return err
}

// hosted are the services the API runs, without a database: for what only needs their names and migrations.
func hosted() []service.Service { return newPlatform(nil, nil, identity.PwnedPasswords{}).services() }

// sources are the migrations `harbinger migrate` applies: the platform's own (the rate limit's counts and the
// security log), then each hosted service's, after the platform components it keeps in its schema (its job queue).
func sources() []migrate.Source {
	srcs := []migrate.Source{ratelimit.Source(), securitylog.Source()}
	for _, svc := range hosted() {
		if c, ok := svc.(service.Components); ok {
			srcs = append(srcs, c.Components()...)
		}
		if m := svc.Migrations(); m != nil {
			srcs = append(srcs, migrate.Source{Schema: svc.Name(), FS: m})
		}
	}
	return srcs
}

// localDatabaseURL is compose.yml's database as the app role, through its pooler (PgBouncer, in transaction mode), as
// the API connects hosted.
const localDatabaseURL = "postgres://harbinger_app:harbinger_app@127.0.0.1:6432/harbinger"

// localOwnerURL is compose.yml's database as the owner, straight to Postgres, as migrations connect hosted.
const localOwnerURL = "postgres://harbinger_owner:harbinger_owner@127.0.0.1:5432/harbinger"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if err := command(cmd); err != nil {
		fmt.Fprintln(os.Stderr, "harbinger:", err)
		os.Exit(1)
	}
}

// command runs cmd until it's done or the process is told to stop (SIGINT, SIGTERM).
func command(cmd string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch cmd {
	case "serve":
		return serve(ctx, os.Getenv, slog.SetDefault)
	case "migrate":
		return runMigrate(ctx, os.Getenv)
	case "seed":
		return runSeed(ctx, os.Getenv, os.Args[2:])
	case "release":
		return release(ctx, os.Getenv)
	case "emails":
		return runEmails(os.Args[2:])
	case "database-hosts":
		databaseHosts(os.Stdout, os.Getenv)
		return nil
	case "import-client-document":
		return importClientDocument(ctx, os.Getenv, os.Args[2:], os.Stdin, os.Stdout)
	case "complimentary":
		return runComplimentary(ctx, os.Getenv, os.Args[2:], os.Stdout)
	case "healthcheck":
		return healthcheck(ctx, os.Getenv("PORT"))
	default:
		return fmt.Errorf("unknown command %q: serve, migrate, seed, release, emails, database-hosts, complimentary, "+
			"import-client-document or healthcheck", cmd)
	}
}

// logger writes JSON on stdout, one line each, every line naming the environment and the build, and a request's
// lines its request_id.
func logger(cfg config.Config) *slog.Logger {
	return slog.New(server.LogHandler(slog.NewJSONHandler(os.Stdout, nil))).
		With("env", string(cfg.Env), "version", cfg.Version)
}

// runSeed makes the seeded accounts (internal/seed) in this environment's database, as the app role, under
// row-level security like any request: --reset (the default) puts each back as written, signing it out; --missing
// makes only what doesn't exist yet. It refuses production, and any environment it doesn't know, before reading
// anything else or connecting to anything.
func runSeed(ctx context.Context, getenv func(string) string, args []string) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	missing := flags.Bool("missing", false, "make only what doesn't exist yet, signing nobody out")
	reset := flags.Bool("reset", false, "put every seeded account back as written, signing it out (the default)")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return errors.New("usage: harbinger seed [--reset | --missing]")
	}
	if *missing && *reset {
		return errors.New("seed --reset or --missing, not both")
	}
	mode := seed.Reset
	if *missing {
		mode = seed.Missing
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	if !seed.Allowed(env) {
		return fmt.Errorf("seeding is never done in %s: only local, test and staging have seeded accounts", env)
	}
	dbURL, err := config.LocalDefault(getenv, env, "DATABASE_URL", localDatabaseURL)
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	p := newPlatform(pool, nil, identity.PwnedPasswords{})
	if err := seed.Run(ctx, env, mode, seed.Accounts, p.identity, p.tenants); err != nil {
		return err
	}
	version := getenv("VERSION")
	if version == "" {
		version = "dev"
	}
	logger(config.Config{Env: env, Version: version}).
		InfoContext(ctx, "seeded", "mode", string(mode), "accounts", len(seed.Accounts))
	return nil
}

// release is staging's release command, run before a deploy's new code starts: migrate, then seed whatever seeded
// account is missing, signing nobody out. Fly's release command is one command, with no shell to chain two, hence
// this one. Where seeded accounts never belong (production), it only migrates; production's release command is
// migrate anyway. A seeding that fails is logged and doesn't stop the release: the migrations the new code needs
// are applied, and test accounts are no reason to keep it from starting.
func release(ctx context.Context, getenv func(string) string) error {
	if err := runMigrate(ctx, getenv); err != nil {
		return err
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	if !seed.Allowed(cfg.Env) {
		return nil
	}
	if err := runSeed(ctx, getenv, []string{"--missing"}); err != nil {
		logger(cfg).ErrorContext(ctx, "the seeded accounts weren't seeded", "error", err.Error())
	}
	return nil
}

// serve runs the API, its settings from getenv. It hands its logger to setDefault, which main makes the process's
// (slog.SetDefault), so whatever logs without one of its own logs the same; tests, side by side, leave theirs be.
func serve(ctx context.Context, getenv func(string) string, setDefault func(*slog.Logger)) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	in, err := config.LoadInternal(getenv)
	if err != nil {
		return err
	}
	// Where the client's address comes from: required outside local, none included.
	if cfg.ClientIP, err = config.LoadClientIP(getenv, cfg.Env); err != nil {
		return err
	}
	// The rest of the install, which the API links to: the app, and the site and the docs, each "none" if there's none.
	if cfg.Sites, err = config.LoadSites(getenv, cfg.Env); err != nil {
		return err
	}
	// The origin lock: required outside local and test, as enforce, report or off.
	if cfg.Origin, err = config.LoadOrigin(getenv, cfg.Env); err != nil {
		return err
	}
	// The app forwards people's addresses with the internal token. Locally, both use the same stand-in.
	cfg.InternalToken = in.Token
	if cfg.InternalToken == "" && cfg.Env == config.EnvLocal {
		cfg.InternalToken = config.LocalInternalToken
	}
	// Billing: required outside local, none included, so plans are never on or off because nobody said.
	bill, err := config.LoadBilling(getenv, cfg.Env)
	if err != nil {
		return err
	}
	log := logger(cfg)
	setDefault(log)
	sender, err := mail.FromEnv(getenv, cfg.Env)
	if err != nil {
		return err
	}
	// Emails' buttons go to the app; their wordmark and home to the site, or with none, the app. Their footer ends
	// with who makes or runs the install only where it says so.
	layout, err := mail.NewLayout(cfg.Sites, getenv(mail.AttributionSetting))
	if err != nil {
		return err
	}
	pwned, err := pwnedPasswords(getenv, cfg.Env)
	if err != nil {
		return err
	}
	avatars, err := storage.FromEnv(getenv, cfg.Env)
	if errors.Is(err, storage.ErrNotConfigured) {
		// Storage is optional: an install without a bucket runs everything else, and avatars answer 503. Said once, as
		// it starts, and not as an error, since nothing's wrong. Any storage setting given is still checked, failing
		// closed.
		log.InfoContext(ctx, "avatars are off: no bucket is configured (AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY "+
			"are not set), so their operations answer 503")
		avatars, err = nil, nil
	}
	if err != nil {
		return err
	}
	// Error tracking (PostHog): required outside local and test, as a project's key or "off".
	tracker, err := errortracking.FromEnv(getenv, cfg.Env, cfg.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = tracker.Close() }()
	dbURL, err := config.LocalDefault(getenv, cfg.Env, "DATABASE_URL", localDatabaseURL)
	if err != nil {
		return err
	}
	// As the app role, under row-level security: Open refuses a role that would see every tenant's rows. Warm: a few
	// connections stay open however quiet it gets, so a request after a quiet spell never waits for one to open.
	pool, err := database.OpenWarm(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	p := newPlatform(pool, sender, pwned).connect(in)
	p.identity.WithAvatars(avatars).WithLayout(layout)
	p.apps.WithPublicURL(cfg.PublicURL, cfg.MCPPublicURL, cfg.Sites).WithLayout(layout)
	p.tenants.WithMail(sender).WithLayout(layout).WithBilling(bill.On())
	p.billing.WithProvider(provider(bill)).WithSites(cfg.Sites)
	services := p.services()
	names := make([]string, len(services))
	for i, svc := range services {
		names[i] = svc.Name()
	}
	// The kind of host the pool connects to (pooled, once the cluster has a pooler), never the URL.
	log.InfoContext(ctx, "hosting", "services", names, "database_host", database.HostKind(dbURL),
		"billing", string(bill.Provider))
	return run(ctx, log, cfg, in, p, tracker, p.hosts())
}

// runMigrate applies the platform's and the hosted services' migrations. DATABASE_OWNER_URL must be set outside
// local, or the release fails before the new code starts, and must reach Postgres itself: migrating holds a session's
// advisory lock and runs long DDL, which a pooler in transaction mode would spread over server connections shared with
// others. A URL on the pooler's host is refused before anything connects.
func runMigrate(ctx context.Context, getenv func(string) string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	log := logger(cfg)
	ownerURL, err := config.LocalDefault(getenv, cfg.Env, "DATABASE_OWNER_URL", localOwnerURL)
	if err != nil {
		return err
	}
	host := database.HostKind(ownerURL)
	if host == database.HostPooled {
		return errors.New("DATABASE_OWNER_URL is on the connection pooler's host: migrations need the direct one " +
			"(the install guide's Postgres section: web/docs/content/docs/get-started/self-hosting/install.mdx, " +
			"\"Set up Postgres\")")
	}
	srcs := sources()
	if err := migrate.Up(ctx, log, ownerURL, srcs); err != nil {
		return err
	}
	log.InfoContext(ctx, "migrated", "schemas", len(srcs), "database_host", host)
	return nil
}

// databaseHosts writes which kind of host each of the API's database URLs names, or that it isn't set: never the URL,
// a secret. On a Machine, `fly ssh console --app harbinger-staging-api -C "/harbinger database-hosts"` checks the
// app's secrets.
func databaseHosts(w io.Writer, getenv func(string) string) {
	for _, name := range []string{"DATABASE_URL", "DATABASE_OWNER_URL"} {
		kind := "not set"
		if u := getenv(name); u != "" {
			kind = database.HostKind(u)
		}
		_, _ = fmt.Fprintf(w, "%s: %s\n", name, kind)
	}
}

// pwnedPasswords is where identity checks new passwords against known breaches: PWNED_PASSWORDS_URL, the API's origin
// (identity.PwnedPasswordsURL deployed, a fake in tests). Locally it defaults to the real one; anywhere else it must be
// set, like every other setting.
func pwnedPasswords(getenv func(string) string, env config.Env) (identity.PwnedPasswords, error) {
	origin, err := config.LocalDefault(getenv, env, "PWNED_PASSWORDS_URL", identity.PwnedPasswordsURL)
	if err != nil {
		return identity.PwnedPasswords{}, err
	}
	if u, err := url.Parse(origin); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return identity.PwnedPasswords{}, fmt.Errorf("PWNED_PASSWORDS_URL is not an origin: it takes %s",
			identity.PwnedPasswordsURL)
	}
	return identity.PwnedPasswords{URL: strings.TrimSuffix(origin, "/")}, nil
}

func healthcheck(ctx context.Context, port string) error {
	if port == "" {
		port = "8080"
	}
	// gosec's G704 takes PORT for a request to anywhere: it's only ever this process's, on loopback.
	live := "http://127.0.0.1:" + port + server.LivePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, live, http.NoBody) //nolint:gosec // loopback only
	if err != nil {
		return fmt.Errorf("unhealthy: %w", err)
	}
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Do(req) //nolint:gosec // loopback only
	if err != nil {
		return fmt.Errorf("unhealthy: %w", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s", res.Status)
	}
	return nil
}
