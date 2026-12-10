// Package seed defines the seeded accounts: people every environment except production can have, for trying things
// as someone in a given situation (brand new, a workspace's owner, one of its members, someone in two). `harbinger
// seed` makes them (make seed locally; staging after every deploy and from its Seed staging workflow), and www's
// sign-in page offers them from a menu in the email field, from a generated copy of this list
// (web/app/lib/seeded-accounts.json, go generate).
//
// Their passwords are published, here and on that menu. Staging is publicly reachable, with no gate in front of it,
// so anyone who reads this file or opens staging's sign-in page can sign in to staging as any of these people. That's
// deliberate: staging holds only test data, never a real person's. Nothing real belongs in an environment that has
// them, and production never has them: `harbinger seed` refuses to run there (Allowed).
//
// Each service seeds only its own tables, through a Seeder: identity makes the people, their passwords and their
// verified addresses; tenants makes the workspaces, their verified domains and the memberships. cmd/harbinger hands them this list, since
// services never import each other, and the platform here never imports a service.
package seed

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/entitlements"
)

// Account is one seeded person.
type Account struct {
	// ID is the user's, fixed (a UUIDv7 of its own, never reused), so seeding finds them again whatever was done to
	// them.
	ID uuid.UUID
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
}

// Workspace is one seeded workspace, its ID and slug fixed.
type Workspace struct {
	ID   uuid.UUID
	Name string
	Slug string
	// VerifiedDomain is a domain it has verified, or none. It's seeded verified, with no DNS asked, so it's on .test,
	// where no record could ever be found: what a verified domain unlocks is tried without owning one.
	VerifiedDomain string
	// Complimentary is the operator's grant it has (billing's override), or none: what an install's operators give a
	// workspace they don't bill, as Flagon gives Harbinger's own.
	Complimentary entitlements.Grant
}

// Membership is a seeded person's place in a seeded workspace.
type Membership struct {
	Workspace Workspace
	Role      auth.Role
}

// The seeded workspaces: two a business might run, so whatever is tried as their people is tried across tenants, and
// Harbinger's own, which publishes Harbinger's apps (docs/engineering/marketplace.md). It's a workspace like any
// other: nothing asks for its slug, and what sets it apart is what it holds, a verified domain and an operator's
// grant, so it isn't billed.
var (
	Northwind = Workspace{ID: uuid.MustParse("019b0000-5eed-7000-8000-000000000101"), Name: "Northwind Supply",
		Slug: "northwind-supply"}
	Bluebird = Workspace{ID: uuid.MustParse("019b0000-5eed-7000-8000-000000000102"), Name: "Bluebird Services",
		Slug: "bluebird-services"}
	Harbinger = Workspace{ID: uuid.MustParse("019b0000-5eed-7000-8000-000000000103"), Name: "Harbinger",
		Slug: "harbinger", VerifiedDomain: "harbinger.test", Complimentary: entitlements.GrantUnlimited}
)

// Accounts are the seeded accounts, one for each situation worth signing in as while building. Add one when a
// situation needs it; never change an ID, which would leave the old account behind.
var Accounts = []Account{
	// Brand new: signed up, and nothing else, so every empty state and every first step is tried as them. Resetting
	// takes them out of any workspace they made since; the workspace itself stays, with nobody in it.
	{
		ID:       uuid.MustParse("019b0000-5eed-7000-8000-000000000001"),
		Name:     "Riley Chen",
		Kind:     "New to Harbinger",
		Email:    "riley@harbinger.test",
		Password: "riley-seeded-harbinger",
	},
	// A workspace's owner, who can do everything there is to do in it.
	{
		ID:          uuid.MustParse("019b0000-5eed-7000-8000-000000000002"),
		Name:        "Sam Rivera",
		Kind:        "Workspace owner",
		Email:       "sam@harbinger.test",
		Password:    "sam-seeded-harbinger",
		Memberships: []Membership{{Workspace: Northwind, Role: auth.RoleOwner}},
	},
	// A member of someone else's workspace, with the least a member may do.
	{
		ID:          uuid.MustParse("019b0000-5eed-7000-8000-000000000003"),
		Name:        "Jordan Lee",
		Kind:        "Member of a workspace",
		Email:       "jordan@harbinger.test",
		Password:    "jordan-seeded-harbinger",
		Memberships: []Membership{{Workspace: Northwind, Role: auth.RoleMember}},
	},
	// In two workspaces, an admin of one and the owner of the other: switching between them, and what one tenant
	// must never see of the other.
	{
		ID:       uuid.MustParse("019b0000-5eed-7000-8000-000000000004"),
		Name:     "Casey Morgan",
		Kind:     "In two workspaces",
		Email:    "casey@harbinger.test",
		Password: "casey-seeded-harbinger",
		Memberships: []Membership{
			{Workspace: Bluebird, Role: auth.RoleOwner},
			{Workspace: Northwind, Role: auth.RoleAdmin},
		},
	},
	// The owner of Harbinger's own workspace, which publishes Harbinger's apps: building and listing them as their
	// publisher does.
	{
		ID:          uuid.MustParse("019b0000-5eed-7000-8000-000000000005"),
		Name:        "Avery Brooks",
		Kind:        "Publishes Harbinger's apps",
		Email:       "avery@harbinger.test",
		Password:    "avery-seeded-harbinger",
		Memberships: []Membership{{Workspace: Harbinger, Role: auth.RoleOwner}},
	},
}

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
