package transport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

func flowCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func flowPair(t *testing.T) (*conn, *conn) {
	t.Helper()
	connect := hub(t)
	host, gateway := connect(), connect()
	ln, err := Listen(host, "testhost", plenty)
	flowCheck(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	client, err := Dial(ctx, gateway, "testhost", []byte("hello"))
	cancel() // the dial context expires before the first write
	flowCheck(t, err)
	t.Cleanup(func() { _ = client.Close() })
	server, err := ln.Accept()
	flowCheck(t, err)
	t.Cleanup(func() { _ = server.Close() })
	a, ok := client.(*conn)
	b, ok2 := server.(*conn)
	if !ok || !ok2 || a.flow == nil || b.flow == nil {
		t.Fatal("flow negotiation missing")
	}
	for _, c := range []*conn{a, b} {
		flowCheck(t, c.SetDeadline(time.Now().Add(5*time.Second)))
	}
	var first [5]byte
	_, err = io.ReadFull(server, first[:])
	flowCheck(t, err)
	if string(first[:]) != "hello" {
		t.Fatal("lost open payload")
	}
	return a, b
}

type writeResult struct {
	n   int
	err error
}

func writeAsync(c *conn, b []byte) <-chan writeResult {
	done := make(chan writeResult, 1)
	go func() { n, err := c.Write(b); done <- writeResult{n, err} }()
	return done
}

func waitWrite(t *testing.T, done <-chan writeResult, n int, want error) {
	t.Helper()
	select {
	case got := <-done:
		if got.n != n || !errors.Is(got.err, want) {
			t.Fatalf("write returned %d, %v, want %d, %v", got.n, got.err, n, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writer stuck")
	}
}

func waitFull(t *testing.T, c *conn) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	until := time.Now().Add(5 * time.Second)
	for len(c.queue) < credits {
		if c.err != nil || expired(until) {
			t.Fatalf("queue stopped at %d: %v", len(c.queue), c.err)
		}
		c.wait(until)
	}
}

// Filling the window limits the writer even when the reader takes a partial
// chunk. Setting a deadline wakes that same write and clearing it allows retry.
func TestFlowSlowReader(t *testing.T) {
	sender, reader := flowPair(t)
	const payload = "ordered bytes"
	data := bytes.Repeat([]byte(payload), 3*credits*chunk/len(payload))
	first := writeAsync(sender, data)
	waitFull(t, reader)
	got := make([]byte, len(data))
	_, err := io.ReadFull(reader, got[:1])
	flowCheck(t, err)
	flowCheck(t, sender.SetWriteDeadline(time.Now().Add(-time.Second)))
	waitWrite(t, first, credits*chunk, os.ErrDeadlineExceeded)
	flowCheck(t, sender.SetWriteDeadline(time.Time{}))
	rest := data[credits*chunk:]
	retry := writeAsync(sender, rest)
	_, err = io.ReadFull(reader, got[1:])
	flowCheck(t, err)
	waitWrite(t, retry, len(rest), nil)
	if !bytes.Equal(data, got) {
		t.Fatal("lost or reordered data after credit returned")
	}
}

func TestFlowBothDirections(t *testing.T) {
	a, b := flowPair(t)
	data := bytes.Repeat([]byte("x"), credits*chunk+1)
	left, right := writeAsync(a, data), writeAsync(b, data)
	waitFull(t, a)
	waitFull(t, b)
	// Each receiver must handle credit even with its own full data queue.
	for _, c := range []*conn{a, b} {
		got := make([]byte, len(data))
		_, err := io.ReadFull(c, got)
		flowCheck(t, err)
		if !bytes.Equal(got, data) {
			t.Fatal("wrong stream bytes")
		}
	}
	waitWrite(t, left, len(data), nil)
	waitWrite(t, right, len(data), nil)
}

func TestFlowCloseWakesWriter(t *testing.T) {
	for _, how := range []string{"local", "remote", "disconnect", "reconnect"} {
		t.Run(how, func(t *testing.T) {
			a, b := flowPair(t)
			for range credits {
				_, err := a.Write([]byte("a"))
				flowCheck(t, err)
			}
			waitFull(t, b)
			done := writeAsync(a, []byte("pending"))
			switch how {
			case "local":
				flowCheck(t, a.Close())
			case "remote":
				flowCheck(t, b.Close())
			case "disconnect":
				a.nc.Close()
			case "reconnect":
				flowCheck(t, a.nc.ForceReconnect())
			}
			waitWrite(t, done, 0, net.ErrClosed)
			if how == "local" {
				got, err := io.ReadAll(b)
				flowCheck(t, err)
				if len(got) != credits {
					t.Fatal("lost queued data on close")
				}
			}
		})
	}
}

// waitEnd waits until c is over, with what it received before that unread.
func waitEnd(t *testing.T, c *conn) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for until := time.Now().Add(5 * time.Second); c.err == nil; c.wait(until) {
		if expired(until) {
			t.Fatal("it goes on")
		}
	}
}

// What a peer may not send ends the stream, and what came before is read.
func TestFlowLoss(t *testing.T) {
	for _, tt := range []struct {
		name, header, num, data string
		before                  int
	}{
		{"gap", "Indre-Seq", "3", "after loss", 1},
		{"gap at close", "Indre-Seq", "3", "", 1},
		{"duplicate", "Indre-Seq", "1", "first", 1},
		{"unearned credit", "Indre-Ack", "1", "", 1},
		{"unsequenced", "", "", "hidden gap", 1},
		{"over 32 KiB", "Indre-Seq", "2", strings.Repeat("x", 32<<10+1), 1},
		{"over 16 unread", "Indre-Seq", "17", "x", 16},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, b := flowPair(t)
			for range tt.before {
				_, err := a.Write([]byte("first"))
				flowCheck(t, err)
			}
			msg := &nats.Msg{Subject: a.out, Data: []byte(tt.data)}
			if tt.header != "" {
				msg.Header = nats.Header{tt.header: {tt.num}}
			}
			flowCheck(t, a.nc.PublishMsg(msg))
			waitEnd(t, b)
			got, err := io.ReadAll(b)
			if !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != strings.Repeat("first", tt.before) {
				t.Fatalf("after loss: %q, %v", got, err)
			}
			if _, err := a.Read(make([]byte, 1)); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("no peer reset: %v", err)
			}
		})
	}
}

