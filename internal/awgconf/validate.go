// SPDX-License-Identifier: ISC

package awgconf

import (
	"strconv"
	"strings"
)

// Validate applies every rule of spec §4 that is not a pure grammar rule, and
// resolves the effective Version (spec §3.3).
//
// It mutates the config the same way the Python validate() does: MTU,
// ListenPort and PersistentKeepalive become numbers, Table becomes a Table,
// Version becomes "legacy" or "3.1", and each peer's endpoint fields are
// filled from ParseEndpoint. The raw strings are kept, so a second call
// behaves the same as the first.
func (c *Config) Validate() error { return Validate(c) }

// ValidateForCheck runs every grammar and field rule but not the rules that
// only matter when the config is about to be applied: today that is the
// "an IPv6 AllowedIPs needs an IPv6 Address" refusal (AWG-011), which belongs
// to awg-quick's `up`. awg-config-gen's `check` reports on a config without
// applying it, and the oracle accepts such a file, so inheriting the refusal
// flipped a verdict the parity suite pins (case 17).
func (c *Config) ValidateForCheck() error { return validate(c, false) }

// Validate is the package-level form of (*Config).Validate.
func Validate(cfg *Config) error { return validate(cfg, true) }

func validate(cfg *Config, requireHonourable bool) error {
	source := cfg.Source

	if cfg.PrivateKey == "" {
		return refuse(ExitSyntax,
			"%s: [Interface]: PrivateKey: required but missing", source)
	}
	if err := ValidateKey(cfg.PrivateKey, "PrivateKey",
		cfg.Lines["PrivateKey"], source); err != nil {
		return err
	}

	if len(cfg.Addresses) == 0 {
		return refuse(ExitSyntax, "%s: [Interface]: Address: at least one "+
			"address is required for up", source)
	}
	hasV6Address := false
	for index, value := range cfg.Addresses {
		parsed, err := parseAddress(value, cfg.AddressLines[index], source)
		if err != nil {
			return err
		}
		if parsed.Addr().Is6() {
			hasV6Address = true
		}
	}

	for index, value := range cfg.DNS {
		if _, err := parseIP(value, "DNS", cfg.DNSLines[index], source); err != nil {
			return err
		}
	}

	if cfg.Has("MTU") {
		number, err := parseUint(cfg.rawMTU, "MTU", cfg.Lines["MTU"], source, 576, 9000)
		if err != nil {
			return err
		}
		cfg.MTU = number
	}
	if cfg.Has("ListenPort") {
		number, err := parseUint(cfg.rawListenPort, "ListenPort",
			cfg.Lines["ListenPort"], source, 0, 65535)
		if err != nil {
			return err
		}
		cfg.ListenPort = number
	}

	if err := validateTable(cfg); err != nil {
		return err
	}
	if err := validateVersion(cfg); err != nil {
		return err
	}
	if err := validateAWGFields(cfg); err != nil {
		return err
	}
	if err := validateTiming(cfg); err != nil {
		return err
	}
	return validatePeers(cfg, hasV6Address, requireHonourable)
}

// validateTable is _validate_table: auto, off, or a routing table id.
func validateTable(cfg *Config) error {
	value := cfg.rawTable
	switch {
	case value == "" || value == "auto":
		cfg.Table = Table{Kind: TableAuto}
		return nil
	case value == "off":
		cfg.Table = Table{Kind: TableOff}
		return nil
	case uintRe.MatchString(value):
		number, err := parseUint(value, "Table", cfg.TableLine, cfg.Source, 1, 65535)
		if err != nil {
			return err
		}
		cfg.Table = Table{Kind: TableID, ID: number}
		return nil
	}
	return syntax(cfg.Source, cfg.TableLine, "Table",
		"%s: expected auto, off or a routing table id", value)
}

// validateVersion is _validate_version: 3.1 iff a 3.1-only field is present
// when Version is absent; explicitly legacy plus a 3.1-only field is a
// refusal naming the field.
func validateVersion(cfg *Config) error {
	var present31 []string
	for _, field := range AWGFields {
		if _, ok := cfg.AWG[field]; ok && IsAWG31Only(field) {
			present31 = append(present31, field)
		}
	}
	if cfg.Version == "" {
		if len(present31) > 0 {
			cfg.Version = Version31
		} else {
			cfg.Version = VersionLegacy
		}
		return nil
	}
	if cfg.Version != VersionLegacy && cfg.Version != Version31 {
		return syntax(cfg.Source, cfg.Lines["Version"], "Version",
			"%s: expected legacy or 3.1", cfg.Version)
	}
	if cfg.Version == VersionLegacy && len(present31) > 0 {
		field := present31[0]
		return syntax(cfg.Source, cfg.AWGLines[field], field,
			"%s: 3.1-only field present under Version = legacy", field)
	}
	return nil
}

