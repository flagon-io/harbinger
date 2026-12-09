package service_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/flagon-io/harbinger/"

// clientDir matches a file of a service's client package.
var clientDir = regexp.MustCompile(`^services/[^/]+/client/[^/]+$`)

// The modular monolith's boundaries, checked on every change: a service never imports another service (it reaches
// one only through its API or events), and the platform under internal/ never imports a service. Only cmd/ wires
// services together.
//
// The one thing of another service's a service may import is its client (services/<name>/client): HTTP against that
// service's contract, which itself imports nothing from services/, so it can't reach past the contract into the
// service's Go package. Its tests may: they run it against the service it speaks to.
func TestBoundaries(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "web" || strings.HasPrefix(d.Name(), ".")) && path != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			pkg, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(pkg, module+"services/") {
				continue
			}
			target, _, _ := strings.Cut(strings.TrimPrefix(pkg, module+"services/"), "/")
			isClient := pkg == module+"services/"+target+"/client"
			switch {
			case strings.HasPrefix(rel, "internal/"):
				t.Errorf("%s imports %s: the platform never imports a service", rel, pkg)
			case clientDir.MatchString(rel) && !strings.HasSuffix(rel, "_test.go"):
				t.Errorf("%s imports %s: a client speaks HTTP alone, importing nothing from services/", rel, pkg)
			case strings.HasPrefix(rel, "services/") && isClient:
				// another service's client: its contract, over HTTP
			case strings.HasPrefix(rel, "services/"):
				if own, _, _ := strings.Cut(strings.TrimPrefix(rel, "services/"), "/"); own != target {
					t.Errorf("%s imports %s: a service never imports another", rel, pkg)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
