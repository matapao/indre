# mount

Gives each installation its own names. A session binds a fixed set of them, publishes on the exact ones and receives what matches, and the same name means something else in the next installation.

A name is words separated by dots, at most 255 characters. `*` matches one word and a final `>` matches the rest, and both match only inside the installation that bound them. A name crosses to another installation only when three things agree: the source exports that exact binding, the receiver binds it with `From` and `Resource`, and the host has put that pair in the approvals.

**Promises**

- An installation can't name, subscribe to or reach another one's names without an approval for that exact name. A refused binding says only that it is unavailable.
- An import is read-only and can't be exported again. No subject list or routing goes with it.
- `ReplaceApprovals` takes the whole approved set at once, and an invalid set changes nothing. Taking one away ends the sessions that used it and discards what they had waiting.
- `OpenWith` binds every name asked for or none.
- A slow reader holds up nobody else. An optional frame may be skipped. A reliable one that doesn't fit ends that reader's session with `port.ErrFull`.
- Everything has a bound: 128 wires and 16 sessions for an installation, 1,024 and 128 for the whole host, and the traffic limits of [group](../group/README.md). Each installation pays for what it sends and for its own copies, so a receiver over its budget loses only its own.

**Relies on** the host for who each installation is, and for the approvals. It takes both as given.

**Doesn't** know what a name stands for or why something was approved, keep anything that was published, or let a name leave the process.

**Proved by** `mount_test.go` (isolation, bound names, limits, replacement, a slow reader), `imports_test.go` (approval, export, revoking, budgets) and `rate_test.go`.

Next: [wire](../wire/README.md) carries a session's frames to the other end.
