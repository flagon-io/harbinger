// Package typesettest gives a test the real typesetter: the one scripts/typesetter.sh puts in bin/typesetter (make
// test-go does), or HARBINGER_TEST_TYPESETTER's. Tests never stand in for it. When it isn't there a test is skipped,
// except in CI, where it fails: a document test that didn't run never passes there.
package typesettest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/flagon-io/harbinger/services/documents/typeset"
)

// Dir is the typesetter's directory: HARBINGER_TEST_TYPESETTER, or bin/typesetter at the repository's root.
func Dir() string {
	if d := os.Getenv("HARBINGER_TEST_TYPESETTER"); d != "" {
		return d
	}
	dir, err := os.Getwd()
	if err != nil {
		return typeset.LocalPath
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, filepath.FromSlash(typeset.LocalPath))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return typeset.LocalPath
		}
		dir = parent
	}
}

// Open returns the typesetter, setting a few documents at once.
func Open(tb testing.TB) *typeset.Typesetter {
	tb.Helper()
	t, err := typeset.Open(Dir(), 4)
	if err != nil {
		if os.Getenv("CI") != "" {
			tb.Fatalf("the typesetter: %v", err)
		}
		tb.Skipf("no typesetter (run make typesetter): %v", err)
	}
	return t
}
