package reach

import (
	"net"
	"net/netip"
	"testing"
)

// The networks this computer is on are no part of the internet, whatever
// their addresses.
func TestWithin(t *testing.T) {
	networks := []net.Addr{
		&net.IPNet{IP: net.ParseIP("2606:4700:1:2::10"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("1.2.3.4"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("9.9.9.9"), Mask: net.CIDRMask(0, 32)}, // a tunnel for everything
	}
	for address, want := range map[string]bool{
		"2606:4700:1:2::10": true, "2606:4700:1:2::99": true, "2606:4700:1:3::10": false, "2606:4700:1:2::10%en0": true,
		"1.2.3.4": true, "1.2.3.99": true, "::ffff:1.2.3.99": true, "64:ff9b::1.2.3.99": true, "1.2.4.1": false,
		"9.9.9.9": true, "9.9.9.10": false,
	} {
		if got := within(networks, netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}
