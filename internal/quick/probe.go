// SPDX-License-Identifier: ISC

package quick

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
	"github.com/EgolOS/awg-openbsd/internal/awgsys"
)

// Sys is the part of internal/awgsys the execution half needs: the System
// facade's methods, narrowed to the ones this package calls. Both
// awgsys.System (production) and awgsys.Recording (tests) satisfy it, so the
// executor never depends on which one it got — and there is still exactly one
// package in this tree that touches the OS (docs/GO-PORT.md §7).
type Sys interface {
	Exec(ctx context.Context, o awgsys.ExecOpts) (stdout, stderr string, code int, err error)
	Stat(path string) (os.FileInfo, error)
	Lstat(path string) (os.FileInfo, error)
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte, mode os.FileMode) error
	CreateExclusive(path string, data []byte, mode os.FileMode) error
	Remove(path string) error
	Getenv(key string) string
	StartDetached(argv []string) (int, error)
	Terminate(pid int) error
	OpenStream(argv []string) (awgsys.LineStream, error)
}

// The remaining absolute program path of sbin/awg-quick. IFCONFIG, ROUTE and
// SHELL live in step.go; this one the DNS warnings run.
const PgrepPath = "/usr/bin/pgrep"

// MonitorPIDTemplate is the §13 item 8 pid file, one per interface; the
// detached route monitor writes it and `down` reads it to stop the child.
const MonitorPIDTemplate = "/var/run/awg-quick-monitor.%s.pid"

// RequiredOwner is the uid every config file and every ancestor must have
// (spec §2). It is a variable-shaped constant so a test can reason about it,
// but production always compares against 0.
const RequiredOwner = 0

// exists is System.exists: os.path.exists, so a permission error reads as
// "not there" exactly as the oracle does.
func exists(sys Sys, path string) bool {
	_, err := sys.Stat(path)
	return err == nil
}

// readErrorText is the oracle's _READ_ERROR table: the errno-to-message map
// the config contract prints, deliberately lowercase (it is not strerror).
var readErrorText = map[syscall.Errno]string{
	syscall.EACCES:  "permission denied",
	syscall.EPERM:   "operation not permitted",
	syscall.ENOENT:  "no such file",
	syscall.ENOTDIR: "a path component is not a directory",
}

// readErrorOf is _READ_ERROR.get(exc.errno, exc.strerror): the table first,
// the platform's strerror text otherwise.
func readErrorOf(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if text, ok := readErrorText[errno]; ok {
			return text
		}
	}
	return strerror(err)
}

// strerror is Python's exc.strerror: the C library's text for the errno. Go's
// syscall.Errno text is the same string in lower case on the platforms this
// tool runs on, so the first letter is raised to match byte for byte.
func strerror(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return capitalize(errno.Error())
	}
	return err.Error()
}

