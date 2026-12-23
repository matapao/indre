package transport

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// plenty is more streams than a test opens, where their number isn't the test.
const plenty = 1024

// hub is a NATS server on 127.0.0.1 for one test, and a client of it.
func hub(t *testing.T) func() *nats.Conn {
	t.Helper()
	s, err := server.NewServer(&server.Options{Host: "127.0.0.1", Port: -1, NoLog: true, NoSigs: true})
	if err != nil {
		t.Fatal(err)
	}
	go s.Start()
	if !s.ReadyForConnections(5 * time.Second) {
		t.Fatal("nats server not ready")
	}
	t.Cleanup(s.Shutdown)
	return func() *nats.Conn {
		nc, err := nats.Connect(s.ClientURL())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(nc.Close)
		return nc
	}
}

// selfSigned is a certificate for name, and a pool that trusts it.
func selfSigned(t *testing.T, name string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// A device's HTTPS reaches the host's server through the tunnel whole, with a
// post-quantum hybrid key exchange, and nothing on the subjects is plaintext.
func TestHTTPSThroughTunnel(t *testing.T) {
	connect := hub(t)
	host, gw, spy := connect(), connect(), connect()
	const name, secret = "app--h1.example.test", "the page only the host and the device read"

	var mu sync.Mutex
	var seen bytes.Buffer
	if _, err := spy.Subscribe("tunnel.>", func(m *nats.Msg) { mu.Lock(); seen.Write(m.Data); mu.Unlock() }); err != nil {
		t.Fatal(err)
	}

	ln, err := Listen(host, "h1", plenty)
	if err != nil {
		t.Fatal(err)
	}
	cert, pool := selfSigned(t, name)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, secret+strings.Repeat(".", 100_000)) // more than a chunk
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.Serve(tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}))
	}()
	t.Cleanup(func() { _ = srv.Close() })

	var curve tls.CurveID
	client := &http.Client{Transport: &http.Transport{
		DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, err := Dial(ctx, gw, "h1", nil)
			if err != nil {
				return nil, err
			}
			tc := tls.Client(c, &tls.Config{ServerName: name, RootCAs: pool, MinVersion: tls.VersionTLS13})
			if err := tc.HandshakeContext(ctx); err != nil {
				return nil, err
			}
			curve = tc.ConnectionState().CurveID
			return tc, nil
		},
	}}
	t.Cleanup(client.CloseIdleConnections)
	for i := range 3 { // a kept connection, used again
		req, _ := http.NewRequestWithContext(context.Background(), "GET", "https://"+name+"/", nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("get %d: %v", i, err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if !strings.HasPrefix(string(body), secret) || len(body) != len(secret)+100_000 {
			t.Fatalf("get %d: body of %d bytes", i, len(body))
		}
	}
	if curve != tls.X25519MLKEM768 {
		t.Errorf("key exchange %v, want X25519MLKEM768", curve)
	}
	_ = spy.Flush()
	mu.Lock()
	defer mu.Unlock()
	if seen.Len() < 100_000 {
		t.Fatalf("the spy saw %d bytes: the stream didn't go over the subjects", seen.Len())
	}
	if bytes.Contains(seen.Bytes(), []byte(secret)) || bytes.Contains(seen.Bytes(), []byte("GET /")) {
		t.Fatal("plaintext on the subjects")
	}
}

// A bad host must fail before touching the connection, including on the
// control channel. A nil connection would otherwise give ErrInvalidConnection.
func TestHostToken(t *testing.T) {
	for _, host := range []string{"", ".", "*", ">", "a.b", "a.*", ".a", "a.", "a b", "a\tb", "a\rb", "a\nb", "a\fb", "a\u00a0b", "a\x00b", "\xff"} {
		if _, err := Dial(t.Context(), nil, host, nil); !errors.Is(err, nats.ErrBadSubject) {
			t.Errorf("Dial(%q): %v", host, err)
		}
		if _, err := DialName(t.Context(), nil, host, "example.test"); !errors.Is(err, nats.ErrBadSubject) {
			t.Errorf("DialName(%q): %v", host, err)
		}
		if _, err := Listen(nil, host, plenty); !errors.Is(err, nats.ErrBadSubject) {
			t.Errorf("Listen(%q): %v", host, err)
		}
		if _, err := DialControl(t.Context(), nil, host, "example.test"); !errors.Is(err, nats.ErrBadSubject) {
			t.Errorf("DialControl(%q): %v", host, err)
		}
		if _, err := ListenControl(nil, host, plenty); !errors.Is(err, nats.ErrBadSubject) {
			t.Errorf("ListenControl(%q): %v", host, err)
		}
	}
	// Fixed aliases can be shorter than DNS gateway IDs. Only standalone
	// * and > tokens are NATS wildcards.
	connect := hub(t)
	nc, gw := connect(), connect()
	for _, host := range []string{"h1", "Desk_A-1", "romø", "desk*east", "a>b"} {
		ln, err := Listen(nc, host, plenty)
		if err != nil {
			t.Fatalf("Listen(%q): %v", host, err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		c, err := DialName(ctx, gw, host, "example.test")
		cancel()
		if err != nil {
			t.Fatalf("DialName(%q): %v", host, err)
		}
		_ = c.Close()
		in, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		_ = in.Close()
	}
}

// A host refuses an open it can't read; a host nobody serves gives no stream.
func TestDialRefused(t *testing.T) {
	connect := hub(t)
	gw := connect()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := Dial(ctx, gw, "nobody", nil); !errors.Is(err, nats.ErrNoResponders) {
		t.Fatalf("a host that isn't there is known at once: %v", err)
	}
	host := connect()
	if _, err := Listen(host, "h2", plenty); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"../x", strings.Repeat("x", streamLen-1) + ".", strings.Repeat("*", streamLen)} {
		res, err := gw.Request("tunnel.h2.open", []byte(token), 2*time.Second)
		if err != nil || string(res.Data) != "bad open" {
			t.Fatalf("bad open %q answered %v %v", token, res, err)
		}
	}
}

// The bytes Dial sends with the open are the host's first to read, before
// what is written after; and the host's answer comes back.
func TestFirstBytes(t *testing.T) {
	connect := hub(t)
	host, gw := connect(), connect()
	ln, err := Listen(host, "h3", plenty)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			got <- err.Error()
			return
		}
		b := make([]byte, 5)
		_, _ = io.ReadFull(c, b)
		_, _ = c.Write([]byte("back"))
		rest := make([]byte, 5)
		_, _ = io.ReadFull(c, rest)
		got <- string(b) + "|" + string(rest)
		_ = c.Close()
	}()
	c, err := Dial(ctx, gw, "h3", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	b := make([]byte, 4)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "back" {
		t.Fatalf("answer %q %v", b, err)
	}
	if _, err := c.Write([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if s := <-got; s != "hello|world" {
		t.Fatalf("the host read %q", s)
	}
}

// A device's TLS to the gateway's address reaches the host its name routes to,
// whatever its case; a name with no route gets nothing.
func TestGateway(t *testing.T) {
	connect := hub(t)
	host, gwc := connect(), connect()
	const fixed = "gw.example.test"
	ln, err := Listen(host, "h3h3h3h3", plenty)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{fixed, "other.example.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	var hostsMu sync.Mutex
	var hosts []string
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hostsMu.Lock()
			hosts = append(hosts, r.Host)
			hostsMu.Unlock()
			_, _ = io.WriteString(w, "ok")
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.Serve(tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}))
	}()
	t.Cleanup(func() { _ = srv.Close() })

	pub, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		_ = Gateway(ctx, pub, gwc, GatewayConf{Routes: map[string]string{fixed: "h3h3h3h3"}})
	}()
	get := func(name string) (string, error) {
		client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13},
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", pub.Addr().String())
			},
		}}
		defer client.CloseIdleConnections()
		req, _ := http.NewRequestWithContext(context.Background(), "GET", "https://"+name+"/", nil)
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		return string(b), err
	}
	for _, name := range []string{fixed, "GW.example.test"} {
		if body, err := get(name); err != nil || body != "ok" {
			t.Errorf("%s: %q %v", name, body, err)
		}
	}
	hostsMu.Lock()
	if strings.Join(hosts, " ") != fixed+" GW.example.test" {
		t.Errorf("the host was asked for %v", hosts)
	}
	hostsMu.Unlock()
	if body, err := get("other.example.test"); err == nil {
		t.Errorf("a name with no route was answered: %q", body)
	}
}