// validateAWGFields is _validate_awg_fields: Jc/Jmin/Jmax are mandatory
// whenever any AWG field is set, and each field is checked by its class.
func validateAWGFields(cfg *Config) error {
	if len(cfg.AWG) > 0 {
		// docs/AWG-CONFIG-GEN.md: the official client refuses AWG fields
		// without Jc/Jmin/Jmax, so all three are mandatory together.
		for _, field := range []string{"Jc", "Jmin", "Jmax"} {
			if _, ok := cfg.AWG[field]; !ok {
				return refuse(ExitSyntax, "%s: [Interface]: %s: required when "+
					"any AmneziaWG parameter is set", cfg.Source, field)
			}
		}
	}
	for _, field := range AWGFields {
		value, ok := cfg.AWG[field]
		if !ok {
			continue
		}
		line := cfg.AWGLines[field]
		switch {
		case IsKeyField(field):
			if err := ValidateKey(value, field, line, cfg.Source); err != nil {
				return err
			}
		case contains(BoolFields, field):
			if !isBoolValue(value) {
				return syntax(cfg.Source, line, field,
					"%s: expected on or off", value)
			}
		case contains(ISpecFields, field):
			if strings.TrimSpace(value) == "" {
				return syntax(cfg.Source, line, field, "empty packet spec")
			}
			if strings.ContainsAny(value, "\x00\n") {
				return syntax(cfg.Source, line, field,
					"packet spec contains a control character")
			}
		case IsRangeField(field):
			if _, err := parseRangeField(value, field, line, cfg.Source,
				RangeMax[field]); err != nil {
				return err
			}
		}
	}
	return nil
}

// The kernel's timing defaults (src/awg_noise.h REJECT_AFTER_TIME and
// REKEY_AFTER_TIME; src/if_awg.c:76-78 REKEY_TIMEOUT and KEEPALIVE_TIMEOUT),
// used when the field is absent or carries the 0-0 unset sentinel.
const (
	defaultRejectAfterTime  = 180
	defaultRekeyAfterTime   = 120
	defaultKeepaliveTimeout = 10
	defaultRekeyTimeout     = 5
)

// timingFields are the five range fields the kernel bounds in the same loop
// of awg_ioctl_check() (src/if_awg.c:3213-3230).
var timingFields = []string{
	"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime",
	"KeepaliveTimeout", "MaxHandshakeAttempts",
}

// validateTiming mirrors the kernel's timing refusals in awg_ioctl_check()
// (src/if_awg.c:3213-3230 and :3267-3315) and in awgctl's userland mirror
// (sbin/awgctl/awgctl.c:1199-1223):
//
//   - a range whose low end is 0 and whose high end is not 0 is not the 0-0
//     unset sentinel: awg_range_pick() can return 0 for it, so the kernel
//     refuses it;
//   - the effective reject low end must exceed the effective margin
//     keepalive_lo + rekey_lo (defaults 10 + 5), so equality is refused;
//   - the effective high ends must satisfy rekey_hi < reject_hi, with the
//     kernel defaults for an absent or 0-0 field.
//
// These are field-level rules, so ValidateForCheck applies them too:
// awg-config-gen's `check` must refuse what `up` refuses.
func validateTiming(cfg *Config) error {
	for _, field := range timingFields {
		value, ok := cfg.AWG[field]
		if !ok {
			continue
		}
		low, high := timingRange(value)
		if low == 0 && high != 0 {
			return syntax(cfg.Source, cfg.AWGLines[field], field,
				"%s: range with low end 0 and high end %d is not the unset sentinel (only 0-0 is); the kernel refuses it",
				value, high)
		}
	}

	effectiveLow := func(field string, fallback int) int {
		value, ok := cfg.AWG[field]
		if !ok {
			return fallback
		}
		low, high := timingRange(value)
		if low == 0 && high == 0 {
			return fallback
		}
		return low
	}
	rejectLow := effectiveLow("RejectAfterTime", defaultRejectAfterTime)
	keepaliveLow := effectiveLow("KeepaliveTimeout", defaultKeepaliveTimeout)
	rekeyLow := effectiveLow("RekeyTimeout", defaultRekeyTimeout)
	margin := keepaliveLow + rekeyLow
	if rejectLow <= margin {
		field := "RejectAfterTime"
		if _, ok := cfg.AWG["RejectAfterTime"]; !ok {
			if _, ok := cfg.AWG["KeepaliveTimeout"]; ok {
				field = "KeepaliveTimeout"
			} else if _, ok := cfg.AWG["RekeyTimeout"]; ok {
				field = "RekeyTimeout"
			}
		}
		return syntax(cfg.Source, cfg.AWGLines[field], field,
			"RejectAfterTime low %d must exceed KeepaliveTimeout + RekeyTimeout (%d); the kernel refuses reject <= keepalive + rekey",
			rejectLow, margin)
	}

	rejectHigh := defaultRejectAfterTime
	if value, ok := cfg.AWG["RejectAfterTime"]; ok {
		low, high := timingRange(value)
		if low != 0 || high != 0 {
			rejectHigh = high
		}
	}
	rekeyHigh := defaultRekeyAfterTime
	if value, ok := cfg.AWG["RekeyAfterTime"]; ok {
		low, high := timingRange(value)
		if low != 0 || high != 0 {
			rekeyHigh = high
		}
	}
	if rekeyHigh >= rejectHigh {
		field := "RekeyAfterTime"
		if _, ok := cfg.AWG["RekeyAfterTime"]; !ok {
			field = "RejectAfterTime"
		}
		return syntax(cfg.Source, cfg.AWGLines[field], field,
			"RekeyAfterTime high %d must be below RejectAfterTime high %d",
			rekeyHigh, rejectHigh)
	}
	return nil
}

