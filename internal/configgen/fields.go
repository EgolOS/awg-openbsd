// SPDX-License-Identifier: ISC

package configgen

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// FieldKind represents the type of an AWG field.
type FieldKind int

const (
	KindUint     FieldKind = iota // decimal scalar
	KindRange                     // "lo" or "lo-hi"
	KindBool                      // on/off
	KindISpec                     // packet-template string
	KindKey                       // 44-char base64
	KindEndpoint                  // host:port
	KindCIDRList                  // comma-separated CIDRs
	KindIPList                    // comma-separated IPs
)

// FieldSpec describes an AWG field.
type FieldSpec struct {
	Name     string
	Section  string // "Interface" or "Peer"
	Kind     FieldKind
	Maximum  uint64 // for KindUint and KindRange
	AppAware bool   // recognised by the official app
}

// FIELDS is the complete field table, matching the Python tool.
var FIELDS = []FieldSpec{
	{"Jc", "Interface", KindUint, 64, true},
	{"Jmin", "Interface", KindUint, 1500, true},
	{"Jmax", "Interface", KindUint, 1500, true},
	{"S1", "Interface", KindUint, 150, true},
	{"S2", "Interface", KindUint, 150, true},
	{"S3", "Interface", KindUint, 64, true},
	{"S4", "Interface", KindUint, 1280, true},
	{"H1", "Interface", KindRange, 4294967295, true},
	{"H2", "Interface", KindRange, 4294967295, true},
	{"H3", "Interface", KindRange, 4294967295, true},
	{"H4", "Interface", KindRange, 4294967295, true},
	{"I1", "Interface", KindISpec, 0, true},
	{"I2", "Interface", KindISpec, 0, true},
	{"I3", "Interface", KindISpec, 0, true},
	{"I4", "Interface", KindISpec, 0, true},
	{"I5", "Interface", KindISpec, 0, true},
	{"HeaderProtectionKey", "Interface", KindKey, 0, true},
	{"ContentPaddingAddition", "Interface", KindRange, 65535, true},
	{"RekeyAfterTime", "Interface", KindRange, 65535, true},
	{"RekeyTimeout", "Interface", KindRange, 65535, true},
	{"RejectAfterTime", "Interface", KindRange, 65535, true},
	{"KeepaliveTimeout", "Interface", KindRange, 65535, true},
	{"MaxHandshakeAttempts", "Interface", KindRange, 65535, true},
	{"RandomTrailers", "Interface", KindBool, 0, true},
	{"DisableCookies", "Interface", KindBool, 0, true},
	// Peer section
	{"PublicKey", "Peer", KindKey, 0, true},
	{"PresharedKey", "Peer", KindKey, 0, true},
	{"Endpoint", "Peer", KindEndpoint, 0, true},
	{"AllowedIPs", "Peer", KindCIDRList, 0, true},
	{"PersistentKeepalive", "Peer", KindRange, 43200, true},
	// Interface keys that are not AWG-specific
	{"PrivateKey", "Interface", KindKey, 0, true},
	{"Address", "Interface", KindCIDRList, 0, true},
	{"DNS", "Interface", KindIPList, 0, true},
	{"ListenPort", "Interface", KindUint, 65535, true},
	{"MTU", "Interface", KindUint, 9000, true},
}

// FIELD_BY_NAME maps lowercased field name to its spec.
var FIELD_BY_NAME = make(map[string]FieldSpec)

// FIELD_MIN holds the minimum values for S1-S4 (12).
var FIELD_MIN = map[string]int{
	"S1": 12, "S2": 12, "S3": 12, "S4": 12, "MTU": 576,
}

// FIELDS_31 are the 3.1-only fields.
var FIELDS_31 = []string{
	"S3", "S4", "HeaderProtectionKey", "ContentPaddingAddition",
	"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime",
	"KeepaliveTimeout", "MaxHandshakeAttempts", "RandomTrailers",
	"DisableCookies",
}

// FIELDS_REQUIRED are the nine fields required whenever AWG parameters are present.
var FIELDS_REQUIRED = []string{"Jc", "Jmin", "Jmax", "S1", "S2", "H1", "H2", "H3", "H4"}

