// Package seed defines the seeded accounts: people every environment except production can have, for trying things
// as someone in a given situation (brand new, a workspace's owner, one of its members, someone in two). `harbinger
// seed` makes them (make seed locally; staging after every deploy and from its Seed staging workflow), and www's
// sign-in page offers them from a menu in the email field, from a generated copy of this list
// (web/app/lib/seeded-accounts.json, go generate).
//
// Their passwords are published, here and on that menu. Staging is publicly reachable, with no gate in front of it,
// so anyone who reads this file or opens staging's sign-in page can sign in to staging as any of these people. That's
// deliberate: staging holds only test data, never a real person's. Nothing real belongs in an environment that has
// them, and production never has them: `harbinger seed` refuses to run there (Allowed). The one real thing beside
// them is the people working on Harbinger, as themselves: SEED_WORKSPACE_OWNERS makes their own accounts owners of
// Harbinger's workspace, never touching the accounts (Owners).
//
// Each service seeds only its own tables, through a Seeder: identity makes the people, their passwords and their
// verified addresses; tenants makes the workspaces, their verified domains and the memberships; apps makes the seeded
// apps (Apps), their installations and members' requests for them, and installs Harbinger's own apps on the
// workspaces Installs names. cmd/harbinger hands them these lists, since services never import each other, and the
// platform here never imports a service.
package seed

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Account is one seeded person.
type Account struct {
	// ID is the user's, fixed (a UUIDv7 of its own, never reused), so seeding finds them again whatever was done to
	// them.
	ID typeid.UserID
	// Name is theirs, as people in their workspaces see it.
	Name string
	// Kind is the situation they stand for, which the sign-in menu shows beside the name, so someone new to the
	// project knows whom to choose for what they're about to try.
	Kind string
	// Email is their one, primary, verified address, on .test (RFC 2606), a domain that never resolves: no mail sent
	// to it reaches anyone, and nobody can sign up with it, which would need a code sent there.
	Email string
	// Password is published, and keeps to the API's rule for every password: at least 15 characters, or 8 with a number
	// and a lowercase letter.
	Password string
	// Memberships are the workspaces they're in, with their role in each: none for someone brand new.
	Memberships []Membership
	// Sample is a made-up person in the demo (DemoPeople): no password, an address on example.com, where mail reaches
	// nobody, so nobody signs in as them; they're only seen in their workspace.
	Sample bool
}

// Workspace is one seeded workspace, its ID and slug fixed.
type Workspace struct {
	ID   typeid.WorkspaceID
	Name string
	Slug string
	// VerifiedDomain is a domain it has verified, or none. It's seeded verified, with no DNS asked, so it's on .test,
	// where no record could ever be found: what a verified domain unlocks is tried without owning one.
	VerifiedDomain string
	// Complimentary is the operator's grant it has (billing's override), or none: what an install's operators give a
	// workspace they don't bill, as Flagon gives Harbinger's own.
	Complimentary entitlements.Grant
	// SampleData marks a workspace of made-up records (Demo), which the app labels "Sample data".
	SampleData bool
}

// Membership is a seeded person's place in a seeded workspace.
type Membership struct {
	Workspace Workspace
	Role      auth.Role
}

// The seeded workspaces: two a business might run, so whatever is tried as their people is tried across tenants;
// Harbinger's own, which publishes Harbinger's apps (docs/engineering/marketplace.md); and a developer's, which
// publishes an app of its own for other workspaces to install. Harbinger's is a workspace like any other: nothing
// asks for its slug, and what sets it apart is what it holds, a verified domain and an operator's grant, so it isn't
// billed.
var (
	Northwind = Workspace{ID: typeid.WorkspaceID(uuid.MustParse("019b0000-5eed-7000-8000-000000000101")), Name: "Northwind Supply",
		Slug: "northwind-supply"}
	Bluebird = Workspace{ID: typeid.WorkspaceID(uuid.MustParse("019b0000-5eed-7000-8000-000000000102")), Name: "Bluebird Services",
		Slug: "bluebird-services"}
	Harbinger = Workspace{ID: typeid.WorkspaceID(uuid.MustParse("019b0000-5eed-7000-8000-000000000103")), Name: "Harbinger",
		Slug: "harbinger", VerifiedDomain: "harbinger.test", Complimentary: entitlements.GrantUnlimited}
	Kestrel = Workspace{ID: typeid.WorkspaceID(uuid.MustParse("019b0000-5eed-7000-8000-000000000104")), Name: "Kestrel Labs",
		Slug: "kestrel-labs"}
)

