// Package main is the awg-config-gen command.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/configgen"
)

const (
	versionBanner = "awg-config-gen 1 (go)"
	usageText     = `usage: awg-config-gen [-h] [--version] {new,peer,check} ...

Generate AmneziaWG client configs and matching server commands.

positional arguments:
  {new,peer,check}
    new             generate a server + client pair
    peer            add a client to an existing server manifest
    check           validate a config file

options:
  -h, --help        show this help message and exit
  --version         show program's version number and exit
`
)

const (
	exitOK  = 0
	exitErr = 1
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	// --version: strictly additive, not in usage
	if len(argv) == 1 && argv[0] == "--version" {
		fmt.Println(versionBanner)
		return exitOK
	}

	// -h / --help -> print usage to stdout, exit 0
	if len(argv) >= 1 && (argv[0] == "-h" || argv[0] == "--help") {
		fmt.Print(usageText)
		return exitOK
	}

	// No subcommand -> print usage to stderr, exit 1
	if len(argv) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return exitErr
	}

	subcmd := argv[0]
	args := argv[1:]

	switch subcmd {
	case "new":
		return runNew(args)
	case "peer":
		return runPeer(args)
	case "check":
		return runCheck(args)
	case "-h", "--help":
		// Only valid in position 0, already handled above
		fmt.Fprintf(os.Stderr, "awg-config-gen: unknown subcommand: %s\n", subcmd)
		fmt.Fprint(os.Stderr, usageText)
		return exitErr
	default:
		fmt.Fprintf(os.Stderr, "awg-config-gen: unknown subcommand: %s\n", subcmd)
		fmt.Fprint(os.Stderr, usageText)
		return exitErr
	}
}

