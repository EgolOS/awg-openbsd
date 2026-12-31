// SPDX-License-Identifier: ISC

package awgconf

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

// A fixed, clearly fake 32-byte key used only as valid base64 input. No real
// key material is carried in the public test suite.
func testKey(seed byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{seed}, 32))
}

const publicTestSource = "/etc/awg-public-test.conf"

func publicTestConfig() string {
	return "[Interface]\n" +
		"PrivateKey = " + testKey(0x11) + "\n" +
		"Address = 10.8.0.2/24, fd00:dead:beef:1::2/64\n" +
		"DNS = 10.8.0.1\n" +
		"\n" +
		"[Peer]\n" +
		"PublicKey = " + testKey(0x22) + "\n" +
		"AllowedIPs = 0.0.0.0/0, ::/0\n" +
		"Endpoint = [fd00:dead:beef::7]:51820\n" +
		"PersistentKeepalive = 25\n"
}

func TestPublicParseAndValidateBasics(t *testing.T) {
	cfg, err := Parse(publicTestConfig(), publicTestSource)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Name != "awg-public-test" {
		t.Errorf("Name = %q, want awg-public-test", cfg.Name)
	}
	if cfg.Version != VersionLegacy {
		t.Errorf("Version = %q, want %q", cfg.Version, VersionLegacy)
	}
	if cfg.Table.Kind != TableAuto {
		t.Errorf("Table = %+v, want auto", cfg.Table)
	}
	if cfg.MTU != 0 || cfg.Has("MTU") {
		t.Errorf("absent MTU became %d", cfg.MTU)
	}
	if len(cfg.Peers) != 1 {
		t.Fatalf("Peers = %d, want 1", len(cfg.Peers))
	}
	peer := cfg.Peers[0]
	if peer.EndpointHost != "fd00:dead:beef::7" || peer.EndpointPort != 51820 ||
		!peer.EndpointIsLiteral || peer.EndpointFamily != 6 ||
		peer.EndpointIP != "fd00:dead:beef::7" {
		t.Errorf("endpoint fields = %+v", peer)
	}
	if len(peer.AllowedIPs) != 2 || peer.AllowedIPs[0] != "0.0.0.0/0" ||
		peer.AllowedIPs[1] != "::/0" {
		t.Errorf("AllowedIPs = %v", peer.AllowedIPs)
	}
}

