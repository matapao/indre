package local

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/nats-io/nats.go"
)

const (
	host = "testhost"
	name = "local.test"
	data = "private application message"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func identity(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(t, err)
	c := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	check(t, err)
	leaf, err := x509.ParseCertificate(der)
	check(t, err)
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}

func exchange(t *testing.T, ln net.Listener, c net.Conn) {
	t.Helper()
	defer func() { _ = c.Close() }()
	deadline := time.Now().Add(5 * time.Second)
	done := make(chan error, 1)
	go func() {
		peer, err := ln.Accept()
		if err == nil {
			defer func() { _ = peer.Close() }()
			if err = peer.SetDeadline(deadline); err == nil {
				_, err = io.CopyN(peer, peer, int64(len(data)))
			}
		}
		done <- err
	}()
	check(t, c.SetDeadline(deadline))
	_, err := io.WriteString(c, data)
	check(t, err)
	got := make([]byte, len(data))
	_, err = io.ReadFull(c, got)
	check(t, err)
	if string(got) != data {
		t.Fatal("stream changed the bytes")
	}
	check(t, <-done)
}

func TestLocal(t *testing.T) {
	if _, err := Start(Config{Host: "invalid.*"}); err == nil {
		t.Fatal("accepted a wildcard host")
	}
	b, err := Start(Config{Host: host})
	check(t, err)
	t.Cleanup(func() { _ = b.Close() })
	if b.server.Addr() != nil || b.server.NumLeafNodes() != 0 || b.WiFi() != nil || b.Leaf() != nil {
		t.Fatal("local broker exposed a network path")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := b.Dial(ctx)
	check(t, err)
	exchange(t, b.Local(), conn)
	conn, err = b.Dial(ctx)
	check(t, err)
	defer func() { _ = conn.Close() }()
	check(t, b.Close())
	if _, err := b.Local().Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatal("listener survived shutdown")
	}
	if _, err := conn.Write([]byte(data)); err == nil {
		t.Fatal("stream survived shutdown")
	}
}

func wifiBroker(t *testing.T, cfg Config) *Broker {
	t.Helper()
	o, err := options(cfg)
	check(t, err)
	if o.Host != "192.168.1.2" || o.Port != 4222 || o.TLSConfig == nil || o.TLSConfig.MinVersion != tls.VersionTLS13 || !o.TLSHandshakeFirst {
		t.Fatal("changed the configured bind or TLS policy")
	}
	// Never bind a real interface. Exercise the same server on loopback.
	o.Host, o.Port = "127.0.0.1", -1
	b, err := start(cfg, o)
	check(t, err)
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func TestWiFi(t *testing.T) {
	cert, roots := identity(t)
	w := &WiFi{Certificate: cert, Password: rand.Text()}
	cfg := Config{Host: host, WiFi: w}
	for _, addr := range []string{"0.0.0.0:4222", "[::]:4222", "203.0.113.2:4222", "10.0.0.1:0", "[::ffff:10.0.0.1]:4222"} {
		w.Address = netip.MustParseAddrPort(addr)
		if _, err := options(cfg); err == nil {
			t.Errorf("accepted %s", addr)
		}
	}
	w.Address = netip.MustParseAddrPort("192.168.1.2:4222")
	for _, bad := range []WiFi{{Address: w.Address, Certificate: cert}, {Address: w.Address, Password: w.Password}} {
		if _, err := options(Config{Host: host, WiFi: &bad}); err == nil {
			t.Fatal("accepted missing TLS or pairing credential")
		}
	}
	taken, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	check(t, err)
	o, err := options(cfg)
	check(t, err)
	o.Host, o.Port = "127.0.0.1", int(netip.MustParseAddrPort(taken.Addr().String()).Port())
	if _, err := start(cfg, o); err == nil || errors.Is(err, errNotStarted) {
		t.Fatalf("an address in use: %v", err)
	}
	check(t, taken.Close())
	b := wifiBroker(t, cfg)
	denied := make(chan error, 8)
	connect := func(user, password string, ca *x509.CertPool) (*nats.Conn, error) {
		return nats.Connect(b.server.ClientURL(), nats.TLSHandshakeFirst(), nats.NoReconnect(), nats.UserInfo(user, password),
			nats.Secure(&tls.Config{RootCAs: ca, ServerName: name, MinVersion: tls.VersionTLS13}),
			nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) { denied <- err }))
	}
	for _, c := range b.clients {
		if nc, err := connect(c.Opts.User, c.Opts.Password, roots); err == nil {
			nc.Close()
			t.Fatal("in-process role was available on the network")
		}
	}
	if nc, err := connect("peer", rand.Text(), roots); err == nil {
		nc.Close()
		t.Fatal("accepted an unknown peer")
	}
	if nc, err := connect("peer", w.Password, x509.NewCertPool()); err == nil {
		nc.Close()
		t.Fatal("connected without server trust")
	}
	nc, err := connect("peer", w.Password, roots)
	check(t, err)
	t.Cleanup(nc.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, err := transport.Dial(ctx, nc, host, nil)
	check(t, err)
	exchange(t, b.WiFi(), c)
	_, err = nc.SubscribeSync("tunnel." + host + ".open")
	check(t, err)
	for _, subject := range []string{"control." + host + ".open", "tunnel.otherhost.open", "tunnel." + host + ".s.down"} {
		check(t, nc.Publish(subject, nil))
	}
	check(t, nc.FlushWithContext(ctx))
	for range 4 {
		select {
		case err := <-denied:
			if !errors.Is(err, nats.ErrPermissionViolation) {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("peer permissions were too broad")
		}
	}
}
