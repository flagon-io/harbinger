package apps

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// publishedPath records each first-party manifest as last released: its version and the SHA-256 of its JSON.
var publishedPath = filepath.Join("testdata", "published.json")

type published struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// A first-party manifest changed under the version it was released at is refused as `harbinger migrate` publishes
// it, which stops the deploy. This finds that change in the pull request instead: a changed manifest takes the next
// version, then UPDATE_PUBLISHED=1 go test ./services/apps -run TestPublishedVersions records it.
func TestPublishedVersions(t *testing.T) {
	t.Parallel()
	got := map[string]published{}
	for _, a := range FirstParty {
		doc, err := json.Marshal(a.Manifest, json.Deterministic(true))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(doc)
		got[a.Slug] = published{Version: a.Manifest.Version, SHA256: hex.EncodeToString(sum[:])}
	}
	if os.Getenv("UPDATE_PUBLISHED") != "" {
		doc, err := json.Marshal(got, json.Deterministic(true), jsontext.WithIndent("  "))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(publishedPath, append(doc, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(publishedPath)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]published
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for _, slug := range slices.Sorted(maps.Keys(got)) {
		g, w := got[slug], want[slug]
		switch {
		case w.Version == "":
			t.Errorf("%s isn't recorded: run UPDATE_PUBLISHED=1 go test ./services/apps -run TestPublishedVersions", slug)
		case g.Version == w.Version && g.SHA256 != w.SHA256:
			t.Errorf("%s's manifest changed under version %s: give it the next version (need.version, or "+
				"bundleVersions for a bundle), then record it", slug, g.Version)
		case g.Version != w.Version:
			t.Errorf("%s is at version %s, recorded at %s: record it with UPDATE_PUBLISHED=1 go test ./services/apps "+
				"-run TestPublishedVersions", slug, g.Version, w.Version)
		}
	}
}