func runNew(args []string) int {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	name := fs.String("name", "awg", "tunnel name used in file names")
	peerName := fs.String("peer-name", "client", "client peer name")
	peerAddress := fs.String("peer-address", "", "explicit client address")
	profile := fs.String("profile", "minimal", "field set to emit (default: minimal)")
	output := fs.String("output", "./awg-out", "output directory, created 0700, files written 0600")
	seed := fs.String("seed", "", "deterministic key material for reproducible tests (visible in ps; never for production)")
	subnet := multiFlag(fs, "subnet", "explicit tunnel subnet, repeatable (IPv4 and/or IPv6)")
	exclude := multiFlag(fs, "exclude", "subnet the allocation must never touch, repeatable")
	dns := multiFlag(fs, "dns", "the single shared resolver address, emitted verbatim in every profile (default: 10.8.0.1). The literal 'none' omits the DNS = line entirely and is only valid for a split profile")
	noDNS := fs.Bool("no-dns", false, "alias for --dns none: no DNS = line in the client file; the profile must be split (every AllowedIPs entry inside the tunnel subnet)")
	allowedIPs := multiFlag(fs, "allowed-ips", "client AllowedIPs entry, repeatable (default 0.0.0.0/0; with --dual-stack, 0.0.0.0/0 and ::/0)")
	dualStack := fs.Bool("dual-stack", false, "also allocate an IPv6 tunnel address and advertise ::/0; needs a second --subnet <v6-prefix>. Off by default: without a v6 subnet and egress, ::/0 would blackhole every v6 request the tunnel claims")
	nat6 := fs.String("nat6", "", "global IPv6 address NAT66 rewrites the tunnel subnet to, e.g. 2001:db8::1. Without it no inet6 nat-to rule is emitted: OpenBSD's (egress:0) would pick the link-local address")
	endpoint := fs.String("endpoint", "vpn.example.com:51820", "server endpoint the client dials, host:port")
	port := fs.Int("port", 51820, "server ListenPort")
	iface := fs.String("interface", "awg0", "server interface name")
	pathMTU := fs.Int("path-mtu", 1480, "underlay path MTU the tunnel must fit (default 1480: 3.1-full derives the 1280 IPv6 minimum; lower it only for an IPv4-only tunnel on a 1280 path)")
	mtu := fs.Int("mtu", 0, "override the derived tunnel MTU (0 = derive)")
	trailerBudget := fs.Int("trailer-budget", configgen.TRAILER_BUDGET, "bytes budgeted for RandomTrailers in the MTU arithmetic")
	keepalive := fs.String("keepalive", "", "PersistentKeepalive value or range; the client file always carries the lower bound as a scalar (awg-quick refuses a range), while the 3.1 server command list keeps the range")
	noPSK := fs.Bool("no-psk", false, "omit PresharedKey (it is on by default in every profile)")
	blockDOT := fs.Bool("block-dot", false, "block TCP/UDP 853 to every peer (strict DNS policy); default leaves 853 open through the tunnel so Android Private DNS/DoT works")
	add := fs.String("add", "", "extra AWG fields, comma separated")
	drop := fs.String("drop", "", "profile fields to drop, comma separated")
	hpk := fs.Bool("hpk", false, "force a HeaderProtectionKey even in a profile without one")
	noHPK := fs.Bool("no-hpk", false, "drop the HeaderProtectionKey")

	// Explicit field flags
	explicitFields := map[string]*string{
		"Jc":                     fs.String("Jc", "", "override Jc"),
		"Jmin":                   fs.String("Jmin", "", "override Jmin"),
		"Jmax":                   fs.String("Jmax", "", "override Jmax"),
		"S1":                     fs.String("S1", "", "override S1"),
		"S2":                     fs.String("S2", "", "override S2"),
		"S3":                     fs.String("S3", "", "override S3"),
		"S4":                     fs.String("S4", "", "override S4"),
		"H1":                     fs.String("H1", "", "override H1"),
		"H2":                     fs.String("H2", "", "override H2"),
		"H3":                     fs.String("H3", "", "override H3"),
		"H4":                     fs.String("H4", "", "override H4"),
		"I1":                     fs.String("I1", "", "override I1"),
		"I2":                     fs.String("I2", "", "override I2"),
		"I3":                     fs.String("I3", "", "override I3"),
		"I4":                     fs.String("I4", "", "override I4"),
		"I5":                     fs.String("I5", "", "override I5"),
		"ContentPaddingAddition": fs.String("ContentPaddingAddition", "", "override ContentPaddingAddition"),
		"RekeyAfterTime":         fs.String("RekeyAfterTime", "", "override RekeyAfterTime"),
		"RekeyTimeout":           fs.String("RekeyTimeout", "", "override RekeyTimeout"),
		"RejectAfterTime":        fs.String("RejectAfterTime", "", "override RejectAfterTime"),
		"KeepaliveTimeout":       fs.String("KeepaliveTimeout", "", "override KeepaliveTimeout"),
		"MaxHandshakeAttempts":   fs.String("MaxHandshakeAttempts", "", "override MaxHandshakeAttempts"),
		"RandomTrailers":         fs.String("RandomTrailers", "", "override RandomTrailers"),
		"DisableCookies":         fs.String("DisableCookies", "", "override DisableCookies"),
	}

	if err := fs.Parse(args); err != nil {
		return exitErr
	}
	if *name == "" {
		fmt.Fprintf(os.Stderr, "awg-config-gen: tunnel name must not be empty\n")
		return exitErr
	}
	if *iface == "" {
		fmt.Fprintf(os.Stderr, "awg-config-gen: interface name must not be empty\n")
		return exitErr
	}
	if *peerName == "" {
		fmt.Fprintf(os.Stderr, "awg-config-gen: peer name must not be empty\n")
		return exitErr
	}

	// Build ParamsArgs
	params := &configgen.ParamsArgs{
		Profile:       *profile,
		Name:          *name,
		Interface:     *iface,
		Port:          *port,
		Endpoint:      *endpoint,
		PathMTU:       *pathMTU,
		DualStack:     *dualStack,
		Subnet:        *subnet,
		NAT6:          *nat6,
		DNS:           *dns,
		NoDNS:         *noDNS,
		AllowedIPs:    *allowedIPs,
		Keepalive:     *keepalive,
		MTU:           mtu,
		TrailerBudget: *trailerBudget,
		Exclude:       *exclude,
		BlockDOT:      *blockDOT,
		NoPSK:         *noPSK,
		Add:           *add,
		Drop:          *drop,
		HPK:           *hpk,
		NoHPK:         *noHPK,
		Seed:          *seed,
		PeerName:      *peerName,
		PeerAddress:   *peerAddress,
	}

	// Set explicit field values
	for field, ptr := range explicitFields {
		if *ptr != "" {
			setExplicitField(params, field, *ptr)
		}
	}

	// Handle mtu=0 as nil
	if *mtu == 0 {
		params.MTU = nil
	}

	if err := configgen.CmdNew(params, *output); err != nil {
		fmt.Fprintf(os.Stderr, "awg-config-gen: %v\n", err)
		return exitErr
	}
	return exitOK
}

