package local

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// Only the fixture hub listens, on a random loopback port with TLS first.
func hub(t *testing.T) (*server.Server, *nats.Conn, Leaf) {
	t.Helper()
	cert, roots := identity(t)
	leaf := &server.User{
		Username: "leaf", Password: rand.Text(), AllowedConnectionTypes: map[string]struct{}{"LEAFNODE": {}},
		Permissions: &server.Permissions{
			Publish:   &server.SubjectPermission{Allow: []string{"tunnel.testhost.*.down", "_INBOX.testhost.>"}},
			Subscribe: &server.SubjectPermission{Allow: []string{"tunnel.testhost.open", "tunnel.testhost.*.up"}},
		},
	}
	peer := &server.User{Username: "peer", Password: rand.Text(), AllowedConnectionTypes: map[string]struct{}{"IN_PROCESS": {}}}
	opts := &server.Options{DontListen: true, NoSigs: true, NoLog: true, Users: []*server.User{leaf, peer},
		LeafNode: server.LeafNodeOpts{Host: "127.0.0.1", Port: -1, TLSHandshakeFirst: true,
			TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}}}
	s, err := server.NewServer(opts)
	check(t, err)
	t.Cleanup(s.Shutdown)
	s.Start()
	if !s.ReadyForConnections(5 * time.Second) {
		t.Fatal("test hub did not start")
	}
	nc, err := nats.Connect("", nats.InProcessServer(s), nats.UserInfo(peer.Username, peer.Password), nats.NoReconnect(),
		nats.CustomInboxPrefix("_INBOX.testhost"))
	check(t, err)
	t.Cleanup(nc.Close)
	return s, nc, Leaf{Hub: netip.MustParseAddrPort(fmt.Sprintf("127.0.0.1:%d", opts.LeafNode.Port)),
		HubName: name, HubRoots: roots, User: leaf.Username, Password: leaf.Password}
}

func TestEmbeddedLeaf(t *testing.T) {
	h, peer, leaf := hub(t)
	cert, roots := identity(t)
	device, issuers := identity(t)
	leaf.Certificate, leaf.DeviceRoots = cert, issuers
	for _, remove := range []func(*Leaf){
		func(l *Leaf) { l.HubRoots = nil }, func(l *Leaf) { l.Password = "" },
		func(l *Leaf) { l.Certificate = tls.Certificate{} }, func(l *Leaf) { l.DeviceRoots = nil },
	} {
		bad := leaf
		remove(&bad)
		if _, err := options(Config{Host: host, Leaf: &bad}); err == nil {
			t.Fatal("accepted incomplete leaf trust or credentials")
		}
	}
	wireless, wifiRoots := identity(t)
	w := &WiFi{Address: netip.MustParseAddrPort("192.168.1.2:4222"), Certificate: wireless, DevicePassword: rand.Text()}
	b := wifiBroker(t, Config{Host: host, WiFi: w, Leaf: &leaf})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// Wait for the leaf's own interest before adding the observer.
	for !h.GlobalAccount().SubscriptionInterest("tunnel.testhost.open") {
		check(t, peer.FlushWithContext(ctx))
	}
	if h.GlobalAccount().SubscriptionInterest("control.testhost.open") || h.GlobalAccount().SubscriptionInterest("tunnel.otherhost.open") {
		t.Fatal("unexpected leaf subscription")
	}
	tap, err := peer.SubscribeSync(">")
	check(t, err)
	check(t, peer.FlushWithContext(ctx))

	// Watch all subjects the paired device can read. Identical names across
	// the three accounts must never expose another account's traffic.
	wifi, err := nats.Connect(b.server.ClientURL(), nats.TLSHandshakeFirst(), nats.NoReconnect(), nats.UserInfo("device", w.DevicePassword),
		nats.Secure(&tls.Config{RootCAs: wifiRoots, ServerName: name, MinVersion: tls.VersionTLS13}))
	check(t, err)
	t.Cleanup(wifi.Close)
	observed := make(chan *nats.Msg, 64)
	for _, subject := range []string{"tunnel.testhost.*.down", "_INBOX.>"} {
		_, err = wifi.ChanSubscribe(subject, observed)
		check(t, err)
	}
	check(t, wifi.FlushWithContext(ctx))
	c, err := b.Dial(ctx)
	check(t, err)
	exchange(t, b.Local(), c)
	c, err = transport.Dial(ctx, peer, host, nil)
	check(t, err)
	client := &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{device}}
	exchange(t, b.Leaf(), tls.Client(c, client))
	check(t, peer.Publish("test.barrier", nil))
	opens, seen := 0, 0
	for {
		msg, err := tap.NextMsgWithContext(ctx)
		check(t, err)
		if msg.Subject == "test.barrier" {
			break
		}
		if msg.Subject == "tunnel.testhost.open" {
			opens++
		}
		if strings.HasSuffix(msg.Subject, ".down") {
			seen += len(msg.Data)
		}
		if bytes.Contains(msg.Data, []byte(data)) {
			t.Fatal("application plaintext reached the hub")
		}
	}
	if opens != 1 || seen < len(data) {
		t.Fatal("expected exactly one sealed stream across the leaf")
	}
	check(t, wifi.FlushWithContext(ctx))
	if len(observed) != 0 {
		t.Fatal("paired Wi-Fi device saw another account")
	}
	c, err = transport.Dial(ctx, wifi, host, nil)
	check(t, err)
	exchange(t, b.WiFi(), c)
	if len(observed) == 0 {
		t.Fatal("Wi-Fi observer missed its own traffic")
	}

	// Access to the hub alone does not authenticate a device at the host.
	c, err = transport.Dial(ctx, peer, host, nil)
	check(t, err)
	defer func() { _ = c.Close() }()
	serverSide, err := b.Leaf().Accept()
	check(t, err)
	defer func() { _ = serverSide.Close() }()
	client = client.Clone()
	client.Certificates = nil
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = tls.Client(c, client).HandshakeContext(ctx)
	}()
	serverTLS, ok := serverSide.(*tls.Conn)
	if !ok || serverTLS.HandshakeContext(ctx) == nil || ctx.Err() != nil {
		t.Fatal("device certificate was not required")
	}
	<-done
}