// The seeded people, one for each situation worth signing in as while building. Add one when a situation needs it;
// never change an ID, which would leave the old account behind.
var (
	// Riley is brand new: signed up, and nothing else, so every empty state and every first step is tried as them.
	// Resetting takes them out of any workspace they made since; the workspace itself stays, with nobody in it.
	Riley = Account{
		ID:       typeid.UserID(uuid.MustParse("019b0000-5eed-7000-8000-000000000001")),
		Name:     "Riley Chen",
		Kind:     "New to Harbinger",
		Email:    "riley@harbinger.test",
		Password: "riley-seeded-harbinger",
	}
	// Sam is a workspace's owner, who can do everything there is to do in it.
	Sam = Account{
		ID:          typeid.UserID(uuid.MustParse("019b0000-5eed-7000-8000-000000000002")),
		Name:        "Sam Rivera",
		Kind:        "Workspace owner",
		Email:       "sam@harbinger.test",
		Password:    "sam-seeded-harbinger",
		Memberships: []Membership{{Workspace: Northwind, Role: auth.RoleOwner}},
	}
	// Jordan is a member of someone else's workspace, with the least a member may do.
	Jordan = Account{
		ID:          typeid.UserID(uuid.MustParse("019b0000-5eed-7000-8000-000000000003")),
		Name:        "Jordan Lee",
		Kind:        "Member of a workspace",
		Email:       "jordan@harbinger.test",
		Password:    "jordan-seeded-harbinger",
		Memberships: []Membership{{Workspace: Northwind, Role: auth.RoleMember}},
	}
	// Casey is in two workspaces, an admin of one and the owner of the other: switching between them, and what one
	// tenant must never see of the other.
	Casey = Account{
		ID:       typeid.UserID(uuid.MustParse("019b0000-5eed-7000-8000-000000000004")),
		Name:     "Casey Morgan",
		Kind:     "In two workspaces",
		Email:    "casey@harbinger.test",
		Password: "casey-seeded-harbinger",
		Memberships: []Membership{
			{Workspace: Bluebird, Role: auth.RoleOwner},
			{Workspace: Northwind, Role: auth.RoleAdmin},
		},
	}
	// Avery owns Harbinger's own workspace, which publishes Harbinger's apps: building and listing them as their
	// publisher does. Avery owns the demo too (Demo), keeping it for walkthroughs.
	Avery = Account{
		ID:          typeid.UserID(uuid.MustParse("019b0000-5eed-7000-8000-000000000005")),
		Name:        "Avery Brooks",
		Kind:        "Publishes Harbinger's apps",
		Email:       "avery@harbinger.test",
		Password:    "avery-seeded-harbinger",
		Memberships: []Membership{{Workspace: Harbinger, Role: auth.RoleOwner}, {Workspace: Demo, Role: auth.RoleOwner}},
	}
	// Drew owns a developer's workspace, which made an app other workspaces install: what a publisher who isn't
	// Harbinger sees of their app.
	Drew = Account{
		ID:          typeid.UserID(uuid.MustParse("019b0000-5eed-7000-8000-000000000006")),
		Name:        "Drew Patel",
		Kind:        "Publishes an app",
		Email:       "drew@harbinger.test",
		Password:    "drew-seeded-harbinger",
		Memberships: []Membership{{Workspace: Kestrel, Role: auth.RoleOwner}},
	}
)

// Accounts are the seeded accounts, in the order the sign-in menu offers them.
var Accounts = []Account{Riley, Sam, Jordan, Casey, Avery, Drew}

