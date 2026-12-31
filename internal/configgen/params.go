// SPDX-License-Identifier: ISC

package configgen

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

// MTUInfo holds MTU derivation information.
type MTUInfo struct {
	Tunnel     int     `json:"tunnel"`
	MaxMSS     int     `json:"max_mss"`
	Derivation string  `json:"derivation"`
	Explicit   bool    `json:"explicit"`
	CostBytes  int     `json:"cost_bytes"`
	Warning    *string `json:"warning"`
}

// Params holds all generation parameters.
type Params struct {
	Profile   string
	Name      string
	Iface     string
	Port      int
	Endpoint  string
	PathMTU   int
	DualStack bool
	Subnets   []netip.Prefix
	// NAT6 is the operator's global IPv6 address for NAT66. Empty means "emit
	// no inet6 nat-to rule at all": see PFSnippet for why.
	NAT6       string
	DNS        []string
	DNSLine    string
	DNSNone    bool
	AllowedIPs []string
	Keepalive  string
	// KeepaliveRaw is the operator's explicit --keepalive spelling ("" when
	// the profile default was used). The manifest persists it so `peer` keeps
	// an explicit range instead of falling back to the profile default.
	KeepaliveRaw  string
	PSK           bool
	TrailerBudget int
	Excludes      []string
	// BlockDOT restores the strict per-peer { 53, 853 } DNS block. The default
	// leaves port 853 open through the tunnel so Android Private DNS (DoT)
	// works without weakening port 53: DoT still exits via the VPN.
	BlockDOT  bool
	Allocator *Allocator
	Fields    map[string]string
	Protocol  string
	MTU       MTUInfo
	Seeded    bool
}

// ParamsArgs holds the raw CLI arguments for building Params.
type ParamsArgs struct {
	Profile       string
	Name          string
	Interface     string
	Port          int
	Endpoint      string
	PathMTU       int
	DualStack     bool
	Subnet        []string
	NAT6          string
	DNS           []string
	NoDNS         bool
	AllowedIPs    []string
	Keepalive     string
	MTU           *int
	TrailerBudget int
	Exclude       []string
	BlockDOT      bool
	NoPSK         bool
	Add           string
	Drop          string
	HPK           bool
	NoHPK         bool
	Seed          string
	PeerName      string
	PeerAddress   string
	// RecordedFields, when non-nil, is the exact interface field set read
	// back from a manifest by `peer`. It replaces the profile defaults so a
	// dropped field is not re-added and an explicit value is not replaced.
	RecordedFields map[string]string
	// Explicit field overrides
	Jc                     *string
	Jmin                   *string
	Jmax                   *string
	S1                     *string
	S2                     *string
	S3                     *string
	S4                     *string
	H1                     *string
	H2                     *string
	H3                     *string
	H4                     *string
	I1                     *string
	I2                     *string
	I3                     *string
	I4                     *string
	I5                     *string
	ContentPaddingAddition *string
	RekeyAfterTime         *string
	RekeyTimeout           *string
	RejectAfterTime        *string
	KeepaliveTimeout       *string
	MaxHandshakeAttempts   *string
	RandomTrailers         *string
	DisableCookies         *string
}

