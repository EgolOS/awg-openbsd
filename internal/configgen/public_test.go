// SPDX-License-Identifier: ISC

package configgen

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

func publicKey(seed byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{seed}, 32))
}

func publicArgs() *ParamsArgs {
	return &ParamsArgs{
		Profile:   "minimal",
		Name:      "awgpub",
		Interface: "awg0",
		Port:      51823,
		Endpoint:  "vpn.example.org:51823",
		PathMTU:   1480,
		Subnet:    []string{"192.0.2.0/24"},
		DNS:       []string{"192.0.2.1"},
		Seed:      "public-test-seed",
		PeerName:  "client",
	}
}

func publicCaptureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	runErr := fn()
	closeErr := w.Close()
	os.Stdout = old
	drained := make(chan []byte, 1)
	go func() {
		data, _ := io.ReadAll(r)
		r.Close()
		drained <- data
	}()
	out := <-drained
	if closeErr != nil {
		t.Fatalf("close stdout pipe: %v", closeErr)
	}
	return string(out), runErr
}

func TestPublicDualStackAndTunnelFamilyRefusals(t *testing.T) {
	t.Run("dual-stack without IPv6 subnet", func(t *testing.T) {
		args := publicArgs()
		args.DualStack = true
		if _, err := NewParams(args); err == nil ||
			!strings.Contains(err.Error(), "--dual-stack needs an IPv6 tunnel subnet") {
			t.Fatalf("NewParams = %v, want IPv6-subnet refusal", err)
		}
	})

	t.Run("dual-stack with IPv4 and IPv6 subnets", func(t *testing.T) {
		args := publicArgs()
		args.DualStack = true
		args.Subnet = []string{"192.0.2.0/24", "fd00:dead:beef:1::/64"}
		p, err := NewParams(args)
		if err != nil {
			t.Fatalf("NewParams: %v", err)
		}
		if !p.DualStack {
			t.Error("DualStack = false, want true")
		}
	})

	t.Run("reserved unspecified subnet", func(t *testing.T) {
		args := publicArgs()
		args.Subnet = []string{"0.0.0.0/0"}
		if _, err := NewParams(args); err == nil ||
			!strings.Contains(err.Error(), "reserved subnet") {
			t.Fatalf("NewParams = %v, want reserved-subnet refusal", err)
		}
	})
}

func TestPublicDNSNoneRequiresSplitProfile(t *testing.T) {
	t.Run("full tunnel refused", func(t *testing.T) {
		args := publicArgs()
		args.NoDNS = true
		args.DNS = nil
		if _, err := NewParams(args); err == nil ||
			!strings.Contains(err.Error(), "--dns none is only valid for a split profile") {
			t.Fatalf("NewParams = %v, want split-profile refusal", err)
		}
	})

	t.Run("split tunnel accepted", func(t *testing.T) {
		args := publicArgs()
		args.NoDNS = true
		args.DNS = nil
		args.AllowedIPs = []string{"192.0.2.0/24"}
		p, err := NewParams(args)
		if err != nil {
			t.Fatalf("NewParams: %v", err)
		}
		if !p.DNSNone || p.DNSLine != "" {
			t.Errorf("DNSNone = %v, DNSLine = %q; want none and empty", p.DNSNone, p.DNSLine)
		}
	})
}

