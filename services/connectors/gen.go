//go:build ignore

// gen writes the web apps' copy of the connectors' registry (connectors.RegistryPath): go generate
// ./services/connectors.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/flagon-io/harbinger/services/connectors"
)

func main() {
	// go generate runs this in services/connectors: the repository's root is two up.
	path := filepath.Join("..", "..", filepath.FromSlash(connectors.RegistryPath))
	if err := os.WriteFile(path, connectors.RegistryJSON(), 0o644); err != nil {
		log.Fatal(err)
	}
}