// NewParams creates Params from ParamsArgs.
func NewParams(args *ParamsArgs) (*Params, error) {
	p := &Params{
		Profile:       args.Profile,
		Name:          args.Name,
		Iface:         args.Interface,
		Port:          args.Port,
		PathMTU:       args.PathMTU,
		DualStack:     args.DualStack,
		TrailerBudget: args.TrailerBudget,
		Excludes:      args.Exclude,
		BlockDOT:      args.BlockDOT,
		PSK:           !args.NoPSK,
		Fields:        make(map[string]string),
		Seeded:        args.Seed != "",
	}

	if p.Name == "" {
		p.Name = "awg"
	}
	if p.Iface == "" {
		p.Iface = "awg0"
	}
	if p.Profile == "" {
		p.Profile = DEFAULT_PROFILE
	}
	if _, ok := PROFILES[p.Profile]; !ok {
		return nil, refuse("unknown profile %q (choose: %s)", p.Profile, strings.Join(PROFILE_ORDER, ", "))
	}
	if err := validateTunnelName(p.Name); err != nil {
		return nil, err
	}
	if err := validateInterfaceName(p.Iface); err != nil {
		return nil, err
	}
	if args.PeerName != "" {
		if err := validatePeerName(args.PeerName); err != nil {
			return nil, err
		}
	}
	if err := validateAllowedIPs(args.AllowedIPs); err != nil {
		return nil, err
	}
	p.KeepaliveRaw = args.Keepalive

	var err error
	p.Endpoint, err = resolveEndpoint(args.Endpoint, p.Port)
	if err != nil {
		return nil, err
	}

	p.Subnets = make([]netip.Prefix, 0, len(args.Subnet))
	for _, s := range args.Subnet {
		prefix, err := parseSubnet(s)
		if err != nil {
			return nil, err
		}
		p.Subnets = append(p.Subnets, prefix)
	}
	if len(p.Subnets) == 0 {
		defaultSubnet, _ := netip.ParsePrefix("10.8.0.0/24")
		p.Subnets = []netip.Prefix{defaultSubnet}
	}

	if p.DualStack && !hasIPv6Subnet(p.Subnets) {
		return nil, refuse("--dual-stack needs an IPv6 tunnel subnet: pass a second --subnet <v6-prefix> (a ULA such as fd00:dead:beef:1::/64 is the usual choice). Nothing is invented here -- an invented prefix would be a second routing decision the operator never made.")
	}
	if p.DualStack && !hasIPv4Subnet(p.Subnets) {
		return nil, refuse("--subnet: an IPv6-only tunnel subnet is not supported; pass an IPv4 --subnet (and a second IPv6 --subnet with --dual-stack for IPv6)")
	}
	if p.DualStack {
		v4, v6 := subnetCounts(p.Subnets)
		if v4 != 1 || v6 != 1 {
			return nil, refuse("--dual-stack needs exactly one IPv4 and one IPv6 tunnel subnet (got %d IPv4, %d IPv6)", v4, v6)
		}
	}

	p.NAT6, err = parseNAT6(args.NAT6)
	if err != nil {
		return nil, err
	}
	if p.NAT6 != "" && !hasIPv6Subnet(p.Subnets) {
		return nil, refuse("--nat6 needs an IPv6 tunnel subnet: pass --dual-stack with a v6 --subnet <prefix>, so there is tunnel v6 traffic for the rule to rewrite")
	}

	requested := append([]string{}, args.DNS...)
	if args.NoDNS {
		requested = append(requested, DNS_NONE)
	}
	resolvers := make([]string, 0, len(requested))
	for _, v := range requested {
		if strings.ToLower(v) != DNS_NONE {
			resolvers = append(resolvers, v)
		}
	}
	p.DNSNone = len(resolvers) != len(requested)
	if p.DNSNone && len(resolvers) > 0 {
		return nil, refuse("--dns none cannot be combined with a resolver address (%s): a client file either names its resolver or omits the line", strings.Join(resolvers, ", "))
	}
	if p.DNSNone {
		p.DNS = nil
		p.DNSLine = ""
	} else {
		for _, value := range resolvers {
			if _, err := netip.ParseAddr(value); err != nil {
				return nil, refuse("--dns %s is not an IP address (use --dns none for a split profile that ships no client resolver)", pyRepr(value))
			}
		}
		p.DNS = resolvers
		if len(p.DNS) == 0 {
			p.DNS = []string{DEFAULT_DNS}
		}
		// The AmneziaWG importer's DNS regex (importController.cpp) captures
		// two IPv4 addresses from the line; with one match it silently records
		// no DNS.  Repeat a single resolver so the app picks it up and has
		// exactly one resolver (KI-17, documented intentional).
		if len(p.DNS) == 1 {
			p.DNSLine = p.DNS[0] + ", " + p.DNS[0]
		} else {
			p.DNSLine = strings.Join(p.DNS, ", ")
		}
	}

	p.AllowedIPs = args.AllowedIPs
	if err := validateAllowedIPs(p.AllowedIPs); err != nil {
		return nil, err
	}
	if len(p.AllowedIPs) == 0 {
		if p.DualStack {
			p.AllowedIPs = []string{"0.0.0.0/0", "::/0"}
		} else {
			p.AllowedIPs = []string{"0.0.0.0/0"}
		}
	}

	if p.DNSNone {
		outside := ipsOutside(p.AllowedIPs, p.Subnets)
		if len(outside) > 0 {
			var subnetStrs []string
			for _, n := range p.Subnets {
				subnetStrs = append(subnetStrs, n.String())
			}
			return nil, refuse("--dns none is only valid for a split profile: every AllowedIPs entry has to stay inside the tunnel subnet %s, but %s does not, so the client would have no resolver it can name", strings.Join(subnetStrs, ", "), strings.Join(outside, ", "))
		}
	}

	p.Keepalive = args.Keepalive
	if p.Keepalive == "" {
		p.Keepalive = PROFILE_KEEPALIVE[p.Profile]
	}

	p.Allocator, err = NewAllocator(p.Subnets, p.Excludes)
	if err != nil {
		return nil, err
	}
	if !hasIPv4Subnet(p.Subnets) {
		// Keep the more specific refusal for an invalid explicit peer address
		// before rejecting the IPv6-only tunnel family itself.
		if args.PeerAddress != "" {
			if _, _, err := p.Allocator.claim(args.PeerAddress, "peer address"); err != nil {
				return nil, err
			}
		}
		return nil, refuse("--subnet: an IPv6-only tunnel subnet is not supported; pass an IPv4 --subnet (with --dual-stack and a second IPv6 --subnet for IPv6)")
	}

	// AWG fields: profile defaults, then --add/--drop, then explicit flags
	for _, field := range PROFILES[p.Profile] {
		p.Fields[field] = PROFILE_DEFAULTS[p.Profile][field]
	}
	// HeaderProtectionKey has no literal default: BuildKeys generates it from the
	// key source. Without this sentinel the empty profile default reached
	// validate() as "": not a 44-character base64 key, which refused every 3.1
	// profile. (Measured: --profile 3.1-core|3.1-full|max against the oracle.)
	if v, ok := p.Fields["HeaderProtectionKey"]; ok && v == "" {
		p.Fields["HeaderProtectionKey"] = "<generated>"
	}
	for _, field := range splitList(args.Add) {
		value, err := p.defaultFor(field)
		if err != nil {
			return nil, err
		}
		p.Fields[field] = value
	}
	for _, field := range splitList(args.Drop) {
		delete(p.Fields, field)
	}

	explicitFields := []string{
		"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4",
		"H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5",
		"ContentPaddingAddition", "RekeyAfterTime", "RekeyTimeout",
		"RejectAfterTime", "KeepaliveTimeout", "MaxHandshakeAttempts",
		"RandomTrailers", "DisableCookies",
	}
	explicitValues := map[string]*string{
		"Jc":                     args.Jc,
		"Jmin":                   args.Jmin,
		"Jmax":                   args.Jmax,
		"S1":                     args.S1,
		"S2":                     args.S2,
		"S3":                     args.S3,
		"S4":                     args.S4,
		"H1":                     args.H1,
		"H2":                     args.H2,
		"H3":                     args.H3,
		"H4":                     args.H4,
		"I1":                     args.I1,
		"I2":                     args.I2,
		"I3":                     args.I3,
		"I4":                     args.I4,
		"I5":                     args.I5,
		"ContentPaddingAddition": args.ContentPaddingAddition,
		"RekeyAfterTime":         args.RekeyAfterTime,
		"RekeyTimeout":           args.RekeyTimeout,
		"RejectAfterTime":        args.RejectAfterTime,
		"KeepaliveTimeout":       args.KeepaliveTimeout,
		"MaxHandshakeAttempts":   args.MaxHandshakeAttempts,
		"RandomTrailers":         args.RandomTrailers,
		"DisableCookies":         args.DisableCookies,
	}
	for _, field := range explicitFields {
		if explicitValues[field] != nil {
			p.Fields[field] = *explicitValues[field]
		}
	}

	if args.HPK && !containsKey(p.Fields, "HeaderProtectionKey") {
		p.Fields["HeaderProtectionKey"] = "<generated>"
	}
	if args.NoHPK {
		delete(p.Fields, "HeaderProtectionKey")
	}
	if args.RecordedFields != nil {
		p.Fields = make(map[string]string, len(args.RecordedFields))
		for k, v := range args.RecordedFields {
			if v == SECRET_MARKER {
				v = "<generated>"
			}
			p.Fields[k] = v
		}
	}

	// Protocol first: validate() refuses a 3.1 field under a legacy protocol, so
	// resolving the protocol after validation rejected every 3.1 profile (S3/S4,
	// H1-H4 ranges, HeaderProtectionKey) with "the pre-3.1 field set" — measured
	// against the Python oracle, which emits these profiles fine.
	p.Protocol = "legacy"
	if p.Profile != "minimal" && p.Profile != "legacy" {
		p.Protocol = "3.1"
	}

	if err := p.validate(); err != nil {
		return nil, err
	}

	mtu, err := p.deriveMTU(args.MTU)
	if err != nil {
		return nil, err
	}
	p.MTU = mtu

	return p, nil
}

