package transport

import (
	"crypto/tls"
	"errors"
	"net/netip"
	"net/url"
	"strings"

	"github.com/nats-io/nats.go"
)

// CheckHub accepts only a server address, never credentials. Local test
// servers and a hub on this computer may use a loopback socket without TLS.
func CheckHub(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || strings.ContainsAny(address, ",?#") {
		return errors.New("give one hub address without credentials, path or query")
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	if strings.HasPrefix(address, "tls://") || (strings.HasPrefix(address, "nats://") && ip.IsLoopback()) {
		return nil
	}
	return errors.New("the hub needs a tls:// address")
}

// ConnectHub has one transport policy for hosts, the gateway and enrollment:
// TLS 1.2 or newer and a verified certificate, whatever TLS settings opts
// bring, except to this computer. A subscription the hub refuses ends what
// waits for it instead of staying silent. A hub that refuses the sign-in is
// tried again as one that is away is, since the fault may be the hub's.
func ConnectHub(address string, opts ...nats.Option) (*nats.Conn, error) {
	if err := CheckHub(address); err != nil {
		return nil, err
	}
	// The client's default handler logs subject names, including stream IDs, and its default queue takes half a
	// megabyte for each subscription, so for each stream. This one holds a window many times over, and all opens.
	all := []nats.Option{nats.ErrorHandler(func(*nats.Conn, *nats.Subscription, error) {}), nats.PermissionErrOnSubscribe(true),
		nats.SyncQueueLen(2 * opens), nats.IgnoreAuthErrorAbort()}
	all = append(all, opts...)
	if strings.HasPrefix(address, "tls://") {
		all = append(all, hubTLS)
	} else {
		all = append(all, nats.IgnoreDiscoveredServers())
	}
	return nats.Connect(address, all...)
}

// hubTLS is the floor under the caller's own TLS settings, so it comes last.
func hubTLS(o *nats.Options) error {
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if o.TLSConfig != nil {
		tc = o.TLSConfig.Clone()
		tc.MinVersion = max(tc.MinVersion, tls.VersionTLS12)
	}
	if tc.InsecureSkipVerify {
		return errors.New("the hub's certificate must be verified")
	}
	o.Secure, o.TLSConfig = true, tc
	return nil
}
