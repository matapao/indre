package indre

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// fileName is what a file's name may be on every system the shell runs on.
var fileName = regexp.MustCompile(`^[^/\\:*?"<>|\p{Cc}]+$`)

// DefaultName is the shell's name until the person names it.
const DefaultName = "WebApps"

// Each profile keeps its own name. Serialize desktop updates because a
// rename can move the installed program.
type namer struct {
	mu    sync.Mutex
	data  string
	apply func(string) error
}

func newNamer(data string) *namer {
	return &namer{data: data}
}

// CheckName trims a display name and checks that it can be used as a
// file name on every supported system.
func CheckName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("the name is empty")
	}
	if utf8.RuneCountInString(name) > 60 {
		return "", errors.New("the name is longer than 60 characters")
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return "", errors.New("the name starts or ends with a dot")
	}
	if !fileName.MatchString(name) {
		return "", errors.New(`the name has / \ : * ? " < > | or a control character, which a file's name can't have`)
	}
	return name, nil
}

// Name is the shell's name, as the person named it.
func (n *namer) Name() string {
	b, err := os.ReadFile(filepath.Join(n.data, "name"))
	if err != nil {
		return DefaultName
	}
	if name, err := CheckName(string(b)); err == nil {
		return name
	}
	return DefaultName
}

// Named says whether the person has named it, even WebApps.
func (n *namer) Named() bool {
	return exists(filepath.Join(n.data, "name"))
}

// Set saves a validated name before applying it to the desktop. A desktop
// error leaves the new name available for the next startup.
func (n *namer) Set(name string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := writeAtomic(filepath.Join(n.data, "name"), []byte(name+"\n")); err != nil {
		return err
	}
	if n.apply == nil {
		return nil
	}
	return n.apply(name)
}

// Apply restores the name at startup if the person has chosen one.
func (n *namer) Apply() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.apply == nil || !n.Named() {
		return nil
	}
	return n.apply(n.Name())
}

// nameRoutes: the person's alone, never an app's.
func (s *shell) nameRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shell/name", s.personal(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"name": s.namer.Name(), "named": s.namer.Named()})
	}))
	mux.HandleFunc("PUT /shell/name", s.personal(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !readObject(w, r, 4<<10, &body) {
			return
		}
		name, err := CheckName(body.Name)
		if err != nil {
			writeJSON(w, 422, map[string]any{"error": err.Error()})
			return
		}
		// The name is kept even when its icon on the computer can't take it (an app only an administrator
		// renames): the person is told why.
		answer := map[string]any{"name": name}
		if err := s.namer.Set(name); err != nil {
			answer["error"] = err.Error()
		}
		writeJSON(w, 200, answer)
	}))
}
