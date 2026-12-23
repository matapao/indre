package transport

// What each end is told when the other, or the hub, isn't there (S3, S10).

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// gatewayFor serves conf on 127.0.0.1 until the test ends, which waits for it
// to return.
func gatewayFor(t *testing.T, nc *nats.Conn, conf GatewayConf) (address string) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = Gateway(ctx, ln, nc, conf); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the gateway didn't return")
		}
	})
	return ln.Addr().String()
}

// getVia asks for name at address, over TLS that trusts pool.
func getVia(t *testing.T, address, name string, pool *x509.CertPool) (int, error) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", address)
		},
	}}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+name+"/", nil)
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}

func TestGatewaySaysWhatHappened(t *testing.T) {
	const zone = "c.example"
	connect := hub(t)
	host := connect()
	if _, err := host.Subscribe("control.h2h2h2h2.open", func(m *nats.Msg) { _ = m.Respond([]byte("no")) }); err != nil {
		t.Fatal(err)
	}
	if err := host.Flush(); err != nil {
		t.Fatal(err)
	}
	cert, pool := selfSigned(t, "*."+zone)
	address := gatewayFor(t, connect(), GatewayConf{Control: true, ConnZone: zone,
		Cert: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil }})
	for host, want := range map[string]int{"h1h1h1h1": http.StatusServiceUnavailable, "h2h2h2h2": http.StatusBadGateway} {
		if got, err := getVia(t, address, NewName(host, zone), pool); err != nil || got != want {
			t.Errorf("%s: got %d %v, want %d", host, got, err, want)
		}
	}
	late := httptest.NewRecorder()
	unopened(context.DeadlineExceeded).ServeHTTP(late, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if late.Code != http.StatusGatewayTimeout {
		t.Errorf("a host that doesn't answer in time: %d", late.Code)
	}
}

func TestGatewayAnswersItsOwnNames(t *testing.T) {
	const own = "own.example"
	cert, pool := selfSigned(t, own)
	address := gatewayFor(t, hub(t)(), GatewayConf{
		Local: map[string]http.Handler{own: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })},
		Cert:  func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil },
	})
	if got, err := getVia(t, address, own, pool); err != nil || got != http.StatusTeapot {
		t.Errorf("got %d %v", got, err)
	}
}

// A handler may take the connection over, and has it until one of them closes it.
func TestGatewayHandsAConnectionOver(t *testing.T) {
	const own = "own.example"
	cert, pool := selfSigned(t, own)
	address := gatewayFor(t, hub(t)(), GatewayConf{
		Local: map[string]http.Handler{own: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			c, rw, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_, _ = io.CopyN(c, rw, 4)
			}()
		})},
		Cert: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil },
	})
	c, err := (&tls.Dialer{Config: &tls.Config{RootCAs: pool, ServerName: own, MinVersion: tls.VersionTLS12}}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: "+own+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(c, "ping"); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(c); err != nil || string(got) != "ping" {
		t.Fatalf("%q %v", got, err)
	}
}

// A host that doesn't accept yet has answered those who wait, until there are
// too many. One that stops ends those nobody took.
func TestStreamsWaitForAccept(t *testing.T) {
	connect := hub(t)
	ln, err := Listen(connect(), "h1h1h1h1", plenty)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	gw := connect()
	waiting := make([]net.Conn, unaccepted)
	for i := range waiting {
		if waiting[i], err = Dial(ctx, gw, "h1h1h1h1", nil); err != nil {
			t.Fatalf("stream %d: %v", i, err)
		}
	}
	if _, err := Dial(ctx, gw, "h1h1h1h1", nil); !errors.Is(err, ErrRefused) {
		t.Fatalf("one too many: %v", err)
	}
	if c, err := ln.Accept(); err != nil || c.Close() != nil {
		t.Fatal(err)
	}
	if waiting[0], err = Dial(ctx, gw, "h1h1h1h1", nil); err != nil {
		t.Fatalf("after one was taken: %v", err)
	}
	// One that ended while it waited frees its slot for the next, once the host has learned of it.
	_ = waiting[5].Close()
	for {
		if waiting[5], err = Dial(ctx, gw, "h1h1h1h1", nil); err == nil {
			break
		}
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("after one ended: %v", err)
		}
	}
	_ = ln.Close()
	if c, err := ln.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("accepted after it closed: %v %v", c, err)
	}
	for i, c := range waiting {
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Fatalf("stream %d after the host stopped: %v", i, err)
		}
	}
}

