package signing

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/secretbox"
)

func keys(t *testing.T, setting string) *secretbox.Keys {
	t.Helper()
	k, err := secretbox.Parse(setting)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

var (
	one = "one:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("1", 32)))
	two = "two:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("2", 32)))
)

// A token signed with the current key verifies against the published set, says what it was given, and names its key;
// one tampered with, or checked against another install's keys, doesn't.
func TestSignAndVerify(t *testing.T) {
	t.Parallel()
	s := New(keys(t, one))
	token, err := s.Sign(map[string]any{"sub": "install_1", "exp": 1800000000})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := Verify(s.JWKS(), token)
	if err != nil || claims["sub"] != "install_1" || claims["exp"] != float64(1800000000) {
		t.Fatalf("Verify: %v, %v", claims, err)
	}
	parts := strings.Split(token, ".")
	forged := parts[0] + "." + encode([]byte(`{"sub":"install_2"}`)) + "." + parts[2]
	if _, err := Verify(s.JWKS(), forged); !errors.Is(err, ErrInvalid) {
		t.Errorf("a changed payload: %v, want ErrInvalid", err)
	}
	if _, err := Verify(New(keys(t, two)).JWKS(), token); !errors.Is(err, ErrInvalid) {
		t.Errorf("another install's keys: %v, want ErrInvalid", err)
	}
}

// While the key rotates, the set publishes both, the new one first, and what the old one signed still verifies: an
// app's cache of the set keeps working through it.
func TestRotation(t *testing.T) {
	t.Parallel()
	before := New(keys(t, one))
	during := New(keys(t, two+","+one))
	set, _ := during.JWKS()["keys"].([]any)
	var kids []any
	for _, k := range set {
		m, _ := k.(map[string]any)
		kids = append(kids, m["kid"])
	}
	if len(kids) != 2 || kids[0] != "two" || kids[1] != "one" {
		t.Fatalf("set: %v", set)
	}
	old, _ := before.Sign(map[string]any{"n": 1})
	if _, err := Verify(during.JWKS(), old); err != nil {
		t.Errorf("signed by the retiring key: %v", err)
	}
}
