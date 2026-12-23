package transport

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// pinnedCert is a key, its name for host under zone, and a certificate naming
// it as a host's control channel answers with.
func pinnedCert(t *testing.T, host string) (string, *tls.Certificate) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	spki, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	name := PinnedName(spki, host, "c.zone.test")
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(9), DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return name, &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// A chat reaches its connector at the control edge, with public roots alone;
// the gateway sends it on over the control channel in TLS pinned to the name,
// HTTP/1.1 and HTTP/2 alike: the hub reads nothing of it, a host with any other
// key is refused, and the data channel neither gets it nor can carry it.
func TestControlChannel(t *testing.T) {
	t.Run("pinned", func(t *testing.T) { testControlChannel(t, false) })
	t.Run("mutual", func(t *testing.T) { testControlChannel(t, true) })
}

func testControlChannel(t *testing.T, mutual bool) {
	connect := hub(t)
	host, gwc, tap := connect(), connect(), connect()
	const h = "h4h4h4h4"
	name, own := pinnedCert(t, h)
	_, other := pinnedCert(t, h)

	var mu sync.Mutex
	answer := own         // what the host's TLS answers with
	var older *tls.Config // the host's TLS, in place of its own when set
	var seen bytes.Buffer
	if _, err := tap.Subscribe(">", func(m *nats.Msg) { mu.Lock(); seen.Write(m.Data); mu.Unlock() }); err != nil {
		t.Fatal(err)
	}
	cl, err := ListenControl(host, h, plenty)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Listen(host, h, plenty)
	if err != nil {
		t.Fatal(err)
	}
	var dataStreams atomic.Int32
	go func() {
		for {
			c, err := data.Accept()
			if err != nil {
				return
			}
			dataStreams.Add(1)
			_ = c.Close() // a shell on the control channel serves its connector on no data stream
		}
	}()
	tc := &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"h2", "http/1.1"},
		GetCertificate: func(hi *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if hi.ServerName != NameOf(hi.Conn) {
				t.Errorf("the name in the TLS %q isn't the stream's %q", hi.ServerName, NameOf(hi.Conn))
			}
			mu.Lock()
			defer mu.Unlock()
			return answer, nil
		},
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			defer mu.Unlock()
			return older, nil
		}}
	gateway := GatewayConf{Control: true, ConnZone: "c.zone.test"}
	if mutual {
		_, client := pinnedCert(t, h)
		leaf, err := x509.ParseCertificate(client.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		tc.ClientAuth = tls.RequireAndVerifyClientCert
		tc.ClientCAs = x509.NewCertPool()
		tc.ClientCAs.AddCert(leaf)
		gateway.ClientCertificate = client
	}
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, r.Proto+" "+r.Host+" got "+string(b)) //nolint:gosec // a test's echo, plain text
		})}
	go func() { _ = srv.Serve(tls.NewListener(cl, tc)) }()
	t.Cleanup(func() { _ = srv.Close(); _ = cl.Close(); _ = data.Close() })

	gkey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(5), DNSNames: []string{"*.c.zone.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &gkey.PublicKey, gkey)
	leaf, _ := x509.ParseCertificate(der)
	public := x509.NewCertPool()
	public.AddCert(leaf)
	cert := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: gkey}
	edge := func(conf GatewayConf) string {
		l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		conf.Cert = func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return cert, nil }
		go func() { _ = Gateway(ctx, l, gwc, conf) }()
		return l.Addr().String()
	}
	control := edge(gateway)
	dataEdge := edge(GatewayConf{Zone: "d.zone.test", ConnZone: "c.zone.test"}) // misconfigured to the control zone

	post := func(at string, h2 bool) (int, string, error) {
		tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: public, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: h2,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", at)
			}}
		if !h2 {
			tr.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		}
		client := &http.Client{Timeout: 5 * time.Second, Transport: tr}
		defer client.CloseIdleConnections()
		req, _ := http.NewRequestWithContext(context.Background(), "POST", "https://"+name+"/mcp", strings.NewReader("Bearer secret-token deploy_app"))
		res, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		return res.StatusCode, string(b), err
	}
	for _, h2 := range []bool{false, true} { // HTTP/1.1 alone: a chat's connection serves its own name
		if _, body, err := post(control, h2); err != nil || body != "HTTP/1.1 "+name+" got Bearer secret-token deploy_app" {
			t.Fatalf("the connector at the control edge (h2 %v): %q %v", h2, body, err)
		}
	}
	if mutual {
		for _, cert := range []*tls.Certificate{nil, other} {
			gateway.ClientCertificate = cert
			// TLS 1.3 lets the gateway finish before the host refuses its certificate.
			if status, body, err := post(edge(gateway), false); err == nil && status != http.StatusBadGateway {
				t.Fatalf("an unauthenticated gateway reached the host: %d %q", status, body)
			}
		}
	}
	if n := dataStreams.Load(); n != 0 {
		t.Fatalf("%d of the control edge's streams came on the data channel", n)
	}
	mu.Lock()
	leaked := bytes.Contains(seen.Bytes(), []byte("secret-token")) || bytes.Contains(seen.Bytes(), []byte("deploy_app")) || seen.Len() == 0
	mu.Unlock()
	if leaked {
		t.Fatal("the hub read the connector's traffic, or saw none of it")
	}
	if _, _, err := post(dataEdge, false); err == nil {
		t.Fatal("a data edge reached the connector")
	}
	mu.Lock()
	answer = other // a host, or the hub standing in for it, with any other key
	mu.Unlock()
	if status, body, err := post(control, false); err != nil || status != http.StatusBadGateway {
		t.Fatalf("a host whose key isn't the name's: %d %q %v", status, body, err)
	}
	mu.Lock()
	older = &tls.Config{MaxVersion: tls.VersionTLS12, NextProtos: edgeProtos, Certificates: []tls.Certificate{*own}} //nolint:gosec // the host that must be refused
	mu.Unlock()
	if status, body, err := post(control, false); err != nil || status != http.StatusBadGateway {
		t.Fatalf("a host with TLS 1.2 alone: %d %q %v", status, body, err)
	}
	if !strings.HasPrefix(name, strings.ToLower(name[:randLen])) || !ValidName(name) {
		t.Fatal("not a name")
	}
	if host, ok := HostOf(name, "c.zone.test"); !ok || host != h {
		t.Fatalf("the pinned name doesn't route: %q %v", host, ok)
	}
}

// A pinned name is a random name to look at: the same letters and length, under
// the zone, one label; and its pin is the key's alone.
func TestPinnedName(t *testing.T) {
	a, ca := pinnedCert(t, "h5h5h5h5")
	b, cb := pinnedCert(t, "h5h5h5h5")
	if a == b || len(a) != len(NewName("h5h5h5h5", "c.zone.test")) {
		t.Fatalf("%q %q", a, b)
	}
	la, _ := x509.ParseCertificate(ca.Certificate[0])
	lb, _ := x509.ParseCertificate(cb.Certificate[0])
	if !pinMatches(a, la) || pinMatches(a, lb) || pinMatches(b, la) || !pinMatches(strings.ToUpper(a[:randLen])+a[randLen:], la) {
		t.Fatal("pins")
	}
}
