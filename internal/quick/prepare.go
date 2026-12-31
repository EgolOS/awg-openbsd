// SPDX-License-Identifier: ISC

package quick

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// Candidate is one address an endpoint resolution produced: the part of a
// getaddrinfo row spec §5 chooses between. The caller's resolver builds these
// (that is DNS, and it is S1b's); choosing among them is a decision, and it is
// made here.
type Candidate struct {
	IP     string
	Port   int
	Family int // 4 or 6
}

// HostState is the host facts of one run that the config cannot supply — what
// the caller has already collected before a plan can exist.
//
// Deliberately absent: the gateway the endpoint's path leaves by, and the
// underlay MTU. Both are read at execution time, which is why the plan carries
// GatewayPlaceholder and an "mtu" request instead of a number (spec §6 steps 5
// and 8). Baking a value in here would let the plan and the host disagree
// silently; carrying the request keeps one reader of the routing table.
type HostState struct {
	// Interfaces is every awgN the host carries, in `ifconfig -a` order, with
	// the ownership marker its description carried (spec §9).
	Interfaces []Inspected
	// Candidates maps a peer Endpoint, exactly as the config wrote it, to
	// every address a prior resolution produced. A literal endpoint needs no
	// entry and is never looked up (spec §5).
	Candidates map[string][]Candidate
}

// ResolvedPeer is one peer with the endpoint address §5 chose for this run.
// The choice is per run and never cached: a name that no longer resolves is a
// refusal, not a stale plan.
type ResolvedPeer struct {
	Peer *awgconf.Peer
	IP   string
	Port int
}

// ResolveEndpoints is resolve_endpoints() without the DNS call: every hostname
// Endpoint becomes the address §5 chose, out of the candidates the caller
// already resolved. A literal endpoint is taken as written. An endpoint with
// no candidate is a refusal before any step exists, never a partial run.
func ResolveEndpoints(cfg *awgconf.Config, host HostState) ([]ResolvedPeer, error) {
	resolved := make([]ResolvedPeer, 0, len(cfg.Peers))
	for _, peer := range cfg.Peers {
		item := ResolvedPeer{Peer: peer}
		switch {
		case peer.Endpoint == "":
		case peer.EndpointIsLiteral:
			item.IP = canonicalEndpointIP(peer.EndpointHost)
			item.Port = peer.EndpointPort
		default:
			candidates := host.Candidates[peer.Endpoint]
			if len(candidates) == 0 {
				return nil, refuse(ExitResolve,
					"%s: %s: cannot resolve endpoint %s: no address",
					cfg.Source, peer.Endpoint, peer.EndpointHost)
			}
			chosen := ChooseEndpoint(cfg, candidates)
			item.IP = canonicalEndpointIP(chosen.IP)
			item.Port = chosen.Port
		}
		resolved = append(resolved, item)
	}
	return resolved, nil
}

// ChooseEndpoint is _choose_endpoint(): the first address of the family that
// matches the §6 step 9 route set, in AllowedIPs file order; otherwise the
// first candidate.
func ChooseEndpoint(cfg *awgconf.Config, candidates []Candidate) Candidate {
	for _, family := range PreferredFamilies(cfg) {
		for _, candidate := range candidates {
			if candidate.Family == family {
				return candidate
			}
		}
	}
	return candidates[0]
}

// PreferredFamilies is _preferred_families(): the address families of the
// AllowedIPs entries, de-duplicated, in file order.
func PreferredFamilies(cfg *awgconf.Config) []int {
	families := make([]int, 0, 2)
	for _, peer := range cfg.Peers {
		for _, value := range peer.AllowedIPs {
			prefix, err := netip.ParsePrefix(value)
			if err != nil {
				continue
			}
			family := 4
			if prefix.Addr().Is6() {
				family = 6
			}
			if !hasFamily(families, family) {
				families = append(families, family)
			}
		}
	}
	return families
}

// canonicalEndpointIP normalises an endpoint address to one text form. A
// non-canonical literal (compressed zeros, upper-case hex, `0:0:…`) must map
// to the same key as the netip.Addr text the §6 step 10 route uses, because
// step 8 stores the gateway under this key and step 10 looks it up.
func canonicalEndpointIP(value string) string {
	if address, err := netip.ParseAddr(value); err == nil {
		return address.String()
	}
	return value
}