// timingRange reads a "n" or "lo-hi" value already accepted by
// parseRangeField: a single value is the lo == hi range of 0-0 semantics.
func timingRange(value string) (low, high int) {
	if lowText, highText, ok := strings.Cut(value, "-"); ok {
		low, _ = strconv.Atoi(lowText)
		high, _ = strconv.Atoi(highText)
		return low, high
	}
	low, _ = strconv.Atoi(value)
	return low, low
}

func isBoolValue(value string) bool {
	switch value {
	case "on", "off", "0", "1", "true", "false":
		return true
	}
	return false
}

// validatePeers is _validate_peers: every peer needs a key and routes, and an
// IPv6 route the interface cannot honour is AWG-011 — a refusal, not a
// warning with success.
func validatePeers(cfg *Config, hasV6Address bool, requireHonourable bool) error {
	for _, peer := range cfg.Peers {
		where := "peer at line " + strconv.Itoa(peer.Line)
		if peer.PublicKey == "" {
			return refuse(ExitSyntax,
				"%s: [Peer] (%s): PublicKey: required but missing",
				cfg.Source, where)
		}
		if err := ValidateKey(peer.PublicKey, "PublicKey",
			peer.Lines["PublicKey"], cfg.Source); err != nil {
			return err
		}
		if peer.PresharedKey != "" {
			if err := ValidateKey(peer.PresharedKey, "PresharedKey",
				peer.Lines["PresharedKey"], cfg.Source); err != nil {
				return err
			}
		}
		if len(peer.AllowedIPs) == 0 {
			return refuse(ExitSyntax,
				"%s: [Peer] (%s): AllowedIPs: at least one entry is required",
				cfg.Source, where)
		}
		for index, value := range peer.AllowedIPs {
			line := peer.AllowedIPLines[index]
			network, err := ParseNetwork(value, "AllowedIPs", line, cfg.Source)
			if err != nil {
				return err
			}
			if requireHonourable && network.Addr().Is6() && !hasV6Address {
				return syntax(cfg.Source, line, "AllowedIPs",
					"%s: IPv6 route cannot be honoured: the interface has "+
						"no IPv6 Address", value)
			}
		}
		if peer.Endpoint != "" {
			parsed, err := ParseEndpoint(peer.Endpoint, peer.EndpointLine, cfg.Source)
			if err != nil {
				return err
			}
			peer.EndpointHost = parsed.Host
			peer.EndpointPort = parsed.Port
			peer.EndpointIsLiteral = parsed.Literal
			peer.EndpointFamily = parsed.Family
			if parsed.Literal {
				peer.EndpointIP = parsed.Host
			}
		}
		if peer.Has("PersistentKeepalive") {
			// awg-quick parses this as a single uint and so does the oracle of
			// awg-quick. awg-config-gen's `check` accepts the 3.1 keepalive
			// range (`25-35`) that its own generator writes, so in check mode a
			// range is validated as a range instead of being refused as "not an
			// integer" — otherwise `check` refuses the generator's own output.
			if !requireHonourable && strings.Contains(peer.rawKeepalive, "-") {
				if _, err := parseRangeField(peer.rawKeepalive, "PersistentKeepalive",
					peer.Lines["PersistentKeepalive"], cfg.Source, 65535); err != nil {
					return err
				}
			} else {
				number, err := parseUint(peer.rawKeepalive, "PersistentKeepalive",
					peer.Lines["PersistentKeepalive"], cfg.Source, 0, 65535)
				if err != nil {
					return err
				}
				peer.Keepalive = number
			}
		}
	}
	return nil
}
