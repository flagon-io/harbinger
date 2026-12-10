// Package signing is how Harbinger signs what it sends an app, so the app can tell it came from Harbinger and was
// meant for it: a call to a tool the app adds carries a JSON Web Token (RFC 7519) Harbinger signs with Ed25519
// (EdDSA, RFC 8037), which the app checks against the keys the API publishes at JWKSPath (a JWK Set, RFC 7517).
//
// Its keys are derived from the install's (secretbox, ENCRYPTION_KEY), one from each, named for it: the first signs,
// and the rest are published while they retire, so the signing key rotates as ENCRYPTION_KEY does, with nothing more
// to set. Never print a key; this package has nothing that would.
package signing

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/secretbox"
)

// JWKSPath is where the API publishes the keys that check its signatures, on its own host.
const JWKSPath = "/.well-known/jwks.json"

// purpose is what the keys are derived for (secretbox.Keys.Derive): only this, so they say nothing of any other key.
const purpose = "harbinger signing: app requests, v1"

// Signer signs with the current key, and publishes every key's public half.
type Signer struct {
	current string
	keys    map[string]ed25519.PrivateKey
	order   []string
}

// New returns the signer of keys: a key derived from each of the install's.
func New(keys *secretbox.Keys) *Signer {
	s := &Signer{keys: map[string]ed25519.PrivateKey{}}
	for i, d := range keys.Derive(purpose) {
		s.keys[d.ID] = ed25519.NewKeyFromSeed(d.Key)
		s.order = append(s.order, d.ID)
		if i == 0 {
			s.current = d.ID
		}
	}
	return s
}

// Sign returns a compact JSON Web Token of claims, signed with the current key, its kid the key's name.
func (s *Signer) Sign(claims map[string]any) (string, error) {
	if s == nil || s.current == "" {
		return "", errors.New("signing: no key")
	}
	header, err := json.Marshal(map[string]any{"alg": "EdDSA", "typ": "JWT", "kid": s.current},
		json.Deterministic(true))
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(claims, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	input := encode(header) + "." + encode(payload)
	return input + "." + encode(ed25519.Sign(s.keys[s.current], []byte(input))), nil
}

// JWKS is the JWK Set of every key's public half: the current one's first.
func (s *Signer) JWKS() map[string]any {
	keys := []any{}
	for _, id := range s.order {
		pub, _ := s.keys[id].Public().(ed25519.PublicKey)
		keys = append(keys, map[string]any{"kty": "OKP", "crv": "Ed25519", "x": encode(pub), "kid": id,
			"use": "sig", "alg": "EdDSA"})
	}
	return map[string]any{"keys": keys}
}

// ErrInvalid is a token that isn't one of ours: malformed, by a key the set doesn't have, or with a bad signature.
var ErrInvalid = errors.New("signing: the token doesn't verify")

// Verify checks token against a JWK Set as JWKS publishes it, and returns its claims: what an app does with a call,
// and the tests with ours. It checks the signature alone: what the claims say (exp, aud) is the caller's to check.
func Verify(jwks map[string]any, token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalid
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	raw, err := decode(parts[0])
	if err != nil || json.Unmarshal(raw, &header) != nil || header.Alg != "EdDSA" {
		return nil, ErrInvalid
	}
	list, _ := jwks["keys"].([]any)
	i := slices.IndexFunc(list, func(k any) bool {
		m, _ := k.(map[string]any)
		return m["kid"] == header.Kid
	})
	if i < 0 {
		return nil, ErrInvalid
	}
	key, _ := list[i].(map[string]any)
	x, _ := key["x"].(string)
	pub, err := decode(x)
	sig, errSig := decode(parts[2])
	if err != nil || errSig != nil || len(pub) != ed25519.PublicKeySize ||
		!ed25519.Verify(pub, []byte(parts[0]+"."+parts[1]), sig) {
		return nil, ErrInvalid
	}
	payload, err := decode(parts[1])
	claims := map[string]any{}
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return nil, ErrInvalid
	}
	return claims, nil
}

func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func decode(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
