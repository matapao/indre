# mount

Gives each installation its own names. A session binds a fixed set of them, publishes on the exact ones and receives what matches, and the same name means something else in the next installation.

A name is words of ASCII letters, digits, `-` and `_`, separated by dots, at most 255 characters. `*` matches one word and a final `>` matches the rest, and both match only inside the installation that bound them. A name crosses to another installation only when three things agree: the source exports that exact binding, the receiver binds it with `From` and `Resource`, and the host has put that pair in the approvals.

**Promises**

- An installation can't name, subscribe to or reach another one's names without an approval for that exact name. A refused binding says only that it is unavailable.
- An import is read-only and can't be exported again. No subject list or routing goes with it.
- `ReplaceApprovals` takes the whole approved set at once, and an invalid set changes nothing. Taking one away ends the sessions that used it and discards what they had waiting.
- `OpenWith` binds every name asked for or none.
- A slow reader holds up nobody else. Its session's queue holds 64 KiB for each name it binds, and at least 512 KiB, each frame counted as [wire](../wire/README.md) counts credit, so all that one writer may have under way on a name fits. An optional frame may be skipped once half is taken. A reliable one that doesn't fit ends that reader's session with `port.ErrFull`.
- Everything has a bound: 128 wires and 16 sessions for an installation, 1,024 and 128 for the whole host, 65,536 bytes for a frame, and what [group](../group/README.md) lets an installation and the host send in a second. Each installation pays for what it sends and for its own copies. A sender, or the host, over its budget has the publication refused with `ErrLimit`. A receiver over its budget skips an optional frame, and a reliable one ends its session with `ErrLimit`, so it loses only its own.
- `Forget` ends an installation's sessions and takes back every approval to or from it.

**Relies on** the host for who each installation is, and for the approvals. It takes both as given.

**Doesn't** know what a name stands for or why something was approved, keep anything that was published, or let a name leave the process.

**Proved by** `mount_test.go` (isolation, bound names, limits, replacement, a slow reader, a burst), `imports_test.go` (approval, export, revoking, budgets, forgetting) and `rate_test.go`.

Next: [transport](../transport/README.md) carries streams between machines.