// PROFILES maps profile name to the list of AWG fields it emits.
var PROFILES = map[string][]string{
	"minimal":  {"Jc", "Jmin", "Jmax", "S1", "S2", "H1", "H2", "H3", "H4"},
	"legacy":   {"Jc", "Jmin", "Jmax", "S1", "S2", "H1", "H2", "H3", "H4"},
	"3.1-core": {"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4", "HeaderProtectionKey"},
	"3.1-full": {"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4", "I1", "HeaderProtectionKey", "ContentPaddingAddition", "RekeyAfterTime", "RekeyTimeout", "RejectAfterTime", "KeepaliveTimeout", "MaxHandshakeAttempts", "RandomTrailers"},
	"max":      {"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5", "HeaderProtectionKey", "ContentPaddingAddition", "RekeyAfterTime", "RekeyTimeout", "RejectAfterTime", "KeepaliveTimeout", "MaxHandshakeAttempts", "RandomTrailers", "DisableCookies"},
}

var PROFILE_ORDER = []string{"minimal", "legacy", "3.1-core", "3.1-full", "max"}

const DEFAULT_PROFILE = "minimal"

var BASE_DEFAULTS = map[string]string{
	"Jc": "4", "Jmin": "10", "Jmax": "50", "S1": "26", "S2": "33",
}

var PROFILE_DEFAULTS = map[string]map[string]string{
	"minimal": {
		"Jc": "4", "Jmin": "10", "Jmax": "50", "S1": "26", "S2": "33",
		"H1": "1737146616", "H2": "705704376", "H3": "391058102", "H4": "2103979647",
	},
	"legacy": {
		"Jc": "4", "Jmin": "10", "Jmax": "50", "S1": "26", "S2": "33",
		"H1": "1737146616", "H2": "705704376", "H3": "391058102", "H4": "2103979647",
	},
	"3.1-core": {
		"Jc": "4", "Jmin": "10", "Jmax": "50", "S1": "26", "S2": "33",
		"S3": "18", "S4": "24",
		"H1": "1737146616-1737146716", "H2": "705704376-705704476",
		"H3": "391058102-391058202", "H4": "2103979647-2103979747",
	},
	"3.1-full": {
		"Jc": "4", "Jmin": "10", "Jmax": "50", "S1": "26", "S2": "33",
		"S3": "18", "S4": "24",
		"H1": "1737146616-1737146716", "H2": "705704376-705704476",
		"H3": "391058102-391058202", "H4": "2103979647-2103979747",
		"I1":                     "<r 2><b 0x858000010001000000000669636c6f756403636f6d0000010001c00c000100010000105a00044d583737>",
		"ContentPaddingAddition": "0-32",
		"RekeyAfterTime":         "100-120", "RekeyTimeout": "3-7",
		"RejectAfterTime": "150-180", "KeepaliveTimeout": "5-15",
		"MaxHandshakeAttempts": "15-20", "RandomTrailers": "on",
	},
	"max": {
		"Jc": "4", "Jmin": "10", "Jmax": "50", "S1": "26", "S2": "33",
		"S3": "18", "S4": "24",
		"H1": "1737146616-1737146716", "H2": "705704376-705704476",
		"H3": "391058102-391058202", "H4": "2103979647-2103979747",
		"I1":                     "<r 2><b 0x858000010001000000000669636c6f756403636f6d0000010001c00c000100010000105a00044d583737>",
		"I2":                     "<b 0x0f000001000100000000000000002c000001>",
		"I3":                     "<r 4><t>",
		"I4":                     "<rc 6><rd 3>",
		"I5":                     "<b 0x00040001><rd 4>",
		"ContentPaddingAddition": "10-100",
		"RekeyAfterTime":         "100-120", "RekeyTimeout": "3-7",
		"RejectAfterTime": "150-180", "KeepaliveTimeout": "5-15",
		"MaxHandshakeAttempts": "15-20",
		"RandomTrailers":       "on", "DisableCookies": "on",
	},
}

var PROFILE_KEEPALIVE = map[string]string{
	"minimal": "25", "legacy": "25", "3.1-core": "25", "3.1-full": "25-35", "max": "25-35",
}

const DEFAULT_DNS = "10.8.0.1"
const DNS_NONE = "none"

const WG_WIRE_OVERHEAD = 80
const TRAILER_BUDGET = 64

var RANGE_RE = regexp.MustCompile(`^(\d+)(?:-(\d+))?$`)
var ISPEC_TAG_RE = regexp.MustCompile(`^<\s*([a-z]{1,2})(?:\s+(\S+))?\s*>\$`)
var KEY_RE = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)
var HOSTNAME_LABEL_RE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)

