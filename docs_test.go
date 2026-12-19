// Package indre_test checks what holds for the whole repository.
package indre_test

import (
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
