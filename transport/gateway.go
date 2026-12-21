package transport

// The gateway reads the name in the TLS hello and follows its row in the
// name table (routes.go). When it ends TLS, it sends the host the name too,
// and speaks HTTP/1.1 alone: hosts' names share its certificate and its
// address, so a browser would send its HTTP/2 requests for any of them on a
// connection made for one, to that one's host, honest or not.
//
// It keeps nothing and logs nothing of a connection, not even its address.

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
)

// ValidHost is a host's name: 8 to 32 of a-z and 0-9.
func ValidHost(h string) bool {
	return len(h) >= 8 && len(h) <= 32 && strings.Trim(h, nameLetters) == ""
}

// edgeProtos is all TLS the gateway ends speaks (above).
var edgeProtos = []string{"http/1.1"}

// hello is how long a caller has to say which name it wants, and opening how
// long everything after that has until the stream is open.
const (
	hello   = 10 * time.Second
	opening = 10 * time.Second
)

// A vanished peer cannot send EOF. Bound the lifetime of either direction
// even when the surviving peer continues to write.
const streamLifetime = 12 * time.Hour

// rest is how long a host has for what it still sends once the caller has said
// all it will.
const rest = 5 * time.Second

// atOnce is how many connections a gateway holds unless it is told otherwise.
const atOnce = 16384

// GatewayConf is what a gateway routes.
type GatewayConf struct {
	Routes map[string]string // fixed names, lower-case: name -> host; TLS passes through
	// Edge: fixed names whose TLS ends here, with Cert (one for *.parent), for
	// pages anyone opens with no install: what they send goes on as it came.
	Edge map[string]string
	// Local: fixed names this gateway answers itself, with Cert: name -> what
	// answers.
	Local map[string]http.Handler
	// Zone: random names under it. A sealed one (<random>.<host>.zone) passes
	// through unread to end at its host; an old one-label one ends here.
	Zone string
	// ConnZone names endpoints one label under a public TLS wildcard.
	// Legacy gateways serve them on the data channel.
	ConnZone string
	// Control serves ConnZone alone on pinned streams. No data channel
	// permission is required. Routes, Edge, Zone and Local are ignored.
	Control bool
	// ClientCertificate authenticates this gateway to hosts on pinned
	// streams. Never present it on the public listener.
	ClientCertificate *tls.Certificate
	// Cert is the zone's certificate (one for *.zone), as the caller's hello
	// asks for it.
	Cert func(*tls.ClientHelloInfo) (*tls.Certificate, error)
	// Most is how many connections it holds at once, 16384 when zero. One more
	// is closed at once.
	Most int
}

// Gateway passes each caller that connects to ln to the host its name routes
// to, until ctx ends. It returns once the last of them is closed, or at once
// for a fixed name that could never be followed.
func Gateway(ctx context.Context, ln net.Listener, nc *nats.Conn, conf GatewayConf) error {
	if err := conf.check(); err != nil {
		return err
	}
	table := conf.nameTable()
	var tc *tls.Config
	if conf.Cert != nil {
		tc = &tls.Config{GetCertificate: conf.Cert, MinVersion: tls.VersionTLS12, NextProtos: edgeProtos}
	}
	ctx, cancel := context.WithCancel(ctx)
	var open sync.WaitGroup
	defer open.Wait()
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	most := conf.Most
	if most <= 0 {
		most = atOnce
	}
	slots := make(chan struct{}, most)
	var wait time.Duration
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			// One that failed (out of files, or aborted before it was taken) stops no other: try again, soon.
			wait = min(max(2*wait, 5*time.Millisecond), time.Second)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(wait):
			}
			continue
		}
		wait = 0
		select {
		case slots <- struct{}{}:
			open.Go(func() {
				defer func() { <-slots }()
				forward(ctx, c, nc, table, tc, conf)
			})
		default:
			_ = c.Close()
		}
	}
}

// forward reads the caller's TLS hello for its name, opens a stream to the host,
// and copies both ways until either end closes.
func forward(ctx context.Context, c net.Conn, nc *nats.Conn, table nameTable, tc *tls.Config, conf GatewayConf) {
	defer func() { _ = c.Close() }()
	_ = c.SetReadDeadline(time.Now().Add(hello))
	name, read := serverName(ctx, c)
	r := table.lookup(name)
	if r.kind == "" || r.kind != passTunnel && tc == nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	ctx, gone := context.WithTimeout(ctx, streamLifetime) // ends as the connection closes, too
	defer gone()
	octx, cancel := context.WithTimeout(ctx, opening)
	defer cancel()
	dev := c
	if r.kind != passTunnel {
		s := tls.Server(replay{c, io.MultiReader(bytes.NewReader(read), c), gone}, tc)
		if s.HandshakeContext(octx) != nil {
			return
		}
		dev = s
	}
	var t net.Conn
	var err error
	switch r.kind {
	case passTunnel:
		t, err = Dial(octx, nc, r.host, read)
	case endTunnel:
		t, err = DialName(octx, nc, r.host, r.name)
	case pinControl:
		t, err = dialControl(octx, nc, r.host, r.name, conf.ClientCertificate)
	case endLocal:
		serveOne(ctx, dev, conf.Local[r.name])
		return
	}
	if err != nil {
		// Pages on the data channel know a host that is disconnected by the connection
		// that fails, so a status would be read as the host's own.
		if r.kind == pinControl {
			serveOne(ctx, dev, unopened(err))
		}
		return
	}
	bridge(ctx, c, dev, t)
}

