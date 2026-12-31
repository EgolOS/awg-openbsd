// SPDX-License-Identifier: ISC

package configgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// CmdCheck implements the 'check' subcommand.
func CmdCheck(filePath, manifestPath string, asJSON bool) (int, error) {
	text, err := fileSys.ReadFile(filePath)
	if err != nil {
		return 1, refuse("cannot read %s: %v", filePath, err)
	}

	cfg, err := awgconf.Parse(string(text), filePath)
	if err != nil {
		return 1, err
	}
	// No call to cfg.Validate*() here on purpose. `check` has its own rule table
	// (FIELD_BY_NAME + the manifest cross-checks below) and the oracle's check
	// never runs awg-quick's validation: running it returned at the first
	// grammar error, so an invalid config produced exit 1 with an empty report
	// where the oracle prints the full NOT OK document (parity cases 14-16), and
	// it refused files the oracle calls OK (case 17, the IPv6 rule). Parse()
	// above still refuses structural errors, which is what the oracle does too.
	_ = cfg

	fields := make(map[string]string)
	for k, v := range cfg.Interface.AWG {
		fields[k] = v
	}
	// The oracle scans every [Interface] key, not just the obfuscation ones.
	// Without these the port never reported a bad PrivateKey (case 14) and never
	// called an unknown key such as `Version` unknown (case 16).
	if cfg.Interface.PrivateKey != "" {
		fields["PrivateKey"] = cfg.Interface.PrivateKey
	}
	if len(cfg.Interface.Addresses) > 0 {
		fields["Address"] = strings.Join(cfg.Interface.Addresses, ", ")
	}
	if len(cfg.Interface.DNS) > 0 {
		fields["DNS"] = strings.Join(cfg.Interface.DNS, ", ")
	}
	// Parse leaves scalar strings raw; Validate coerces them. `check` reports
	// on the raw file, so read the raw values here — reading the zero-valued
	// parsed fields hid every invalid MTU/ListenPort/Table/keepalive, and the
	// old peer loop let the last peer overwrite an earlier peer's fields.
	if cfg.Interface.Has("MTU") {
		fields["MTU"] = cfg.Interface.RawMTU()
	}
	if cfg.Interface.Has("ListenPort") {
		fields["ListenPort"] = cfg.Interface.RawListenPort()
	}
	if cfg.Interface.Version != "" {
		fields["Version"] = cfg.Interface.Version
	}

	// The report's lists are always JSON arrays: the oracle emits [] for an
	// empty group, and `null` would make the JSON report differ from the file
	// it describes even when nothing is wrong.
	problems := []string{}
	invalid := []string{}
	unknown := []string{}
	recognised := make(map[string]string)

	// The oracle iterates sorted(fields.items()); ranging over the Go map split
	// the report lists 12/12 over 24 runs on one file with two bad fields, while
	// the oracle printed S1 then S2 every time (F2, measured). Sorting the keys
	// makes both the invalid list and the unknown list the bytes the golden
	// records.
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := fields[key]
		spec, ok := FIELD_BY_NAME[strings.ToLower(key)]
		if !ok {
			unknown = append(unknown, fmt.Sprintf("%s = %s", key, value))
			continue
		}
		name := spec.Name
		recognised[name] = value

		switch spec.Kind {
		case KindUint:
			if err := uintError(name, value, spec.Maximum); err != "" {
				invalid = append(invalid, err)
			}
		case KindRange:
			if _, _, err := parseRange(value, spec.Maximum, key); err != nil {
				invalid = append(invalid, err.Error())
			}
		case KindBool:
			if strings.ToLower(value) != "on" && strings.ToLower(value) != "off" {
				invalid = append(invalid, fmt.Sprintf("%s: %s must be on or off", key, pyRepr(value)))
			}
		case KindISpec:
			if err := checkISpec(value, name); err != nil {
				invalid = append(invalid, err.Error())
			} else {
				problems = append(problems, ispecWarnings(name, value)...)
			}
		case KindKey:
			if _, err := checkKey(value, name); err != nil {
				invalid = append(invalid, err.Error())
			}
		case KindEndpoint:
			if !endpointValid(value) {
				invalid = append(invalid, fmt.Sprintf("%s: %s is not host:port with a port in 1..65535", key, pyRepr(value)))
			}
		case KindCIDRList:
			for _, item := range splitList(value) {
				if _, err := netip.ParsePrefix(item); err != nil {
					invalid = append(invalid, fmt.Sprintf("%s: %s is not an address/prefix", key, pyRepr(item)))
				}
			}
		case KindIPList:
			for _, item := range splitList(value) {
				if _, err := netip.ParseAddr(item); err != nil {
					invalid = append(invalid, fmt.Sprintf("%s: %s is not an IP address", key, pyRepr(item)))
				}
			}
		}
	}

	// Table is not an AWG obfuscation field, so it is not in FIELD_BY_NAME;
	// validate its raw value independently instead of reporting the
	// unvalidated zero-value "auto".
	if cfg.Interface.Has("Table") {
		if raw := cfg.Interface.RawTable(); !validTableValue(raw) {
			invalid = append(invalid, fmt.Sprintf("Table: %s is not auto, off or a routing table id (1..65535)", pyRepr(raw)))
		}
	}

	// Each peer is validated on its own: the report must never let a later
	// peer's valid value hide an earlier peer's invalid one.
	for _, peer := range cfg.Peers {
		if _, err := checkKey(peer.PublicKey, "PublicKey"); err != nil {
			invalid = append(invalid, err.Error())
		}
		if peer.PresharedKey != "" {
			if _, err := checkKey(peer.PresharedKey, "PresharedKey"); err != nil {
				invalid = append(invalid, err.Error())
			}
			// inferProfile only needs to know a PSK is present.
			recognised["PresharedKey"] = peer.PresharedKey
		}
		if peer.Endpoint != "" && !endpointValid(peer.Endpoint) {
			invalid = append(invalid, fmt.Sprintf("Endpoint: %s is not host:port with a port in 1..65535", pyRepr(peer.Endpoint)))
		}
		for _, item := range peer.AllowedIPs {
			if _, err := netip.ParsePrefix(item); err != nil {
				invalid = append(invalid, fmt.Sprintf("AllowedIPs: %s is not an address/prefix", pyRepr(item)))
			}
		}
		if peer.Has("PersistentKeepalive") {
			if _, _, err := parseRange(peer.RawKeepalive(), 43200, "PersistentKeepalive"); err != nil {
				invalid = append(invalid, err.Error())
			}
		}
	}

	// Cross-checks
	if len(recognised) > 0 {
		for _, required := range FIELDS_REQUIRED {
			if _, ok := recognised[required]; !ok {
				problems = append(problems, fmt.Sprintf("%s is required by the client whenever AWG parameters are present", required))
			}
		}

		has31 := false
		for f := range recognised {
			if isAWG31Only(f) {
				has31 = true
				break
			}
		}
		if !has31 {
			for _, h := range []string{"H1", "H2", "H3", "H4"} {
				if v, ok := recognised[h]; ok && strings.Contains(v, "-") {
					problems = append(problems, fmt.Sprintf("%s: a range needs the 3.1 protocol; legacy clients refuse it", h))
				}
			}
		} else {
			ranges := make(map[string][2]int)
			for _, h := range []string{"H1", "H2", "H3", "H4"} {
				if v, ok := recognised[h]; ok {
					lo, hi, err := parseRange(v, 4294967295, h)
					if err == nil {
						ranges[h] = [2]int{lo, hi}
					}
				}
			}
			names := make([]string, 0, len(ranges))
			for n := range ranges {
				names = append(names, n)
			}
			sort.Strings(names)
			for i := range names {
				for j := i + 1; j < len(names); j++ {
					a, b := ranges[names[i]], ranges[names[j]]
					if a[0] <= b[1] && b[0] <= a[1] {
						problems = append(problems, fmt.Sprintf("%s and %s ranges overlap", names[i], names[j]))
					}
				}
			}
		}

		// All four S fields, present or not: the oracle reads
		// int(recognised.get(s, "0")), so a header-protection key in a file with
		// no S4 line is a problem there and silence here (measured on e20e9f7
		// with hpk-nos4.conf).
		if _, ok := recognised["HeaderProtectionKey"]; ok {
			for _, s := range []string{"S1", "S2", "S3", "S4"} {
				if atoi(recognised[s]) < 12 {
					problems = append(problems, fmt.Sprintf("HeaderProtectionKey needs %s >= 12", s))
				}
			}
		}

		// int(Jc) != 0, not Jc != "0": "000" is zero to the oracle, so the
		// Jmin/Jmax rule does not run at all (measured on e20e9f7 with
		// jczero.conf, where the port reported a problem the oracle never has).
		if v, ok := recognised["Jc"]; ok && atoi(v) != 0 {
			jmin, _ := strconv.Atoi(recognised["Jmin"])
			jmax, _ := strconv.Atoi(recognised["Jmax"])
			if jmin == 0 || jmin > jmax {
				problems = append(problems, "Jmin must be non-zero and <= Jmax while Jc is non-zero")
			}
		}
	}

	// Timing rules: the v0.6.4 kernel refuses a zero-low/non-zero-high range
	// and an effective rekey high at or above the reject high (src/if_awg.c).
	problems = append(problems, checkTimingRules(recognised)...)

	// DNS-less contract. DNS is a top-level list on the parsed config
	// (`Address`/`DNS` are interface-list keys, not AWG obfuscation fields), so
	// looking it up in Interface.AWG always missed and every file — including
	// one this tool had just generated with a DNS line — was judged DNS-less.
	dnsMode := "resolver"
	if len(cfg.DNS) == 0 {
		dnsMode = "none"
	}
	networks := interfaceNetworks(strings.Join(cfg.Interface.Addresses, ", "))
	var outside []string
	for _, peer := range cfg.Peers {
		outside = append(outside, ipsOutside(splitList(strings.Join(peer.AllowedIPs, ", ")), networks)...)
	}
	var split *bool
	if len(networks) > 0 {
		s := len(outside) == 0
		split = &s
	}

	if dnsMode == "none" && !cfg.Interface.Has("ListenPort") {
		if len(networks) == 0 {
			problems = append(problems, "DNS: no DNS line and no Address with a prefix, so the tunnel subnet cannot be read; a DNS-less file is only valid for a split profile")
		} else if len(outside) > 0 {
			var netStrs []string
			for _, n := range networks {
				netStrs = append(netStrs, n.String())
			}
			problems = append(problems, fmt.Sprintf("DNS: no DNS line, but AllowedIPs %s is outside the tunnel subnet %s -- a DNS-less file is only valid when every AllowedIPs entry stays inside the tunnel (split profile); a full tunnel needs a resolver", strings.Join(outside, ", "), strings.Join(netStrs, ", ")))
		}
	}

	// Tamper detection
	tampered := []string{}
	priv := cfg.Interface.PrivateKey
	var derived string
	if priv != "" {
		privKey, err := ParseKey(priv)
		if err != nil {
			// The oracle repeats its field-level message here verbatim, and its
			// label is "TAMPERE" (the group name "tampered" with its last letter
			// cut). Both are reproduced rather than tidied.
			tampered = append(tampered, fmt.Sprintf("PrivateKey: %s is not a 44-character base64 key", pyRepr(priv)))
		} else {
			pub := privKey.PublicKey()
			derived = KeyToBase64(&pub)
		}
	}

	if manifestPath != "" {
		manifestText, err := fileSys.ReadFile(manifestPath)
		if err != nil {
			return 1, refuse("cannot read manifest: %v", err)
		}
		rawManifest, err := unmarshalManifestJSON(manifestText)
		if err != nil {
			return 1, refuse("invalid manifest: %v", err)
		}
		manifest, err := decodeManifest(rawManifest)
		if err != nil {
			return 1, err
		}

		own := filepath.Base(filePath)
		found := false
		for _, entry := range manifest.Files {
			if entry.Name == own {
				found = true
				if entry.SHA256 != fmt.Sprintf("%x", sha256.Sum256(text)) {
					tampered = append(tampered, fmt.Sprintf("sha256 does not match the manifest entry for %s (the file changed after generation)", own))
				}
				break
			}
		}
		if !found {
			tampered = append(tampered, fmt.Sprintf("%s is not listed in the manifest", own))
		}

		if derived != "" {
			known := make(map[string]bool)
			if manifest.Server.Present && manifest.Server.PublicKey != "" {
				known[manifest.Server.PublicKey] = true
			}
			for _, peer := range manifest.Peers {
				if pk, ok := peer["public_key"].(string); ok {
					known[pk] = true
				}
			}
			if !known[derived] {
				tampered = append(tampered, fmt.Sprintf("PrivateKey derives %s, which no key in the manifest matches — the key was replaced", derived))
			}
			for _, peer := range manifest.Peers {
				if peer["file"] == own {
					if pk, ok := peer["public_key"].(string); ok && pk != derived {
						tampered = append(tampered, fmt.Sprintf("PrivateKey does not derive the manifest public key %s recorded for %s", pk, own))
					}
				}
			}
		}
	} else if derived != "" {
		for _, peer := range cfg.Peers {
			if peer.PublicKey == derived {
				tampered = append(tampered, "PrivateKey derives this file's own [Peer] PublicKey — a key pair inside one config means a key was replaced")
			}
		}
	}

	profile := inferProfile(recognised)
	coverage := map[string]any{
		"profile":  profile,
		"expected": sortStringSlice(PROFILES[profile]),
		"present":  sortStringSlice(intersectKeys(recognised, PROFILES[profile])),
		"missing":  sortStringSlice(diffKeys(PROFILES[profile], recognised)),
		"extra":    sortStringSlice(extraOutsideProfile(PROFILES[profile], recognised)),
	}

	report := map[string]any{
		"file":           filepath.Clean(filePath),
		"valid":          len(problems) == 0 && len(invalid) == 0 && len(unknown) == 0 && len(tampered) == 0,
		"sections":       map[string]int{"interface": interfaceKeyCount(cfg), "peers": len(cfg.Peers)},
		"profile":        profile,
		"protocol":       protocolFromFields(recognised),
		"dns_mode":       dnsMode,
		"split":          split,
		"field_coverage": coverage,
		"unknown_fields": unknown,
		"invalid_fields": invalid,
		"problems":       problems,
		"tampered":       tampered,
	}

	if manifestPath != "" {
		report["manifest"] = filepath.Clean(manifestPath)
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return 1, err
		}
	} else {
		status := "OK"
		if !report["valid"].(bool) {
			status = "NOT OK"
		}
		fmt.Printf("%s: %s\n", report["file"], status)
		fmt.Printf("  profile   %s (%s)\n", profile, report["protocol"])
		fmt.Printf("  coverage  %d/%d profile fields present", len(coverage["present"].([]string)), len(coverage["expected"].([]string)))
		if missing := coverage["missing"].([]string); len(missing) > 0 {
			fmt.Printf(", missing: %s", strings.Join(missing, ", "))
		}
		fmt.Println()
		if extra := coverage["extra"].([]string); len(extra) > 0 {
			fmt.Printf("  extra     %s\n", strings.Join(extra, ", "))
		}
		for _, group := range []string{"unknown_fields", "invalid_fields", "problems", "tampered"} {
			if items, ok := report[group].([]string); ok {
				for _, item := range items {
					fmt.Printf("  %-9s %s\n", strings.ToUpper(group[:len(group)-1])+":", item)
				}
			}
		}
	}

	if report["valid"].(bool) {
		return 0, nil
	}
	return 1, nil
}

