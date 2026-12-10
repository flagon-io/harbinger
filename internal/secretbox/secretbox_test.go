package secretbox_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/secretbox"
)

func key(name string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return name + ":" + base64.StdEncoding.EncodeToString(b)
}

func TestSealsAndOpens(t *testing.T) {
	t.Parallel()
	k, err := secretbox.Parse(key("2026-12"))
	if err != nil {
		t.Fatal(err)
	}
	row, workspace := []byte("row-1"), []byte("workspace-1")
	sealed := k.Seal([]byte("the client secret"), workspace, row)
	if bytes.Contains(sealed, []byte("the client secret")) || secretbox.SealedBy(sealed) != "2026-12" {
		t.Fatalf("sealed: %q", sealed)
	}
	if again := k.Seal([]byte("the client secret"), workspace, row); bytes.Equal(again, sealed) {
		t.Error("sealing twice gave the same bytes: the nonce isn't random")
	}
	if got, err := k.Open(sealed, workspace, row); err != nil || string(got) != "the client secret" {
		t.Fatalf("open: %q %v", got, err)
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	for name, tc := range map[string]struct {
		sealed  []byte
		context [][]byte
	}{
		"another row":          {sealed, [][]byte{workspace, []byte("row-2")}},
		"no context":           {sealed, nil},
		"context run together": {sealed, [][]byte{[]byte("workspace-1row-1")}},
		"tampered":             {tampered, [][]byte{workspace, row}},
		"not sealed":           {[]byte("plain"), [][]byte{workspace, row}},
		"empty":                {nil, nil},
		"truncated":            {sealed[:10], [][]byte{workspace, row}},
	} {
		if _, err := k.Open(tc.sealed, tc.context...); !errors.Is(err, secretbox.ErrOpen) {
			t.Errorf("%s: %v, want ErrOpen", name, err)
		}
	}
}

// Rotating: a new key first seals; the old one still opens what it sealed; once it's removed, that doesn't open.
func TestRotatingKeys(t *testing.T) {
	t.Parallel()
	old, next := key("old"), key("new")
	before, _ := secretbox.Parse(old)
	sealed := before.Seal([]byte("s"), []byte("row"))
	both, err := secretbox.Parse(next + "," + old)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := both.Open(sealed, []byte("row")); err != nil || string(got) != "s" {
		t.Fatalf("the old key's value under both: %q %v", got, err)
	}
	resealed := both.Seal([]byte("s"), []byte("row"))
	if both.Current() != "new" || secretbox.SealedBy(resealed) != "new" {
		t.Errorf("sealing with both: by %q", secretbox.SealedBy(resealed))
	}
	after, _ := secretbox.Parse(next)
	if _, err := after.Open(sealed, []byte("row")); !errors.Is(err, secretbox.ErrOpen) {
		t.Errorf("the old key's value once it's removed: %v, want ErrOpen", err)
	}
	if got, err := after.Open(resealed, []byte("row")); err != nil || string(got) != "s" {
		t.Errorf("the resealed value: %q %v", got, err)
	}
}

// Reseal moves a value an old key sealed to the current key, leaving one the current key sealed as it is; the keys
// after the first only open; Prefix is how a sealed value starts, by its key.
func TestReseal(t *testing.T) {
	t.Parallel()
	old, next := key("k1"), key("k10")
	before, _ := secretbox.Parse(old)
	sealed := before.Seal([]byte("s"), []byte("row"))
	both, _ := secretbox.Parse(next + "," + old)
	if r := both.Retiring(); len(r) != 1 || r[0] != "k1" {
		t.Errorf("retiring: %v", r)
	}
	resealed, changed, err := both.Reseal(sealed, []byte("row"))
	if err != nil || !changed || secretbox.SealedBy(resealed) != "k10" {
		t.Fatalf("resealing: %v %v by %q", changed, err, secretbox.SealedBy(resealed))
	}
	if !bytes.HasPrefix(resealed, secretbox.Prefix("k10")) || bytes.HasPrefix(resealed, secretbox.Prefix("k1")) ||
		!bytes.HasPrefix(sealed, secretbox.Prefix("k1")) {
		t.Error("a sealed value doesn't start with its key's prefix alone")
	}
	if again, changed, err := both.Reseal(resealed, []byte("row")); err != nil || changed || !bytes.Equal(again, resealed) {
		t.Errorf("resealing what the current key sealed: %v %v", changed, err)
	}
	if _, _, err := both.Reseal(sealed, []byte("another row")); !errors.Is(err, secretbox.ErrOpen) {
		t.Errorf("resealing for another row: %v, want ErrOpen", err)
	}
	if got, err := both.Open(resealed, []byte("row")); err != nil || string(got) != "s" {
		t.Errorf("the resealed value: %q %v", got, err)
	}
	if c := (secretbox.Count{Resealed: 1}).Add(secretbox.Count{Resealed: 2, Unopened: 1}); c.Resealed != 3 || c.Unopened != 1 {
		t.Errorf("adding counts: %+v", c)
	}
}

// A bad setting is refused, its error never holding a key; unset, it's required everywhere but local.
func TestTheSettingFailsClosed(t *testing.T) {
	t.Parallel()
	secret := base64.StdEncoding.EncodeToString([]byte("short"))
	for _, bad := range []string{"", "nokey", "UPPER:" + strings.Split(key("x"), ":")[1], "a:" + secret,
		"a:not-base64!", key("a") + "," + strings.Replace(key("b"), "b:", "a:", 1)} {
		_, err := secretbox.Parse(bad)
		if err == nil {
			t.Errorf("%q: parsed, want an error", bad)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("%q: the error holds the key: %v", bad, err)
		}
	}
	getenv := func(string) string { return "" }
	for _, env := range []config.Env{config.EnvTest, config.EnvStaging, config.EnvProduction} {
		if _, err := secretbox.FromEnv(getenv, env); err == nil || !strings.Contains(err.Error(), secretbox.Setting) {
			t.Errorf("unset in %s: %v, want it required", env, err)
		}
	}
	local, err := secretbox.FromEnv(getenv, config.EnvLocal)
	if err != nil || local.Current() != "local" {
		t.Errorf("unset locally: %v, want the local stand-in", err)
	}
	// The local key, given outright, is refused anywhere else, even renamed or after another.
	for _, setting := range []string{"local:aGFyYmluZ2VyLWxvY2FsLWtleS1ub3QtYS1zZWNyZXQ=",
		"k1:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=,k0:aGFyYmluZ2VyLWxvY2FsLWtleS1ub3QtYS1zZWNyZXQ="} {
		given := func(string) string { return setting }
		if _, err := secretbox.FromEnv(given, config.EnvProduction); err == nil {
			t.Errorf("the local key in production: accepted")
		} else if strings.Contains(err.Error(), "aGFy") {
			t.Errorf("the error prints the key: %v", err)
		}
	}
}
