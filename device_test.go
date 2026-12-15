package indre

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The host tests inspect exactly what would reach the renderer.
func testDevicePage(w http.ResponseWriter, _ *http.Request, page DevicePage) {
	writeJSON(w, page.Status, page)
}

func (r *remoteEnv) devicePage(path string) (DevicePage, http.Header) {
	r.t.Helper()
	status, body, headers := r.home("GET", path, "", nil)
	var page DevicePage
	if err := json.Unmarshal([]byte(body), &page); err != nil || page.Status != status {
		r.t.Fatalf("unexpected device response (HTTP %d)", status)
	}
	return page, headers
}

func TestDeviceWithoutRenderer(t *testing.T) {
	rm := &remote{s: &shell{}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	rm.showDevice(w, req, DevicePage{State: DeviceWaiting, Status: http.StatusForbidden,
		Name: "computer", Label: "tablet", Code: "123 456"})
	if w.Code != http.StatusForbidden || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") ||
		w.Body.String() != "Forbidden\n" {
		t.Fatal("a host without a renderer should return only a plain status")
	}
}
