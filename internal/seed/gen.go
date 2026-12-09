//go:build ignore

// gen writes the app's copy of the seeded accounts (seed.JSONPath), for its sign-in menu: go generate ./internal/seed.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/flagon-io/harbinger/internal/seed"
)

func main() {
	// go generate runs this in internal/seed: the repository's root is two up.
	path := filepath.Join("..", "..", filepath.FromSlash(seed.JSONPath))
	if err := os.WriteFile(path, seed.JSON(seed.Accounts), 0o644); err != nil {
		log.Fatal(err)
	}
}
