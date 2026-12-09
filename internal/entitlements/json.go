package entitlements

import (
	"bytes"
	"encoding/json"
)

//go:generate go run gen.go

// JSONPath is where the web apps' copy of the catalog is, from the repository's root: what the pricing page, its
// estimator and the plan choice on a new workspace read (web/config/pricing.ts).
const JSONPath = "web/config/pricing.json"

// JSON is the web apps' copy of the catalog (JSONPath), written by go generate, which a test keeps in step with
// Catalog.
func JSON() []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Generated string `json:"generated"`
		Catalog   any    `json:"catalog"`
	}{"by go generate ./internal/entitlements, from internal/entitlements/catalog.go: change it there, never here",
		Catalog}); err != nil {
		panic(err) // plain data: it always encodes
	}
	return buf.Bytes()
}