func TestPublicI1TemplateValidation(t *testing.T) {
	t.Run("default 3.1-full template accepted", func(t *testing.T) {
		args := publicArgs()
		args.Profile = "3.1-full"
		if _, err := NewParams(args); err != nil {
			t.Fatalf("NewParams: %v", err)
		}
	})

	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"unknown tag", "<q 4>", "unknown tag"},
		{"empty template", "", "empty packet template"},
		{"odd hex payload", "<b 0x0>", "even number of hex digits"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := publicArgs()
			args.Profile = "3.1-full"
			value := tc.value
			args.I1 = &value
			if _, err := NewParams(args); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewParams = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestPublicAllocatorRefusesDuplicateAndReservedPeerAddress(t *testing.T) {
	p, err := NewParams(publicArgs())
	if err != nil {
		t.Fatalf("NewParams: %v", err)
	}
	// The server takes the first host address of 192.0.2.0/24 (192.0.2.1);
	// asking for the same address for the peer is a duplicate.
	if _, err := BuildKeys(p, NewKeySource("public-test-seed"), "client",
		"192.0.2.1", 0, "", true); err == nil ||
		!strings.Contains(err.Error(), "duplicate address") {
		t.Fatalf("BuildKeys = %v, want duplicate-address refusal", err)
	}

	p, err = NewParams(publicArgs())
	if err != nil {
		t.Fatalf("NewParams: %v", err)
	}
	if _, err := BuildKeys(p, NewKeySource("public-test-seed"), "client",
		"192.0.2.0", 0, "", true); err == nil ||
		!strings.Contains(err.Error(), "network address") {
		t.Fatalf("BuildKeys = %v, want reserved-address refusal", err)
	}
}

func TestPublicGenerateAndCheck(t *testing.T) {
	outdir := t.TempDir()
	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(publicArgs(), outdir)
	}); err != nil {
		t.Fatalf("CmdNew: %v", err)
	}

	// A second generation into the same directory refuses to overwrite the
	// existing peer config and manifest.
	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(publicArgs(), outdir)
	}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second CmdNew = %v, want already-exists refusal", err)
	}

	clientPath := filepath.Join(outdir, "awgpub.client.conf")
	_, err := publicCaptureStdout(t, func() error {
		code, checkErr := CmdCheck(clientPath, "", false)
		if checkErr != nil {
			return checkErr
		}
		if code != 0 {
			return errCheckFailed("generated client config was rejected by check")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("CmdCheck valid: %v", err)
	}

	badPath := filepath.Join(outdir, "awgpub.bad.conf")
	bad := "[Interface]\nPrivateKey = " + publicKey(0x11) +
		"\nAddress = 192.0.2.2/24\nMTU = 99999\n\n[Peer]\nPublicKey = " +
		publicKey(0x22) + "\nAllowedIPs = 0.0.0.0/0\n"
	if err := os.WriteFile(badPath, []byte(bad), 0o600); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	_, err = publicCaptureStdout(t, func() error {
		code, checkErr := CmdCheck(badPath, "", false)
		if checkErr != nil {
			return checkErr
		}
		if code == 0 {
			return errCheckFailed("check accepted a config with an unknown field")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("CmdCheck invalid: %v", err)
	}
}

type publicCheckError string

func (e publicCheckError) Error() string { return string(e) }

func errCheckFailed(msg string) error { return publicCheckError(msg) }

func TestPublicRefusesUnsafeNamesAndValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ParamsArgs)
		want   string
	}{
		{"tunnel traversal", func(a *ParamsArgs) { a.Name = "../escape" }, "tunnel name"},
		{"tunnel separator", func(a *ParamsArgs) { a.Name = "a/b" }, "tunnel name"},
		{"tunnel dot", func(a *ParamsArgs) { a.Name = ".." }, "tunnel name"},
		{"peer traversal", func(a *ParamsArgs) { a.PeerName = "../escape" }, "peer name"},
		{"peer reserved server", func(a *ParamsArgs) { a.PeerName = "server" }, "reserved"},
		{"peer reserved manifest", func(a *ParamsArgs) { a.PeerName = "manifest" }, "reserved"},
		{"peer reserved commands", func(a *ParamsArgs) { a.PeerName = "server-commands" }, "reserved"},
		{"peer reserved pf", func(a *ParamsArgs) { a.PeerName = "pf" }, "reserved"},
		{"interface injection", func(a *ParamsArgs) { a.Interface = "awg0; id" }, "interface name"},
		{"interface traversal", func(a *ParamsArgs) { a.Interface = "../awg0" }, "interface name"},
		{"invalid allowed ips", func(a *ParamsArgs) { a.AllowedIPs = []string{"not-a-cidr"} }, "--allowed-ips"},
		{"I1 newline", func(a *ParamsArgs) {
			a.Profile = "3.1-full"
			value := "x\nInjected = 1"
			a.I1 = &value
		}, "control character"},
		{"I1 NUL", func(a *ParamsArgs) {
			a.Profile = "3.1-full"
			value := "x\x00y"
			a.I1 = &value
		}, "control character"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := publicArgs()
			tc.mutate(args)
			if _, err := NewParams(args); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewParams = %v, want error containing %q", err, tc.want)
			}
		})
	}

	for _, name := range []string{"../escape", "sub/file", "/etc/passwd", "..", "."} {
		if _, err := safeOutputPath("/gen", name); err == nil {
			t.Errorf("safeOutputPath accepted %q", name)
		}
	}
}

