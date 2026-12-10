// Package passkeytest is a passkey for tests: a software authenticator that answers WebAuthn's ceremonies as a
// device would (ES256, no attestation), so a test adds a key and signs with it against the real API, never a mock of
// what identity checks. It holds its private keys in memory, and is for tests alone.
package passkeytest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/fxamacker/cbor/v2"
)

// Flags on the authenticator's data (WebAuthn §6.1).
const (
	flagUserPresent  = 0x01
	flagUserVerified = 0x04
	flagBackupElig   = 0x08
	flagBackedUp     = 0x10
	flagAttested     = 0x40
)

// Authenticator is a device holding keys, one per account it was asked to make one for.
type Authenticator struct {
	// SecurityKey makes it a key that lives on one device (no backup), rather than a synced passkey.
	SecurityKey bool
	// SkipVerification answers without checking who's holding it: what a key without user verification does.
	SkipVerification bool

	mu   sync.Mutex
	keys []*key
}

type key struct {
	id, user []byte
	rpID     string
	private  *ecdsa.PrivateKey
	count    uint32
}

// Create answers navigator.credentials.create() for options (PublicKeyCredentialCreationOptionsJSON) from a page at
// origin: a new key, as PublicKeyCredential.toJSON() gives it.
func (a *Authenticator) Create(options map[string]any, origin string) (map[string]any, error) {
	rp, _ := options["rp"].(map[string]any)
	user, _ := options["user"].(map[string]any)
	rpID, _ := rp["id"].(string)
	handle, err := decode(user["id"])
	if err != nil {
		return nil, fmt.Errorf("passkeytest: options without a user.id: %w", err)
	}
	if rpID == "" {
		return nil, errors.New("passkeytest: options without an rp.id")
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	k := &key{id: id, user: handle, rpID: rpID, private: private}
	clientData, err := clientData("webauthn.create", options["challenge"], origin)
	if err != nil {
		return nil, err
	}
	public, err := private.PublicKey.Bytes() // 0x04 || X || Y
	if err != nil {
		return nil, err
	}
	cose, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: public[1:33], -3: public[33:65]})
	if err != nil {
		return nil, err
	}
	attested := make([]byte, 0, 18+len(id)+len(cose))
	attested = append(attested, make([]byte, 16)...)                    // the AAGUID: none
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(id))) //nolint:gosec // a credential ID is 16 bytes
	attested = append(append(attested, id...), cose...)
	authData := a.authData(k, flagAttested, attested)
	object, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.keys = append(a.keys, k)
	a.mu.Unlock()
	return map[string]any{"id": encode(id), "rawId": encode(id), "type": "public-key",
		"authenticatorAttachment": "platform", "clientExtensionResults": map[string]any{},
		"response": map[string]any{"clientDataJSON": encode(clientData), "attestationObject": encode(object),
			"transports": []string{"internal"}}}, nil
}

// Get answers navigator.credentials.get() for options (PublicKeyCredentialRequestOptionsJSON) from a page at origin,
// with the first key it holds for the relying party that options allow (any of them, for a discoverable sign-in).
func (a *Authenticator) Get(options map[string]any, origin string) (map[string]any, error) {
	rpID, _ := options["rpId"].(string)
	var allowed [][]byte
	if list, ok := options["allowCredentials"].([]any); ok {
		for _, c := range list {
			if d, ok := c.(map[string]any); ok {
				if id, err := decode(d["id"]); err == nil {
					allowed = append(allowed, id)
				}
			}
		}
	}
	a.mu.Lock()
	var k *key
	for _, candidate := range a.keys {
		if candidate.rpID == rpID && (len(allowed) == 0 || slices.ContainsFunc(allowed, func(id []byte) bool {
			return bytes.Equal(id, candidate.id)
		})) {
			k = candidate
			break
		}
	}
	a.mu.Unlock()
	if k == nil {
		return nil, fmt.Errorf("passkeytest: no key for %q", rpID)
	}
	clientData, err := clientData("webauthn.get", options["challenge"], origin)
	if err != nil {
		return nil, err
	}
	authData := a.authData(k, 0, nil)
	sum := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(slices.Clone(authData), sum[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, k.private, digest[:])
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": encode(k.id), "rawId": encode(k.id), "type": "public-key",
		"authenticatorAttachment": "platform", "clientExtensionResults": map[string]any{},
		"response": map[string]any{"clientDataJSON": encode(clientData), "authenticatorData": encode(authData),
			"signature": encode(signature), "userHandle": encode(k.user)}}, nil
}

// Keys is how many keys it holds.
func (a *Authenticator) Keys() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.keys)
}

// authData is the authenticator's data for k: its relying party's hash, its flags, its counter moved on, and what
// follows them.
func (a *Authenticator) authData(k *key, flags byte, rest []byte) []byte {
	flags |= flagUserPresent
	if !a.SkipVerification {
		flags |= flagUserVerified
	}
	if !a.SecurityKey {
		flags |= flagBackupElig | flagBackedUp
	}
	a.mu.Lock()
	k.count++
	count := k.count
	a.mu.Unlock()
	rp := sha256.Sum256([]byte(k.rpID))
	out := append(rp[:], flags)
	out = binary.BigEndian.AppendUint32(out, count)
	return append(out, rest...)
}

// clientData is what the browser would hand the authenticator to sign over.
func clientData(kind string, challenge any, origin string) ([]byte, error) {
	c, ok := challenge.(string)
	if !ok || c == "" {
		return nil, errors.New("passkeytest: options without a challenge")
	}
	return json.Marshal(map[string]any{"type": kind, "challenge": c, "origin": origin, "crossOrigin": false})
}

func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func decode(v any) ([]byte, error) {
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("passkeytest: not a string: %v", v)
	}
	return base64.RawURLEncoding.DecodeString(s)
}
