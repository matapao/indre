// Package port has the frame that moves inside a process, and the error of an
// output that is full.
package port

import "errors"

// Frame is opaque to what carries it. Senders must leave Bytes unchanged after sending.
type Frame struct {
	Bytes []byte
	Flags byte
}

// ErrFull is an output with no room for its next frame.
var ErrFull = errors.New("port: output queue full")
