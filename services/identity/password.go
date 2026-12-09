package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id's parameters: OWASP's minimum for it (19 MiB, two passes, one lane). They're written into every hash, so
// raising them later leaves the hashes already kept working.
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16
)

// The rule for a password: at least 15 characters, any of them; or at least 8 with a number and a lowercase letter
// among them; at most 1024 either way; and never one known from a breach (breached.go). Following NIST (SP 800-63B-4),
// length is what makes a password hard to guess, so 15 or more needs nothing else. A shorter one needs a little
// variety, so the most obvious short ones aren't taken, but no more than that: the breach check and the limits on
// tries do most of the work. The upper bound is generous, well past the 64 NIST asks verifiers to accept, and only
// keeps one request from asking for an unbounded hash.
//
// Characters are Unicode code points, never bytes: "Å" is one, and spaces count. A number is any Unicode digit
// (unicode.IsDigit), a lowercase letter any Unicode lowercase letter (unicode.IsLower).
const (
	PasswordMinLength      = 15   // a password this long needs nothing else
	PasswordShortMinLength = 8    // one this long needs a number and a lowercase letter
	PasswordMaxLength      = 1024 // the most of any password
)

// passwordRuleProblem is the problem with a password that breaks the rule on what it's made of, in one sentence once
// the API's errors finish it ("The password <problem>."). The app says the same under the field
// (web/app/lib/password.ts).
var passwordRuleProblem = fmt.Sprintf("must be at least %d characters, or %d with a number and a lowercase letter",
	PasswordMinLength, PasswordShortMinLength)

// passwordProblem says what's wrong with a password by the rule, as the API's errors put it ("The password
// <problem>."), or "" when it keeps to it. It's the one place the rule is held, for signing up, changing a password,
// setting a first one and seeding alike. Whether it's known from a breach is the service's to check.
func passwordProblem(password string) string {
	n := utf8.RuneCountInString(password) // code points, not bytes
	switch {
	case n > PasswordMaxLength:
		return fmt.Sprintf("must be at most %d characters", PasswordMaxLength)
	case n >= PasswordMinLength:
		return ""
	case n >= PasswordShortMinLength && strings.ContainsFunc(password, unicode.IsDigit) &&
		strings.ContainsFunc(password, unicode.IsLower):
		return ""
	}
	return passwordRuleProblem
}

// breachedProblem is the problem with a password known from a breach.
const breachedProblem = "has appeared in a data breach. Choose another"

// hashPassword is the password's Argon2id hash as a PHC string, with a fresh salt.
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

var errBadHash = errors.New("not an argon2id hash")

// maxKeyLen bounds the key a hash may carry, far past the argonKeyLen this makes: anything longer is no hash of ours.
const maxKeyLen = 1024

// passwordMatches says whether password is the one encoded, by the parameters the hash itself carries.
func passwordMatches(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, errBadHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errBadHash
	}
	keyLen := len(want)
	if keyLen > maxKeyLen {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(keyLen))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// decoyHash is checked when there's no password to check, so an address without one takes as long to refuse as a
// wrong password does, and the time says nothing about who has an account.
var decoyHash = func() string {
	h, err := hashPassword("a decoy nobody types")
	if err != nil {
		panic(err)
	}
	return h
}()
