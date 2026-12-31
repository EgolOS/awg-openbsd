// SPDX-License-Identifier: ISC

package setup

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Plan represents the deterministic plan for the first device
type Plan struct {
	Tunnel   netip.Prefix
	Server   netip.Addr
	Client   netip.Addr
	Port     int
	Endpoint netip.Addr
	Device   string
}

// PlanReasoning holds the reasoning fields the oracle prints
type PlanReasoning struct {
	EgressDevice   string
	EgressSource   string
	EndpointSource string
}

// SelectPlan chooses the first free candidate subnet and UDP port deterministically
func SelectPlan(routes []Route, ports map[int]bool, endpoint netip.Addr) (*Plan, error) {
	occupied := make([]netip.Prefix, 0, len(routes))
	for _, route := range routes {
		if route.Destination.Bits() != 0 {
			occupied = append(occupied, route.Destination)
		}
	}
	// The validated outer endpoint joins the same occupied set as one more /32
	occupied = append(occupied, netip.PrefixFrom(endpoint, 32))

	var tunnel netip.Prefix
	for _, candidate := range SubnetCandidates {
		overlaps := false
		for _, network := range occupied {
			if candidate.Overlaps(network) {
				overlaps = true
				break
			}
		}
		if !overlaps {
			tunnel = candidate
			break
		}
	}
	if tunnel == (netip.Prefix{}) {
		return nil, NewPlanError("no free tunnel subnet in the candidate space")
	}

	var port int
	for _, candidate := range PortCandidates {
		if !ports[candidate] {
			port = candidate
			break
		}
	}
	if port == 0 {
		return nil, NewPlanError("no free UDP port in the candidate space")
	}

	base := tunnel.Addr()
	server := base.Next()
	client := server.Next()

	return &Plan{
		Tunnel:   tunnel,
		Server:   server,
		Client:   client,
		Port:     port,
		Endpoint: endpoint,
	}, nil
}

// Route represents a parsed route entry
type Route struct {
	Destination netip.Prefix
	Gateway     string
	Flags       string
	Iface       string
}

// ParseIPv4Routes parses `route -n show -inet` output into Route records
func ParseIPv4Routes(text string) ([]Route, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewRouteParseError("empty route output")
	}

	var routes []Route
	seenTable := false
	seenHeader := false

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if line == "Routing tables" {
			continue
		}
		if line == "Internet:" {
			seenTable = true
			continue
		}
		if strings.HasPrefix(line, "Destination") {
			tokens := strings.Fields(line)
			if len(tokens) != len(RouteHeader) {
				return nil, NewRouteParseError(fmt.Sprintf("unexpected route header: %s", line))
			}
			for i, token := range tokens {
				if token != RouteHeader[i] {
					return nil, NewRouteParseError(fmt.Sprintf("unexpected route header: %s", line))
				}
			}
			seenHeader = true
			continue
		}

		tokens := strings.Fields(line)
		if len(tokens) != len(RouteHeader) {
			return nil, NewRouteParseError(fmt.Sprintf("route row does not have %d fields: %s", len(RouteHeader), PyRepr(line)))
		}

		var destination netip.Prefix
		if tokens[0] == "default" {
			destination = netip.PrefixFrom(netip.IPv4Unspecified(), 0)
		} else {
			dest, err := parseIPv4Network(tokens[0])
			if err != nil {
				return nil, NewRouteParseError(fmt.Sprintf("%v", err))
			}
			destination = dest
		}

		if err := validateRouteGateway(tokens[1]); err != nil {
			return nil, NewRouteParseError(fmt.Sprintf("%v", err))
		}

		if tokens[2] == "" {
			return nil, NewRouteParseError(fmt.Sprintf("unrecognised route flags: %s", line))
		}
		for _, ch := range tokens[2] {
			if !strings.ContainsRune(RouteFlagChars, ch) {
				return nil, NewRouteParseError(fmt.Sprintf("unrecognised route flags: %s", line))
			}
		}

		if !isDigits(tokens[3]) || !isDigits(tokens[4]) {
			return nil, NewRouteParseError(fmt.Sprintf("non-numeric route counters: %s", line))
		}
		if tokens[5] != "-" && !isDigits(tokens[5]) {
			return nil, NewRouteParseError(fmt.Sprintf("unrecognised route MTU: %s", line))
		}
		if !isDigits(tokens[6]) {
			return nil, NewRouteParseError(fmt.Sprintf("unrecognised route priority: %s", line))
		}
		if !IfnameRe.MatchString(tokens[7]) {
			return nil, NewRouteParseError(fmt.Sprintf("unrecognised route interface: %s", line))
		}

		routes = append(routes, Route{
			Destination: destination,
			Gateway:     tokens[1],
			Flags:       tokens[2],
			Iface:       tokens[7],
		})
	}

	if !seenTable {
		return nil, NewRouteParseError("route output has no Internet: table")
	}
	if !seenHeader {
		return nil, NewRouteParseError("route output has no column header")
	}

	return routes, nil
}

