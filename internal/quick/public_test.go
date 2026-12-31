// SPDX-License-Identifier: ISC

package quick

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
	"github.com/EgolOS/awg-openbsd/internal/awgsys"
)

func publicKey(seed byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{seed}, 32))
}

func publicParsedConfig(t *testing.T, interfaceLines, peerLines string) *awgconf.Config {
	t.Helper()
	text := "[Interface]\nPrivateKey = " + publicKey(0x11) + "\n" +
		interfaceLines + "\n\n[Peer]\nPublicKey = " + publicKey(0x22) + "\n" +
		peerLines
	cfg, err := awgconf.Parse(text, "/etc/awg-public-test.conf")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := awgconf.Validate(cfg); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return cfg
}

func publicResolved(t *testing.T, cfg *awgconf.Config) []ResolvedPeer {
	t.Helper()
	resolved, err := ResolveEndpoints(cfg, HostState{})
	if err != nil {
		t.Fatalf("ResolveEndpoints: %v", err)
	}
	return resolved
}

func publicNetworks(routes []Route) string {
	networks := make([]string, 0, len(routes))
	for _, route := range routes {
		networks = append(networks, route.Network)
	}
	return strings.Join(networks, ",")
}

func publicMultiPeerConfig(t *testing.T, peers ...string) *awgconf.Config {
	t.Helper()
	text := "[Interface]\nPrivateKey = " + publicKey(0x11) +
		"\nAddress = 10.8.0.2/24, fd00:dead:beef:1::2/64\n"
	seeds := []byte{0x22, 0x33, 0x44, 0x55}
	for i, peer := range peers {
		text += "\n[Peer]\nPublicKey = " + publicKey(seeds[i]) + "\n" + peer + "\n"
	}
	cfg, err := awgconf.Parse(text, "/etc/awg-public-test.conf")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := awgconf.Validate(cfg); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return cfg
}

func TestPublicTunnelRoutes(t *testing.T) {
	t.Run("v4 default split", func(t *testing.T) {
		cfg := publicParsedConfig(t, "Address = 10.8.0.2/24", "AllowedIPs = 0.0.0.0/0")
		if got := publicNetworks(TunnelRoutes(cfg)); got != "0.0.0.0/1,128.0.0.0/1" {
			t.Errorf("routes = %q", got)
		}
	})

	t.Run("v6 default split", func(t *testing.T) {
		cfg := publicParsedConfig(t,
			"Address = 10.8.0.2/24, fd00:dead:beef:1::2/64",
			"AllowedIPs = ::/0")
		if got := publicNetworks(TunnelRoutes(cfg)); got != "::/1,8000::/1" {
			t.Errorf("routes = %q", got)
		}
	})

	t.Run("table off suppresses routes", func(t *testing.T) {
		cfg := publicParsedConfig(t, "Address = 10.8.0.2/24\nTable = off",
			"AllowedIPs = 0.0.0.0/0")
		if routes := TunnelRoutes(cfg); len(routes) != 0 {
			t.Errorf("routes = %q, want none", publicNetworks(routes))
		}
	})

	t.Run("numeric table and host prefix", func(t *testing.T) {
		cfg := publicParsedConfig(t, "Address = 10.8.0.2/24\nTable = 1234",
			"AllowedIPs = 192.0.2.2/32")
		routes := TunnelRoutes(cfg)
		if len(routes) != 1 {
			t.Fatalf("routes = %q, want one", publicNetworks(routes))
		}
		route := routes[0]
		if route.Network != "192.0.2.2/32" || !route.HasTable || route.Table != 1234 {
			t.Errorf("route = %+v", route)
		}
		step := routeStep(route, "awg0")
		want := RoutePath + " -T 1234 add -host 192.0.2.2 -link -iface awg0"
		if got := strings.Join(step.Argv, " "); got != want {
			t.Errorf("argv = %q, want %q", got, want)
		}
		if step.Undo == nil {
			t.Fatal("route step has no undo")
		}
		wantUndo := RoutePath + " -T 1234 delete -host 192.0.2.2 -link -iface awg0"
		if got := strings.Join(step.Undo.Argv, " "); got != wantUndo {
			t.Errorf("undo = %q, want %q", got, wantUndo)
		}
	})

	t.Run("deduplicated in file order", func(t *testing.T) {
		cfg := publicParsedConfig(t, "Address = 10.8.0.2/24",
			"AllowedIPs = 10.9.0.0/24, 0.0.0.0/0, 10.9.0.0/24")
		if got := publicNetworks(TunnelRoutes(cfg)); got != "10.9.0.0/24,0.0.0.0/1,128.0.0.0/1" {
			t.Errorf("routes = %q", got)
		}
	})

	t.Run("v4 and v6 split together", func(t *testing.T) {
		cfg := publicParsedConfig(t,
			"Address = 10.8.0.2/24, fd00:dead:beef:1::2/64",
			"AllowedIPs = 0.0.0.0/0, ::/0, 10.9.0.0/24, 10.9.0.0/24")
		if got := publicNetworks(TunnelRoutes(cfg)); got != "0.0.0.0/1,128.0.0.0/1,::/1,8000::/1,10.9.0.0/24" {
			t.Errorf("routes = %q", got)
		}
	})

	t.Run("deduplicated across peers", func(t *testing.T) {
		cfg := publicMultiPeerConfig(t,
			"AllowedIPs = 10.9.0.0/24",
			"AllowedIPs = 10.9.0.0/24, 0.0.0.0/0")
		if got := publicNetworks(TunnelRoutes(cfg)); got != "10.9.0.0/24,0.0.0.0/1,128.0.0.0/1" {
			t.Errorf("routes = %q", got)
		}
	})
}

