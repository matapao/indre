package port_test

import (
	"errors"
	"testing"

	"github.com/matapao/indre/port"
)

func TestQueueOffer(t *testing.T) {
	q := make(port.Queue[int], 3)
	for _, item := range []struct {
		value    int
		optional bool
		want     error
	}{
		{1, false, nil}, // reliable
		{2, true, nil},  // exactly at half
		{3, true, nil},  // skip this frame, preserving the first two
		{4, false, nil}, // still room for a reliable frame
		{5, true, nil},  // a skipped frame cannot end a full reader
		{6, false, port.ErrFull},
	} {
		if err := q.Offer(item.value, item.optional); !errors.Is(err, item.want) {
			t.Fatalf("offer %d: %v, want %v", item.value, err, item.want)
		}
	}
	if len(q) != 3 {
		t.Fatalf("queued %d, want 3", len(q))
	}
	for _, want := range []int{1, 2, 4} {
		if got := <-q; got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
}

func TestQueueWithoutCapacity(t *testing.T) {
	for _, empty := range []port.Queue[string]{nil, make(port.Queue[string])} {
		if err := empty.Offer("no slot", false); !errors.Is(err, port.ErrFull) {
			t.Fatalf("zero capacity: %v", err)
		}
	}
}
