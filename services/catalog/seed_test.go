package catalog_test

import (
	"encoding/json/v2"
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/catalog"
)

// The demo's catalog seeds, again and again: each item once.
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
	// Each demo item once, by its fixed ID; the demo's other parts may add items of their own to the same workspace,
	// and the tests share one database.
	seen := map[string]int{}
	for _, it := range items {
		seen[it.ID.String()]++
	}
	for _, want := range seed.DemoItems {
		if seen[want.ID.String()] != 1 {
			t.Errorf("%s (%s) seeded %d times, want once: %s", want.Name, want.ID, seen[want.ID.String()], rec.Body)
		}
	}
}
