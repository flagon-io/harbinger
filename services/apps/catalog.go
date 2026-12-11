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

// ConnectorsPath is where the web apps' copy of the connectors' registry is, from the repository's root: written by
// the connectors service's go generate, and read here only to check that every connector an app names is there.
const ConnectorsPath = "web/config/connectors.json"

// AppStatus is how far along an app is, in three stages: planned, then in development, then available. Only one of
// Harbinger's own apps past planned is installed (docs/engineering/marketplace.md#built-so-far).
type AppStatus string

// The statuses.
const (
	// Planned is designed and not built: it does nothing yet. It's listed, so a workspace sees what's coming, and never
	// installed; a foundation app that's planned isn't on in any workspace.
	Planned AppStatus = "planned"
	// InDevelopment works once installed, its services and pages real, with more still to come.
	InDevelopment AppStatus = "in-development"
	// Available is finished: it does everything its listing says.
	Available AppStatus = "available"
)

// Tier is what an entry in the catalog is to a workspace (docs/product/core-and-apps.md#three-kinds-of-thing): part
// of the core, a foundation app, or an app a workspace installs.
type Tier string

// The tiers.
const (
	// Core is the platform's own: every workspace has it, always on, never installed or removed. It's in the catalog
	// so the site can say what a business gets, never in the registry.
	Core Tier = "core"
	// Foundation is a first-party app every workspace has, never installed: what other apps build on. It's in the
	// registry (FirstParty), so an app can require it, and it's always installed.
	Foundation Tier = "foundation"
	// Installable is a first-party app a workspace installs, from the registry, when it needs it.
	Installable Tier = "app"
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
	Tier    Tier      `json:"tier"`
	// Description is what it does, in a paragraph, and Meanwhile the connectors a workspace can use until it's
	// finished, by their slugs in the connectors' registry (ConnectorsPath): what does its job until it's built, or
	// works beside it while it's in development (roadmap.go). Both are in the web apps' copy of the roadmap
	// (RoadmapPath), not the catalog's, which client code on every workspace page carries.
	Description string   `json:"-"`
	Meanwhile   []string `json:"-"`
	// Services, Paths and Team are what of the repository is the app's, and who owns it (owners.go): the services
	// under services/ it's made of, anything else that's only its own (its docs, an image of its own), from the root,
	// and the team .github/CODEOWNERS names for all of it, its pages' route group (PagesPath) included. A core entry
	// names none: the core's are CoreParts. None of it is in the web apps' copy.
	Services []string `json:"-"`
	Paths    []string `json:"-"`
	Team     string   `json:"-"`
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
	// Stages are what each status promises, in the words every page uses (roadmap.go), in the roadmap's copy.
	Stages    []Stage      `json:"-"`
	Areas     []Area       `json:"areas"`
	Apps      []CatalogApp `json:"apps"`
	Bundles   []Bundle     `json:"bundles"`
	Questions Questions    `json:"questions"`
	// Sells are the ways a business sells, which an app's listing tags it with (its tags' sells), for the onboarding to
	// match apps to a business.
	Sells []Choice `json:"sells"`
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