var ISPEC_TAGS_KERNEL = map[string]bool{"b": true, "c": true, "t": true, "r": true, "rc": true, "rd": true}
var ISPEC_TAGS_APP = map[string]bool{"b": true, "t": true, "r": true, "rc": true, "rd": true, "d": true, "ds": true, "dz": true}
var ISPEC_TAGS = map[string]bool{"b": true, "t": true, "r": true, "rc": true, "rd": true}
var ISPEC_TAGS_SERVER_ONLY = map[string]bool{"c": true}
var ISPEC_TAGS_APP_ONLY = map[string]bool{"d": true, "ds": true, "dz": true}

const SECRET_MARKER = "<set, not printed>"
const TOOL_VERSION = "1"

func init() {
	for _, f := range FIELDS {
		FIELD_BY_NAME[strings.ToLower(f.Name)] = f
	}
}

// GenError is a refusal the operator has to act on; exit code 1.
type GenError struct {
	Message string
}

func (e *GenError) Error() string { return e.Message }

func refuse(format string, args ...any) *GenError {
	return &GenError{Message: fmt.Sprintf(format, args...)}
}

// pyRepr renders a user-supplied string the way the oracle's messages do: the
// Python %r conversion wraps it in quotes and escapes what a terminal would not
// show. The refusal text is part of the contract the parity tests compare, so
// the quoting has to match and not only the words.
//
// Python 3 keeps a *printable* non-ASCII character as it is: "--dns caf" with
// an e-acute is quoted as that word, not as 'caf\xe9'. Everything else is
// escaped by width: \xXX below 0x100, \uXXXX below 0x10000, \UXXXXXXXX above.
// A byte that is not valid UTF-8 reaches Python's str as the surrogate
// U+DC00+byte (argv is decoded with surrogateescape) and repr escapes that
// surrogate, so the raw byte is what the operator reads back: a lone 0xff
// argument comes back as '\udcff'.
//
// unicode.IsPrint is the same rule Python's str.isprintable() states: both
// keep L, M, N, P, S and the ASCII space, and drop Cc, Cf, Cs, Co, Cn, Zl, Zp
// and Zs. Dumping both tables and diffing them leaves 4803 code points Go calls
// printable and Python does not, every one of them category Cn: Go's Unicode
// data is newer than the oracle's 16.0.0 and has assigned those code points.
// The rule is therefore exact; the data is one Unicode version ahead.
func pyRepr(value string) string {
	quote := byte('\'')
	if strings.Contains(value, "'") && !strings.Contains(value, "\"") {
		quote = '"'
	}
	var out strings.Builder
	out.WriteByte(quote)
	for index := 0; index < len(value); {
		if value[index] < utf8.RuneSelf {
			pyReprRune(&out, rune(value[index]), quote)
			index++
			continue
		}
		r, size := utf8.DecodeRuneInString(value[index:])
		if r == utf8.RuneError && size == 1 {
			// Not UTF-8: the oracle sees the surrogateescape surrogate.
			fmt.Fprintf(&out, "\\udc%02x", value[index])
			index++
			continue
		}
		pyReprRune(&out, r, quote)
		index += size
	}
	out.WriteByte(quote)
	return out.String()
}

// pyReprRune writes one already-decoded rune the way Python's repr does.
func pyReprRune(out *strings.Builder, r rune, quote byte) {
	switch {
	case r == '\\':
		out.WriteString(`\\`)
	case r == '\n':
		out.WriteString(`\n`)
	case r == '\r':
		out.WriteString(`\r`)
	case r == '\t':
		out.WriteString("\\t")
	case r == rune(quote):
		out.WriteByte('\\')
		out.WriteRune(r)
	case r < 0x20 || r == 0x7f:
		fmt.Fprintf(out, "\\x%02x", r)
	case r < 0x7f || unicode.IsPrint(r):
		out.WriteRune(r)
	case r < 0x100:
		fmt.Fprintf(out, "\\x%02x", r)
	case r < 0x10000:
		fmt.Fprintf(out, "\\u%04x", r)
	default:
		fmt.Fprintf(out, "\\U%08x", r)
	}
}

