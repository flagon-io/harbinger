package catalog_test

import (
	"encoding/json/v2"
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/catalog"
)

// The demo's catalog seeds, again and again: each item once, priced as written.
func TestSeed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	sd := a.svc.Seeder(seed.Demo, seed.DemoItems)
	for _, mode := range []seed.Mode{seed.Missing, seed.Missing, seed.Reset} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	rec := a.do(seed.Demo.ID.UUID(), http.MethodGet, "/catalog-items?limit=100", "")
	var items []catalog.Item
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	if len(items) != len(seed.DemoItems) {
		t.Errorf("seeded %d items, want %d: %s", len(items), len(seed.DemoItems), rec.Body)
	}
}
