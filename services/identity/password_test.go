package identity

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// The rule, alone: 15 characters of any kind, or 8 with a number and a lowercase letter, at most 1024, all counted in
// code points. "Number" and "lowercase" are Unicode's, not only ASCII's.
func TestPasswordRule(t *testing.T) {
	t.Parallel()
	for password, ok := range map[string]bool{
		"plumkettleorbit":         true,  // 15 plain letters
		"PLUM KETTLE ORB":         true,  // 15, spaces counted, no lowercase or number needed
		"kettle42":                true,  // 8, a number and a lowercase letter
		"KETTLE4é":                true,  // a lowercase letter beyond ASCII
		"kettle٤٢":                true,  // numbers beyond ASCII (Arabic-Indic)
		"kettleab":                false, // 8 without a number
		"KETTLE42":                false, // 8 without a lowercase letter
		"plumkettleorbi":          false, // 14 plain letters
		"kettl42":                 false, // 7 with both
		"ÅÅÅÅÅÅÅÅÅÅÅÅÅÅ":          false, // 14 characters, though 28 bytes
		"ÅÅÅÅÅÅÅÅÅÅÅÅÅÅÅ":         true,  // 15 characters
		"éé1éé":                   false, // 5 characters, though 9 bytes
		strings.Repeat("x", 1024): true,
		strings.Repeat("x", 1025): false,
	} {
		if got := passwordProblem(password) == ""; got != ok {
			t.Errorf("%.20q: kept to the rule %v, want %v (%q)", password, got, ok, passwordProblem(password))
		}
	}
	want := "must be at least 15 characters, or 8 with a number and a lowercase letter"
	if got := passwordProblem("kettleab"); got != want {
		t.Errorf("the problem: %q, want %q", got, want)
	}
}

// A hash carries its own salt and parameters: two hashes of one password differ, and each checks only that password.
func TestPasswordHash(t *testing.T) {
	t.Parallel()
	a, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := hashPassword("correct horse battery staple")
	if a == b {
		t.Error("two hashes of one password are the same: no salt")
	}
	if ok, err := passwordMatches(a, "correct horse battery staple"); !ok || err != nil {
		t.Errorf("the password: %v %v", ok, err)
	}
	if ok, _ := passwordMatches(a, "Correct horse battery staple"); ok {
		t.Error("another password matched")
	}
	if _, err := passwordMatches("$2a$10$notargon", "x"); err == nil {
		t.Error("a hash of another kind: want an error")
	}
	parts := strings.Split(a, "$")
	parts[5] = base64.RawStdEncoding.EncodeToString(make([]byte, maxKeyLen+1))
	if _, err := passwordMatches(strings.Join(parts, "$"), "x"); !errors.Is(err, errBadHash) {
		t.Errorf("a key longer than any hash of ours: %v, want errBadHash", err)
	}
}