// App is one seeded app, registered by a seeded workspace as its team would register one, with version 1 published.
// Its IDs are fixed (a UUIDv7 of its own each, never reused), so seeding finds it again whatever was done to it. The
// apps service seeds it, its installations and its requests (services/apps), as each service seeds only its own
// tables.
type App struct {
	// ID is the app's, ClientID its OAuth client's, and VersionID its version 1's. ClientIdentifier is the client_id
	// it sends: its client's ID, as the API writes it, as a registered app's is.
	ID               typeid.AppID
	ClientID         typeid.ClientID
	VersionID        typeid.AppVersionID
	ClientIdentifier string
	Slug, Name       string
	Description      string
	// HomepageURL is on .test, where nothing resolves, as every address the seed makes up.
	HomepageURL string
	// Owner is the workspace that owns it, and RegisteredBy the owner or admin there who registered it.
	Owner        Workspace
	RegisteredBy Account
	// Public is whether any workspace may install it, rather than only its owner.
	Public bool
	// RedirectURIs and OAuthScopes let it ask a person for access as them; InstallationScopes let a workspace install
	// it, acting as itself. It asks for one of the two at least.
	RedirectURIs       []string
	OAuthScopes        []Scope
	InstallationScopes []Scope
	// Installations are the workspaces it's installed on, each having accepted version 1 and all it asks.
	Installations []Installation
	// Requests are members' pending requests for it, on workspaces it isn't installed on.
	Requests []Request
	// Listing is its marketplace listing, published as if the operator had approved it, or nil for none.
	Listing *Listing
}

// Listing is a seeded app's published listing: its name and description are the app's.
type Listing struct {
	Summary string
	// Categories are the marketplace's categories' slugs, the primary first.
	Categories []string
}

// Scope is a scope a seeded app asks for, and why.
type Scope struct{ Name, Reason string }

// Installation is a seeded app installed on a seeded workspace by an owner or admin of it.
type Installation struct {
	ID        typeid.InstallationID
	Workspace Workspace
	By        Account
}

// Request is a member's pending request for a seeded app on their workspace.
type Request struct {
	ID        typeid.InstallationRequestID
	Workspace Workspace
	By        Account
}

// The seeded apps: Harbinger's, and one a developer's workspace made for others, installed on one workspace and asked
// for on it, so there's a first-party side and a third-party side to build against
// (docs/engineering/marketplace.md#seeded-data).
var (
	// DailyDigest is Harbinger's: its publisher's own app, which asks people for access as well, so consent has an app
	// to show.
	DailyDigest = App{
		ID:               typeid.AppID(uuid.MustParse("019b0000-5eed-7000-8000-000000000201")),
		ClientID:         typeid.ClientID(uuid.MustParse("019b0000-5eed-7000-8000-000000000202")),
		VersionID:        typeid.AppVersionID(uuid.MustParse("019b0000-5eed-7000-8000-000000000203")),
		ClientIdentifier: "client_01kc000qqde0080000000000g2",
		Slug:             "daily-digest",
		Name:             "Daily Digest",
		Description:      "Sends each member a short summary of what changed in the workspace that day.",
		HomepageURL:      "https://daily-digest.harbinger.test",
		Owner:            Harbinger,
		RegisteredBy:     Avery,
		Public:           true,
		RedirectURIs:     []string{"https://daily-digest.harbinger.test/oauth/callback"},
		OAuthScopes: []Scope{
			{Name: "user:read", Reason: "Addresses your digest to you by name."},
			{Name: "workspaces:read", Reason: "Lets you choose the workspaces your digest covers."},
		},
		InstallationScopes: []Scope{
			{Name: "members:read", Reason: "Sends each member their digest."},
			{Name: "teams:read", Reason: "Groups each digest by team."},
		},
		Requests: []Request{{ID: typeid.InstallationRequestID(uuid.MustParse("019b0000-5eed-7000-8000-000000000205")), Workspace: Northwind,
			By: Jordan}},
		Listing: &Listing{Summary: "A short summary of each day's changes, for every member", Categories: []string{"work"}},
	}
	// FormRelay is Kestrel Labs': an app a workspace made, which other workspaces install.
	FormRelay = App{
		ID:               typeid.AppID(uuid.MustParse("019b0000-5eed-7000-8000-000000000211")),
		ClientID:         typeid.ClientID(uuid.MustParse("019b0000-5eed-7000-8000-000000000212")),
		VersionID:        typeid.AppVersionID(uuid.MustParse("019b0000-5eed-7000-8000-000000000213")),
		ClientIdentifier: "client_01kc000qqde0080000000000gj",
		Slug:             "form-relay",
		Name:             "Form Relay",
		Description:      "Sends what people submit on your site's forms to the members and teams they're for.",
		HomepageURL:      "https://form-relay.kestrel-labs.test",
		Owner:            Kestrel,
		RegisteredBy:     Drew,
		Public:           true,
		InstallationScopes: []Scope{
			{Name: "members:read", Reason: "Finds the member each submission goes to."},
			{Name: "teams:read", Reason: "Sends a submission to a whole team."},
		},
		Installations: []Installation{{ID: typeid.InstallationID(uuid.MustParse("019b0000-5eed-7000-8000-000000000215")),
			Workspace: Northwind, By: Sam}},
		Listing: &Listing{Summary: "Your site's form submissions, sent to the members they're for",
			Categories: []string{"marketing", "integrations"}},
	}
)

