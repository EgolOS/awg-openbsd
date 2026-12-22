// SPDX-License-Identifier: ISC

package setup

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EgolOS/awg-openbsd/internal/awgsys"
)

// Probe errors
var (
	ErrProbeFailed      = errors.New("probe failed")
	ErrProbeUnreadable  = errors.New("probe unreadable")
	ErrRouteParse       = errors.New("route parse error")
	ErrUdpParse         = errors.New("udp parse error")
	ErrManifestParse    = errors.New("manifest parse error")
	ErrStateMismatch    = errors.New("state mismatch")
	ErrProvisionFailed  = errors.New("provision failed")
	ErrPlan             = errors.New("plan error")
	ErrUsage            = errors.New("usage error")
	ErrDetectionRefusal = errors.New("detection refusal")
	ErrLocked           = errors.New("locked")
	ErrStateCorrupt     = errors.New("state corrupt")
	ErrStateUnsafe      = errors.New("state unsafe")
)

// Constants from the Python oracle
const (
	// Exit codes
	ExitOK              = 0
	ExitCancelled       = 1
	ExitUsage           = 2
	ExitNotInstalled    = 3
	ExitRebootRequired  = 4
	ExitInconsistent    = 5
	ExitUnsupported     = 6
	ExitExistingState   = 7
	ExitGenFailed       = 8
	ExitDupName         = 9
	ExitSubnetExhausted = 10
	ExitStateLocked     = 11
	ExitCorruptState    = 12
	ExitUnsafeStateDir  = 13
	ExitNoManagedState  = 14
	// ExitNotDurable means the publish rename succeeded but the state root
	// could not be flushed: the new state is live and the previous copy is kept.
	ExitNotDurable = 15
	// ExitInterruptedPublish means --status found a `.previous.` tree left by
	// a publish that stopped before it finished cleaning up.
	ExitInterruptedPublish = 16

	// Installer classification verdicts
	InstallerInstalled = "installed"
	InstallerStaged    = "staged"
	InstallerStock     = "stock"
	InstallerRefuse    = "refuse"

	// Pair verification tokens
	PairStaged      = "staged"
	PairAwgRelink   = "awg-relink"
	PairStockRelink = "stock-relink"

	// Kernel configs
	KernelConfigAWG    = "AWG.MP"
	KernelConfigsStock = "GENERIC,GENERIC.MP"

	// Paths
	InstallDB               = "/var/db/awg-install"
	ManifestPath            = "/var/db/awg-install/manifest"
	PreinstallInventoryPath = "/var/db/awg-install/preinstall.inventory"
	KernelDB                = "/var/db/kernel.SHA256"
	IfconfigBin             = "/sbin/ifconfig"
	IfAwgHeader             = "/usr/include/net/if_awg.h"
	BsdFile                 = "/bsd"
	AwgConfDir              = "/etc/amnezia/amneziawg"
	HostnameDir             = "/etc"

	// State paths
	StateDirName    = "first-device"
	StateRecordPath = "state.json"
	StagingPrefix   = ".staging."
	PreviousPrefix  = ".previous."

	// Schema
	StateSchema       = 2
	StateSchemaLegacy = 1
	StatePhaseLegacy  = "first-device"
	StatePhaseManaged = "managed"

	// Tunnel
	TunnelInterface = "awg0"
	FirstPeer       = "client"
	PlanMode        = "split"
	GeneratorTool   = "awg-config-gen"

	// Probe
	ProbeTimeout = 15 * time.Second
)

// Probe environment (controlled, exact variable set)
var ProbeEnv = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"}