func endpointValid(value string) bool {
	_, err := awgconf.ParseEndpoint(value, 0, "Endpoint")
	return err == nil
}

// The kernel timing defaults (kernelRekeyAfterTime / kernelRejectAfterTime)
// are declared once in params.go (same package).

// checkTimingRules reproduces the three timing refusals in src/if_awg.c
// (:3213-3230, :3267-3330) and awgctl's mirror (sbin/awgctl/awgctl.c:1190-1223):
// a timing range whose low end is 0 while its high end is not, an effective
// reject low end at or below the effective keepalive + rekey margin (kernel
// defaults 180, 10, 5), and an effective rekey high end at or above the
// effective reject high end (kernel defaults 120, 180). An absent or 0-0
// field takes its default.
func checkTimingRules(recognised map[string]string) []string {
	timingFields := []string{
		"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime",
		"KeepaliveTimeout", "MaxHandshakeAttempts",
	}
	var problems []string
	ranges := make(map[string][2]int)
	zeroLow := false
	for _, field := range timingFields {
		value, ok := recognised[field]
		if !ok {
			continue
		}
		lo, hi, err := parseRange(value, 65535, field)
		if err != nil {
			// Fallout of a malformed value is already in invalid_fields.
			continue
		}
		ranges[field] = [2]int{lo, hi}
		if lo == 0 && hi != 0 {
			problems = append(problems, fmt.Sprintf("%s: range %s has a zero low bound and a non-zero high bound; the kernel refuses this timing range", field, value))
			zeroLow = true
		}
	}
	if !zeroLow {
		effectiveLow := func(field string, fallback int) int {
			r, ok := ranges[field]
			if !ok || (r[0] == 0 && r[1] == 0) {
				return fallback
			}
			return r[0]
		}
		rejectLo := effectiveLow("RejectAfterTime", kernelRejectAfterTime)
		keepaliveLo := effectiveLow("KeepaliveTimeout", kernelKeepaliveTimeout)
		rekeyLo := effectiveLow("RekeyTimeout", kernelRekeyTimeout)
		margin := keepaliveLo + rekeyLo
		if rejectLo <= margin {
			problems = append(problems, fmt.Sprintf("RejectAfterTime low bound (%d) must exceed KeepaliveTimeout+RekeyTimeout (%d), with the kernel defaults 10 and 5; the kernel refuses reject <= keepalive + rekey", rejectLo, margin))
		}
	}
	rejectHi := kernelRejectAfterTime
	if r, ok := ranges["RejectAfterTime"]; ok && !(r[0] == 0 && r[1] == 0) {
		rejectHi = r[1]
	}
	rekeyHi := kernelRekeyAfterTime
	if r, ok := ranges["RekeyAfterTime"]; ok && !(r[0] == 0 && r[1] == 0) {
		rekeyHi = r[1]
	}
	if rekeyHi >= rejectHi {
		problems = append(problems, fmt.Sprintf("RekeyAfterTime high bound (%d) must be strictly below RejectAfterTime high bound (%d); the kernel refuses rekey_hi >= reject_hi", rekeyHi, rejectHi))
	}
	return problems
}