func hasFamily(families []int, family int) bool {
	for _, item := range families {
		if item == family {
			return true
		}
	}
	return false
}

// Prepare is plan_apply() plus the refusals that surround it: the §5 endpoint
// choice, the §9 "already exists" precondition and the §13 item 1 interface
// allocation. It touches nothing.
//
// The config must have been parsed and validated (awgconf.Parse then
// awgconf.Validate): the planner reads coerced values (MTU, Table, Version,
// Keepalive) that only Validate fills in.
func Prepare(cfg *awgconf.Config, host HostState) (Plan, error) {
	if cfg == nil {
		return nil, refuse(ExitPrecondition, "no config to prepare")
	}
	peers, err := ResolveEndpoints(cfg, host)
	if err != nil {
		return nil, err
	}
	// §9: never adopt an interface, whoever created it — that includes one the
	// retired tool marked "wg-quick: <config>", so a second `up` after an
	// upgrade refuses instead of building a second tunnel beside the live one.
	owned, _ := Classify(host.Interfaces, cfg.Name)
	if len(owned) > 0 {
		return nil, refuse(ExitPrecondition, "%s already exists as %s",
			cfg.Name, owned[0])
	}
	iface := ChooseInterfaceName(Names(host.Interfaces), 0)
	return planApply(cfg, peers, iface), nil
}

