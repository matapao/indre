# port

The frame that moves between parts inside one process, and the bounded queue it waits in for a slower reader.

`Queue` is the output of a fan-out that has one writer. `Offer` never waits. It skips an optional frame once more than half the queue is waiting, so a reliable one still finds room, and returns `ErrFull` when nothing fits.

**Promises.** Frames keep their order, and a queue never grows past the capacity it was given.

**Relies on** Go's channels and nothing else in indre.

**Doesn't** look inside a frame, copy it or say who may send it. The sender leaves the bytes alone once they are sent.

**Proved by** `queue_test.go`, run with the race detector.

Next: [wire](../wire/README.md) puts frames on a socket, and [mount](../mount/README.md) gives each session a queue.
