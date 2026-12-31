// SPDX-License-Identifier: ISC

package quick

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// NoReexecEnv is the test seam of spec §2: with AWG_QUICK_NO_REEXEC=1 the tool
// never re-executes itself through doas(1). The parity harness sets it, and so
// do these tests.
const NoReexecEnv = "AWG_QUICK_NO_REEXEC"

// effectiveUID is os.Geteuid, a variable so a test can simulate a non-root
// caller without actually invoking doas(1).
var effectiveUID = os.Geteuid

// isPermissionRefusal reports whether err is a config refusal caused by the
// caller lacking read/stat permission. That is the case a non-root invocation
// must retry through doas(1) (spec §1): the file contract itself is unchanged
// and still runs first for root and for every other refusal class.
func isPermissionRefusal(err error) bool {
	var refusal *Error
	if !errors.As(err, &refusal) {
		return false
	}
	return strings.Contains(refusal.Message, "permission denied") ||
		strings.Contains(refusal.Message, "operation not permitted")
}

// maybeReexecForConfigError retries a config refusal through doas(1) when the
// refusal is a permission failure and the caller is not root. Root and the
// no-reexec test seam keep the exact original refusal.
func maybeReexecForConfigError(sys Sys, argv []string, err error, errOut io.Writer) (int, bool) {
	if effectiveUID() == 0 || !isPermissionRefusal(err) {
		return 0, false
	}
	return MaybeReexec(sys, argv, errOut)
}

// reportRefusal prints one refusal in the CLI's shape — `awg-quick: <message>`
// on stderr — and returns its exit class. It is Python main()'s `except
// Refusal` arm.
func reportRefusal(err error, errOut io.Writer) int {
	var refusal *Error
	if errors.As(err, &refusal) {
		fmt.Fprintf(errOut, "awg-quick: %s\n", refusal.Message)
		return refusal.ExitCode
	}
	fmt.Fprintf(errOut, "awg-quick: %s\n", err.Error())
	return ExitSyntax
}

// Up is _main_up(): validate, resolve, refuse a second tunnel, ask for root,
// then execute the plan.
func Up(argument string, sys Sys, out, errOut io.Writer) int {
	cfg, err := LoadConfig(sys, argument)
	if err != nil {
		// Spec §1: a non-root caller re-executes through doas(1). A
		// root-owned 0600 config is unreadable as the admin user, so the
		// permission refusal is the point at which the retry must happen —
		// before the run dies with exit 2 and never reaches the later
		// MaybeReexec. Root and every non-permission refusal are unchanged.
		if code, done := maybeReexecForConfigError(sys,
			[]string{"up", argument}, err, errOut); done {
			return code
		}
		return reportRefusal(err, errOut)
	}
	prober := Prober{Sys: sys}
	// §5 first, then the interface probe: the oracle resolves before it looks
	// at the live interfaces, so a name that does not resolve costs no probe.
	candidates, err := prober.Candidates(cfg)
	if err != nil {
		return reportRefusal(err, errOut)
	}
	inspected, err := InspectHost(sys)
	if err != nil {
		return reportRefusal(err, errOut)
	}
	host := HostState{Interfaces: inspected, Candidates: candidates}
	peers, err := ResolveEndpoints(cfg, host)
	if err != nil {
		return reportRefusal(err, errOut)
	}
	// §9: never adopt an interface, whoever created it — that includes one the
	// retired tool marked "wg-quick: <config>", so a second `up` after an
	// upgrade refuses instead of building a second tunnel beside the live one.
	owned, _ := Classify(host.Interfaces, cfg.Name)
	if len(owned) > 0 {
		return reportRefusal(refuse(ExitPrecondition,
			"%s already exists as %s", cfg.Name, owned[0]), errOut)
	}
	if code, done := MaybeReexec(sys, []string{"up", argument}, errOut); done {
		return code
	}
	// The oracle lists the interfaces again here, after the re-exec decision,
	// and allocates from that fresh list; a snapshot taken before it would
	// pick a name the privileged run can no longer create.
	names, err := ListInterfaces(sys)
	if err != nil {
		return reportRefusal(err, errOut)
	}
	iface := ChooseInterfaceName(names, 0)
	runner := &Runner{Sys: sys, Out: out, Err: errOut}
	code := runner.Execute(planApply(cfg, peers, iface))
	if code == ExitOK {
		runner.logf("[+] %s up on %s", cfg.Name, iface)
	}
	return code
}

// Down is _main_down(): the config is validated when it is there, the live
// interfaces decide what to tear down.
func Down(argument string, sys Sys, out, errOut io.Writer) int {
	return downWithResolver(argument, sys, out, errOut, nil)
}

