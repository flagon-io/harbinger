package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/secretbox"
)

// fakeResealer stands in for a service's re-sealing, which the services' own tests cover against the database.
type fakeResealer struct {
	name       string
	workspaces int
	count      secretbox.Count
	err        error
}

func (f fakeResealer) Name() string { return f.name }

func (f fakeResealer) ResealAll(context.Context) (int, secretbox.Count, error) {
	return f.workspaces, f.count, f.err
}

// reseal says what each service re-sealed, and, once nothing is left under the keys after the first, that they can
// be removed: never while a secret didn't open, or a service failed.
func TestReseal(t *testing.T) {
	t.Parallel()
	keys, err := secretbox.Parse(testEncryptionKey + "," + strings.Replace(testEncryptionKey, "test:", "old:", 1))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = reseal(t.Context(), &out, keys, []resealer{
		fakeResealer{name: "tenants", workspaces: 2, count: secretbox.Count{Resealed: 2}},
		fakeResealer{name: "webhooks", workspaces: 3, count: secretbox.Count{Resealed: 5}},
	})
	if err != nil || !strings.Contains(out.String(), "webhooks: 3 workspaces looked over, 5 secrets re-sealed") ||
		!strings.Contains(out.String(), "old can be removed from ENCRYPTION_KEY") {
		t.Errorf("resealed: %v\n%s", err, out.String())
	}

	out.Reset()
	err = reseal(t.Context(), &out, keys, []resealer{
		fakeResealer{name: "tenants", count: secretbox.Count{Resealed: 1, Unopened: 1}},
	})
	if err == nil || strings.Contains(out.String(), "can be removed") {
		t.Errorf("a secret that didn't open: %v\n%s", err, out.String())
	}

	out.Reset()
	failed := errors.New("the database is gone")
	err = reseal(t.Context(), &out, keys, []resealer{fakeResealer{name: "webhooks", err: failed},
		fakeResealer{name: "tenants"}})
	if !errors.Is(err, failed) || strings.Contains(out.String(), "tenants") {
		t.Errorf("a service that failed: %v\n%s", err, out.String())
	}
}

// reseal reads ENCRYPTION_KEY before it connects to anything: required everywhere but local.
func TestResealNeedsTheKeys(t *testing.T) {
	t.Parallel()
	getenv := func(name string) string {
		return map[string]string{"APP_ENV": "production"}[name]
	}
	if err := runReseal(t.Context(), getenv, nil, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), secretbox.Setting) {
		t.Errorf("without %s: %v", secretbox.Setting, err)
	}
	if err := runReseal(t.Context(), getenv, []string{"now"}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "usage") {
		t.Errorf("with an argument: %v", err)
	}
}