func TestPublicEndpointDirectRoutes(t *testing.T) {
	t.Run("v4 endpoint inside AllowedIPs", func(t *testing.T) {
		cfg := publicParsedConfig(t, "Address = 10.8.0.2/24",
			"AllowedIPs = 0.0.0.0/0\nEndpoint = 198.51.100.7:51820")
		resolved := publicResolved(t, cfg)
		routes := EndpointDirectRoutes(resolved, "198.51.100.7", "192.0.2.1", "awg0")
		if len(routes) != 1 {
			t.Fatalf("routes = %d, want 1", len(routes))
		}
		route := routes[0]
		if route.Network != "198.51.100.7/32" || route.Gateway != "192.0.2.1" ||
			route.Interface != "awg0" || route.Kind != RouteHost {
			t.Errorf("route = %+v", route)
		}
		step := routeStep(route, "awg0")
		want := RoutePath + " add -host 198.51.100.7 192.0.2.1"
		if got := strings.Join(step.Argv, " "); got != want {
			t.Errorf("argv = %q, want %q", got, want)
		}
	})

	t.Run("endpoint outside AllowedIPs", func(t *testing.T) {
		cfg := publicParsedConfig(t, "Address = 10.8.0.2/24",
			"AllowedIPs = 10.9.0.0/24\nEndpoint = 198.51.100.7:51820")
		resolved := publicResolved(t, cfg)
		if routes := EndpointDirectRoutes(resolved, "198.51.100.7", "192.0.2.1", "awg0"); len(routes) != 0 {
			t.Errorf("routes = %q, want none", publicNetworks(routes))
		}
	})

	t.Run("endpoint inside another peer's AllowedIPs", func(t *testing.T) {
		cfg := publicMultiPeerConfig(t,
			"AllowedIPs = 10.9.0.0/24\nEndpoint = 198.51.100.7:51820",
			"AllowedIPs = 0.0.0.0/0\nEndpoint = 198.51.100.9:51820")
		resolved := publicResolved(t, cfg)
		for _, address := range []string{"198.51.100.7", "198.51.100.9"} {
			routes := EndpointDirectRoutes(resolved, address, "192.0.2.1", "awg0")
			if len(routes) != 1 || routes[0].Network != address+"/32" {
				t.Errorf("endpoint %s through peer union got %q, want %s/32",
					address, publicNetworks(routes), address)
			}
		}
	})

	t.Run("IPv6 endpoint canonicalised in the host route", func(t *testing.T) {
		cfg := publicParsedConfig(t,
			"Address = 10.8.0.2/24, fd00:dead:beef:1::2/64",
			"AllowedIPs = ::/0\nEndpoint = [fd00:dead:beef:0:0:0:0:7]:51820")
		resolved := publicResolved(t, cfg)
		routes := EndpointDirectRoutes(resolved,
			"fd00:dead:beef:0:0:0:0:7", "fe80::1", "awg0")
		if len(routes) != 1 {
			t.Fatalf("routes = %d, want 1", len(routes))
		}
		if routes[0].Network != "fd00:dead:beef::7/128" || routes[0].Family != 6 {
			t.Errorf("route = %+v, want canonical fd00:dead:beef::7/128", routes[0])
		}
		step := routeStep(routes[0], "awg0")
		want := RoutePath + " add -inet6 -host fd00:dead:beef::7 fe80::1"
		if got := strings.Join(step.Argv, " "); got != want {
			t.Errorf("argv = %q, want %q", got, want)
		}
	})
}