// What looks like the hub's own answer is no opening, and doesn't end the
// listener.
func TestListenerOutlivesAStrangeOpening(t *testing.T) {
	connect := hub(t)
	ln, err := Listen(connect(), "h1h1h1h1", plenty)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	gw := connect()
	open, _, _ := DataSubjects("h1h1h1h1")
	if err := gw.PublishMsg(&nats.Msg{Subject: open, Header: nats.Header{"Status": {"503"}}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := Dial(ctx, gw, "h1h1h1h1", nil); err != nil {
		t.Fatal(err)
	}
}

// Before its first connection to the hub, a gateway waits for it as long as
// the caller does.
func TestDialBeforeTheHub(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	hold := make(chan struct{})
	taken := make(chan struct{}, 1)
	through := hub(t)().ConnectedAddr()
	go func() { // a way to the hub that opens later
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case taken <- struct{}{}:
			default:
			}
			go func() {
				defer func() { _ = c.Close() }()
				<-hold
				up, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", through)
				if err != nil {
					return
				}
				go func() { _, _ = io.Copy(up, c); _ = up.Close() }()
				_, _ = io.Copy(c, up)
			}()
		}
	}()
	nc, err := ConnectHub("nats://"+ln.Addr().String(), nats.RetryOnFailedConnect(true), nats.Timeout(50*time.Millisecond),
		nats.ReconnectWait(10*time.Millisecond), nats.MaxReconnects(-1))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	<-taken
	short, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := Dial(short, nc, "h1h1h1h1", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("while the hub is unreachable: %v", err)
	}
	close(hold)
	long, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := Dial(long, nc, "h1h1h1h1", nil); !errors.Is(err, ErrNoHost) {
		t.Errorf("once it is there: %v", err)
	}
}

func TestGatewayRefusesRoutesToNowhere(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	for _, conf := range []GatewayConf{
		{Routes: map[string]string{"a.example": "two.tokens"}}, {Routes: map[string]string{"A.example": "h1h1h1h1"}},
		{Routes: map[string]string{"": "h1h1h1h1"}},
		{Edge: map[string]string{"a..example": "h1h1h1h1"}}, {Edge: map[string]string{"a.example": "*"}},
		{Edge: map[string]string{"a.example": "h1h1h1h1"}}, {Local: map[string]http.Handler{"a.example": http.NotFoundHandler()}},
		{Local: map[string]http.Handler{"A.example": http.NotFoundHandler()}}, {Local: map[string]http.Handler{"a.example": nil}},
	} {
		if err := Gateway(t.Context(), ln, nil, conf); err == nil || !strings.HasPrefix(err.Error(), "no ") {
			t.Errorf("%v: %v", conf, err)
		}
	}
	// TLS that passes is never read further, so any name a caller's hello can carry has a route.
	if err := (GatewayConf{Routes: map[string]string{"my_app.example": "h1h1h1h1"}}).check(); err != nil {
		t.Error(err)
	}
}

// A caller can tell a stream the host reset from one it ended, wherever its
// TLS ends.
func TestGatewayTellsAResetFromAnEnd(t *testing.T) {
	const name, passed = "edge.example", "fixed.example"
	connect := hub(t)
	ln, err := Listen(connect(), "h1h1h1h1", plenty)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	cert, pool := selfSigned(t, name)
	address := gatewayFor(t, connect(), GatewayConf{Edge: map[string]string{name: "h1h1h1h1"}, Routes: map[string]string{passed: "h1h1h1h1"},
		Cert: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil }})
	for _, reset := range []bool{false, true} {
		c, err := (&tls.Dialer{Config: &tls.Config{RootCAs: pool, ServerName: name, MinVersion: tls.VersionTLS12}}).DialContext(t.Context(), "tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		host, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(host, "an answer"); err != nil {
			t.Fatal(err)
		}
		// Read it first: a reset may take what still waits with it.
		got := make([]byte, len("an answer"))
		if _, err := io.ReadFull(c, got); err != nil || string(got) != "an answer" {
			t.Fatalf("%q %v", got, err)
		}
		if c, ok := host.(*conn); ok && reset {
			c.reset()
		} else {
			_ = host.Close()
		}
		if n, err := c.Read(got); n != 0 || errors.Is(err, io.EOF) == reset {
			t.Errorf("reset %v: %d %v", reset, n, err)
		}
		_, _ = c.Close(), host.Close()
	}
	// TLS that passes unread, as far as the caller's socket shows it.
	c, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	go func() {
		_ = tls.Client(peekWriter{c}, &tls.Config{ServerName: passed, MinVersion: tls.VersionTLS12}).HandshakeContext(t.Context())
	}()
	host, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := host.(*conn); ok {
		h.reset()
	}
	if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("a passed stream that was cut: %v", err)
	}
}