func TestPublicSubnetFamilyRules(t *testing.T) {
	t.Run("IPv6-only subnet refused", func(t *testing.T) {
		args := publicArgs()
		args.Subnet = []string{"fd00::/64"}
		if _, err := NewParams(args); err == nil || !strings.Contains(err.Error(), "IPv6-only") {
			t.Fatalf("NewParams = %v, want IPv6-only refusal", err)
		}
	})

	t.Run("dual-stack IPv6-only subnet refused", func(t *testing.T) {
		args := publicArgs()
		args.Subnet = []string{"fd00::/64"}
		args.DualStack = true
		if _, err := NewParams(args); err == nil || !strings.Contains(err.Error(), "IPv6-only") {
			t.Fatalf("NewParams = %v, want IPv6-only refusal", err)
		}
	})

	t.Run("dual-stack needs exactly one subnet per family", func(t *testing.T) {
		for _, subnets := range [][]string{
			{"192.0.2.0/24", "198.51.100.0/24", "fd00::/64"},
			{"192.0.2.0/24", "fd00::/64", "fd00:dead:beef:2::/64"},
		} {
			args := publicArgs()
			args.Subnet = subnets
			args.DualStack = true
			if _, err := NewParams(args); err == nil || !strings.Contains(err.Error(), "exactly one IPv4") {
				t.Fatalf("NewParams(%v) = %v, want family-count refusal", subnets, err)
			}
		}
	})
}

func TestPublicEndpointValidation(t *testing.T) {
	for _, endpoint := range []string{
		"bad host:51820", "[::::]:80999", "vpn.example.com:0", "",
	} {
		args := publicArgs()
		args.Endpoint = endpoint
		if _, err := NewParams(args); err == nil {
			t.Errorf("endpoint %q was accepted", endpoint)
		}
	}

	cases := map[string]string{
		"10.0.0.1":              "10.0.0.1:51823",
		"10.0.0.1:51999":        "10.0.0.1:51999",
		"[fd00::5]":             "[fd00::5]:51823",
		"[fd00::5]:1234":        "[fd00::5]:1234",
		"fd00::6":               "[fd00::6]:51823",
		"vpn.example.org":       "vpn.example.org:51823",
		"vpn.example.org:51999": "vpn.example.org:51999",
	}
	for endpoint, want := range cases {
		args := publicArgs()
		args.Endpoint = endpoint
		p, err := NewParams(args)
		if err != nil {
			t.Fatalf("endpoint %q: %v", endpoint, err)
		}
		if p.Endpoint != want {
			t.Errorf("endpoint %q normalised to %q, want %q", endpoint, p.Endpoint, want)
		}
	}

	parsed, err := awgconf.ParseEndpoint("[fd00::5]:1234", 0, "Endpoint")
	if err != nil {
		t.Fatalf("ParseEndpoint: %v", err)
	}
	if parsed.Host != "fd00::5" || parsed.Port != 1234 || !parsed.Literal || parsed.Family != 6 {
		t.Errorf("ParseEndpoint = %+v", parsed)
	}
}

