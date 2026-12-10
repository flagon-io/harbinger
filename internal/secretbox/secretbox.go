// Package secretbox seals the secrets the platform keeps to use, not only to check (an identity provider's client
// secret, sent to the provider; a webhook's signing secret, which signs), before they're stored, and opens them again:
// AES-256-GCM under the install's key (ENCRYPTION_KEY), with what the secret belongs to (its row's workspace and its
// own ID) as associated data, so a sealed value moved to another row doesn't open. It's the one way every such secret
// is kept (docs/engineering/secrets.md).
//
// The setting holds one key or several, each named: the first seals, and the rest may only open, so a key is rotated
// by putting a new one first, re-sealing what the old one sealed (Reseal, which `harbinger reseal` and each service's
// re-sealing job call), and then removing the old one. A sealed value names the key that sealed it.
//
// Never print a key, a secret, or a sealed value's plaintext; this package has nothing that would.
package secretbox

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"slices"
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
	// retiring are the keys after the first, in the setting's order: they only open.
	retiring []string
	// raw are the keys themselves, by name: what Derive derives others from, never shown.
	raw map[string][]byte
}

// Derived is a key derived from one of the install's (Derive): named as the key it came from.
type Derived struct {
	ID  string
	Key []byte
}

// Derive returns a key of 32 bytes for purpose from each of the install's keys, the current one's first: HKDF-SHA256
// (RFC 5869), with purpose as its info, so a key derived for one purpose says nothing of another's, nor of the key
// it came from. It's how something the install signs with rotates as ENCRYPTION_KEY does (internal/signing).
func (k *Keys) Derive(purpose string) []Derived {
	out := make([]Derived, 0, 1+len(k.retiring))
	for _, id := range append([]string{k.current}, k.retiring...) {
		key, err := hkdf.Key(sha256.New, k.raw[id], nil, purpose, 32)
		if err != nil {
			panic(err) // 32 bytes from SHA-256's HKDF: always within its limit
		}
		out = append(out, Derived{ID: id, Key: key})
	}
	return out
}

// Parse reads keys as ENCRYPTION_KEY holds them: comma-separated, each a name (lowercase letters, digits and hyphens,
// up to 32) and its 32 random bytes in base64, as name:base64, the first sealing. Its errors never hold a key.
func Parse(setting string) (*Keys, error) {
	k := &Keys{aeads: map[string]cipher.AEAD{}, raw: map[string][]byte{}}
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
		k.aeads[id], k.raw[id] = aead, raw
		if i == 0 {
			k.current = id
		} else {
			k.retiring = append(k.retiring, id)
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
	out := append(Prefix(k.current), nonce...)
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

// Reseal opens a value and seals it again under the current key, with the same context, saying whether it changed:
// a value the current key sealed already is left as it is. ErrOpen if it doesn't open.
func (k *Keys) Reseal(sealed []byte, context ...[]byte) ([]byte, bool, error) {
	if SealedBy(sealed) == k.current {
		return sealed, false, nil
	}
	plaintext, err := k.Open(sealed, context...)
	if err != nil {
		return nil, false, err
	}
	return k.Seal(plaintext, context...), true, nil
}

// Retiring are the names of the keys that may only open, in the setting's order: every one but the first.
func (k *Keys) Retiring() []string { return slices.Clone(k.retiring) }

// SealedBy is the name of the key that sealed a value, or "" if it isn't one: what rotating looks for.
func SealedBy(sealed []byte) string {
	id, _, _, ok := split(sealed)
	if !ok {
		return ""
	}
	return id
}

// Prefix is the bytes every value sealed under key id starts with: for a query to find the values another key
// sealed, which need re-sealing, without opening any.
func Prefix(id string) []byte {
	return append([]byte{version, byte(len(id))}, id...) //nolint:gosec // a key's name is up to 32 bytes
}

// Count is what re-sealing found: how many values it sealed again under the current key, and how many didn't open
// (under a key no longer held, or not sealed for their row), left as they are.
type Count struct {
	Resealed int
	Unopened int
}

// Add is c with o's counts added.
func (c Count) Add(o Count) Count {
	return Count{Resealed: c.Resealed + o.Resealed, Unopened: c.Unopened + o.Unopened}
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
