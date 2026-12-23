package mount

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/matapao/indre/port"
	"github.com/matapao/indre/wire"
)

func open(t *testing.T, table *Table, installation string, names ...string) *Session {
	t.Helper()
	s, err := table.Open(installation, names)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func quiet(t *testing.T, s *Session) {
	t.Helper()
	select {
	case msg, ok := <-s.In():
		t.Fatalf("unexpected message on binding %d (open %t)", msg.ID, ok)
	default:
	}
}

func ended(t *testing.T, s *Session, want error) {
	t.Helper()
	select {
	case <-s.Done():
		if !errors.Is(s.Err(), want) {
			t.Fatalf("session ended with %v, want %v", s.Err(), want)
		}
	default:
		t.Fatal("session still open")
	}
	quiet(t, s)
}

func received(t *testing.T, s *Session, payload string, ids ...uint32) {
	t.Helper()
	for _, id := range ids {
		select {
		case msg := <-s.In():
			if msg.ID != id || string(msg.Frame.Bytes) != payload || msg.Frame.Flags != wire.Data {
				t.Fatalf("got %+v, want %q at %d", msg, payload, id)
			}
		default:
			t.Fatalf("binding %d got nothing, session error %v", id, s.Err())
		}
	}
	quiet(t, s)
}

func TestInstallationAndBinding(t *testing.T) {
	var table Table
	names := []string{"game.3.p2.input", "game.*.*.input", "game.3.p2.input"}
	publisher := open(t, &table, "app.v1", names...)
	names[0] = "other"
	listener := open(t, &table, "app.v1", "game.*.*.input", "game.>", "game.*", "game.3.p2.input", ">", "game.3.p2.input.>", "Game.>")
	other := open(t, &table, "app", ">")
	replacement := open(t, &table, "app.v2", ">")
	// The authenticated install is a separate key. Prefixing the subject
	// with another installation cannot make a publication visible there.
	local := open(t, &table, "app.v1", "app.v2.control.any.open")
	b := []byte("hello")
	if err := publisher.Publish(1, port.Frame{Bytes: b}); err != nil {
		t.Fatal(err)
	}
	b[0] = 'x'
	received(t, publisher, "hello", 2, 3)
	received(t, listener, "hello", 1, 2, 4, 5)
	if err := local.Publish(1, port.Frame{}); err != nil {
		t.Fatal(err)
	}
	received(t, listener, "", 5)
	quiet(t, local)
	quiet(t, other)
	quiet(t, replacement)
}

func TestBoundNamesOnly(t *testing.T) {
	var table Table
	for _, name := range []string{"", ".", "a..b", "a.", "x y", "foo*", "x.>.z", "a>b", "x.**", "/outside", "a\nb", "x\x00y", strings.Repeat("x", 256)} {
		if s, err := table.Open("app", []string{"valid", name}); s != nil || !errors.Is(err, ErrName) {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := table.Open("", []string{">"}); !errors.Is(err, ErrName) {
		t.Error("empty installation")
	}
	if _, err := table.Open("app", nil); !errors.Is(err, ErrName) {
		t.Error("empty binding set")
	}
	if len(table.spaces) != 0 || table.wires != 0 || table.sessions != 0 {
		t.Fatal("partial admission")
	}
	s := open(t, &table, "app", "exact_name-2", "*", ">")
	for _, id := range []uint32{2, 3} {
		if err := s.Publish(id, port.Frame{}); !errors.Is(err, ErrReadOnly) {
			t.Fatalf("publisher %d: %v", id, err)
		}
	}
	for _, id := range []uint32{0, 4, ^uint32(0)} {
		if err := s.Publish(id, port.Frame{}); !errors.Is(err, ErrFrame) {
			t.Fatalf("invalid binding %d: %v", id, err)
		}
	}
	for _, f := range []port.Frame{{Flags: wire.End}, {Flags: wire.Error}, {Flags: 8}, {Bytes: make([]byte, wire.Window+1)}} {
		if err := s.Publish(1, f); !errors.Is(err, ErrFrame) {
			t.Errorf("bad publication: %v", err)
		}
	}
	quiet(t, s)
}

func TestOneFanoutFits(t *testing.T) {
	var table Table
	names := make([]string, ownWires)
	names[0] = "subject"
	for i := 1; i < len(names); i++ {
		names[i] = ">"
	}
	s := open(t, &table, "app", names...)
	payload := strings.Repeat("a", wire.Window)
	if err := s.Publish(1, port.Frame{Bytes: []byte(payload)}); err != nil {
		t.Fatal(err)
	}
	var ids []uint32
	for id := uint32(2); id <= ownWires; id++ {
		ids = append(ids, id)
	}
	received(t, s, payload, ids...)
}

func TestSlowReader(t *testing.T) {
	var table Table
	publisher := open(t, &table, "app", "x")
	slow := open(t, &table, "app", "x")
	fast := open(t, &table, "app", ">")
	for range cap(slow.In()) {
		if err := publisher.Publish(1, port.Frame{}); err != nil {
			t.Fatal(err)
		}
		received(t, fast, "", 1)
	}
	if err := publisher.Publish(1, port.Frame{Flags: wire.Droppable}); err != nil {
		t.Fatal(err)
	}
	if slow.Err() != nil || len(slow.In()) != cap(slow.In()) || len(fast.In()) != 1 || (<-fast.In()).Frame.Flags != wire.Droppable {
		t.Fatal("optional pressure blocked another listener")
	}
	if err := publisher.Publish(1, port.Frame{Bytes: []byte("next")}); err != nil {
		t.Fatal(err)
	}
	received(t, fast, "next", 1)
	ended(t, slow, port.ErrFull)
	if table.wires != 2 || table.sessions != 2 {
		t.Fatal("slow reader kept quota")
	}
}

// Optional frames leave room for reliable ones: a reader briefly behind on
// frequent optional frames keeps its session and the frame that must arrive.
func TestOptionalFramesLeaveRoom(t *testing.T) {
	var table Table
	publisher := open(t, &table, "app", "x")
	reader := open(t, &table, "app", "x")
	for range cap(reader.In()) {
		if err := publisher.Publish(1, port.Frame{Flags: wire.Droppable}); err != nil {
			t.Fatal(err)
		}
	}
	if err := publisher.Publish(1, port.Frame{Bytes: []byte("kept")}); err != nil {
		t.Fatal(err)
	}
	if reader.Err() != nil || len(reader.In()) == cap(reader.In()) {
		t.Fatalf("optional frames filled the reader: %v", reader.Err())
	}
}

// A writer may have a wire's whole credit under way, and all of it finds room
// at a reader that has yet to look, in small frames as in large ones.
func TestBurstFits(t *testing.T) {
	for _, size := range []int{0, 1, 1024, 1025, 40_000, wire.Window} {
		var table Table
		publisher := open(t, &table, "app", "x")
		reader := open(t, &table, "app", "x")
		frame := port.Frame{Bytes: make([]byte, size)}
		for range wire.Window / wire.Cost(frame) {
			if err := publisher.Publish(1, frame); err != nil {
				t.Fatal(err)
			}
		}
		if err := reader.Err(); err != nil {
			t.Errorf("a burst of frames of %d bytes: %v", size, err)
		}
	}
}

// What waits is counted in bytes, and is free again as soon as it is read.
func TestWaitingBytes(t *testing.T) {
	var table Table
	publisher := open(t, &table, "app", "x")
	reader := open(t, &table, "app", "x")
	full := port.Frame{Bytes: make([]byte, wire.Window)}
	for range minQueue {
		if err := publisher.Publish(1, full); err != nil || reader.Err() != nil {
			t.Fatal(err, reader.Err())
		}
	}
	for range 3 {
		<-reader.In()
		if err := publisher.Publish(1, full); err != nil || reader.Err() != nil {
			t.Fatal(err, reader.Err())
		}
	}
	if err := publisher.Publish(1, port.Frame{}); err != nil {
		t.Fatal(err)
	}
	ended(t, reader, port.ErrFull)
}

func TestAdmissionLimits(t *testing.T) {
	for _, tc := range []struct {
		name               string
		count, perApp, all int
	}{
		{"sessions", 1, OwnSessions, totalSessions},
		{"wires", ownWires, 1, totalWires / ownWires},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var table Table
			names := make([]string, tc.count)
			for i := range names {
				names[i] = "local"
			}
			var first *Session
			for i := range tc.all {
				s := open(t, &table, fmt.Sprint(i/tc.perApp), names...)
				if i == 0 {
					first = s
				}
				if i+1 == tc.perApp {
					if _, err := table.Open("0", []string{"extra"}); !errors.Is(err, ErrLimit) {
						t.Fatal("installation quota")
					}
				}
			}
			if _, err := table.Open("new", []string{"extra"}); !errors.Is(err, ErrLimit) {
				t.Fatal("global quota")
			}
			first.Close()
			first.Close()
			ended(t, first, nil)
			open(t, &table, "0", names...)
			table.Close()
			if len(table.spaces) != 0 || table.wires != 0 || table.sessions != 0 {
				t.Fatal("quota leaked")
			}
		})
	}
}

func TestReplacement(t *testing.T) {
	var table Table
	old := open(t, &table, "app.v1", "x", ">")
	other := open(t, &table, "app.v2", "x", ">")
	if err := old.Publish(1, port.Frame{}); err != nil {
		t.Fatal(err)
	}
	table.Forget("app.v1")
	ended(t, old, ErrClosed)
	fresh := open(t, &table, "app.v1", "x")
	if err := old.Publish(1, port.Frame{}); !errors.Is(err, ErrClosed) {
		t.Fatal("old grant reused")
	}
	old.Close()
	quiet(t, fresh)
	if err := other.Publish(1, port.Frame{}); err != nil {
		t.Fatal(err)
	}
	received(t, other, "", 2)
	table.Close()
	table.Close()
	ended(t, fresh, ErrClosed)
	ended(t, other, ErrClosed)
	if _, err := table.Open("app.v3", []string{"x"}); !errors.Is(err, ErrClosed) {
		t.Fatal("admitted after shutdown")
	}
}

func TestConcurrentCloseAndPublish(t *testing.T) {
	var table Table
	s := open(t, &table, "app", "x", ">")
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 50 {
			if err := s.Publish(1, port.Frame{Flags: wire.Droppable}); err != nil && !errors.Is(err, ErrClosed) {
				t.Error(err)
			}
			_ = s.Err()
		}
	})
	wg.Go(func() { table.Forget("app") })
	wg.Go(s.Close)
	wg.Go(table.Close)
	wg.Wait()
	if err := s.Publish(1, port.Frame{}); !errors.Is(err, ErrClosed) {
		t.Fatal("admitted after concurrent close")
	}
	quiet(t, s)
}
