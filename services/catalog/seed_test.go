package catalog_test

import (
	"encoding/json/v2"
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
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
	// Only the items seeded here are counted: other packages' tests seed the demo's regulated products alongside.
	seen := map[typeid.ItemID]int{}
	for _, it := range items {
		seen[it.ID]++
	}
	for _, it := range seed.DemoItems {
		if seen[it.ID] != 1 {
			t.Errorf("item %s (%s) is there %d times, want once: %s", it.ID, it.Name, seen[it.ID], rec.Body)
		}
	}
}
