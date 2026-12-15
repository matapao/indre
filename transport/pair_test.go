package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPairPage(t *testing.T) {
	for _, zone := range []string{"Custom.Private.Test", ""} {
		page := httptest.NewRecorder()
		pairHandler(zone).ServeHTTP(page, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		if page.Code != 200 || !strings.Contains(page.Body.String(), `data-zone="`+strings.ToLower(zone)+`"`) ||
			page.Header().Get("Referrer-Policy") != "no-referrer" || page.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("pairing page lost its zone or privacy headers for %q", zone)
		}
	}
}

func TestPairScript(t *testing.T) {
	script := httptest.NewRecorder()
	pairHandler("").ServeHTTP(script, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pair.js", nil))
	source, err := pairFiles.ReadFile("pair.js")
	if err != nil || script.Code != 200 || script.Header().Get("Content-Type") != "text/javascript" ||
		script.Header().Get("X-Content-Type-Options") != "nosniff" || script.Body.String() != string(source) {
		t.Fatal("pairing must serve only the embedded script as JavaScript")
	}
}