// A caller that says it will send no more still gets the whole answer.
func TestGatewayCallerEndsFirst(t *testing.T) {
	const name = "edge.example"
	connect := hub(t)
	ln, err := Listen(connect(), "h1h1h1h1", plenty)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	cert, pool := selfSigned(t, name)
	address := gatewayFor(t, connect(), GatewayConf{Edge: map[string]string{name: "h1h1h1h1"},
		Cert: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil }})
	raw, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	c := tls.Client(raw, &tls.Config{RootCAs: pool, ServerName: name, MinVersion: tls.VersionTLS12})
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, "a question"); err != nil {
		t.Fatal(err)
	}
	host, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()
	if _, err := io.ReadFull(host, make([]byte, len("a question"))); err != nil {
		t.Fatal(err)
	}
	if err := c.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	answer := strings.Repeat("an answer ", chunk) // more than a window, so the caller's end is received long before it
	go func() { _, _ = io.WriteString(host, answer); _ = host.Close() }()
	if got, err := io.ReadAll(c); err != nil || string(got) != answer {
		t.Errorf("%d of %d: %v", len(got), len(answer), err)
	}
}

// The host has a while for that answer, and no longer.
func TestBridgeEndsAfterItsCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		caller, c := net.Pipe()
		tunnel, host := net.Pipe()
		start := time.Now()
		bridge(t.Context(), c, peekWriter{c}, tunnel) // a caller that has ended, and a host that says nothing
		if took := time.Since(start); took != rest {
			t.Errorf("held for %v", took)
		}
		for _, end := range []net.Conn{caller, host} {
			if _, err := end.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
				t.Errorf("an end wasn't told: %v", err)
			}
		}
	})
}

// A host whose stream can end one way receives the caller's end, and the
// bridge ends as soon as the host does.
func TestBridgePassesTheEndOn(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	tunnel, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	host, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = io.Copy(io.Discard, host) // until the caller's end arrives
		_ = host.Close()
	}()
	caller, c := net.Pipe()
	defer func() { _ = caller.Close() }()
	done := make(chan time.Duration, 1)
	start := time.Now()
	go func() {
		bridge(t.Context(), c, peekWriter{c}, tunnel)
		done <- time.Since(start)
	}()
	select {
	case took := <-done:
		if took >= rest {
			t.Errorf("held for %v", took)
		}
	case <-time.After(rest):
		t.Fatal("the host never received the caller's end")
	}
}

// peekWriter sends a TLS hello and reads nothing, so the test sees the socket.
type peekWriter struct{ net.Conn }

func (peekWriter) Read([]byte) (int, error) { return 0, io.EOF }
func (peekWriter) Close() error             { return nil }