func validTableValue(value string) bool {
	if value == "auto" || value == "off" {
		return true
	}
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(value)
	return err == nil && n >= 1 && n <= 65535
}

func isAWG31Only(name string) bool {
	for _, f := range FIELDS_31 {
		if f == name {
			return true
		}
	}
	return false
}

func protocolFromFields(fields map[string]string) string {
	for f := range fields {
		if isAWG31Only(f) {
			return "3.1"
		}
	}
	return "legacy"
}

func inferProfile(fields map[string]string) string {
	present := make(map[string]bool)
	for k := range fields {
		present[k] = true
	}
	has31 := false
	for f := range present {
		if isAWG31Only(f) {
			has31 = true
			break
		}
	}
	for _, h := range []string{"H1", "H2", "H3", "H4"} {
		if v, ok := fields[h]; ok && strings.Contains(v, "-") {
			has31 = true
			break
		}
	}
	if !has31 {
		if present["PresharedKey"] {
			return "legacy"
		}
		return "minimal"
	}
	// The oracle's rule, exactly (tools/awg-config-gen:infer_profile):
	//   heavy = {I1..I5, DisableCookies}
	//   if any heavy present: "max" when I2..I5 are all present, else "3.1-full"
	//   otherwise "3.1-core"
	// The previous version escalated to "3.1-full" on ContentPaddingAddition or
	// RandomTrailers and to "max" on any two heavy fields, so `check` named a
	// different profile than the oracle for a valid 3.1 config.
	heavy := map[string]bool{"I1": true, "I2": true, "I3": true, "I4": true, "I5": true, "DisableCookies": true}
	anyHeavy := false
	for f := range present {
		if heavy[f] {
			anyHeavy = true
			break
		}
	}
	if anyHeavy {
		if present["I2"] && present["I3"] && present["I4"] && present["I5"] {
			return "max"
		}
		return "3.1-full"
	}
	return "3.1-core"
}

