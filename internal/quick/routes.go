// SPDX-License-Identifier: ISC

package quick

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// Route is one route this run installs (spec §6 steps 9 and 10).
//
// Table is the routing table the route belongs in; HasTable is the Python
// None/int distinction, because table 0 is not a table id and §12 item 4's
// "auto" case is no -T flag at all.
type Route struct {
	Network   string
	Gateway   string
	Interface string
	Table     int
	HasTable  bool
	// Kind is "net" for a tunnel route and "host" for the §6 step 10 rule.
	Kind   string
	Family int
}

// Route kinds.
const (
	RouteNet  = "net"
	RouteHost = "host"
)

// TunnelRoutes is tunnel_routes(): the route set of §6 step 9.
//
// AllowedIPs = 0.0.0.0/0 becomes 0.0.0.0/1 + 128.0.0.0/1 and ::/0 becomes ::/1
// + 8000::/1, so a default-allowed tunnel never replaces the system default
// route; every other entry becomes itself, with host bits cleared. Table = off
// suppresses the whole set; Table = <id> records the id on every route.
func TunnelRoutes(cfg *awgconf.Config) []Route {
	if cfg.Table.Kind == awgconf.TableOff {
		return nil
	}
	table, hasTable := 0, false
	if cfg.Table.Kind == awgconf.TableID {
		table, hasTable = cfg.Table.ID, true
	}
	routes := make([]Route, 0, len(cfg.Peers))
	seen := make(map[string]bool)
	for _, peer := range cfg.Peers {
		for _, value := range peer.AllowedIPs {
			prefix, err := netip.ParsePrefix(value)
			if err != nil {
				// Validation refuses anything unparseable before a plan
				// exists; a config that reached here is a caller bug, and
				// skipping the entry keeps the planner total.
				continue
			}
			entries := []string{prefix.Masked().String()}
			switch {
			case prefix.Addr().Is4() && prefix.Bits() == 0:
				entries = []string{"0.0.0.0/1", "128.0.0.0/1"}
			case prefix.Addr().Is6() && prefix.Bits() == 0:
				entries = []string{"::/1", "8000::/1"}
			}
			for _, entry := range entries {
				key := entry + "|" + fmt.Sprintf("%d|%t", table, hasTable)
				if seen[key] {
					continue
				}
				seen[key] = true
				routes = append(routes, Route{
					Network:  entry,
					Table:    table,
					HasTable: hasTable,
					Kind:     RouteNet,
					Family:   familyOf(entry),
				})
			}
		}
	}
	return routes
}

// EndpointDirectRoutes is endpoint_direct_routes(): the §6 step 10 host route,
// if endpointIP falls inside any AllowedIPs entry across the peers' routes.
//
// Spec §6 step 10 asks whether the endpoint is inside any AllowedIPs entry,
// not only the entry of the peer that owns it: the union of all peers' routes
// is what step 9 sends through the tunnel, so an endpoint matched by another
// peer's AllowedIPs would loop just the same. Returns zero or one Route.
func EndpointDirectRoutes(peers []ResolvedPeer, endpointIP, gateway, iface string) []Route {
	address, err := netip.ParseAddr(endpointIP)
	if err != nil {
		return nil
	}
	for _, resolved := range peers {
		if resolved.Peer == nil {
			continue
		}
		for _, value := range resolved.Peer.AllowedIPs {
			prefix, err := netip.ParsePrefix(value)
			if err != nil {
				continue
			}
			if !prefix.Contains(address) {
				continue
			}
			bits := 32
			if address.Is6() {
				bits = 128
			}
			network := fmt.Sprintf("%s/%d", address, bits)
			return []Route{{
				Network:   network,
				Gateway:   gateway,
				Interface: iface,
				Kind:      RouteHost,
				Family:    familyOf(network),
			}}
		}
	}
	return nil
}

func familyOf(network string) int {
	prefix, err := netip.ParsePrefix(network)
	if err != nil {
		if strings.Contains(network, ":") {
			return 6
		}
		return 4
	}
	if prefix.Addr().Is6() {
		return 6
	}
	return 4
}

// routeStep is _route_step(): one `route add` argv, with the delete form of
// the same command as its undo.
func routeStep(route Route, iface string) *Step {
	argv := []string{RoutePath}
	if route.HasTable {
		argv = append(argv, "-T", fmt.Sprintf("%d", route.Table))
	}
	argv = append(argv, "add")
	if route.Family == 6 {
		// The manual's own example puts the family modifier after the command
		// (`route add -inet6 ... -link -iface vio0`), not before it.
		argv = append(argv, "-inet6")
	}
	var description string
	var payload map[string]any
	if route.Kind == RouteHost {
		gateway := route.Gateway
		if gateway == "" {
			gateway = GatewayPlaceholder
		}
		address := strings.SplitN(route.Network, "/", 2)[0]
		argv = append(argv, "-host", address, gateway)
		description = fmt.Sprintf("host route for endpoint %s via its gateway", address)
		payload = map[string]any{PayloadGatewayFor: address}
	} else {
		// OpenBSD route(8): -iface marks the destination as directly reachable
		// and does NOT accept an interface name as a gateway; the interface is
		// honoured only with -link, as the manual's own example shows.
		//
		// An exact-host IPv4 prefix (192.0.2.2/32) must use -host: on
		// OpenBSD 8.0, getaddr() for AF_INET returns bits == 32 without
		// setting RTA_NETMASK, and `-net <v4>/32` then dies with
		// "netmask missing" (issue #3). `add -host <addr> -link -iface`
		// was measured rc=0; IPv6 /128 stays `-net` because the AF_INET6
		// path sets RTA_NETMASK and route(8) accepts it.
		modifier, destination := "-net", route.Network
		if prefix, err := netip.ParsePrefix(route.Network); err == nil &&
			prefix.Addr().Is4() && prefix.Bits() == prefix.Addr().BitLen() {
			modifier, destination = "-host", prefix.Addr().String()
		}
		argv = append(argv, modifier, destination, "-link", "-iface", iface)
		description = fmt.Sprintf("route %s through %s", route.Network, iface)
	}
	return &Step{
		Description: description,
		Argv:        argv,
		Payload:     payload,
		Undo:        &Undo{Action: UndoExec, Argv: reverseArgv(argv)},
	}
}

// reverseArgv is _reverse_argv(): the same route command as a delete.
func reverseArgv(argv []string) []string {
	result := make([]string, len(argv))
	copy(result, argv)
	for index, token := range result {
		if token == "add" {
			result[index] = "delete"
			break
		}
	}
	return result
}

// TunnelMTU is §6 step 5's derivation: underlay MTU minus the 80 bytes of
// outer headers, never below the 1280 floor. A flat 1420 tunnel over a
// 1280-byte link breaks every large packet (B4 item 1).
func TunnelMTU(underlay int) int {
	mtu := underlay - UnderlayOverhead
	if mtu < MTUFloor {
		return MTUFloor
	}
	return mtu
}

// FallbackMTU is the value used when the underlay cannot be read at all: the
// 1500-byte assumption minus the overhead. The caller must say so on stderr;
// on a 1280-byte link this is the wrong number, so it is never silent.
func FallbackMTU() int { return TunnelMTU(UnderlayMTUFallback) }