func hasIPv6Subnet(subnets []netip.Prefix) bool {
	for _, n := range subnets {
		if n.Addr().Is6() {
			return true
		}
	}
	return false
}

func subnetCounts(subnets []netip.Prefix) (v4, v6 int) {
	for _, n := range subnets {
		if n.Addr().Is4() {
			v4++
		} else if n.Addr().Is6() {
			v6++
		}
	}
	return v4, v6
}

// parseNAT6 validates the explicit NAT66 source address, returning it in its
// canonical form ("" when the flag was not given).
//
// OpenBSD's `(egress:0)' in an inet6 rule picks the interface's first IPv6
// address, which is the link-local one, so a generated NAT66 rule that used it
// rewrote the tunnel subnet to an address nothing on the internet can route a
// reply back to: it looked like NAT66 and carried no traffic. The operator's
// global address is the only honest input, and it is refused here rather than
// emitted for a host to fail on silently.
//
// Documentation-range addresses (2001:db8::/32) are accepted on purpose: they
// are what the docs and the golden matrix use, and they are ordinary global
// unicast as far as pf is concerned. Python's ipaddress calls them private,
// which is why this rule names the ULA block instead of asking "is it global?".
func parseNAT6(value string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", nil
	}
	if strings.ContainsRune(text, '%') {
		return "", refuse("--nat6 %s is zoned: a scoped address names a link, and NAT66 needs the global source the tunnel subnet is rewritten to", pyRepr(text))
	}
	addr, err := netip.ParseAddr(text)
	if err != nil {
		return "", refuse("--nat6 %s is not an IP address; NAT66 needs the egress host's global IPv6 address (for example 2001:db8::1)", pyRepr(text))
	}
	if !addr.Is6() || addr.Is4In6() {
		return "", refuse("--nat6 %s is an IPv4 address; NAT66 needs the egress host's global IPv6 address", pyRepr(text))
	}
	siteLocalPrefix := netip.MustParsePrefix("fec0::/10")
	switch {
	case addr.IsUnspecified():
		return "", refuse("--nat6 %s is the unspecified address (::); NAT66 needs the egress host's global IPv6 address", pyRepr(text))
	case addr.IsLoopback():
		return "", refuse("--nat6 %s is the loopback address; NAT66 needs the egress host's global IPv6 address", pyRepr(text))
	case addr.IsMulticast():
		return "", refuse("--nat6 %s is a multicast address; NAT66 needs the egress host's global IPv6 address", pyRepr(text))
	case addr.IsLinkLocalUnicast(), addr.IsLinkLocalMulticast(), addr.IsInterfaceLocalMulticast():
		return "", refuse("--nat6 %s is link-local: that is the address OpenBSD's (egress:0) inet6 picks, and nothing can route a reply back to it; pass the egress host's global IPv6 address", pyRepr(text))
	case siteLocalPrefix.Contains(addr):
		return "", refuse("--nat6 %s is a deprecated site-local (fec0::/10) address; NAT66 needs the egress host's global IPv6 address", pyRepr(text))
	case addr.IsPrivate():
		return "", refuse("--nat6 %s is a ULA (fc00::/7) address; NAT66 needs the egress host's global IPv6 address, because a ULA is not routed on the internet", pyRepr(text))
	}
	return addr.String(), nil
}

