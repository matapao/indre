package transport

// The gateway reads the name in the TLS hello and follows its row in the
// name table (routes.go). When it ends TLS, it sends the host the name too,
// so the host can answer a request for another name over HTTP/2 with 421.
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
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

// ValidHost is a host's name: 8 to 32 of a-z and 0-9.
func ValidHost(h string) bool {
	if len(h) < 8 || len(h) > 32 {
		return false
	}
	for _, r := range h {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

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
		tc = &tls.Config{GetCertificate: conf.Cert, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
	}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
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
		in := replay{c, io.MultiReader(bytes.NewReader(read), c)}
		if r.kind == endLocal {
			servePair(ctx, in, tc, zone)
			return
		}
		s := tls.Server(in, tc)
		hctx, cancel := context.WithTimeout(ctx, hello)
		err = s.HandshakeContext(hctx)
		// The control edge gives both TLS handshakes one deadline.
		if err == nil && r.kind == pinControl {
			t, err = DialControl(hctx, nc, r.host, r.name, s.ConnectionState().NegotiatedProtocol)
		}
		cancel()
		if err != nil {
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
	timer := time.NewTimer(lifetime)
	defer timer.Stop()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(t, dev); done <- struct{}{} }()
	go func() { _, _ = io.Copy(dev, t); done <- struct{}{} }()
	select {
	case <-done: // either end closed: both go
	case <-ctx.Done():
	case <-timer.C:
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
		if err != nil {
			if cert != nil {
				return cert, nil
			}
			return nil, err
		}
		if cert != nil && fi.ModTime().Equal(mod) {
			return cert, nil
		}
		c, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			if cert != nil {
				return cert, nil // a renewal half written: the one before, until it is whole
			}
			return nil, err
		}
		cert, mod = &c, fi.ModTime()
		return cert, nil
	}
}