func capitalize(text string) string {
	if text == "" {
		return text
	}
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

// detailText is `(err or out).strip() or "exit %d" % rc`: the one-line reason
// a step failure reports.
func detailText(stderr, stdout string, code int) string {
	if text := strings.TrimSpace(stderr); text != "" {
		return text
	}
	if text := strings.TrimSpace(stdout); text != "" {
		return text
	}
	return fmt.Sprintf("exit %d", code)
}

// ownerOf reads the uid out of a FileInfo. The second result is false when the
// info did not come from a real stat(2), which a caller must treat as "not
// root" rather than "root": the file contract fails closed.
func ownerOf(info os.FileInfo) (int, bool) {
	if info == nil {
		return -1, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return -1, false
	}
	return int(stat.Uid), true
}

// CheckConfigFile is check_config_file(): regular, root-owned, and not
// group/other-accessible, plus the ancestor walk of spec §2.
//
// Split out from LoadConfig so `down` and `show` can apply the same refusal to
// a config they do not need to parse.
func CheckConfigFile(sys Sys, path string) error {
	info, err := sys.Stat(path)
	if err != nil {
		return refuse(ExitConfig, "%s: %s", path, readErrorOf(err))
	}
	if !info.Mode().IsRegular() {
		return refuse(ExitConfig, "%s: not a regular file", path)
	}
	owner, _ := ownerOf(info)
	if owner != RequiredOwner {
		return refuse(ExitConfig, "%s: owner uid %d, must be %d (root)",
			path, owner, RequiredOwner)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return refuse(ExitConfig,
			"%s: mode %04o is group/other-accessible, must be 0600 or 0400",
			path, uint32(info.Mode().Perm()))
	}
	return CheckConfigAncestors(sys, path)
}

// AncestorDirs is ancestor_dirs(): every directory above the file, from its
// real parent up to "/".
//
// The real path is resolved first, so the chain walked is the one that
// actually contains the file: a 0600 root-owned file reached through a symlink
// whose real parent is user-writable is the surface AWG-013 was closed
// against. The resolution has to cover the *file* and not only its directory —
// os.path.realpath(path) resolves a symlinked leaf, and resolving
// filepath.Dir(path) instead walked the link's own directory and judged the
// wrong chain. Python's realpath is non-strict; when Go's EvalSymlinks cannot
// resolve the path (it only runs here after the file's own stat succeeded, so
// that is a race, or a caller probing a path that does not exist), the
// unresolved parent is walked instead.
func AncestorDirs(path string) []string {
	parent := filepath.Dir(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		parent = filepath.Dir(resolved)
	} else if resolved, dirErr := filepath.EvalSymlinks(parent); dirErr == nil {
		parent = resolved
	}
	directories := make([]string, 0, 8)
	for {
		directories = append(directories, parent)
		up := filepath.Dir(parent)
		if up == parent {
			return directories
		}
		parent = up
	}
}

// CheckConfigAncestors is check_config_ancestors(): every ancestor must be
// root-owned and not group/other-writable, judged with lstat so a symlinked
// ancestor is the link itself rather than its target.
func CheckConfigAncestors(sys Sys, path string) error {
	for _, directory := range AncestorDirs(path) {
		info, err := sys.Lstat(directory)
		if err != nil {
			return refuse(ExitConfig, "%s: %s: ancestor of %s",
				directory, readErrorOf(err), path)
		}
		owner, _ := ownerOf(info)
		if owner != RequiredOwner {
			return refuse(ExitConfig,
				"%s: ancestor of %s is owned by uid %d, must be %d (root); "+
					"a writable ancestor permits replacing an otherwise safe file",
				directory, path, owner, RequiredOwner)
		}
		if info.Mode().Perm()&0o022 != 0 {
			return refuse(ExitConfig,
				"%s: ancestor of %s is group/other-writable (mode %04o); "+
					"a writable ancestor permits replacing an otherwise safe file",
				directory, path, uint32(info.Mode().Perm()))
		}
	}
	return nil
}

// LoadConfig is load_config(): the §2 file contract, one read, one parse, one
// validate.
//
// Order follows spec §4.1: stat first, refuse a non-regular file, a non-root
// owner or a group/other-accessible mode, refuse NUL bytes and invalid UTF-8,
// then parse and validate what was read. The bytes are copied in memory, which
// satisfies the spec's private-copy rule — the operator's file is never
// re-opened — without writing a temp file this tool would then have to clean
// up on every exit path (a deliberate difference, docs/KNOWN-ISSUES.md).
func LoadConfig(sys Sys, argument string) (*awgconf.Config, error) {
	path := ResolveConfigPath(argument)
	if err := CheckConfigFile(sys, path); err != nil {
		return nil, err
	}
	data, err := sys.ReadFile(path)
	if err != nil {
		return nil, refuse(ExitConfig, "%s: %s", path, readErrorOf(err))
	}
	if index := indexByte(data, 0); index >= 0 {
		return nil, refuse(ExitSyntax, "%s: NUL byte at offset %d", path, index)
	}
	if offset := firstInvalidUTF8(data); offset >= 0 {
		return nil, refuse(ExitSyntax,
			"%s: not valid UTF-8 at offset %d", path, offset)
	}
	cfg, err := awgconf.Parse(string(data), path)
	if err != nil {
		return nil, err
	}
	if err := awgconf.Validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func indexByte(data []byte, want byte) int {
	for index, value := range data {
		if value == want {
			return index
		}
	}
	return -1
}

// firstInvalidUTF8 is Python's UnicodeDecodeError.start: the offset of the
// first byte that does not start a valid UTF-8 sequence (-1 when all do).
func firstInvalidUTF8(data []byte) int {
	for index := 0; index < len(data); {
		r, size := utf8.DecodeRune(data[index:])
		if r == utf8.RuneError && size == 1 {
			return index
		}
		index += size
	}
	return -1
}

// InterfaceLine is `^(awg[0-9]+):` — the interface names `ifconfig -a` lists.
var interfaceLine = regexp.MustCompile(`^(awg[0-9]+):`)

// probeTimeout is the deadline every read-only host probe gets (E-03). It is
// a variable only so a test can shrink it; production uses DefaultTimeout.
var probeTimeout = DefaultTimeout

// ListInterfaces is System.list_interfaces(): every awgN present, in
// `ifconfig -a` order.
func ListInterfaces(sys Sys) ([]string, error) {
	code, stdout, stderr, err := runWithErr(sys,
		[]string{IfconfigPath, "-a"}, nil, nil, probeTimeout)
	if errors.Is(err, awgsys.ErrTimeout) {
		return nil, refuse(ExitPrecondition,
			"ifconfig -a timed out after %s; the interface list is unknown",
			probeTimeout)
	}
	if code != 0 {
		return nil, refuse(ExitPrecondition, "ifconfig -a failed: %s",
			detailText(stderr, stdout, code))
	}
	names := make([]string, 0, 4)
	for _, line := range splitLines(stdout) {
		match := interfaceLine.FindStringSubmatch(line)
		if match == nil || slices.Contains(names, match[1]) {
			continue
		}
		names = append(names, match[1])
	}
	return names, nil
}

// InspectInterface is inspect_interface(): `ifconfig <iface>` and the marker
// its description carried. ok is false when the interface cannot be read,
// which is the oracle's (None, None); err is non-nil only when the probe did
// not complete (a timeout), so a hung probe is never reported as absent.
func InspectInterface(sys Sys, iface string) (text string, ok bool, err error) {
	code, stdout, stderr, err := runWithErr(sys,
		[]string{IfconfigPath, iface}, nil, nil, probeTimeout)
	if errors.Is(err, awgsys.ErrTimeout) {
		return "", false, refuse(ExitPrecondition,
			"ifconfig %s timed out after %s; cannot tell whether the interface exists: %s",
			iface, probeTimeout, detailText(stderr, stdout, code))
	}
	if err != nil {
		return "", false, refuse(ExitPrecondition,
			"ifconfig %s failed to run: %s",
			iface, detailText(stderr, stdout, code))
	}
	if code != 0 {
		return "", false, nil
	}
	return stdout, true, nil
}

// InspectHost is the read-only interface probe of spec §9: every awgN and the
// ownership marker it carries, in `ifconfig -a` order.
func InspectHost(sys Sys) ([]Inspected, error) {
	names, err := ListInterfaces(sys)
	if err != nil {
		return nil, err
	}
	inspected := make([]Inspected, 0, len(names))
	for _, iface := range names {
		text, ok, err := InspectInterface(sys, iface)
		if err != nil {
			return nil, err
		}
		if !ok {
			inspected = append(inspected, Inspected{Iface: iface})
			continue
		}
		marker, hasMarker := InterfaceMarker(text)
		inspected = append(inspected, Inspected{
			Iface:     iface,
			Marker:    marker,
			HasMarker: hasMarker,
		})
	}
	return inspected, nil
}

// OwnedInterfaces is owned_interfaces(): the live interfaces this config owns
// and the ones that carry another config's marker. Both lists come out of one
// probe, so `down` can tell "not up" from "someone else's tunnel".
func OwnedInterfaces(sys Sys, name string) (owned []string, foreign []Foreign, err error) {
	inspected, err := InspectHost(sys)
	if err != nil {
		return nil, nil, err
	}
	owned, foreign = Classify(inspected, name)
	return owned, foreign, nil
}

// Resolver is the name resolution of spec §5. It is an interface so a test
// never touches the network; production passes net.DefaultResolver.
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Prober builds the host facts one run needs: the interface list and the
// endpoint resolution of every hostname Endpoint.
type Prober struct {
	Sys      Sys
	Resolver Resolver
}

// Candidates resolves every hostname Endpoint once, during preparation. A
// literal endpoint is never handed to the resolver (§5).
func (p Prober) Candidates(cfg *awgconf.Config) (map[string][]Candidate, error) {
	candidates := make(map[string][]Candidate, len(cfg.Peers))
	resolver := p.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	for _, peer := range cfg.Peers {
		if peer.Endpoint == "" || peer.EndpointIsLiteral {
			continue
		}
		infos, err := resolver.LookupIPAddr(context.Background(), peer.EndpointHost)
		if err != nil {
			return nil, refuse(ExitResolve,
				"%s: %s: cannot resolve endpoint %s: %s",
				cfg.Source, peer.Endpoint, peer.EndpointHost, resolveError(err))
		}
		seen := make(map[string]bool, len(infos))
		list := make([]Candidate, 0, len(infos))
		for _, info := range infos {
			if info.IP == nil {
				continue
			}
			ip := info.IP.String()
			key := fmt.Sprintf("%s/%d", ip, peer.EndpointPort)
			if seen[key] {
				continue
			}
			seen[key] = true
			family := 4
			if info.IP.To4() == nil {
				family = 6
			}
			list = append(list, Candidate{IP: ip, Port: peer.EndpointPort, Family: family})
		}
		if len(list) == 0 {
			return nil, refuse(ExitResolve,
				"%s: %s: cannot resolve endpoint %s: no address",
				cfg.Source, peer.Endpoint, peer.EndpointHost)
		}
		candidates[peer.Endpoint] = list
	}
	return candidates, nil
}

// endpointCandidates is _endpoint_candidates(): getaddrinfo rows into the
// de-duplicated Candidate list §5 chooses from.
func endpointCandidates(infos []net.IPAddr, port int) []Candidate {
	seen := make(map[string]bool, len(infos))
	list := make([]Candidate, 0, len(infos))
	for _, info := range infos {
		if info.IP == nil {
			continue
		}
		ip := info.IP.String()
		key := fmt.Sprintf("%s/%d", ip, port)
		if seen[key] {
			continue
		}
		seen[key] = true
		family := 4
		if info.IP.To4() == nil {
			family = 6
		}
		list = append(list, Candidate{IP: ip, Port: port, Family: family})
	}
	return list
}

// resolveError is the resolver's reason in the oracle's slot. The text itself
// cannot be identical to Python's: it prints getaddrinfo's strerror, which the
// Go resolver never produces. The two shapes a lookup failure has on this
// platform are mapped to the strings getaddrinfo would have printed, and
// anything else is reported as Go said it (docs/KNOWN-ISSUES.md).
func resolveError(err error) string {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		switch {
		case dns.IsNotFound:
			return "Name or service not known"
		case dns.IsTimeout:
			return "Temporary failure in name resolution"
		}
		if dns.Err != "" {
			return dns.Err
		}
	}
	return err.Error()
}

// GatewayLine is the `gateway:` line of `route -n get` output.
var gatewayLine = regexp.MustCompile(`(?m)^\s*gateway:\s*(\S+)\s*$`)

// ParseGateway is parse_gateway(): the gateway of `route -n get` output, or ""
// when the output carries none. The second result separates "no gateway line"
// from a gateway that is the empty string, which is the oracle's None/str
// distinction.
func ParseGateway(text string) (string, bool) {
	match := gatewayLine.FindStringSubmatch(text)
	if match == nil {
		return "", false
	}
	return match[1], true
}

// UnderlayLine is the `interface:` line of `route -n get` output.
var (
	underlayLine = regexp.MustCompile(`(?m)^\s*interface:\s*(\S+)\s*$`)
	ifconfigMTU  = regexp.MustCompile(`\bmtu\s+(\d+)`)
)

// UnderlayMTU is underlay_mtu(): the MTU of the interface the endpoint's path
// leaves by, or false when either read fails. Two reads, the retired tool's
// resolve_mtu.
func UnderlayMTU(sys Sys, endpoint string, timeout time.Duration) (int, bool) {
	if endpoint == "" {
		return 0, false
	}
	code, stdout, _ := run(sys, []string{RoutePath, "-n", "get", endpoint}, nil, nil, timeout)
	if code != 0 {
		return 0, false
	}
	match := underlayLine.FindStringSubmatch(stdout)
	if match == nil {
		return 0, false
	}
	code, stdout, _ = run(sys, []string{IfconfigPath, match[1]}, nil, nil, timeout)
	if code != 0 {
		return 0, false
	}
	match = ifconfigMTU.FindStringSubmatch(stdout)
	if match == nil {
		return 0, false
	}
	mtu, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, false
	}
	return mtu, true
}