func TestPublicPeerRefusesDuplicateAndExistingFile(t *testing.T) {
	outdir := t.TempDir()
	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(publicArgs(), outdir)
	}); err != nil {
		t.Fatalf("CmdNew: %v", err)
	}
	manifestPath := filepath.Join(outdir, "awgpub.manifest.json")
	clientPath := filepath.Join(outdir, "awgpub.client.conf")
	before, err := os.ReadFile(clientPath)
	if err != nil {
		t.Fatalf("read client: %v", err)
	}

	if _, err := publicCaptureStdout(t, func() error {
		return CmdPeer(manifestPath, "client", "", "", "second")
	}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate CmdPeer = %v, want already-exists refusal", err)
	}
	after, err := os.ReadFile(clientPath)
	if err != nil {
		t.Fatalf("read client after refusal: %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("duplicate peer changed the existing client file")
	}

	// An existing file not recorded in the manifest must not be overwritten.
	planted := "existing bytes that must survive\n"
	plantedPath := filepath.Join(outdir, "awgpub.laptop.conf")
	if err := os.WriteFile(plantedPath, []byte(planted), 0o600); err != nil {
		t.Fatalf("write planted file: %v", err)
	}
	if _, err := publicCaptureStdout(t, func() error {
		return CmdPeer(manifestPath, "laptop", "", "", "second")
	}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing-file CmdPeer = %v, want already-exists refusal", err)
	}
	got, err := os.ReadFile(plantedPath)
	if err != nil {
		t.Fatalf("read planted file: %v", err)
	}
	if string(got) != planted {
		t.Fatalf("existing client file changed to %q", string(got))
	}
}

func TestPublicDottedTunnelAndKeepaliveRoundTrip(t *testing.T) {
	outdir := t.TempDir()
	args := publicArgs()
	args.Name = "vpn.prod"
	args.Profile = "3.1-full"
	args.Keepalive = "30-40"
	args.PeerName = "phone"
	args.Seed = "round-trip"

	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(args, outdir)
	}); err != nil {
		t.Fatalf("CmdNew: %v", err)
	}
	manifestPath := filepath.Join(outdir, "vpn.prod.manifest.json")
	manifestText, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(manifestText, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if got, _ := manifest["keepalive"].(string); got != "30-40" {
		t.Fatalf("manifest keepalive = %q, want 30-40", got)
	}

	if _, err := publicCaptureStdout(t, func() error {
		return CmdPeer(manifestPath, "laptop", "", "", "round-trip-2")
	}); err != nil {
		t.Fatalf("CmdPeer: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outdir, "vpn.laptop.conf")); err == nil {
		t.Fatal("dotted tunnel name was split at the first dot")
	}
	client, err := os.ReadFile(filepath.Join(outdir, "vpn.prod.laptop.conf"))
	if err != nil {
		t.Fatalf("read peer client: %v", err)
	}
	if !strings.Contains(string(client), "PersistentKeepalive = 30\n") {
		t.Fatalf("peer lost explicit keepalive 30-40:\n%s", client)
	}
	if strings.Contains(string(client), "<generated>") {
		t.Fatal("peer client carries the <generated> sentinel")
	}

	entries, err := os.ReadDir(outdir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".conf") || strings.HasSuffix(entry.Name(), ".pf.conf") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(outdir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if strings.Contains(string(data), "<generated>") {
			t.Errorf("%s carries the <generated> sentinel", entry.Name())
		}
	}
}

func publicCheckReport(t *testing.T, filePath string) (int, map[string]any) {
	t.Helper()
	var code int
	stdout, err := publicCaptureStdout(t, func() error {
		var checkErr error
		code, checkErr = CmdCheck(filePath, "", true)
		return checkErr
	})
	if err != nil {
		t.Fatalf("CmdCheck %s: %v", filePath, err)
	}
	var report map[string]any
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("CmdCheck %s did not print JSON: %v\n%s", filePath, err, stdout)
	}
	return code, report
}

