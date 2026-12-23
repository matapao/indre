// Package mount binds wire IDs to local subjects. The host supplies the
// authenticated installation separately from every name its user chose.
// A wildcard can only match other local subjects in that same installation.
package mount

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/matapao/indre/group"
	"github.com/matapao/indre/port"
	"github.com/matapao/indre/wire"
)

// OwnSessions is how many sessions one installation may have open.
const OwnSessions = 16

const (
	ownWires      = 128 // one installation's
	totalWires    = 1024
	totalSessions = 128
	minQueue      = 8 // the windows a session's queue has room for, at least
)

var (
	ErrName     = errors.New("invalid local wire name")
	ErrLimit    = errors.New("wire quota reached")
	ErrClosed   = errors.New("wire binding closed")
	ErrReadOnly = errors.New("wildcards and imports can only listen")
	ErrDenied   = errors.New("wire import unavailable")
	ErrFrame    = errors.New("invalid publication")
)

type binding struct {
	Binding
	tokens  []string
	pattern bool
}

// A star consumes one token. A final > consumes one or more tokens.
func bind(name string) (binding, error) {
	if len(name) == 0 || len(name) > 255 {
		return binding{}, ErrName
	}
	b := binding{tokens: strings.Split(name, ".")}
	for i, part := range b.tokens {
		switch {
		case part == "*" || part == ">" && i == len(b.tokens)-1:
			b.pattern = true
		case part == "" || strings.Trim(part, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") != "":
			return binding{}, ErrName
		}
	}
	return b, nil
}

func (b binding) matches(name []string) bool {
	for i, part := range b.tokens {
		if i == len(name) {
			return false
		}
		if part == ">" {
			return true
		}
		if part != "*" && part != name[i] {
			return false
		}
	}
	return len(b.tokens) == len(name)
}

// Table is a host's collection of isolated local namespaces. Its zero value
// allows no imports. No subject resolves to a service or leaves this process.
type Table struct {
	mu              sync.Mutex
	spaces          map[string]*namespace
	approved        map[Approval]bool
	wires, sessions int
	closed          bool
	since           time.Time
	usage           map[string]traffic
	host            traffic
}

type traffic struct{ frames, size int }

// Check all budgets before committing any. An importer over budget loses
// its own deliveries without spending another installation's allowance.
// Keep this second's totals even if an installation closes its last session.
func (t *Table) charge(source string, copies map[string]int, size int) bool {
	if now := time.Now(); now.Sub(t.since) >= time.Second {
		t.since, t.host = now, traffic{}
		t.usage = make(map[string]traffic)
	}
	count := 0
	for installation, n := range copies {
		used := t.usage[installation]
		if !group.Installation.Allows(used.frames+n, used.size+n*size, 0) {
			if installation == source {
				return false
			}
			copies[installation] = 0
			continue
		}
		count += n
	}
	host := traffic{t.host.frames + count, t.host.size + count*size}
	if !group.Host.Allows(host.frames, host.size, 0) {
		return false
	}
	t.host = host
	for installation, n := range copies {
		used := t.usage[installation]
		t.usage[installation] = traffic{used.frames + n, used.size + n*size}
	}
	return true
}

type namespace struct {
	sessions map[*Session]struct{}
	wires    int
}

// Message identifies the receiving binding. IDs are one-based and local to
// the receiving session. Payloads have the same ownership rules as port.Frame.
type Message struct {
	ID    uint32
	Frame port.Frame
}

// Session holds a fixed set of authorized names for one connection.
type Session struct {
	table        *Table
	installation string
	names        []binding
	in           chan Message
	costs        []int // of the frames in waits, and of those taken since the last one
	waiting      int   // their sum
	done         chan struct{}
	err          error
}

// Open binds local names without exports or imports.
func (t *Table) Open(installation string, names []string) (*Session, error) {
	requests := make([]Binding, len(names))
	for i, name := range names {
		requests[i].Name = name
	}
	return t.OpenWith(installation, requests)
}

// OpenWith binds the complete set in order or none. The host serializes
// admission with installation replacement. An approved subscription can
// wait for its exporter to start. No earlier data is replayed.
func (t *Table) OpenWith(installation string, names []Binding) (*Session, error) {
	if installation == "" || len(names) == 0 {
		return nil, ErrName
	}
	if len(names) > ownWires {
		return nil, ErrLimit
	}
	bindings := make([]binding, len(names))
	for i, request := range names {
		b, err := bind(request.Name)
		if err != nil {
			return nil, err
		}
		if (request.From == "") != (request.Resource == "") || request.Export && request.From != "" ||
			b.pattern && (request.Export || request.From != "") {
			return nil, ErrName
		}
		b.Binding = request
		bindings[i] = b
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil, ErrClosed
	}
	for _, b := range bindings {
		if b.From != "" && !t.approved[Approval{b.From, b.Resource, installation}] {
			return nil, ErrDenied
		}
	}
	a := t.spaces[installation]
	if t.wires+len(names) > totalWires || t.sessions >= totalSessions ||
		a != nil && (a.wires+len(names) > ownWires || len(a.sessions) >= OwnSessions) {
		return nil, ErrLimit
	}
	if a == nil {
		if t.spaces == nil {
			t.spaces = make(map[string]*namespace)
		}
		a = &namespace{sessions: make(map[*Session]struct{})}
		t.spaces[installation] = a
	}
	// One publication can match every binding. Reserve at least a window
	// per wire, with at most totalWires + (minQueue-1)*totalSessions windows
	// across the host. The channel has a slot for each of the smallest frames
	// that fit in them.
	s := &Session{
		table: t, installation: installation, names: bindings,
		in: make(chan Message, max(minQueue, len(names))*wire.Window/wire.Least), done: make(chan struct{}),
	}
	a.sessions[s] = struct{}{}
	a.wires += len(names)
	t.wires += len(names)
	t.sessions++
	return s, nil
}

// In stays open. Select on Done as well, including while a wire is stalled.
func (s *Session) In() <-chan Message    { return s.in }
func (s *Session) Done() <-chan struct{} { return s.done }
func (s *Session) Err() error {
	select {
	case <-s.done:
		return s.err
	default:
		return nil
	}
}

// offerLocked queues msg without waiting for the reader. What waits is
// counted as a wire counts its credit, so what one writer may have under way
// on a name fits. An optional frame is skipped once more than half is taken, so a
// reliable one still finds room.
func (s *Session) offerLocked(msg Message) error {
	for len(s.costs) > len(s.in) { // the oldest, taken since
		s.waiting -= s.costs[0]
		s.costs = s.costs[1:]
	}
	most, cost := cap(s.in)*wire.Least, wire.Cost(msg.Frame)
	if msg.Frame.Flags == wire.Droppable && s.waiting > most/2 {
		return nil
	}
	if s.waiting+cost > most {
		return port.ErrFull
	}
	s.in <- msg // only the reader can change the room there is, by adding to it
	s.costs = append(s.costs, cost)
	s.waiting += cost
	return nil
}

// Only a session registered by this table owns a queue and can publish.
func (s *Session) ownerLocked() *namespace {
	if a := s.table.spaces[s.installation]; a != nil {
		if _, ok := a.sessions[s]; ok {
			return a
		}
	}
	return nil
}

// Publish can address only an exact name bound at Open. A slow reader
// cannot stall another session. Optional frames may be skipped at capacity.
// Reliable overflow ends the affected session with port.ErrFull.
func (s *Session) Publish(id uint32, frame port.Frame) error {
	t := s.table
	t.mu.Lock()
	defer t.mu.Unlock()
	own := s.ownerLocked()
	if own == nil {
		return ErrClosed
	}
	if id == 0 || uint(id) > uint(len(s.names)) || len(frame.Bytes) > wire.Window || frame.Flags != wire.Data && frame.Flags != wire.Droppable {
		return ErrFrame
	}
	source := s.names[id-1]
	if source.pattern || source.From != "" {
		return ErrReadOnly
	}
	type target struct {
		session *Session
		id      uint32
	}
	targets := make([]target, 0, ownWires)
	copies := map[string]int{s.installation: 1}
	// addReceivers adds the bindings of one installation's sessions that receive the source.
	addReceivers := func(installation string, space *namespace) {
		local := installation == s.installation
		for dst := range space.sessions {
			var slot uint32
			for _, b := range dst.names {
				slot++
				if local {
					if dst == s && id == slot || b.From != "" || !b.matches(source.tokens) {
						continue
					}
				} else if b.From != s.installation || b.Resource != source.Name {
					continue
				}
				targets = append(targets, target{dst, slot})
				copies[installation]++
			}
		}
	}
	addReceivers(s.installation, own)
	if source.Export { // and others, where the host approved it
		for installation, space := range t.spaces {
			if installation != s.installation && t.approved[Approval{s.installation, source.Name, installation}] {
				addReceivers(installation, space)
			}
		}
	}
	if !t.charge(s.installation, copies, len(frame.Bytes)) {
		return ErrLimit
	}
	if len(targets) == 0 {
		return nil
	}
	// Targets for one installation are contiguous. Share an immutable
	// payload inside it, never a mutable backing array between them.
	var copiedFor string
	out := frame
	for _, to := range targets {
		dst := to.session
		if dst.names == nil { // already full on an earlier binding
			continue
		}
		if copies[dst.installation] == 0 {
			if frame.Flags != wire.Droppable {
				dst.closeLocked(ErrLimit)
			}
			continue
		}
		if dst.installation != copiedFor {
			out.Bytes, copiedFor = bytes.Clone(frame.Bytes), dst.installation
		}
		if err := dst.offerLocked(Message{ID: to.id, Frame: out}); err != nil {
			dst.closeLocked(err)
		}
	}
	return s.err
}

func (s *Session) Close() {
	s.table.mu.Lock()
	defer s.table.mu.Unlock()
	s.closeLocked(nil)
}

func (s *Session) closeLocked(cause error) {
	a := s.ownerLocked()
	if a == nil {
		return
	}
	t := s.table
	delete(a.sessions, s)
	if len(a.sessions) == 0 {
		delete(t.spaces, s.installation)
	}
	a.wires -= len(s.names)
	t.wires -= len(s.names)
	t.sessions--
	s.names = nil
	s.err = cause
	for {
		select {
		case <-s.in:
		default:
			close(s.done)
			return
		}
	}
}

// Forget revokes the old installation's sessions and queued messages.
func (t *Table) Forget(installation string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.usage, installation)
	if a := t.spaces[installation]; a != nil {
		for s := range a.sessions {
			s.closeLocked(ErrClosed)
		}
	}
	for a := range t.approved {
		if a.From == installation || a.To == installation {
			t.revokeLocked(a)
		}
	}
}

// Close ends existing sessions and prevents further admissions.
func (t *Table) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.usage = nil
	t.approved = nil
	for _, a := range t.spaces {
		for s := range a.sessions {
			s.closeLocked(ErrClosed)
		}
	}
}