func parseIPv4Network(token string) (netip.Prefix, error) {
	if strings.Contains(token, ":") {
		return netip.Prefix{}, fmt.Errorf("IPv6 destination in an IPv4 table: %s", token)
	}

	var address string
	var prefix int
	if strings.Contains(token, "/") {
		parts := strings.SplitN(token, "/", 2)
		address = parts[0]
		prefixStr := parts[1]
		if !isDigits(prefixStr) {
			return netip.Prefix{}, fmt.Errorf("bad prefix length: %s", token)
		}
		p, err := strconv.Atoi(prefixStr)
		if err != nil || p > 32 {
			return netip.Prefix{}, fmt.Errorf("prefix length out of range: %s", token)
		}
		prefix = p
	} else {
		address = token
		prefix = 32
	}

	octets := strings.Split(address, ".")
	if len(octets) > 4 {
		return netip.Prefix{}, fmt.Errorf("bad IPv4 destination: %s", token)
	}
	for _, octet := range octets {
		if !isDigits(octet) {
			return netip.Prefix{}, fmt.Errorf("bad IPv4 destination: %s", token)
		}
	}
	// Pad to 4 octets
	for len(octets) < 4 {
		octets = append(octets, "0")
	}

	ip, err := netip.ParseAddr(strings.Join(octets, "."))
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("bad IPv4 destination: %s", token)
	}

	network := netip.PrefixFrom(ip, prefix)
	if !network.Addr().Is4() {
		return netip.Prefix{}, fmt.Errorf("destination is not a network: %s", token)
	}
	// strict=True equivalent: host bits must be zero
	if network.Addr() != network.Masked().Addr() {
		return netip.Prefix{}, fmt.Errorf("destination is not a network: %s", token)
	}

	return network, nil
}

func validateRouteGateway(token string) error {
	if MacRe.MatchString(token) || LinkGatewayRe.MatchString(token) {
		return nil
	}
	if _, err := netip.ParseAddr(token); err != nil {
		return fmt.Errorf("unrecognised route gateway: %s", token)
	}
	return nil
}

