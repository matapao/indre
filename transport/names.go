package transport

// Names under a gateway's zone: each is random, and says nothing of what it
// reaches. A host makes one for each thing it serves there (NewName): 26
// random letters and digits (the first 26 of crypto/rand's Text), then the host's
// own name at the hub, which is random too, as one label under the zone. The
// gateway reads the host from the name alone (HostOf): it keeps no table, and
// nothing is added anywhere when a name is made.

import (
	"crypto/rand"
	"strings"
)

// The wire format fixes this length even if rand.Text grows.
const randLen = 26

const (
	randLetters = "abcdefghijklmnopqrstuvwxyz234567" // rand.Text's, lower-case
	nameLetters = "abcdefghijklmnopqrstuvwxyz0123456789"
)

// NewName is a new random name for host under zone: at most 26 + 32 in its
// label, within DNS's 63.
func NewName(host, zone string) string {
	return strings.ToLower(rand.Text()[:randLen] + host + "." + zone)
}

// HostOf is the host a name under zone routes to: false for any other name.
func HostOf(name, zone string) (string, bool) {
	label, ok := strings.CutSuffix(strings.ToLower(name), "."+strings.ToLower(zone))
	if !ok || zone == "" || len(label) <= randLen || strings.Trim(label[:randLen], randLetters) != "" {
		return "", false
	}
	host := label[randLen:]
	return host, ValidHost(host)
}

// ValidName is a name a caller may ask for: labels of 1 to 63 lower-case
// letters, digits and hyphens with dots between them, at most 253, as DNS has
// them.
func ValidName(n string) bool {
	if len(n) > 253 {
		return false
	}
	for label := range strings.SplitSeq(n, ".") {
		if label == "" || len(label) > 63 || strings.Trim(label, nameLetters+"-") != "" {
			return false
		}
	}
	return true
}

// NewSealedName is a new random name for host under zone whose TLS passes the
// gateway unread, to end at the host with a certificate of its own root:
// 26 random letters and digits, then the host's name, each a label of its own,
// so that the host's root can be limited to <host>.<zone> and nothing else.
func NewSealedName(host, zone string) string {
	return strings.ToLower(rand.Text()[:randLen] + "." + host + "." + zone)
}

// SealedHostOf is the host a sealed name under zone routes to: false for any
// other name (an old one-label name among them).
func SealedHostOf(name, zone string) (string, bool) {
	rest, ok := strings.CutSuffix(strings.ToLower(name), "."+strings.ToLower(zone))
	if !ok || zone == "" {
		return "", false
	}
	r, host, ok := strings.Cut(rest, ".")
	if !ok || len(r) != randLen || strings.Trim(r, randLetters) != "" {
		return "", false
	}
	return host, ValidHost(host)
}
