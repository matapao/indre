package transport

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestGatewayRoutes(t *testing.T) {
	const (
		host       = "h3h3h3h3"
		fixed      = "fixed.example"
		public     = "public.example"
		local      = "local.example"
		zone       = "d.example"
		connectors = "c.example"
	)
	sealed := NewSealedName(host, zone)
	legacy := NewName(host, zone)
	connector := NewName(host, connectors)
	conf := GatewayConf{
		Routes: map[string]string{fixed: "h1h1h1h1"},
		Edge:   map[string]string{public: "h2h2h2h2"},
		Zone:   zone, Local: map[string]http.Handler{local: http.NotFoundHandler()}, ConnZone: connectors,
	}
	// Even a control edge given data flags by a caller outside the CLI must
	// have no fallback to them or to legacy connector channels.
	data := conf.nameTable()
	conf.Control = true
	control := conf.nameTable()
	for _, tc := range []struct {
		desc  string
		table nameTable
		name  string
		want  routeKind
		host  string
	}{
		{"fixed", data, fixed, passTunnel, "h1h1h1h1"},
		{"sealed", data, sealed, passTunnel, host},
		{"public", data, public, endTunnel, "h2h2h2h2"},
		{"the gateway's own", data, local, endLocal, ""},
		{"old device", data, legacy, endTunnel, host},
		{"old connector", data, connector, endTunnel, host},
		{"pinned connector", control, connector, pinControl, host},
		{"unknown", data, "other.example", "", ""},
		{"missing name", data, "", "", ""},
		{"malformed device", data, "bad." + zone, "", ""},
		{"sealed connector", data, NewSealedName(host, connectors), "", ""},
		{"no fixed on control", control, fixed, "", ""},
		{"no public on control", control, public, "", ""},
		{"no local on control", control, local, "", ""},
		{"no device on control", control, legacy, "", ""},
		{"no sealed on control", control, sealed, "", ""},
		{"no sealed connector on control", control, NewSealedName(host, connectors), "", ""},
		{"no extra label on control", control, "x." + connector, "", ""},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			for _, name := range []string{tc.name, strings.ToUpper(tc.name)} {
				got := tc.table.lookup(name)
				if got.kind != tc.want || got.host != tc.host || got.kind != "" && got.name != tc.name {
					t.Fatalf("got %+v, want (%q, %q)", got, tc.want, tc.host)
				}
			}
		})
	}
}

func TestGatewayRoutePrecedence(t *testing.T) {
	const host = "h3h3h3h3"
	const zone = "d.example"
	sealed := NewSealedName(host, zone)
	legacy := NewName(host, zone)
	for _, tc := range []struct {
		desc, name, fixed, local string
		want                     routeKind
		host                     string
	}{
		{"fixed before all", sealed, sealed, sealed, passTunnel, "h1h1h1h1"},
		{"sealed before local and edge", sealed, "", sealed, passTunnel, host},
		{"local before edge and zone", legacy, "", legacy, endLocal, ""},
		{"edge before zone", legacy, "", "", endTunnel, "h2h2h2h2"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			conf := GatewayConf{Zone: zone, Local: map[string]http.Handler{tc.local: http.NotFoundHandler()}, Edge: map[string]string{tc.name: "h2h2h2h2"}}
			if tc.fixed != "" {
				conf.Routes = map[string]string{tc.fixed: "h1h1h1h1"}
			}
			got := conf.nameTable().lookup(tc.name)
			if got.kind != tc.want || got.host != tc.host {
				t.Fatalf("got %+v, want (%q, %q)", got, tc.want, tc.host)
			}
		})
	}
}

// flakyListener fails its first accept as a listener out of files does, then
// tells each later accept and waits for its close.
type flakyListener struct {
	net.Listener
	failed  bool
	accepts chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (l *flakyListener) Accept() (net.Conn, error) {
	if !l.failed {
		l.failed = true
		return nil, &net.OpError{Op: "accept", Net: "tcp", Err: errors.New("too many open files")}
	}
	l.accepts <- struct{}{}
	<-l.closed
	return nil, net.ErrClosed
}

func (l *flakyListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

// One failed accept stops no other device's.
func TestGatewayAcceptsAfterAFailure(t *testing.T) {
	ln := &flakyListener{accepts: make(chan struct{}), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- Gateway(ctx, ln, nil, GatewayConf{}) }()
	select {
	case <-ln.accepts:
	case err := <-ended:
		t.Fatalf("the gateway stopped at a failed accept: %v", err)
	}
	cancel()
	if err := <-ended; err != nil {
		t.Fatalf("stopped: %v", err)
	}
}
