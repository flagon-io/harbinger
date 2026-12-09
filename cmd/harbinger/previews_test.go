package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/mail"
)

// Every email a hosted service sends has a preview in its gallery. A service builds each message in a function of
// its own returning a mail.Message, never inline beside a send, and its EmailPreviews calls every one of them; so a
// new email shows up in the gallery, or this fails.
func TestEveryEmailHasAPreview(t *testing.T) {
	t.Parallel()
	for _, svc := range hosted() {
		builders, previewed, inline := mailBuilders(t, filepath.Join("..", "..", "services", svc.Name()))
		for _, pos := range inline {
			t.Errorf("%s: a mail.Message built outside a function returning one: build it in one, and preview it", pos)
		}
		if len(builders) == 0 {
			continue
		}
		p, ok := svc.(mail.Previewer)
		if !ok {
			t.Errorf("%s sends email (%v) but has no EmailPreviews (mail.Previewer)", svc.Name(), builders)
			continue
		}
		if err := mail.Check(p.EmailPreviews()); err != nil {
			t.Errorf("%s: %v", svc.Name(), err)
		}
		for _, b := range builders {
			if !previewed[b] {
				t.Errorf("%s: %s builds an email that EmailPreviews never calls: add its preview", svc.Name(), b)
			}
		}
	}
}

// Every email has both parts, a plain text and an HTML, and every link and image in its HTML is absolute and https,
// on www or the app (the previews' layout is production's): www's wordmark and home, the app's buttons.
func TestEveryEmailHasBothParts(t *testing.T) {
	t.Parallel()
	link := regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	for _, svc := range hosted() {
		p, ok := svc.(mail.Previewer)
		if !ok {
			continue
		}
		for _, pv := range p.EmailPreviews() {
			name := svc.Name() + "/" + pv.ID
			if pv.Message.Text == "" || !strings.HasPrefix(pv.Message.HTML, "<!DOCTYPE html>") {
				t.Errorf("%s: want a text and an HTML part", name)
				continue
			}
			for _, l := range link.FindAllStringSubmatch(pv.Message.HTML, -1) {
				if !strings.HasPrefix(l[1], "https://useharbinger.com/") &&
					!strings.HasPrefix(l[1], "https://app.useharbinger.com/") {
					t.Errorf("%s links %q: want an absolute https link to www or the app", name, l[1])
				}
			}
		}
	}
}

// mailBuilders reads a service's Go files, tests aside: the functions returning a mail.Message, the functions its
// EmailPreviews calls, and where a mail.Message is built anywhere else.
func mailBuilders(t *testing.T, dir string) (builders []string, previewed map[string]bool, inline []string) {
	t.Helper()
	previewed = map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			switch {
			case fn.Name.Name == "EmailPreviews":
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						switch fun := call.Fun.(type) {
						case *ast.Ident: // codeMessage(...)
							previewed[fun.Name] = true
						case *ast.SelectorExpr: // s.inviteMessage(...)
							previewed[fun.Sel.Name] = true
						}
					}
					return true
				})
			case returnsMessage(fn):
				builders = append(builders, fn.Name.Name)
			default:
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if lit, ok := n.(*ast.CompositeLit); ok && isMessage(lit.Type) {
						inline = append(inline, fset.Position(lit.Pos()).String())
					}
					return true
				})
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return builders, previewed, inline
}

func returnsMessage(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil {
		return false
	}
	for _, r := range fn.Type.Results.List {
		if isMessage(r.Type) {
			return true
		}
	}
	return false
}

func isMessage(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "mail" && sel.Sel.Name == "Message"
}
