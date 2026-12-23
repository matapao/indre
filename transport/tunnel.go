// Package transport carries a byte stream over NATS subjects, as a net.Conn on
// both ends: a gateway opens a stream to a host, and the host takes it as a
// connection of its listener (Listen, ListenControl). A stream is one of three
// kinds:
//
//   - a caller's own TLS (Dial), for a fixed name whose certificate the host
//     holds: only the host ends it, and the gateway and the NATS server carry
//     ciphertext;
//   - what a caller sent inside the TLS the gateway ended (DialName), for a
//     random name under the gateway's zone: the host gets those bytes as they
//     came, and the name the caller asked for, and nothing else;
//   - the same inside a second TLS, from the gateway to the host whose key the
//     name was made from (DialControl), on subjects of its own.
//
// Subjects, for a host named h and a stream s: the gateway asks tunnel.h.open
// with s and either the stream's first bytes (the caller's TLS hello, so the
// host's answer comes with the open's, a round trip sooner) or "/" and the
// name, then sends on tunnel.h.s.up, and subscribes to tunnel.h.s.down. An empty
// message ends a direction. Peers can agree on sequence numbers and a bounded
// window in the NATS headers. The stream's bytes are unchanged.
package transport

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nats-io/nats.go"
)

var (
	// ErrNoHost is an opening to a host that isn't at the hub.
	ErrNoHost = errors.New("no host at the hub by that name")
	// ErrRefused is an opening the host answered with anything but ok.
	ErrRefused = errors.New("the host refused the stream")
)

// chunk is the most a message carries: well within the server's payload.
const chunk = 32 * 1024

// addr is a tunnel's end, for net.Conn's addresses: the caller's own is the
// gateway's to know, never the host's.
type addr string

func (addr) Network() string  { return "nats" }
func (a addr) String() string { return string(a) }

// A reader must not have to call Read to let a writer get credit. The
// subscription pump runs independently and queues at most one window, or
// unread from an end without flow control.
type conn struct {
	nc         *nats.Conn
	in         *nats.Subscription
	out, name  string
	reconnects uint64
	status     chan nats.Status

	writeMu                     sync.Mutex // one Write at a time, including waits for credit
	mu                          sync.Mutex
	changed                     *sync.Cond
	readDeadline, writeDeadline time.Time
	buf                         []byte
	queue                       [][]byte
	waiting                     int // what queue takes
	flow                        *window
	err                         error // terminal receive error, including an orderly EOF
	closed                      bool
	slots                       <-chan struct{} // its listener's, which it holds one of
}

// stream starts a stream's end on in, sending to out. It fails, unsubscribed
// from in, while the client is disconnected or in has no room for a window.
func stream(nc *nats.Conn, out string, in *nats.Subscription, first []byte, negotiated bool) (*conn, error) {
	c := &conn{nc: nc, out: out, in: in, buf: first,
		reconnects: nc.Stats().Reconnects, status: nc.StatusChanged(nats.RECONNECTING, nats.DISCONNECTED, nats.CLOSED)}
	c.changed = sync.NewCond(&c.mu)
	if !c.connected() {
		c.finish(net.ErrClosed)
		return nil, net.ErrClosed
	}
	if negotiated {
		c.flow = &window{}
		// One window of chunks, one of acknowledgments and the final close.
		if err := in.SetPendingLimits(2*credits+1, (2*credits+1)*(chunk+256)); err != nil {
			c.finish(err)
			return nil, err
		}
	}
	go c.receive()
	go c.watch()
	return c, nil
}

// Core NATS cannot replay data missed during a disconnect. A slow subscription
// can lose the last packet too, with no later sequence number to expose it.
func (c *conn) watch() {
	select {
	case <-c.status:
	case <-c.in.StatusChanged(nats.SubscriptionSlowConsumer, nats.SubscriptionClosed):
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.interrupted()
}

func (c *conn) interrupted() {
	if c.err == nil {
		c.fail(net.ErrClosed)
	}
}

// fail ends the stream here and tells the peer.
func (c *conn) fail(err error) {
	c.reset()
	c.finish(err)
}

// reset tells the peer the stream is over when it cannot end in order: the
// peer's writer would wait for credit that never comes, and its reader for
// data. While this end's client reconnects, the client keeps the message and
// sends it once back; the peer's subscription is as it was.
func (c *conn) reset() { resetStream(c.nc, c.out) }

// finish runs under mu. Unsubscribing wakes the pump, and removing the status
// listener wakes the watcher, even if no application goroutine is reading.
func (c *conn) finish(err error) {
	if c.err != nil {
		return
	}
	c.err = err
	c.changed.Broadcast()
	_ = c.in.Unsubscribe()
	c.nc.RemoveStatusListener(c.status)
}

func (c *conn) receive() {
	for m, err := range c.in.Msgs() {
		c.mu.Lock()
		switch {
		case err != nil || !c.connected():
			c.interrupted()
		case c.err == nil:
			if err := c.accept(m); err != nil {
				c.finish(err)
			}
		}
		stopped := c.err != nil
		c.mu.Unlock()
		if stopped {
			return
		}
	}
}

// over says whether the peer has ended the stream, or it was cut.
func (c *conn) over() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err != nil
}

