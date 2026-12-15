package indre

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"strings"

	"github.com/matapao/indre/tunnel"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// HubConfig connects a gateway or an enrollment service to a NATS hub.
// Give each service its own credentials and the permissions it needs.
type HubConfig struct {
	URL             string // tls:// address, or nats:// on loopback
	CredentialsFile string // the service's NATS credentials file
	CAFile          string // optional PEM file to trust exclusively for the hub's TLS
}

func (h HubConfig) connect(name string, opts ...nats.Option) (*nats.Conn, error) {
	if h.CredentialsFile == "" {
		return nil, errors.New("a NATS credentials file is required")
	}
	opts = append(opts, nats.UserCredentials(h.CredentialsFile), nats.Name(name),
		nats.MaxReconnects(-1), nats.RetryOnFailedConnect(true))
	if h.CAFile != "" {
		opts = append(opts, nats.RootCAs(h.CAFile))
	}
	return tunnel.ConnectHub(h.URL, opts...)
}

// GatewayOptions describes the public listener and the names it serves.
// TLS for a fixed name ends at its host. For random names under Zone,
// the gateway handles TLS and reloads the certificate as it is renewed.
type GatewayOptions struct {
	Listen   string            // TCP address, for example ":443"
	Routes   map[string]string // lower-case fixed name to host ID
	Zone     string            // optional domain for random names
	CertFile string            // PEM certificate for *.Zone
	KeyFile  string            // PEM private key for the certificate
	OnListen func()            // optional notification once the listener opens
}

// Validate checks the combination of routes, zone and certificate options
// without opening files or connecting to the hub.
func (o GatewayOptions) Validate() error {
	if len(o.Routes) == 0 && o.Zone == "" {
		return errors.New("the gateway needs a fixed route or a zone")
	}
	if (o.Zone == "") != (o.CertFile == "") || (o.Zone == "") != (o.KeyFile == "") {
		return errors.New("give the zone, certificate and key together")
	}
	return nil
}

// RunGateway listens for devices and routes their connections through the
// hub until ctx ends or the listener fails. The gateway reconnects to the
// hub if it becomes unavailable.
func (h HubConfig) RunGateway(ctx context.Context, o GatewayOptions) error {
	if err := o.Validate(); err != nil {
		return err
	}
	conf := tunnel.GatewayConf{Routes: maps.Clone(o.Routes), Zone: strings.ToLower(o.Zone)}
	if conf.Zone != "" {
		conf.Cert = tunnel.CertFiles(o.CertFile, o.KeyFile)
		if _, err := conf.Cert(nil); err != nil {
			return fmt.Errorf("the zone's certificate: %w", err)
		}
	}
	nc, err := h.connect("gateway", nats.CustomInboxPrefix("_INBOX.gateway"))
	if err != nil {
		return err
	}
	defer nc.Close()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", o.Listen)
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	if o.OnListen != nil {
		o.OnListen()
	}
	return tunnel.Gateway(ctx, ln, nc, conf)
}

// RunEnrollmentService issues host credentials on the hub until ctx ends.
// signerFile holds the account's seed or a signing key's seed. In the latter
// case account must be the account's public key.
func (h HubConfig) RunEnrollmentService(ctx context.Context, signerFile, account string) error {
	seed, err := os.ReadFile(signerFile) //nolint:gosec // the service operator selects the signer file
	if err != nil {
		return err
	}
	signer, err := nkeys.FromSeed(seed)
	clear(seed)
	if err != nil {
		return fmt.Errorf("the signer: %w", err)
	}
	nc, err := h.connect("enroll")
	if err != nil {
		signer.Wipe()
		return err
	}
	defer nc.Close()
	return ServeEnroll(ctx, nc, signer, account)
}