// extraOutsideProfile reproduces the oracle's `extra`, quirk included: it
// collects the recognised names that the profile does not list, then keeps only
// those that are keys of FIELD_BY_NAME. That table is keyed by lowercase names,
// so a canonical name in mixed case ("ContentPaddingAddition", "AllowedIPs")
// never passes the membership test and the oracle prints no extra line for a
// config that carries it. Measured on the awg31 fixture: the oracle prints
// nothing where the port used to print ContentPaddingAddition, RandomTrailers.
// The parity contract is "same output", so the quirk is reproduced, not fixed;
// KNOWN-ISSUES records it as an oracle defect.
func extraOutsideProfile(profileFields []string, recognised map[string]string) []string {
	inProfile := make(map[string]bool, len(profileFields))
	for _, f := range profileFields {
		inProfile[f] = true
	}
	var out []string
	for name := range recognised {
		if inProfile[name] {
			continue
		}
		if _, ok := FIELD_BY_NAME[name]; ok {
			out = append(out, name)
		}
	}
	return out
}

// awgObfuscationFields are the fields an AWG profile can name: the nine legacy
// parameters plus the 3.1 additions. The coverage report's "extra" is about
// these only — standard WireGuard keys (Address, DNS, AllowedIPs, Endpoint,
// PresharedKey) are never "extra", and the oracle prints no extra line for a
// complete config.
var awgObfuscationFields = map[string]bool{
	"Jc": true, "Jmin": true, "Jmax": true, "S1": true, "S2": true,
	"S3": true, "S4": true, "H1": true, "H2": true, "H3": true, "H4": true,
	"I1": true, "I2": true, "I3": true, "I4": true, "I5": true,
	"HeaderProtectionKey": true, "ContentPaddingAddition": true,
	"RekeyAfterTime": true, "RekeyTimeout": true, "RejectAfterTime": true,
	"KeepaliveTimeout": true, "MaxHandshakeAttempts": true,
	"RandomTrailers": true, "DisableCookies": true,
}