func TestPublicCheckRejectsInvalidRawScalarFields(t *testing.T) {
	key := publicKey(0xAA)
	base := "[Interface]\nPrivateKey = " + key +
		"\nAddress = 192.0.2.2/24\nDNS = 192.0.2.1\nMTU = 1400\n" +
		"ListenPort = 51823\nJc = 4\nJmin = 10\nJmax = 50\nS1 = 26\n" +
		"S2 = 33\nH1 = 1737146616\nH2 = 705704376\nH3 = 391058102\n" +
		"H4 = 2103979647\n\n[Peer]\nPublicKey = " + key +
		"\nEndpoint = vpn.example.org:51823\nAllowedIPs = 0.0.0.0/0\n" +
		"PersistentKeepalive = 25\n"

	outdir := t.TempDir()
	validPath := filepath.Join(outdir, "valid.conf")
	if err := os.WriteFile(validPath, []byte(base), 0o600); err != nil {
		t.Fatalf("write valid config: %v", err)
	}
	if code, report := publicCheckReport(t, validPath); code != 0 || report["valid"] != true {
		t.Fatalf("valid config rejected: code %d report %v", code, report)
	}

	cases := []struct {
		name  string
		old   string
		new   string
		field string
	}{
		{"listen port", "ListenPort = 51823", "ListenPort = nope", "ListenPort"},
		{"mtu", "MTU = 1400", "MTU = nope", "MTU"},
		{"mtu out of range", "MTU = 1400", "MTU = 100", "MTU"},
		{"public key", "PublicKey = " + key, "PublicKey = notakey", "PublicKey"},
		{"endpoint", "Endpoint = vpn.example.org:51823", "Endpoint = bad", "Endpoint"},
		{"allowed ips", "AllowedIPs = 0.0.0.0/0", "AllowedIPs = not-a-cidr", "AllowedIPs"},
		{"keepalive", "PersistentKeepalive = 25", "PersistentKeepalive = nope", "PersistentKeepalive"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(outdir, strings.ReplaceAll(tc.name, " ", "-")+".conf")
			if err := os.WriteFile(path, []byte(strings.Replace(base, tc.old, tc.new, 1)), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			code, report := publicCheckReport(t, path)
			if code == 0 || report["valid"] != false {
				t.Fatalf("check accepted invalid %s: %v", tc.field, report)
			}
			invalid, _ := report["invalid_fields"].([]any)
			found := false
			for _, item := range invalid {
				if strings.Contains(item.(string), tc.field) {
					found = true
				}
			}
			if !found {
				t.Fatalf("invalid_fields %v does not mention %s", invalid, tc.field)
			}
		})
	}
}

// publicCall runs fn and turns a panic into an error, so a malformed manifest
// is reported as a failed assertion rather than aborting the test binary.
func publicCall(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn()
}

func TestPublicMTUBoundsAndTrailerBudget(t *testing.T) {
	for _, mtu := range []int{575, 9001} {
		args := publicArgs()
		value := mtu
		args.MTU = &value
		if _, err := NewParams(args); err == nil ||
			!strings.Contains(err.Error(), "MTU must be 576..9000") {
			t.Errorf("explicit MTU %d: err = %v, want the 576..9000 refusal", mtu, err)
		}
	}
	for _, mtu := range []int{576, 9000} {
		args := publicArgs()
		value := mtu
		args.MTU = &value
		if _, err := NewParams(args); err != nil {
			t.Errorf("explicit MTU %d refused: %v", mtu, err)
		}
	}
	args := publicArgs()
	args.TrailerBudget = -1
	if _, err := NewParams(args); err == nil {
		t.Error("negative --trailer-budget was accepted")
	}

	// An existing output directory keeps its mode: creating the tunnel must not
	// chmod a directory the operator already set up.
	parent := t.TempDir()
	outdir := filepath.Join(parent, "existing")
	if err := os.Mkdir(outdir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Chmod(outdir, 0o755); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(publicArgs(), outdir)
	}); err != nil {
		t.Fatalf("CmdNew into existing dir: %v", err)
	}
	info, err := os.Stat(outdir)
	if err != nil {
		t.Fatalf("stat output dir: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("existing output dir mode = %04o, want 0755", info.Mode().Perm())
	}
}

