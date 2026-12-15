// Package tenants is the tenants service: the control plane. People call a tenant a workspace: each one, and who
// belongs to it with what role. A person can belong to several and switch between them. It's the one service whose
// central table isn't tenant-owned: a workspace is the thing the others are owned by, and its ID is their tenant_id.
//
// It answers the edge's question, whether a user may act in a workspace (auth.Workspaces), and its operations let a
// signed-in person create a workspace and list theirs.
package tenants

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/events"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Name is the service's name and its schema's.
const Name = "tenants"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the tenants service.
type Service struct {
	pool *pgxpool.Pool
	keys *idempotency.Keys
	// box is its outbox (outbox.go): invitations' emails, sent after the commit.
	box *outbox.Box
	// events is its log: what it records, relayed, and read by followers through its client.
	events *events.Log
	// purgers are the services that purge each deleted workspace and confirm it (WithPurgers).
	purgers []string
	// people is identity's client: who members are, and the addresses a person has verified.
	people *client.Client
	// apps is apps' client: told when someone leaves a workspace, so no app grant of theirs reaches it again.
	apps *appsclient.Client
	// mail sends invitations, composed on layout (WithLayout), which links them to www in its environment.
	mail      mail.Sender
	layout    mail.Layout
	hasLayout bool
	// billing says whether the installation bills its workspaces (WithBilling): without it, every workspace is
	// unlimited, and no plan is offered or shown.
	billing bool
	// single says the install runs one workspace (WithWorkspaceMode): once it has it, making another is refused, and
	// signing up is by invitation alone.
	single bool
	// payments is billing's client: told when a workspace is deleted, so nothing of it is billed again.
	payments *billingclient.Client
	// resolver looks up the records that verify domains (WithResolver): DNS, unless a test says otherwise.
	resolver Resolver
	// secrets seal single sign-on's client secrets (WithSecrets), oidc reaches identity providers (WithFetcher), and
	// redirectURI is what a provider is told to send people back to (WithRedirectURI).
	secrets     *secretbox.Keys
	oidc        *oidc
	redirectURI string
	// publicURL is the API's own, under which each connection's JWKS address is (WithPublicURL), and each workspace's
	// SCIM endpoint; samlURL is under where each workspace's SAML service provider is (WithSAMLURL).
	publicURL, samlURL string
	// probe sends directory sync tests' requests (WithSCIMProbe).
	probe Doer
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service {
	s := &Service{pool: pool, keys: idempotency.New(pool, Name), oidc: defaultOIDC()}
	s.box = s.newOutbox()
	s.events = events.NewLog(pool, Name, tenantsclient.EventTypes()...)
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

// Membership implements auth.Workspaces: user's place in the workspace with this ID, read as that user, so the
// database itself shows them nothing of a workspace they're not in.
func (s *Service) Membership(ctx context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	var row store.MemberWorkspaceRow
	err := database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).MemberWorkspace(ctx, store.MemberWorkspaceParams{ID: workspace, UserID: user})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	if err != nil {
		return auth.Membership{}, err
	}
	m := auth.Membership{Workspace: row.ID, Role: auth.Role(row.Role), SSORequired: row.SsoRequired,
		Slug: row.Slug, MaxTokenLifetime: lifetime(row.MaxTokenLifetime)}
	// What the workspace's own role grants, if theirs is one, and what their teams do, read in the workspace.
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if m.Grants, err = memberGrants(ctx, q, user, m.Role); err != nil {
			return err
		}
		m.TeamGrants, m.Teams, err = memberTeams(ctx, q, user)
		return err
	})
	return m, err
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Workspaces",
		Description: "Where a business's data lives, and who belongs to it. A person can belong to several."})
	tags := []string{"Workspaces"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace", Security: auth.User(scope.WorkspacesWrite),
		Method: http.MethodPost, Path: "/workspaces", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a workspace",
		Description: "Creates a workspace with the caller as its owner. The API addresses it by its `id`; its slug is " +
			"its address for people (app.useharbinger.com/acme), unique, and for now unchangeable: 3 to 40 lowercase " +
			"letters, digits and single hyphens. `Location` is its path. Where the install runs a single workspace " +
			"(`WORKSPACE_MODE=single`), only its first is made: once it has one, it's 403. " +
			"Send an `Idempotency-Key` to retry safely: a retry with the same key gets the first answer again.",
		Extensions: httpapi.NotTool("a new workspace is its maker's to own and pay for: a person decides it"),
	}), s.createWorkspace)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspaces", Security: auth.User(scope.WorkspacesRead), Extensions: httpapi.Tool(),
		Method: http.MethodGet, Path: "/workspaces", Tags: tags,
		Summary: "List your workspaces",
		Description: "Every workspace the caller belongs to, with their role in each, by name: what to switch " +
			"between. `slug` narrows it to those with these slugs, comma-separated: the way to find a workspace " +
			"by its address, which also finds a workspace by a slug it had in the last 90 days. Another's is never listed, whether or not it exists. A page at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, " +
			"the next page's URL in `Link` (rel=\"next\").",
	}, s.listWorkspaces)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace", Security: auth.User(scope.WorkspacesRead), Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}", Tags: tags,
		Summary: "Get a workspace",
		Description: "A workspace the caller belongs to, by its ID. Any other is 404, whether or not it exists. " +
			"To find one by its slug, filter the list: `GET /workspaces?slug=acme`.",
	}, s.getWorkspace)
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Members",
		Description: "Who's in a workspace, with what role: owners run it, admins manage its people, members work in it."})
	s.registerMembers(api, []string{"Members"})
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Invitations",
		Description: "How people join a workspace: invited by its owners and admins, and accepting."})
	s.registerInvitations(api, []string{"Invitations"})
	s.registerInvitee(api, []string{"Invitations"})
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Teams",
		Description: "A workspace's named groups of its members, each with its maintainers and members."})
	s.registerTeams(api, []string{"Teams"})
	s.registerTeamGrants(api, []string{"Teams"})
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Roles",
		Description: "What a workspace's members may do: the built-in roles, the workspace's own, and the " +
			"permissions they're made of."})
	s.registerRoles(api, []string{"Roles"})
	s.registerSettings(api, tags)
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Domains",
		Description: "The domains a workspace proves it owns, by a DNS record: its owners invite people at them " +
			"freely, and single sign-on is required of them."})
	s.registerDomains(api, []string{"Domains"})
	s.registerDomainChecks(api, []string{"Domains"})
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Plans",
		Description: "What a workspace may do, and how much: its plan, where the installation bills, and its " +
			"entitlements, which every check asks."})
	s.registerPlans(api, []string{"Plans"})
	s.registerOperators(api)
	s.registerComplimentary(api)
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Single sign-on",
		Description: "A workspace's connection to its identity provider, by OpenID Connect or SAML 2.0: people at its " +
			"verified domains sign in through it, and its owners may require it of every member."})
	s.registerSSO(api, []string{"Single sign-on"})
	s.registerSSOKeys(api, []string{"Single sign-on"})
	s.registerJoining(api, []string{"Domains"})
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Directory sync",
		Description: "A workspace's identity provider provisioning and deprovisioning its members by SCIM 2.0, at the " +
			"workspace's SCIM endpoint (/workspaces/{workspaceId}/scim/v2), with a token its owners make here."})
	s.registerSCIMTokens(api, []string{"Directory sync"})
	s.registerSCIMTests(api, []string{"Directory sync"})
	s.registerAccessTokens(api)
	s.registerLegalHolds(api)
}

