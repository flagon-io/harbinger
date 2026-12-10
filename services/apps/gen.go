//go:build ignore

// gen writes the web apps' copy of the official catalog (apps.CatalogPath): go generate ./services/apps.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/flagon-io/harbinger/services/apps"
)

func main() {
	// go generate runs this in services/apps: the repository's root is two up.
	path := filepath.Join("..", "..", filepath.FromSlash(apps.CatalogPath))
	if err := os.WriteFile(path, apps.CatalogJSON(), 0o644); err != nil {
		log.Fatal(err)
	}
}
