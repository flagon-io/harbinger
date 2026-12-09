package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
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

// The rule for a password, NIST's (SP 800-63B-4) for a password that's the only factor: at least 15 characters, any of
// them, spaces included, and no rules about which kinds; never one known from a breach (breached.go). The upper bound
// is generous, well past the 64 NIST asks verifiers to accept, and only keeps one request from asking for an unbounded
// hash. Characters are Unicode code points.
const (
	PasswordMinLength = 15
	PasswordMaxLength = 1024
)

// passwordProblem says what's wrong with a password's length, as the API's errors put it ("The password
// <problem>."), or "" when it's long enough. Whether it's known from a breach is the service's to check.
func passwordProblem(password string) string {
	switch n := utf8.RuneCountInString(password); {
	case n > PasswordMaxLength:
		return fmt.Sprintf("must be at most %d characters", PasswordMaxLength)
	case n < PasswordMinLength:
		return fmt.Sprintf("must be at least %d characters", PasswordMinLength)
	}
	return ""
}

// breachedProblem is the problem with a password known from a breach.
const breachedProblem = "has appeared in a data breach, so it's among the first anyone would try: choose another"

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
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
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