func (c *conn) connected() bool {
	return c.nc.IsConnected() && c.nc.Stats().Reconnects == c.reconnects
}

// A new deadline wakes all affected calls. Each rechecks its current deadline
// under mu, including when a previous timer raced with a deadline extension.
func (c *conn) wait(deadline time.Time) {
	if !deadline.IsZero() {
		timer := time.AfterFunc(time.Until(deadline), func() {
			c.mu.Lock()
			c.changed.Broadcast()
			c.mu.Unlock()
		})
		defer timer.Stop()
	}
	c.changed.Wait()
}

func expired(t time.Time) bool { return !t.IsZero() && !time.Now().Before(t) }

func (c *conn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		switch {
		case c.closed:
			return 0, net.ErrClosed
		case len(c.buf) == 0 && len(c.queue) == 0 && c.err != nil:
			return 0, c.err
		case expired(c.readDeadline):
			return 0, os.ErrDeadlineExceeded
		case len(p) == 0:
			return 0, nil
		case len(c.buf) == 0 && len(c.queue) == 0:
			c.wait(c.readDeadline)
			continue
		}
		break
	}
	if len(c.buf) == 0 {
		c.buf, c.queue[0] = c.queue[0], nil
		c.queue = c.queue[1:]
		c.waiting -= held(c.buf)
		if c.flow != nil {
			c.flow.owe = true
		}
	}
	n := copy(p, c.buf)
	c.buf = c.buf[n:]
	if f := c.flow; f != nil && f.owe && len(c.buf) == 0 && c.err == nil {
		f.owe = false
		f.read++
		if err := c.publish(ackHeader, f.read, nil); err != nil {
			c.fail(err)
		}
	}
	return n, nil
}

func (c *conn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	n := 0
	for {
		k := min(len(p), chunk)
		if err := c.write(p[:k]); err != nil {
			return n, err
		}
		n += k
		if k == len(p) {
			return n, nil
		}
		p = p[k:]
	}
}

func (c *conn) writeError() error {
	if c.closed {
		return net.ErrClosed
	}
	if errors.Is(c.err, io.EOF) {
		// Legacy EOF ends only the incoming direction. A negotiated FIN
		// also ends the supply of credit for any pending writes.
		if c.flow == nil {
			return nil
		}
		return net.ErrClosed
	}
	return c.err
}

func (c *conn) write(p []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if err := c.writeError(); err != nil {
			return err
		}
		switch {
		case !c.connected():
			c.interrupted()
			return net.ErrClosed
		case expired(c.writeDeadline):
			return os.ErrDeadlineExceeded
		case len(p) == 0:
			return nil
		case c.flow != nil && c.flow.sent-c.flow.acked >= credits:
			c.wait(c.writeDeadline)
		default:
			err := c.send(p)
			if err != nil {
				c.fail(err)
			}
			return err
		}
	}
}

// Close is independent of credit. A blocked writer is woken before returning.
func (c *conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	if c.writeError() == nil {
		if c.connected() {
			_ = c.send(nil)
		} else {
			c.reset()
		}
	}
	c.closed = true
	c.finish(net.ErrClosed)
	if c.slots != nil {
		<-c.slots
	}
	return nil
}

func (c *conn) LocalAddr() net.Addr  { return addr(c.out) }
func (c *conn) RemoteAddr() net.Addr { return addr(c.in.Subject) }

func (c *conn) SetDeadline(t time.Time) error      { return c.setDeadline(t, true, true) }
func (c *conn) SetReadDeadline(t time.Time) error  { return c.setDeadline(t, true, false) }
func (c *conn) SetWriteDeadline(t time.Time) error { return c.setDeadline(t, false, true) }
func (c *conn) setDeadline(t time.Time, read, write bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	if read {
		c.readDeadline = t
	}
	if write {
		c.writeDeadline = t
	}
	c.changed.Broadcast()
	return nil
}