func runPeer(args []string) int {
	fs := flag.NewFlagSet("peer", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	manifest := fs.String("manifest", "", "manifest.json written by new/peer")
	peerName := fs.String("peer-name", "", "name of the new peer")
	peerAddress := fs.String("peer-address", "", "explicit peer address")
	output := fs.String("output", "", "defaults to the directory of the manifest")
	seed := fs.String("seed", "", "deterministic key material for tests (visible in ps; never for production)")
	profile := fs.String("profile", "minimal", "field set to emit (default: minimal)")

	// Note: peer subcommand ignores most flags from manifest, only uses these overrides
	subnet := multiFlag(fs, "subnet", "")
	exclude := multiFlag(fs, "exclude", "")
	dns := multiFlag(fs, "dns", "")
	allowedIPs := multiFlag(fs, "allowed-ips", "")
	dualStack := fs.Bool("dual-stack", false, "")
	endpoint := fs.String("endpoint", "vpn.example.com:51820", "")
	port := fs.Int("port", 51820, "")
	iface := fs.String("interface", "awg0", "")
	pathMTU := fs.Int("path-mtu", 1480, "")
	mtu := fs.Int("mtu", 0, "")
	trailerBudget := fs.Int("trailer-budget", configgen.TRAILER_BUDGET, "")
	keepalive := fs.String("keepalive", "", "")
	noPSK := fs.Bool("no-psk", false, "")
	add := fs.String("add", "", "")
	drop := fs.String("drop", "", "")
	hpk := fs.Bool("hpk", false, "")
	noHPK := fs.Bool("no-hpk", false, "")

	if err := fs.Parse(args); err != nil {
		return exitErr
	}

	if *manifest == "" {
		fmt.Fprintf(os.Stderr, "awg-config-gen: peer: --manifest is required\n")
		return exitErr
	}
	if *peerName == "" {
		fmt.Fprintf(os.Stderr, "awg-config-gen: peer: --peer-name is required\n")
		return exitErr
	}

	// These flags are ignored for peer (taken from manifest), but we accept them for compatibility
	_ = subnet
	_ = exclude
	_ = dns
	_ = allowedIPs
	_ = dualStack
	_ = endpoint
	_ = port
	_ = iface
	_ = pathMTU
	_ = mtu
	_ = trailerBudget
	_ = keepalive
	_ = noPSK
	_ = add
	_ = drop
	_ = hpk
	_ = noHPK
	_ = profile

	if err := configgen.CmdPeer(*manifest, *peerName, *peerAddress, *output, *seed); err != nil {
		fmt.Fprintf(os.Stderr, "awg-config-gen: %v\n", err)
		return exitErr
	}
	return exitOK
}

func runCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	file := fs.String("file", "", "config file to validate")
	manifest := fs.String("manifest", "", "cross-check the key pair against a manifest")
	asJSON := fs.Bool("json", false, "output JSON")

	// argparse accepts options and positionals in any order; Go's flag
	// package stops at the first positional, so `check FILE --json` used to
	// drop the flag silently and print the text report with exit 0 — the
	// documented form in docs/AWG-CONFIG-GEN.md:39-42. Move the options
	// ahead of the positionals before parsing.
	if err := fs.Parse(flagsFirst(fs, args)); err != nil {
		return exitErr
	}

	// The oracle takes the file positionally (`awg-config-gen check <file>`);
	// --file is an addition. Accepting only --file made every positional
	// invocation fail with "file argument is required", which the parity
	// harness caught once it was pointed at the Go binary instead of at the
	// Python tool on both sides.
	if *file == "" && fs.NArg() > 0 {
		*file = fs.Arg(0)
	}

	if *file == "" {
		fmt.Fprintf(os.Stderr, "awg-config-gen: check: file argument is required\n")
		return exitErr
	}

	code, err := configgen.CmdCheck(*file, *manifest, *asJSON)
	if err != nil {
		// A refusal (unreadable file, grammar error) used to be swallowed:
		// exit 1 with nothing on stdout or stderr, while the oracle names the
		// problem on stderr. Print it; the exit code is unchanged.
		fmt.Fprintf(os.Stderr, "awg-config-gen: %v\n", err)
		if code == 0 {
			return exitErr
		}
		return code
	}
	return code
}

