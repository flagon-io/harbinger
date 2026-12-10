package models_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/services/ai/models"
)

// root is the repository's root, from this package's directory.
const root = "../../.."

// The registry's files are well formed: each parses with nothing unknown in it, and every model has what it needs.
func TestRegistryIsWellFormed(t *testing.T) {
	t.Parallel()
	r, err := models.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.All()) == 0 {
		t.Fatal("the registry lists no models")
	}
	entries, _ := fs.ReadDir(models.Files(), ".")
	for _, e := range entries {
		provider := strings.TrimSuffix(e.Name(), ".json")
		if models.FileOf(provider) != "services/ai/models/"+e.Name() {
			t.Errorf("%s isn't where FileOf says", e.Name())
		}
	}
}

// A malformed model is refused, naming it.
func TestMalformedModels(t *testing.T) {
	t.Parallel()
	const good = `"name": "M", "roles": ["fast"], "capabilities": {"streaming": true, "strict_tools": true,
		"thinking": "none", "effort": false, "prompt_caching": false, "server_fallback": false},
		"context_tokens": 1000, "max_output_tokens": 100`
	for _, tc := range []struct{ name, file string }{
		{"no provider", `{"models": []}`},
		{"an unknown field", `{"provider": "p", "models": [{"id": "m", ` + good + `, "status": "available", "colour": 1}]}`},
		{"an unknown role", `{"provider": "p", "models": [{"id": "m", ` +
			strings.Replace(good, `["fast"]`, `["smart"]`, 1) + `, "status": "available"}]}`},
		{"a default it doesn't suit", `{"provider": "p", "models": [{"id": "m", ` + good +
			`, "default_for": ["deep"], "price": {"input": "1", "output": "1", "cache_read": "1", "cache_write": "1"},
			"status": "available"}]}`},
		{"an unpriced default", `{"provider": "p", "models": [{"id": "m", ` + good + `, "default_for": ["fast"],
			"status": "available"}]}`},
		{"a price that isn't a number", `{"provider": "p", "models": [{"id": "m", ` + good +
			`, "price": {"input": "cheap", "output": "1", "cache_read": "1", "cache_write": "1"}, "status": "available"}]}`},
		{"deprecated without a date", `{"provider": "p", "models": [{"id": "m", ` + good + `, "status": "deprecated"}]}`},
		{"available with a date", `{"provider": "p", "models": [{"id": "m", ` + good +
			`, "status": "available", "retires_on": "2027-01-01"}]}`},
		{"an unknown status", `{"provider": "p", "models": [{"id": "m", ` + good + `, "status": "beta"}]}`},
		{"output past the context", `{"provider": "p", "models": [{"id": "m", ` +
			strings.Replace(good, `"max_output_tokens": 100`, `"max_output_tokens": 2000`, 1) +
			`, "status": "available"}]}`},
		{"listed twice", `{"provider": "p", "models": [{"id": "m", ` + good + `, "status": "available"},
			{"id": "m", ` + good + `, "status": "available"}]}`},
		{"offered and ignored", `{"provider": "p", "models": [{"id": "m", ` + good + `, "status": "available"}],
			"ignored": ["m"]}`},
	} {
		if _, err := models.Load([]byte(tc.file)); err == nil {
			t.Errorf("%s: loaded", tc.name)
		}
	}
}

// What the installation and the plans fall back on is always callable: every role's default at every provider with
// defaults, every plan's default role, and the setup role's default (fast) each name a model in the registry that is
// available, priced and suited to the role.
func TestDefaultsAreCallable(t *testing.T) {
	t.Parallel()
	r := models.Official()
	usable := func(what string, m models.Model, role models.Role) {
		if m.Status != models.Available || m.Price == nil || !m.Suits(role) {
			t.Errorf("%s is %s: %s, priced %v, suits %v", what, m.Ref(), m.Status, m.Price != nil, m.Roles)
		}
	}
	for _, role := range models.Roles {
		d, ok := r.Default("anthropic", role)
		if !ok {
			t.Errorf("anthropic has no default for %s", role)
			continue
		}
		usable("anthropic's "+string(role), d, role)
	}
	for _, provider := range r.Providers() {
		for _, role := range models.Roles {
			if d, ok := r.Default(provider, role); ok {
				usable(provider+"'s "+string(role), d, role)
			}
		}
	}
	for _, plan := range entitlements.Catalog.Plans {
		role := models.Role(plan.AIDefaultModelRole)
		if !role.Valid() {
			t.Errorf("%s's default model role %q isn't a role", plan.ID, plan.AIDefaultModelRole)
			continue
		}
		d, _ := r.Default("anthropic", role)
		usable(string(plan.ID)+"'s default", d, role)
	}
	if role := models.Role(entitlements.UnlimitedAIDefaultModelRole); !role.Valid() {
		t.Errorf("the unlimited default role %q isn't a role", role)
	}
}