func containsKey(m map[string]string, key string) bool {
	_, ok := m[key]
	return ok
}

func (p *Params) defaultFor(field string) (string, error) {
	spec, ok := FIELD_BY_NAME[strings.ToLower(field)]
	if !ok {
		return "", refuse("--add: unknown field %s", pyRepr(field))
	}
	name := spec.Name
	if v, ok := PROFILE_DEFAULTS["max"][name]; ok {
		return v, nil
	}
	if name == "PersistentKeepalive" {
		return PROFILE_KEEPALIVE[p.Profile], nil
	}
	return "", refuse("--add %s has no built-in value; set it explicitly with --%s VALUE",
		name, strings.ToLower(name))
}

func (p *Params) is31() bool {
	return p.Protocol == "3.1"
}

func (p *Params) version() string {
	return p.Protocol
}

// Kernel timing defaults (src/awg_noise.h REJECT_AFTER_TIME and
// REKEY_AFTER_TIME; src/if_awg.c:76-78 REKEY_TIMEOUT and KEEPALIVE_TIMEOUT)
// and the five bounded timing fields (src/if_awg.c:3213-3230).
const (
	kernelRejectAfterTime  = 180
	kernelRekeyAfterTime   = 120
	kernelKeepaliveTimeout = 10
	kernelRekeyTimeout     = 5
)

