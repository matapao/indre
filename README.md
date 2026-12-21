# indre

indre is the mechanism that ytre, the shell for web apps in the browser, is built on: a Go library of names, the connections that carry them and the bounds they keep. The host above it authenticates each installation and decides which resources it may use. indre carries those decisions out.

[principles](principles/README.md) explains the idea, then gives the rules shared with ytre, the boundary between the two and indre's own rules. Each folder describes its part, so read from here down as far as you need.

| Part | What it does |
| --- | --- |
| [port](port/README.md) | The frame that moves inside a process, and the bounded queue it waits in |
| [wire](wire/README.md) | Many flow-controlled streams on one socket |
| [event](event/README.md) | One CloudEvent in JSON, read strictly, its data passed through as bytes |
| [group](group/README.md) | Who gets a message, and the sender's authenticated identity |
| [mount](mount/README.md) | Names for each installation, with limits and approved imports |
| [transport](transport/README.md) | Streams over NATS, gateway routes and the pinned control channel |
| [x/local](x/local/README.md) | A NATS server inside the process, for private Wi-Fi and a link to a hub |
| [x/pipe](x/pipe/README.md) | Two ports joined inside a process, with a rule for when one is full |
| [x/reach](x/reach/README.md) | A program's own HTTP connections, out and in, with the same guards on each |

The packages under `x/` are incubating: they can change or go with any commit. The others carry ytre, which pins the commit it builds with, so their Go API can change with a commit too. What travels between machines is published and stays compatible: `indre.wires.v1`, the stream subjects and headers, and the gateway's names.

Nothing here opens a socket until the host asks for it. TLS 1.2 is the oldest version any connection accepts. indre never imports ytre. `docs_test.go` reads every package's code and the module's dependencies for these three, and [faults_test.go](transport/faults_test.go) tries the hub's TLS floor. Everything builds without cgo, for amd64 and arm64, on Linux, macOS and Windows, as the checks in CI do for all six.

## Checks

Use the Go version in `go.mod` and golangci-lint v2.

```sh
gofmt -l .                         # expect no output
go vet ./... && GOOS=windows go vet ./...
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...
golangci-lint run
go test -race -shuffle=on -count=1 ./...
go mod tidy -diff
```
