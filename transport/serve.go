package transport

import (
	"context"
	"net"
	"net/http"
	"time"
)

// serveOne has h answer what one caller sends on c, whose TLS the gateway
// ended, until either ends it, it is idle or ctx ends. Then c is closed. A
// handler that takes c over, as for a WebSocket, has it until ctx ends.
func serveOne(ctx context.Context, c net.Conn, h http.Handler) {
	defer func() { _ = c.Close() }() // also when ctx ended before it was served
	l := &oneConn{addr: c.LocalAddr(), conn: make(chan net.Conn, 1), done: ctx.Done()}
	l.conn <- c
	srv := &http.Server{Handler: h, ReadHeaderTimeout: hello, ReadTimeout: hello, WriteTimeout: time.Minute,
		IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	_ = srv.Serve(l)
}

// oneConn is a listener of one connection, until done.
type oneConn struct {
	addr net.Addr
	conn chan net.Conn
	done <-chan struct{}
}

func (l *oneConn) Accept() (net.Conn, error) {
	select {
	case c := <-l.conn:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *oneConn) Close() error   { return nil }
func (l *oneConn) Addr() net.Addr { return l.addr }
