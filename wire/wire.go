// Package wire multiplexes independently flow-controlled frames on one
// ordered socket. The session owner serializes calls and supplies only
// bindings it has authorized for this installation.
package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"unicode/utf8"

	"github.com/matapao/indre/port"
)

const (
	Protocol   = "indre.wires.v1"
	Window     = 64 << 10 // the credit each direction of a wire starts with
	Least      = 1 << 10  // what the smallest frame takes of it
	MaxMessage = 5 + 1 + 3 + Window

	Data      byte = 0
	Droppable byte = 1
	End       byte = 2
	Error     byte = 4
	credit    byte = 8
)

var (
	ErrProtocol = errors.New("invalid wire frame")
	ErrClosed   = errors.New("wire direction closed")
)

func number(b []byte) (uint32, []byte, bool) {
	n, k := binary.Uvarint(b)
	if k <= 0 || n > math.MaxUint32 || k > 1 && b[k-1] == 0 {
		return 0, nil, false
	}
	return uint32(n), b[k:], true
}

func valid(f port.Frame) bool {
	switch f.Flags {
	case Data, Droppable:
		return len(f.Bytes) <= Window
	case End:
		return len(f.Bytes) == 0
	case Error:
		return len(f.Bytes) > 0 && len(f.Bytes) <= 256 && utf8.Valid(f.Bytes)
	}
	return false
}

func encode(id uint32, f port.Frame) []byte {
	b := make([]byte, 0, 2*binary.MaxVarintLen32+1+len(f.Bytes))
	b = binary.AppendUvarint(b, uint64(id))
	b = append(b, f.Flags)
	b = binary.AppendUvarint(b, uint64(len(f.Bytes)))
	return append(b, f.Bytes...)
}

func decode(b []byte) (uint32, port.Frame, error) {
	id, body, ok := number(b)
	if !ok || id == 0 || len(body) < 2 || len(b) > MaxMessage {
		return 0, port.Frame{}, ErrProtocol
	}
	n, payload, ok := number(body[1:])
	f := port.Frame{Flags: body[0], Bytes: payload}
	if !ok || int(n) != len(payload) || f.Flags != credit && !valid(f) {
		return 0, port.Frame{}, ErrProtocol
	}
	return id, f, nil
}

// Cost is what f takes of its wire's credit: its length and at least Least,
// or nothing for the end of a direction.
func Cost(f port.Frame) int {
	if f.Flags == End || f.Flags == Error {
		return 0
	}
	return max(Least, len(f.Bytes))
}

type stream struct {
	id                            uint32
	in                            []port.Frame
	out                           []outFrame
	received, queued, sent, grant int
	readEnd, writeEnd             bool
	preferData                    bool
}

// outFrame is a frame waiting to go, encoded once, as Next sends it.
type outFrame struct {
	msg   []byte
	cost  int
	flags byte
}

// Mux has one bounded input and output queue per preauthorized wire.
// Neither a stalled reader nor a stalled writer blocks another wire.
type Mux struct {
	byID  map[uint32]*stream
	order []*stream
	next  int
}

// New fixes the session's binding set. The host budgets two windows per id.
func New(ids ...uint32) (*Mux, error) {
	m := &Mux{byID: make(map[uint32]*stream, len(ids))}
	for _, id := range ids {
		if id == 0 || m.byID[id] != nil {
			return nil, ErrProtocol
		}
		s := &stream{id: id}
		m.byID[id] = s
		m.order = append(m.order, s)
	}
	return m, nil
}

// Send queues a frame for this direction. Retry port.ErrFull after Next
// frees capacity. A terminal frame always fits behind all accepted data.
func (m *Mux) Send(id uint32, f port.Frame) error {
	s := m.byID[id]
	if s == nil || !valid(f) {
		return ErrProtocol
	}
	if s.writeEnd {
		return ErrClosed
	}
	n := Cost(f)
	last := len(s.out) - 1
	replace := last >= 0 && f.Flags == Droppable && s.out[last].flags == Droppable
	if replace {
		n -= s.out[last].cost
	}
	if s.queued+n > Window {
		return port.ErrFull
	}
	s.queued += n
	out := outFrame{msg: encode(id, f), cost: Cost(f), flags: f.Flags} // the caller's bytes copied as they are encoded
	if replace {
		s.out[last] = out
	} else {
		s.out = append(s.out, out)
	}
	s.writeEnd = f.Flags == End || f.Flags == Error
	return nil
}

// Receive accepts exactly one WebSocket binary message. It returns the wire id or zero for a grant. Close the session
// on an error. Only Read releases space for an incoming data frame.
func (m *Mux) Receive(b []byte) (uint32, error) {
	id, f, err := decode(b)
	s := m.byID[id]
	if err != nil || s == nil {
		return 0, ErrProtocol
	}
	if f.Flags == credit {
		n, rest, ok := number(f.Bytes)
		if !ok || len(rest) != 0 || n == 0 || n > Window || int(n) > s.sent {
			return 0, ErrProtocol
		}
		s.sent -= int(n)
		return 0, nil
	}
	if s.readEnd || s.received+Cost(f) > Window {
		return 0, ErrProtocol
	}
	s.received += Cost(f)
	s.readEnd = f.Flags == End || f.Flags == Error
	f.Bytes = bytes.Clone(f.Bytes)
	s.in = append(s.in, f)
	return id, nil
}

// Read returns the next frame, including a terminal frame, if one is ready.
func (m *Mux) Read(id uint32) (port.Frame, bool) {
	s := m.byID[id]
	if s == nil || len(s.in) == 0 {
		return port.Frame{}, false
	}
	f := s.in[0]
	s.in = slices.Delete(s.in, 0, 1)
	s.grant += Cost(f)
	return f, true
}

// Next selects one binary WebSocket message in round-robin order. Alternate
// credit and data on a busy duplex wire so neither can starve the other.
func (m *Mux) Next() ([]byte, bool) {
	for range m.order {
		s := m.order[m.next]
		m.next = (m.next + 1) % len(m.order)
		ready := len(s.out) > 0 && s.sent+s.out[0].cost <= Window
		if s.grant > 0 && (!s.preferData || !ready) {
			f := port.Frame{Flags: credit, Bytes: binary.AppendUvarint(nil, uint64(s.grant))}
			s.received -= s.grant
			s.grant = 0
			s.preferData = true
			return encode(s.id, f), true
		}
		if ready {
			out := s.out[0]
			s.out = slices.Delete(s.out, 0, 1)
			s.queued -= out.cost
			s.sent += out.cost
			s.preferData = false
			return out.msg, true
		}
	}
	return nil, false
}