// parseRange parses "n" or "lo-hi" and returns (lo, hi).
func parseRange(value string, maximum uint64, name string) (int, int, error) {
	m := RANGE_RE.FindStringSubmatch(value)
	if m == nil {
		return 0, 0, refuse("%s: %s is not a number or a lo-hi range", name, pyRepr(value))
	}
	lo, _ := strconv.Atoi(m[1])
	hi := lo
	if m[2] != "" {
		hi, _ = strconv.Atoi(m[2])
	}
	if hi < lo {
		return 0, 0, refuse("%s: range %s is inverted (low must be <= high)", name, value)
	}
	if uint64(hi) > maximum {
		return 0, 0, refuse("%s: range %s exceeds the maximum %d", name, value, maximum)
	}
	return lo, hi, nil
}

func checkKey(value, name string) ([]byte, error) {
	if !KEY_RE.MatchString(value) {
		return nil, refuse("%s: %s is not a 44-character base64 key", name, pyRepr(value))
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, refuse("%s: %s is not valid base64", name, pyRepr(value))
	}
	if len(raw) != 32 {
		return nil, refuse("%s: decodes to %d bytes, expected 32", name, len(raw))
	}
	return raw, nil
}

func ispecTagsIn(value string) []string {
	var found []string
	rest := value
	for {
		start := strings.Index(rest, "<")
		if start == -1 {
			return found
		}
		end := strings.Index(rest[start:], ">")
		if end == -1 {
			return found
		}
		end += start
		parts := strings.Fields(rest[start+1 : end])
		if len(parts) > 0 && !contains(found, parts[0]) {
			found = append(found, parts[0])
		}
		rest = rest[end+1:]
	}
}

func ispecWarnings(name, value string) []string {
	var out []string
	for _, key := range ispecTagsIn(value) {
		if ISPEC_TAGS_SERVER_ONLY[key] {
			out = append(out, fmt.Sprintf("%s: <%s> is accepted by the awg-openbsd kernel but not by amneziawg-go (device/obf.go obfBuilders); the official app refuses the template -- drop it or move it to the server side", name, key))
		} else if ISPEC_TAGS_APP_ONLY[key] {
			out = append(out, fmt.Sprintf("%s: <%s> is an amneziawg-go tag with no kernel equivalent (src/if_awg.c awg_ispec_parse); this server refuses it", name, key))
		}
	}
	return out
}

