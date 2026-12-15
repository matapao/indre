// Package port joins ordered, bounded streams of frames inside a process.
package port

import (
	"context"
	"errors"
	"sync"
)

// Frame is opaque to the pipe. Senders must leave Bytes unchanged after sending.
type Frame struct {
	Bytes []byte
	Flags byte
}

// Policy determines what Pipe does when an output queue is full.
type Policy uint8

const (
	Block      Policy = iota // wait for space or cancellation
	DropOldest               // make room for the newest frame
	Fail                     // stop both directions with ErrFull
)

// ErrFull ends a pipe when a Fail output has no room for its next frame.
var ErrFull = errors.New("port: output queue full")

var errClean = errors.New("port: ended cleanly")

// Port is one side of a pipe. Its producer owns In. Pipe is the only sender
// to Out and closes it on return. A literal Port uses Block and may supply
// Done and Err from a transport that manages its own lifetime.
type Port struct {
	In   <-chan Frame
	Out  chan<- Frame
	Done <-chan struct{}
	Err  func() error

	policy Policy
	queue  <-chan Frame
	end    context.CancelCauseFunc
}

// New makes a single-use port. DropOldest requires a buffered output.
// Cancel ctx to interrupt even a blocked write.
// Done closes on cancellation or when either end of the pipe finishes.
// Err then reports the cause, or nil for a clean end of input.
func New(ctx context.Context, in <-chan Frame, out chan Frame, policy Policy) Port {
	ctx, end := context.WithCancelCause(ctx)
	return Port{
		In: in, Out: out, Done: ctx.Done(), policy: policy, queue: out, end: end,
		Err: func() error {
			err := context.Cause(ctx)
			if errors.Is(err, errClean) {
				return nil
			}
			return err
		},
	}
}

func (p Port) reason() error {
	if p.Err != nil {
		return p.Err()
	}
	return nil
}

// Pipe forwards in both directions until an input ends, a port is canceled,
// or its policy ends the pipe. Each direction preserves frame order.
func Pipe(a, b Port) error {
	err := join(a, b)
	cause := err
	if cause == nil {
		cause = errClean
	}
	for _, p := range []Port{a, b} {
		if p.end != nil {
			p.end(cause)
		}
	}
	if a.Out != nil {
		close(a.Out)
	}
	if b.Out != nil && b.Out != a.Out {
		close(b.Out)
	}
	return err
}

func join(a, b Port) error {
	if a.Out == nil || b.Out == nil || a.Out == b.Out {
		return errors.New("port: two distinct outputs required")
	}
	// Check both ends before consuming any input.
	for _, p := range []Port{a, b} {
		if p.In == nil || p.policy > Fail || p.policy == DropOldest && cap(p.Out) == 0 {
			return errors.New("port: invalid input or queue policy")
		}
		select {
		case <-p.Done:
			return p.reason()
		default:
		}
	}
	stop := make(chan struct{})
	result := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Go(func() { result <- forward(stop, a, b) })
	wg.Go(func() { result <- forward(stop, b, a) })
	var err error
	select {
	case <-a.Done:
		err = a.reason()
	case <-b.Done:
		err = b.reason()
	case err = <-result:
	}
	close(stop)
	wg.Wait()
	return err
}

func forward(stop <-chan struct{}, src, dst Port) error {
	for {
		var f Frame
		var ok bool
		select {
		case <-stop:
			return nil
		case f, ok = <-src.In:
			if !ok {
				return src.reason()
			}
		}
		if dst.policy != Block {
			select {
			case <-stop:
				return nil
			case dst.Out <- f:
				continue
			default:
			}
			if dst.policy == Fail {
				return ErrFull
			}
			// A consumer may already have freed the slot.
			select {
			case <-dst.queue:
			default:
			}
		}
		select {
		case <-stop:
			return nil
		case dst.Out <- f:
		}
	}
}