// flagsFirst returns args with the option tokens moved ahead of the
// positional ones, so a value flag written after the positional is parsed
// instead of silently dropped by flag.Parse (which stops at the first
// positional). The oracle's argparse accepts either order.
//
// Whether an option takes a value is read off the flag set, so a later
// option is covered without touching this helper. A token after "--" is a
// positional by definition and is not moved. Unknown options are moved
// as-is and left for Parse to refuse, exactly as Parse does today when
// they come first.
func flagsFirst(fs *flag.FlagSet, args []string) []string {
	options := make([]string, 0, len(args))
	positionals := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if len(arg) < 2 || arg[0] != '-' || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}
		options = append(options, arg)
		name := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		if strings.ContainsRune(name, '=') {
			continue
		}
		defined := fs.Lookup(name)
		if defined == nil {
			continue
		}
		if boolFlag, isBool := defined.Value.(interface{ IsBoolFlag() bool }); isBool && boolFlag.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			options = append(options, args[i])
		}
	}
	return append(options, positionals...)
}

func multiFlag(fs *flag.FlagSet, name, usage string) *[]string {
	var s []string
	fs.Var((*multiString)(&s), name, usage)
	return &s
}

type multiString []string

func (m *multiString) String() string {
	return ""
}

func (m *multiString) Set(value string) error {
	*m = append(*m, value)
	return nil
}

func setExplicitField(params *configgen.ParamsArgs, field, value string) {
	switch field {
	case "Jc":
		params.Jc = &value
	case "Jmin":
		params.Jmin = &value
	case "Jmax":
		params.Jmax = &value
	case "S1":
		params.S1 = &value
	case "S2":
		params.S2 = &value
	case "S3":
		params.S3 = &value
	case "S4":
		params.S4 = &value
	case "H1":
		params.H1 = &value
	case "H2":
		params.H2 = &value
	case "H3":
		params.H3 = &value
	case "H4":
		params.H4 = &value
	case "I1":
		params.I1 = &value
	case "I2":
		params.I2 = &value
	case "I3":
		params.I3 = &value
	case "I4":
		params.I4 = &value
	case "I5":
		params.I5 = &value
	case "ContentPaddingAddition":
		params.ContentPaddingAddition = &value
	case "RekeyAfterTime":
		params.RekeyAfterTime = &value
	case "RekeyTimeout":
		params.RekeyTimeout = &value
	case "RejectAfterTime":
		params.RejectAfterTime = &value
	case "KeepaliveTimeout":
		params.KeepaliveTimeout = &value
	case "MaxHandshakeAttempts":
		params.MaxHandshakeAttempts = &value
	case "RandomTrailers":
		params.RandomTrailers = &value
	case "DisableCookies":
		params.DisableCookies = &value
	}
}

func strconvAtoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