func TestHubTransport(t *testing.T) {
	for _, address := range []string{"tls://hub.test:4222", "nats://127.0.0.1:4222", "nats://[::1]:4222"} {
		if err := CheckHub(address); err != nil {
			t.Errorf("%q: %v", address, err)
		}
	}
	for _, address := range []string{"hub.test", "nats://hub.test:4222", "tls://test:fake@hub.test", "tls://hub.test?token=fake", "tls://hub.test/#fake", "tls://hub.test,nats://hub.test", "tls://hub.test/path"} {
		if err := CheckHub(address); err == nil || strings.Contains(err.Error(), "fake") {
			t.Errorf("unsafe hub handling: %v", err)
		}
	}
}

func TestConcurrentReadDeadlines(t *testing.T) {
	nc := hub(t)()
	sub, err := nc.SubscribeSync("test.in")
	if err != nil {
		t.Fatal(err)
	}
	c, err := stream(nc, "test.out", sub, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	read := func(errs chan<- error) { _, err := c.Read(make([]byte, 1)); errs <- err }
	check := func(errs <-chan error, want error) {
		t.Helper()
		select {
		case err := <-errs:
			if !errors.Is(err, want) {
				t.Fatalf("read: got %v want %v", err, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("stuck reader")
		}
	}
	errs := make(chan error, 2)
	go read(errs)
	go read(errs)
	if err := c.SetDeadline(time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	check(errs, os.ErrDeadlineExceeded)
	check(errs, os.ErrDeadlineExceeded)
	if _, err := c.Write([]byte("x")); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("write: %v", err)
	}
	if err := c.SetDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	go read(errs)
	go read(errs)
	if err := nc.Publish("test.in", []byte("xy")); err != nil {
		t.Fatal(err)
	}
	check(errs, nil)
	check(errs, nil)
	go read(errs)
	go read(errs)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	check(errs, net.ErrClosed)
	check(errs, net.ErrClosed)
	if _, err := c.Write([]byte("x")); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("write after close: %v", err)
	}
}

func TestStreamLifetime(t *testing.T) {
	dev, peer := net.Pipe()
	host, gateway := net.Pipe()
	t.Cleanup(func() { _ = peer.Close(); _ = host.Close(); _ = dev.Close(); _ = gateway.Close() })
	done := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	go func() { bridge(ctx, dev, dev, gateway); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stream with no EOF lived past its limit")
	}
}

// Hold the second dial open while the other endpoint sends to an absent
// subscriber. The server processes that publish before the reconnect.
type pausedDialer struct {
	ctx            context.Context
	attempts       atomic.Int32
	paused, resume chan struct{}
}

func (d *pausedDialer) Dial(network, address string) (net.Conn, error) {
	if d.attempts.Add(1) == 2 {
		close(d.paused)
		select {
		case <-d.resume:
		case <-d.ctx.Done():
			return nil, d.ctx.Err()
		}
	}
	return (&net.Dialer{}).DialContext(d.ctx, network, address)
}

func TestReconnectEndsStream(t *testing.T) {
	for _, lost := range []string{"chunk", "EOF"} {
		t.Run(lost, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			peer := hub(t)()
			d := &pausedDialer{ctx: ctx, paused: make(chan struct{}), resume: make(chan struct{})}
			nc, err := ConnectHub(peer.ConnectedUrl(), nats.SetCustomDialer(d))
			if err != nil {
				t.Fatal(err)
			}
			defer nc.Close()
			host, gw := nc, peer
			if lost == "EOF" {
				host, gw = peer, nc
			}
			ln, err := Listen(host, "testhost", plenty)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = ln.Close() }()
			open := func() (net.Conn, net.Conn) {
				t.Helper()
				a, err := Dial(ctx, gw, "testhost", nil)
				if err != nil {
					t.Fatal(err)
				}
				b, err := ln.Accept()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
				if host == nc {
					return a, b
				}
				return b, a
			}
			send, recv := open()
			roundtrip := func(send, recv net.Conn) {
				t.Helper()
				deadline, _ := ctx.Deadline()
				if err := recv.SetReadDeadline(deadline); err != nil {
					t.Fatal(err)
				}
				if _, err := send.Write([]byte("A")); err != nil {
					t.Fatal(err)
				}
				var b [1]byte
				if _, err := io.ReadFull(recv, b[:]); err != nil || b[0] != 'A' {
					t.Fatalf("read %q: %v", b, err)
				}
			}
			roundtrip(send, recv)
			connected := nc.StatusChanged(nats.CONNECTED)
			defer nc.RemoveStatusListener(connected)
			if err := nc.ForceReconnect(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-d.paused:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if lost == "EOF" {
				err = send.Close()
			} else {
				_, err = send.Write([]byte("B"))
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := peer.FlushWithContext(ctx); err != nil {
				t.Fatal(err)
			}
			close(d.resume)
			select {
			case <-connected:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if err := nc.FlushWithContext(ctx); err != nil {
				t.Fatal(err)
			}
			if lost == "chunk" {
				// The end that kept its connection is told the stream is over, and waits for nothing.
				deadline, _ := ctx.Deadline()
				if err := send.SetReadDeadline(deadline); err != nil {
					t.Fatal(err)
				}
				var b [1]byte
				if _, err := send.Read(b[:]); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
					t.Errorf("the other end of a lost stream read %q: %v", b, err)
				}
			}
			var b [1]byte
			if _, err := recv.Read(b[:]); !errors.Is(err, net.ErrClosed) {
				t.Errorf("read %q after a lost %s: %v", b, lost, err)
			}
			if _, err := recv.Write([]byte("stale")); !errors.Is(err, net.ErrClosed) {
				t.Errorf("write on stale stream: %v", err)
			}
			roundtrip(open())
		})
	}
}

func TestSlowSubscriptionEndsStream(t *testing.T) {
	nc := hub(t)()
	nc.SetErrorHandler(func(*nats.Conn, *nats.Subscription, error) {})
	sub, err := nc.SubscribeSync("test.in")
	if err != nil {
		t.Fatal(err)
	}
	if err := sub.SetPendingLimits(1, 64); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"first", "second"} {
		if err := nc.Publish("test.in", []byte(p)); err != nil {
			t.Fatal(err)
		}
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
	if n, err := sub.Dropped(); err != nil || n != 1 {
		t.Fatalf("expected one dropped message, got %d, %v", n, err)
	}
	// Start the receive pump only after the subscription has a known gap.
	c, err := stream(nc, "test.out", sub, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	for range 2 {
		if n, err := c.Read(make([]byte, 8)); n != 0 || !errors.Is(err, net.ErrClosed) {
			t.Errorf("read after loss: %d,%v", n, err)
		}
	}
	if _, err := c.Write([]byte("more")); !errors.Is(err, net.ErrClosed) {
		t.Errorf("stream still writable: %v", err)
	}
}

func TestCancelGatewayHello(t *testing.T) {
	dev, peer := net.Pipe()
	defer func() { _ = peer.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { forward(ctx, dev, nil, nil, nil, GatewayConf{}); close(done) }()
	if _, err := peer.Write([]byte{22}); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("gateway still waiting for a TLS hello after cancellation")
	}
}

// droppingDialer connects once; then the hub is unreachable, until the test ends.
type droppingDialer struct {
	attempts atomic.Int32
	dropped  chan struct{}
}

func (d *droppingDialer) Dial(network, address string) (net.Conn, error) {
	switch d.attempts.Add(1) {
	case 1:
		return (&net.Dialer{}).Dial(network, address)
	case 2:
		close(d.dropped)
	}
	return nil, errors.New("the hub is unreachable")
}

// An open a host accepts while its client is disconnected, its stream dead from the
// start, is refused: the gateway never bridges a device to it.
func TestOpenWhileDisconnectedIsRefused(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	newConn := hub(t)
	gw := newConn()
	d := &droppingDialer{dropped: make(chan struct{})}
	host, err := ConnectHub(gw.ConnectedUrl(), nats.SetCustomDialer(d), nats.ReconnectWait(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	ln, err := Listen(host, "testhost", plenty)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	// An open as it waited in the host's subscription when its client disconnected.
	probe, err := gw.SubscribeSync("probe")
	if err != nil {
		t.Fatal(err)
	}
	answers, err := gw.SubscribeSync("answer")
	if err != nil {
		t.Fatal(err)
	}
	if err := gw.PublishMsg(&nats.Msg{Subject: "probe", Reply: "answer", Header: offer(), Data: []byte(newStream() + "/" + NewName("testhost", "zone.test"))}); err != nil {
		t.Fatal(err)
	}
	m, err := probe.NextMsgWithContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.ForceReconnect(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.dropped:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go ln.opened(m)
	answer, err := answers.NextMsgWithContext(ctx)
	if err != nil || string(answer.Data) != "no stream" || len(ln.slots) != 0 {
		t.Fatalf("answered %v, %v, and holds %d", answer, err, len(ln.slots))
	}
}

// A gateway that gives up on an open ends the stream at the host, which may
// have taken it with its answer late.
func TestAbandonedOpenEndsAtTheHost(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	newConn := hub(t)
	gw, host := newConn(), newConn()
	opens, err := host.SubscribeSync(dataChannel + ".testhost.open")
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Flush(); err != nil {
		t.Fatal(err)
	}
	dctx, giveUp := context.WithCancel(ctx)
	dialed := make(chan error, 1)
	go func() {
		_, err := Dial(dctx, gw, "testhost", nil)
		dialed <- err
	}()
	open, err := opens.NextMsgWithContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The host takes the stream, and has yet to answer when the gateway gives up.
	up, err := host.SubscribeSync(dataChannel + ".testhost." + string(open.Data[:streamLen]) + ".up")
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Flush(); err != nil {
		t.Fatal(err)
	}
	giveUp()
	if err := <-dialed; err == nil {
		t.Fatal("dialed")
	}
	m, err := up.NextMsgWithContext(ctx)
	if err != nil || len(m.Data) != 0 || m.Header.Get(seqHeader) != "0" {
		t.Fatalf("the host received %v, %v", m, err)
	}

	// One that was stalled, and takes it only now, hears it at its own first message.
	_, _ = up.Unsubscribe(), opens.Unsubscribe() // the hub tells only one of a client's subscriptions
	ln, err := Listen(host, "testhost", plenty)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if err := gw.PublishMsg(&nats.Msg{Subject: open.Subject, Reply: open.Reply, Header: open.Header, Data: open.Data}); err != nil {
		t.Fatal(err)
	}
	late, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := late.Write([]byte("an answer")); err != nil {
		t.Fatal(err)
	}
	deadline, _ := ctx.Deadline()
	_ = late.SetReadDeadline(deadline)
	if _, err := late.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a stream that nobody waits for: %v", err)
	}
}