func TestPublicResolveEndpointsIPv6(t *testing.T) {
	cfg := publicParsedConfig(t,
		"Address = 10.8.0.2/24, fd00:dead:beef:1::2/64",
		"AllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = [fd00:dead:beef::7]:51820")
	resolved := publicResolved(t, cfg)
	if len(resolved) != 1 {
		t.Fatalf("resolved = %d, want 1", len(resolved))
	}
	if resolved[0].IP != "fd00:dead:beef::7" || resolved[0].Port != 51820 {
		t.Errorf("resolved = %+v, want fd00:dead:beef::7:51820", resolved[0])
	}
	if families := PreferredFamilies(cfg); len(families) != 2 || families[0] != 4 || families[1] != 6 {
		t.Errorf("PreferredFamilies = %v, want [4 6]", families)
	}
}

func TestPublicResolveEndpointsCanonicalisesIPv6Literals(t *testing.T) {
	for _, endpoint := range []string{
		"[2001:0DB8:0:0::1]:51820",
		"[2001:0db8:0000:0000:0000:0000:0000:0001]:51820",
	} {
		t.Run(endpoint, func(t *testing.T) {
			cfg := publicParsedConfig(t,
				"Address = 10.8.0.2/24, fd00:dead:beef:1::2/64",
				"AllowedIPs = ::/0\nEndpoint = "+endpoint)
			resolved := publicResolved(t, cfg)
			if len(resolved) != 1 {
				t.Fatalf("resolved = %d, want 1", len(resolved))
			}
			if resolved[0].IP != "2001:db8::1" || resolved[0].Port != 51820 {
				t.Errorf("resolved = %+v, want canonical 2001:db8::1", resolved[0])
			}
		})
	}
}

func TestPublicTunnelMTU(t *testing.T) {
	cases := []struct {
		underlay int
		want     int
	}{
		{1500, 1420},
		{1600, 1520},
		{1300, 1280},
		{1280, 1280},
	}
	for _, tc := range cases {
		if got := TunnelMTU(tc.underlay); got != tc.want {
			t.Errorf("TunnelMTU(%d) = %d, want %d", tc.underlay, got, tc.want)
		}
	}
	if got := FallbackMTU(); got != 1420 {
		t.Errorf("FallbackMTU() = %d, want 1420", got)
	}
}

type publicFakeSys struct{ execErr error }

func (f publicFakeSys) Exec(_ context.Context, _ awgsys.ExecOpts) (string, string, int, error) {
	return "", "", 0, f.execErr
}
func (publicFakeSys) Stat(string) (os.FileInfo, error)            { return nil, os.ErrNotExist }
func (publicFakeSys) Lstat(string) (os.FileInfo, error)           { return nil, os.ErrNotExist }
func (publicFakeSys) ReadFile(string) ([]byte, error)             { return nil, os.ErrNotExist }
func (publicFakeSys) WriteFile(string, []byte, os.FileMode) error { return nil }
func (publicFakeSys) CreateExclusive(string, []byte, os.FileMode) error {
	return nil
}
func (publicFakeSys) Remove(string) error  { return nil }
func (publicFakeSys) Getenv(string) string { return "" }
func (publicFakeSys) StartDetached([]string) (int, error) {
	return 0, nil
}
func (publicFakeSys) Terminate(int) error { return nil }
func (publicFakeSys) OpenStream([]string) (awgsys.LineStream, error) {
	return emptyStream{}, nil
}

type emptyStream struct{}

func (emptyStream) Next() (string, bool) { return "", false }
func (emptyStream) Close() error         { return nil }

func TestPublicProbeTimeoutClassification(t *testing.T) {
	code, stdout, stderr := run(publicFakeSys{execErr: awgsys.ErrTimeout},
		[]string{"/sbin/ifconfig", "-a"}, nil, nil, time.Second)
	if code != 127 || stdout != "" {
		t.Fatalf("timeout result = (%d, %q), want (127, \"\")", code, stdout)
	}
	if stderr != "/sbin/ifconfig: timed out after 1s" {
		t.Errorf("timeout stderr = %q", stderr)
	}

	code, _, stderr = run(publicFakeSys{execErr: errors.New("boom")},
		[]string{"/sbin/ifconfig", "-a"}, nil, nil, time.Second)
	if code != 127 || stderr != "/sbin/ifconfig: boom" {
		t.Errorf("failure result = (%d, %q), want (127, %q)", code, stderr, "/sbin/ifconfig: boom")
	}
}