// settingLine is a model setting in a deployment's configuration or an example environment.
var settingLine = regexp.MustCompile(`^\s*(AI_MODEL_FAST|AI_MODEL_STANDARD|AI_MODEL_DEEP|AI_FALLBACK)\s*[=:]\s*"?([^"#\s]+)"?`)

// Every model a deployment or an example names, as a role's or the fallback, is in the registry, available and priced:
// a deploy never stops on a model this repository doesn't know.
func TestConfiguredModelsAreCallable(t *testing.T) {
	t.Parallel()
	r := models.Official()
	var files []string
	for _, pattern := range []string{".deploy/*/*/*.toml", ".deploy/*/*.env", ".env.example", ".deploy/compose/*.yml"} {
		found, _ := filepath.Glob(filepath.Join(root, pattern))
		files = append(files, found...)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // the repository's own files, globbed from its root
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			m := settingLine.FindStringSubmatch(line)
			if len(m) < 3 || m[2] == "" || strings.HasPrefix(m[2], "${") { // unset, or passed on from the environment
				continue
			}
			ref, err := models.ParseRef(m[2])
			if err != nil {
				t.Errorf("%s: %s %s: %v", f, m[1], m[2], err)
				continue
			}
			model, ok := r.Lookup(ref)
			if !ok || model.Status != models.Available || model.Price == nil {
				t.Errorf("%s: %s %s isn't an available, priced model in the registry", f, m[1], m[2])
			}
		}
	}
}

// codeFiles are the kinds of file that are code.
var codeFiles = []string{".go", ".ts", ".tsx", ".js", ".mjs", ".cjs", ".py", ".sh", ".yml", ".yaml", ".toml"}

// No model ID appears in code outside the registry: the service asks for roles, and every model is named in its
// provider's file alone, so a new or retired model is a change to one file.
func TestNoModelIDsOutsideTheRegistry(t *testing.T) {
	t.Parallel()
	ids := map[string]bool{}
	for _, m := range models.Official().All() {
		ids[m.ID] = true
	}
	skip := []string{"node_modules", ".git", ".next", "dist", "out", ".turbo", "coverage"}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains(skip, d.Name()) || filepath.ToSlash(path) == root+"/services/ai/models" {
				return filepath.SkipDir
			}
			return nil
		}
		if !slices.Contains(codeFiles, filepath.Ext(path)) {
			return nil
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the repository's own sources, walked from its root
		if err != nil {
			return err
		}
		for id := range ids {
			if strings.Contains(string(raw), id) {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s names %s: ask for a role, or read the registry (services/ai/models)", rel, id)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Usage is costed from the registry's prices, rounded up to a millionth of a dollar, at the long-context price past a
// model's threshold; a model without a price is unpriced, never free.
func TestCost(t *testing.T) {
	t.Parallel()
	price := &models.Price{Input: "4", Output: "20", CacheRead: "0.20", CacheWrite: "5"}
	m := models.Model{Price: price, LongContext: &models.LongContext{AboveInputTokens: 900,
		Price: models.Price{Input: "8", Output: "40", CacheRead: "0.40", CacheWrite: "10"}}}
	for _, tc := range []struct {
		tokens models.Tokens
		want   int64
	}{
		// 200 input at $8 a million is 1,600 millionths, 50 output at $40 is 2,000, 800 cache reads at $0.40 is 320:
		// 1,000 prompt tokens is past the threshold of 900, so at the long-context price.
		{models.Tokens{Input: 200, Output: 50, CacheRead: 800}, 1600 + 2000 + 320},
		{models.Tokens{Input: 500, Output: 50, CacheWrite: 100}, 2000 + 1000 + 500},
		// A third of a millionth rounds up.
		{models.Tokens{CacheRead: 1}, 1},
		{models.Tokens{}, 0},
	} {
		if got, ok := m.Cost(tc.tokens); !ok || got != tc.want {
			t.Errorf("%+v: %d %v, want %d", tc.tokens, got, ok, tc.want)
		}
	}
	if _, ok := (models.Model{}).Cost(models.Tokens{Input: 1}); ok {
		t.Error("a model without a price was costed")
	}
}

// A ref is provider:id, the id free to hold colons of its own.
func TestParseRef(t *testing.T) {
	t.Parallel()
	if r, err := models.ParseRef("openai-compatible:org/model:latest"); err != nil ||
		r.Provider != "openai-compatible" || r.ID != "org/model:latest" {
		t.Errorf("%+v %v", r, err)
	}
	for _, bad := range []string{"", "model", ":model", "provider:"} {
		if _, err := models.ParseRef(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}