var timingFields = []string{
	"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime",
	"KeepaliveTimeout", "MaxHandshakeAttempts",
}

func (p *Params) validate() error {
	var errors []string

	// The oracle iterates sorted(self.fields.items()); a Go map would report
	// the same problems in a different order on every run.
	ordered := make([]string, 0, len(p.Fields))
	for field := range p.Fields {
		ordered = append(ordered, field)
	}
	sort.Strings(ordered)

	for _, field := range ordered {
		value := p.Fields[field]
		if err := validateAWGFieldValue(field, value); err != nil {
			errors = append(errors, err.Error())
			continue
		}
		spec, ok := FIELD_BY_NAME[strings.ToLower(field)]
		if !ok {
			errors = append(errors, field+": unknown field")
			continue
		}
		name, _, kind, maximum, _ := spec.Name, spec.Section, spec.Kind, spec.Maximum, spec.AppAware
		switch kind {
		case KindUint:
			if err := uintError(name, value, maximum); err != "" {
				errors = append(errors, err)
			}
		case KindRange:
			if _, _, err := parseRange(value, maximum, name); err != nil {
				errors = append(errors, err.Error())
			}
		case KindBool:
			if strings.ToLower(value) != "on" && strings.ToLower(value) != "off" {
				errors = append(errors, fmt.Sprintf("%s: %s must be on or off", field, pyRepr(value)))
			}
		case KindISpec:
			if value != "<generated>" {
				if err := checkISpec(value, name); err != nil {
					errors = append(errors, err.Error())
				}
			}
		case KindKey:
			if value != "<generated>" {
				if _, err := checkKey(value, name); err != nil {
					errors = append(errors, err.Error())
				}
			}
		}
	}

	// ISPEC warnings
	for _, field := range []string{"I1", "I2", "I3", "I4", "I5"} {
		if v, ok := p.Fields[field]; ok && v != "<generated>" {
			errors = append(errors, ispecWarnings(field, v)...)
		}
	}

	// Required fields
	for _, required := range FIELDS_REQUIRED {
		if _, ok := p.Fields[required]; !ok {
			errors = append(errors, fmt.Sprintf("%s is required whenever AWG parameters are set", required))
		}
	}

	// 3.1-only fields in legacy profile, in the oracle's sorted order
	extras := make([]string, 0, len(FIELDS_31))
	for _, field := range FIELDS_31 {
		if _, ok := p.Fields[field]; ok {
			extras = append(extras, field)
		}
	}
	sort.Strings(extras)
	for _, field := range extras {
		if !p.is31() {
			errors = append(errors, fmt.Sprintf("%s is a 3.1 field and the %s profile is the pre-3.1 field set; choose --profile 3.1-core or 3.1-full instead", field, p.Profile))
		}
	}

	// PersistentKeepalive range
	if _, _, err := parseRange(p.Keepalive, 43200, "PersistentKeepalive"); err != nil {
		errors = append(errors, err.Error())
	}

	// H ranges: in legacy must be single values; in 3.1 must not overlap
	ranges := make(map[string][2]int)
	for _, h := range []string{"H1", "H2", "H3", "H4"} {
		if v, ok := p.Fields[h]; ok {
			lo, hi, err := parseRange(v, 4294967295, h)
			if err != nil {
				// The oracle raises here rather than collecting, so the
				// message that stops validation is the whole report.
				return err
			}
			ranges[h] = [2]int{lo, hi}
		}
	}
	if !p.is31() {
		for _, h := range []string{"H1", "H2", "H3", "H4"} {
			r := ranges[h]
			if r[0] != r[1] {
				errors = append(errors, fmt.Sprintf("%s: the legacy protocol takes single values, not the range %s", h, p.Fields[h]))
			}
		}
	} else {
		names := make([]string, 0, len(ranges))
		for n := range ranges {
			names = append(names, n)
		}
		sort.Strings(names)
		for i := range names {
			for j := i + 1; j < len(names); j++ {
				a, b := ranges[names[i]], ranges[names[j]]
				if a[0] <= b[1] && b[0] <= a[1] {
					errors = append(errors, fmt.Sprintf("%s and %s ranges overlap; packets could not be told apart", names[i], names[j]))
				}
			}
		}
	}

	// Jc/Jmin/Jmax consistency. The oracle decides on int(Jc), so "000" is zero
	// and skips the rule; comparing the string read "000" as non-zero and
	// refused a pair the oracle accepts (F4, measured: --Jc 000 --Jmin 0).
	if v, ok := p.Fields["Jc"]; ok && atoi(v) != 0 {
		jmin := atoi(p.Fields["Jmin"])
		jmax := atoi(p.Fields["Jmax"])
		if jmin == 0 || jmin > jmax {
			errors = append(errors, "Jmin must be non-zero and <= Jmax while Jc is non-zero")
		}
	}

	// HeaderProtectionKey requires S1-S4 >= 12 — over all four, present or not.
	// The oracle reads int(self.fields.get(s, 0)) for every S field, so a
	// dropped S is a missing nonce and must refuse; checking only the fields
	// that exist wrote a server config carrying HeaderProtectionKey with no S3
	// line, which the oracle refuses (B2, measured with --drop S3).
	if _, ok := p.Fields["HeaderProtectionKey"]; ok {
		for _, s := range []string{"S1", "S2", "S3", "S4"} {
			if atoi(p.Fields[s]) < 12 {
				errors = append(errors, fmt.Sprintf("HeaderProtectionKey needs %s >= 12 (the nonce is taken from it)", s))
			}
		}
	}

	// RejectAfterTime > KeepaliveTimeout + RekeyTimeout. The oracle defaults an
	// absent timeout (fields.get("KeepaliveTimeout", "5"), ...("RekeyTimeout",
	// "3")); reading a missing field as "" made the margin 0 and accepted a run
	// the oracle refuses (B3, measured with --drop KeepaliveTimeout). The
	// frozen oracle goldens pin the oracle's refusal text, so this check keeps
	// its 5/3 defaults and wording; the kernel's effective 10/5 check follows.
	if v, ok := p.Fields["RejectAfterTime"]; ok {
		rejectLo, rejectHi, rangeErr := parseRange(v, 65535, "RejectAfterTime")
		if rangeErr != nil || rejectLo != 0 || rejectHi != 0 {
			keepaliveLo, _, _ := parseRange(fieldOr(p.Fields, "KeepaliveTimeout", "5"), 65535, "KeepaliveTimeout")
			rekeyLo, _, _ := parseRange(fieldOr(p.Fields, "RekeyTimeout", "3"), 65535, "RekeyTimeout")
			margin := keepaliveLo + rekeyLo
			if rejectLo <= margin {
				errors = append(errors, fmt.Sprintf("RejectAfterTime low bound (%d) must exceed KeepaliveTimeout+RekeyTimeout (%d)", rejectLo, margin))
			}
		}
	}

	// Timing rules of the v0.6.4 kernel (src/if_awg.c:3213-3230, :3267-3315;
	// the userland mirror is sbin/awgctl/awgctl.c:1190-1223): a range with
	// low end 0 and a non-zero high end is not the 0-0 unset sentinel and is
	// refused; the effective reject low end must exceed the effective margin
	// (KeepaliveTimeout + RekeyTimeout, defaults 10 + 5); and the effective
	// high ends must satisfy rekey_hi < reject_hi with the kernel defaults
	// (REKEY_AFTER_TIME 120, REJECT_AFTER_TIME 180). An absent or 0-0 field
	// takes its default, as the kernel does.
	timingHi := make(map[string]int, len(timingFields))
	timingLo := make(map[string]int, len(timingFields))
	zeroLow := false
	for _, field := range timingFields {
		v, ok := p.Fields[field]
		if !ok {
			continue
		}
		lo, hi, err := parseRange(v, 65535, field)
		if err != nil {
			continue // already reported by the per-field range check
		}
		if lo == 0 && hi != 0 {
			errors = append(errors, fmt.Sprintf("%s: range %s has low end 0 and high end %d; only 0-0 is the unset sentinel, the kernel refuses it", field, v, hi))
			zeroLow = true
			continue
		}
		if hi != 0 {
			timingHi[field] = hi
		}
		if lo != 0 {
			timingLo[field] = lo
		}
	}
	if len(errors) == 0 {
		// Only reported when nothing else has refused the run yet: the frozen
		// oracle goldens pin the oracle's refusal text for inputs it already
		// refuses, and the gaps being closed are acceptance of configs the
		// kernel would refuse.
		if !zeroLow {
			rejectLo, ok := timingLo["RejectAfterTime"]
			if !ok {
				rejectLo = kernelRejectAfterTime
			}
			keepaliveLo, ok := timingLo["KeepaliveTimeout"]
			if !ok {
				keepaliveLo = kernelKeepaliveTimeout
			}
			rekeyLo, ok := timingLo["RekeyTimeout"]
			if !ok {
				rekeyLo = kernelRekeyTimeout
			}
			margin := keepaliveLo + rekeyLo
			if rejectLo <= margin {
				errors = append(errors, fmt.Sprintf("RejectAfterTime low bound (%d) must exceed KeepaliveTimeout+RekeyTimeout (%d), with the kernel defaults 10 and 5", rejectLo, margin))
			}
		}
		_, hasRekey := p.Fields["RekeyAfterTime"]
		_, hasReject := p.Fields["RejectAfterTime"]
		if len(errors) == 0 && (hasRekey || hasReject) {
			rejectHi, ok := timingHi["RejectAfterTime"]
			if !ok {
				rejectHi = kernelRejectAfterTime
			}
			rekeyHi, ok := timingHi["RekeyAfterTime"]
			if !ok {
				rekeyHi = kernelRekeyAfterTime
			}
			if rekeyHi >= rejectHi {
				errors = append(errors, fmt.Sprintf("RekeyAfterTime high bound (%d) must be below RejectAfterTime high bound (%d)", rekeyHi, rejectHi))
			}
		}
	}

	// H1-H4 pairwise different (for single values)
	headers := make([]string, 0, 4)
	for _, h := range []string{"H1", "H2", "H3", "H4"} {
		if v, ok := p.Fields[h]; ok {
			headers = append(headers, v)
		}
	}
	singles := make([]string, 0, len(headers))
	for _, h := range headers {
		if !strings.Contains(h, "-") {
			singles = append(singles, h)
		}
	}
	if len(singles) == len(headers) {
		seen := make(map[string]bool)
		for _, h := range singles {
			if seen[h] {
				errors = append(errors, "H1-H4 must be pairwise different or packets cannot be told apart")
				break
			}
			seen[h] = true
		}
	}

	if len(errors) > 0 {
		return refuse("%s", strings.Join(errors, "; "))
	}
	return nil
}

