# transport

Carries connections over NATS subjects, so a host that only dials out can be reached from outside. A stream is a `net.Conn` at both ends. This package has the streams, the names a gateway routes by, the gateway itself and the pinned control channel.

## Streams

A gateway opens a stream to a host, and the host accepts it from a `Listener`. For the host `h` and the stream `s`:

| Subject | Carries |
| --- | --- |
| `tunnel.h.open` | `s`, 22 characters, then the stream's first bytes, or `/` and the name the caller asked for. The host answers `ok` |
| `tunnel.h.s.up` | To the host |
| `tunnel.h.s.down` | To the gateway |

The control channel has the same three under `control.`. A message carries at most 32 KiB, and an empty one ends its direction. Ends that both offer `Indre-Flow: 1` when the stream opens number their messages with `Indre-Seq`, return credit with `Indre-Ack` and never have more than 16 messages unread each way. Once one of them ends its direction, the other can't write either. Sequence zero resets a stream. Every other message has the subject its sender receives on as its reply subject. Nobody replies, but when the peer is gone the hub says there that nobody received the message. An end without the headers still works, unnumbered, with at most 4 MiB waiting to be read. That way ends with the last peer older than the headers.

**Promises.** The bytes come out as they went in, or the stream ends with an error. A lost message, a reconnect or a reader that falls too far behind ends it, because NATS can't send again what was missed. So does a peer that is gone, at the next message sent to it. Deadlines, cancellation and `Close` wake whoever waits. An opening that is abandoned is ended at the host too, unless the host was stalled and takes it later: that one ends at the host's first message, or at its own idle limit. An opening says how it failed: `ErrNoHost` at once when the host isn't at the hub, `ErrRefused` when the host says no, or the deadline. An opening made before the hub is reached waits for it until then. A `Listener` waits while its hub is unreachable. On a client from `ConnectHub`, a subscription the hub refuses ends `Listen`, or `Accept` if that comes later. `Accept` also ends when the client is closed for good. A client whose sign-in the hub refuses twice in a row closes itself so, and its `LastError` has the reason. A `Listener` holds as many streams as its caller says, each until it is closed, and at most 128 of them wait for `Accept`. One more is refused. Those that ended while they waited make room for it. A host that has stalled has 1,024 openings kept for it. One more is lost, and its gateway waits until its own deadline.

An end that only waits for the other, for its bytes or for credit, can't tell a slow peer from one that is gone. A gateway's end lasts 12 hours at most. A host's end has no lifetime of its own, so whoever serves the connection sets its idle limits.

## Names and routes

| Name | Where TLS ends | What the gateway sees |
| --- | --- | --- |
| A fixed route | At the host | Ciphertext |
| Sealed, `<random>.<host>.<zone>` | At the host, under its own root | Ciphertext |
| Local | At the gateway | Everything. A handler the caller gives answers, and may take the connection over. No host is asked |
| Edge, `<random><host>.<zone>` or a fixed one | At the gateway | Everything |
| Pinned, `<hash of the host's key><host>.<zone>`, on the control channel | At the gateway, then a second TLS 1.3 to the host | Everything, and only the host whose key made the name can answer |

Fixed and local names are set as the gateway starts. Any other name says nothing of what it reaches, and the gateway finds the host from the name alone, with no table. A gateway on the control channel follows the last row alone. On any other, the first matching row wins, so no other setting can make the gateway end a sealed name's TLS.

**Promises.** The gateway decides nothing about who may use a host, and stores and logs nothing about a connection. It waits 10 seconds for a name, then 10 for everything until the stream is open, and ends a stream after 12 hours. A caller that ends its side first gets what the host still sends for 5 seconds more. On the control channel the host hears that end, so a connection the caller has left ends at once. It holds 16,384 connections unless `Most` says otherwise, and closes one more at once. When it stops, it returns after the last stream has ended. On the control channel, a host that can't be reached is answered with a status: 503 when it isn't at the hub, 504 when it doesn't answer in time, 502 when it refuses the stream or isn't the one the name was made from. A host that refuses the gateway's certificate closes the connection, because in TLS 1.3 the gateway hears of it only after its own end is open. Everywhere else the connection closes, as it would from a host that is disconnected. An answer that was cut short ends with the caller's connection reset, so it can't pass for the whole. A fixed name that could never be followed is refused as the gateway starts. Where it ends TLS it speaks HTTP/1.1 alone, so a browser can't send one host's requests on another's connection. `ConnectHub` takes one address without credentials. Except to this computer, it needs TLS 1.2 and a verified certificate whatever TLS settings the caller brings. `CertFiles` serves a renewed certificate within a minute, and the one before until the renewal is whole.

## Boundaries

**Relies on** the NATS hub to let each host subscribe to only its own subjects and each gateway only open streams, and to answer a message that nobody received. A peer with wider permissions could interfere with other streams. Sealed and pinned streams have their own TLS for that reason.

**Doesn't** authenticate a caller, know what a stream is for, or read what it carries.

The second TLS on the control channel takes version 1.3 alone.

**Proved by** `tunnel_test.go` (TLS and HTTP through a stream, refusals, deadlines, reconnects, a lost message, an abandoned opening), `flow_test.go` (credit, a slow reader, what a peer may not send, an end without the headers), `routes_test.go`, `names_test.go` and `sealed_test.go` (which name goes where, and which row wins), `control_test.go` (a host with another key or an older TLS is refused) and `faults_test.go` (what each end is told when the other or the hub is gone, a hub that refuses, the times and bounds, the hub's TLS floor, a renewed certificate). No test stalls a host until it has more openings than are kept for it.

Next: [x/pipe](../x/pipe/README.md) joins two ports inside a process.