// Dial opens a stream to host, its first bytes sent with the open: the host
// reads them first. What else is written goes once the host has the stream.
func Dial(ctx context.Context, nc *nats.Conn, host string, first []byte) (net.Conn, error) {
	if len(first) > 0 && first[0] == '/' {
		return nil, errors.New("a stream's first bytes are a TLS record") // "/" begins a name
	}
	return dialOn(ctx, nc, dataChannel, host, first)
}

// DialName opens a stream to host for what a caller sent inside a TLS the
// gateway ended, asking for name: the host gets the name with the open.
func DialName(ctx context.Context, nc *nats.Conn, host, name string) (net.Conn, error) {
	if !ValidName(name) {
		return nil, errors.New("not a name")
	}
	return dialOn(ctx, nc, dataChannel, host, []byte("/"+name))
}

// NameOf is the name a stream was opened for by DialName, "" for any other
// connection.
func NameOf(c net.Conn) string {
	if t, ok := c.(*conn); ok {
		return t.name
	}
	return ""
}

// A fixed route may use a short alias instead of a gateway host ID.
// Keep the host one literal NATS token on both channels.
func hostToken(host string) bool {
	return host != "" && host != "*" && host != ">" && utf8.ValidString(host) &&
		!strings.ContainsAny(host, ".\x00") && !strings.ContainsFunc(host, unicode.IsSpace)
}