func TestPublicProbeTimeoutIsNotAbsent(t *testing.T) {
	sys := publicFakeSys{execErr: awgsys.ErrTimeout}

	if _, err := ListInterfaces(sys); err == nil {
		t.Fatal("ListInterfaces hid the probe timeout")
	} else {
		var refusal *Error
		if !errors.As(err, &refusal) || refusal.ExitCode != ExitPrecondition {
			t.Fatalf("ListInterfaces error = %v, want an ExitPrecondition refusal", err)
		}
		if !strings.Contains(refusal.Message, "timed out") {
			t.Errorf("ListInterfaces message = %q, want a timeout", refusal.Message)
		}
	}

	text, ok, err := InspectInterface(sys, "awg0")
	if ok || text != "" {
		t.Errorf("InspectInterface returned (%q, %v) on timeout, want absent only with an error", text, ok)
	}
	if err == nil {
		t.Fatal("InspectInterface reported a timed-out probe as merely absent")
	}
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.ExitCode != ExitPrecondition {
		t.Fatalf("InspectInterface error = %v, want an ExitPrecondition refusal", err)
	}
	if !strings.Contains(refusal.Message, "awg0") || !strings.Contains(refusal.Message, "timed out") {
		t.Errorf("InspectInterface message = %q, want interface and timeout named", refusal.Message)
	}
}

func TestPublicReexecDecisionOnlyForNonRootPermissionRefusal(t *testing.T) {
	old := effectiveUID
	t.Cleanup(func() { effectiveUID = old })

	effectiveUID = func() int { return 1000 }
	var errBuf bytes.Buffer
	permErr := refuse(ExitConfig, "/etc/awg.conf: permission denied")
	code, done := maybeReexecForConfigError(publicFakeSys{}, []string{"up", "awg0"}, permErr, &errBuf)
	if !done || code != ExitPrecondition {
		t.Fatalf("non-root permission refusal = (%d, %v), want (%d, true)", code, done, ExitPrecondition)
	}
	if !strings.Contains(errBuf.String(), "doas") {
		t.Errorf("stderr does not name doas: %q", errBuf.String())
	}

	effectiveUID = func() int { return 0 }
	errBuf.Reset()
	code, done = maybeReexecForConfigError(publicFakeSys{}, []string{"up", "awg0"}, permErr, &errBuf)
	if done || code != 0 || errBuf.Len() != 0 {
		t.Errorf("root permission refusal = (%d, %v, %q), want unchanged refusal", code, done, errBuf.String())
	}

	effectiveUID = func() int { return 1000 }
	otherErr := refuse(ExitConfig, "/etc/awg.conf: not a regular file")
	errBuf.Reset()
	code, done = maybeReexecForConfigError(publicFakeSys{}, []string{"up", "awg0"}, otherErr, &errBuf)
	if done || code != 0 || errBuf.Len() != 0 {
		t.Errorf("non-permission refusal = (%d, %v, %q), want no re-exec", code, done, errBuf.String())
	}
}

type publicStubResolver struct {
	ips []net.IPAddr
	err error
	got []string
}

func (r *publicStubResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	r.got = append(r.got, host)
	return r.ips, r.err
}

func TestPublicRouteRemovalsResolveHostnameOnce(t *testing.T) {
	cfg := publicParsedConfig(t, "Address = 10.8.0.2/24",
		"AllowedIPs = 0.0.0.0/0\nEndpoint = vpn.example.org:51820")

	resolver := &publicStubResolver{ips: []net.IPAddr{{IP: net.ParseIP("198.51.100.7")}}}
	var errBuf bytes.Buffer
	runner := &Runner{Sys: publicFakeSys{}, Err: &errBuf, Resolver: resolver}
	removals := runner.routeRemovals(cfg, "awg0")
	if len(resolver.got) != 1 || resolver.got[0] != "vpn.example.org" {
		t.Errorf("resolver saw %v, want one lookup of vpn.example.org", resolver.got)
	}
	foundHost := false
	for _, removal := range removals {
		if strings.Join(removal.argv, " ") == RoutePath+" delete -host 198.51.100.7" {
			foundHost = true
		}
	}
	if !foundHost {
		var got []string
		for _, removal := range removals {
			got = append(got, strings.Join(removal.argv, " "))
		}
		t.Errorf("removals = %q, want a gateway-less host route delete for 198.51.100.7", got)
	}
	if errBuf.Len() != 0 {
		t.Errorf("unexpected warnings: %q", errBuf.String())
	}

	failed := &publicStubResolver{err: &net.DNSError{
		Err: "no such host", Name: "vpn.example.org", IsNotFound: true}}
	errBuf.Reset()
	runner = &Runner{Sys: publicFakeSys{}, Err: &errBuf, Resolver: failed}
	removals = runner.routeRemovals(cfg, "awg0")
	warning := errBuf.String()
	for _, needle := range []string{"vpn.example.org", "stale host route"} {
		if !strings.Contains(warning, needle) {
			t.Errorf("warning %q does not contain %q", warning, needle)
		}
	}
	if len(removals) == 0 {
		t.Error("the AllowedIPs tunnel routes were not planned after a DNS failure")
	}
	for _, removal := range removals {
		if strings.Contains(removal.description, "host route for endpoint") {
			t.Errorf("a host route was deleted despite unresolved DNS: %v", removal)
		}
	}
}

