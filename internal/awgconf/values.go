// SPDX-License-Identifier: ISC

package awgconf

import (
	"encoding/base64"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// The four regexes of the Python implementation. They are kept as regexes so
// that the accepted alphabet is the same character for character:
//
//	_KEY_B64        ^[A-Za-z0-9+/]{43}=$
//	_UINT           ^[0-9]+$
//	_RANGE          ^([0-9]+)-([0-9]+)$
//	_HOSTNAME_LABEL ^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$
var (
	keyB64Re        = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)
	uintRe          = regexp.MustCompile(`^[0-9]+$`)
	rangeRe         = regexp.MustCompile(`^([0-9]+)-([0-9]+)$`)
	hostnameLabelRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)
)

// parseUint is _parse_uint: decimal digits only, then a closed range check.
func parseUint(value, key string, line int, source string, minimum, maximum int) (int, error) {
	if !uintRe.MatchString(value) {
		return 0, syntax(source, line, key,
			"%s: not an integer (expected %d … %d)", value, minimum, maximum)
	}
	if decimalCompare(value, strconv.Itoa(minimum)) < 0 ||
		decimalCompare(value, strconv.Itoa(maximum)) > 0 {
		return 0, syntax(source, line, key,
			"%s: out of range %d … %d", value, minimum, maximum)
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		// Unreachable: the bounds check above already proved the value fits.
		return 0, syntax(source, line, key,
			"%s: out of range %d … %d", value, minimum, maximum)
	}
	return number, nil
}

// parseRangeField is _parse_range_field: accept "n" or "lo-hi" with lo <= hi
// (spec §3.4), and return the value unchanged so the renderer emits exactly
// what the operator wrote ("08-09" stays "08-09").
func parseRangeField(value, key string, line int, source string, maximum uint64) (string, error) {
	if match := rangeRe.FindStringSubmatch(value); match != nil {
		low, high := match[1], match[2]
		if decimalCompare(low, high) > 0 {
			return "", syntax(source, line, key,
				"%s: range start is greater than range end", value)
		}
		if decimalCompare(high, strconv.FormatUint(maximum, 10)) > 0 {
			return "", syntax(source, line, key,
				"%s: out of range 0 … %d", value, maximum)
		}
		return value, nil
	}
	if uintRe.MatchString(value) {
		if decimalCompare(value, strconv.FormatUint(maximum, 10)) > 0 {
			return "", syntax(source, line, key,
				"%s: out of range 0 … %d", value, maximum)
		}
		return value, nil
	}
	return "", syntax(source, line, key,
		"%s: not an integer or lo-hi range (0 … %d)", value, maximum)
}

// decimalCompare compares two non-empty decimal digit strings numerically,
// leading zeros allowed, and reports -1, 0 or 1.
//
// Python's int() is unbounded, so a 30-digit H range compares correctly there;
// a fixed-width Go integer would overflow and turn a "greater than range end"
// refusal into a different message. Comparing the digit strings is exact and
// keeps the message parity.
func decimalCompare(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// ValidateKey is _validate_key: a key is base64 of exactly 32 bytes — 44
// characters, one "=".
//
// The kernel accepts exactly that (ifconfig_awg.patch AWG_LOAD_KEY: length 44,
// b64_pton must yield 32 bytes), so a hex key or a 43-character string is
// refused here instead of at apply time.
func ValidateKey(value, key string, line int, source string) error {
	if !keyB64Re.MatchString(value) {
		return syntax(source, line, key,
			"invalid key: expected base64 of 32 bytes (44 characters ending in '=')")
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return syntax(source, line, key, "invalid key: not base64")
	}
	if len(raw) != 32 {
		return syntax(source, line, key,
			"invalid key: decodes to %d bytes, expected 32", len(raw))
	}
	if base64.StdEncoding.EncodeToString(raw) != value {
		return syntax(source, line, key, "invalid key: not canonical base64")
	}
	return nil
}

// ParseNetwork is _parse_network: a CIDR of either family, host bits allowed
// and masked off (the Python call is ip_network(value, strict=False)).
//
// It is exported because the route builder and awg-config-gen need the same
// normalisation applied, and because "10.8.0.9/24 means 10.8.0.0/24" is a rule
// worth having in one place.
//
// A scoped IPv6 address ("fe80::1%em0/64") is accepted and the scope is
// dropped, which is what ipaddress does when it masks the network.
func ParseNetwork(value, key string, line int, source string) (netip.Prefix, error) {
	if !strings.Contains(value, "/") {
		return netip.Prefix{}, syntax(source, line, key,
			"%s: prefix length required", value)
	}
	prefix, err := netip.ParsePrefix(withoutScope(value))
	if err != nil {
		maximum := 32
		head := value
		if index := strings.LastIndexByte(value, '/'); index >= 0 {
			head = value[:index]
		}
		if strings.Contains(head, ":") {
			maximum = 128
		}
		return netip.Prefix{}, syntax(source, line, key,
			"%s: invalid prefix length (valid range 0 … %d)", value, maximum)
	}
	return prefix.Masked(), nil
}

// withoutScope drops an IPv6 zone from the address part of a CIDR and the
// leading zeros from the prefix length: a netip.Prefix can carry neither, and
// the oracle's ipaddress accepts both ("fe80::1%em0/64", "10.8.0.2/024").
//
// Only an IPv6 address may carry a scope, so an IPv4 value keeps its scope and
// is refused by the parser exactly as the oracle refuses it.
func withoutScope(value string) string {
	slash := strings.LastIndexByte(value, '/')
	if slash < 0 {
		return value
	}
	head, tail := value[:slash], value[slash+1:]
	if index := strings.LastIndexByte(head, '%'); index >= 0 && strings.Contains(head[:index], ":") {
		head = head[:index]
	}
	if tail != "" && uintRe.MatchString(tail) {
		tail = strings.TrimLeft(tail, "0")
		if tail == "" {
			tail = "0"
		}
	}
	return head + "/" + tail
}

// parseAddress is _parse_address: one address with a prefix length, as
// ip_interface accepts it (spec §4.2: "prefix length required" names the
// value). A scoped IPv6 address is accepted, as the oracle accepts it.
func parseAddress(value string, line int, source string) (netip.Prefix, error) {
	if !strings.Contains(value, "/") {
		return netip.Prefix{}, syntax(source, line, "Address",
			"%s: prefix length required", value)
	}
	address, err := netip.ParsePrefix(withoutScope(value))
	if err != nil {
		return netip.Prefix{}, syntax(source, line, "Address",
			"%s: not a valid address with prefix length", value)
	}
	return address, nil
}

// parseIP is _parse_ip: a literal address, no host name.
func parseIP(value, key string, line int, source string) (netip.Addr, error) {
	address, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Addr{}, syntax(source, line, key,
			"%s: an IP address is required", value)
	}
	return address, nil
}
