# reach

Opens a program's own HTTP connections, out and in, so the guards on them are written once. Incubating.

**Out.** `Where` says which addresses a connection may go to: `Public` is the internet alone, without the networks this computer is on, `Loopback` this computer alone, `Anywhere` both and the networks in between. It is checked on the address the connection is made to, after the name is looked up, so a name can't point somewhere else in the meantime. `Transport` adds TLS 1.2 as the oldest version, 10 seconds to connect and 10 for TLS, and bounds on headers and idle connections. `Client` adds one deadline for the whole answer, or with none leaves it to each request's context, as a stream that stays open needs. It returns a redirect as the answer.

**In.** `Listen` accepts connections from the addresses its caller allows, or from any when it gives no rule, up to a number its caller must give. Another is closed and answered nothing. Each accepted connection holds one of those slots until it closes. `Server` bounds the time a request's head may take, its size, and how long a connection may be idle.

**Promises**

- A connection never reaches an address outside its `Where`, whatever the name, the redirect or the proxy says. Only `Anywhere`, which promises nothing about addresses, uses the proxy the environment names.
- An IPv4 address mapped into IPv6 is judged as that IPv4 address. `Public` judges one carried in 64:ff9b::/96 the same way, and refuses 6to4 and Teredo addresses, whatever they carry.
- No listener is without a bound, and no connection without a time to connect and to agree on TLS. How long an answer may take is the client's deadline, or the request's context when it has none. How much of an answer to read is the caller's, and how long a request's body and its answer may take is the handler's.

**Relies on** its caller to choose where, how long and how many, and to close what it opened.

**Doesn't** know what a request is for, decide whether it may be sent, or keep a record of it.

**Proved by** `reach_test.go` and `within_test.go`: each range of addresses, the computer's own networks, a name that leads to this computer, an old TLS version, the proxy, the bounds and a full listener. No test waits for a connection that nobody answers, or has an address of the internet's on a network of this computer, which only `Dial` asks about.

Next: back to the [parts](../../README.md).
