package connectors

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The web apps' copy of the registry is the registry: go generate wrote it from this one.
func TestJSONIsCurrent(t *testing.T) {
	t.Parallel()
	got, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(RegistryPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), RegistryJSON()) {
		t.Errorf("%s is out of date: run go generate ./services/connectors (make generate)", RegistryPath)
	}
}

// Every connector is listed once, in a category the app groups by, saying what it does; a planned one is the
// workspace's, with no provider, and a built one has one. The test connectors aren't in the copy.
func TestRegistryIsHonest(t *testing.T) {
	t.Parallel()
	categories := []string{CategoryCalendar, CategoryContacts, CategoryPayments, CategoryCards, CategoryBanking,
		CategoryAccounting, CategoryPayroll, CategoryCommunication, CategoryEmail, CategorySignatures, CategoryFiles, CategoryMaps,
		CategoryDeveloper, CategorySupport, CategoryCommerce, CategoryTax}
	seen := map[string]bool{}
	for _, c := range slices.Concat(catalog, planned) {
		if seen[c.Slug] {
			t.Errorf("%s is listed twice", c.Slug)
		}
		seen[c.Slug] = true
		if !slices.Contains(categories, c.Category) || c.Name == "" || c.Description == "" || c.Test {
			t.Errorf("%s: category %q, name %q, description %q, test %v", c.Slug, c.Category, c.Name, c.Description,
				c.Test)
		}
		if c.Planned != (c.Provider == providerNone) {
			t.Errorf("%s: planned %v with provider %q", c.Slug, c.Planned, c.Provider)
		}
	}
	for _, c := range testConnectors {
		if seen[c.Slug] {
			t.Errorf("test connector %s shares a slug with a real one", c.Slug)
		}
	}
	for _, category := range categories {
		if !slices.ContainsFunc(slices.Concat(catalog, planned), func(c Connector) bool { return c.Category == category }) {
			t.Errorf("category %s has no connector", category)
		}
	}
}
