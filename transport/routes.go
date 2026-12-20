package transport

import (
	"errors"
	"fmt"
	"strings"
)

// A row couples its TLS handling to the only channel it may use.
type routeKind string

const (
	passTunnel routeKind = "pass " + dataChannel   // the host ends TLS
	endTunnel  routeKind = "end " + dataChannel    // the gateway ends TLS
	endLocal   routeKind = "end local"             // the gateway answers itself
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

// check refuses a fixed name that no caller's could match, or that leads
// nowhere. A name whose TLS passes is never read further, so any will do.
func (conf GatewayConf) check() error {
	if conf.Control {
		return nil
	}
	for name, host := range conf.Routes {
		if name == "" || name != strings.ToLower(name) || !hostToken(host) {
			return fmt.Errorf("no route from %q to %q", name, host)
		}
	}
	for name, host := range conf.Edge {
		if !ValidName(name) || !hostToken(host) {
			return fmt.Errorf("no route from %q to %q", name, host)
		}
	}
	for name, h := range conf.Local {
		if !ValidName(name) || h == nil {
			return fmt.Errorf("no answer for %q", name)
		}
	}
	if len(conf.Edge)+len(conf.Local) > 0 && conf.Cert == nil {
		return errors.New("no certificate for the names whose TLS ends here")
	}
	return nil
}

// nameTable expands the flags once at startup. The first match wins, so
// neither a public name nor a local one can terminate a sealed name's TLS.
func (conf GatewayConf) nameTable() nameTable {
	zone := func(suffix string, parse func(string, string) (string, bool)) func(string) (string, bool) {
		return func(name string) (string, bool) { return parse(name, suffix) }
	}
	connector := zone(conf.ConnZone, HostOf)
	if conf.Control {
		return nameTable{{connector, pinControl}}
	}
	fixed := func(name string) (string, bool) {
		host := conf.Routes[name]
		return host, host != ""
	}
	local := func(name string) (string, bool) {
		return "", conf.Local[name] != nil
	}
	edge := func(name string) (string, bool) {
		host, ok := conf.Edge[name]
		return host, ok
	}
	return nameTable{
		{fixed, passTunnel},
		{zone(conf.Zone, SealedHostOf), passTunnel},
		{local, endLocal},
		{edge, endTunnel},
		{zone(conf.Zone, HostOf), endTunnel},
		{connector, endTunnel},
	}
}