// unopened answers for a host whose stream didn't open. The status alone says
// what happened: the host isn't at the hub (503), didn't answer in time (504),
// or refused, or isn't the one its name was made from (502).
func unopened(err error) http.Handler {
	status := http.StatusBadGateway
	switch {
	case errors.Is(err, ErrNoHost):
		status = http.StatusServiceUnavailable
	case errors.Is(err, context.DeadlineExceeded):
		status = http.StatusGatewayTimeout
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Connection", "close")
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, http.StatusText(status), status)
	})
}

// bridge copies both ways between dev, which is c or the TLS on it, and t until
// the host's end closes, the caller's has for a while or ctx ends. The
// caller's end is passed on where t can end one way. Then both
// ends are closed. c is reset unless the host's end was in order: many callers
// take a TLS connection that closes without its alert for one that ended, so
// an answer cut short could pass for the whole.
func bridge(ctx context.Context, c, dev, t net.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var copies sync.WaitGroup
	copies.Go(func() {
		defer cancel()
		if _, err := io.Copy(t, dev); err == nil {
			// Where the TLS to the host is ours, the host receives the end too,
			// so a connection the caller has left ends at once.
			if w, ok := t.(interface{ CloseWrite() error }); ok {
				_ = w.CloseWrite()
			}
			select {
			case <-ctx.Done():
			case <-time.After(rest):
			}
		}
	})
	var whole atomic.Bool
	copies.Go(func() {
		defer cancel()
		_, err := io.Copy(dev, t)
		whole.Store(err == nil)
	})
	<-ctx.Done()
	if !whole.Load() {
		if l, ok := c.(interface{ SetLinger(int) error }); ok {
			_ = l.SetLinger(0)
		}
		_ = c.Close()
	}
	_ = t.Close()
	_ = dev.Close()
	copies.Wait()
}

// errPeeked stops the handshake once the hello is read.
var errPeeked = errors.New("peeked")

// serverName is the name in the TLS hello c starts with, and the bytes read
// for it, to be passed on as they came. Go's own TLS reads the hello (within
// c's read deadline); nothing is answered.
func serverName(ctx context.Context, c net.Conn) (string, []byte) {
	var read bytes.Buffer
	var name string
	_ = tls.Server(peek{c, io.TeeReader(c, &read)}, &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
			name = h.ServerName
			return nil, errPeeked
		},
	}).HandshakeContext(ctx)
	return name, read.Bytes()
}

// replay reads the hello already read, then the rest: the gateway's own TLS
// for a name of its zone.
type replay struct {
	net.Conn
	r    io.Reader
	gone func() // told as it closes
}

func (p replay) Read(b []byte) (int, error) { return p.r.Read(b) }

func (p replay) Close() error {
	defer p.gone()
	return p.Conn.Close()
}

// peek silences TLS alerts but preserves Close so HandshakeContext can interrupt a pending read.
type peek struct {
	net.Conn
	r io.Reader
}

func (p peek) Read(b []byte) (int, error)     { return p.r.Read(b) }
func (peek) Write([]byte) (int, error)        { return 0, io.ErrClosedPipe }
func (peek) SetDeadline(time.Time) error      { return nil }
func (peek) SetWriteDeadline(time.Time) error { return nil }

// CertFiles is a zone's certificate from its files (PEM), read again once a
// minute at most when they changed: whatever renews them (an ACME client of
// the operator's) needs no restart. Until the first read works, no handshake
// does.
func CertFiles(certFile, keyFile string) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	var (
		mu      sync.Mutex
		cert    *tls.Certificate
		mod     time.Time
		checked time.Time
	)
	return func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if cert != nil && time.Since(checked) < time.Minute {
			return cert, nil
		}
		checked = time.Now()
		fi, err := os.Stat(certFile)
		if err == nil && (cert == nil || !fi.ModTime().Equal(mod)) {
			var c tls.Certificate
			if c, err = tls.LoadX509KeyPair(certFile, keyFile); err == nil {
				cert, mod = &c, fi.ModTime()
			}
		}
		if cert == nil {
			return nil, err
		}
		return cert, nil // or, while a renewal is half written, the one before, until it is whole
	}
}
