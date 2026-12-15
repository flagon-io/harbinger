package service_test

import (
	"go/ast"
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

// The platform's ways across workspaces stay the platform's: only internal/outbox, internal/events and internal/jobs
// act as a service's worker (database.AsWorker), whose transaction the platform tables' policies let read every
// workspace's rows; and only internal/events empties a partition of the log (TRUNCATE), which row-level security
// doesn't cover. Their tests, and internal/database's own, may too.
func TestWorkerCallers(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	worker := map[string]bool{"internal/database": true, "internal/outbox": true, "internal/events": true,
		"internal/jobs": true}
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
		dir := filepath.ToSlash(filepath.Dir(rel))
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if n.Sel.Name == "AsWorker" && !worker[dir] {
					t.Errorf("%s calls AsWorker: only internal/outbox, internal/events and internal/jobs act as a "+
						"service's worker", rel)
				}
			case *ast.BasicLit:
				if n.Kind == token.STRING && truncate.MatchString(n.Value) && dir != "internal/events" &&
					!strings.HasSuffix(rel, "_test.go") {
					t.Errorf("%s truncates a table: only internal/events empties a partition of the log", rel)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// truncate is a statement truncating a table, which row-level security doesn't cover.
var truncate = regexp.MustCompile(`(?i)\bTRUNCATE\s+(TABLE\s+)?[a-z_"]`)

// systemCallers are the files that act as the system in a workspace (access.AsSystem), reaching every record past the
// record level: work nobody asked for, an event's handler, a job, a sweep. Each is listed here, by its path, so adding
// one is a reviewed change; a request's handler never belongs here.
var systemCallers = map[string]bool{
	"internal/purge/purge.go": true, // a deleted workspace's rows, every one
}

// Only the listed files act as the system (access.AsSystem); tests may too.
func TestSystemCallers(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "web" || strings.HasPrefix(d.Name(), ".")) && path != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/access/") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "AsSystem" && !systemCallers[rel] {
				t.Errorf("%s acts as the system (access.AsSystem): list it in systemCallers if it's work nobody "+
					"asked for, never a request's handler", rel)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
