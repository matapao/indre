package transport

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
	"net/http"
	"strings"
	"testing"
	"time"
)

// A sealed name is two labels under the zone: random, then the host.
func TestSealedNames(t *testing.T) {
	n := NewSealedName("h3h3h3h3", "D.Zone.Test")
	if h, ok := SealedHostOf(strings.ToUpper(n), "d.zone.test"); !ok || h != "h3h3h3h3" || !ValidName(n) {
		t.Fatalf("%q: %q %v", n, h, ok)
	}
	if _, ok := HostOf(n, "d.zone.test"); ok {
		t.Fatalf("an old name's parse took %q", n)
	}
	old := NewName("h3h3h3h3", "d.zone.test")
	for _, bad := range []string{old, "h3h3h3h3.d.zone.test", "x." + n, strings.Replace(n, ".h3h3h3h3.", ".h3.", 1), n + ".evil"} {
		if _, ok := SealedHostOf(bad, "d.zone.test"); ok {
			t.Fatalf("took %q", bad)
		}
	}
}

// An AI chat's connector, named one label under ConnZone, has its TLS ended
// here with the public wildcard, even where the zone's names are sealed: a
// chat in a browser reaches it from its provider's servers, which trust public
// roots alone. A name one label under the sealed zone gets no certificate that
// names it, as no public CA may issue for that zone.
func TestGatewayConnectorZone(t *testing.T) {
	connect := hub(t)
	host, gwc := connect(), connect()
	ln, err := Listen(host, "h3h3h3h3", plenty)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "connector "+r.Host) //nolint:gosec // a test's echo, plain text
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(4), DNSNames: []string{"*.zone.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	leaf, _ := x509.ParseCertificate(der)
	public := x509.NewCertPool() // what a chat's provider trusts: the wildcard's issuer, and no shell's own root
	public.AddCert(leaf)
	cert := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}

	pub, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		_ = Gateway(ctx, pub, gwc, GatewayConf{Zone: "d.zone.test", ConnZone: "zone.test",
			Cert: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return cert, nil }})
	}()
	get := func(name string) (string, error) {
		client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: public, MinVersion: tls.VersionTLS12},
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", pub.Addr().String())
			},
		}}
		defer client.CloseIdleConnections()
		req, _ := http.NewRequestWithContext(context.Background(), "POST", "https://"+name+"/mcp/k/x", nil)
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		return string(b), err
	}
	conn := NewName("h3h3h3h3", "zone.test")
	if body, err := get(conn); err != nil || body != "connector "+conn {
		t.Fatalf("the connector, with public roots alone: %q %v", body, err)
	}
	var invalid x509.HostnameError
	if _, err := get(NewName("h3h3h3h3", "d.zone.test")); !errors.As(err, &invalid) {
		t.Fatalf("a connector under the sealed zone: %v, want a name the wildcard doesn't cover", err)
	}
}
