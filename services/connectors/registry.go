package connectors

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
)

//go:generate go run gen.go

// RegistryPath is where the web apps' copy of the registry is, from the repository's root: every connector the binary
// has but the test ones, as the public site and an app's page name them, with whether each is built. The catalog's
// apps name the connectors a workspace can use meanwhile by slug (services/apps' Meanwhile), and their test checks
// each against this copy, which go generate writes and a test keeps current.
const RegistryPath = "web/config/connectors.json"

// Listed is a connector as the web apps' copy names it: what it is, what it's for and whether it's built. Whether it's
// available on a server is that server's to say (GET /workspaces/{workspaceId}/connectors).
type Listed struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Owners      []string `json:"owners"`
	Planned     bool     `json:"planned"`
	Description string   `json:"description"`
}

// RegistryJSON is the web apps' copy of the registry (RegistryPath).
func RegistryJSON() []byte {
	all := slices.Concat(catalog, planned)
	out := make([]Listed, 0, len(all))
	for _, c := range all {
		out = append(out, Listed{Slug: c.Slug, Name: c.Name, Category: c.Category, Owners: c.Owners,
			Planned: c.Planned, Description: c.Description})
	}
	b, err := json.Marshal(struct {
		Generated  string   `json:"generated"`
		Connectors []Listed `json:"connectors"`
	}{"by go generate ./services/connectors, from services/connectors' registry: change it there, never here", out},
		json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		panic(err) // plain data: it always encodes
	}
	return append(b, '\n')
}
