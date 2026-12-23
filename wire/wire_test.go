package wire

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/matapao/indre/port"
)

func session(t *testing.T, ids ...uint32) *Mux {
	t.Helper()
	m, err := New(ids...)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func send(t *testing.T, m *Mux, id uint32, flags byte, b []byte) {
	t.Helper()
	if err := m.Send(id, port.Frame{Flags: flags, Bytes: b}); err != nil {
		t.Fatal(err)
	}
}
func transfer(t *testing.T, a, b *Mux) []byte {
	t.Helper()
	data, ok := a.Next()
	if _, err := b.Receive(data); !ok || err != nil {
		t.Fatalf("transfer failed (%d bytes)", len(data))
	}
	return data
}

func TestVectors(t *testing.T) {
	a, b := session(t, 300), session(t, 300)
	send(t, a, 300, Data, []byte("ab"))
	send(t, a, 300, End, nil)
	if !bytes.Equal(transfer(t, a, b), []byte{0xac, 2, 0, 2, 97, 98}) {
		t.Fatal("data")
	}
	if _, ok := b.Next(); ok {
		t.Fatal("granted credit before consumption")
	}
	f, ok := b.Read(300)
	if !ok || string(f.Bytes) != "ab" || !bytes.Equal(transfer(t, b, a), []byte{0xac, 2, 8, 2, 0x80, 8}) {
		t.Fatal("credit")
	}
	if !bytes.Equal(transfer(t, a, b), []byte{0xac, 2, 2, 0}) {
		t.Fatal("end")
	}
	if err := a.Send(300, port.Frame{}); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := b.Receive([]byte{0xac, 2, 0, 0}); err == nil {
		t.Fatal("accepted data after end")
	}
}

func TestTurns(t *testing.T) {
	ids := make([]uint32, 300)
	for i := range ids {
		ids[i] = uint32(i + 1)
	}
	ids[len(ids)-1] = math.MaxUint32
	a, b := session(t, ids...), session(t, ids...)
	for _, id := range ids {
		send(t, a, id, Data, []byte("a"))
		send(t, a, id, Data, []byte("b"))
		send(t, a, id, Error, []byte("gone"))
	}
	for _, want := range []string{"a", "b", "gone"} {
		for _, id := range ids {
			transfer(t, a, b)
			f, ok := b.Read(id)
			if !ok || string(f.Bytes) != want || (f.Flags == Error) != (want == "gone") {
				t.Fatalf("wire %d out of order", id)
			}
		}
	}
}
func TestStalled(t *testing.T) {
	a, b := session(t, 1, 2), session(t, 1, 2)
	full := make([]byte, Window)
	send(t, a, 1, Data, full)
	full[0] = 1
	transfer(t, a, b)
	send(t, a, 1, Data, full)
	if err := a.Send(1, port.Frame{}); !errors.Is(err, port.ErrFull) {
		t.Fatal(err)
	}
	send(t, a, 1, Error, []byte("gone"))
	send(t, a, 2, Droppable, []byte("old"))
	send(t, a, 2, Droppable, []byte("new"))
	transfer(t, a, b)
	if f, ok := b.Read(2); !ok || string(f.Bytes) != "new" {
		t.Fatal("slow peer stalled another wire")
	}
	if _, ok := a.Next(); ok {
		t.Fatal("overran credit or overtook blocked data")
	}
	f, ok := b.Read(1)
	if !ok || f.Bytes[0] != 0 {
		t.Fatal("sender changed queued data")
	}
	transfer(t, b, a)
	transfer(t, a, b)
	transfer(t, a, b)
	f, ok = b.Read(1)
	if !ok || f.Bytes[0] != 1 {
		t.Fatal("lost second frame")
	}
	f, ok = b.Read(1)
	if !ok || f.Flags != Error || string(f.Bytes) != "gone" {
		t.Fatal("lost terminal")
	}
}

func TestWindow(t *testing.T) {
	m := session(t, 1)
	empty := []byte{1, Data, 0}
	for range 64 {
		if id, err := m.Receive(empty); id != 1 || err != nil {
			t.Fatal("empty frame")
		}
	}
	if _, ok := m.Read(1); !ok {
		t.Fatal("missing frame")
	}
	if _, err := m.Receive(empty); err == nil {
		t.Fatal("peer used unsent credit")
	}
	_, ok := m.Next()
	if _, err := m.Receive(empty); !ok || err != nil {
		t.Fatal("credit was not returned")
	}
}
func TestInvalid(t *testing.T) {
	for _, ids := range [][]uint32{{0}, {1, 1}} {
		if _, err := New(ids...); err == nil {
			t.Fatal(ids)
		}
	}
	for _, bad := range [][]byte{
		nil, {1}, {1, 0}, {1, 0, 1}, {1, 0, 0, 0}, {1, 3, 0}, {1, Error, 0}, {1, Error, 1, 0xff},
		{1, End, 1, 1}, {2, 0, 0}, {0, 0, 0}, {0x81, 0, 0, 0}, {1, 0, 0x80, 0}, {0xff, 0xff, 0xff, 0xff, 16, 0, 0},
		{1, credit, 1, 0}, {1, credit, 1, 1}, {1, credit, 2, 0x81, 0}, {1, credit, 2, 1, 1},
		append([]byte{1, Error, 0x81, 2}, bytes.Repeat([]byte("e"), 257)...),
	} {
		if _, err := session(t, 1).Receive(bad); err == nil {
			t.Errorf("accepted %x", bad)
		}
	}
}
func FuzzDecode(f *testing.F) {
	f.Add([]byte{1, 1, 1, 0})
	f.Add([]byte{0xac, 2, 8, 2, 0x80, 8})
	f.Fuzz(func(t *testing.T, b []byte) {
		id, frame, err := decode(b)
		if err == nil && !bytes.Equal(b, encode(id, frame)) {
			t.Fatal("accepted a non-canonical frame")
		}
	})
}