// Apps are the seeded apps.
var Apps = []App{DailyDigest, FormRelay}

// Install is one of Harbinger's own apps, by slug, installed on a seeded workspace with what it requires, as one of the
// workspace's seeded owners adding it would install it.
type Install struct {
	Workspace Workspace
	Slug      string
}

// Installs are Harbinger's own apps the seeded workspaces have beyond the foundation apps every workspace has:
// Northwind has Pipeline, so selling is tried there; Harbinger's own has Pipeline, whose deals it holds; and the demo
// has Pipeline, whose deals it holds, Field service, so its jobs and dispatch board show, and Quotes, whose quotes it
// holds.
var Installs = []Install{{Workspace: Northwind, Slug: "pipeline"}, {Workspace: Harbinger, Slug: "pipeline"},
	{Workspace: Demo, Slug: "pipeline"}, {Workspace: Demo, Slug: "field-service"}, {Workspace: Demo, Slug: "quotes"}}

// Featured are the apps, by slug, the marketplace's home features in a seeded install, as its operator would choose
// them (harbinger listings feature): some of Harbinger's own, and a developer's app beside them.
var Featured = []string{"pipeline", "support-desk", "projects", "form-relay"}

// Mode is how seeding treats what already exists.
type Mode string

const (
	// Reset puts every seeded account back as written: its name, address and password, its memberships, and no
	// sessions, so everyone signed in as one is signed out. The default.
	Reset Mode = "reset"
	// Missing makes only what doesn't exist yet and leaves everything that does as it is, so nobody is signed out:
	// what staging runs after every deploy.
	Missing Mode = "missing"
)

// Seeder is a service that seeds its own tables with the seeded accounts' share of them.
type Seeder interface {
	// Seed makes accounts' rows in the service's tables as mode says. It's idempotent, and safe beside another run and
	// beside the API serving.
	Seed(ctx context.Context, mode Mode, accounts []Account) error
}

// Allowed says whether env may have the seeded accounts: local, test and staging. Never production, nor an
// environment it doesn't know.
func Allowed(env config.Env) bool {
	switch env {
	case config.EnvLocal, config.EnvTest, config.EnvStaging:
		return true
	default: // production, and any environment it doesn't know
		return false
	}
}

// Run seeds accounts with each seeder in turn, in env, refusing an environment that may not have them.
func Run(ctx context.Context, env config.Env, mode Mode, accounts []Account, seeders ...Seeder) error {
	if !Allowed(env) {
		return fmt.Errorf("seeding is never done in %q: only local, test and staging have seeded accounts", env)
	}
	if mode != Reset && mode != Missing {
		return fmt.Errorf("seeding's mode %q is neither %s nor %s", mode, Reset, Missing)
	}
	for _, s := range seeders {
		if err := s.Seed(ctx, mode, accounts); err != nil {
			return err
		}
	}
	return nil
}

// Holds says what an account holds, for the sign-in menu: the workspaces it's in and its role in each, or none.
func Holds(a Account) string {
	if len(a.Memberships) == 0 {
		return "No workspace"
	}
	var s strings.Builder
	for i, m := range a.Memberships {
		if i > 0 {
			s.WriteString("; ")
		}
		s.WriteString(roleName(m.Role) + " of " + m.Workspace.Name)
	}
	return s.String()
}

func roleName(r auth.Role) string {
	switch r {
	case auth.RoleOwner:
		return "Owner"
	case auth.RoleAdmin:
		return "Admin"
	default:
		return "Member"
	}
}