// Probe argv allowlist (fixed, never assembled from input)
// These match the Python ALLOWED_PROBES exactly
var (
	ProbeRoutes   = []string{"route", "-n", "show", "-inet"}
	ProbeUDP      = []string{"netstat", "-an", "-p", "udp"}
	ProbeIfaces   = []string{"netstat", "-in"}
	ProbeDomains  = []string{"netstat", "-R"}
	ProbeRtable   = []string{"id", "-R"}
	ProbeCloners  = []string{"ifconfig", "-C"}
	ProbeAwgIface = []string{"ifconfig", TunnelInterface}
	ProbeUnameV   = []string{"uname", "-v"}
	ProbeUnameR   = []string{"uname", "-r"}

	// Regex patterns
	RouteHeader          = []string{"Destination", "Gateway", "Flags", "Refs", "Use", "Mtu", "Prio", "Iface"}
	RouteFlagChars       = "123BbCcDGHhLlMmnPRSTU"
	UsableDefaultFlags   = "UGSP123"
	UnusableDefaultFlags = "BbCcDHLlMmRTn"
	MacRe                = regexp.MustCompile(`^[0-9a-fA-F]{2}(?::[0-9a-fA-F]{2}){5}$`)
	LinkGatewayRe        = regexp.MustCompile(`^link#[0-9]+$`)
	IfnameRe             = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	DomainRe             = regexp.MustCompile(`^Rdomain\s+([0-9]+)$`)
	DomainIfacesRe       = regexp.MustCompile(`^Interfaces:\s+(\S.*)$`)
	DomainTableRe        = regexp.MustCompile(`^Routing table:\s+([0-9]+)$`)

	// ifconfig awg0 patterns
	IfaceHeaderRe   = regexp.MustCompile(`^(?P<name>[A-Za-z][A-Za-z0-9]*): flags=(?P<flags>[0-9a-fA-F]+)<(?P<set>[A-Za-z0-9_,]*)>`)
	PeerHeadRe      = regexp.MustCompile(`^\tawgpeer (?P<key>\S+)$`)
	PeerAipRe       = regexp.MustCompile(`^\t\tawgaip (?P<address>[0-9]{1,3}(?:\.[0-9]{1,3}){3})/(?P<prefix>[0-9]{1,2})$`)
	PeerHandshakeRe = regexp.MustCompile(`^\t\tlast handshake: (?P<age>[0-9]+) seconds ago$`)

	// Non-global endpoint networks (explicit list, not is_private)
	NonGlobalEndpointNetworks = []*net.IPNet{
		mustParseCIDR("0.0.0.0/8"),
		mustParseCIDR("10.0.0.0/8"),
		mustParseCIDR("100.64.0.0/10"),
		mustParseCIDR("127.0.0.0/8"),
		mustParseCIDR("169.254.0.0/16"),
		mustParseCIDR("172.16.0.0/12"), // scan:allow-fixture[sha1:c50453f0fdef43051e2e198ebe9f77f4bcfe90a0]
		mustParseCIDR("192.0.0.0/24"),
		mustParseCIDR("192.0.2.0/24"),
		mustParseCIDR("192.168.0.0/16"), // scan:allow-fixture[sha1:37b0b39507fd4483bc259c0d02d28f15629e1cf2]
		mustParseCIDR("198.18.0.0/15"),
		mustParseCIDR("198.51.100.0/24"),
		mustParseCIDR("203.0.113.0/24"),
		mustParseCIDR("224.0.0.0/4"),
		mustParseCIDR("240.0.0.0/4"),
		mustParseCIDR("255.255.255.255/32"),
	}

	// Unsupported egress interface names
	EgressUnsupportedRe = regexp.MustCompile(`^(lo|enc|pflog|pfsync|tun|wg|awg)[0-9]*$`)

	// IPv4 host address in netstat -in
	IPv4HostRe = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)

	// Device name validation
	DeviceRe = regexp.MustCompile(`^[a-z][a-z0-9]{0,14}$`)

	// AWG interface pattern
	AwgIfRe = regexp.MustCompile(`^awg[0-9]+$`)

	// Hostname AWG pattern
	HostnameAwgRe = regexp.MustCompile(`^hostname\.awg[0-9]+$`)

	// Manifest
	ManifestSchema       = "3"
	RequiredManifestKeys = []string{"schema", "generation", "uname_r", "installed_bsd_sha256", "installed_ifconfig_sha256"}
	Sha256Re             = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// Kernel DB
	KernelDBRe = regexp.MustCompile(`^SHA256 \((?P<path>[^)]+)\) = (?P<sha>[0-9a-fA-F]{64})$`)

	// Kernel version record
	KernelReleaseRe       = regexp.MustCompile(`^[0-9]{1,2}\.[0-9]{1,2}$`)
	KernelVersionRecordRe = regexp.MustCompile(`^(?P<config>[A-Za-z0-9_.]{1,40})#(?P<build>[0-9]{1,6})$`)
	KernelOstypeSuffix    = []byte("OpenBSD\x00")
	KernelImageChunk      = 1 << 20
	KernelImageMaxBytes   = 256 << 20
	KernelRecordMaxToken  = 64

	// Subnet and port candidates
	SubnetCandidates = func() []netip.Prefix {
		var candidates []netip.Prefix
		for i := 0; i < 256; i++ {
			candidates = append(candidates, mustParsePrefix(fmt.Sprintf("10.66.%d.0/24", i)))
		}
		for i := 0; i < 256; i++ {
			candidates = append(candidates, mustParsePrefix(fmt.Sprintf("172.16.%d.0/24", i)))
		}
		return candidates
	}()
	PortCandidates = func() []int {
		var ports []int
		for p := 51820; p < 51850; p++ {
			ports = append(ports, p)
		}
		return ports
	}()

	// Supported routing domain/table
	SupportedDomain = 0
	SupportedTable  = 0

	// Secret-like pattern for masking
	SecretLikeRe = regexp.MustCompile(`[A-Za-z0-9+/]{40,}={0,2}`)
)

func mustParseCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic("invalid CIDR constant: " + s)
	}
	return n
}

func mustParsePrefix(s string) netip.Prefix {
	p, err := netip.ParsePrefix(s)
	if err != nil {
		panic("invalid prefix constant: " + s)
	}
	return p
}

// ProbeAdapter is the interface for read-only host probes.
// The production implementation uses awgsys.System with fixed argv, timeout, and controlled env.
// Tests inject a fake that returns scripted results.
type ProbeAdapter interface {
	// Run executes a fixed-argv command with timeout and controlled environment.
	// The argv must be one of the allowlisted probes.
	Run(ctx context.Context, argv []string) (stdout, stderr string, code int, err error)

	// Stat returns file info (lstat semantics: never follow symlinks).
	Stat(path string) (os.FileInfo, error)

	// ReadDir reads a directory.
	ReadDir(path string) ([]os.DirEntry, error)

	// ReadFile reads a file as text (UTF-8).
	ReadFile(path string) (string, error)

	// SHA256File returns the sha256 hex digest of a file.
	SHA256File(path string) (string, error)

	// KernelVersionRecord reads the kernel image's embedded version records.
	KernelVersionRecord(path string) ([][2]string, error)

	// IsTTY returns whether stdin/stdout are a TTY.
	IsTTY() bool

	// EUID returns the effective UID (for root check).
	EUID() int

	// ReadLine reads a line from stdin. ok is false at end of input, which the
	// oracle models as None and treats as a cancellation; an empty line is a
	// real answer meaning "detect it".
	ReadLine() (line string, ok bool)
}

// StateRoot is the wizard's state root.  It is a variable rather than a
// constant so a test can point the whole flow at a temp directory, which is the
// seam the oracle gets from its `root` parameter.
var StateRoot = "/var/db/awg-setup"

// SystemProbes is the production probe adapter using awgsys.System.
type SystemProbes struct {
	sys awgsys.System
}

// NewSystemProbes creates the production probe adapter.
func NewSystemProbes() *SystemProbes {
	return &SystemProbes{sys: awgsys.System{}}
}

