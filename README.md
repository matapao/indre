# Indre

Indre is the Go transport library used by [WebApps](https://github.com/matapao/webapps-shell). The host authenticates each installation and decides which resources it may use.

| Package | Responsibility |
| --- | --- |
| `port` | Bounded queues and ordered delivery inside a process |
| `wire` | Framing and flow control for multiple streams on one connection |
| `group` | Recipient selection and authenticated sender identity |
| `mount` | Installation-scoped names, quotas and explicitly approved imports |
| `capsule` | NATS streams, gateway routing, pairing and pinned control connections |
| `local` | An optional embedded NATS server for private, paired Wi-Fi and upstream leaf connections |

Start with the [wire format](spec/wires-v1.txt), [import rules](spec/imports-v1.txt) and [local broker setup](spec/leaf.txt). Starting a local broker with only a host ID opens no network listeners. Wi-Fi and leaf connections require separate, explicit configuration.

## Checks

Use the Go version in `go.mod`, Node.js 26 and golangci-lint v2. No npm packages are required.

```sh
gofmt -l .
go vet ./...
GOOS=windows go vet ./...
golangci-lint run
go test -race -shuffle=on -count=1 ./...
go mod tidy -diff
node --test capsule/pair.test.mjs
```
