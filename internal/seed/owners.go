package seed

import (
	"fmt"
	"net/mail"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
)

// OwnersSetting names the real people who own Harbinger's seeded workspace: their addresses, comma-separated
// (ada@example.com,grace@example.com). Unset, nobody but the seeded accounts. It's read only where seeding is allowed
// (Allowed): set anywhere else, it stops the process (LoadOwners).
const OwnersSetting = "SEED_WORKSPACE_OWNERS"

// Owners are real people made owners of a seeded workspace, by their addresses: people working on Harbinger who
// sign in to staging as themselves. Their accounts are their own, made by signing up: seeding never makes one, never
// sets its password, name, sessions or second factors, never takes it out of any workspace and never deletes it, in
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

// LoadOwners reads OwnersSetting in env: the addresses it lists, none when it's unset. Set where nothing is seeded
// (production) is an error, as is an entry that isn't one bare address, one listed twice, or a seeded account's;
// an error names the entry's position, never what it says, since an address is personal data.
func LoadOwners(getenv func(string) string, env config.Env) ([]string, error) {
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
	var emails []string
	for i, entry := range strings.Split(raw, ",") {
		email := strings.TrimSpace(entry)
		addr, err := mail.ParseAddress(email)
		switch {
		case email == "":
			return nil, fmt.Errorf("%s's entry %d is empty: it takes addresses, comma-separated", OwnersSetting, i+1)
		case err != nil || addr.Address != email || addr.Name != "" || len(email) > 254:
			return nil, fmt.Errorf("%s's entry %d is not an email address: it takes bare addresses, comma-separated",
				OwnersSetting, i+1)
		case seen[strings.ToLower(email)]:
			return nil, fmt.Errorf("%s's entry %d repeats an earlier one", OwnersSetting, i+1)
		case seeded[strings.ToLower(email)]:
			return nil, fmt.Errorf("%s's entry %d is a seeded account's: it names real people", OwnersSetting, i+1)
		}
		seen[strings.ToLower(email)] = true
		emails = append(emails, email)
	}
	return emails, nil
}
