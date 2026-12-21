# group

Picks who gets a message in a group, and stamps it with the identity the host authenticated.

`Members.Send` delivers to everyone but the sender, to the leader or to one numbered member. `Message` clones an [event](../event/README.md) and replaces its type, source and sender, so nothing a sender wrote about itself survives. `Limit` says how many frames and bytes a connection, an installation and the whole host may use in a second, and how much may wait in their queues.

**Promises.** A sender can't name itself as someone else, and can't answer on the server's behalf. A message to an absent member reaches nobody and is no error. Each limit is a fixed multiple of a single connection's.

**Relies on** the caller holding its own lock, and handing over only the current membership of one group. Delivery must enqueue without waiting.

**Doesn't** keep members, choose a leader or decide who may join.

**Proved by** `group_test.go`: recipients, the replaced sender and the limits at their edges.

Next: [mount](../mount/README.md) applies the same limits to names.