func TestPublicManifestPeerInjectionRefused(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(peer map[string]any, originalKey string)
		want   string
	}{
		{
			name: "public_key newline",
			mutate: func(peer map[string]any, originalKey string) {
				peer["public_key"] = originalKey + "\ntouch /tmp/awg-pwned\n"
			},
			want: "public_key",
		},
		{
			name: "allowed_ip newline",
			mutate: func(peer map[string]any, originalKey string) {
				peer["allowed_ip"] = "203.0.113.5/32\ntouch /tmp/awg-pwned\n"
			},
			want: "allowed_ip",
		},
		{
			name: "allowed_ip not a prefix",
			mutate: func(peer map[string]any, originalKey string) {
				peer["allowed_ip"] = "203.0.113.5"
			},
			want: "allowed_ip",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := publicCaptureStdout(t, func() error {
				return CmdNew(publicArgs(), dir)
			}); err != nil {
				t.Fatalf("CmdNew: %v", err)
			}
			manifestPath := filepath.Join(dir, "awgpub.manifest.json")
			raw, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatalf("read manifest: %v", err)
			}
			var manifest map[string]any
			if err := json.Unmarshal(raw, &manifest); err != nil {
				t.Fatalf("parse manifest: %v", err)
			}
			peers := manifest["peers"].([]any)
			peer := peers[0].(map[string]any)
			originalKey := peer["public_key"].(string)
			tc.mutate(peer, originalKey)
			edited, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				t.Fatalf("marshal manifest: %v", err)
			}
			edited = append(edited, '\n')
			if err := os.WriteFile(manifestPath, edited, 0o600); err != nil {
				t.Fatalf("write manifest: %v", err)
			}

			cmdErr := publicCall(func() error {
				return CmdPeer(manifestPath, "phone2", "", dir, "injection-seed")
			})
			if cmdErr == nil || !strings.Contains(cmdErr.Error(), tc.want) {
				t.Fatalf("CmdPeer = %v, want a refusal mentioning %q", cmdErr, tc.want)
			}
			if strings.Contains(cmdErr.Error(), "panic:") {
				t.Fatalf("CmdPeer panicked: %v", cmdErr)
			}
			after, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatalf("re-read manifest: %v", err)
			}
			if string(after) != string(edited) {
				t.Fatal("manifest was rewritten despite the refusal")
			}
			if _, err := os.Stat(filepath.Join(dir, "awgpub.phone2.conf")); err == nil {
				t.Fatal("client config was written despite the refusal")
			}
		})
	}
}

func TestPublicServerCommandsQuoting(t *testing.T) {
	if got := quoteArg("awg0"); got != "awg0" {
		t.Errorf("quoteArg(awg0) = %q, want it unchanged", got)
	}
	if got := quoteArg("x; id"); got != "'x; id'" {
		t.Errorf("quoteArg metachar = %q, want single-quoted", got)
	}
	if got := quoteArg("it's"); got != "'it'\\''s'" {
		t.Errorf("quoteArg single quote = %q", got)
	}

	args := publicArgs()
	args.Profile = "3.1-full"
	value := "x;$(id)"
	args.I1 = &value
	outdir := t.TempDir()
	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(args, outdir)
	}); err != nil {
		t.Fatalf("CmdNew: %v", err)
	}
	script, err := os.ReadFile(filepath.Join(outdir, "awgpub.server-commands.sh"))
	if err != nil {
		t.Fatalf("read server commands: %v", err)
	}
	if !strings.Contains(string(script), "'x;$(id)'") {
		t.Fatalf("server-commands.sh did not quote the metachar I1 value:\n%s", script)
	}
}

func TestPublicManifestMalformedRefusals(t *testing.T) {
	dir := t.TempDir()
	if _, err := publicCaptureStdout(t, func() error {
		return CmdNew(publicArgs(), dir)
	}); err != nil {
		t.Fatalf("CmdNew: %v", err)
	}
	clientPath := filepath.Join(dir, "awgpub.client.conf")

	cases := []struct {
		name string
		body string
		want string
	}{
		{"peers item not object", `{"peers":["x"]}`, "manifest: peers[0]: expected object"},
		{"server not object", `{"server":"x"}`, "manifest: server: expected object"},
		{"files missing path", `{"files":[{"name":"a"}]}`, "manifest: files[0].path: expected string"},
		{"fields value not string", `{"fields":{"K":1}}`, "manifest: fields.K: expected string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			badDir := t.TempDir()
			badManifest := filepath.Join(badDir, "bad.manifest.json")
			if err := os.WriteFile(badManifest, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("write manifest: %v", err)
			}

			peerErr := publicCall(func() error {
				return CmdPeer(badManifest, "laptop", "", badDir, "malformed-seed")
			})
			if peerErr == nil || !strings.Contains(peerErr.Error(), tc.want) {
				t.Fatalf("CmdPeer = %v, want an error containing %q", peerErr, tc.want)
			}
			if strings.Contains(peerErr.Error(), "panic:") {
				t.Fatalf("CmdPeer panicked: %v", peerErr)
			}

			var code int
			var checkErr error
			if _, err := publicCaptureStdout(t, func() error {
				checkErr = publicCall(func() error {
					var runErr error
					code, runErr = CmdCheck(clientPath, badManifest, true)
					return runErr
				})
				return nil
			}); err != nil {
				t.Fatalf("capture CmdCheck: %v", err)
			}
			if checkErr == nil || !strings.Contains(checkErr.Error(), tc.want) {
				t.Fatalf("CmdCheck = %v, want an error containing %q", checkErr, tc.want)
			}
			if strings.Contains(checkErr.Error(), "panic:") {
				t.Fatalf("CmdCheck panicked: %v", checkErr)
			}
			if code != 1 {
				t.Fatalf("CmdCheck exit code = %d, want 1 (err %v)", code, checkErr)
			}
		})
	}
}

