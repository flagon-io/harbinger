package seed

import (
	"crypto/sha256"
	"fmt"
	"net/mail"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// OwnersSetting names the real people who own Harbinger's seeded workspace and the demo: their addresses,
// comma-separated, each bare or with their name (ada@example.com,Grace Hopper <grace@example.com>). Unset, nobody but
// the seeded accounts. It's read only where seeding is allowed (Allowed): set anywhere else, it stops the process
// (LoadOwners).
const OwnersSetting = "SEED_WORKSPACE_OWNERS"

// OwnerPasswordSetting is the password the seed gives OwnersSetting's people, a secret: set, the seed makes their
// accounts itself (OwnerAccounts), so an environment reset from nothing has them again, each able to sign in at once
// with it. Unset, their accounts are their own, made by signing up (Owners). Set where nothing is seeded, it stops the
// process, as OwnersSetting does.
const OwnerPasswordSetting = "SEED_WORKSPACE_OWNER_PASSWORD"

// Owners are real people made owners of a seeded workspace, by their addresses: people working on Harbinger who
// sign in to staging as themselves. Without OwnerPasswordSetting, their accounts are their own, made by signing up:
// seeding never makes one, never sets its password, name, sessions or second factors, never takes it out of any workspace and never deletes it, in
// either mode. It only makes sure each is an owner of Workspace, which a reset keeps them; an address no account has
// proven yet gets one pending invitation to be its owner, from InvitedBy, an owner the seed makes there, and once
// they've signed up the next seeding makes them its owner.
type Owners struct {
	Workspace Workspace
	InvitedBy Account
	// Emails are their addresses, each once, as OwnersSetting gave them.
	Emails []string
}

// HarbingerOwners are Harbinger's own workspace's real owners, invited by Avery, its seeded owner.
func HarbingerOwners(emails []string) Owners {
	return Owners{Workspace: Harbinger, InvitedBy: Avery, Emails: emails}
}

// Person is one of OwnersSetting's people: their address, and their name when the entry gives one.
type Person struct{ Name, Email string }

// LoadOwners reads OwnersSetting in env: the addresses it lists, none when it's unset. Set where nothing is seeded
// (production) is an error, as is an entry that isn't one address (bare, or with a name), one listed twice, or a
// seeded account's; an error names the entry's position, never what it says, since an address is personal data.
func LoadOwners(getenv func(string) string, env config.Env) ([]string, error) {
	people, err := loadPeople(getenv, env)
	var emails []string
	for _, p := range people {
		emails = append(emails, p.Email)
	}
	return emails, err
}

// OwnerAccounts reads OwnersSetting and OwnerPasswordSetting in env: with a password, OwnersSetting's people as
// seeded accounts, each owning Harbinger's workspace and the demo, with that password and their address verified;
// without one, none, their accounts left their own (Owners). An entry's name is its person's, or its address's local
// part when it gives none. Each one's ID is made from their address, so seeding finds them again; a reset puts them
// back as written, as it does every seeded account. Either setting set where nothing is seeded is an error, and so
// is a password without anyone to give it to.
func OwnerAccounts(getenv func(string) string, env config.Env) ([]Account, error) {
	password := getenv(OwnerPasswordSetting)
	if password != "" && !Allowed(env) {
		return nil, fmt.Errorf("%s is set in %s, which is never seeded: unset it", OwnerPasswordSetting, env)
	}
	people, err := loadPeople(getenv, env)
	if err != nil || password == "" {
		return nil, err
	}
	if len(people) == 0 {
		return nil, fmt.Errorf("%s is set but %s names nobody: set both, or neither", OwnerPasswordSetting,
			OwnersSetting)
	}
	accounts := make([]Account, 0, len(people))
	for _, p := range people {
		name := p.Name
		if name == "" {
			name, _, _ = strings.Cut(p.Email, "@")
		}
		accounts = append(accounts, Account{ID: ownerID(p.Email), Name: name, Kind: "Real person", Email: p.Email,
			Password: password, Memberships: []Membership{{Workspace: Harbinger, Role: auth.RoleOwner},
				{Workspace: Demo, Role: auth.RoleOwner}}})
	}
	return accounts, nil
}

// ownerID is a real owner's seeded ID, from their address, whatever its case: 019b0000-5eed-7000-80ff- and the first
// six bytes of its SHA-256, a group no other seeded ID is in.
func ownerID(email string) typeid.UserID {
	sum := sha256.Sum256([]byte(strings.ToLower(email)))
	return typeid.UserID(uuid.MustParse(fmt.Sprintf("019b0000-5eed-7000-80ff-%x", sum[:6])))
}

func loadPeople(getenv func(string) string, env config.Env) ([]Person, error) {
	raw := getenv(OwnersSetting)
	if raw == "" {
		return nil, nil
	}
	if !Allowed(env) {
		return nil, fmt.Errorf("%s is set in %s, which is never seeded: unset it", OwnersSetting, env)
	}
	seeded := map[string]bool{}
	for _, a := range Everyone() {
		seeded[strings.ToLower(a.Email)] = true
	}
	seen := map[string]bool{}
	var people []Person
	for i, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		addr, err := mail.ParseAddress(entry)
		switch {
		case entry == "":
			return nil, fmt.Errorf("%s's entry %d is empty: it takes addresses, comma-separated", OwnersSetting, i+1)
		case err != nil || len(addr.Address) > 254 || (addr.Name == "" && addr.Address != entry):
			return nil, fmt.Errorf("%s's entry %d is not an email address: it takes addresses, bare or with a "+
				"name, comma-separated", OwnersSetting, i+1)
		case seen[strings.ToLower(addr.Address)]:
			return nil, fmt.Errorf("%s's entry %d repeats an earlier one", OwnersSetting, i+1)
		case seeded[strings.ToLower(addr.Address)]:
			return nil, fmt.Errorf("%s's entry %d is a seeded account's: it names real people", OwnersSetting, i+1)
		}
		seen[strings.ToLower(addr.Address)] = true
		people = append(people, Person{Name: addr.Name, Email: addr.Address})
	}
	return people, nil
}
