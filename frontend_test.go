package indre

import (
	"io"
	"net/http"
	"testing"
)

func testFrontend() Frontend {
	return Frontend{
		Home: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				_, _ = io.WriteString(w, "test home")
				return
			}
			_, _ = io.WriteString(w, "test asset")
		}),
		Rooms: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, "test rooms client")
		}),
		Device: testDevicePage,
	}
}

func TestFrontendIsolation(t *testing.T) {
	e := newShell(t)
	for _, p := range []string{"/", "/shell/", "/shell/js/shell.js"} {
		if res, _ := e.do("GET", p, "", e.as("demo", nil)); res.StatusCode != http.StatusNotFound {
			t.Errorf("app could reach home at %s: %d", p, res.StatusCode)
		}
	}
}