func TestPublicManifestMTUTunnelBounds(t *testing.T) {
	newTunnel := func(t *testing.T) (string, string) {
		t.Helper()
		dir := t.TempDir()
		if _, err := publicCaptureStdout(t, func() error {
			return CmdNew(publicArgs(), dir)
		}); err != nil {
			t.Fatalf("CmdNew: %v", err)
		}
		return dir, filepath.Join(dir, "awgpub.manifest.json")
	}
	readManifest := func(t *testing.T, path string) map[string]any {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read manifest: %v", err)
		}
		var manifest map[string]any
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("parse manifest: %v", err)
		}
		return manifest
	}
	writeManifest := func(t *testing.T, path string, manifest map[string]any) {
		t.Helper()
		data, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			t.Fatalf("marshal manifest: %v", err)
		}
		data = append(data, '\n')
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
	}

	for _, tunnel := range []int{-9999, 575, 9001} {
		t.Run(fmt.Sprintf("refuses mtu.tunnel %d", tunnel), func(t *testing.T) {
			dir, manifestPath := newTunnel(t)
			manifest := readManifest(t, manifestPath)
			mtu := manifest["mtu"].(map[string]any)
			mtu["explicit"] = false
			mtu["tunnel"] = tunnel
			writeManifest(t, manifestPath, manifest)
			before, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatalf("read manifest: %v", err)
			}

			runErr := publicCall(func() error {
				_, err := publicCaptureStdout(t, func() error {
					return CmdPeer(manifestPath, "laptop", "", dir, "mtu-seed")
				})
				return err
			})
			if runErr == nil {
				t.Fatalf("CmdPeer accepted manifest mtu.tunnel=%d", tunnel)
			}
			if strings.Contains(runErr.Error(), "panic:") {
				t.Fatalf("CmdPeer panicked on mtu.tunnel=%d: %v", tunnel, runErr)
			}
			after, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatalf("re-read manifest: %v", err)
			}
			if string(after) != string(before) {
				t.Fatal("manifest was rewritten despite the MTU refusal")
			}
			if _, err := os.Stat(filepath.Join(dir, "awgpub.laptop.conf")); err == nil {
				t.Fatal("client config written despite the MTU refusal")
			}
		})
	}

	t.Run("accepts 1280 with consistent MTU and MaxMSS", func(t *testing.T) {
		dir, manifestPath := newTunnel(t)
		manifest := readManifest(t, manifestPath)
		mtu := manifest["mtu"].(map[string]any)
		mtu["explicit"] = false
		mtu["tunnel"] = 1280
		writeManifest(t, manifestPath, manifest)

		if _, err := publicCaptureStdout(t, func() error {
			return CmdPeer(manifestPath, "laptop", "", dir, "mtu-seed")
		}); err != nil {
			t.Fatalf("CmdPeer refused mtu.tunnel=1280: %v", err)
		}
		for _, name := range []string{"awgpub.server.conf", "awgpub.laptop.conf"} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			if !strings.Contains(string(data), "\nMTU = 1280\n") {
				t.Fatalf("%s does not carry MTU = 1280:\n%s", name, data)
			}
		}
		pf, err := os.ReadFile(filepath.Join(dir, "awgpub.pf.conf"))
		if err != nil {
			t.Fatalf("read pf conf: %v", err)
		}
		if !strings.Contains(string(pf), "max-mss 1240") {
			t.Fatalf("pf conf does not clamp max-mss to 1240:\n%s", pf)
		}
		merged := readManifest(t, manifestPath)
		mergedMTU := merged["mtu"].(map[string]any)
		if int(mergedMTU["tunnel"].(float64)) != 1280 ||
			int(mergedMTU["max_mss"].(float64)) != 1240 {
			t.Fatalf("manifest mtu = %v, want tunnel 1280 and max_mss 1240", mergedMTU)
		}
		if explicit, _ := mergedMTU["explicit"].(bool); explicit {
			t.Fatalf("manifest mtu.explicit = true, want the recorded false flag preserved: %v", mergedMTU)
		}
	})
}