func isDigits(s string) bool {
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// ParseRoutingContext returns (domain, table) only for the single supported context
func ParseRoutingContext(idRText, netstatRText string) (int, int, error) {
	if strings.TrimSpace(idRText) == "" {
		return 0, 0, NewRouteParseError("no routing table reported for this process")
	}

	idLines := strings.Split(strings.TrimSpace(idRText), "\n")
	if len(idLines) != 1 || !isDigits(strings.TrimSpace(idLines[0])) {
		return 0, 0, NewRouteParseError("cannot read the process routing table from id -R")
	}
	table, _ := strconv.Atoi(strings.TrimSpace(idLines[0]))

	if strings.TrimSpace(netstatRText) == "" {
		return 0, 0, NewRouteParseError("netstat -R printed no routing domain")
	}

	type domainBlock struct {
		domain     int
		interfaces []string
		table      *int
	}

	var blocks []domainBlock
	var current *domainBlock

	for _, raw := range strings.Split(netstatRText, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}

		if m := DomainRe.FindStringSubmatch(line); m != nil {
			if current != nil {
				blocks = append(blocks, *current)
			}
			domain, _ := strconv.Atoi(m[1])
			current = &domainBlock{domain: domain}
			continue
		}

		if current == nil {
			return 0, 0, NewRouteParseError(fmt.Sprintf("unexpected netstat -R line: %s", line))
		}

		if m := DomainIfacesRe.FindStringSubmatch(line); m != nil {
			if current.interfaces != nil {
				return 0, 0, NewRouteParseError("duplicate Interfaces line in netstat -R")
			}
			names := strings.Fields(m[1])
			if len(names) == 0 {
				return 0, 0, NewRouteParseError("unrecognised interface list in netstat -R")
			}
			for _, name := range names {
				if !IfnameRe.MatchString(name) {
					return 0, 0, NewRouteParseError("unrecognised interface list in netstat -R")
				}
			}
			current.interfaces = names
			continue
		}

		if m := DomainTableRe.FindStringSubmatch(line); m != nil {
			if current.table != nil {
				return 0, 0, NewRouteParseError("duplicate Routing table line in netstat -R")
			}
			t, _ := strconv.Atoi(m[1])
			current.table = &t
			continue
		}

		return 0, 0, NewRouteParseError(fmt.Sprintf("unexpected netstat -R line: %s", line))
	}

	if current != nil {
		blocks = append(blocks, *current)
	}

	if len(blocks) != 1 {
		return 0, 0, NewRouteParseError(fmt.Sprintf("expected exactly one routing domain, found %d", len(blocks)))
	}

	block := blocks[0]
	if block.interfaces == nil || block.table == nil {
		return 0, 0, NewRouteParseError("incomplete routing-domain report from netstat -R")
	}

	if block.domain != SupportedDomain || *block.table != SupportedTable || table != SupportedTable {
		return 0, 0, NewRouteParseError(fmt.Sprintf("unsupported routing domain/table (id -R %d, Rdomain %d, table %d); only domain/table %d is supported", table, block.domain, *block.table, SupportedTable))
	}

	return block.domain, *block.table, nil
}

// DefaultRouteProblem returns why route is not a usable IPv4 default, or empty string
func DefaultRouteProblem(route Route) string {
	flags := make(map[rune]bool)
	for _, ch := range route.Flags {
		flags[ch] = true
	}

	if !flags['U'] {
		return "it is not up"
	}

	for _, ch := range route.Flags {
		if strings.ContainsRune(UnusableDefaultFlags, ch) {
			return fmt.Sprintf("its flags %q mark it reject, blackhole, link-layer or otherwise unusable", route.Flags)
		}
	}

	for _, ch := range route.Flags {
		if !strings.ContainsRune(UsableDefaultFlags, ch) {
			return fmt.Sprintf("its flags %q are not a plain forwarding default", route.Flags)
		}
	}

	if LinkGatewayRe.MatchString(route.Gateway) {
		return fmt.Sprintf("its gateway %q is an interface link index, not a verified IPv4 next hop", route.Gateway)
	}
	if MacRe.MatchString(route.Gateway) {
		return fmt.Sprintf("its gateway %q is a link-layer address", route.Gateway)
	}
	if !flags['G'] {
		return "it is not a gateway route"
	}

	gatewayAddr, err := netip.ParseAddr(route.Gateway)
	if err != nil {
		return fmt.Sprintf("its gateway %s is not a usable next hop", route.Gateway)
	}
	if gatewayAddr.IsUnspecified() || gatewayAddr.IsMulticast() {
		return fmt.Sprintf("its gateway %s is not a usable next hop", route.Gateway)
	}

	return ""
}

