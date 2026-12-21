// Package reach opens a program's own HTTP connections, out and in, with the
// same guards on each: where it may go, the oldest TLS, deadlines and bounds.
// The caller picks them, and can't forget one.
package reach

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"syscall"
	"time"
)

// Where says which addresses a connection may go to. It is checked on the
// address each connection is made to, after the name is looked up, so a name
// can't point elsewhere in between.
type Where int

const (
	// Public is the internet alone: nothing on this computer, on its networks
	// or not routed on the internet.
	Public Where = iota
	// Loopback is this computer alone.
	Loopback
	// Anywhere is every address, and through the proxy the environment names.
	Anywhere
)

// ErrWhere is an address outside what a connection may go to.
var ErrWhere = errors.New("an address this connection may not go to")

// The internet's IPv6 addresses are all in one range (RFC 4291).
var internet6 = netip.MustParsePrefix("2000::/3")

// Not routed on the internet, beyond what netip itself and internet6 tell.
var unrouted = prefixes("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/3", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")

// nat64 carries an IPv4 address in its last four bytes (RFC 6052).
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, p := range list {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

// Allows says whether a is one of w's addresses, as far as a itself tells.
// Dial also asks which networks this computer is on.
func (w Where) Allows(a netip.Addr) bool {
	a = plain(a)
	switch {
	case !a.IsValid():
		return false
	case w == Anywhere:
		return true
	case w == Loopback:
		return a.IsLoopback()
	case w != Public:
		return false
	}
	a = inner(a)
	if a.Is6() && !internet6.Contains(a) || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() {
		return false
	}
	return !slices.ContainsFunc(unrouted, func(p netip.Prefix) bool { return p.Contains(a) })
}

// plain is a as the ranges have it: no prefix contains an address with a zone.
func plain(a netip.Addr) netip.Addr { return a.Unmap().WithZone("") }

// inner is the IPv4 address in a, when it carries one to the internet.
func inner(a netip.Addr) netip.Addr {
	if nat64.Contains(a) {
		b := a.As16()
		return netip.AddrFrom4([4]byte(b[12:]))
	}
	return a
}

// connecting is how long a connection, and then its TLS, may take to open.
const connecting = 10 * time.Second

// Dial opens a connection to one of w's addresses, or fails with ErrWhere.
func (w Where) Dial(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: connecting, Control: func(_, to string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(to)
		if err != nil || !w.Allows(ap.Addr()) {
			return ErrWhere
		}
		if w != Public {
			return nil
		}
		// The networks this computer is on can have addresses of the internet's, as every IPv6 network at home has.
		own, err := net.InterfaceAddrs()
		if err != nil {
			return err
		}
		if within(own, ap.Addr()) {
			return ErrWhere
		}
		return nil
	}}
	return d.DialContext(ctx, network, address)
}

// within says whether a is on one of networks, as net.InterfaceAddrs gives
// them. A network of every address, as some tunnels have, says nothing.
func within(networks []net.Addr, a netip.Addr) bool {
	ip := net.IP(inner(plain(a)).AsSlice())
	return slices.ContainsFunc(networks, func(n net.Addr) bool {
		p, ok := n.(*net.IPNet)
		if !ok {
			return false
		}
		ones, _ := p.Mask.Size()
		return p.IP.Equal(ip) || ones > 0 && p.Contains(ip)
	})
}

// Transport makes HTTP connections to w's addresses, over TLS 1.2 or newer
// where the address asks for TLS. Its caller owns it, and closes its idle
// connections.
func (w Where) Transport() *http.Transport {
	t := &http.Transport{DialContext: w.Dial, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: connecting, MaxResponseHeaderBytes: 256 << 10, MaxIdleConns: 32,
		IdleConnTimeout: 90 * time.Second, ForceAttemptHTTP2: true}
	if w == Anywhere { // a proxy connects by itself, so no other promise would hold through one
		t.Proxy = http.ProxyFromEnvironment
	}
	return t
}

// Client asks with t, with one deadline for the whole answer. A redirect is
// the answer, not an instruction: what follows one decides that itself.
func Client(t http.RoundTripper, within time.Duration) *http.Client {
	return &http.Client{Transport: t, Timeout: within, CheckRedirect: NoRedirect}
}

// NoRedirect follows no redirect.
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Listen accepts connections on address from those from allows, or from anyone
// when it is nil, and at most most at once. Another is closed as it comes,
// and answered nothing.
func Listen(ctx context.Context, address string, most int, from func(netip.Addr) bool) (net.Listener, error) {
	if most < 1 {
		return nil, errors.New("a listener holds at least one connection")
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	return &listener{Listener: ln, from: from, slots: make(chan struct{}, most)}, nil
}

// listener accepts at most cap(slots) connections at once.
type listener struct {
	net.Listener
	from  func(netip.Addr) bool
	slots chan struct{}
}

func (l *listener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		tcp, isTCP := c.(*net.TCPConn)
		peer, known := c.RemoteAddr().(*net.TCPAddr)
		if !isTCP || !known || l.from != nil && !l.from(peer.AddrPort().Addr().Unmap().WithZone("")) {
			_ = c.Close()
			continue
		}
		select {
		case l.slots <- struct{}{}:
			return &Conn{TCPConn: tcp, release: sync.OnceFunc(func() { <-l.slots })}, nil
		default:
			_ = c.Close()
		}
	}
}

// Conn is a connection a listener accepted. It holds its slot until it closes.
type Conn struct {
	*net.TCPConn
	release func()
}

// Close ends the connection and frees its slot.
func (c *Conn) Close() error {
	defer c.release()
	return c.TCPConn.Close()
}

// Server answers with h, giving up on a request whose head takes 30 seconds
// and a connection idle for two minutes. A body and an answer may take as
// long as h lets them.
func Server(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 256 << 10}
}
