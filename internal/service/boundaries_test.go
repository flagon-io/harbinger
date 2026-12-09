package service_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/flagon-io/harbinger/"

// The modular monolith's boundaries, checked on every change: a service never imports another service (it reaches
// one only through its API or events), and the platform under internal/ never imports a service. Only cmd/ wires
// services together.
func TestBoundaries(t *testing.T) {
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
			target := strings.SplitN(strings.TrimPrefix(pkg, module+"services/"), "/", 2)[0]
			switch {
			case strings.HasPrefix(rel, "internal/"):
				t.Errorf("%s imports %s: the platform never imports a service", rel, pkg)
			case strings.HasPrefix(rel, "services/"):
				if own := strings.SplitN(strings.TrimPrefix(rel, "services/"), "/", 2)[0]; own != target {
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