// planApply is plan_apply(): the ordered steps of spec §6 steps 1-11 plus §7
// and §8, for one interface name.
func planApply(cfg *awgconf.Config, peers []ResolvedPeer, iface string) Plan {
	plan := make(Plan, 0, len(cfg.Peers)+8)

	// §6 step 1: PreUp hooks, before the interface exists.
	for _, hook := range cfg.Hooks["PreUp"] {
		plan = append(plan, hookStep("PreUp", hook, iface, cfg.Name))
	}

	// §6 step 2: create our own interface; never adopt one (§9).
	plan = append(plan, &Step{
		Description: "create interface " + iface,
		Argv:        []string{IfconfigPath, iface, "create"},
		Undo:        &Undo{Action: UndoExec, Argv: []string{IfconfigPath, iface, "destroy"}},
	})

	// §6 step 3: the ownership marker.
	marker := OwnerMarkerPrefix + " " + cfg.Name
	plan = append(plan, &Step{
		Description: "mark interface with " + marker,
		Argv:        []string{IfconfigPath, iface, "description", marker},
	})

	// §6 step 4: addresses, one per entry, family chosen per entry.
	for _, value := range cfg.Addresses {
		keyword := "inet"
		if prefix, err := netip.ParsePrefix(value); err == nil && prefix.Addr().Is6() {
			keyword = "inet6"
		}
		plan = append(plan, &Step{
			Description: fmt.Sprintf("address %s on %s", value, iface),
			Argv:        []string{IfconfigPath, iface, keyword, value},
		})
	}

	// §6 step 5: MTU. A configured value is authoritative and travels as a
	// plain argv. Without one the MTU is derived at execution time from the
	// underlay the endpoint's path leaves by, so the step carries the request,
	// not a number: the underlay is not knowable at plan time.
	if cfg.Has("MTU") {
		plan = append(plan, &Step{
			Description: fmt.Sprintf("mtu %d on %s", cfg.MTU, iface),
			Argv:        []string{IfconfigPath, iface, "mtu", strconv.Itoa(cfg.MTU)},
		})
	} else {
		var endpoint any
		for _, resolved := range peers {
			if resolved.IP != "" {
				endpoint = resolved.IP
				break
			}
		}
		plan = append(plan, &Step{
			Description: fmt.Sprintf("derive mtu for %s from the underlay", iface),
			Operation:   OperationMTU,
			Payload:     map[string]any{PayloadIface: iface, PayloadEndpoint: endpoint},
		})
	}

	// §6 step 6: protocol parameters, private key on stdin.
	plan = append(plan, protocolStep(cfg, iface))

	// §6 step 7: one command per peer.
	for _, resolved := range peers {
		plan = append(plan, peerStep(resolved, iface))
	}

	// §6 step 8: read the endpoint's current route before tunnel routes. It is
	// read only when step 10 will need it, so a passive route lookup never
	// invents a failure path a config does not have. Table = off installs no
	// routes at all (§13 item 4), so it plans none of the route steps below.
	tableOff := cfg.Table.Kind == awgconf.TableOff
	for _, resolved := range peers {
		if tableOff || resolved.IP == "" {
			continue
		}
		if len(EndpointDirectRoutes(peers, resolved.IP, GatewayPlaceholder, iface)) == 0 {
			continue
		}
		plan = append(plan, &Step{
			Description: fmt.Sprintf("read route to endpoint %s", resolved.IP),
			Argv:        []string{RoutePath, "-n", "get", resolved.IP},
			Payload:     map[string]any{PayloadEndpoint: resolved.IP},
		})
	}

	// §6 step 9: routes from AllowedIPs.
	for _, route := range TunnelRoutes(cfg) {
		plan = append(plan, routeStep(route, iface))
	}

	// §6 step 10: endpoint-direct host routes, after the tunnel routes.
	for _, resolved := range peers {
		if tableOff || resolved.IP == "" {
			continue
		}
		for _, route := range EndpointDirectRoutes(peers, resolved.IP,
			GatewayPlaceholder, iface) {
			plan = append(plan, routeStep(route, iface))
		}
	}

	// §6 step 11: bring the interface up.
	plan = append(plan, &Step{
		Description: fmt.Sprintf("bring %s up", iface),
		Argv:        []string{IfconfigPath, iface, "up"},
	})

	// §7: resolver changes, only when DNS is present. The mechanism is `route
	// nameserver <iface> <ip…>`; the file is still copied first, so a failed
	// run and `down` can put the original back (B4 item 2).
	if len(cfg.DNS) > 0 {
		backup := fmt.Sprintf(DNSBackupTemplate, iface)
		plan = append(plan,
			&Step{
				Description: fmt.Sprintf("back up %s to %s", ResolvConf, backup),
				Operation:   OperationDNSBackup,
				Payload: map[string]any{
					PayloadSource: ResolvConf,
					PayloadBackup: backup,
				},
				Undo: &Undo{Action: UndoRemove, Path: backup},
			},
			&Step{
				Description: fmt.Sprintf("apply resolvers through resolvd on %s", iface),
				Operation:   OperationDNSApply,
				Payload: map[string]any{
					PayloadIface:       iface,
					PayloadNameservers: append([]string(nil), cfg.DNS...),
					PayloadBackup:      backup,
				},
				Undo: &Undo{Action: UndoRestore, Source: backup, Target: ResolvConf},
			})
	}

	// §8: PostUp hooks, after the interface is up.
	for _, hook := range cfg.Hooks["PostUp"] {
		plan = append(plan, hookStep("PostUp", hook, iface, cfg.Name))
	}

	// §13 item 8: after PostUp, keep the endpoint-direct route alive across a
	// routing-table change. Only when a host route for an endpoint was
	// actually planned: with no such route there is nothing to restore.
	monitored := make([]string, 0, len(peers))
	for _, resolved := range peers {
		if tableOff || resolved.IP == "" {
			continue
		}
		if len(EndpointDirectRoutes(peers, resolved.IP, GatewayPlaceholder, iface)) > 0 {
			monitored = append(monitored, resolved.IP)
		}
	}
	if len(monitored) > 0 {
		plan = append(plan, &Step{
			Description: fmt.Sprintf("start route monitor for %s", iface),
			Operation:   OperationRouteMonitor,
			Payload: map[string]any{
				PayloadIface:     iface,
				PayloadEndpoints: monitored,
			},
			Undo: &Undo{Action: UndoStopMonitor},
		})
	}
	return plan
}

