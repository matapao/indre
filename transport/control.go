package transport

// A pinned stream carries public OAuth and MCP, and can also carry an
// independently encrypted channel. One host subscription receives
// stream opens. Legacy profiles also subscribe to the tunnel family.
//
// The gateway ends public TLS and establishes TLS 1.3 to the host. The
// hostname commits to the host's public key. Optionally, the host can also
// require a gateway certificate pinned independently of the hub.

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"errors"
	"net"
	"strings"

	"github.com/nats-io/nats.go"
)

const (
	dataChannel    = "tunnel"
	controlChannel = "control"
)

// PinnedName is the connector's name for host under zone, made from the key
// (its SubjectPublicKeyInfo, DER) the host's TLS on the control channel
// answers with: the first 26 letters of the base32 of its SHA-256 (130 bits),
// then the host, one label under zone. It reads as a random name (NewName)
// does, and says no more of what it reaches.
func PinnedName(spki []byte, host, zone string) string {
	return pinOf(spki) + host + "." + zone
}

func pinOf(spki []byte) string {
	sum := sha256.Sum256(spki)
	return strings.ToLower(base32.StdEncoding.EncodeToString(sum[:]))[:randLen]
}

// pinMatches says whether cert's key is the one name was made from.
func pinMatches(name string, cert *x509.Certificate) bool {
	return cert != nil && len(name) > randLen &&
		subtle.ConstantTimeCompare([]byte(strings.ToLower(name[:randLen])), []byte(pinOf(cert.RawSubjectPublicKeyInfo))) == 1
}

// DialControl opens a stream on the control channel to host, for name (a
// connector's, under the gateway's connector zone) whose public TLS the
// gateway ended, and starts TLS 1.3 over it, pinned to name: it returns once
// the host has shown it holds the key name was made from, and takes the
// protocol the caller and the gateway speak, which passes it unread.
func DialControl(ctx context.Context, nc *nats.Conn, host, name string) (net.Conn, error) {
	return dialControl(ctx, nc, host, name, nil)
}

func dialControl(ctx context.Context, nc *nats.Conn, host, name string, client *tls.Certificate) (net.Conn, error) {
	if !ValidName(name) {
		return nil, errors.New("not a name")
	}
	t, err := dialOn(ctx, nc, controlChannel, host, []byte("/"+name))
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		ServerName: name, MinVersion: tls.VersionTLS13, NextProtos: edgeProtos,
		// The host's certificate is checked by its key alone, against the name,
		// below: no CA has a say, its dates neither (the name is the pin).
		InsecureSkipVerify: true, //nolint:gosec // verified in VerifyConnection, by the pin
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || !pinMatches(name, cs.PeerCertificates[0]) {
				return errors.New("the host's key isn't the one its name was made from")
			}
			if cs.NegotiatedProtocol != edgeProtos[0] {
				return errors.New("the host didn't take " + edgeProtos[0])
			}
			return nil
		},
	}
	if client != nil {
		cfg.Certificates = []tls.Certificate{*client}
	}
	c := tls.Client(t, cfg)
	if err := c.HandshakeContext(ctx); err != nil {
		_ = t.Close()
		return nil, err
	}
	return c, nil
}

// ListenControl takes the control streams gateways open to host, as Listen
// does: each comes with its name (NameOf), and its TLS to end here, with the
// key the name was made from.
func ListenControl(nc *nats.Conn, host string, most int) (*Listener, error) {
	return listenOn(nc, controlChannel, host, most)
}

// ControlSubjects are what a host must be allowed at the hub to take control
// streams: to subscribe to the first two, to publish to the third.
func ControlSubjects(host string) (open, up, down string) { return subjects(controlChannel, host) }

// DataSubjects are the same for the streams of random names (Listen).
func DataSubjects(host string) (open, up, down string) { return subjects(dataChannel, host) }

func subjects(channel, host string) (open, up, down string) {
	p := channel + "." + host + "."
	return p + "open", p + "*.up", p + "*.down"
}
