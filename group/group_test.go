package group

import (
	"slices"
	"testing"

	"github.com/cloudevents/sdk-go/v2/event"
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
	in := event.New()
	in.SetSource("/elsewhere")
	in.SetType("send")
	in.SetExtension("inreplyto", "spoof")
	in.SetExtension("from", 99)
	in.SetExtension("channel", 23)
	if err := in.SetData(event.ApplicationJSON, map[string]int{"n": 7}); err != nil {
		t.Fatal(err)
	}
	out := Message(in, "/here", "message", 4)
	ext := out.Extensions()
	if out.Type() != "message" || out.Source() != "/here/members/4" || ext["from"] != int32(4) || ext["inreplyto"] != nil {
		t.Fatalf("untrusted identity or reply survived: %v", out)
	}
	if ext["channel"] != int32(23) || string(out.Data()) != string(in.Data()) || in.Extensions()["inreplyto"] != "spoof" || in.Source() != "/elsewhere" {
		t.Fatal("stamping changed the input or the payload")
	}
	if out := Message(in, "/rooms/100%", "message", 4); out.Source() != "" {
		t.Fatalf("a source that can't be set left %q", out.Source())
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
