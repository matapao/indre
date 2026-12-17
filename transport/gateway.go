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
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

// ValidHost is a host's name: 8 to 32 of a-z and 0-9.
func ValidHost(h string) bool {
	return len(h) >= 8 && len(h) <= 32 && strings.Trim(h, nameLetters) == ""
}

// edgeProtos is all TLS the gateway ends speaks (above).
var edgeProtos = []string{"http/1.1"}

// hello is how long a device has to say which name it wants.
const hello = 10 * time.Second

// A vanished peer cannot send EOF. Bound the lifetime of either direction
// even when the surviving peer continues to write.
const streamLifetime = 12 * time.Hour

// GatewayConf is what a gateway routes.
type GatewayConf struct {
	Routes map[string]string // fixed names, lower-case: name -> host; TLS passes through
	// Edge: fixed names whose TLS ends here, with Cert (one for *.parent), for
	// pages anyone opens with no install: what they send goes on as it came.
	Edge map[string]string
	// Pair: a name this gateway answers itself, with Cert: the page a pairing
	// code opens first, which hands the device its shell's own root.
	Pair string
	// Zone: random names under it. A sealed one (<random>.<host>.zone) passes
	// through unread to end at its host; an old one-label one ends here.
	Zone string
	// ConnZone: where AI chats' connectors are named, one label under it,
	// their TLS ended here like an old random name's: a chat in a browser
	// reaches its connector from its provider's servers, which trust public
	// roots alone. With a sealed Zone, its parent, which the public wildcard
	// covers; never the sealed zone itself, which no public CA may issue for.
	ConnZone string
	// Control: this gateway is the control edge: it serves AI chats'
	// connectors alone, the names one label under ConnZone, each on the hub's
	// control channel in TLS pinned to its name (DialControl), and no device's
	// name (Routes, Edge, Zone and Pair are not for it). Its NATS user need be
	// allowed the control channel alone, and a data edge's need not be.
	Control bool
	// Cert is the zone's certificate (one for *.zone), as the device's hello
	// asks for it.
	Cert func(*tls.ClientHelloInfo) (*tls.Certificate, error)
}

// Gateway passes each device that connects to ln to the host its name routes
// to, until ctx ends.
func Gateway(ctx context.Context, ln net.Listener, nc *nats.Conn, conf GatewayConf) error {
	table := conf.nameTable()
	var tc *tls.Config
	if conf.Cert != nil {
		tc = &tls.Config{GetCertificate: conf.Cert, MinVersion: tls.VersionTLS12, NextProtos: edgeProtos}
	}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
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
		go pass(ctx, c, nc, table, tc, conf.Zone)
	}
}

// pass reads the device's TLS hello for its name, opens a stream to the host,
// and copies both ways until either end closes.
func pass(ctx context.Context, c net.Conn, nc *nats.Conn, table nameTable, tc *tls.Config, zone string) {
	defer func() { _ = c.Close() }()
	_ = c.SetReadDeadline(time.Now().Add(hello))
	name, read := serverName(ctx, c)
	r := table.lookup(name)
	if r.kind == "" || r.kind != passTunnel && tc == nil {
		return
	}
	dev := c
	var t net.Conn
	var err error
	if r.kind != passTunnel {
		s := tls.Server(replay{c, io.MultiReader(bytes.NewReader(read), c)}, tc)
		hctx, cancel := context.WithTimeout(ctx, hello)
		err = s.HandshakeContext(hctx)
		// The control edge gives both TLS handshakes one deadline.
		if err == nil && r.kind == pinControl {
			t, err = DialControl(hctx, nc, r.host, r.name)
		}
		cancel()
		if err != nil {
			return
		}
		if r.kind == endLocal {
			servePair(ctx, s, zone)
			return
		}
		dev = s
	}
	_ = c.SetReadDeadline(time.Time{})
	if r.kind != pinControl {
		dctx, cancel := context.WithTimeout(ctx, hello)
		if r.kind == passTunnel {
			t, err = Dial(dctx, nc, r.host, read)
		} else {
			t, err = DialName(dctx, nc, r.host, r.name)
		}
		cancel()
		if err != nil {
			return
		}
	}
	defer func() { _ = t.Close() }()
	bridge(ctx, dev, t, streamLifetime)
}

func bridge(ctx context.Context, dev, t net.Conn, lifetime time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, lifetime)
	defer cancel()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(t, dev); done <- struct{}{} }()
	go func() { _, _ = io.Copy(dev, t); done <- struct{}{} }()
	select {
	case <-done: // either end closed: both go
	case <-ctx.Done(): // the gateway stops, or the stream has lived its lifetime
	}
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
	r io.Reader
}

func (p replay) Read(b []byte) (int, error) { return p.r.Read(b) }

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
