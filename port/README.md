# port

Moves frames inside one process, in order and within bounds. Everything that has to wait for a slower reader waits, drops or fails here by a rule chosen in advance.

`Pipe` joins two ports and forwards in both directions until an input ends, a port is cancelled or a queue policy ends it. The policy of each output says what happens when it is full:

- `Block` waits for room or cancellation.
- `DropOldest` makes room for the newest frame.
- `Fail` ends both directions with `ErrFull`.

`Queue` is the output of a fan-out that has one writer. `Offer` never waits. It skips an optional frame once more than half the queue is waiting, so a reliable one still finds room, and returns `ErrFull` when nothing fits.

**Promises.** Frames in one direction keep their order. Both sides end together, and `Err` says why, with nil for a clean end. Cancelling interrupts a write that is waiting. Neither type grows past the capacity it was given.

**Relies on** Go's channels and nothing else in Indre.

**Doesn't** look inside a frame, copy it or say who may send it. The sender leaves the bytes alone once they are sent.

**Proved by** `port_test.go` (order, cancellation, each policy, a transport that ended first) and `queue_test.go`, run with the race detector.

Next: [wire](../wire/README.md) puts frames on a socket, and [mount](../mount/README.md) gives each session a queue.