func TestDialErrors(t *testing.T) {
	connect := hub(t)
	gw, host := connect(), connect()
	if _, err := host.Subscribe("tunnel.h2.open", func(m *nats.Msg) { _ = m.Respond([]byte(strings.Repeat("x", 5000))) }); err != nil {
		t.Fatal(err)
	}
	if err := host.Flush(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := Dial(ctx, gw, "h1", nil); !errors.Is(err, ErrNoHost) || !errors.Is(err, nats.ErrNoResponders) {
		t.Errorf("nobody there: %v", err)
	}
	if _, err := Dial(ctx, gw, "h2", nil); !errors.Is(err, ErrRefused) || len(err.Error()) > 200 {
		t.Errorf("refused, in few words: %v", err)
	}
}

// lateConn closes once the test lets it.
type lateConn struct {
	net.Conn
	let chan struct{}
}

func (c lateConn) Close() error {
	<-c.let
	return c.Conn.Close()
}

// A gateway that stops has ended every stream it carried before it returns.
func TestGatewayWaitsForItsStreams(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		_, c := net.Pipe()
		last := lateConn{c, make(chan struct{})}
		ln := &oneConn{conn: make(chan net.Conn, 1), done: ctx.Done()}
		ln.conn <- last
		returned := make(chan error, 1)
		go func() { returned <- Gateway(ctx, ln, nil, GatewayConf{}) }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if len(returned) != 0 {
			t.Error("it returned before the last had closed")
		}
		close(last.let)
		if err := <-returned; err != nil {
			t.Error(err)
		}
	})
}

// A caller has a while to say a name, and as long again until its stream is
// open. A stream has half a day.
func TestGatewayTimes(t *testing.T) {
	const own = "own.example"
	synctest.Test(t, func(t *testing.T) {
		cert, pool := selfSigned(t, own)
		conf := GatewayConf{Local: map[string]http.Handler{own: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _, _ = http.NewResponseController(w).Hijack() // and never closes it
		})}}
		// A pipe holds nothing, and the caller reads no ticket.
		tc := &tls.Config{Certificates: []tls.Certificate{cert}, SessionTicketsDisabled: true, MinVersion: tls.VersionTLS12}
		asks := &tls.Config{RootCAs: pool, ServerName: own, MinVersion: tls.VersionTLS12}
		for name, tt := range map[string]struct {
			does func(caller net.Conn)
			want time.Duration
		}{
			"says no name":     {func(net.Conn) {}, 10 * time.Second},
			"says it, no more": {func(c net.Conn) { _ = tls.Client(peekWriter{c}, asks).HandshakeContext(t.Context()) }, 10 * time.Second},
			"has a long stream": {func(c net.Conn) {
				_, _ = io.WriteString(tls.Client(c, asks), "GET / HTTP/1.1\r\nHost: "+own+"\r\n\r\n")
			}, 12 * time.Hour},
		} {
			caller, c := net.Pipe()
			start := time.Now()
			go forward(t.Context(), c, nil, conf.nameTable(), tc, conf)
			tt.does(caller)
			_, _ = io.Copy(io.Discard, caller) // until the gateway closes it
			if took := time.Since(start); took != tt.want {
				t.Errorf("one that %s: %v", name, took)
			}
		}
	})
}

// A gateway holds so many connections, and closes one more at once (I20).
func TestGatewayHoldsSoMany(t *testing.T) {
	const name = "fixed.example"
	connect := hub(t)
	ln, err := Listen(connect(), "h1h1h1h1", plenty)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	address := gatewayFor(t, connect(), GatewayConf{Routes: map[string]string{name: "h1h1h1h1"}, Most: 1})
	dial := func() net.Conn {
		c, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	dev := dial()
	go func() {
		_ = tls.Client(dev, &tls.Config{ServerName: name, MinVersion: tls.VersionTLS12}).HandshakeContext(t.Context())
	}()
	if _, err := ln.Accept(); err != nil {
		t.Fatal(err)
	}
	second := dial()
	_ = second.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := second.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("one connection too many was kept: %v", err)
	}
}

// A peer that is gone for good can't say so. The hub does, at the next message
// sent to it, and what the peer sent before that is still read.
func TestStreamEndsWithoutItsPeer(t *testing.T) {
	for _, flow := range []bool{true, false} {
		a, b := flowPair(t)
		for _, c := range []*conn{a, b} {
			c.mu.Lock()
			if !flow {
				c.flow = nil
			}
			c.mu.Unlock()
		}
		_, err := b.Write([]byte("before"))
		flowCheck(t, err)
		flowCheck(t, b.nc.Flush())
		b.nc.Close()
		for { // the hub drops all of the host's subscriptions at once
			// One that comes before that is answered by nobody, so none is waited for long.
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			c, err := Dial(ctx, a.nc, "testhost", nil)
			cancel()
			if errors.Is(err, ErrNoHost) {
				break
			}
			if err == nil {
				_ = c.Close()
			}
		}
		_, err = a.Write([]byte("a question"))
		flowCheck(t, err)
		if got, err := io.ReadAll(a); string(got) != "before" || err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("flow control %v: read %q, %v", flow, got, err)
		}
		if _, err := a.Write([]byte("another")); !errors.Is(err, net.ErrClosed) {
			t.Errorf("flow control %v: wrote to nobody: %v", flow, err)
		}
	}
}