// Ends that never agreed on flow control still tell a reset from an orderly end.
func TestResetWithoutFlow(t *testing.T) {
	nc := hub(t)()
	in, err := nc.SubscribeSync("tunnel.testhost.s.up")
	flowCheck(t, err)
	c, err := stream(nc, "tunnel.testhost.s.down", in, []byte("first"), false)
	flowCheck(t, err)
	t.Cleanup(func() { _ = c.Close() })
	resetStream(nc, in.Subject)
	if got, err := io.ReadAll(c); !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != "first" {
		t.Fatalf("cut off: %q, %v", got, err)
	}
}

// An end without flow control can't be told to wait. What it sends waits for
// the reader up to a bound, in however many messages, and more ends the stream.
func TestUnreadWithoutFlow(t *testing.T) {
	connect := hub(t)
	nc, peer := connect(), connect()
	open := func() *conn {
		t.Helper()
		in, err := nc.SubscribeSync("tunnel.testhost." + newStream() + ".up")
		flowCheck(t, err)
		c, err := stream(nc, "tunnel.testhost.s.down", in, nil, false)
		flowCheck(t, err)
		flowCheck(t, nc.Flush())
		t.Cleanup(func() { _ = c.Close() })
		flowCheck(t, c.SetDeadline(time.Now().Add(10*time.Second)))
		return c
	}
	arrived := func(c *conn, n int) {
		t.Helper()
		c.mu.Lock()
		defer c.mu.Unlock()
		for until := time.Now().Add(5 * time.Second); len(c.queue) < n; c.wait(until) {
			if c.err != nil || expired(until) {
				t.Fatalf("%d of %d arrived: %v", len(c.queue), n, c.err)
			}
		}
	}
	const batch, batches = 500, 20 // many more than the subscription itself holds
	c := open()
	for i := range batches {
		for range batch {
			flowCheck(t, peer.Publish(c.in.Subject, []byte("x")))
		}
		arrived(c, (i+1)*batch)
	}
	flowCheck(t, peer.Publish(c.in.Subject, nil))
	if got, err := io.ReadAll(c); err != nil || len(got) != batch*batches {
		t.Fatalf("read %d of %d: %v", len(got), batch*batches, err)
	}
	if c.waiting != 0 {
		t.Errorf("%d still waiting", c.waiting)
	}

	c = open()
	full := make([]byte, chunk)
	fit := unread / held(full)
	for range fit + 1 {
		flowCheck(t, peer.Publish(c.in.Subject, full))
	}
	waitEnd(t, c)
	if got, err := io.ReadAll(c); !errors.Is(err, io.ErrUnexpectedEOF) || len(got) != fit*chunk {
		t.Fatalf("more than may wait: %d, %v", len(got), err)
	}
}