func (p *Params) maxMSS(tunnel int) int {
	if p.DualStack {
		// A dual-stack clamp must fit an IPv6 TCP segment (60 bytes of
		// IPv6+TCP headers), not just IPv4's 40.
		return tunnel - 60
	}
	return tunnel - 40
}

func (p *Params) mtuWarning(tunnel, s4Hi, cpaHi, trailers int) *string {
	notes := make([]string, 0, 2)
	if tunnel < 1200 {
		notes = append(notes, fmt.Sprintf("tunnel MTU %d is below 1200: this padding set costs %d bytes of MTU (S4 %d + content padding upper bound %d + trailer budget %d). A narrower --ContentPaddingAddition or a smaller --trailer-budget buys it back; --mtu overrides the derivation.", tunnel, s4Hi+cpaHi+trailers, s4Hi, cpaHi, trailers))
	}
	if p.DualStack && tunnel < 1280 {
		notes = append(notes, fmt.Sprintf("dual-stack tunnel MTU %d is below the IPv6 minimum 1280: Android VpnService rejects an IPv6 address below 1280 (\"Cannot set address\") and IPv6 links require at least 1280. Raise --path-mtu (1480 gives 1280 for 3.1-full) or lower the padding/trailer budget.", tunnel))
	}
	if len(notes) == 0 {
		return nil
	}
	w := strings.Join(notes, " ")
	return &w
}

