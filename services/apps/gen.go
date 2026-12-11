//go:build ignore

// gen writes the web apps' copy of the official catalog (apps.CatalogPath), and the code owners written from each
// app's parts (apps.CodeOwnersPath): go generate ./services/apps.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/flagon-io/harbinger/services/apps"
)

func main() {
	// go generate runs this in services/apps: the repository's root is two up.
	for path, b := range map[string][]byte{apps.CatalogPath: apps.CatalogJSON(), apps.RoadmapPath: apps.RoadmapJSON(),
		apps.CodeOwnersPath: apps.CodeOwners()} {
		if err := os.WriteFile(filepath.Join("..", "..", filepath.FromSlash(path)), b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