// ResolveEgress returns (device, source) for the egress, or DetectionRefusalError
func ResolveEgress(routes []Route, interfaces []string, device string) (string, string, error) {
	defaults := make([]Route, 0)
	for _, route := range routes {
		if route.Destination.Bits() == 0 {
			defaults = append(defaults, route)
		}
	}

	if len(defaults) != 1 {
		return "", "", NewDetectionRefusal(ExitUnsupported,
			fmt.Sprintf("awg-setup: unsupported routing domain/egress: expected exactly one IPv4 default route, found %d", len(defaults)))
	}

	chosen := defaults[0]

	if device != "" && chosen.Iface != device {
		return "", "", NewDetectionRefusal(ExitUnsupported,
			fmt.Sprintf("awg-setup: unsupported egress: the IPv4 default route leaves via %s, but the chosen device is %s", chosen.Iface, device))
	}

	problem := DefaultRouteProblem(chosen)
	if problem != "" {
		return "", "", NewDetectionRefusal(ExitUnsupported,
			fmt.Sprintf("awg-setup: unsupported egress: the IPv4 default route on %s is not usable (%s)", chosen.Iface, problem))
	}

	if EgressUnsupportedRe.MatchString(chosen.Iface) {
		return "", "", NewDetectionRefusal(ExitUnsupported,
			fmt.Sprintf("awg-setup: unsupported egress: the IPv4 default route leaves via %s, which is not a supported egress interface (loopback, packet-filter, tunnel or this product's own tunnel)", chosen.Iface))
	}

	ifaceFound := false
	for _, iface := range interfaces {
		if iface == chosen.Iface {
			ifaceFound = true
			break
		}
	}
	if !ifaceFound {
		return "", "", NewDetectionRefusal(ExitInconsistent,
			fmt.Sprintf("awg-setup: inconsistent state: the IPv4 default route names %s, but netstat -in does not list that interface", chosen.Iface))
	}

	if device == "" {
		return chosen.Iface, fmt.Sprintf("detected (single IPv4 default route via %s)", chosen.Iface), nil
	}
	return device, "", nil
}

// EgressAddresses returns the egress interface's IPv4 host addresses or DetectionRefusalError
func EgressAddresses(addresses InterfaceAddresses, device string) ([]netip.Addr, error) {
	addrs, ok := addresses[device]
	if !ok || len(addrs) == 0 {
		return nil, NewDetectionRefusal(ExitUnsupported,
			fmt.Sprintf("awg-setup: unsupported egress: the interface %s carries no IPv4 address, so the default route has no IPv4 source address", device))
	}

	if len(addrs) == 1 && addrs[0].IsLinkLocalUnicast() {
		return nil, NewDetectionRefusal(ExitUnsupported,
			fmt.Sprintf("awg-setup: unsupported egress: the only IPv4 address on %s is %s, which is link-local; the interface has no routable IPv4 address", device, addrs[0]))
	}

	return addrs, nil
}

// DeriveEndpoint returns (endpoint, source) from the egress interface, or DetectionRefusalError
func DeriveEndpoint(addresses []netip.Addr, device string) (netip.Addr, string, error) {
	if len(addresses) != 1 {
		var addrsStr []string
		for _, a := range addresses {
			addrsStr = append(addrsStr, a.String())
		}
		return netip.Addr{}, "", NewDetectionRefusal(ExitUsage,
			fmt.Sprintf("awg-setup: cannot detect the endpoint: the interface %s carries %d IPv4 addresses (%s); pass --endpoint to choose which address the devices should reach, or type it at the prompt.", device, len(addresses), strings.Join(addrsStr, ", ")))
	}

	address := addresses[0]
	if !IsGlobalEndpoint(address) {
		return netip.Addr{}, "", NewDetectionRefusal(ExitUsage,
			fmt.Sprintf("awg-setup: cannot detect the endpoint: the only IPv4 address on %s is %s, which is not globally routable; a host behind NAT cannot learn its public IPv4 address from its interfaces. Pass --endpoint with the public address, or type it at the prompt.", device, address))
	}

	return address, fmt.Sprintf("detected from %s (%s is the only global IPv4 address on the interface)", device, address), nil
}

