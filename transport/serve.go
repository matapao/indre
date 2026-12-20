package transport

import (
	"context"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// serveOne has h answer what one caller sends on c, whose TLS the gateway
// ended, until either ends it, it is idle or ctx ends. Then c is closed. A
// handler that takes c over, as for a WebSocket, has it until ctx ends.
func serveOne(ctx context.Context, c net.Conn, h http.Handler) {
	defer func() { _ = c.Close() }() // also when ctx ended before it was served
	l := &oneConn{c: c, done: make(chan struct{})}
	var taken atomic.Bool
	srv := &http.Server{Handler: h, ReadHeaderTimeout: hello, ReadTimeout: hello, WriteTimeout: time.Minute,
		IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10,
		ConnState: func(_ net.Conn, st http.ConnState) {
			if st == http.StateHijacked {
				taken.Store(true)
			}
			if st == http.StateClosed || st == http.StateHijacked {
				l.end()
			}
		}}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	_ = srv.Serve(l)
	if taken.Load() {
		<-ctx.Done()
	}
}

// oneConn is a listener of one connection.
type oneConn struct {
	c    net.Conn
	once sync.Once
	took bool
	mu   sync.Mutex
	done chan struct{}
}

func (l *oneConn) Accept() (net.Conn, error) {
	l.mu.Lock()
	if !l.took {
		l.took = true
		l.mu.Unlock()
		return l.c, nil
	}
	l.mu.Unlock()
	<-l.done
	return nil, net.ErrClosed
}

func (l *oneConn) end()           { l.once.Do(func() { close(l.done) }) }
func (l *oneConn) Close() error   { l.end(); return nil }
func (l *oneConn) Addr() net.Addr { return l.c.LocalAddr() }
