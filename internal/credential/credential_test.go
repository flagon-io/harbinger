package credential

import (
	"strings"
	"testing"
)

// A new secret has its prefix, its length and only base62 after the prefix, and its checksum matches; no two are alike.
func TestNew(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 1000 {
		s, err := New(TokenPrefix)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(s, TokenPrefix) || len(s) != len(TokenPrefix)+Length+ChecksumLength {
			t.Fatalf("%d characters, want %s and %d", len(s), TokenPrefix, Length+ChecksumLength)
		}
		if !Valid(TokenPrefix, s) {
			t.Fatal("a new secret isn't valid")
		}
		if seen[s] {
			t.Fatal("the same secret twice")
		}
		seen[s] = true
		if Hint(s) != s[len(s)-HintLength:] {
			t.Fatal("the hint isn't the last characters")
		}
	}
}

// Every character of the alphabet turns up, about as often as any other: rejection sampling favors none.
func TestNewIsUniform(t *testing.T) {
	t.Parallel()
	counts := map[byte]int{}
	const n = 4000
	for range n {
		s, err := New("")
		if err != nil {
			t.Fatal(err)
		}
		for i := range Length {
			counts[s[i]]++
		}
	}
	if len(counts) != len(alphabet) {
		t.Fatalf("%d characters turned up, want %d", len(counts), len(alphabet))
	}
	want := n * Length / len(alphabet) // about 1935 each
	for c, got := range counts {
		if got < want*8/10 || got > want*12/10 {
			t.Errorf("%q turned up %d times, want about %d", c, got, want)
		}
	}
}

// A secret mistyped, cut short, with another prefix or a character outside the alphabet is refused, whatever it is.
func TestValid(t *testing.T) {
	t.Parallel()
	s, err := New(TokenPrefix)
	if err != nil {
		t.Fatal(err)
	}
	body := s[len(TokenPrefix):]
	swap := func(i int) string {
		b := []byte(s)
		if b[i] == 'a' {
			b[i] = 'b'
		} else {
			b[i] = 'a'
		}
		return string(b)
	}
	for _, tc := range []struct{ name, secret string }{
		{"empty", ""},
		{"the prefix alone", TokenPrefix},
		{"another prefix", "hbs_" + body},
		{"no prefix", body},
		{"cut short", s[:len(s)-1]},
		{"one too many", s + "0"},
		{"a random character changed", swap(len(TokenPrefix))},
		{"a checksum character changed", swap(len(s) - 1)},
		{"outside the alphabet", s[:len(s)-1] + "_"},
		{"padded", " " + s},
	} {
		if Valid(TokenPrefix, tc.secret) {
			t.Errorf("%s: valid, want refused", tc.name)
		}
	}
	if !Valid(TokenPrefix, s) {
		t.Error("the secret itself: refused")
	}
}

// The checksum is CRC32 in six base62 characters, padded: CRC32 0 is six zeros.
func TestChecksum(t *testing.T) {
	t.Parallel()
	if got := checksum(""); got != "000000" {
		t.Errorf("checksum of nothing: %q, want 000000 (CRC32 0)", got)
	}
	if got := checksum("123456789"); got != "3jZRME" { // CRC32 0xCBF43926, the standard check value
		t.Errorf("checksum of the check string: %q", got)
	}
}

// Every checksummed kind has a prefix of its own, hb and a letter, and a secret made with one is valid with it alone.
func TestPrefixes(t *testing.T) {
	t.Parallel()
	prefixes := []string{TokenPrefix, AccessTokenPrefix, WorkspaceTokenPrefix, InstallationTokenPrefix,
		RefreshTokenPrefix, CodePrefix}
	for _, p := range prefixes {
		if len(p) != 4 || !strings.HasPrefix(p, "hb") || p[3] != '_' {
			t.Errorf("%q isn't hb, a letter and _", p)
		}
		s, err := New(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, other := range prefixes {
			if Valid(other, s) != (other == p) {
				t.Errorf("a secret made with %s, checked with %s: %v", p, other, Valid(other, s))
			}
		}
	}
	if Bearers[TokenPrefix] != PersonalAccessToken || Bearers[AccessTokenPrefix] != OAuthAccessToken ||
		Bearers[WorkspaceTokenPrefix] != WorkspaceAccessToken || Bearers[InstallationTokenPrefix] != InstallationToken ||
		len(Bearers) != 4 {
		t.Errorf("bearers: %v, want hbp_, hba_, hbw_ and hbi_ alone: refresh tokens and codes are never bearers",
			Bearers)
	}
}