// A message the client won't send ends the stream at both ends.
func TestUnsentMessageEndsTheStream(t *testing.T) {
	a, b := flowPair(t)
	if err := a.write(make([]byte, 2<<20)); !errors.Is(err, nats.ErrMaxPayload) {
		t.Fatalf("sent more than the hub takes: %v", err)
	}
	if _, err := b.Read(make([]byte, 1)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("the peer wasn't told: %v", err)
	}
}

// A final packet dropped inside the client has no successor to expose a
// sequence gap. Its subscription status must wake both reads and writers.
func TestFlowSubscriptionDrop(t *testing.T) {
	a, b := flowPair(t)
	flowCheck(t, b.in.SetPendingLimits(1, 1))
	_, err := a.Write([]byte("lost"))
	flowCheck(t, err)
	if _, err := b.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("slow subscription: %v", err)
	}
	if _, err := a.Read(make([]byte, 1)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("peer waiting after a dropped packet: %v", err)
	}
}

// A legacy host ignores the offer and replies with its original "ok".
// A legacy gateway sends its plain open. Neither may see new frames or ACKs.
func TestFlowLegacy(t *testing.T) {
	for _, old := range []string{"gateway", "host"} {
		t.Run(old, func(t *testing.T) {
			connect := hub(t)
			modern, legacy := connect(), connect()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			const open = "tunnel.testhost.open"
			var c net.Conn
			var in *nats.Subscription
			var out string
			var err error
			if old == "gateway" {
				ln, err := Listen(modern, "testhost", plenty)
				flowCheck(t, err)
				defer func() { _ = ln.Close() }()
				id := newStream()
				prefix := "tunnel.testhost." + id
				out = prefix + ".up"
				in, err = legacy.SubscribeSync(prefix + ".down")
				flowCheck(t, err)
				reply, err := legacy.RequestWithContext(ctx, open, []byte(id+"/old.example"))
				flowCheck(t, err)
				if len(reply.Header) != 0 || string(reply.Data) != "ok" {
					t.Fatal("legacy open changed")
				}
				c, err = ln.Accept()
				flowCheck(t, err)
				if NameOf(c) != "old.example" {
					t.Fatal("lost old gateway name")
				}
			} else {
				requests, err := legacy.SubscribeSync(open)
				flowCheck(t, err)
				flowCheck(t, legacy.Flush())
				type result struct {
					c   net.Conn
					err error
				}
				done := make(chan result, 1)
				go func() { c, err := Dial(ctx, modern, "testhost", []byte("hello")); done <- result{c, err} }()
				m, err := requests.NextMsgWithContext(ctx)
				flowCheck(t, err)
				if m.Header.Get("Indre-Flow") != "1" || len(m.Data) < streamLen || string(m.Data[streamLen:]) != "hello" {
					t.Fatal("incompatible offer")
				}
				prefix := "tunnel.testhost." + string(m.Data[:streamLen])
				out = prefix + ".down"
				in, err = legacy.SubscribeSync(prefix + ".up")
				flowCheck(t, err)
				flowCheck(t, m.Respond([]byte("ok")))
				r := <-done
				flowCheck(t, r.err)
				c = r.c
			}
			defer func() { _ = c.Close() }()
			flowCheck(t, c.SetDeadline(time.Now().Add(5*time.Second)))
			flowCheck(t, legacy.Publish(out, []byte("raw")))
			flowCheck(t, legacy.Publish(out, nil))
			got, err := io.ReadAll(c)
			if err != nil || string(got) != "raw" {
				t.Fatalf("legacy stream: %q, %v", got, err)
			}
			for range credits + 1 {
				_, err = c.Write([]byte("reply"))
				flowCheck(t, err)
			}
			flowCheck(t, c.Close())
			for i := range credits + 2 {
				m, err := in.NextMsgWithContext(ctx)
				flowCheck(t, err)
				want := "reply"
				if i == credits+1 {
					want = ""
				}
				if len(m.Header) != 0 || string(m.Data) != want {
					t.Fatal("sent flow metadata to legacy peer")
				}
			}
		})
	}
}