func checkISpec(value, name string) error {
	if value == "" {
		return refuse("%s: empty packet template", name)
	}
	if len(value) >= 8192 {
		return refuse("%s: template is 8192 characters or more", name)
	}
	rest := value
	total := 0
	for {
		start := strings.Index(rest, "<")
		if start == -1 {
			break
		}
		end := strings.Index(rest[start:], ">")
		if end == -1 {
			return refuse("%s: missing '>' in %s", name, pyRepr(value))
		}
		end += start
		tag := strings.TrimSpace(rest[start+1 : end])
		parts := strings.Fields(tag)
		if len(parts) == 0 {
			return refuse("%s: empty tag in %s", name, pyRepr(value))
		}
		key, val := parts[0], ""
		if len(parts) > 1 {
			val = parts[1]
		}
		if !(ISPEC_TAGS_KERNEL[key] || ISPEC_TAGS_APP[key]) {
			return refuse("%s: unknown tag <%s>", name, key)
		}
		if key == "b" {
			hexval := val
			if strings.HasPrefix(strings.ToLower(val), "0x") {
				hexval = val[2:]
			}
			if hexval == "" || len(hexval)%2 != 0 || !isHex(hexval) {
				return refuse("%s: <b %s> is not an even number of hex digits", name, val)
			}
			total += len(hexval) / 2
		} else if key == "r" || key == "rc" || key == "rd" {
			if !isDigits(val) {
				return refuse("%s: <%s %s> needs a byte count", name, key, val)
			}
			total += atoi(val)
		}
		if total > 65535 {
			return refuse("%s: template expands past 65535 bytes", name)
		}
		rest = rest[end+1:]
	}
	return nil
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// fieldOr is the oracle's fields.get(name, fallback), presence and all: a
// dropped field takes the fallback, a field the run set takes its own value.
func fieldOr(fields map[string]string, name, fallback string) string {
	if v, ok := fields[name]; ok {
		return v
	}
	return fallback
}

func contains(haystack []string, needle string) bool {
	for _, h := range haystack {
		if h == needle {
			return true
		}
	}
	return false
}

func splitList(value string) []string {
	if value == "" {
		return nil
	}
	parts := regexp.MustCompile(`[,\s]+`).Split(value, -1)
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func uintError(name, value string, maximum uint64) string {
	if !regexp.MustCompile(`^\d+$`).MatchString(value) {
		return fmt.Sprintf("%s: %s is not a number", name, pyRepr(value))
	}
	minimum := 0
	if m, ok := FIELD_MIN[name]; ok {
		minimum = m
	}
	n, _ := strconv.Atoi(value)
	if n < minimum || uint64(n) > maximum {
		return fmt.Sprintf("%s: %s is outside %d..%d", name, pyRepr(value), minimum, maximum)
	}
	return ""
}

func parseSubnet(text string) (netip.Prefix, error) {
	prefix, err := netip.ParsePrefix(text)
	if err != nil {
		return netip.Prefix{}, refuse("bad subnet %s: %v", pyRepr(text), err)
	}
	if prefix.Addr().Is4() && prefix.Bits() > 30 {
		return netip.Prefix{}, refuse("subnet %s is too small to host a tunnel", prefix)
	}
	if prefix.Addr().Is6() && prefix.Bits() > 126 {
		return netip.Prefix{}, refuse("subnet %s is too small to host a tunnel", prefix)
	}
	return prefix.Masked(), nil
}

func parseExclude(text string) (netip.Prefix, error) {
	prefix, err := netip.ParsePrefix(text)
	if err != nil {
		return netip.Prefix{}, refuse("bad exclusion %s: %v", pyRepr(text), err)
	}
	return prefix.Masked(), nil
}

func ipsOutside(allowedIPs []string, networks []netip.Prefix) []string {
	var outside []string
	for _, item := range allowedIPs {
		cidr, err := netip.ParsePrefix(item)
		if err != nil {
			outside = append(outside, item)
			continue
		}
		inside := false
		for _, net := range networks {
			if cidr.Addr().Is4() == net.Addr().Is4() && containsPrefix(net, cidr) {
				inside = true
				break
			}
		}
		if !inside {
			outside = append(outside, item)
		}
	}
	return outside
}

func containsPrefix(net, cidr netip.Prefix) bool {
	if net.Addr().Is4() != cidr.Addr().Is4() {
		return false
	}
	if net.Bits() > cidr.Bits() {
		return false
	}
	// Use Masked() on Prefix to get the network address
	maskedNet := netip.PrefixFrom(net.Addr(), net.Bits()).Masked()
	maskedCidr := netip.PrefixFrom(cidr.Addr(), net.Bits()).Masked()
	return maskedNet.Addr() == maskedCidr.Addr()
}

func interfaceNetworks(value string) []netip.Prefix {
	var networks []netip.Prefix
	for _, item := range splitList(value) {
		prefix, err := netip.ParsePrefix(item)
		if err == nil {
			networks = append(networks, prefix.Masked())
		}
	}
	return networks
}

// resolveEndpoint fills in the default port when the operator omitted it and
// hands the result to awgconf.ParseEndpoint, the single endpoint grammar the
// config parser and `check` use. One parser means a bad host, a bracketed
// non-address, an invalid port or a stray colon is refused here exactly as it
// would be in a hand-written config.
func resolveEndpoint(value string, port int) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", refuse("--endpoint must not be empty")
	}
	if port < 1 || port > 65535 {
		return "", refuse("--port must be 1..65535")
	}

	candidate := text
	switch {
	case strings.HasPrefix(text, "["):
		if end := strings.IndexByte(text, ']'); end >= 0 && text[end+1:] == "" {
			candidate = text + ":" + strconv.Itoa(port)
		}
	case !strings.Contains(text, ":"):
		candidate = text + ":" + strconv.Itoa(port)
	case strings.Count(text, ":") > 1:
		if _, err := netip.ParseAddr(text); err == nil {
			candidate = "[" + text + "]:" + strconv.Itoa(port)
		}
	}

	parsed, err := awgconf.ParseEndpoint(candidate, 0, "--endpoint")
	if err != nil {
		if strings.HasPrefix(text, "[") {
			return "", refuse("--endpoint %s is not a valid [IPv6] or [IPv6]:port", pyRepr(value))
		}
		if strings.ContainsAny(text, " 	\r\n") || !strings.Contains(text, ":") {
			return "", refuse("--endpoint %s is not a valid hostname or address", pyRepr(value))
		}
		return "", refuse("--endpoint %s is not a valid host:port", pyRepr(value))
	}

	host := parsed.Host
	if parsed.Family == 6 {
		host = "[" + host + "]"
	}
	return host + ":" + strconv.Itoa(parsed.Port), nil
}