// A host holds as many streams as its caller said, whether they are accepted
// or not. One more is refused, until one of them closes.
func TestListenerHoldsSoMany(t *testing.T) {
	connect := hub(t)
	ln, err := Listen(connect(), "h1h1h1h1", 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if n, _, err := ln.open.PendingLimits(); err != nil || n != 1024 {
		t.Errorf("%d openings are kept for a host that stalls: %v", n, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	gw := connect()
	dial := func() (net.Conn, error) { return Dial(ctx, gw, "h1h1h1h1", nil) }
	first, err := dial()
	if err != nil {
		t.Fatal(err)
	}
	taken, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // one that waits for Accept, and that ends there, makes room for the next
		waits, err := dial()
		if err != nil {
			t.Fatal(err)
		}
		_ = waits.Close()
		if err := gw.Flush(); err != nil {
			t.Fatal(err)
		}
		waiting := <-ln.conns
		waiting.mu.Lock()
		for waiting.err == nil {
			waiting.changed.Wait()
		}
		waiting.mu.Unlock()
		ln.conns <- waiting
	}
	if _, err := dial(); err != nil {
		t.Fatal(err)
	}
	if _, err := dial(); !errors.Is(err, ErrRefused) {
		t.Fatalf("one too many: %v", err)
	}
	_ = first.Close() // which frees nothing until the host closes its own end, and it does once
	if _, err := taken.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if _, err := dial(); !errors.Is(err, ErrRefused) {
		t.Fatalf("the host still held it: %v", err)
	}
	_, _ = taken.Close(), taken.Close()
	if _, err := dial(); err != nil {
		t.Fatalf("after one closed: %v", err)
	}
	if _, err := dial(); !errors.Is(err, ErrRefused) {
		t.Fatalf("closed twice, it freed two: %v", err)
	}
	if _, err := Listen(connect(), "h2h2h2h2", 0); err == nil {
		t.Error("a listener that holds nothing")
	}
}

// A host hears that its hub refuses it, as it asks or later, or is gone for good.
func TestListenerEndsWithItsHub(t *testing.T) {
	accepted := func(ln net.Listener) error {
		t.Helper()
		got := make(chan error, 1)
		go func() { _, err := ln.Accept(); got <- err }()
		select {
		case err := <-got:
			return err
		case <-time.After(5 * time.Second):
			t.Fatal("the listener waits for a hub that is gone")
			return nil
		}
	}
	hub := func(port int, host string) *server.Options {
		return &server.Options{Host: "127.0.0.1", Port: port, NoLog: true, NoSigs: true, Users: []*server.User{
			{Username: "host", Password: "host", Permissions: &server.Permissions{
				Subscribe: &server.SubjectPermission{Allow: []string{"tunnel." + host + ".*", "tunnel." + host + ".*.up"}}}},
		}}
	}
	opts := hub(-1, "h1")
	s, err := server.NewServer(opts)
	if err != nil {
		t.Fatal(err)
	}
	go s.Start()
	t.Cleanup(s.Shutdown)
	if !s.ReadyForConnections(5 * time.Second) {
		t.Fatal("nats server not ready")
	}
	nc, err := ConnectHub(s.ClientURL(), nats.UserInfo("host", "host"), nats.ReconnectWait(10*time.Millisecond), nats.ReconnectJitter(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	listen := func(host string) *Listener {
		t.Helper()
		l, err := Listen(nc, host, plenty)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	if _, err := Listen(nc, "h2", plenty); !errors.Is(err, nats.ErrPermissionViolation) {
		t.Errorf("the hub refused the subscription: %v", err)
	}
	before := listen("h1")
	if err := s.ReloadOptions(hub(opts.Port, "h2")); err != nil { // which ends the connections it changes
		t.Fatal(err)
	}
	if err := accepted(before); !errors.Is(err, nats.ErrPermissionViolation) {
		t.Errorf("the hub refused it later: %v", err)
	}
	after := listen("h2")
	stranger := hub(opts.Port, "h2")
	stranger.Users[0].Password = "another"
	if err := s.ReloadOptions(stranger); err != nil {
		t.Fatal(err)
	}
	if err := accepted(after); !errors.Is(err, nats.ErrConnectionClosed) || !errors.Is(nc.LastError(), nats.ErrAuthorization) {
		t.Errorf("the hub refused the sign-in: %v, for %v", err, nc.LastError())
	}
	if err := accepted(after); err == nil {
		t.Error("an ended listener accepted again")
	}
}

// Whatever TLS settings a caller brings, the hub's connection keeps the floor (S9).
func TestHubFloor(t *testing.T) {
	apply := func(opts ...nats.Option) (nats.Options, error) {
		o := nats.GetDefaultOptions()
		for _, opt := range append(opts, hubTLS) {
			if err := opt(&o); err != nil {
				return o, err
			}
		}
		return o, nil
	}
	pool := x509.NewCertPool()
	for name, opts := range map[string][]nats.Option{
		"none": nil,
		"old":  {nats.Secure(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS10})}, //nolint:gosec // the floor under test
		"new":  {nats.Secure(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13})},
	} {
		o, err := apply(opts...)
		if err != nil || !o.Secure || o.TLSConfig.MinVersion < tls.VersionTLS12 {
			t.Errorf("%s: %v, %+v", name, err, o.TLSConfig)
		}
		if opts != nil && o.TLSConfig.RootCAs != pool {
			t.Errorf("%s: lost the caller's roots", name)
		}
	}
	if _, err := apply(nats.Secure(&tls.Config{InsecureSkipVerify: true})); err == nil { //nolint:gosec // refused, which is the test
		t.Error("an unverified hub was accepted")
	}
}

func pemOf(t *testing.T, cert tls.Certificate) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})
}