// ready waits until nc has the hub. Before its first connection, it can't
// send an opening at all.
func ready(ctx context.Context, nc *nats.Conn) error {
	if nc.IsConnected() {
		return nil
	}
	change := nc.StatusChanged(nats.CONNECTED, nats.CLOSED)
	defer nc.RemoveStatusListener(change)
	for !nc.IsConnected() {
		if nc.IsClosed() {
			return nats.ErrConnectionClosed
		}
		select {
		case <-change:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// dialOn opens a stream to host on channel (dataChannel or controlChannel).
func dialOn(ctx context.Context, nc *nats.Conn, channel, host string, first []byte) (net.Conn, error) {
	if !hostToken(host) {
		return nil, nats.ErrBadSubject
	}
	if err := ready(ctx, nc); err != nil {
		return nil, err
	}
	s := newStream()
	prefix := channel + "." + host + "." + s
	in, err := nc.SubscribeSync(prefix + ".down")
	if err != nil {
		return nil, err
	}
	open, _, _ := subjects(channel, host)
	request := &nats.Msg{Subject: open, Data: append([]byte(s), first...), Header: offer()}
	res, err := nc.RequestMsgWithContext(ctx, request)
	if err == nil && string(res.Data) != "ok" {
		_ = in.Unsubscribe()
		return nil, fmt.Errorf("%w: %.100q", ErrRefused, res.Data)
	}
	if errors.Is(err, nats.ErrNoResponders) {
		_ = in.Unsubscribe()
		return nil, fmt.Errorf("%w: %w", ErrNoHost, err)
	}
	var c *conn
	if err == nil {
		c, err = stream(nc, prefix+".up", in, nil, offered(res))
	}
	if err != nil {
		// The host may hold the stream, its answer late or this end disconnected: end it there too. One that was
		// stalled, and takes it later, hears at its first message that nobody is there.
		resetStream(nc, prefix+".up")
		_ = in.Unsubscribe()
		return nil, err
	}
	return c, nil
}

const (
	// opens is how many openings a stalled host's client keeps for it. One
	// more is lost, and its gateway receives nothing until its own deadline.
	opens = 1024
	// unaccepted is how many streams may wait for Accept. One more is refused.
	unaccepted = 128
)

// Listener is a host's end: each stream a gateway opens is a connection.
type Listener struct {
	nc      *nats.Conn
	channel string // dataChannel or controlChannel
	host    string
	open    *nats.Subscription
	conns   chan *conn
	slots   chan struct{} // one for each stream that isn't closed
	done    chan struct{}
	once    sync.Once
	err     error // why it ended, set before done closes
}

// Listen takes the streams gateways open to host, most of them at once. One
// more is refused, until one of them is closed. A hub that refuses the
// subscription ends Listen with the reason, or Accept when it does so later,
// and Accept ends when nc is closed for good. While nc reconnects it waits.
func Listen(nc *nats.Conn, host string, most int) (*Listener, error) {
	return listenOn(nc, dataChannel, host, most)
}

func listenOn(nc *nats.Conn, channel, host string, most int) (*Listener, error) {
	if !hostToken(host) {
		return nil, nats.ErrBadSubject
	}
	if most < 1 {
		return nil, errors.New("a listener holds at least one stream")
	}
	l := &Listener{nc: nc, channel: channel, host: host, conns: make(chan *conn, unaccepted),
		slots: make(chan struct{}, most), done: make(chan struct{})}
	open, _, _ := subjects(channel, host)
	sub, err := nc.SubscribeSync(open)
	if err != nil {
		return nil, err
	}
	if err := sub.SetPendingLimits(opens, opens*chunk); err != nil {
		_ = sub.Unsubscribe()
		return nil, err
	}
	l.open = sub
	// Once the server has it an open comes; while the hub is unreachable, the client
	// subscribes again as it reconnects.
	if nc.IsConnected() && nc.Flush() == nil { // so a hub that refuses it has said so
		if m, err := sub.NextMsg(time.Nanosecond); err == nil {
			l.opened(m)
		} else if errors.Is(err, nats.ErrPermissionViolation) {
			_ = sub.Unsubscribe()
			return nil, err
		}
	}
	go l.take()
	return l, nil
}

// take runs until the subscription or the client ends.
func (l *Listener) take() {
	defer func() { // what nobody accepted
		close(l.conns)
		for c := range l.conns {
			_ = c.Close()
		}
	}()
	for {
		m, err := l.open.NextMsg(time.Hour) // NextMsgWithContext hears no refusal that comes while it waits
		switch {
		case err == nil:
			l.opened(m)
		case errors.Is(err, nats.ErrTimeout):
		case errors.Is(err, nats.ErrSlowConsumer), errors.Is(err, nats.ErrNoResponders):
			// That one lost openings, or was none: a message that looks like the hub's own answer, which anyone
			// who may open can send. The next is as good as any.
		default:
			l.end(err)
			return
		}
	}
}

func (l *Listener) opened(m *nats.Msg) {
	if len(m.Data) < streamLen || !validStream(string(m.Data[:streamLen])) {
		_ = m.Respond([]byte("bad open"))
		return
	}
	full := func() bool { return len(l.conns) == cap(l.conns) || len(l.slots) == cap(l.slots) }
	if full() {
		l.sweep()
	}
	if full() { // from here on, only Accept and Close can change that, by making room
		_ = m.Respond([]byte("busy"))
		return
	}
	first, name := m.Data[streamLen:], ""
	if len(first) > 0 && first[0] == '/' {
		if name, first = string(first[1:]), nil; !ValidName(name) {
			_ = m.Respond([]byte("bad open"))
			return
		}
	}
	prefix := l.channel + "." + l.host + "." + string(m.Data[:streamLen])
	in, err := l.nc.SubscribeSync(prefix + ".up")
	if err != nil {
		_ = m.Respond([]byte("no stream"))
		return
	}
	negotiated := offered(m)
	c, err := stream(l.nc, prefix+".down", in, first, negotiated)
	if err != nil {
		_ = m.Respond([]byte("no stream"))
		return
	}
	l.slots <- struct{}{}
	c.name, c.slots = name, l.slots
	reply := &nats.Msg{Data: []byte("ok")}
	if negotiated {
		reply.Header = offer()
	}
	if err := m.RespondMsg(reply); err != nil {
		_ = c.Close()
		return
	}
	l.conns <- c
}

// sweep drops the streams that ended while they waited for Accept. Only take
// adds any, so the rest have room.
func (l *Listener) sweep() {
	for range len(l.conns) {
		select {
		case c := <-l.conns:
			if c.over() {
				_ = c.Close()
			} else {
				l.conns <- c
			}
		default: // the rest are accepted
			return
		}
	}
}

// Accept returns the next stream. Once the listener is closed, it returns none.
func (l *Listener) Accept() (net.Conn, error) {
	select {
	case <-l.done:
		return nil, l.err
	default:
	}
	select {
	case c, ok := <-l.conns:
		if ok {
			return c, nil
		}
	case <-l.done:
	}
	<-l.done
	return nil, l.err
}

func (l *Listener) Close() error {
	l.end(net.ErrClosed)
	return nil
}

func (l *Listener) end(err error) {
	l.once.Do(func() {
		l.err = err
		close(l.done)
		_ = l.open.Unsubscribe()
	})
}

func (l *Listener) Addr() net.Addr { return addr(l.channel + "." + l.host) }

// streamLen is a stream id's length.
const streamLen = 22

// newStream is a new stream id: 22 random letters of A-Z and 2-7.
func newStream() string { return rand.Text()[:streamLen] }

// validStream is a stream id: 22 of 0-9, A-Z, a-z.
func validStream(s string) bool {
	return len(s) == streamLen && strings.Trim(s, nameLetters+"ABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}
