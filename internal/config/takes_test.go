package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A setting that's missing outside local stops the process with an error that names it and says what it takes, so
// whoever runs it learns what to set from the error alone; its value is never in it.
func TestLocalDefaultSaysWhatASettingTakes(t *testing.T) {
	t.Parallel()
	_, err := LocalDefault(env(nil), EnvProduction, "DATABASE_URL", "postgres://local")
	if err == nil || !strings.HasPrefix(err.Error(), "DATABASE_URL is not set in production: it takes ") {
		t.Errorf("%v, want it named, and what it takes", err)
	}
	if v, err := LocalDefault(env(nil), EnvLocal, "DATABASE_URL", "postgres://local"); err != nil || v != "postgres://local" {
		t.Errorf("local: %q %v, want the local value", v, err)
	}
	_, err = LoadEnv(env(map[string]string{"APP_ENV": "prod-secret"}))
	if err == nil || strings.Contains(err.Error(), "prod-secret") || !strings.Contains(err.Error(), "production") {
		t.Errorf("%v, want the values APP_ENV takes, and never what it was", err)
	}
}

// Every setting read through LocalDefault, anywhere in the API, says what it takes.
func TestEverySettingSaysWhatItTakes(t *testing.T) {
	t.Parallel()
	read := regexp.MustCompile(`LocalDefault\([^,]+,\s*[^,]+,\s*"([A-Z0-9_]+)"`)
	found := 0
	for _, dir := range []string{"../../cmd", "../../internal", "../../services"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path) //nolint:gosec // the repository's own sources, walked from a fixed root
			if err != nil {
				return err
			}
			for _, m := range read.FindAllStringSubmatch(string(src), -1) {
				found++
				if Takes(m[1]) == "" {
					t.Errorf("%s reads %s, which takes has no description of", path, m[1])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if found == 0 {
		t.Fatal("found no LocalDefault calls: has the pattern changed?")
	}
}
