package pipe_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/matapao/indre/port"
	"github.com/matapao/indre/x/pipe"
)

func running(a, b pipe.Port) <-chan error {
	done := make(chan error, 1)
	go func() { done <- pipe.Pipe(a, b) }()
	return done
}

func ended(t *testing.T, want error, ports ...pipe.Port) {
	t.Helper()
	for _, p := range ports {
		select {
		case <-p.Done:
			if !errors.Is(p.Err(), want) {
				t.Fatalf("port cause = %v, want %v", p.Err(), want)
			}
		default:
			t.Fatal("pipe left the port running")
		}
	}
}

func TestPipeOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inA, outA := make(chan port.Frame), make(chan port.Frame)
		inB, outB := make(chan port.Frame), make(chan port.Frame)
		a := pipe.New(t.Context(), inA, outA, pipe.Block)
		b := pipe.New(t.Context(), inB, outB, pipe.Block)
		done := running(a, b)
		for i := byte(1); i <= 3; i++ {
			inA <- port.Frame{Bytes: []byte{'a', i}, Flags: i}
			inB <- port.Frame{Bytes: []byte{'b', i}, Flags: i}
			if f := <-outB; f.Flags != i || f.Bytes[0] != 'a' || f.Bytes[1] != i {
				t.Fatalf("at b: %+v", f)
			}
			if f := <-outA; f.Flags != i || f.Bytes[0] != 'b' || f.Bytes[1] != i {
				t.Fatalf("at a: %+v", f)
			}
		}
		close(inB)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		ended(t, nil, a, b)
		for _, out := range []chan port.Frame{outA, outB} {
			if _, ok := <-out; ok {
				t.Fatal("output left open")
			}
		}
		close(inA) // still owned by the producer
	})
}

func TestPipeCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		inA, outA := make(chan port.Frame), make(chan port.Frame)
		inB, outB := make(chan port.Frame), make(chan port.Frame)
		a := pipe.New(t.Context(), inA, outA, pipe.Block)
		b := pipe.New(ctx, inB, outB, pipe.Block)
		done := running(a, b)
		inA <- port.Frame{}
		inB <- port.Frame{Flags: 1}
		if (<-outA).Flags != 1 {
			t.Fatal("a slow reader stalled the reverse direction")
		}
		inB <- port.Frame{}
		synctest.Wait()
		select {
		case inA <- port.Frame{}:
			t.Fatal("the blocked direction read ahead")
		default:
		}
		want := errors.New("transport stopped")
		cancel(want)
		if err := <-done; !errors.Is(err, want) {
			t.Fatalf("pipe cause = %v", err)
		}
		ended(t, want, a, b)
	})
}

func TestFullQueue(t *testing.T) {
	for _, tt := range []struct {
		name   string
		policy pipe.Policy
		first  byte
		err    error
	}{
		{"latest", pipe.DropOldest, 2, nil},
		{"reliable", pipe.Fail, 1, port.ErrFull},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in, out := make(chan port.Frame, 3), make(chan port.Frame, 2)
			a := pipe.New(t.Context(), in, make(chan port.Frame), pipe.Block)
			b := pipe.New(t.Context(), make(chan port.Frame), out, tt.policy)
			for i := byte(1); i <= 3; i++ {
				in <- port.Frame{Flags: i}
			}
			close(in)
			if err := pipe.Pipe(a, b); !errors.Is(err, tt.err) {
				t.Fatalf("pipe cause = %v, want %v", err, tt.err)
			}
			ended(t, tt.err, a, b)
			if len(out) != 2 || (<-out).Flags != tt.first || (<-out).Flags != tt.first+1 {
				t.Fatal("wrong queued frames")
			}
		})
	}
}

func TestEndedTransport(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	in, out := make(chan port.Frame, 1), make(chan port.Frame, 1)
	in <- port.Frame{}
	a := pipe.Port{In: in, Out: make(chan port.Frame), Done: ctx.Done(), Err: ctx.Err}
	b := pipe.New(t.Context(), make(chan port.Frame), out, pipe.Block)
	if err := pipe.Pipe(a, b); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ended(t, context.Canceled, a, b)
	if len(in) != 1 || len(out) != 0 {
		t.Fatal("consumed input after the transport ended")
	}
}

func TestInvalidQueueEndsBothPorts(t *testing.T) {
	for _, shared := range []bool{false, true} {
		outA, outB := make(chan port.Frame), make(chan port.Frame)
		policy := pipe.DropOldest
		if shared {
			outB, policy = outA, pipe.Block
		}
		a := pipe.New(t.Context(), make(chan port.Frame), outA, pipe.Block)
		b := pipe.New(t.Context(), make(chan port.Frame), outB, policy)
		err := pipe.Pipe(a, b)
		if err == nil {
			t.Fatal("accepted an invalid queue")
		}
		ended(t, err, a, b)
	}
}
