package port_test

import (
	"errors"
	"testing"

	"github.com/matapao/indre/port"
)

func TestQueueOffer(t *testing.T) {
	q := make(port.Queue[int], 3)
	for _, item := range []struct {
		value, dropAfter int
		want             error
	}{
		{1, 0, nil}, // reliable
		{2, 1, nil}, // exactly at the threshold
		{3, 1, nil}, // skip this frame, preserving the first two
		{4, 0, nil}, // still room for a reliable frame
		{5, 1, nil}, // a skipped frame cannot end a full reader
		{6, 0, port.ErrFull},
	} {
		if err := q.Offer(item.value, item.dropAfter); !errors.Is(err, item.want) {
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
		if err := empty.Offer("no slot", 0); !errors.Is(err, port.ErrFull) {
			t.Fatalf("zero capacity: %v", err)
		}
	}
}