// Workspace is a workspace as the API shows it, with the caller's role in it.
type Workspace struct {
	ID        typeid.WorkspaceID `json:"id" doc:"The workspace's ID."`
	Slug      string             `json:"slug" doc:"Its address for people, unique: app.useharbinger.com/{slug}. The API addresses it by its id." example:"acme"`
	Name      string             `json:"name" doc:"Its name, as people see it." example:"Acme Supply"`
	Role      auth.Role          `json:"role" doc:"The caller's role in it: owner, admin, member, or the key of one of the workspace's own." example:"owner"`
	CreatedAt time.Time          `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	// SSORequired says the app sends a member signed in any other way to the workspace's single sign-on: everything
	// under the workspace answers them 403 until they sign in through it.
	SSORequired bool `json:"sso_required" doc:"Whether the workspace requires its members to sign in through its single sign-on: until they have, in the last 24 hours, everything in it answers 403." example:"false"`
	// MaxTokenLifetimeDays is how long a token may be made to work and still reach the workspace.
	MaxTokenLifetimeDays *int `json:"max_token_lifetime_days" nullable:"true" doc:"Its maximum token lifetime, in days: a token made to work longer, or forever, is 403 in it, and keeps working elsewhere. Null: none." example:"90"`
	// Plan is absent where the installation doesn't bill.
	Plan *WorkspacePlan `json:"plan,omitempty" required:"false" doc:"Its plan, where the installation bills; absent where it doesn't, and every workspace is unlimited."`
	// SampleData is set only by seeding (internal/seed), for a workspace of made-up records the app labels.
	SampleData bool `json:"sample_data" doc:"Whether it holds sample data: a seeded workspace of made-up records, for trying the product, which the app labels as such. Only seeding sets it; it's never a real business." example:"false"`
}

type createWorkspaceInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100" doc:"Its name, 1 to 100 characters." example:"Acme Supply"`
		Slug string `json:"slug" minLength:"3" maxLength:"40" pattern:"^[a-z0-9][a-z0-9-]*[a-z0-9]$" patternDescription:"lowercase letters, digits and hyphens, starting and ending with a letter or digit" doc:"Its address: 3 to 40 lowercase letters, digits and single hyphens." example:"acme"`
		Plan string `json:"plan,omitempty" required:"false" enum:"free,pay_as_you_go" doc:"Its plan, where the installation bills (GET /plans): free, one per person, or pay_as_you_go, pending until its payment method is on file. Left out, Free if it's open to the caller, Pay as you go if not. Where the installation doesn't bill, it's refused: there are no plans." example:"free"`
	}
}

