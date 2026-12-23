# port

The frame that moves between the parts of one process: its bytes, and one byte of flags. `ErrFull` is what a part says when its output has no room for a frame that may not be skipped.

**Doesn't** hold, move or copy a frame, or say what its flags mean. [wire](../wire/README.md) defines the flags. [mount](../mount/README.md) and [x/pipe](../x/pipe/README.md) hold frames, each with its own bound.

**Relies on** the sender to leave the bytes alone once they are sent.

**Proved by** the tests of the packages that hold frames.

Next: [wire](../wire/README.md) puts frames on a socket, and [mount](../mount/README.md) brings them to each session that binds their name.
