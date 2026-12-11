package seed_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/seed"
)

func owners(value string) func(string) string {
	return func(k string) string {
		if k == seed.OwnersSetting {
			return value
		}
		return ""
	}
}

// The real owners are addresses, bare or with a name, comma-separated, each once and none a seeded account's: unset
// is none.
func TestLoadOwners(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{"", nil},
		{"ada@example.com", []string{"ada@example.com"}},
		{" ada@example.com , Grace@example.com", []string{"ada@example.com", "Grace@example.com"}},
		{"Ada Lovelace <ada@example.com>,grace@example.com", []string{"ada@example.com", "grace@example.com"}},
	} {
		for _, env := range []config.Env{config.EnvLocal, config.EnvTest, config.EnvStaging} {
			got, err := seed.LoadOwners(owners(tc.value), env)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("%q in %s: %v %v, want %v", tc.value, env, got, err, tc.want)
			}
		}
	}
}

// An entry that isn't one address, repeats one, or is a seeded account's stops seeding, the error naming its
// position and never what it says: an address is personal data.
func TestLoadOwnersRefusesAnEntryByPosition(t *testing.T) {
	t.Parallel()
	for value, position := range map[string]string{
		"ada@example.com,not-an-address":                    "entry 2 ",
		"ada@example.com,,grace@example.com":                "entry 2 ",
		"ada@example.com,":                                  "entry 2 ",
		"Ada Lovelace <ada@example.com>,ada@example.com":    "entry 2 ",
		"grace@example.com,ada@example.com,ADA@example.com": "entry 3 ",
		"ada@example.com," + seed.Avery.Email:               "entry 2 ",
		"ada@example.com grace@example.com":                 "entry 1 ",
	} {
		_, err := seed.LoadOwners(owners(value), config.EnvStaging)
		if err == nil || !strings.Contains(err.Error(), seed.OwnersSetting+"'s "+position) {
			t.Errorf("%q: %v, want %s named", value, err, position)
			continue
		}
		for entry := range strings.SplitSeq(value, ",") {
			if e := strings.TrimSpace(entry); e != "" && strings.Contains(err.Error(), e) {
				t.Errorf("%q: %v, which says what an entry is", value, err)
			}
		}
	}
}

// Set where nothing is seeded, it's refused, whatever it says, and the error never says it.
func TestLoadOwnersRefusesProduction(t *testing.T) {
	t.Parallel()
	for _, env := range []config.Env{config.EnvProduction, "", "prod"} {
		_, err := seed.LoadOwners(owners("ada@example.com"), env)
		if err == nil || !strings.Contains(err.Error(), seed.OwnersSetting) || strings.Contains(err.Error(), "ada@") {
			t.Errorf("in %q: %v, want refused, the setting named and its value not", env, err)
		}
	}
	if got, err := seed.LoadOwners(owners(""), config.EnvProduction); err != nil || got != nil {
		t.Errorf("unset in production: %v %v, want nothing", got, err)
	}
}

func ownersWith(owners, password string) func(string) string {
	return func(k string) string {
		switch k {
		case seed.OwnersSetting:
			return owners
		case seed.OwnerPasswordSetting:
			return password
		}
		return ""
	}
}

// With a password, the real owners are seeded accounts: their name or their address's local part, the password, and
// owners of Harbinger's workspace and the demo, each one's ID the same whatever their address's case, and never
// another seeded account's. Without one, there are none, their accounts their own.
func TestOwnerAccounts(t *testing.T) {
	t.Parallel()
	got, err := seed.OwnerAccounts(ownersWith("Ada Lovelace <ada@example.com>,grace@example.com",
		"owners-seeded-password"), config.EnvStaging)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v, want two accounts", got, err)
	}
	if got[0].Name != "Ada Lovelace" || got[1].Name != "grace" || got[0].Email != "ada@example.com" {
		t.Errorf("names %q %q, address %q", got[0].Name, got[1].Name, got[0].Email)
	}
	ids := map[string]bool{}
	for _, a := range seed.Everyone() {
		ids[a.ID.String()] = true
	}
	for _, a := range got {
		if a.Password != "owners-seeded-password" || a.Sample || ids[a.ID.String()] {
			t.Errorf("%s: password set %v, sample %v, ID another's %v", a.Email, a.Password != "", a.Sample,
				ids[a.ID.String()])
		}
		if !slices.Equal(a.Memberships, []seed.Membership{{Workspace: seed.Harbinger, Role: auth.RoleOwner},
			{Workspace: seed.Demo, Role: auth.RoleOwner}}) {
			t.Errorf("%s: %v, want an owner of Harbinger and the demo", a.Email, a.Memberships)
		}
	}
	upper, err := seed.OwnerAccounts(ownersWith("ADA@example.com", "owners-seeded-password"), config.EnvStaging)
	if err != nil || upper[0].ID != got[0].ID {
		t.Errorf("by another case: %v %v, want the same ID", upper, err)
	}
	if none, err := seed.OwnerAccounts(ownersWith("ada@example.com", ""), config.EnvStaging); err != nil || none != nil {
		t.Errorf("without a password: %v %v, want none", none, err)
	}
}

// A password with nobody to give it to, or set where nothing is seeded, is refused, and the error never says it.
func TestOwnerAccountsRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		owners string
		env    config.Env
	}{{"", config.EnvStaging}, {"", config.EnvProduction}, {"ada@example.com", config.EnvProduction}} {
		_, err := seed.OwnerAccounts(ownersWith(tc.owners, "owners-seeded-password"), tc.env)
		if err == nil || strings.Contains(err.Error(), "owners-seeded-password") {
			t.Errorf("%q in %s: %v, want refused without the password said", tc.owners, tc.env, err)
		}
	}
}