type workspaceOutput struct {
	Location string `header:"Location" doc:"The workspace's path."`
	Body     Workspace
}

type listWorkspacesInput struct {
	httpapi.Page
	Slug []string `query:"slug" maxItems:"100" doc:"Only the workspaces with these slugs, comma-separated." example:"acme"`
}

type listWorkspacesOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Workspace `nullable:"false"`
}

// workspaceKey is where a page of a person's workspaces starts after: the sort key of the last on the page before.
type workspaceKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

type workspaceInput struct {
	httpapi.InWorkspace
}

// reserved are slugs no workspace may take: they're, or may be, the platform's own addresses. A slug is a path today
// (app.useharbinger.com/acme) and is to be a subdomain too (acme.useharbinger.com), so neither may ever shadow one of
// the platform's: its hosts (api., app., docs., mcp., www.) and what mail and certificates ask a domain for, and the
// sites' own pages (/sign-in, /pricing). Add a name here before anything is served at it.
var reserved = []string{
	// The platform's hosts, and those it may yet have.
	"api", "app", "apps", "assets", "cdn", "docs", "files", "mcp", "media", "static", "status", "uploads", "www",
	// Environments and infrastructure.
	"dev", "internal", "local", "localhost", "preview", "production", "sandbox", "staging", "test",
	// What mail and certificates look for on a domain.
	"autoconfig", "autodiscover", "email", "ftp", "imap", "mail", "mta-sts", "pop", "pop3", "send", "rsend", "smtp",
	"webmail",
	// The sites' pages and files: the signed-in product's, and the public site's.
	"about", "account", "accounts", "admin", "auth", "billing", "blog", "dashboard", "help", "home", "login", "logout",
	"new", "oauth", "settings", "sso", "callback", "sign-in", "sign-out", "sign-up", "signin", "signup", "support", "workspaces",
	"saml", "invitations", "livez", "readyz", "healthz", "ingest", "brand", "icon", "icons", "apple-icon", "opengraph-image",
	"terms", "privacy", "security", "legal", "cookies", "pricing", "contact", "careers", "press", "changelog", "cloud",
	"open-source", "platform", "connections", "map", "quote",
}

var (
	errSignIn   = huma.Error401Unauthorized("Sign in to continue.")
	errNotFound = huma.Error404NotFound("There's no such workspace.")
)

