// Package group selects recipients and stamps the identity authenticated
// by the host. Each caller supplies only one group's current membership.
package group

import (
	"errors"
	"strconv"

	"github.com/matapao/indre/event"
)

// Members is a view held under the caller's lock. The callback must enqueue
// without blocking and must leave membership unchanged.
type Members[T any] map[int]T

// Send delivers to one member or to everyone but the sender. Directing a
// message to yourself, including as leader, is allowed. Absent members get
// nothing. The caller decides whether to deliver to a disconnected member.
func (m Members[T]) Send(to string, from, leader int, deliver func(T)) error {
	target := leader
	switch to {
	case "", "all":
		for id, member := range m {
			if id != from {
				deliver(member)
			}
		}
		return nil
	case "leader":
		if leader == 0 {
			return nil
		}
	default:
		id, err := strconv.Atoi(to)
		if err != nil || id < 1 || id > 253 {
			return errors.New("to is all, leader or a member's number")
		}
		target = id
	}
	if member, ok := m[target]; ok {
		deliver(member)
	}
	return nil
}

// Message replaces untrusted routing metadata without changing the caller's
// event or the application data. Only the server can issue replies.
func Message(e event.Event, source, kind string, from int) event.Event {
	out := e.Clone()
	_ = out.SetExtension("inreplyto", nil)
	out.Type = kind
	out.Source = source + "/members/" + strconv.Itoa(from)
	if !event.Reference(out.Source) {
		out.Source = "" // none, never the sender's own
	}
	_ = out.SetExtension("from", from)
	return out
}

// Limit is the multiplier of a single connection's traffic budget.
type Limit int

const (
	Connection   Limit = 1
	Installation Limit = 4
	Host         Limit = 16
)

// Allows checks the totals after a delivery. The first two counters are per
// second. The queue stays charged until a frame drains or its reader leaves.
func (l Limit) Allows(frames, bytes, queued int) bool {
	return frames >= 0 && bytes >= 0 && queued >= 0 && frames <= 2048*int(l) && bytes <= 16<<20*int(l) && queued <= 8<<20*int(l)
}
