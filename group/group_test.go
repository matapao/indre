package group

import (
	"slices"
	"testing"

	"github.com/matapao/indre/event"
)

func TestRecipients(t *testing.T) {
	a := Members[string]{1: "one", 2: "two", 3: "three"}
	b := Members[string]{1: "private"}
	for _, test := range []struct {
		group  Members[string]
		to     string
		leader int
		want   []string
	}{
		{a, "", 1, []string{"three", "two"}},
		{a, "all", 1, []string{"three", "two"}},
		{a, "1", 3, []string{"one"}},
		{a, "3", 2, []string{"three"}},
		{a, "leader", 1, []string{"one"}},
		{a, "leader", 0, nil},
		{a, "4", 1, nil},
		{b, "leader", 1, []string{"private"}},
		{b, "all", 1, nil},
	} {
		var got []string
		err := test.group.Send(test.to, 1, test.leader, func(name string) { got = append(got, name) })
		slices.Sort(got)
		if err != nil || !slices.Equal(got, test.want) {
			t.Errorf("to %q leader %d: got %v (%v), want %v", test.to, test.leader, got, err, test.want)
		}
	}
	for _, bad := range []string{"other.1", "-1", "0", "254", "255"} {
		if err := a.Send(bad, 1, 1, func(string) { t.Error("delivered invalid address") }); err == nil {
			t.Errorf("accepted invalid address %q", bad)
		}
	}
}

func TestSender(t *testing.T) {
	in, err := event.Decode([]byte(`{"specversion":"1.0","id":"1","source":"/elsewhere","type":"send",` +
		`"inreplyto":"spoof","from":99,"channel":23,"data":{ "n": 7 }}`))
	if err != nil {
		t.Fatal(err)
	}
	out := Message(in, "/here", "message", 4)
	from, _ := out.Text("from")
	if _, spoofed := out.Text("inreplyto"); out.Type != "message" || out.Source != "/here/members/4" || from != "4" || spoofed {
		t.Fatalf("untrusted identity or reply survived: %+v", out)
	}
	channel, _ := out.Text("channel")
	reply, _ := in.Text("inreplyto")
	if channel != "23" || string(out.Data) != `{ "n": 7 }` || reply != "spoof" || in.Source != "/elsewhere" {
		t.Fatal("stamping changed the input or the payload")
	}
	if out := Message(in, "/rooms/100%", "message", 4); out.Source != "" {
		t.Fatalf("a source that can't be set left %q", out.Source)
	}
}

func TestLimits(t *testing.T) {
	for limit, scale := range map[Limit]int{Connection: 1, Installation: 4, Host: 16} {
		frames, size, queue := 2048*scale, 16<<20*scale, 8<<20*scale
		if !limit.Allows(frames, size, queue) || !limit.Allows(0, 0, 0) ||
			limit.Allows(frames+1, 0, 0) || limit.Allows(0, size+1, 0) || limit.Allows(0, 0, queue+1) ||
			limit.Allows(-1, 0, 0) || limit.Allows(0, -1, 0) || limit.Allows(0, 0, -1) {
			t.Errorf("invalid budget for multiplier %d", scale)
		}
	}
}
