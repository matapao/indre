package mount

import "slices"

// Binding names one wire in its session. A local exact name may be exported.
// An import gives the local alias in Name and the approved source in From
// and Resource. The server resolves From to an installation before binding.
type Binding struct {
	Name     string `json:"name,omitempty"`
	Export   bool   `json:"export,omitempty"`
	From     string `json:"from,omitempty"`
	Resource string `json:"resource,omitempty"`
}

// Approval is the host's assertion that a person authorized this exact
// subscription. From and To are full installation identities, never patterns.
type Approval struct {
	From     string `json:"from"`
	Resource string `json:"resource"`
	To       string `json:"to"`
}

// Valid checks the shape only. The host verifies both installations.
func (a Approval) Valid() bool {
	b, err := bind(a.Resource)
	return a.From != "" && a.To != "" && a.From != a.To && err == nil && !b.pattern
}

// ReplaceApprovals installs the complete trusted set in one step. Invalid
// input leaves the previous set intact. An empty set revokes all imports.
func (t *Table) ReplaceApprovals(approved []Approval) error {
	next := make(map[Approval]bool, len(approved))
	for _, a := range approved {
		if !a.Valid() || next[a] {
			return ErrDenied
		}
		next[a] = true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return ErrClosed
	}
	for a := range t.approved {
		if !next[a] {
			t.revokeLocked(a)
		}
	}
	t.approved = next
	return nil
}

// A fixed binding set has one output queue. End affected sessions and
// discard queued messages before releasing the lock.
func (t *Table) revokeLocked(a Approval) {
	delete(t.approved, a)
	if dst := t.apps[a.To]; dst != nil {
		for s := range dst.sessions {
			if slices.ContainsFunc(s.names, func(b binding) bool { return b.From == a.From && b.Resource == a.Resource }) {
				s.closeLocked(ErrDenied)
			}
		}
	}
}