func (s *Service) createWorkspace(ctx context.Context, in *createWorkspaceInput) (*workspaceOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	name, slug := strings.TrimSpace(in.Body.Name), in.Body.Slug
	if strings.Contains(slug, "--") || slices.Contains(reserved, slug) {
		return nil, slugTaken()
	}
	plan, status, err := s.newPlan(in.Body.Plan)
	if err != nil {
		return nil, err
	}
	id := uuid.NewV7()
	var w store.TenantsWorkspace
	// In the new workspace's own tenant: it's created, and its creator added as its owner, in one transaction.
	err = database.InTenant(ctx, s.pool, id, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err // a retry of a request still running
		}
		q := store.New(tx)
		if s.single {
			if err := claimOnlyWorkspace(ctx, q); err != nil {
				return err
			}
		}
		if s.billing && plan == entitlements.Free {
			owned, err := claimFree(ctx, q, user, id)
			switch {
			case err != nil:
				return err
			case owned != "" && in.Body.Plan == "":
				plan, status = entitlements.PayAsYouGo, entitlements.Pending // a second one starts on Pay as you go
			case owned != "":
				return invalid("body.plan", "isn't open to you: "+freeTakenReason(owned)+" Choose pay_as_you_go.")
			}
		}
		if w, err = q.CreateWorkspace(ctx, store.CreateWorkspaceParams{ID: id, Slug: slug, Name: name,
			Plan: string(plan), PlanStatus: string(status)}); err != nil {
			return err
		}
		if err := q.AddMember(ctx, store.AddMemberParams{UserID: user, Role: string(auth.RoleOwner)}); err != nil {
			return err
		}
		if err := s.workspaceEvent(ctx, tx, tenantsclient.WorkspaceCreated, w); err != nil {
			return err
		}
		return s.memberAdded(ctx, tx, user, string(auth.RoleOwner), tenantsclient.ViaCreated)
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "workspaces_slug_key" {
		return nil, slugTaken()
	}
	if err != nil {
		return nil, err
	}
	return &workspaceOutput{
		Location: "/workspaces/" + typeid.WorkspaceID(w.ID).String(),
		Body: Workspace{ID: typeid.WorkspaceID(w.ID), Slug: w.Slug, Name: w.Name, Role: auth.RoleOwner,
			CreatedAt: w.CreatedAt.UTC(), Plan: s.planOf(w.Plan, w.PlanStatus, w.Complimentary, utc(w.ComplimentaryEndsAt))},
	}, nil
}

// slugTaken is the one answer for a slug that's in use, reserved or malformed past what the schema checks.
func slugTaken() error {
	return huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
		Location: "body.slug", Message: "is taken: choose another"})
}

func (s *Service) listWorkspaces(ctx context.Context, in *listWorkspacesInput) (*listWorkspacesOutput, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	user := p.User
	var after workspaceKey
	params := store.MemberWorkspacesParams{UserID: user, Slugs: in.Slug, RowLimit: in.Fetch()}
	if reach, all := p.Reach(); !all {
		params.Reach = reach // an app's grant: only the workspaces it reaches
	}
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	var rows []store.MemberWorkspacesRow
	err := database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).MemberWorkspaces(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MemberWorkspacesRow) any {
		return workspaceKey{Name: r.SortName, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Workspace, 0, len(rows))
	for _, r := range rows {
		out = append(out, Workspace{ID: typeid.WorkspaceID(r.ID), Slug: r.Slug, Name: r.Name, Role: auth.Role(r.Role),
			CreatedAt: r.CreatedAt.UTC(), Plan: s.planOf(r.Plan, r.PlanStatus, r.Complimentary,
				utc(r.ComplimentaryEndsAt)),
			SSORequired: r.SsoRequired, MaxTokenLifetimeDays: lifetimeDaysOf(r.MaxTokenLifetime), SampleData: r.SampleData})
	}
	return &listWorkspacesOutput{Link: link, Body: out}, nil
}

// getWorkspace answers inside the workspace: the edge has already found the caller's membership, or answered 404.
func (s *Service) getWorkspace(ctx context.Context, _ *workspaceInput) (*workspaceOutput, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return nil, errSignIn
	}
	var row store.MemberWorkspaceRow
	err := database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).MemberWorkspace(ctx, store.MemberWorkspaceParams{ID: m.Workspace, UserID: user})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &workspaceOutput{Body: Workspace{ID: typeid.WorkspaceID(row.ID), Slug: row.Slug, Name: row.Name,
		Role: auth.Role(row.Role), CreatedAt: row.CreatedAt.UTC(),
		Plan: s.planOf(row.Plan, row.PlanStatus, row.Complimentary,
			utc(row.ComplimentaryEndsAt)), SSORequired: row.SsoRequired,
		MaxTokenLifetimeDays: lifetimeDaysOf(row.MaxTokenLifetime), SampleData: row.SampleData}}, nil
}
