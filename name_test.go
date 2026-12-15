package indre

import (
	"errors"
	"strings"
	"testing"
)

// A name is what a file's name may be on each system, on one line.
func TestCheckName(t *testing.T) {
	for in, want := range map[string]string{"  Kontoret på Sogn ": "Kontoret på Sogn", "WebApps": "WebApps", "Robot 2": "Robot 2"} {
		if got, err := CheckName(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "   ", "a/b", `a\b`, "a:b", "a\nb", ".hidden", "end.", "a|b", strings.Repeat("x", 61)} {
		if _, err := CheckName(in); err == nil {
			t.Errorf("%q was taken", in)
		}
	}
}

func TestNamePersistence(t *testing.T) {
	data := t.TempDir()
	n := newNamer(data)
	var applied []string
	n.apply = func(name string) error {
		applied = append(applied, name)
		return nil
	}
	if err := n.Apply(); err != nil || len(applied) != 0 {
		t.Fatalf("applied an unchosen name: %v %v", applied, err)
	}
	// A profile also works without a desktop. A later startup can use
	// the name chosen during that session.
	if err := newNamer(data).Set("Kontoret"); err != nil {
		t.Fatal(err)
	}
	if err := n.Apply(); err != nil || len(applied) != 1 || applied[0] != "Kontoret" {
		t.Fatalf("startup: %v %v", applied, err)
	}
}

// The person names the shell; an app can't, nor read its name.
func TestShellName(t *testing.T) {
	e := newShell(t)
	e.s.namer.mu.Lock()
	e.s.namer.apply = func(name string) error {
		if saved := newNamer(e.data).Name(); name != "Kontoret" || saved != name {
			t.Errorf("applied %q with %q saved", name, saved)
		}
		return errors.New("cannot rename launcher")
	}
	e.s.namer.mu.Unlock()
	if res, b := e.do("GET", "/shell/name", "", nil); res.StatusCode != 200 || b != `{"name":"WebApps","named":false}`+"\n" {
		t.Fatalf("name: %d %q", res.StatusCode, b)
	}
	if res, b := e.do("PUT", "/shell/name", `{"name":"a/b"}`, nil); res.StatusCode != 422 || !strings.Contains(b, "can't have") {
		t.Fatalf("a name with a slash: %d %s", res.StatusCode, b)
	}
	if res, b := e.do("PUT", "/shell/name", `{"name":" Kontoret "}`, nil); res.StatusCode != 200 || !strings.Contains(b, `"Kontoret"`) || !strings.Contains(b, `"error":"cannot rename launcher"`) {
		t.Fatalf("named: %d %s", res.StatusCode, b)
	}
	if e.s.namer.Name() != "Kontoret" || !e.s.namer.Named() {
		t.Fatal("the name isn't kept")
	}
	app := map[string]string{"Authorization": "Bearer " + e.s.appToken("demo"), "Host": strings.TrimPrefix(e.s.appOrigin("demo"), "http://")}
	for _, m := range []string{"GET", "PUT"} {
		if res, _ := e.do(m, "/shell/name", `{"name":"Mine"}`, app); res.StatusCode != 404 {
			t.Fatalf("an app's %s: %d", m, res.StatusCode)
		}
	}
	if e.s.namer.Name() != "Kontoret" {
		t.Fatal("an app named it")
	}
}

// An app's folder is one plain name, never a path.
func TestFolderNames(t *testing.T) {
	s := &shell{data: t.TempDir()}
	for _, name := range []string{"goal-1", "Mappe på Sogn", "a.b"} {
		if _, err := s.folder("demo", name, true); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "a\x00b", strings.Repeat("x", 129)} {
		if _, err := s.folder("demo", name, false); err == nil {
			t.Errorf("%q was taken", name)
		}
	}
	if _, err := s.folder("../x", "goal-1", false); err == nil {
		t.Error("an app that isn't one")
	}
}
