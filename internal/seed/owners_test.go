package seed_test

import (
	"slices"
	"strings"
	"testing"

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

// The real owners are bare addresses, comma-separated, each once and none a seeded account's: unset is none.
func TestLoadOwners(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{"", nil},
		{"ada@example.com", []string{"ada@example.com"}},
		{" ada@example.com , Grace@example.com", []string{"ada@example.com", "Grace@example.com"}},
	} {
		for _, env := range []config.Env{config.EnvLocal, config.EnvTest, config.EnvStaging} {
			got, err := seed.LoadOwners(owners(tc.value), env)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("%q in %s: %v %v, want %v", tc.value, env, got, err, tc.want)
			}
		}
	}
}

// An entry that isn't one bare address, repeats one, or is a seeded account's stops seeding, the error naming its
// position and never what it says: an address is personal data.
func TestLoadOwnersRefusesAnEntryByPosition(t *testing.T) {
	t.Parallel()
	for value, position := range map[string]string{
		"ada@example.com,not-an-address":                    "entry 2 ",
		"ada@example.com,,grace@example.com":                "entry 2 ",
		"ada@example.com,":                                  "entry 2 ",
		"Ada Lovelace <ada@example.com>":                    "entry 1 ",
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