// downWithResolver is Down with the §5 resolver injected; nil means
// net.DefaultResolver. Tests use it to exercise hostname teardown without DNS.
func downWithResolver(argument string, sys Sys, out, errOut io.Writer, resolver Resolver) int {
	path := ResolveConfigPath(argument)
	name := awgconf.ConfigName(path)
	var cfg *awgconf.Config
	if exists(sys, path) {
		loaded, err := LoadConfig(sys, argument) // §4: parse before any mutation
		if err != nil {
			if code, done := maybeReexecForConfigError(sys,
				[]string{"down", argument}, err, errOut); done {
				return code
			}
			return reportRefusal(err, errOut)
		}
		cfg = loaded
	}
	owned, foreign, err := OwnedInterfaces(sys, name)
	if err != nil {
		return reportRefusal(err, errOut)
	}
	if len(owned) == 0 {
		if len(foreign) > 0 {
			return reportRefusal(refuse(ExitPrecondition,
				"%s: not up; %s carries %s, so it belongs to another config "+
					"and is left alone",
				name, foreign[0].Iface, foreign[0].Marker), errOut)
		}
		// §9: a clean no-op, one line, exit 0.
		fmt.Fprintf(out, "awg-quick: %s is not up\n", name)
		return ExitOK
	}
	if code, done := MaybeReexec(sys, []string{"down", argument}, errOut); done {
		return code
	}
	return (&Runner{Sys: sys, Out: out, Err: errOut, Resolver: resolver}).teardown(cfg, name, owned)
}

// Show is cmd_show(): the kernel state of one interface, or of every awgN.
func Show(argument *string, sys Sys, out, errOut io.Writer) int {
	var wanted *string
	if argument != nil {
		path := ResolveConfigPath(*argument)
		if exists(sys, path) {
			// §2: the same file refusals as the other subcommands.
			if err := CheckConfigFile(sys, path); err != nil {
				return reportRefusal(err, errOut)
			}
		}
		name := awgconf.ConfigName(path)
		wanted = &name
	}
	names, err := ListInterfaces(sys)
	if err != nil {
		return reportRefusal(err, errOut)
	}
	views := make([]*InterfaceView, 0, len(names))
	for _, iface := range names {
		text, ok, err := InspectInterface(sys, iface)
		if err != nil {
			return reportRefusal(err, errOut)
		}
		if !ok {
			continue
		}
		views = append(views, ParseIfconfig(text, iface))
	}
	fmt.Fprint(out, ShowText(views, wanted))
	return ExitOK
}

// MaybeReexec is _maybe_reexec(): re-exec only when privileged work remains
// and we are not root. The second result reports that the caller must return
// the first as the exit code (either the re-exec was refused, or it happened
// and this process no longer exists).
func MaybeReexec(sys Sys, argv []string, errOut io.Writer) (int, bool) {
	if effectiveUID() == 0 || sys.Getenv(NoReexecEnv) == "1" {
		return 0, false
	}
	doas := lookupDoas(sys)
	if doas == "" {
		fmt.Fprintf(errOut, "awg-quick: doas(1) not found and not running as "+
			"root; run it as root or install doas\n")
		return ExitPrecondition, true
	}
	binary, err := os.Executable()
	if err != nil {
		fmt.Fprintf(errOut, "awg-quick: cannot re-execute through %s: %s\n",
			doas, strerror(err))
		return ExitPrecondition, true
	}
	full := append([]string{doas, binary}, argv...)
	if err := syscall.Exec(doas, full, os.Environ()); err != nil {
		fmt.Fprintf(errOut, "awg-quick: cannot re-execute through %s: %s\n",
			doas, strerror(err))
		return ExitPrecondition, true
	}
	return ExitOK, true // syscall.Exec only returns on failure
}

// lookupDoas is shutil.which("doas") through the facade: the first executable
// file named doas on $PATH.
func lookupDoas(sys Sys) string {
	for _, directory := range filepath.SplitList(sys.Getenv("PATH")) {
		if directory == "" {
			continue
		}
		candidate := filepath.Join(directory, "doas")
		info, err := sys.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		if info.Mode().Perm()&0o111 == 0 {
			continue
		}
		return candidate
	}
	return ""
}

// routeRemoval is one delete argv of §9 with the description it traces under.
type routeRemoval struct {
	argv        []string
	description string
}

// teardown is _teardown(): routes, DNS, the interface itself, then PostDown.
func (r *Runner) teardown(cfg *awgconf.Config, name string, ifaces []string) int {
	for _, iface := range ifaces {
		if cfg != nil && !r.runHooks("PreDown", cfg.Hooks["PreDown"], iface, name) {
			r.logf("awg-quick: %s: PreDown failed; nothing was removed", name)
			return ExitPrecondition
		}
		for _, removal := range r.routeRemovals(cfg, iface) {
			r.logf("[#] %s", removal.description)
			code, stdout, stderr := r.exec(removal.argv, nil, nil)
			if code != 0 {
				r.logf("awg-quick: warning: %s: %s", removal.description,
					detailText(stderr, stdout, code))
			}
		}
		r.restoreDNS(iface)
		r.stopMonitor(iface)
		r.logf("[#] destroy interface %s", iface)
		code, stdout, stderr := r.exec(
			[]string{IfconfigPath, iface, "destroy"}, nil, nil)
		if code != 0 {
			r.logf("awg-quick: %s: destroy failed: %s", iface,
				detailText(stderr, stdout, code))
			return ExitApply
		}
		if cfg != nil {
			r.runHooks("PostDown", cfg.Hooks["PostDown"], iface, name)
		}
	}
	r.outf("[+] %s down", name)
	return ExitOK
}