// Run executes an allowlisted probe command.
func (p *SystemProbes) Run(ctx context.Context, argv []string) (stdout, stderr string, code int, err error) {
	// Verify argv is in the allowlist
	key := argvKey(argv)
	if !isAllowedProbe(key) {
		return "", "", 1, fmt.Errorf("%w: refusing non-allowlisted command: %v", ErrProbeFailed, argv)
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()

	stdout, stderr, code, err = p.sys.Exec(ctx, awgsys.ExecOpts{
		Argv:       argv,
		Stdin:      nil,
		Env:        ProbeEnv,
		ReplaceEnv: true, // controlled environment: exact variable set
		Timeout:    ProbeTimeout,
	})
	if err != nil {
		if errors.Is(err, awgsys.ErrTimeout) {
			return "", "", 0, fmt.Errorf("%w: probe failed: %s (timeout)", ErrProbeFailed, strings.Join(argv, " "))
		}
		return "", "", 1, fmt.Errorf("%w: probe failed: %s (%v)", ErrProbeFailed, strings.Join(argv, " "), err)
	}
	if code != 0 {
		return "", "", code, fmt.Errorf("%w: probe failed: %s (exit %d)", ErrProbeFailed, strings.Join(argv, " "), code)
	}
	return stdout, stderr, code, nil
}

func argvKey(argv []string) string {
	return strings.Join(argv, "\x00")
}

func isAllowedProbe(key string) bool {
	allowed := map[string]bool{
		argvKey(ProbeRoutes):   true,
		argvKey(ProbeUDP):      true,
		argvKey(ProbeIfaces):   true,
		argvKey(ProbeDomains):  true,
		argvKey(ProbeRtable):   true,
		argvKey(ProbeCloners):  true,
		argvKey(ProbeAwgIface): true,
		argvKey(ProbeUnameV):   true,
		argvKey(ProbeUnameR):   true,
	}
	return allowed[key]
}

// Stat wraps awgsys.System.Lstat (lstat semantics: never follow symlinks).
func (p *SystemProbes) Stat(path string) (os.FileInfo, error) {
	return p.sys.Lstat(path)
}

// ReadDir wraps awgsys.System.ReadDir.
func (p *SystemProbes) ReadDir(path string) ([]os.DirEntry, error) {
	return p.sys.ReadDir(path)
}

// ReadFile reads a file as UTF-8 text.  A file whose bytes are not valid UTF-8
// is unreadable, not a string with replacement characters: the oracle's
// read_text raises ProbeUnreadable("cannot decode %s (invalid UTF-8)") and the
// classifier answers "cannot read host state (…); run as root".
func (p *SystemProbes) ReadFile(path string) (string, error) {
	data, err := p.sys.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", NewProbeUnreadable(fmt.Sprintf("cannot decode %s (invalid UTF-8)", path))
	}
	return string(data), nil
}

// SHA256File returns the sha256 hex digest of a file.
func (p *SystemProbes) SHA256File(path string) (string, error) {
	data, err := p.sys.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:]), nil
}

// KernelVersionRecord reads the kernel image's embedded version records.
// Returns a slice of (release, version) pairs.
func (p *SystemProbes) KernelVersionRecord(path string) ([][2]string, error) {
	info, err := p.sys.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: cannot read %s (%v)", ErrProbeUnreadable, path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular kernel image", ErrProbeUnreadable, path)
	}
	if info.Size() <= 0 || info.Size() > int64(KernelImageMaxBytes) {
		return nil, fmt.Errorf("%w: %s has an implausible size", ErrProbeUnreadable, path)
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot read %s (%v)", ErrProbeUnreadable, path, err)
	}
	defer f.Close()

	var found [][2]string
	needle := KernelOstypeSuffix
	pending := make([]byte, 0, len(needle))
	buf := make([]byte, KernelImageChunk)

	for {
		n, err := f.Read(buf)
		if n == 0 && err != nil {
			break
		}
		data := append(pending, buf[:n]...)
		searchFrom := 0
		partialAt := -1

		for {
			at := indexBytes(data, needle, searchFrom)
			if at < 0 {
				break
			}
			rest := data[at+len(needle):]
			first := indexByte(rest, 0)
			if first < 0 {
				if len(rest) > KernelRecordMaxToken {
					searchFrom = at + len(needle)
					continue
				}
				partialAt = at
				break
			}
			if first > KernelRecordMaxToken {
				searchFrom = at + len(needle)
				continue
			}
			second := indexByte(rest[first+1:], 0)
			if second < 0 {
				if len(rest)-first-1 > KernelRecordMaxToken {
					searchFrom = at + len(needle)
					continue
				}
				partialAt = at
				break
			}
			second += first + 1
			if second-first-1 > KernelRecordMaxToken {
				searchFrom = at + len(needle)
				continue
			}
			release := rest[:first]
			version := rest[first+1 : second]
			record := recordFromFields(release, version)
			if record != nil {
				found = append(found, *record)
			}
			searchFrom = at + len(needle)
		}

		if partialAt >= 0 {
			pending = data[partialAt:]
		} else {
			keep := len(needle) - 1
			if len(data) >= keep {
				pending = data[len(data)-keep:]
			} else {
				pending = data
			}
		}
	}

	return found, nil
}