func TestPublicParseRefusals(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"key before section", "PrivateKey = x\n", "key before the first section header"},
		{"unknown section", "[Bogus]\n", "unknown section"},
		{"peer before interface", "[Peer]\nPublicKey = x\n", "[Peer] before [Interface]"},
		{"duplicate scalar", "[Interface]\nPrivateKey = a\nPrivateKey = b\n", "duplicate key"},
		{"empty value", "[Interface]\nPrivateKey =\n", "empty value"},
		{"missing equals", "[Interface]\nPrivateKey\n", "expected 'Key = value'"},
		{"nul byte", "[Interface]\nPrivateKey = a\x00b\n", "NUL byte at offset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.text, publicTestSource)
			if err == nil {
				t.Fatalf("Parse accepted %q", tc.text)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}

func TestPublicValidateRefusals(t *testing.T) {
	t.Run("missing private key", func(t *testing.T) {
		cfg, err := Parse("[Interface]\nAddress = 10.8.0.2/24\n", publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		err = Validate(cfg)
		if err == nil || !strings.Contains(err.Error(), "PrivateKey: required but missing") {
			t.Fatalf("Validate = %v, want missing PrivateKey refusal", err)
		}
	})

	t.Run("bad key shape", func(t *testing.T) {
		text := strings.Replace(publicTestConfig(), testKey(0x11), "not-a-key", 1)
		cfg, err := Parse(text, publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		err = Validate(cfg)
		if err == nil || !strings.Contains(err.Error(), "invalid key") {
			t.Fatalf("Validate = %v, want invalid key refusal", err)
		}
	})

	t.Run("missing address", func(t *testing.T) {
		cfg, err := Parse("[Interface]\nPrivateKey = "+testKey(0x11)+"\n", publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		err = Validate(cfg)
		if err == nil || !strings.Contains(err.Error(), "Address: at least one address is required") {
			t.Fatalf("Validate = %v, want missing Address refusal", err)
		}
	})

	t.Run("incomplete AWG field set", func(t *testing.T) {
		cfg, err := Parse("[Interface]\nPrivateKey = "+testKey(0x11)+
			"\nAddress = 10.8.0.2/24\nJc = 4\n", publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		err = Validate(cfg)
		if err == nil || !strings.Contains(err.Error(), "Jmin: required when any AmneziaWG parameter is set") {
			t.Fatalf("Validate = %v, want incomplete AWG refusal", err)
		}
	})

	t.Run("IPv6 AllowedIPs needs IPv6 Address only for up", func(t *testing.T) {
		text := "[Interface]\nPrivateKey = " + testKey(0x11) +
			"\nAddress = 10.8.0.2/24\n\n[Peer]\nPublicKey = " + testKey(0x22) +
			"\nAllowedIPs = ::/0\n"
		cfg, err := Parse(text, publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if err := cfg.ValidateForCheck(); err != nil {
			t.Fatalf("ValidateForCheck refused a check-only config: %v", err)
		}
		cfg, err = Parse(text, publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		err = Validate(cfg)
		if err == nil || !strings.Contains(err.Error(), "IPv6 route cannot be honoured") {
			t.Fatalf("Validate = %v, want IPv6 route refusal", err)
		}
	})

	t.Run("I1 newline rejected", func(t *testing.T) {
		text := "[Interface]\nPrivateKey = " + testKey(0x11) +
			"\nAddress = 10.8.0.2/24\nJc = 4\nJmin = 10\nJmax = 50\n" +
			"S1 = 26\nS2 = 33\nH1 = 1737146616\nH2 = 705704376\n" +
			"H3 = 391058102\nH4 = 2103979647\n"
		cfg, err := Parse(text, publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		cfg.AWG["I1"] = "x\nInjected = 1"
		cfg.AWGLines["I1"] = 12
		err = Validate(cfg)
		if err == nil || !strings.Contains(err.Error(), "control character") {
			t.Fatalf("Validate = %v, want control-character refusal", err)
		}
	})
}

func TestPublicValidateControlCharactersAndGrammar(t *testing.T) {
	awgBase := "[Interface]\nPrivateKey = " + testKey(0x11) +
		"\nAddress = 10.8.0.2/24\nJc = 4\nJmin = 10\nJmax = 50\n" +
		"S1 = 26\nS2 = 33\nH1 = 1737146616\nH2 = 705704376\n" +
		"H3 = 391058102\nH4 = 2103979647\n"
	for _, tc := range []struct {
		name  string
		value string
	}{
		{"NUL", "x\x00y"},
		{"newline", "x\nInjected = 1"},
	} {
		t.Run("I1 "+tc.name, func(t *testing.T) {
			cfg, err := Parse(awgBase, publicTestSource)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			cfg.AWG["I1"] = tc.value
			cfg.AWGLines["I1"] = 12
			err = Validate(cfg)
			if err == nil || !strings.Contains(err.Error(), "control character") {
				t.Fatalf("Validate = %v, want control-character refusal", err)
			}
		})
	}

	t.Run("AllowedIPs grammar", func(t *testing.T) {
		for _, allowed := range []string{"not-a-cidr", "10.8.0.1", "10.8.0.0/33"} {
			text := "[Interface]\nPrivateKey = " + testKey(0x11) +
				"\nAddress = 10.8.0.2/24\n\n[Peer]\nPublicKey = " +
				testKey(0x22) + "\nAllowedIPs = " + allowed + "\n"
			cfg, err := Parse(text, publicTestSource)
			if err != nil {
				t.Fatalf("Parse(%q): %v", allowed, err)
			}
			if err := Validate(cfg); err == nil {
				t.Errorf("Validate accepted AllowedIPs %q", allowed)
			}
		}
	})
}

func TestPublicParseEndpointGrammar(t *testing.T) {
	valid := []struct {
		value   string
		host    string
		port    int
		literal bool
		family  int
	}{
		{"192.0.2.7:51820", "192.0.2.7", 51820, true, 4},
		{"[fd00::7]:51820", "fd00::7", 51820, true, 6},
		{"vpn.example.org:51820", "vpn.example.org", 51820, false, 0},
	}
	for _, tc := range valid {
		ep, err := ParseEndpoint(tc.value, 3, publicTestSource)
		if err != nil {
			t.Fatalf("ParseEndpoint(%q): %v", tc.value, err)
		}
		if ep.Host != tc.host || ep.Port != tc.port || ep.Literal != tc.literal || ep.Family != tc.family {
			t.Errorf("ParseEndpoint(%q) = %+v", tc.value, ep)
		}
	}

	invalid := []struct {
		value string
		want  string
	}{
		{"vpn.example.org", "port required"},
		{"192.0.2.7:0", "port out of range"},
		{"192.0.2.7:65536", "port out of range"},
		{"192.0.2.7:abc", "invalid port"},
		{"[192.0.2.7]:51820", "brackets are only valid"},
		{"fd00::7:51820", "IPv6 endpoints must be written"},
		{":51820", "missing host"},
		{"bad host:51820", "invalid host name"},
	}
	for _, tc := range invalid {
		_, err := ParseEndpoint(tc.value, 3, publicTestSource)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ParseEndpoint(%q) = %v, want %q", tc.value, err, tc.want)
		}
	}

	t.Run("Validate refuses malformed Endpoint", func(t *testing.T) {
		text := "[Interface]\nPrivateKey = " + testKey(0x11) +
			"\nAddress = 10.8.0.2/24\n\n[Peer]\nPublicKey = " + testKey(0x22) +
			"\nAllowedIPs = 0.0.0.0/0\nEndpoint = vpn.example.org\n"
		cfg, err := Parse(text, publicTestSource)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if err := Validate(cfg); err == nil || !strings.Contains(err.Error(), "port required") {
			t.Fatalf("Validate = %v, want port-required refusal", err)
		}
	})
}

func TestPublicParseNetworkAndKeyBasics(t *testing.T) {
	network, err := ParseNetwork("10.8.0.9/24", "AllowedIPs", 7, publicTestSource)
	if err != nil {
		t.Fatalf("ParseNetwork: %v", err)
	}
	if got := network.String(); got != "10.8.0.0/24" {
		t.Errorf("ParseNetwork host bits = %q, want 10.8.0.0/24", got)
	}
	if _, err := ParseNetwork("10.8.0.1", "AllowedIPs", 7, publicTestSource); err == nil ||
		!strings.Contains(err.Error(), "prefix length required") {
		t.Errorf("ParseNetwork without prefix = %v, want prefix-length refusal", err)
	}
	if err := ValidateKey(testKey(0x33), "PrivateKey", 1, publicTestSource); err != nil {
		t.Errorf("ValidateKey rejected a 32-byte key: %v", err)
	}
	if err := ValidateKey("short", "PrivateKey", 1, publicTestSource); err == nil {
		t.Error("ValidateKey accepted a short key")
	}
}

func publicTimingConfig(extra string) string {
	if extra != "" {
		extra += "\n"
	}
	return "[Interface]\n" +
		"PrivateKey = " + testKey(0x11) + "\n" +
		"Address = 10.8.0.2/24\n" +
		"Jc = 4\nJmin = 10\nJmax = 50\n" +
		extra +
		"\n[Peer]\nPublicKey = " + testKey(0x22) + "\nAllowedIPs = 0.0.0.0/0\n"
}

// TestPublicValidateTimingRules pins the kernel's two timing refusals
// (AWG_IOCTL_SET_CONFIG): a range with low end 0 and a non-zero high end is not
// the 0-0 unset sentinel, and the effective rekey high end must stay below the
// effective reject high end, with the kernel defaults 120/180.
func TestPublicValidateTimingRules(t *testing.T) {
	fields := []string{
		"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime",
		"KeepaliveTimeout", "MaxHandshakeAttempts",
	}
	for _, field := range fields {
		t.Run("zero low "+field, func(t *testing.T) {
			cfg, err := Parse(publicTimingConfig(field+" = 0-60"), publicTestSource)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			err = Validate(cfg)
			if err == nil || !strings.Contains(err.Error(), field) ||
				!strings.Contains(err.Error(), "not the unset sentinel") {
				t.Fatalf("Validate = %v, want a zero-low refusal naming %s", err, field)
			}
		})
	}

	refusals := []struct {
		name  string
		extra string
		want  string
	}{
		{"reject below default rekey", "RejectAfterTime = 100", "RejectAfterTime"},
		{"reject margin below default margin", "RejectAfterTime = 10-200",
			"KeepaliveTimeout + RekeyTimeout (15)"},
		{"reject margin with explicit keepalive and rekey",
			"RejectAfterTime = 100-200\nKeepaliveTimeout = 100\nRekeyTimeout = 50",
			"KeepaliveTimeout + RekeyTimeout (150)"},
		{"reject margin equality", "RejectAfterTime = 15",
			"KeepaliveTimeout + RekeyTimeout (15)"},
		{"rekey at default reject", "RekeyAfterTime = 180", "RekeyAfterTime"},
		{"rekey high at reject high", "RekeyAfterTime = 100-240\nRejectAfterTime = 150-180", "must be below"},
		{"reject high equals rekey high", "RekeyAfterTime = 100-180\nRejectAfterTime = 150-180", "must be below"},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse(publicTimingConfig(tc.extra), publicTestSource)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			err = Validate(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate = %v, want an error containing %q", err, tc.want)
			}
		})
	}

	accepted := []struct {
		name  string
		extra string
	}{
		{"defaults with no timing fields", ""},
		{"zero-zero sentinel", "RekeyAfterTime = 0-0\nRejectAfterTime = 0-0"},
		{"reject 100-200 with default margins", "RejectAfterTime = 100-200"},
		{"reject 16 above margin 15", "RekeyAfterTime = 5-10\nRejectAfterTime = 16"},
		{"valid ranges", "RekeyAfterTime = 100-120\nRekeyTimeout = 3-7\n" +
			"RejectAfterTime = 150-180\nKeepaliveTimeout = 5-15\n" +
			"MaxHandshakeAttempts = 15-20"},
	}
	for _, tc := range accepted {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			cfg, err := Parse(publicTimingConfig(tc.extra), publicTestSource)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if err := Validate(cfg); err != nil {
				t.Fatalf("Validate = %v", err)
			}
		})
	}
}
