# local

Runs a NATS server inside the process, for streams between a peer and its host without the internet. Incubating.

With only a host ID it opens no socket and contacts nobody: `Dial` and `Local` meet in memory. Two more roads are opened by separate settings:

- `WiFi` listens on one private address for one peer, over TLS 1.3.
- `Leaf` connects out to one hub, over TLS 1.3 against the roots it is given. Streams that arrive this way carry a second TLS that ends here, and the peer needs a certificate from the issuers the host trusts.

**Promises.** Each road has an account of its own, so a stream on one can't be seen from another. A peer can open streams to the host and can't touch control subjects. The host can answer an opening once, within 5 seconds. A missing or weak setting is refused before anything listens. An unreachable hub never stops local use.

**Relies on** [transport](../../transport/README.md) for the streams, and on the caller for certificates, passwords and the decision to open a road.

**Doesn't** give out a NATS connection, keep messages, or choose who the peer is.

**Proved by** `local_test.go` (no listener by default, Wi-Fi's refusals and its stream) and `leaf_test.go` (the hub sees no plain text, a certificate is required, refused settings).

Next: [x/pipe](../pipe/README.md) joins two ports inside a process.
