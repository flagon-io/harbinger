// Package secretbox seals the secrets the platform must read back (an identity provider's client secret, which is
// sent to the provider, so can't be hashed as tokens are) before they're stored, and opens them again: AES-256-GCM
// under the install's key (ENCRYPTION_KEY), with what the secret belongs to (its row's IDs) as associated data, so a
// sealed value moved to another row doesn't open.
//
// The setting holds one key or several, each named: the first seals, and every one opens, so a key is rotated by
// putting a new one first, re-sealing what the old one sealed, and then removing the old one. A sealed value names
// the key that sealed it.
//
// Never print a key, a secret, or a sealed value's plaintext; this package has nothing that would.
package secretbox

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
)

// Setting is the environment variable holding the keys.
const Setting = "ENCRYPTION_KEY"

// localKeys is ENCRYPTION_KEY with APP_ENV=local alone, where it's unset: a fixed key anyone can read here, so
// nothing sealed with it is a secret, which locally nothing is. Never used anywhere else.
const localKeys = "local:aGFyYmluZ2VyLWxvY2FsLWtleS1ub3QtYS1zZWNyZXQ="

// version is the sealed format's first byte: version, key ID's length, key ID, nonce, ciphertext and tag.
const version = 1

var keyID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// ErrOpen is a sealed value that doesn't open: tampered with, sealed for another row, under a key no longer held, or
// not a sealed value at all. It says no more, on purpose.
var ErrOpen = errors.New("secretbox: the value doesn't open")

// Keys seals with its current key and opens with any of them.
type Keys struct {
	current string
	aeads   map[string]cipher.AEAD
}

// Parse reads keys as ENCRYPTION_KEY holds them: comma-separated, each a name (lowercase letters, digits and hyphens,
// up to 32) and its 32 random bytes in base64, as name:base64, the first sealing. Its errors never hold a key.
func Parse(setting string) (*Keys, error) {
	k := &Keys{aeads: map[string]cipher.AEAD{}}
	for i, part := range strings.Split(setting, ",") {
		id, encoded, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok || !keyID.MatchString(id) {
			return nil, fmt.Errorf("%s's key %d isn't name:base64, its name lowercase letters, digits and hyphens", Setting,
				i+1)
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("%s's key %q isn't 32 bytes in base64: make one with openssl rand -base64 32",
				Setting, id)
		}
		if _, dup := k.aeads[id]; dup {
			return nil, fmt.Errorf("%s names the key %q twice", Setting, id)
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		k.aeads[id] = aead
		if i == 0 {
			k.current = id
		}
	}
	return k, nil
}

// FromEnv reads ENCRYPTION_KEY. It fails closed: required everywhere but APP_ENV=local, where a fixed key stands in.
func FromEnv(getenv func(string) string, env config.Env) (*Keys, error) {
	setting, err := config.LocalDefault(getenv, env, Setting, localKeys)
	if err != nil {
		return nil, err
	}
	_, localKey, _ := strings.Cut(localKeys, ":")
	if env != config.EnvLocal && strings.Contains(setting, localKey) {
		return nil, fmt.Errorf("%s holds the local development key, which only APP_ENV=local takes: make one with "+
			"openssl rand -base64 32", Setting)
	}
	return Parse(setting)
}

// Ephemeral is a key of its own, made now and held nowhere else: for what runs the platform without an environment
// (the tests, the OpenAPI document), where nothing sealed outlives the process.
func Ephemeral() *Keys {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // crypto/rand never fails: it crashes the program instead
	k, err := Parse("ephemeral:" + base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		panic(err) // a fresh 32-byte key under a valid name: it parses
	}
	return k
}

// Current is the name of the key that seals.
func (k *Keys) Current() string { return k.current }

// Seal encrypts plaintext under the current key, bound to context: what the secret belongs to (its row's IDs), which
// opening it must give again.
func (k *Keys) Seal(plaintext []byte, context ...[]byte) []byte {
	aead := k.aeads[k.current]
	nonce := make([]byte, aead.NonceSize())
	// crypto/rand never fails: it crashes the program instead.
	_, _ = rand.Read(nonce)
	out := append([]byte{version, byte(len(k.current))}, k.current...) //nolint:gosec // a key's name is up to 32 bytes
	out = append(out, nonce...)
	return aead.Seal(out, nonce, plaintext, associated(k.current, context))
}

// Open decrypts what Seal sealed, with the same context; ErrOpen otherwise.
func (k *Keys) Open(sealed []byte, context ...[]byte) ([]byte, error) {
	id, nonce, ciphertext, ok := split(sealed)
	if !ok {
		return nil, ErrOpen
	}
	aead, held := k.aeads[id]
	if !held || len(nonce) != aead.NonceSize() {
		return nil, ErrOpen
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, associated(id, context))
	if err != nil {
		return nil, ErrOpen
	}
	return plaintext, nil
}

// SealedBy is the name of the key that sealed a value, or "" if it isn't one: what rotating looks for.
func SealedBy(sealed []byte) string {
	id, _, _, ok := split(sealed)
	if !ok {
		return ""
	}
	return id
}

func split(sealed []byte) (id string, nonce, ciphertext []byte, ok bool) {
	const nonceSize = 12 // GCM's standard nonce
	if len(sealed) < 2 || sealed[0] != version {
		return "", nil, nil, false
	}
	n := int(sealed[1])
	if len(sealed) < 2+n+nonceSize {
		return "", nil, nil, false
	}
	return string(sealed[2 : 2+n]), sealed[2+n : 2+n+nonceSize], sealed[2+n+nonceSize:], true
}

// associated is the data GCM authenticates beside the ciphertext: the format, the key's name and each part of the
// context, each part's length first, so no two contexts run together into the same bytes.
func associated(id string, context [][]byte) []byte {
	var b bytes.Buffer
	b.WriteString("harbinger-secretbox-v1\x00")
	b.WriteString(id)
	for _, c := range context {
		_ = binary.Write(&b, binary.BigEndian, uint32(len(c))) //nolint:gosec // a row's IDs: never 4 GiB
		b.Write(c)
	}
	return b.Bytes()
}