func filterAWGKeys(fields map[string]string) []string {
	var out []string
	for k := range fields {
		if awgObfuscationFields[k] {
			out = append(out, k)
		}
	}
	return out
}

func intersectKeys(fields map[string]string, profileFields []string) []string {
	var out []string
	for _, f := range profileFields {
		if _, ok := fields[f]; ok {
			out = append(out, f)
		}
	}
	return out
}

func diffKeys(profileFields []string, fields map[string]string) []string {
	var out []string
	for _, f := range profileFields {
		if _, ok := fields[f]; !ok {
			out = append(out, f)
		}
	}
	return out
}

func diffKeysReciprocal(profileFields []string, extraFields []string) []string {
	// "Fields this config carries that the profile does not name". The previous
	// implementation looped over profileFields and tested membership in
	// extraFields, which returns exactly the same list as "missing" (measured:
	// the same six names printed as both missing and extra for a 3.1 config).
	profileSet := make(map[string]bool, len(profileFields))
	for _, f := range profileFields {
		profileSet[f] = true
	}
	var out []string
	for _, f := range extraFields {
		if !profileSet[f] {
			out = append(out, f)
		}
	}
	return out
}

// interfaceKeyCount counts the [Interface] keys the way the oracle's parsed
// document does: one entry per key, a list key counted once however often it
// repeats, hook keys counted from their own map.
func interfaceKeyCount(cfg *awgconf.Config) int {
	count := len(cfg.Interface.Lines)
	for _, lines := range cfg.Interface.HookLines {
		if len(lines) > 0 {
			count++
		}
	}
	if len(cfg.Interface.Addresses) > 0 {
		count++
	}
	if len(cfg.Interface.DNS) > 0 {
		count++
	}
	return count
}

func sortStringSlice(s []string) []string {
	out := make([]string, len(s))
	copy(out, s)
	sort.Strings(out)
	return out
}