// protocolStep is _protocol_step(): every protocol parameter of §6 step 6, in
// AWG_EMIT_ORDER, with the private key and the header-protection key on stdin.
func protocolStep(cfg *awgconf.Config, iface string) *Step {
	argv := []string{IfconfigPath, iface, "awgkey", "-"}
	secrets := []string{cfg.PrivateKey}
	if key, ok := cfg.AWG["HeaderProtectionKey"]; ok {
		argv = append(argv, "awghpk", "-")
		secrets = append(secrets, key)
	}
	if cfg.Has("ListenPort") {
		argv = append(argv, "awgport", strconv.Itoa(cfg.ListenPort))
	}
	if cfg.Table.Kind == awgconf.TableID {
		argv = append(argv, "awgrtable", strconv.Itoa(cfg.Table.ID))
	}
	argv = append(argv, "awgversion", cfg.Version)
	for _, field := range awgconf.EmitOrder {
		value, ok := cfg.AWG[field]
		if !ok {
			continue
		}
		if field == "HeaderProtectionKey" {
			continue // already on stdin above
		}
		keyword := awgconf.IfconfigKeyword[field]
		if boolFields[field] {
			if value == "on" || value == "1" || value == "true" {
				argv = append(argv, keyword)
			} else {
				argv = append(argv, "-"+keyword)
			}
			continue
		}
		argv = append(argv, keyword, value)
	}
	return &Step{
		Description: fmt.Sprintf("protocol parameters on %s (version %s)",
			iface, cfg.Version),
		Argv:  argv,
		Stdin: []byte(strings.Join(secrets, "\n") + "\n"),
	}
}

// peerStep is _peer_step(): one `awgpeer` command per [Peer]. The preshared
// key goes on stdin, never argv (spec §6 step 7, docs/GO-PORT.md §6 item 1).
func peerStep(resolved ResolvedPeer, iface string) *Step {
	peer := resolved.Peer
	argv := []string{IfconfigPath, iface, "awgpeer", peer.PublicKey}
	var stdin []byte
	if peer.PresharedKey != "" {
		argv = append(argv, "awgpsk", "-")
		stdin = []byte(peer.PresharedKey + "\n")
	}
	for _, value := range peer.AllowedIPs {
		network := value
		if prefix, err := netip.ParsePrefix(value); err == nil {
			network = prefix.Masked().String()
		}
		argv = append(argv, "awgaip", network)
	}
	if resolved.IP != "" {
		argv = append(argv, "awgendpoint", resolved.IP, strconv.Itoa(resolved.Port))
	}
	if peer.Has("PersistentKeepalive") {
		argv = append(argv, "awgpka", strconv.Itoa(peer.Keepalive))
	}
	return &Step{
		Description: fmt.Sprintf("peer %s on %s", tail(peer.PublicKey, 8), iface),
		Argv:        argv,
		Stdin:       stdin,
	}
}

// hookStep is _hook_step(): one hook of §8, with %i/%I substituted.
//
// A hook *is* a shell program, so it is the one argv in this tool that is
// handed to `/bin/sh -c`; it is never built by quoting config data into a
// longer shell string.
func hookStep(phase, hook, iface, name string) *Step {
	command := substituteHookTokens(hook, iface, name)
	return &Step{
		Description: fmt.Sprintf("%s hook: %s", phase, command),
		Argv:        []string{ShellPath, "-c", command},
		Env:         []string{"AWG_IFACE=" + iface},
		Payload:     map[string]any{PayloadPhase: phase, PayloadHook: command},
	}
}

// substituteHookTokens replaces %i with the interface and %I with the config
// name in one pass, so a config whose name contains %i cannot grow a second
// substitution (§13 item 7).
func substituteHookTokens(hook, iface, name string) string {
	var out strings.Builder
	out.Grow(len(hook))
	for index := 0; index < len(hook); index++ {
		if hook[index] == '%' && index+1 < len(hook) {
			switch hook[index+1] {
			case 'i':
				out.WriteString(iface)
				index++
				continue
			case 'I':
				out.WriteString(name)
				index++
				continue
			}
		}
		out.WriteByte(hook[index])
	}
	return out.String()
}

// tail is the Python slice key[-n:], which the peer description uses.
func tail(text string, length int) string {
	if length >= len(text) {
		return text
	}
	return text[len(text)-length:]
}

var boolFields = func() map[string]bool {
	set := make(map[string]bool, len(awgconf.BoolFields))
	for _, field := range awgconf.BoolFields {
		set[field] = true
	}
	return set
}()
