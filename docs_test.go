// Package indre_test checks what holds for the whole repository.
package indre_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

var (
	outside = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://|\]\(//|\bwww\.|\bmailto:`)
	link    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	named   = regexp.MustCompile("`([a-z0-9_.]+(?:_test\\.go|\\.test\\.mjs))`")
)

// Each part has one description (D3, S7), whose links lead somewhere and
// inside the repository (D13), and whose proofs exist (D6). Only the root has
// working rules, and its README.md is a short map.
func TestDescriptions(t *testing.T) {
	repo := os.DirFS(".")
	there := func(file string) bool {
		_, err := fs.Stat(repo, file)
		return err == nil
	}
	code := map[string]bool{}
	err := fs.WalkDir(repo, ".", func(file string, d fs.DirEntry, err error) error {
		dir, name := path.Dir(file), path.Base(file)
		switch {
		case err != nil:
			return err
		case d.IsDir() && file != "." && strings.HasPrefix(name, "."):
			return fs.SkipDir
		case path.Ext(name) == ".go":
			code[dir] = true
		case name == "CLAUDE.md", name == "AGENTS.md" && dir != ".":
			t.Errorf("%s: a folder has one description, its README.md", file)
		case path.Ext(name) == ".md":
			b, err := fs.ReadFile(repo, file)
			if err != nil {
				return err
			}
			if m := outside.Find(b); m != nil {
				t.Errorf("%s links outside the repository: %s", file, m) // D13
			}
			if n := strings.Count(string(b), "\n"); dir == "." && n > 100 {
				t.Errorf("%s has %d lines, and 100 is the most", file, n)
			}
			var to []string
			for _, m := range link.FindAllStringSubmatch(string(b), -1) {
				if u, err := url.Parse(m[1]); err == nil && !u.IsAbs() && u.Path != "" {
					to = append(to, u.Path)
				}
			}
			for _, m := range named.FindAllStringSubmatch(string(b), -1) {
				to = append(to, m[1])
			}
			for _, p := range to {
				if !there(path.Join(dir, p)) {
					t.Errorf("%s names %s, which isn't there", file, p)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir := range code {
		if !there(path.Join(dir, "README.md")) {
			t.Errorf("%s has code and no description", dir)
		}
	}
}

// Dependencies point one way: never to what is built on this (L3).
func TestNeverImportsYtre(t *testing.T) {
	for _, file := range []string{"go.mod", "go.sum"} {
		b, err := fs.ReadFile(os.DirFS("."), file)
		if err != nil {
			t.Fatal(err)
		}
		for _, above := range []string{"matapao/ytre", "matapao/webapps-shell"} {
			if strings.Contains(string(b), above) {
				t.Errorf("%s depends on %s", file, above)
			}
		}
	}
}

// In every package's code, a TLS setting written here names 1.2 or 1.3 as
// the oldest version, and nothing runs before the host asks: no init, and no
// package variable made by a call that could open a connection.
func TestEveryPackage(t *testing.T) {
	connects := map[string]bool{"net": true, "net/http": true, "crypto/tls": true,
		"github.com/nats-io/nats.go": true, "github.com/nats-io/nats-server/v2/server": true}
	err := fs.WalkDir(os.DirFS("."), ".", func(file string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && file != "." && strings.HasPrefix(d.Name(), "."):
			return fs.SkipDir
		case d.IsDir() || path.Ext(file) != ".go" || strings.HasSuffix(file, "_test.go"):
			return nil
		}
		set := token.NewFileSet()
		tree, err := parser.ParseFile(set, file, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		from := map[string]string{}
		for _, i := range tree.Imports {
			p := strings.Trim(i.Path.Value, `"`)
			name := strings.TrimSuffix(path.Base(p), ".go") // as nats.go's is nats
			if i.Name != nil {
				name = i.Name.Name
			}
			from[name] = p
		}
		pkgOf := func(e ast.Expr) (string, string) {
			if sel, ok := e.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok {
					return from[x.Name], sel.Sel.Name
				}
			}
			return "", ""
		}
		for _, decl := range tree.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil && decl.Name.Name == "init" {
					t.Errorf("%s: an init runs before the host asks", set.Position(decl.Pos()))
				}
			case *ast.GenDecl:
				if decl.Tok != token.VAR {
					continue
				}
				ast.Inspect(decl, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						if p, _ := pkgOf(call.Fun); connects[p] {
							t.Errorf("%s: a package variable calls into %s", set.Position(call.Pos()), p)
						}
					}
					return true
				})
			}
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if p, name := pkgOf(lit.Type); p != "crypto/tls" || name != "Config" {
				return true
			}
			for _, el := range lit.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "MinVersion" {
						if p, v := pkgOf(kv.Value); p == "crypto/tls" && (v == "VersionTLS12" || v == "VersionTLS13") {
							return true
						}
					}
				}
			}
			t.Errorf("%s: a TLS setting without 1.2 or 1.3 as its oldest version", set.Position(lit.Pos()))
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