func indexBytes(data, needle []byte, start int) int {
	for i := start; i <= len(data)-len(needle); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if data[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func indexByte(data []byte, b byte) int {
	for i, v := range data {
		if v == b {
			return i
		}
	}
	return -1
}

func recordFromFields(release, version []byte) *[2]string {
	releaseStr, err := asciiString(release)
	if err != nil {
		return nil
	}
	versionStr, err := asciiString(version)
	if err != nil {
		return nil
	}
	if !KernelReleaseRe.MatchString(releaseStr) {
		return nil
	}
	if !KernelVersionRecordRe.MatchString(versionStr) {
		return nil
	}
	return &[2]string{releaseStr, versionStr}
}

func asciiString(b []byte) (string, error) {
	for _, c := range b {
		if c > 127 {
			return "", fmt.Errorf("non-ASCII byte")
		}
	}
	return string(b), nil
}

// IsTTY returns whether stdin/stdout are a TTY.
func (p *SystemProbes) IsTTY() bool {
	// Ask the terminal itself (termios ioctl), not the file mode: /dev/null is
	// ModeCharDevice and is not a terminal.  Use the descriptors directly;
	// wrapping fd 0/1 in os.NewFile and closing the wrapper closes the
	// descriptor itself, which is why a rooted run computed the plan, rendered
	// it, and wrote it into a closed stdout: nothing printed.
	return isTerminalFD(int(os.Stdin.Fd())) && isTerminalFD(int(os.Stdout.Fd()))
}

// EUID returns the effective UID.
func (p *SystemProbes) EUID() int {
	return p.sys.EUID()
}

// ReadLine reads a line from stdin.
func (p *SystemProbes) ReadLine() (string, bool) {
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		if line == "" {
			return "", false
		}
	}
	return strings.TrimSuffix(line, "\n"), true
}

// DetectionRefusalError wraps a detection refusal with its exit code.
type DetectionRefusalError struct {
	Code    int
	Message string
}

func (e *DetectionRefusalError) Error() string {
	return e.Message
}

// NewDetectionRefusal creates a detection refusal error.
func NewDetectionRefusal(code int, message string) *DetectionRefusalError {
	return &DetectionRefusalError{Code: code, Message: message}
}

// ProbeError wraps a probe error.
type ProbeError struct {
	Message string
}

func (e *ProbeError) Error() string {
	return e.Message
}

// NewProbeError creates a probe error.
func NewProbeError(message string) *ProbeError {
	return &ProbeError{Message: message}
}

// ProbeUnreadableError wraps an unreadable probe error.
type ProbeUnreadableError struct {
	Message string
}

func (e *ProbeUnreadableError) Error() string {
	return e.Message
}

// NewProbeUnreadable creates an unreadable probe error.
func NewProbeUnreadable(message string) *ProbeUnreadableError {
	return &ProbeUnreadableError{Message: message}
}

// RouteParseError wraps a route parsing error.
type RouteParseError struct {
	Message string
}

func (e *RouteParseError) Error() string {
	return e.Message
}

// NewRouteParseError creates a route parse error.
func NewRouteParseError(message string) *RouteParseError {
	return &RouteParseError{Message: message}
}

// UdpParseError wraps a UDP parsing error.
type UdpParseError struct {
	Message string
}

func (e *UdpParseError) Error() string {
	return e.Message
}

// NewUdpParseError creates a UDP parse error.
func NewUdpParseError(message string) *UdpParseError {
	return &UdpParseError{Message: message}
}

// ManifestError wraps a manifest parsing error.
type ManifestError struct {
	Message string
}

func (e *ManifestError) Error() string {
	return e.Message
}

// NewManifestError creates a manifest error.
func NewManifestError(message string) *ManifestError {
	return &ManifestError{Message: message}
}

// StateMismatchError wraps a state mismatch error.
type StateMismatchError struct {
	Message string
}

func (e *StateMismatchError) Error() string {
	return e.Message
}

// NewStateMismatch creates a state mismatch error.
func NewStateMismatch(message string) *StateMismatchError {
	return &StateMismatchError{Message: message}
}

// PlanError wraps a plan error.
type PlanError struct {
	Message string
}

func (e *PlanError) Error() string {
	return e.Message
}

// NewPlanError creates a plan error.
func NewPlanError(message string) *PlanError {
	return &PlanError{Message: message}
}

// UsageError wraps a usage error.
type UsageError struct {
	Message string
}

func (e *UsageError) Error() string {
	return e.Message
}

// NewUsageError creates a usage error.
func NewUsageError(message string) *UsageError {
	return &UsageError{Message: message}
}