func TestPublicCheckTimingRules(t *testing.T) {
	key := publicKey(0xAA)
	configText := func(extra string) string {
		if extra != "" {
			extra += "\n"
		}
		return "[Interface]\n" +
			"PrivateKey = " + key + "\n" +
			"Address = 192.0.2.2/24\nDNS = 192.0.2.1\nMTU = 1400\n" +
			"ListenPort = 51823\nJc = 4\nJmin = 10\nJmax = 50\n" +
			"S1 = 26\nS2 = 33\n" + extra +
			"H1 = 1737146616\nH2 = 705704376\nH3 = 391058102\nH4 = 2103979647\n" +
			"\n[Peer]\nPublicKey = " + key + "\n" +
			"Endpoint = vpn.example.org:51823\nAllowedIPs = 0.0.0.0/0\n" +
			"PersistentKeepalive = 25\n"
	}
	cases := []struct {
		name  string
		extra string
		valid bool
	}{
		{"baseline", "", true},
		{"valid timing profile",
			"RekeyAfterTime = 100-120\nRekeyTimeout = 3-7\nRejectAfterTime = 150-180\n" +
				"KeepaliveTimeout = 5-15\nMaxHandshakeAttempts = 15-20", true},
		{"reject 100-200 with default margins", "RejectAfterTime = 100-200", true},
		{"reject 16 above margin 15", "RekeyAfterTime = 5-10\nRejectAfterTime = 16", true},
		{"reject margin below default margin", "RejectAfterTime = 10-200", false},
		{"reject margin with explicit keepalive and rekey",
			"RejectAfterTime = 100-200\nKeepaliveTimeout = 100\nRekeyTimeout = 50", false},
		{"reject margin equality", "RejectAfterTime = 15", false},
		{"default reject inside explicit margin",
			"KeepaliveTimeout = 100\nRekeyTimeout = 90", false},
		{"rekey high above reject", "RekeyAfterTime = 100-240\nRejectAfterTime = 180", false},
		{"zero low range", "RekeyTimeout = 0-60", false},
		{"reject below default rekey", "RejectAfterTime = 100", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "timing.conf")
			if err := os.WriteFile(path, []byte(configText(tc.extra)), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			code, report := publicCheckReport(t, path)
			if tc.valid && (code != 0 || report["valid"] != true) {
				t.Fatalf("valid config refused: code %d report %v", code, report)
			}
			if !tc.valid && (code == 0 || report["valid"] != false) {
				t.Fatalf("invalid config accepted: code %d report %v", code, report)
			}
		})
	}

	t.Run("generated 3.1-full profile is OK", func(t *testing.T) {
		args := publicArgs()
		args.Profile = "3.1-full"
		args.Name = "awgprof"
		dir := t.TempDir()
		if _, err := publicCaptureStdout(t, func() error {
			return CmdNew(args, dir)
		}); err != nil {
			t.Fatalf("CmdNew: %v", err)
		}
		code, report := publicCheckReport(t, filepath.Join(dir, "awgprof.server.conf"))
		if code != 0 || report["valid"] != true {
			t.Fatalf("generated 3.1-full profile refused: code %d report %v", code, report)
		}
	})
}
