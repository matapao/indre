package indre

import "net/http"

// Frontend supplies the presentation for one host. The zero value serves
// the APIs and installed apps without any built-in UI or desktop assets.
// Callbacks may run concurrently. Only trusted host code belongs here.
type Frontend struct {
	Home    http.Handler // GET / and /shell/ assets, with the /shell prefix stripped
	Rooms   http.Handler // the app-facing client at /.webapps/rooms.js
	Device  func(http.ResponseWriter, *http.Request, DevicePage)
	Changed http.HandlerFunc                           // render HTTP 409 for a modified locked app
	SignIn  func(w http.ResponseWriter, reason string) // empty reason on success
	NewPage func(name string) string                   // initial index.html for a new app
}

// API routes are more specific than the asset route. An app origin may
// request the rooms client but must never receive the owner's home page.
func (s *shell) frontendRoutes(mux *http.ServeMux) {
	if s.frontend.Rooms != nil {
		mux.Handle("GET "+roomsModule, s.frontend.Rooms)
	}
	if s.frontend.Home == nil {
		return
	}
	home := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if app, known := s.origin(r); !known || app != "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		s.frontend.Home.ServeHTTP(w, r)
	})
	mux.Handle("GET /{$}", home)
	mux.Handle("GET /shell/", http.StripPrefix("/shell", home))
}

func (s *shell) refuseChanged(w http.ResponseWriter, r *http.Request) {
	if render := s.frontend.Changed; render != nil {
		render(w, r)
		return
	}
	http.Error(w, "This app was changed outside WebApps.", http.StatusConflict)
}
