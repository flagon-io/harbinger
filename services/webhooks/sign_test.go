package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
	"uuid"
)

// Standard Webhooks' own test vector: a receiver using any of its libraries verifies what we sign.
func TestSignStandardWebhooksVector(t *testing.T) {
	t.Parallel()
	got, err := Sign([]string{"whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"}, "msg_p5jXN8AQM9LWM0D4loKWxJek", 1614265330,
		[]byte(`{"test": 2432232314}`))
	if want := "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="; err != nil || got != want {
		t.Errorf("Sign: %q, %v, want %q", got, err, want)
	}
}

// While a secret rotates, each secret signs: one signature each, separated by a space, in the order given.
func TestSignEachSecret(t *testing.T) {
	t.Parallel()
	a, _ := NewSecret()
	b, _ := NewSecret()
	got, err := Sign([]string{a, b}, "id", 1, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	sigs := strings.Split(got, " ")
	if len(sigs) != 2 {
		t.Fatalf("two secrets: %q", got)
	}
	for i, secret := range []string{a, b} {
		key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, SecretPrefix))
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte("id.1.{}"))
		if want := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)); sigs[i] != want {
			t.Errorf("signature %d: %s, want %s", i, sigs[i], want)
		}
	}
	if _, err := Sign(nil, "id", 1, nil); err == nil {
		t.Error("no secret: signed")
	}
	if _, err := Sign([]string{"hbp_notasecret"}, "id", 1, nil); err == nil {
		t.Error("not a whsec_ secret: signed")
	}
}

// A ping's payload is signed as it's stored: the same ping is the same bytes every time, in its fields' order.
func TestPingPayloadIsStable(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)
	workspace, webhook := uuid.NewV7(), uuid.NewV7()
	first := pingPayload(at, workspace, webhook)
	for range 100 {
		if again := pingPayload(at, workspace, webhook); again != first {
			t.Fatalf("ping payload changed: %s, then %s", first, again)
		}
	}
	if want := `{"type":"ping","timestamp":"2026-12-09T09:30:00Z","data":{"webhook_id":"`; !strings.HasPrefix(first, want) {
		t.Errorf("ping payload %s, want it to start %s", first, want)
	}
}

// A new secret is whsec_ and 32 random bytes, and its hint shows only its last four characters.
func TestNewSecret(t *testing.T) {
	t.Parallel()
	a, err := NewSecret()
	b, _ := NewSecret()
	key, decodeErr := base64.StdEncoding.DecodeString(strings.TrimPrefix(a, SecretPrefix))
	if err != nil || decodeErr != nil || !strings.HasPrefix(a, SecretPrefix) || len(key) != 32 || a == b {
		t.Errorf("NewSecret: %q, %v", a, err)
	}
	if hint := secretHint(a); hint != SecretPrefix+"…"+a[len(a)-4:] {
		t.Errorf("hint %q", hint)
	}
}
