//go:build ignore

// gen writes the web apps' copy of the catalog (entitlements.JSONPath): go generate ./internal/entitlements.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/flagon-io/harbinger/internal/entitlements"
)

func main() {
	// go generate runs this in internal/entitlements: the repository's root is two up.
	path := filepath.Join("..", "..", filepath.FromSlash(entitlements.JSONPath))
	if err := os.WriteFile(path, entitlements.JSON(), 0o644); err != nil {
		log.Fatal(err)
	}
}
