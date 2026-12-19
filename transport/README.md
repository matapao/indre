# transport

Carries connections over NATS subjects, so a host that only dials out can be reached from outside. A stream is a `net.Conn` at both ends. This package has the streams, the names a gateway routes by, the gateway itself, the pinned control channel and the page that starts a pairing.

## Streams

A gateway opens a stream to a host, and the host takes it from a `Listener`. For the host `h` and the stream `s`:

| Subject | Carries |
| --- | --- |
| `tunnel.h.open` | `s`, 22 characters, then the stream's first bytes, or `/` and the name the device asked for. The host answers `ok` |
| `tunnel.h.s.up` | To the host |
| `tunnel.h.s.down` | To the gateway |

The control channel has the same three under `control.`. A message carries at most 32 KiB, and an empty one ends its direction. Ends that both offer `Indre-Flow: 1` when the stream opens number their messages with `Indre-Seq`, return credit with `Indre-Ack` and never have more than 16 messages unread each way. Sequence zero resets a stream. An end without the headers still works, unnumbered.

**Promises.** The bytes come out as they went in, or the stream ends with an error. A lost message, a reconnect or a reader that falls too far behind ends it, because NATS can't send again what was missed. Deadlines, cancellation and `Close` wake whoever waits. An opening that is abandoned is ended at the host too. An opening to a host that isn't there fails at once with no responders.

## Names and routes

| Name | Where TLS ends | What the gateway sees |
| --- | --- | --- |
| A fixed route | At the host | Ciphertext |
| Sealed, `<random>.<host>.<zone>` | At the host, under its own root | Ciphertext |
| Edge, `<random><host>.<zone>` or a fixed one | At the gateway | Everything |
| Pinned, `<hash of the host's key><host>.<zone>`, on the control channel | At the gateway, then a second TLS 1.3 to the host | Everything, and only the host whose key made the name can answer |
| The pairing page | At the gateway | The request. What the page is given stays in the address's fragment, which a browser doesn't send |

A name is random and says nothing of what it reaches. The gateway finds the host from the name alone and keeps no table of them. The first matching row wins, so no other setting can make the gateway end a sealed name's TLS.

**Promises.** The gateway decides nothing about who may use a host, and stores and logs nothing about a connection. It waits 10 seconds for a name and for the host, and ends a stream after 12 hours. Where it ends TLS it speaks HTTP/1.1 alone, so a browser can't send one host's requests on another's connection. `ConnectHub` takes one address without credentials and needs TLS, except to this computer.

## Pairing

`pair.html` and `pair.js` show the fingerprint of the host's root and offer it for installation. They offer only a root that a critical name constraint limits to the names of the host the link goes to, with every IP address excluded. Any other would be trusted for every site.

## Boundaries

**Relies on** the NATS hub to let each host hear only its own subjects and each gateway only open streams. A peer with wider permissions could interfere with other streams. Sealed and pinned streams have their own TLS for that reason.

**Doesn't** authenticate a device, know what a stream is for, or read what it carries.

TLS 1.2 is the oldest version the gateway and the hub's connection accept, and the second TLS on the control channel takes 1.3 alone.

**Proved by** `tunnel_test.go` (TLS and HTTP through a stream, refusals, deadlines, reconnects, a lost message, an abandoned opening), `flow_test.go` (credit, a slow reader, an end without the headers), `routes_test.go`, `names_test.go` and `sealed_test.go` (which name goes where, and which row wins), `control_test.go` (a host with another key is refused), and `pair_test.go` with `pair.test.mjs` (which roots the page offers).

Next: [local](../local/README.md) runs the same streams without a hub.