func reservedHost(addr netip.Addr, net netip.Prefix) string {
	if addr.Is4() {
		if net.Bits() < 31 && (addr == net.Addr() || addr == lastAddrInPrefix(net)) {
			if addr == net.Addr() {
				return fmt.Sprintf("%s is the network address of %s", addr, net)
			}
			return fmt.Sprintf("%s is the broadcast address of %s", addr, net)
		}
		if addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
			return fmt.Sprintf("%s is a reserved IPv4 address", addr)
		}
	} else {
		loopback, _ := netip.ParseAddr("::1")
		unspecified, _ := netip.ParseAddr("::")
		if addr == loopback {
			return "::1 is loopback and can never be a tunnel address"
		}
		if addr == unspecified {
			return ":: is the unspecified address"
		}
		if addr == net.Addr() {
			return fmt.Sprintf("%s is the subnet-router anycast address of %s", addr, net)
		}
		if addr.IsLinkLocalUnicast() {
			return fmt.Sprintf("%s is link-local and cannot be reached through the tunnel", addr)
		}
		if addr.IsMulticast() {
			return fmt.Sprintf("%s is multicast", addr)
		}
		addr16 := addr.As16()
		if addr16[0] == 0 && addr16[1] == 0 && (addr16[2] == 0 || addr16[2] == 1) {
			return fmt.Sprintf("%s is in the IETF Protocol Assignments block", addr)
		}
	}
	return ""
}

func subnetUnusable(net netip.Prefix) string {
	if net.Addr().Is4() {
		if net.Addr().IsLoopback() {
			return fmt.Sprintf("%s is a loopback subnet and cannot be a tunnel subnet", net)
		}
		if net.Addr().IsLinkLocalUnicast() {
			return fmt.Sprintf("%s is a link-local subnet and cannot be a tunnel subnet", net)
		}
		if net.Addr().IsMulticast() {
			return fmt.Sprintf("%s is a multicast subnet and cannot be a tunnel subnet", net)
		}
		if net.Addr().IsUnspecified() {
			return fmt.Sprintf("%s is a reserved subnet and cannot be a tunnel subnet", net)
		}
	} else {
		first := net.Addr().Next()
		if first.IsLinkLocalUnicast() || first.IsMulticast() || first.IsLoopback() || first.IsUnspecified() {
			first16 := first.As16()
			if first16[0] == 0xfe && (first16[1]&0xc0) == 0x80 {
				return fmt.Sprintf("%s is a link-local subnet and cannot be a tunnel subnet", net)
			}
			if first16[0] == 0xff {
				return fmt.Sprintf("%s is a multicast subnet and cannot be a tunnel subnet", net)
			}
			if first16[0] == 0 && first16[1] == 0 && first16[2] == 0 && first16[3] == 1 {
				return fmt.Sprintf("%s is a loopback subnet and cannot be a tunnel subnet", net)
			}
			if first16[0] == 0 && first16[1] == 0 && (first16[2] == 0 || first16[2] == 1) {
				return fmt.Sprintf("%s is a reserved for protocol assignments subnet and cannot be a tunnel subnet", net)
			}
		}
	}
	return ""
}

// Allocator manages explicit subnet, explicit exclusions, no surprises.
type Allocator struct {
	subnets  []netip.Prefix
	excludes []netip.Prefix
	used     map[netip.Addr]bool
}

const SCAN_LIMIT = 4096

func NewAllocator(subnets []netip.Prefix, excludes []string) (*Allocator, error) {
	a := &Allocator{
		subnets: subnets,
		used:    make(map[netip.Addr]bool),
	}
	for _, e := range excludes {
		ex, err := parseExclude(e)
		if err != nil {
			return nil, err
		}
		a.excludes = append(a.excludes, ex)
	}
	for _, net := range a.subnets {
		if err := subnetUnusable(net); err != "" {
			return nil, refuse("%s", err)
		}
		for _, other := range a.excludes {
			if containsPrefix(net, other) || containsPrefix(other, net) {
				return nil, refuse("tunnel subnet %s overlaps excluded %s", net, other)
			}
		}
	}
	for i, net := range a.subnets {
		for _, other := range a.subnets[i+1:] {
			if containsPrefix(net, other) || containsPrefix(other, net) {
				return nil, refuse("tunnel subnets %s and %s overlap", net, other)
			}
		}
	}
	return a, nil
}

