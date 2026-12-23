# port

The frame that moves between parts inside one process, and a bounded queue it can wait in for a slower reader.

`Queue` is the output of a fan-out that has one writer. `Offer` never waits. It skips an optional frame once more than half the queue is waiting, so a reliable one still finds room in a queue of three or more, and returns `ErrFull` when nothing fits.

**Promises.** Frames keep their order, and a queue never grows past the capacity it was given.

**Relies on** Go's channels and nothing else in indre.

**Doesn't** look inside a frame, copy it or say who may send it. The sender leaves the bytes alone once they are sent.

**Proved by** `queue_test.go`: what is queued and in which order, what is skipped, and a queue that is full or holds nothing.

Next: [wire](../wire/README.md) puts frames on a socket, and [mount](../mount/README.md) brings them to each session that binds their name.