// TestPublicTableOffRouteSteps pins that Table = off installs no route at all:
// the plan carries no endpoint route lookup, host route or route monitor, and
// `down` removes no endpoint host route.
func TestPublicTableOffRouteSteps(t *testing.T) {
	cfg := publicParsedConfig(t,
		"Address = 10.8.0.2/24\nTable = off",
		"AllowedIPs = 0.0.0.0/0\nEndpoint = 203.0.113.10:51820")
	peers := []ResolvedPeer{{Peer: cfg.Peers[0], IP: "203.0.113.10", Port: 51820}}

	for _, step := range planApply(cfg, peers, "awg0") {
		if step.Operation == OperationRouteMonitor {
			t.Errorf("Table = off planned a route monitor: %s", step.Description)
		}
		if len(step.Argv) > 0 && (step.Argv[0] == RoutePath ||
			strings.Contains(step.Description, "route")) {
			t.Errorf("Table = off planned a route step: %s %v", step.Description, step.Argv)
		}
		if strings.HasPrefix(step.Description, "read route to endpoint") {
			t.Errorf("Table = off planned an endpoint route lookup: %s", step.Description)
		}
	}

	var runner Runner
	if removals := runner.routeRemovals(cfg, "awg0"); len(removals) != 0 {
		t.Errorf("Table = off planned %d route removal(s): %+v", len(removals), removals)
	}
}

type publicScriptedSys struct {
	publicFakeSys
	argvs [][]string
}

func (s *publicScriptedSys) Exec(_ context.Context, opts awgsys.ExecOpts) (string, string, int, error) {
	s.argvs = append(s.argvs, append([]string(nil), opts.Argv...))
	if len(opts.Argv) >= 2 && opts.Argv[0] == RoutePath && opts.Argv[1] == "-n" {
		return "", "no route to host", 1, nil
	}
	return "", "", 0, nil
}

// TestPublicRolledBackApplyReturnsExitApply pins the exit class of a failed run
// that undid what it had created: the exit status is ExitApply (6), not the
// no-mutation ExitPrecondition (5), even when the failing step is a refusal.
func TestPublicRolledBackApplyReturnsExitApply(t *testing.T) {
	sys := &publicScriptedSys{}
	var out, errBuf bytes.Buffer
	runner := &Runner{Sys: sys, Out: &out, Err: &errBuf}
	plan := Plan{
		&Step{
			Description: "create interface awg0",
			Argv:        []string{IfconfigPath, "awg0", "create"},
			Undo:        &Undo{Action: UndoExec, Argv: []string{IfconfigPath, "awg0", "destroy"}},
		},
		&Step{
			Description: "read route to endpoint 203.0.113.10",
			Argv:        []string{RoutePath, "-n", "get", "203.0.113.10"},
			Payload:     map[string]any{PayloadEndpoint: "203.0.113.10"},
		},
	}
	code := runner.Execute(plan)
	if code != ExitApply {
		t.Fatalf("Execute = %d, want %d (ExitApply, not ExitPrecondition %d); stderr:\n%s",
			code, ExitApply, ExitPrecondition, errBuf.String())
	}
	foundUndo := false
	for _, argv := range sys.argvs {
		if strings.Join(argv, " ") == IfconfigPath+" awg0 destroy" {
			foundUndo = true
		}
	}
	if !foundUndo {
		t.Errorf("the created interface was not undone: %v", sys.argvs)
	}
}
