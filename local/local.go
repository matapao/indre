// Package local runs an optional in-process NATS broker for transport streams.
// A zero network configuration opens no sockets and contacts no upstream.
package local

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

type Config struct {
	Host string
	WiFi *WiFi
	Leaf *Leaf
}

// WiFi admits one paired device as the NATS user "device" over TLS 1.3.
// Supply a fresh random password from pairing and a private interface address.
type WiFi struct {
	Address        netip.AddrPort
	Certificate    tls.Certificate
	DevicePassword string
}

// Leaf connects to one authenticated hub. Its NATS credentials are separate
// from the end-to-end TLS identity and trusted device issuers.
type Leaf struct {
	Hub            netip.AddrPort
	HubName        string
	HubRoots       *x509.CertPool
	User, Password string
	Certificate    tls.Certificate
	DeviceRoots    *x509.CertPool
}

// Broker keeps the three listeners in disjoint accounts, even though they
// use the same transport subjects. No caller gets a transit NATS client.
type Broker struct {
	host    string
	server  *server.Server
	dial    *nats.Conn
	clients []*nats.Conn
	streams map[string]net.Listener
	once    sync.Once
}

// Local accepts streams from Dial. WiFi and Leaf return nil when disabled.
func (b *Broker) Local() net.Listener { return b.streams["local"] }
func (b *Broker) WiFi() net.Listener  { return b.streams["wifi"] }
func (b *Broker) Leaf() net.Listener  { return b.streams["leaf"] }

func (b *Broker) Dial(ctx context.Context) (net.Conn, error) {
	return transport.Dial(ctx, b.dial, b.host, nil)
}

// Close releases pending accepts, streams, clients and the embedded server.
func (b *Broker) Close() error {
	b.once.Do(func() {
		for _, l := range b.streams {
			_ = l.Close()
		}
		for _, c := range b.clients {
			c.Close()
		}
		b.server.Shutdown()
	})
	return nil
}

func hasKey(c tls.Certificate) bool {
	return len(c.Certificate) > 0 && c.PrivateKey != nil
}

func options(c Config) (*server.Options, error) {
	if !transport.ValidHost(c.Host) {
		return nil, errors.New("invalid transport host")
	}
	o := &server.Options{Host: "127.0.0.1", DontListen: true, NoSigs: true, NoLog: true, NoSystemAccount: true}
	if w := c.WiFi; w != nil {
		a := w.Address.Addr()
		if !a.IsPrivate() || a.Is4In6() || a.Zone() != "" || w.Address.Port() == 0 || !hasKey(w.Certificate) || len(w.DevicePassword) < 20 {
			return nil, errors.New("Wi-Fi requires a private address, port, certificate and device credential")
		}
		o.Host, o.Port, o.DontListen = a.String(), int(w.Address.Port()), false
		o.TLSHandshakeFirst = true
		o.TLSConfig = &tls.Config{Certificates: []tls.Certificate{w.Certificate}, MinVersion: tls.VersionTLS13}
	}
	if l := c.Leaf; l != nil {
		a := l.Hub.Addr()
		if (!a.IsGlobalUnicast() && !a.IsLoopback()) || a.Is4In6() || a.Zone() != "" || l.Hub.Port() == 0 ||
			l.HubName == "" || l.HubRoots == nil || l.User == "" || len(l.Password) < 20 || !hasKey(l.Certificate) || l.DeviceRoots == nil {
			return nil, errors.New("leaf requires a hub address, trust, credentials and mutual TLS for device streams")
		}
		u := &url.URL{Scheme: "tls", Host: l.Hub.String(), User: url.UserPassword(l.User, l.Password)}
		o.LeafNode.Remotes = []*server.RemoteLeafOpts{{
			LocalAccount: "leaf", URLs: []*url.URL{u}, IgnoreDiscoveredServers: true,
			TLS: true, TLSHandshakeFirst: true,
			TLSConfig: &tls.Config{RootCAs: l.HubRoots, ServerName: l.HubName, MinVersion: tls.VersionTLS13},
		}}
	}
	return o, nil
}

// Start waits for local readiness. An optional leaf connects independently
// so a hub outage never prevents local use.
func Start(c Config) (*Broker, error) {
	o, err := options(c)
	if err != nil {
		return nil, err
	}
	return start(c, o)
}

func start(c Config, o *server.Options) (*Broker, error) {
	p := "tunnel." + c.Host + "."
	open, up, down := p+"open", p+"*.up", p+"*.down"
	allow := func(subjects ...string) *server.SubjectPermission {
		return &server.SubjectPermission{Allow: subjects}
	}
	// The host can respond once to an open. A device can only initiate
	// streams in its own account. Neither side can touch control subjects.
	add := func(account string, device *server.User) {
		a := server.NewAccount(account)
		o.Accounts = append(o.Accounts, a)
		o.Users = append(o.Users, &server.User{
			Account: a, Username: account, Password: rand.Text(), AllowedConnectionTypes: map[string]struct{}{"IN_PROCESS": {}},
			Permissions: &server.Permissions{Subscribe: allow(open, up), Publish: allow(down),
				Response: &server.ResponsePermission{MaxMsgs: 1, Expires: 5 * time.Second}},
		})
		if device != nil {
			device.Account = a
			device.Permissions = &server.Permissions{Publish: allow(open, up), Subscribe: allow(down, "_INBOX.>")}
			o.Users = append(o.Users, device)
		}
	}
	add("local", &server.User{Username: "dial", Password: rand.Text(), AllowedConnectionTypes: map[string]struct{}{"IN_PROCESS": {}}})
	if c.WiFi != nil {
		add("wifi", &server.User{Username: "device", Password: c.WiFi.DevicePassword, AllowedConnectionTypes: map[string]struct{}{"STANDARD": {}}})
	}
	if c.Leaf != nil {
		add("leaf", nil)
	}
	s, err := server.NewServer(o)
	if err != nil {
		return nil, err
	}
	b := &Broker{server: s, host: c.Host, streams: make(map[string]net.Listener)}
	go s.Start()
	if !s.ReadyForConnections(5 * time.Second) {
		_ = b.Close()
		return nil, errors.New("local NATS did not start")
	}
	for _, u := range o.Users {
		if u.Username == "device" {
			continue
		}
		nc, err := nats.Connect("", nats.InProcessServer(s), nats.UserInfo(u.Username, u.Password),
			nats.NoReconnect(), nats.ErrorHandler(func(*nats.Conn, *nats.Subscription, error) {}))
		if err != nil {
			_ = b.Close()
			return nil, err
		}
		b.clients = append(b.clients, nc)
		if u.Username == "dial" {
			b.dial = nc
			continue
		}
		ln, err := transport.Listen(nc, c.Host)
		if err != nil {
			_ = b.Close()
			return nil, err
		}
		b.streams[u.Username] = ln
		if u.Username == "leaf" {
			b.streams["leaf"] = tls.NewListener(ln, &tls.Config{
				MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{c.Leaf.Certificate},
				ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: c.Leaf.DeviceRoots,
			})
		}
	}
	return b, nil
}
