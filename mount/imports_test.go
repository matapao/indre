package mount

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/matapao/indre/port"
	"github.com/matapao/indre/wire"
)

func bindSession(t *testing.T, table *Table, installation string, names ...Binding) *Session {
	t.Helper()
	s, err := table.OpenWith(installation, names)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func permit(t *testing.T, table *Table, approvals ...Approval) {
	t.Helper()
	if err := table.ReplaceApprovals(approvals); err != nil {
		t.Fatal(err)
	}
}

func refuse(t *testing.T, table *Table, installation string, binding Binding) {
	t.Helper()
	if s, err := table.OpenWith(installation, []Binding{{Name: "local"}, binding}); s != nil || err == nil {
		t.Fatalf("unexpected admission of %+v in %s", binding, installation)
	}
}

func publish(t *testing.T, s *Session, id uint32, payload string) {
	t.Helper()
	if err := s.Publish(id, port.Frame{Bytes: []byte(payload)}); err != nil {
		t.Fatal(err)
	}
}

func TestImportsRequireExactApproval(t *testing.T) {
	var table Table
	incoming := Binding{Name: "local", From: "source.1", Resource: "score"}
	grant := Approval{"source.1", "score", "reader.1"}
	refuse(t, &table, "reader.1", incoming)
	permit(t, &table, grant)
	for _, app := range []string{"reader", "reader.2", "third.1", "source.1"} {
		refuse(t, &table, app, incoming)
	}
	for _, invalid := range []Binding{
		{Name: "local", From: "source", Resource: "score"},
		{Name: "local", From: "source.2", Resource: "score"},
		{Name: "local", From: "source.1", Resource: "Score"},
		{Name: "local", From: "source.1", Resource: "score.latest"},
		{Name: "local", From: "source.1", Resource: ">"},
		{Name: "local", From: "source.1"},
		{Name: "local", Resource: "score"},
		{Name: "*", From: "source.1", Resource: "score"},
		{Name: "local", From: "source.1", Resource: "score", Export: true},
		{Name: "public.>", Export: true},
	} {
		refuse(t, &table, "reader.1", invalid)
	}
	if table.wires != 0 || table.sessions != 0 {
		t.Fatal("refused request left a partial binding")
	}
	for _, bad := range []Approval{
		{"", "score", "reader.1"}, {"source.1", "score", ""}, {"source.1", "score", "source.1"},
		{"source.1", "", "reader.1"}, {"source.1", "bad..name", "reader.1"},
		{"source.1", "*", "reader.1"}, {"source.1", "score.>", "reader.1"},
	} {
		if bad.Valid() {
			t.Errorf("valid approval %+v", bad)
		}
		err := table.ReplaceApprovals([]Approval{{"source.1", "score", "third.1"}, bad})
		if !errors.Is(err, ErrDenied) {
			t.Fatalf("malformed batch: %v", err)
		}
		refuse(t, &table, "third.1", incoming)
	}
	if err := table.ReplaceApprovals([]Approval{grant, grant}); !errors.Is(err, ErrDenied) {
		t.Fatal("duplicate approval")
	}
	bindSession(t, &table, "reader.1", incoming) // a failed change leaves the original set intact
}

func TestOnlyExplicitExportsReachImports(t *testing.T) {
	var table Table
	permit(t, &table, Approval{"a", "x", "b"}, Approval{"b", "alias", "c"})
	// Admission may precede an exporter. Neither a wildcard in the recipient's
	// app nor a third party listening to its alias gets a copy.
	receiver := bindSession(t, &table, "b", Binding{Name: "other"}, Binding{Name: "alias", From: "a", Resource: "x"})
	wildcard := open(t, &table, "b", ">")
	third := bindSession(t, &table, "c", Binding{Name: "nested", From: "b", Resource: "alias"})
	plain := open(t, &table, "a", "x")
	publish(t, plain, 1, "private")
	quiet(t, receiver)
	source := bindSession(t, &table, "a", Binding{Name: "x", Export: true}, Binding{Name: "y", Export: true})
	publish(t, plain, 1, "still private")
	publish(t, source, 2, "unrelated")
	quiet(t, receiver)
	publish(t, source, 1, "shared")
	received(t, receiver, "shared", 2)
	quiet(t, wildcard)
	quiet(t, third)
	if err := receiver.Publish(2, port.Frame{}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("republished import: %v", err)
	}
	publish(t, open(t, &table, "b", "alias"), 1, "local only")
	quiet(t, receiver)
	quiet(t, third)
	received(t, wildcard, "local only", 1)
}

func TestRevokeExactGrant(t *testing.T) {
	var table Table
	grant := Approval{"a", "x", "b"}
	keep := []Approval{{"a", "y", "b"}, {"a", "x", "c"}, {"d", "x", "b"}}
	permit(t, &table, append(keep, grant)...)
	source := bindSession(t, &table, "a", Binding{Name: "x", Export: true}, Binding{Name: "y", Export: true})
	other := bindSession(t, &table, "d", Binding{Name: "x", Export: true})
	in := Binding{Name: "in", From: "a", Resource: "x"}
	revoked := bindSession(t, &table, "b", in)
	retained := bindSession(t, &table, "b", Binding{Name: "sameSource", From: "a", Resource: "y"}, Binding{Name: "sameName", From: "d", Resource: "x"})
	another := bindSession(t, &table, "c", in)
	publish(t, source, 1, "before")
	if len(revoked.In()) != 1 {
		t.Fatal("no queued delivery before revocation")
	}
	permit(t, &table, keep...)
	ended(t, revoked, ErrDenied)
	refuse(t, &table, "b", in)
	received(t, another, "before", 1)
	publish(t, source, 1, "after")
	quiet(t, revoked)
	quiet(t, retained)
	received(t, another, "after", 1)
	publish(t, source, 2, "kept")
	received(t, retained, "kept", 1)
	publish(t, other, 1, "independent")
	received(t, retained, "independent", 2)
}

func TestForgetRevokesBothDirections(t *testing.T) {
	for _, old := range []string{"source.1", "reader.1"} {
		t.Run(old, func(t *testing.T) {
			var table Table
			permit(t, &table, Approval{"source.1", "x", "reader.1"})
			sender := bindSession(t, &table, "source.1", Binding{Name: "x", Export: true})
			in := Binding{Name: "in", From: "source.1", Resource: "x"}
			reader := bindSession(t, &table, "reader.1", in)
			publish(t, sender, 1, "queued")
			table.Forget(old)
			if old == "reader.1" {
				ended(t, reader, ErrClosed)
			} else {
				ended(t, reader, ErrDenied)
				ended(t, sender, ErrClosed)
			}
			refuse(t, &table, "reader.1", in)
			refuse(t, &table, "reader.2", in)
			refuse(t, &table, "reader.1", Binding{Name: "in", From: "source.2", Resource: "x"})
		})
	}
}

func TestExportLifetimeAndPayload(t *testing.T) {
	var table Table
	permit(t, &table, Approval{"a", "x", "b"}, Approval{"a", "x", "c"})
	source := bindSession(t, &table, "a", Binding{Name: "x", Export: true})
	in := Binding{Name: "in", From: "a", Resource: "x"}
	b := bindSession(t, &table, "b", in)
	c := bindSession(t, &table, "c", in)
	publish(t, source, 1, "shared")
	if len(b.In()) != 1 {
		t.Fatal("missing b copy")
	}
	(<-b.In()).Frame.Bytes[0] = 'X'
	received(t, c, "shared", 1)
	stale := *source
	source.Close()
	if err := stale.Publish(1, port.Frame{}); !errors.Is(err, ErrClosed) {
		t.Fatal("detached publisher remained active")
	}
	quiet(t, b)
	quiet(t, c)
}

func TestImportBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var table Table
		permit(t, &table, Approval{"a", "x", "b"}, Approval{"a", "x", "c"})
		source := bindSession(t, &table, "a", Binding{Name: "x", Export: true})
		bindings := make([]Binding, appWires)
		for i := range bindings {
			bindings[i] = Binding{Name: "local", From: "a", Resource: "x"}
		}
		busy := bindSession(t, &table, "b", bindings...)
		fast := bindSession(t, &table, "c", bindings[0])
		for range 64 {
			publish(t, source, 1, "x")
			if len(busy.In()) != appWires {
				t.Fatal("partial fanout")
			}
			for range appWires {
				<-busy.In()
			}
			received(t, fast, "x", 1)
		}
		publish(t, source, 1, "x")
		ended(t, busy, ErrLimit)
		received(t, fast, "x", 1)
		if table.usage["a"].frames != 65 || table.usage["b"].frames != 8192 || table.usage["c"].frames != 65 || table.host.frames != 8192+130 {
			t.Fatal("wrong per-installation or host charge")
		}
	})
}

func TestSlowImport(t *testing.T) {
	var table Table
	permit(t, &table, Approval{"a", "x", "b"}, Approval{"a", "x", "c"})
	source := bindSession(t, &table, "a", Binding{Name: "x", Export: true})
	in := Binding{Name: "in", From: "a", Resource: "x"}
	slow := bindSession(t, &table, "b", in)
	fast := bindSession(t, &table, "c", in)
	for range cap(slow.In()) {
		publish(t, source, 1, "data")
		received(t, fast, "data", 1)
	}
	if err := source.Publish(1, port.Frame{Flags: wire.Droppable}); err != nil {
		t.Fatal(err)
	}
	receivedOptional := len(fast.In()) == 1 && (<-fast.In()).Frame.Flags == wire.Droppable
	if !receivedOptional || slow.Err() != nil {
		t.Fatal("optional frame ended a reader or blocked delivery")
	}
	publish(t, source, 1, "next")
	ended(t, slow, port.ErrFull)
	received(t, fast, "next", 1)
}