func (p *Params) deriveMTU(explicit *int) (MTUInfo, error) {
	if p.TrailerBudget < 0 {
		return MTUInfo{}, refuse("trailer budget must not be negative (got %d)", p.TrailerBudget)
	}
	_, s4Hi, _ := parseRange(p.Fields["S4"], 1280, "S4")
	_, cpaHi, _ := parseRange(p.Fields["ContentPaddingAddition"], 65535, "ContentPaddingAddition")
	trailers := 0
	if p.Fields["RandomTrailers"] == "on" {
		trailers = p.TrailerBudget
	}
	derived := p.PathMTU - WG_WIRE_OVERHEAD - s4Hi - cpaHi - trailers
	derivation := fmt.Sprintf("path %d - wire framing %d - S4 %d - padding max %d - random trailers %d = %d", p.PathMTU, WG_WIRE_OVERHEAD, s4Hi, cpaHi, trailers, derived)

	if explicit != nil {
		if *explicit < 576 || *explicit > 9000 {
			return MTUInfo{}, refuse("MTU must be 576..9000")
		}
		return MTUInfo{
			Tunnel:     *explicit,
			MaxMSS:     p.maxMSS(*explicit),
			Derivation: fmt.Sprintf("explicit --mtu %d (derived suggestion: %s)", *explicit, derivation),
			Explicit:   true,
			CostBytes:  s4Hi + cpaHi + trailers,
			Warning:    p.mtuWarning(*explicit, s4Hi, cpaHi, trailers),
		}, nil
	}
	if derived < 576 {
		return MTUInfo{}, refuse("derived MTU %d is below 576; lower S4/padding or raise --path-mtu", derived)
	}
	if derived > 9000 {
		return MTUInfo{}, refuse("derived MTU %d is above 9000; lower --path-mtu or the padding/trailer budget", derived)
	}
	return MTUInfo{
		Tunnel:     derived,
		MaxMSS:     p.maxMSS(derived),
		Derivation: derivation,
		Explicit:   false,
		CostBytes:  s4Hi + cpaHi + trailers,
		Warning:    p.mtuWarning(derived, s4Hi, cpaHi, trailers),
	}, nil
}

func (p *Params) interfaceLines() []string {
	order := []string{
		"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4",
		"H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5",
		"HeaderProtectionKey", "ContentPaddingAddition",
		"RekeyAfterTime", "RekeyTimeout", "RejectAfterTime", "KeepaliveTimeout",
		"MaxHandshakeAttempts", "RandomTrailers", "DisableCookies",
	}
	var lines []string
	for _, field := range order {
		if v, ok := p.Fields[field]; ok {
			lines = append(lines, fmt.Sprintf("%s = %s", field, v))
		}
	}
	return lines
}

func (p *Params) fieldNames() []string {
	names := make([]string, 0, len(p.Fields))
	for k := range p.Fields {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func (p *Params) allowedIPsFor(peer map[string]string) []string {
	ips := []string{peer["allowed_ip"]}
	if v, ok := peer["allowed_ip6"]; ok {
		ips = append(ips, v)
	}
	return ips
}