func (a *Allocator) claim(addrText, why string) (netip.Addr, netip.Prefix, error) {
	addr, err := netip.ParseAddr(addrText)
	if err != nil {
		return netip.Addr{}, netip.Prefix{}, refuse("%s %s is not a valid address", why, addrText)
	}
	var net netip.Prefix
	found := false
	for _, candidate := range a.subnets {
		if containsPrefix(candidate, netip.PrefixFrom(addr, candidate.Bits())) {
			net = candidate
			found = true
			break
		}
	}
	if !found {
		var strs []string
		for _, n := range a.subnets {
			strs = append(strs, n.String())
		}
		return netip.Addr{}, netip.Prefix{}, refuse("%s %s is outside the tunnel subnet(s) %s", why, addr, strings.Join(strs, ", "))
	}
	for _, excluded := range a.excludes {
		if containsPrefix(excluded, netip.PrefixFrom(addr, excluded.Bits())) {
			return netip.Addr{}, netip.Prefix{}, refuse("%s %s falls inside excluded subnet %s", why, addr, excluded)
		}
	}
	if bad := reservedHost(addr, net); bad != "" {
		return netip.Addr{}, netip.Prefix{}, refuse("%s refused: %s", why, bad)
	}
	if a.used[addr] {
		return netip.Addr{}, netip.Prefix{}, refuse("duplicate address %s (already allocated to a peer)", addr)
	}
	a.used[addr] = true
	return addr, net, nil
}

func (a *Allocator) allocate(family int) (netip.Addr, netip.Prefix, error) {
	for _, net := range a.subnets {
		if net.Addr().Is4() && family != 4 {
			continue
		}
		if net.Addr().Is6() && family != 6 {
			continue
		}
		if net.Addr().Is4() {
			first := net.Addr().Next()
			// The last *host* address: the last address of the prefix is the
			// IPv4 broadcast, which is never allocable.
			last := lastAddrInPrefix(net).Prev()
			for i := 0; i < SCAN_LIMIT; i++ {
				if first.Compare(last) > 0 {
					break
				}
				if a.used[first] {
					first = first.Next()
					continue
				}
				if containsAny(first, a.excludes) {
					first = first.Next()
					continue
				}
				if reservedHost(first, net) != "" {
					first = first.Next()
					continue
				}
				a.used[first] = true
				return first, net, nil
			}
		} else {
			first := net.Addr().Next()
			// IPv6 has no broadcast: the last address of the prefix is a host,
			// and the walk must not stop before it.
			last := lastAddrInPrefix(net)
			for i := 0; i < SCAN_LIMIT; i++ {
				if first.Compare(last) > 0 {
					break
				}
				if a.used[first] {
					first = first.Next()
					continue
				}
				if containsAny(first, a.excludes) {
					first = first.Next()
					continue
				}
				if reservedHost(first, net) != "" {
					first = first.Next()
					continue
				}
				a.used[first] = true
				return first, net, nil
			}
		}
	}
	return netip.Addr{}, netip.Prefix{}, refuse("no free address left in the IPv%d tunnel subnet", family)
}

// lastAddrInPrefix is the highest address inside the prefix — the broadcast for
// IPv4, the last interface identifier for IPv6.
func lastAddrInPrefix(net netip.Prefix) netip.Addr {
	bits := net.Bits()
	setHostBits := func(size int, set func(int, byte)) {
		for i := 0; i < size; i++ {
			switch {
			case 8*i >= bits:
				set(i, 0xFF)
			case bits-8*i < 8:
				set(i, byte(0xFF>>(uint(bits)-8*uint(i))))
			}
		}
	}
	if net.Addr().Is4() {
		addr := net.Addr().As4()
		setHostBits(4, func(i int, mask byte) { addr[i] |= mask })
		return netip.AddrFrom4(addr)
	}
	addr := net.Addr().As16()
	setHostBits(16, func(i int, mask byte) { addr[i] |= mask })
	return netip.AddrFrom16(addr)
}

func containsAny(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if containsPrefix(p, netip.PrefixFrom(addr, p.Bits())) {
			return true
		}
	}
	return false
}
