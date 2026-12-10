package webhooks

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

// SecretPrefix begins every signing secret, as Standard Webhooks writes them: whsec_ and the key, in base64.
const SecretPrefix = "whsec_"

// secretBytes is how long a signing key is: 256 bits, HMAC-SHA256's own block of strength.
const secretBytes = 32

// NewSecret returns a fresh signing secret: SecretPrefix and 32 random bytes in base64.
func NewSecret() (string, error) {
	key := make([]byte, secretBytes)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	return SecretPrefix + base64.StdEncoding.EncodeToString(key), nil
}

// secretHint is enough of a secret to tell it from another: its prefix and its last four characters, never more.
func secretHint(secret string) string {
	if len(secret) < len(SecretPrefix)+4 {
		return SecretPrefix + "…"
	}
	return SecretPrefix + "…" + secret[len(secret)-4:]
}

var errSecret = errors.New("webhooks: not a signing secret")

// Sign returns the webhook-signature header's value for a delivery: v1 and the base64 HMAC-SHA256, by each secret's
// key, of the event's ID, the attempt's timestamp (Unix seconds) and the body, joined by dots, as Standard Webhooks
// signs. Several secrets (a rotation's two) give several signatures, separated by spaces; a receiver accepts the
// delivery if any is its secret's.
func Sign(secrets []string, id string, timestamp int64, body []byte) (string, error) {
	sigs := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		encoded, ok := strings.CutPrefix(secret, SecretPrefix)
		if !ok {
			return "", errSecret
		}
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return "", errSecret
		}
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(id + "." + strconv.FormatInt(timestamp, 10) + "."))
		mac.Write(body)
		sigs = append(sigs, "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	}
	if len(sigs) == 0 {
		return "", errSecret
	}
	return strings.Join(sigs, " "), nil
}