// IsGlobalEndpoint returns true only for an IPv4 address outside every non-global range
func IsGlobalEndpoint(address netip.Addr) bool {
	if !address.Is4() {
		return false
	}
	ip := address.AsSlice()
	for _, network := range NonGlobalEndpointNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

// ParseUDPPorts returns the exact local numeric UDP ports in `netstat -an -p udp`
func ParseUDPPorts(text string) (map[int]bool, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewUdpParseError("empty netstat output")
	}

	ports := make(map[int]bool)
	seenHeader := false

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Active Internet connections") {
			seenHeader = true
			continue
		}
		if strings.HasPrefix(line, "Proto") || strings.Contains(line, "Local Address") {
			seenHeader = true
			continue
		}

		tokens := strings.Fields(line)
		if len(tokens) < 5 {
			return nil, NewUdpParseError(fmt.Sprintf("incomplete netstat row: %s", line))
		}
		if tokens[0] != "udp" && tokens[0] != "udp6" {
			return nil, NewUdpParseError(fmt.Sprintf("unexpected protocol in udp output: %s", PyRepr(line)))
		}

		local := tokens[3]
		parts := strings.Split(local, ".")
		if len(parts) < 2 {
			return nil, NewUdpParseError(fmt.Sprintf("local address carries no port: %s", line))
		}
		last := parts[len(parts)-1]
		if last == "*" {
			continue
		}
		if !isDigits(last) {
			return nil, NewUdpParseError(fmt.Sprintf("non-numeric local port: %s", line))
		}
		port, err := strconv.Atoi(last)
		if err != nil || port > 65535 {
			return nil, NewUdpParseError(fmt.Sprintf("local port out of range: %s", line))
		}
		ports[port] = true
	}

	if !seenHeader {
		return nil, NewUdpParseError("netstat output has no header")
	}

	return ports, nil
}

// ValidateEndpoint requires an explicit unicast IPv4 literal; names are never resolved
func ValidateEndpoint(text string) (netip.Addr, error) {
	value := strings.TrimSpace(text)
	if value == "" {
		return netip.Addr{}, NewUsageError("endpoint is required")
	}

	addr, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Addr{}, NewUsageError(fmt.Sprintf("endpoint must be an explicit IPv4 address literal (got %q); host names are never resolved", value))
	}

	if !addr.Is4() {
		return netip.Addr{}, NewUsageError(fmt.Sprintf("endpoint %s is not a unicast IPv4 address", value))
	}

	// The oracle's validate_endpoint refuses only the literals that cannot be a
	// server address: unspecified, loopback, multicast, link-local and the
	// reserved 240/4 block.  A private endpoint is a legitimate address on a
	// private network, and refusing it made awg-setup unusable on exactly the
	// split-tunnel host it is built for (the Python suite plans 10.66.0.2).
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() || addr.IsLinkLocalUnicast() {
		return netip.Addr{}, NewUsageError(fmt.Sprintf("endpoint %s is not a unicast IPv4 address", value))
	}
	if addr.Is4() && addr.As4()[0] >= 240 {
		return netip.Addr{}, NewUsageError(fmt.Sprintf("endpoint %s is not a unicast IPv4 address", value))
	}

	return addr, nil
}

// ValidateDevice validates an interface name
func ValidateDevice(text string) (string, error) {
	value := strings.TrimSpace(text)
	if value == "" {
		return "", NewUsageError("device is required")
	}
	if !DeviceRe.MatchString(value) {
		return "", NewUsageError(fmt.Sprintf("device %q is not a valid interface name", value))
	}
	return value, nil
}

// RenderPlan renders the deterministic plan text (byte-identical to Python display_plan)
func RenderPlan(plan *Plan, reasoning *PlanReasoning, endpointSource, egressDevice, egressSource string) string {
	var out strings.Builder
	out.WriteString("Read-only plan (nothing is applied until you confirm):\n")
	out.WriteString(fmt.Sprintf("  endpoint        : %s\n", plan.Endpoint))
	out.WriteString(fmt.Sprintf("  endpoint source : %s\n", endpointSource))
	out.WriteString(fmt.Sprintf("  egress device   : %s\n", egressDevice))
	out.WriteString(fmt.Sprintf("  egress source   : %s\n", egressSource))
	out.WriteString(fmt.Sprintf("  tunnel subnet   : %s\n", plan.Tunnel))
	out.WriteString(fmt.Sprintf("  server address  : %s\n", plan.Server))
	out.WriteString(fmt.Sprintf("  client address  : %s\n", plan.Client))
	out.WriteString(fmt.Sprintf("  UDP listen port : %d\n", plan.Port))
	out.WriteString("  client DNS      : no DNS line (IPv4 split profile)\n")
	out.WriteString("  DNS             : unchanged (no resolver changes)\n")
	out.WriteString("  default route   : unchanged\n")
	out.WriteString("  pf(4)           : unchanged\n")
	out.WriteString("  hostname files  : unchanged\n")
	out.WriteString("  keys            : generated into the private state directory; host unchanged\n")
	out.WriteString("  tunnel          : not started (phase 4)\n")
	return out.String()
}

