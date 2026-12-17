package transport

// The pairing page: what a device opens first from a pairing code's QR, before
// it trusts its shell. The gateway serves it itself, under a name its own
// certificate covers. The shell's root and the pairing link travel in the
// address's fragment, which the browser never sends: the page shows the
// root's fingerprint (the person checks it against the shell's), offers it to
// install, and goes on to the pairing link, which is the shell's own TLS. It
// offers a root only as one that vouches for the shell the link goes to alone:
// a critical name constraint to that host's names, and no IP address. Any
// other would be trusted for every site, whatever a link that came with it.

import (
	"context"
	"embed"
	"html/template"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed pair.html pair.js
var pairFiles embed.FS

var pairPage = template.Must(template.ParseFS(pairFiles, "pair.html"))

// servePair serves the page on c, the TLS the gateway ended for it.
func servePair(ctx context.Context, c net.Conn, zone string) {
	l := &oneConn{c: c, done: make(chan struct{})}
	srv := &http.Server{Handler: pairHandler(zone), ReadHeaderTimeout: hello, IdleTimeout: time.Minute,
		ConnState: func(_ net.Conn, st http.ConnState) {
			if st == http.StateClosed || st == http.StateHijacked {
				l.end()
			}
		}}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	_ = srv.Serve(l)
}

func pairHandler(zone string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		switch r.URL.Path {
		case "/":
			h.Set("Content-Type", "text/html; charset=utf-8")
			_ = pairPage.Execute(w, strings.ToLower(zone))
		case "/pair.js":
			h.Set("Content-Type", "text/javascript")
			http.ServeFileFS(w, r, pairFiles, "pair.js")
		default:
			http.NotFound(w, r)
		}
	})
}

// oneConn is a listener of one connection.
type oneConn struct {
	c    net.Conn
	once sync.Once
	took bool
	mu   sync.Mutex
	done chan struct{}
}

func (l *oneConn) Accept() (net.Conn, error) {
	l.mu.Lock()
	if !l.took {
		l.took = true
		l.mu.Unlock()
		return l.c, nil
	}
	l.mu.Unlock()
	<-l.done
	return nil, net.ErrClosed
}

func (l *oneConn) end()           { l.once.Do(func() { close(l.done) }) }
func (l *oneConn) Close() error   { l.end(); return nil }
func (l *oneConn) Addr() net.Addr { return addr("pair") }
