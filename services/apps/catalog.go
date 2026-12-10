package apps

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

//go:generate go run gen.go

// The official catalog (docs/engineering/assistant.md#the-catalog): Harbinger's own apps, by the area of a business
// each serves, and the bundles that put them together for a kind of business, with the signals that point to each.
// Written once, here: the public site's pages, the onboarding form, the assistant's tools and the recommendation tests
// all read it, the web apps through their copy (CatalogPath), which go generate writes and a test keeps current.
//
// Apps and bundles are named by what they do and the pattern a business runs, never by a trade.

// CatalogPath is where the web apps' copy of the catalog is, from the repository's root.
const CatalogPath = "web/config/catalog.json"

// AppStatus is how far along an app is.
type AppStatus string

// The statuses.
const (
	InDevelopment AppStatus = "in-development"
	Planned       AppStatus = "planned"
)

// Area is an area of a business: its apps are listed under it.
type Area struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

// CatalogApp is one of Harbinger's own apps.
type CatalogApp struct {
	Slug    string    `json:"slug"`
	Name    string    `json:"name"`
	Area    string    `json:"area"`
	Summary string    `json:"summary"`
	Status  AppStatus `json:"status"`
}

// Bundle is a set of apps for a kind of business, and what points to it.
type Bundle struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// For is who it's for, in a line.
	For  string   `json:"for"`
	Apps []string `json:"apps"`
	// Activities are what the business does that point to it, each with the reason it's recommended for that.
	Activities map[string]string `json:"activities"`
	// MinSize is the smallest business it's for, as a size's slug, or "" for any.
	MinSize string `json:"min_size,omitzero"`
}

// Choice is one answer an interview question offers.
type Choice struct {
	Slug  string `json:"slug"`
	Label string `json:"label"`
}

// Kept is a kind of tool a business may keep, and the apps it does the work of: what a bundle of them would replace.
type Kept struct {
	Slug  string   `json:"slug"`
	Label string   `json:"label"`
	Apps  []string `json:"apps"`
}

// Questions are the interview's questions' answers to choose from: what the business does, its size, how it works
// today, and which tools it keeps.
type Questions struct {
	Activities []Choice `json:"activities"`
	Sizes      []Choice `json:"sizes"`
	Today      []Choice `json:"today"`
	Keeps      []Kept   `json:"keeps"`
}

// Catalog is the official catalog.
type Catalog struct {
	Areas     []Area       `json:"areas"`
	Apps      []CatalogApp `json:"apps"`
	Bundles   []Bundle     `json:"bundles"`
	Questions Questions    `json:"questions"`
}

// CatalogJSON is the web apps' copy of the catalog (CatalogPath).
func CatalogJSON() []byte {
	b, err := json.Marshal(struct {
		Generated string  `json:"generated"`
		Catalog   Catalog `json:"catalog"`
	}{"by go generate ./services/apps, from services/apps/catalog.go: change it there, never here", Official},
		json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		panic(err) // plain data: it always encodes
	}
	return append(b, '\n')
}