// StatusReport renders the read-only status lines from verified state and live data
func StatusReport(state *StateRecord, devices []Device, iface *IfaceStatus, absence string) []string {
	lines := []string{"awg-setup status (read-only; nothing is written)"}
	lines = append(lines, fmt.Sprintf("  tunnel subnet   : %s", state.Subnet))
	lines = append(lines, fmt.Sprintf("  endpoint        : %s:%d", state.Endpoint, state.Port))

	if iface == nil || !iface.Up {
		reason := absence
		if reason == "" {
			reason = "no UP flag"
		}
		lines = append(lines, fmt.Sprintf("  interface       : %s not up (%s)", state.Interface, reason))
	} else {
		running := ""
		if iface.Running {
			running = " (running)"
		}
		lines = append(lines, fmt.Sprintf("  interface       : %s up%s", state.Interface, running))
	}

	lines = append(lines, fmt.Sprintf("  devices         : %d", len(devices)))

	byAddress := make(map[string]*IfacePeer)
	if iface != nil && iface.Up {
		for i := range iface.Peers {
			byAddress[iface.Peers[i].Address] = &iface.Peers[i]
		}
	}

	handshaked := 0
	for _, device := range devices {
		peer := byAddress[device.Address]
		var note string
		if iface == nil || !iface.Up {
			note = "not checked (the interface is not up)"
		} else if peer == nil {
			note = "not loaded in the running interface"
		} else if peer.HandshakeAge == nil {
			note = "no handshake yet"
		} else {
			note = fmt.Sprintf("last handshake %d seconds ago", *peer.HandshakeAge)
			handshaked++
		}
		lines = append(lines, fmt.Sprintf("    %-8s %-11s %s", device.Name, device.Address, note))
	}

	total := len(devices)
	if iface == nil || !iface.Up {
		lines = append(lines, "diagnosis: the tunnel interface is not up, so no device can handshake; bringing it up is phase 4.")
	} else if handshaked == total {
		lines = append(lines, fmt.Sprintf("diagnosis: the tunnel is up and all %d devices have completed a handshake.", total))
	} else if handshaked == 0 {
		lines = append(lines, fmt.Sprintf("diagnosis: the tunnel is up; no device has completed a handshake yet."))
	} else {
		lines = append(lines, fmt.Sprintf("diagnosis: the tunnel is up; %d of %d devices have completed a handshake.", handshaked, total))
	}

	return lines
}

// NewDeviceArgv returns the exact generator argv for the confirmed plan
func NewDeviceArgv(plan *Plan, endpoint netip.Addr, outdir string) []string {
	return []string{
		"new",
		"--name", TunnelInterface,
		"--peer-name", FirstPeer,
		"--interface", TunnelInterface,
		"--subnet", plan.Tunnel.String(),
		"--peer-address", plan.Client.String(),
		"--allowed-ips", plan.Tunnel.String(),
		"--dns", "none",
		"--port", strconv.Itoa(plan.Port),
		"--endpoint", fmt.Sprintf("%s:%d", endpoint, plan.Port),
		"--output", outdir,
	}
}

// AddDeviceArgv returns the exact generator argv for adding a device
func AddDeviceArgv(manifestPath, name, address, outdir string) []string {
	return []string{
		"peer",
		"--manifest", manifestPath,
		"--peer-name", name,
		"--peer-address", address,
		"--output", outdir,
	}
}
