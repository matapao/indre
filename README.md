# Indre

Indre is the mechanism that [ytre](https://github.com/matapao/ytre), the shell for web apps in the browser, is built on: a Go library of names, the connections that carry them and the bounds they keep. The host above it authenticates each installation and decides which resources it may use. Indre carries those decisions out.

[principles](principles/README.md) describes the idea, the rules shared with ytre, the boundary between the two and Indre's own principles. Each folder describes its part, so read from here down as far as you need.

| Part | What it does |
| --- | --- |
| [port](port/README.md) | Bounded queues and ordered delivery inside a process |
| [wire](wire/README.md) | Many flow-controlled streams on one socket |
| [group](group/README.md) | Who gets a message, and the sender's authenticated identity |
| [mount](mount/README.md) | Names for each installation, with limits and approved imports |
| [transport](transport/README.md) | Streams over NATS, gateway routes, the pinned control channel and the pairing page |
| [local](local/README.md) | A NATS server inside the process, for private Wi-Fi and a link to a hub |

Every package is incubating: its Go API can change with any commit until the module has a version. What travels between machines is published and stays compatible: `indre.wires.v1`, the stream subjects and headers, the gateway's names and the pairing link.

Nothing here opens a socket until the host asks for it. Indre never imports ytre. Everything builds without cgo, for amd64 and arm64.

## Checks

Use the Go version in `go.mod`, Node.js 26 and golangci-lint v2. No npm packages are required.

```sh
gofmt -l .                         # expect no output
go vet ./... && GOOS=windows go vet ./...
golangci-lint run
go test -race -shuffle=on -count=1 ./...
go mod tidy -diff
node --test transport/pair.test.mjs
```