// routeRemovals is _route_removals(): the delete commands of §9 — the routes of
// §6 steps 9 and 10.
func (r *Runner) routeRemovals(cfg *awgconf.Config, iface string) []routeRemoval {
	if cfg == nil {
		r.logf("awg-quick: warning: the config file is gone: routes that are "+
			"not attached to %s cannot be named; destroying it removes the "+
			"rest", iface)
		return nil
	}
	removals := make([]routeRemoval, 0, len(cfg.Peers)+2)
	for _, route := range TunnelRoutes(cfg) {
		step := routeStep(route, iface)
		removals = append(removals, routeRemoval{
			argv:        step.Undo.Argv,
			description: fmt.Sprintf("route %s through %s", route.Network, iface),
		})
	}
	// Table = off installs no route at all (§13 item 4), so `up` planned no
	// endpoint host route either: there is nothing to delete for it.
	if cfg.Table.Kind == awgconf.TableOff {
		return removals
	}
	peers := r.resolvedForDown(cfg)
	seen := make(map[string]bool, len(peers))
	for _, peer := range peers {
		if peer.IP == "" {
			continue
		}
		for _, route := range EndpointDirectRoutes(peers, peer.IP, "", iface) {
			address := strings.SplitN(route.Network, "/", 2)[0]
			if seen[address] {
				continue
			}
			seen[address] = true
			removals = append(removals, routeRemoval{
				argv:        hostRouteDeleteArgv(address, route.Family),
				description: fmt.Sprintf("host route for endpoint %s", address),
			})
		}
	}
	return removals
}

// resolvedForDown is the resolved-peer view of a config during `down`.
//
// A literal endpoint is normalised (the same canonical text `up` planned with).
// A hostname endpoint is resolved again best effort — nothing is cached across
// runs — so the host route of step 10 can still be deleted when the name is
// gone from the config's point of view only through DNS. If resolution fails,
// the peer stays in the list with no address so its AllowedIPs still count in
// the §6 step 10 union, and a warning names the host and the route that may
// stay behind.
func (r *Runner) resolvedForDown(cfg *awgconf.Config) []ResolvedPeer {
	resolver := r.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	peers := make([]ResolvedPeer, 0, len(cfg.Peers))
	for _, peer := range cfg.Peers {
		item := ResolvedPeer{Peer: peer}
		switch {
		case peer.Endpoint == "":
		case peer.EndpointIsLiteral:
			item.IP = canonicalEndpointIP(peer.EndpointHost)
			item.Port = peer.EndpointPort
		default:
			infos, err := resolver.LookupIPAddr(context.Background(), peer.EndpointHost)
			if err != nil {
				r.logf("awg-quick: warning: cannot resolve endpoint %s while "+
					"tearing down: %s; a stale host route for it, if any, stays behind",
					peer.EndpointHost, resolveError(err))
				peers = append(peers, item)
				continue
			}
			candidates := endpointCandidates(infos, peer.EndpointPort)
			if len(candidates) == 0 {
				r.logf("awg-quick: warning: cannot resolve endpoint %s while "+
					"tearing down: no address; a stale host route for it, if any, "+
					"stays behind", peer.EndpointHost)
				peers = append(peers, item)
				continue
			}
			chosen := ChooseEndpoint(cfg, candidates)
			item.IP = canonicalEndpointIP(chosen.IP)
			item.Port = chosen.Port
		}
		peers = append(peers, item)
	}
	return peers
}

// hostRouteDeleteArgv is the §6 step 10 host route delete `down` runs: the
// destination identifies the route, so no gateway is needed and a changed or
// unreachable gateway cannot leave the route behind.
func hostRouteDeleteArgv(address string, family int) []string {
	argv := []string{RoutePath, "delete"}
	if family == 6 {
		argv = append(argv, "-inet6")
	}
	return append(argv, "-host", address)
}

// restoreDNS is _restore_dns(): put the backup back and remove it; the backup
// stays on failure.
func (r *Runner) restoreDNS(iface string) bool {
	backup := fmt.Sprintf(DNSBackupTemplate, iface)
	if !exists(r.Sys, backup) {
		return false
	}
	r.logf("[#] restore %s from %s", ResolvConf, backup)
	data, err := r.Sys.ReadFile(backup)
	if err == nil {
		err = r.Sys.WriteFile(ResolvConf, data, WriteFileMode)
	}
	if err != nil {
		r.logf("awg-quick: warning: cannot restore %s: %s; the backup %s is "+
			"kept", ResolvConf, strerror(err), backup)
		return false
	}
	r.Sys.Remove(backup)
	return true
}

// runHooks is _run_hooks(): run hooks in file order; false only when an
// aborting one failed.
func (r *Runner) runHooks(phase string, hooks []string, iface, name string) bool {
	for _, hook := range hooks {
		step := hookStep(phase, hook, iface, name)
		r.logf("[#] %s", step.Description)
		if err := r.runStep(step, map[string]string{}); err != nil {
			r.logf("awg-quick: %s", err.Error())
			return false
		}
	}
	return true
}
