package reach_test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/matapao/indre/x/reach"
)

func TestWhere(t *testing.T) {
	for _, tc := range []struct {
		address                    string
		public, loopback, anywhere bool
	}{
		{"1.1.1.1", true, false, true},
		{"2606:4700::1111", true, false, true},
		{"64:ff9b::1.1.1.1", true, false, true}, // an IPv4 address on an IPv6-only network
		{"::ffff:1.1.1.1", true, false, true},
		{"127.0.0.1", false, true, true},
		{"::1", false, true, true},
		{"::ffff:127.0.0.1", false, true, true},
		{"64:ff9b::127.0.0.1", false, false, true},
		{"64:ff9b::10.0.0.1", false, false, true},
		{"10.0.0.1", false, false, true},
		{"172.16.0.1", false, false, true},
		{"192.168.1.1", false, false, true},
		{"169.254.169.254", false, false, true},
		{"100.64.0.1", false, false, true},
		{"198.18.0.1", false, false, true},
		{"203.0.113.1", false, false, true},
		{"0.0.0.0", false, false, true},
		{"255.255.255.255", false, false, true},
		{"fd00::1", false, false, true},
		{"fe80::1", false, false, true},
		{"2001:db8::1", false, false, true},
		{"2002:7f00:1::", false, false, true},
		{"2001::1", false, false, true}, // Teredo
		{"ff02::1", false, false, true},
		{"fec0::1", false, false, true},
		{"::10.0.0.1", false, false, true},
		{"::ffff:0:10.0.0.1", false, false, true},
		{"3fff::1", false, false, true},
		{"5f00::1", false, false, true},
		{"::1%lo0", false, true, true}, // a zone says where, and changes nothing about what it is
		{"::%lo0", false, false, true},
		{"64:ff9b::127.0.0.1%lo0", false, false, true},
		{"2002:7f00:1::%lo0", false, false, true},
	} {
		a := netip.MustParseAddr(tc.address)
		for w, want := range map[reach.Where]bool{reach.Public: tc.public, reach.Loopback: tc.loopback, reach.Anywhere: tc.anywhere} {
			if got := w.Allows(a); got != want {
				t.Errorf("%d allows %s: %v, want %v", w, a, got, want)
			}
		}
	}
	for _, w := range []reach.Where{reach.Public, reach.Loopback, reach.Anywhere, -1, 99} {
		if w.Allows(netip.Addr{}) || w != reach.Anywhere && w != reach.Public && w.Allows(netip.MustParseAddr("1.1.1.1")) {
			t.Errorf("%d allows what it may not", w)
		}
	}
}

func ask(t *testing.T, c *http.Client, address string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}

func client(t *testing.T, w reach.Where) *http.Client {
	t.Helper()
	tr := w.Transport()
	t.Cleanup(tr.CloseIdleConnections)
	return reach.Client(tr, 5*time.Second)
}

// The address is checked where the connection is made, so a name is too.
func TestDialChecksWhereItGoes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			http.Redirect(w, r, "/", http.StatusFound)
		}
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	for _, address := range []string{srv.URL, "http://localhost:" + port} {
		if _, err := ask(t, client(t, reach.Public), address); !errors.Is(err, reach.ErrWhere) {
			t.Errorf("the public client reached %s: %v", address, err)
		}
		if status, err := ask(t, client(t, reach.Loopback), address); err != nil || status != http.StatusOK {
			t.Errorf("%s: %v", address, err)
		}
	}
	if status, err := ask(t, client(t, reach.Loopback), srv.URL+"/elsewhere"); err != nil || status != http.StatusFound {
		t.Errorf("a redirect is the answer: %v", err)
	}
}

func TestProxyOnlyWhereNothingIsPromised(t *testing.T) {
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}
	if reach.Public.Transport().Proxy != nil || reach.Loopback.Transport().Proxy != nil {
		t.Error("a proxy would connect where the client may not")
	}
	if p := reach.Anywhere.Transport().Proxy; p == nil {
		t.Error("the environment's proxy is ignored")
	} else if _, err := p(req); err != nil {
		t.Error(err)
	}
}

func TestOldestTLS(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11} //nolint:gosec // the server that must be refused
	srv.Config.ErrorLog = nil
	srv.StartTLS()
	t.Cleanup(srv.Close)
	tr := reach.Loopback.Transport()
	t.Cleanup(tr.CloseIdleConnections)
	tr.TLSClientConfig.RootCAs = x509.NewCertPool()
	tr.TLSClientConfig.RootCAs.AddCert(srv.Certificate())
	if _, err := ask(t, reach.Client(tr, 5*time.Second), srv.URL); err == nil || !strings.Contains(err.Error(), "protocol version") {
		t.Errorf("TLS 1.1 was accepted: %v", err)
	}
}

func TestListenHoldsItsBounds(t *testing.T) {
	if _, err := reach.Listen(t.Context(), "127.0.0.1:0", 0, nil); err == nil {
		t.Error("a listener with no bound")
	}
	dial := func(ln net.Listener) net.Conn {
		t.Helper()
		c, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		return c
	}
	refused := func(c net.Conn) {
		t.Helper()
		if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("kept: %v", err)
		}
	}
	for _, from := range []func(netip.Addr) bool{nil, netip.Addr.IsLoopback} {
		ln, err := reach.Listen(t.Context(), "127.0.0.1:0", 1, from)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		got := make(chan net.Conn)
		go func() {
			defer close(got)
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				got <- c
			}
		}()
		first := dial(ln)
		in := <-got
		refused(dial(ln)) // one is all it holds
		_ = in.Close()
		_ = in.Close() // twice frees one slot
		refused(first)
		dial(ln)
		in = <-got
		refused(dial(ln))
		_ = in.Close()
	}
	ln, err := reach.Listen(t.Context(), "127.0.0.1:0", 8, func(netip.Addr) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() { _, _ = ln.Accept() }()
	refused(dial(ln))
}

func TestTransportGivesUp(t *testing.T) {
	for _, w := range []reach.Where{reach.Public, reach.Loopback, reach.Anywhere} {
		tr := w.Transport()
		if tr.TLSHandshakeTimeout != 10*time.Second || tr.IdleConnTimeout <= 0 || tr.MaxIdleConns <= 0 ||
			tr.MaxResponseHeaderBytes <= 0 || tr.MaxResponseHeaderBytes >= http.DefaultMaxHeaderBytes {
			t.Errorf("%d: TLS %v, idle %v and %d, headers %d", w, tr.TLSHandshakeTimeout, tr.IdleConnTimeout, tr.MaxIdleConns, tr.MaxResponseHeaderBytes)
		}
	}
	if c := reach.Client(nil, time.Minute); c.Timeout != time.Minute {
		t.Errorf("an answer has %v", c.Timeout)
	}
}

func TestServerGivesUp(t *testing.T) {
	srv := reach.Server(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	if srv.ReadHeaderTimeout <= 0 || srv.IdleTimeout <= 0 || srv.MaxHeaderBytes <= 0 || srv.MaxHeaderBytes >= http.DefaultMaxHeaderBytes {
		t.Errorf("unbounded: %+v", srv)
	}
}
