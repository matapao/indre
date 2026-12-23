# pipe

Joins two [ports](../../port/README.md) inside a process. Incubating.

`Pipe` forwards frames in both directions until an input ends, a port is cancelled or a full output ends it. Each output chooses in advance what happens when it is full:

- `Block` waits for room or cancellation.
- `DropOldest` makes room for the newest frame. It needs an output with room for one, and is refused without.
- `Fail` ends both directions with `port.ErrFull`.

**Promises.** Frames in one direction keep their order. Both sides end together, and `Err` says why, with nil for a clean end. Cancelling interrupts a write that is waiting.

**Relies on** the caller for the channels and their capacity.

**Doesn't** look inside a frame or copy it.

**Proved by** `pipe_test.go`: order and cancellation in simulated time, each policy and a transport that ended first.

Next: [x/reach](../reach/README.md) opens a program's own HTTP connections.
