package transport

import "strings"

// A row couples its TLS handling to the only channel it may use.
type routeKind string

const (
	passTunnel routeKind = "pass " + dataChannel   // the host ends TLS
	endTunnel  routeKind = "end " + dataChannel    // the gateway ends TLS
	endLocal   routeKind = "end local"             // the gateway serves the trust page
	pinControl routeKind = "pin " + controlChannel // fresh TLS pinned to the name
)

type nameTable []struct {
	match func(name string) (host string, ok bool)
	kind  routeKind
}

type route struct {
	kind       routeKind
	host, name string
}

func (table nameTable) lookup(sni string) route {
	name := strings.ToLower(sni)
	for _, row := range table {
		if host, ok := row.match(name); ok {
			return route{row.kind, host, name}
		}
	}
	return route{}
}

// nameTable expands the flags once at startup. The first match wins, so
// neither a public name nor the trust page can terminate a sealed name's TLS.
func (conf GatewayConf) nameTable() nameTable {
	zone := func(suffix string, parse func(string, string) (string, bool)) func(string) (string, bool) {
		return func(name string) (string, bool) {
			host, ok := parse(name, suffix)
			return host, ok && ValidName(name)
		}
	}
	connector := zone(conf.ConnZone, HostOf)
	if conf.Control {
		return nameTable{{connector, pinControl}}
	}
	fixed := func(name string) (string, bool) {
		host := conf.Routes[name]
		return host, host != ""
	}
	pair := func(name string) (string, bool) {
		return "", name != "" && name == conf.Pair
	}
	edge := func(name string) (string, bool) {
		host, ok := conf.Edge[name]
		return host, ok && ValidName(name)
	}
	return nameTable{
		{fixed, passTunnel},
		{zone(conf.Zone, SealedHostOf), passTunnel},
		{pair, endLocal},
		{edge, endTunnel},
		{zone(conf.Zone, HostOf), endTunnel},
		{connector, endTunnel},
	}
}