// A renewed certificate is served within a minute, and half a renewal never is.
func TestCertFilesRenew(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert"), filepath.Join(dir, "key")
	write := func(cert tls.Certificate, key bool, at time.Time) {
		t.Helper()
		c, k := pemOf(t, cert)
		if err := os.WriteFile(certFile, c, 0o600); err != nil {
			t.Fatal(err)
		}
		if key {
			if err := os.WriteFile(keyFile, k, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(certFile, at, at); err != nil {
			t.Fatal(err)
		}
	}
	first, _ := selfSigned(t, "first.example")
	second, _ := selfSigned(t, "second.example")
	start := time.Now()
	synctest.Test(t, func(t *testing.T) {
		get := CertFiles(certFile, keyFile)
		if _, err := get(nil); err == nil {
			t.Fatal("no certificate yet")
		}
		serves := func(want tls.Certificate) {
			t.Helper()
			c, err := get(nil)
			if err != nil || string(c.Certificate[0]) != string(want.Certificate[0]) {
				t.Fatalf("serves another certificate: %v", err)
			}
		}
		write(first, true, start)
		serves(first)
		write(second, false, start.Add(time.Hour))
		time.Sleep(time.Minute)
		serves(first) // its key isn't there yet
		write(second, true, start.Add(time.Hour))
		serves(first)
		time.Sleep(time.Minute)
		serves(second)
	})
}

// The server's own log would name the caller's address.
func TestServeOneLogsNothing(t *testing.T) {
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	dev, gw := net.Pipe()
	t.Cleanup(func() { _ = dev.Close() })
	go func() { _, _ = io.WriteString(dev, "GET / HTTP/1.1\r\nHost: a.example\r\n\r\n") }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() { defer cancel(); _, _ = dev.Read(make([]byte, 1)) }() // the handler's end closes it
	serveOne(ctx, gw, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("a handler's own fault") }))
	if logged.Len() != 0 {
		t.Errorf("logged: %s", logged.String())
	}
}

func TestServeOneEndsWithItsContext(t *testing.T) {
	dev, gw := net.Pipe()
	t.Cleanup(func() { _ = dev.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { serveOne(ctx, gw, http.NotFoundHandler()); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still serving")
	}
	if _, err := dev.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("the device wasn't told: %v", err)
	}
}
