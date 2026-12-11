// SPDX-License-Identifier: ISC

package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// StateRecord represents the managed state record (state.json)
// Schema 1: one device, name in "peer"
// Schema 2: ordered "devices" list (add path), upgrades on first add
// Fields match the Python oracle exactly (sbin/awg-setup state_record)
type StateRecord struct {
	Schema           int               `json:"schema"`
	Phase            string            `json:"phase"`
	Interface        string            `json:"interface"`
	Peer             string            `json:"peer,omitempty"` // Schema 1 only
	EgressDevice     string            `json:"egress_device"`
	Endpoint         string            `json:"endpoint"`
	Port             int               `json:"port"`
	Subnet           string            `json:"subnet"`
	ServerAddress    string            `json:"server_address"`
	ClientAddress    string            `json:"client_address"`
	Mode             string            `json:"mode"`
	DNSMode          string            `json:"dns_mode"`
	TunnelStarted    bool              `json:"tunnel_started"`
	Generator        string            `json:"generator"`
	GeneratorVersion string            `json:"generator_version"`
	Devices          []Device          `json:"devices,omitempty"` // Schema 2+
	Files            map[string]string `json:"files"`             // file name -> sha256
}

// Device represents a managed device in the state record (Schema 2+)
type Device struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	File    string `json:"file"`
}

// Manifest represents the installer manifest (schema 3)
type Manifest struct {
	Schema                  string `json:"schema"`
	Generation              string `json:"generation"`
	Timestamp               string `json:"timestamp"`
	UnameR                  string `json:"uname_r"`
	UnameV                  string `json:"uname_v"`
	ReleaseTag              string `json:"release_tag"`
	InstalledBsdSHA256      string `json:"installed_bsd_sha256"`
	InstalledBsdSize        string `json:"installed_bsd_size"`
	InstalledIfconfigSHA256 string `json:"installed_ifconfig_sha256"`
	InstalledIfconfigSize   string `json:"installed_ifconfig_size"`
	InstalledIfAwgHSHA256   string `json:"installed_if_awg_h_sha256"`
	InstalledAwgctlSHA256   string `json:"installed_awgctl_sha256"`
	InstalledAt             string `json:"installed_at"`
	RelinkState             string `json:"relink_state"`
	BackupGeneration        string `json:"backup_generation"`
	BackupBsdSHA256         string `json:"backup_bsd_sha256"`
	BackupIfAwgHSHA256      string `json:"backup_if_awg_h_sha256"`
}

// PreinstallInventory represents the installer's pre-install record
type PreinstallInventory struct {
	Schema                  string   `json:"schema"`
	RecordedAt              string   `json:"recorded_at"`
	StockBsdSHA256          string   `json:"stock_bsd_sha256"`
	StockIfconfigSHA256     string   `json:"stock_ifconfig_sha256"`
	StockKernelSHA256SHA256 string   `json:"stock_kernel_sha256_sha256"`
	ConfFiles               []string `json:"conf_file,omitempty"`
}

// InstallerClassification is the result of classify_installer
type InstallerClassification struct {
	Verdict string
	Code    int
	Lines   []string
}

// ParseManifest parses the installer manifest text (key=value lines)
func ParseManifest(text string) (*Manifest, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewManifestError("empty manifest")
	}

	values := make(map[string]string)
	// Python's str.splitlines() drops exactly one trailing newline and keeps an
	// empty element for a second one, which the oracle then refuses as a blank
	// line.  Trimming every trailing newline (as this did) accepted manifests
	// the oracle rejects, and the messages carry no line numbers there either.
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			return nil, NewManifestError("blank line in the installer manifest")
		}
		if !strings.Contains(line, "=") {
			return nil, NewManifestError("installer manifest line is not key=value")
		}
		key, value, _ := strings.Cut(line, "=")
		if key == "" {
			return nil, NewManifestError("installer manifest has an empty key")
		}
		if _, exists := values[key]; exists {
			return nil, NewManifestError(fmt.Sprintf("duplicate key in the installer manifest: %s", key))
		}
		values[key] = value
	}

	// Check required keys
	for _, key := range RequiredManifestKeys {
		if _, ok := values[key]; !ok {
			return nil, NewManifestError(fmt.Sprintf("installer manifest is missing %s", key))
		}
	}

	// Validate schema
	if values["schema"] != ManifestSchema {
		return nil, NewManifestError(fmt.Sprintf("unsupported installer manifest schema %s", PyRepr(values["schema"])))
	}

	// Validate generation is numeric (digits only, like Python's isdigit)
	gen := values["generation"]
	if gen == "" || !isDigitsOnly(gen) {
		return nil, NewManifestError("installer manifest generation is not numeric")
	}

	// Validate SHA256 fields
	for _, key := range []string{"installed_bsd_sha256", "installed_ifconfig_sha256"} {
		if !Sha256Re.MatchString(values[key]) {
			return nil, NewManifestError(fmt.Sprintf("installer manifest %s is not a sha256", key))
		}
	}

	// AWG-only members are empty in stock/rolled-back generation; when present must be well-formed
	for _, key := range []string{"installed_if_awg_h_sha256", "installed_awgctl_sha256", "backup_bsd_sha256", "backup_if_awg_h_sha256"} {
		if v := values[key]; v != "" && !Sha256Re.MatchString(v) {
			return nil, NewManifestError(fmt.Sprintf("installer manifest %s is not a sha256", key))
		}
	}

	return &Manifest{
		Schema:                  values["schema"],
		Generation:              values["generation"],
		Timestamp:               values["timestamp"],
		UnameR:                  values["uname_r"],
		UnameV:                  values["uname_v"],
		ReleaseTag:              values["release_tag"],
		InstalledBsdSHA256:      values["installed_bsd_sha256"],
		InstalledBsdSize:        values["installed_bsd_size"],
		InstalledIfconfigSHA256: values["installed_ifconfig_sha256"],
		InstalledIfconfigSize:   values["installed_ifconfig_size"],
		InstalledIfAwgHSHA256:   values["installed_if_awg_h_sha256"],
		InstalledAwgctlSHA256:   values["installed_awgctl_sha256"],
		InstalledAt:             values["installed_at"],
		RelinkState:             values["relink_state"],
		BackupGeneration:        values["backup_generation"],
		BackupBsdSHA256:         values["backup_bsd_sha256"],
		BackupIfAwgHSHA256:      values["backup_if_awg_h_sha256"],
	}, nil
}

// ParsePreinstallInventory parses the installer's pre-install inventory
func ParsePreinstallInventory(text string) (*PreinstallInventory, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewManifestError("empty pre-install inventory")
	}

	values := make(map[string]string)
	var confFiles []string

	// Use splitlines-like behavior: split on \n but don't create trailing empty element
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for lineNum, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			return nil, NewManifestError(fmt.Sprintf("blank line in the pre-install inventory at line %d", lineNum+1))
		}
		if !strings.Contains(line, "=") {
			return nil, NewManifestError(fmt.Sprintf("pre-install inventory line is not key=value at line %d: %s", lineNum+1, line))
		}
		key, value, _ := strings.Cut(line, "=")
		if key == "" {
			return nil, NewManifestError(fmt.Sprintf("pre-install inventory has an empty key at line %d", lineNum+1))
		}
		if key == "conf_file" {
			confFiles = append(confFiles, value)
			continue
		}
		if _, exists := values[key]; exists {
			return nil, NewManifestError(fmt.Sprintf("duplicate key in the pre-install inventory: %s", key))
		}
		values[key] = value
	}

	// Validate schema
	if values["schema"] != "1" {
		return nil, NewManifestError(fmt.Sprintf("unsupported pre-install inventory schema %s", PyRepr(values["schema"])))
	}

	// Validate required keys
	for _, key := range []string{"stock_bsd_sha256", "stock_ifconfig_sha256"} {
		value := values[key]
		if value == "" {
			return nil, NewManifestError(fmt.Sprintf("pre-install inventory is missing %s", key))
		}
		if !Sha256Re.MatchString(value) {
			return nil, NewManifestError(fmt.Sprintf("pre-install inventory %s is not a sha256", key))
		}
	}

	return &PreinstallInventory{
		Schema:                  values["schema"],
		RecordedAt:              values["recorded_at"],
		StockBsdSHA256:          values["stock_bsd_sha256"],
		StockIfconfigSHA256:     values["stock_ifconfig_sha256"],
		StockKernelSHA256SHA256: values["stock_kernel_sha256_sha256"],
		ConfFiles:               confFiles,
	}, nil
}

// KernelDBSHA returns the sha256 recorded for path in /var/db/kernel.SHA256
func KernelDBSHA(text, path string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", NewManifestError("empty kernel integrity DB")
	}

	found := ""
	seen := make(map[string]bool)
	for lineNum, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		match := KernelDBRe.FindStringSubmatch(line)
		if match == nil {
			return "", NewManifestError(fmt.Sprintf("unrecognised kernel integrity line at line %d", lineNum+1))
		}
		recordedPath := match[1]
		if seen[recordedPath] {
			return "", NewManifestError(fmt.Sprintf("duplicate %s entry in the kernel integrity DB", recordedPath))
		}
		seen[recordedPath] = true
		if recordedPath == path {
			found = strings.ToLower(match[2])
		}
	}
	return found, nil
}

// ParseInterfaces returns interface names from netstat -in output
func ParseInterfaces(text string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewProbeError("netstat -in printed nothing")
	}

	var names []string
	seenHeader := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Name") {
			seenHeader = true
			continue
		}
		tokens := strings.Fields(line)
		if len(tokens) == 0 {
			continue
		}
		token := tokens[0]
		if !regexp.MustCompile(`^[a-z][a-z0-9]*\*?$`).MatchString(token) {
			return nil, NewProbeError("unrecognised netstat -in row")
		}
		names = append(names, strings.TrimSuffix(token, "*"))
	}
	if !seenHeader {
		return nil, NewProbeError("netstat -in printed no header")
	}
	return names, nil
}

// InterfaceAddresses holds IPv4 addresses for an interface
type InterfaceAddresses map[string][]netip.Addr

// ParseIPv4InterfaceAddresses returns {interface: [IPv4 addresses]} from netstat -in
func ParseIPv4InterfaceAddresses(text string) (InterfaceAddresses, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewProbeError("netstat -in printed nothing")
	}

	addresses := make(InterfaceAddresses)
	seenHeader := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Name") {
			seenHeader = true
			continue
		}
		tokens := strings.Fields(line)
		if len(tokens) < 3 {
			return nil, NewProbeError("unrecognised netstat -in row")
		}
		token := tokens[0]
		if !regexp.MustCompile(`^[a-z][a-z0-9]*\*?$`).MatchString(token) {
			return nil, NewProbeError("unrecognised netstat -in row")
		}
		name := strings.TrimSuffix(token, "*")
		if _, ok := addresses[name]; !ok {
			addresses[name] = nil
		}
		if tokens[2] == "<Link>" {
			continue
		}
		if len(tokens) < 4 {
			return nil, NewProbeError("netstat -in row has no address column")
		}
		candidate := tokens[3]
		if !IPv4HostRe.MatchString(candidate) {
			continue
		}
		addr, err := netip.ParseAddr(candidate)
		if err != nil {
			return nil, NewProbeError(fmt.Sprintf("netstat -in address is not IPv4: %s", candidate))
		}
		addresses[name] = append(addresses[name], addr)
	}
	if !seenHeader {
		return nil, NewProbeError("netstat -in printed no header")
	}
	return addresses, nil
}

// IfacePeer represents a peer from ifconfig awg0 output
type IfacePeer struct {
	Address      string
	HandshakeAge *int // nil if no handshake yet
}

// IfaceStatus represents the parsed ifconfig awg0 output
type IfaceStatus struct {
	Name    string
	Up      bool
	Running bool
	Peers   []IfacePeer
}

// ParseInterfaceStatus parses ifconfig <interface> output
func ParseInterfaceStatus(text, iface string) (*IfaceStatus, error) {
	if strings.TrimSpace(text) == "" {
		return nil, NewProbeError(fmt.Sprintf("ifconfig printed nothing for %s", iface))
	}

	lines := strings.Split(text, "\n")
	header := IfaceHeaderRe.FindStringSubmatch(strings.TrimSpace(lines[0]))
	if header == nil {
		return nil, NewProbeError("ifconfig output has no interface header")
	}
	// Find named capture groups
	headerRe := IfaceHeaderRe
	headerNames := headerRe.SubexpNames()
	nameIdx := -1
	flagsIdx := -1
	setIdx := -1
	for i, n := range headerNames {
		switch n {
		case "name":
			nameIdx = i
		case "flags":
			flagsIdx = i
		case "set":
			setIdx = i
		}
	}
	if nameIdx == -1 || flagsIdx == -1 || setIdx == -1 {
		return nil, NewProbeError("ifconfig output has no interface header")
	}
	if header[nameIdx] != iface {
		return nil, NewProbeError(fmt.Sprintf("ifconfig described %s, not %s", header[nameIdx], iface))
	}

	flagsSet := header[setIdx]
	flagSet := make(map[string]bool)
	for _, f := range strings.Split(flagsSet, ",") {
		if f != "" {
			flagSet[f] = true
		}
	}

	var peers []IfacePeer
	var current *IfacePeer

	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := PeerHeadRe.FindStringSubmatch(line); m != nil {
			// Verify key looks like a base64 public key
			if !SecretLikeRe.MatchString(m[1]) {
				return nil, NewProbeError("unrecognised peer key line in ifconfig output")
			}
			if current != nil {
				peers = append(peers, *current)
			}
			current = &IfacePeer{}
			continue
		}
		if m := PeerAipRe.FindStringSubmatch(line); m != nil {
			if current == nil {
				return nil, NewProbeError("peer address outside a peer block")
			}
			if current.Address != "" {
				return nil, NewProbeError("peer block carries two addresses")
			}
			addr := m[1]
			prefix := m[2]
			if prefix != "32" {
				return nil, NewProbeError("peer address is not a /32")
			}
			current.Address = addr
			continue
		}
		if m := PeerHandshakeRe.FindStringSubmatch(line); m != nil {
			if current == nil {
				return nil, NewProbeError("handshake line outside a peer block")
			}
			if current.HandshakeAge != nil {
				return nil, NewProbeError("peer block carries two handshake lines")
			}
			age, _ := strconv.Atoi(m[1])
			current.HandshakeAge = &age
			continue
		}
		stripped := strings.TrimSpace(line)
		if strings.HasPrefix(stripped, "awgpeer") || strings.HasPrefix(stripped, "awgaip") || strings.HasPrefix(stripped, "last handshake") {
			return nil, NewProbeError("unrecognised peer line in ifconfig output")
		}
	}
	if current != nil {
		peers = append(peers, *current)
	}
	for _, peer := range peers {
		if peer.Address == "" {
			return nil, NewProbeError("peer block without a tunnel address")
		}
	}

	return &IfaceStatus{
		Name:    iface,
		Up:      flagSet["UP"],
		Running: flagSet["RUNNING"],
		Peers:   peers,
	}, nil
}

// StateDirProblem returns why a state directory's owner/mode is unacceptable, or empty string if OK
func StateDirProblem(mode os.FileMode, uid, expectedUID int) string {
	if mode&os.ModeSymlink != 0 {
		return "is a symlink"
	}
	if !mode.IsDir() {
		return "is not a directory"
	}
	if uid != expectedUID {
		return fmt.Sprintf("is not owned by this user (owner uid %d, expected %d)", uid, expectedUID)
	}
	if mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return "carries special mode bits"
	}
	if mode&0o077 != 0 {
		return fmt.Sprintf("is not private (mode %04o)", mode&0o777)
	}
	return ""
}

// NextFreeAddress returns the first free host address of tunnel, or nil when full
// Matches Python's tunnel.hosts() which excludes network and broadcast addresses
func NextFreeAddress(tunnel netip.Prefix, claimed, excluded []string) *netip.Addr {
	claimedSet := make(map[string]bool)
	for _, c := range claimed {
		claimedSet[c] = true
	}
	excludedNets := make([]netip.Prefix, 0, len(excluded))
	for _, e := range excluded {
		if p, err := netip.ParsePrefix(e); err == nil {
			excludedNets = append(excludedNets, p)
		}
	}

	// Broadcast address is the last address in the prefix
	// For IPv4: broadcast = network | ~mask
	var broadcast netip.Addr
	if tunnel.Addr().Is4() {
		network := tunnel.Addr().As4()
		prefixLen := tunnel.Bits()
		// Calculate mask: high bits set, low bits clear
		mask := ^uint32(0)
		if prefixLen < 32 {
			mask <<= (32 - prefixLen)
		}
		// Broadcast = network | ~mask
		networkAddr := uint32(network[0])<<24 | uint32(network[1])<<16 | uint32(network[2])<<8 | uint32(network[3])
		broadcastAddr := networkAddr | (^mask)
		broadcast = netip.AddrFrom4([4]byte{
			byte(broadcastAddr >> 24),
			byte(broadcastAddr >> 16),
			byte(broadcastAddr >> 8),
			byte(broadcastAddr),
		})
	} else {
		// For IPv6, the concept is similar but we don't use it here
		broadcast = netip.Addr{}
	}

	for addr := tunnel.Addr().Next(); tunnel.Contains(addr); addr = addr.Next() {
		// Skip broadcast address (Python's hosts() excludes it)
		if addr == broadcast {
			continue
		}
		addrStr := addr.String()
		if claimedSet[addrStr] {
			continue
		}
		if addr.IsUnspecified() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() {
			continue
		}
		// Check reserved (240.0.0.0/4) - equivalent to Python's is_reserved
		if addr.Is4() {
			// 240.0.0.0/4 = 0xF0000000/4
			if addr.As4()[0] >= 240 {
				continue
			}
		}
		// Check excluded subnets
		excluded := false
		for _, net := range excludedNets {
			if net.Contains(addr) {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}
		return &addr
	}
	return nil
}

// broadcastAddr returns the broadcast address for an IPv4 prefix.
func broadcastAddr(prefix netip.Prefix) netip.Addr {
	if !prefix.Addr().Is4() {
		return netip.Addr{}
	}
	network := prefix.Addr().As4()
	prefixLen := prefix.Bits()
	mask := ^uint32(0)
	if prefixLen < 32 {
		mask <<= (32 - prefixLen)
	}
	networkAddr := uint32(network[0])<<24 | uint32(network[1])<<16 | uint32(network[2])<<8 | uint32(network[3])
	broadcastAddr := networkAddr | (^mask)
	return netip.AddrFrom4([4]byte{
		byte(broadcastAddr >> 24),
		byte(broadcastAddr >> 16),
		byte(broadcastAddr >> 8),
		byte(broadcastAddr),
	})
}

// ClientFile returns the client config file name for a device
func ClientFile(iface, name string) string {
	return fmt.Sprintf("%s.%s.conf", iface, name)
}

// LoadStateRecord reads and parses the state.json file
// Validates all fields as the Python oracle does; refuses corrupt state.
func LoadStateRecord(data []byte) (*StateRecord, error) {
	var rec StateRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("invalid state.json: %w", err)
	}
	if err := ValidateStateRecord(&rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// ValidateStateRecord validates an already-unmarshaled StateRecord.
// Returns oracle-formatted error messages for validation failures.

// PyRepr renders a string the way the oracle's %r does in Python: single
// quotes, and double quotes only when the value itself carries a single quote.
// Every message the oracle writes through %r passes through here; %q would
// print "awg0" where Python prints 'awg0', and a parity diff sees that.
func PyRepr(value string) string {
	if strings.Contains(value, "'") && !strings.Contains(value, "\"") {
		return `"` + strings.ReplaceAll(value, `\`, `\\`) + `"`
	}
	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, "'", `\'`)
	return "'" + escaped + "'"
}

// CorruptError is managed state the wizard published and now refuses: the bytes
// on disk, the record and the generator's manifest disagree.  It is a type
// rather than a message so the command can map it to the oracle's EXIT_CORRUPT
// without matching on English.
type CorruptError struct{ Message string }

func (e *CorruptError) Error() string { return e.Message }

// UnsafeError is a state directory that is not a private root-owned 0700
// directory (or cannot be inspected).  The oracle answers EXIT_UNSAFE for it.
type UnsafeError struct{ Message string }

func (e *UnsafeError) Error() string { return e.Message }

// ValidateStateRecord is a faithful port of the oracle's record checks in
// sbin/awg-setup:read_managed_state (2300-2415).  Every message is the oracle's,
// including the "; nothing was applied." suffix its corrupt() helper appends;
// the checker has no messages of its own, because a rewritten message is how a
// port stops being comparable.
func ValidateStateRecord(rec *StateRecord) error {
	corrupt := func(format string, args ...any) error {
		return &CorruptError{Message: fmt.Sprintf(format, args...) + "; nothing was applied."}
	}

	if rec.Schema != StateSchemaLegacy && rec.Schema != StateSchema {
		return corrupt("the state record has unsupported schema %v", rec.Schema)
	}
	expectedPhase := StatePhaseLegacy
	if rec.Schema == StateSchema {
		expectedPhase = StatePhaseManaged
	}
	if rec.Phase != expectedPhase {
		return corrupt("the state record says phase %s for schema %d", PyRepr(rec.Phase), rec.Schema)
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"interface", rec.Interface},
		{"endpoint", rec.Endpoint},
		{"subnet", rec.Subnet},
		{"server_address", rec.ServerAddress},
		{"mode", rec.Mode},
		{"dns_mode", rec.DNSMode},
	} {
		if field.value == "" {
			return corrupt("the state record has no usable %s", field.name)
		}
	}
	if rec.Port < 1 || rec.Port > 65535 {
		return corrupt("the state record has no usable port")
	}
	if rec.Interface != TunnelInterface {
		return corrupt("the state record names interface %s, but this wizard manages %s only",
			PyRepr(rec.Interface), TunnelInterface)
	}
	if rec.Mode != PlanMode {
		return corrupt("the state record names mode %s, but this wizard only implements %s",
			PyRepr(rec.Mode), PyRepr(PlanMode))
	}
	if rec.DNSMode != "none" && rec.DNSMode != "resolver" {
		return corrupt("the state record names dns_mode %s", PyRepr(rec.DNSMode))
	}

	tunnel, err := netip.ParsePrefix(rec.Subnet)
	if err != nil || !tunnel.Addr().Is4() {
		return corrupt("the state record carries an unusable address (%s)", rec.Subnet)
	}
	server, err := netip.ParseAddr(rec.ServerAddress)
	if err != nil || !server.Is4() {
		return corrupt("the state record carries an unusable address (%s)", rec.ServerAddress)
	}
	endpoint, err := netip.ParseAddr(rec.Endpoint)
	if err != nil || !endpoint.Is4() {
		return corrupt("the state record carries an unusable address (%s)", rec.Endpoint)
	}
	if tunnel.Bits() > 30 {
		return corrupt("the recorded tunnel %s cannot hold a server and a device", tunnel)
	}
	if !tunnel.Contains(server) || server == tunnel.Addr() || server == broadcastAddr(tunnel) {
		return corrupt("the recorded server address %s is not a host of %s", server, tunnel)
	}

	if len(rec.Files) == 0 {
		return corrupt("the state record does not list the published files")
	}
	for name, digest := range rec.Files {
		if !Sha256Re.MatchString(digest) {
			return corrupt("the state record's hash for %s is not a sha256", PyRepr(name))
		}
		if filepath.Base(name) != name || strings.HasPrefix(name, ".") {
			return corrupt("the state record lists an impossible file name %s", PyRepr(name))
		}
	}

	var devices []Device
	if rec.Schema == StateSchema {
		if len(rec.Devices) == 0 {
			return corrupt("the state record has no devices list")
		}
		devices = rec.Devices
	} else {
		if !DeviceRe.MatchString(rec.Peer) {
			return corrupt("the state record has no usable first device name")
		}
		if rec.ClientAddress == "" {
			return corrupt("the state record has no usable first device address")
		}
		devices = []Device{{
			Name:    rec.Peer,
			Address: rec.ClientAddress,
			File:    ClientFile(rec.Interface, rec.Peer),
		}}
	}

	claimed := map[netip.Addr]bool{server: true}
	seen := map[string]bool{}
	for _, device := range devices {
		if !DeviceRe.MatchString(device.Name) {
			return corrupt("the state record has an invalid device name %s", PyRepr(device.Name))
		}
		expectedFile := ClientFile(rec.Interface, device.Name)
		if device.File != expectedFile {
			return corrupt("the state record maps device %s to %s, but the generator writes %s",
				PyRepr(device.Name), PyRepr(device.File), PyRepr(expectedFile))
		}
		address, err := netip.ParseAddr(device.Address)
		if err != nil || !address.Is4() {
			return corrupt("the state record has an invalid address for device %s", PyRepr(device.Name))
		}
		if !tunnel.Contains(address) || address == tunnel.Addr() || address == broadcastAddr(tunnel) {
			return corrupt("device %s has address %s, which is not a host of %s", PyRepr(device.Name), address, tunnel)
		}
		if claimed[address] {
			return corrupt("device %s has address %s, which another device or the server already claims",
				PyRepr(device.Name), address)
		}
		claimed[address] = true
		if seen[device.Name] {
			return corrupt("the state record lists a device name twice")
		}
		seen[device.Name] = true
	}
	// The upgrade path never compared the synthesised list with the legacy
	// fields, so a schema-1 record could name a peer its own devices list
	// contradicted.
	if rec.Peer != devices[0].Name || rec.ClientAddress != devices[0].Address {
		return corrupt("the state record's first device does not match its devices list")
	}
	return nil
}

// CrossCheckManifest is the oracle's second half of read_managed_state: the
// generator manifest must agree with the state record field by field, and a
// disagreement is corrupt state, never something to plan against.
func CrossCheckManifest(rec *StateRecord, devices []Device, manifest map[string]any) error {
	corrupt := func(format string, args ...any) error {
		return &CorruptError{Message: fmt.Sprintf(format, args...) + "; nothing was applied."}
	}
	tunnel, err := netip.ParsePrefix(rec.Subnet)
	if err != nil {
		return corrupt("the state record carries an unusable address (%s)", rec.Subnet)
	}
	server, _ := netip.ParseAddr(rec.ServerAddress)
	expected := map[string]any{
		"tool":        GeneratorTool,
		"interface":   rec.Interface,
		"listen_port": float64(rec.Port),
		"endpoint":    fmt.Sprintf("%s:%d", rec.Endpoint, rec.Port),
		"subnets":     []any{tunnel.String()},
		"allowed_ips": []any{tunnel.String()},
		"dns_mode":    rec.DNSMode,
	}
	keys := make([]string, 0, len(expected))
	for key := range expected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !manifestEqual(manifest[key], expected[key]) {
			return corrupt("the generator manifest disagrees with the state record (%s is %v, the record says %v)",
				key, manifest[key], expected[key])
		}
	}
	if serverGroup, ok := manifest["server"].(map[string]any); !ok ||
		!manifestEqual(serverGroup["address"], fmt.Sprintf("%s/%d", server, tunnel.Bits())) {
		return corrupt("the generator manifest records a different server address")
	}
	peers, ok := manifest["peers"].([]any)
	if !ok || len(peers) != len(devices) {
		var count any = peers
		if ok {
			count = len(peers)
		}
		return corrupt("the generator manifest lists %v peers for %d recorded devices", count, len(devices))
	}
	for index, rawPeer := range peers {
		peer, ok := rawPeer.(map[string]any)
		if !ok {
			return corrupt("the generator manifest has a malformed peer entry")
		}
		device := devices[index]
		if !manifestEqual(peer["name"], device.Name) || !manifestEqual(peer["file"], device.File) {
			return corrupt("the generator manifest disagrees with the state record for device %s", PyRepr(device.Name))
		}
		if !manifestEqual(peer["address"], fmt.Sprintf("%s/%d", device.Address, tunnel.Bits())) {
			return corrupt("the generator manifest gives device %s a different address", PyRepr(device.Name))
		}
		if !manifestEqual(peer["allowed_ip"], fmt.Sprintf("%s/32", device.Address)) {
			return corrupt("the generator manifest gives device %s different allowed ips", PyRepr(device.Name))
		}
		publicKey, _ := peer["public_key"].(string)
		if !SecretLikeRe.MatchString(publicKey) {
			return corrupt("the generator manifest has no usable public key for device %s", PyRepr(device.Name))
		}
	}
	excluded, _ := manifest["excluded"].([]any)
	for _, entry := range excluded {
		text, ok := entry.(string)
		if !ok {
			return corrupt("the generator manifest carries an unusable exclusion %v", entry)
		}
		if _, err := netip.ParsePrefix(text); err != nil {
			return corrupt("the generator manifest carries an unusable exclusion %s", PyRepr(text))
		}
	}
	return nil
}

// manifestEqual compares a decoded JSON value with an expected Go value.
func manifestEqual(got, want any) bool {
	switch expected := want.(type) {
	case []any:
		list, ok := got.([]any)
		if !ok || len(list) != len(expected) {
			return false
		}
		for index := range list {
			if !manifestEqual(list[index], expected[index]) {
				return false
			}
		}
		return true
	case map[string]any:
		actual, ok := got.(map[string]any)
		if !ok || len(actual) != len(expected) {
			return false
		}
		for key, value := range expected {
			if !manifestEqual(actual[key], value) {
				return false
			}
		}
		return true
	default:
		// DeepEqual, not ==: a decoded JSON value can be a map or a slice, and
		// comparing those with == panics.
		return reflect.DeepEqual(got, want)
	}
}

// SaveStateRecord marshals the state record to JSON
// Matches Python: json.dumps(record, indent=2, sort_keys=True) + "\n"
func SaveStateRecord(rec *StateRecord) ([]byte, error) {
	// Use a map to get alphabetical key order (sort_keys=True)
	m := make(map[string]interface{})
	m["schema"] = rec.Schema
	m["phase"] = rec.Phase
	m["interface"] = rec.Interface
	if rec.Peer != "" {
		m["peer"] = rec.Peer
	}
	m["egress_device"] = rec.EgressDevice
	m["endpoint"] = rec.Endpoint
	m["port"] = rec.Port
	m["subnet"] = rec.Subnet
	m["server_address"] = rec.ServerAddress
	m["client_address"] = rec.ClientAddress
	m["mode"] = rec.Mode
	m["dns_mode"] = rec.DNSMode
	m["tunnel_started"] = rec.TunnelStarted
	m["generator"] = rec.Generator
	m["generator_version"] = rec.GeneratorVersion
	if len(rec.Devices) > 0 {
		devices := make([]map[string]string, len(rec.Devices))
		for i, dev := range rec.Devices {
			devices[i] = map[string]string{
				"name":    dev.Name,
				"address": dev.Address,
				"file":    dev.File,
			}
		}
		m["devices"] = devices
	}
	m["files"] = rec.Files

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	// Add trailing newline like Python's json.dumps + "\n"
	data = append(data, '\n')
	return data, nil
}

// StockBaselineRestored checks if the manifest records the authenticated stock baseline again
func StockBaselineRestored(manifest *Manifest, stock *PreinstallInventory) bool {
	if stock == nil {
		return false
	}
	return manifest.InstalledBsdSHA256 == stock.StockBsdSHA256 &&
		manifest.InstalledIfconfigSHA256 == stock.StockIfconfigSHA256 &&
		manifest.InstalledIfAwgHSHA256 == "" &&
		manifest.InstalledAwgctlSHA256 == ""
}

// OnDiskKernelIdentity classifies the kernel image by its embedded version record
func OnDiskKernelIdentity(records [][2]string) string {
	if len(records) == 0 {
		return "unknown"
	}
	versions := make(map[string]bool)
	for _, r := range records {
		versions[r[1]] = true
	}
	if len(versions) != 1 {
		return "unknown"
	}
	var version string
	for v := range versions {
		version = v
		break
	}
	match := KernelVersionRecordRe.FindStringSubmatch(version)
	if match == nil {
		return "unknown"
	}
	config := match[1]
	if config == KernelConfigAWG {
		return "awg"
	}
	for _, stock := range strings.Split(KernelConfigsStock, ",") {
		if config == stock {
			return "stock"
		}
	}
	return "unknown"
}

// KernelPublishedInGeneration checks if the installer recorded replacing /bsd in this generation
func KernelPublishedInGeneration(manifest *Manifest) bool {
	gen := manifest.Generation
	backupGen := manifest.BackupGeneration
	if _, err := strconv.Atoi(gen); err != nil {
		return false
	}
	if _, err := strconv.Atoi(backupGen); err != nil {
		return false
	}
	if gen != backupGen {
		return false
	}
	backup := manifest.BackupBsdSHA256
	if !Sha256Re.MatchString(backup) {
		return false
	}
	return manifest.InstalledBsdSHA256 != backup
}

// StagedAWGKernel returns true only on positive evidence that an AWG kernel is staged
func StagedAWGKernel(probes ProbeAdapter, manifest *Manifest, stock *PreinstallInventory, onDisk string) (bool, error) {
	if onDisk != "awg" {
		return false, nil
	}
	header := manifest.InstalledIfAwgHSHA256
	if header == "" || !Sha256Re.MatchString(header) {
		return false, nil
	}
	headerSHA, err := probes.SHA256File(IfAwgHeader)
	if err != nil {
		return false, err
	}
	if headerSHA != header {
		return false, nil
	}
	if stock != nil && manifest.InstalledBsdSHA256 == stock.StockBsdSHA256 {
		return false, nil
	}
	return KernelPublishedInGeneration(manifest), nil
}

// VerifyInstalledPair cross-checks manifest digests against live pair
// Returns PairStaged, PairAwgRelink, or PairStockRelink
func VerifyInstalledPair(probes ProbeAdapter, manifest *Manifest, kernel string) (string, error) {
	ifconfigSHA, err := probes.SHA256File(IfconfigBin)
	if err != nil {
		return "", NewStateMismatch(fmt.Sprintf("cannot hash %s", IfconfigBin))
	}
	if ifconfigSHA != manifest.InstalledIfconfigSHA256 {
		return "", NewStateMismatch("running ifconfig does not match the installer manifest")
	}

	bsdSHA, err := probes.SHA256File(BsdFile)
	if err != nil {
		return "", NewStateMismatch(fmt.Sprintf("cannot hash %s", BsdFile))
	}
	staged := manifest.InstalledBsdSHA256

	// A present integrity DB is authoritative for /bsd and must agree with it;
	// the manifest's staged digest is the fallback only when the DB is absent
	// (install.sh:327-355).  A DB that exists but cannot be read is host state
	// the classifier has no right to skip: the oracle's read_text raises
	// ProbeUnreadable, and swallowing it here turned exit 5 into a plan.
	dbText, err := probes.ReadFile(KernelDB)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", NewProbeUnreadable(fmt.Sprintf("%s: %v", KernelDB, err))
	}
	if err == nil {
		if strings.TrimSpace(dbText) == "" {
			return "", NewStateMismatch(fmt.Sprintf("%s records no %s entry", KernelDB, BsdFile))
		}
		recorded, err := KernelDBSHA(dbText, BsdFile)
		if err != nil {
			return "", err
		}
		if recorded == "" {
			return "", NewStateMismatch(fmt.Sprintf("%s records no %s entry", KernelDB, BsdFile))
		}
		if recorded != bsdSHA {
			return "", NewStateMismatch(fmt.Sprintf("live kernel does not match %s", KernelDB))
		}
		if bsdSHA == staged {
			return PairStaged, nil
		}
		// DB describes a kernel that is not the staged artifact
		if kernel == "stock" {
			return PairStockRelink, nil
		}
		if kernel != "awg" {
			return "", NewStateMismatch(fmt.Sprintf("the live kernel matches %s but not the staged AWG pair", KernelDB))
		}
		if manifest.RelinkState != "present" && manifest.RelinkState != "pending" {
			return "", NewStateMismatch("kernel matches the integrity DB without a recorded relink")
		}
		return PairAwgRelink, nil
	}

	if bsdSHA != staged {
		return "", NewStateMismatch("kernel matches neither the manifest nor an integrity DB")
	}
	return PairStaged, nil
}

// classifyError maps a host-read failure to the oracle's classification refusal:
// an unreadable source is "cannot read host state … run as root", a manifest
// problem is "inconsistent installer state", a probe that ran and failed is
// "inconsistent state: probe failed".
func classifyError(refuse func(string) *InstallerClassification, err error) *InstallerClassification {
	var probeUnreadable *ProbeUnreadableError
	var manifestErr *ManifestError
	var stateMismatch *StateMismatchError
	var probeErr *ProbeError
	switch {
	case errors.As(err, &probeUnreadable):
		return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read host state (%s); run as root", probeUnreadable))
	case errors.As(err, &manifestErr):
		return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: %s", manifestErr))
	case errors.As(err, &stateMismatch):
		return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: %s", stateMismatch))
	case errors.As(err, &probeErr):
		return refuse(fmt.Sprintf("awg-setup: inconsistent state: probe failed (%s)", probeErr))
	}
	return refuse(fmt.Sprintf("awg-setup: inconsistent state: %v", err))
}

// ClassifyInstaller reads host state and returns the installer classification
func ClassifyInstaller(probes ProbeAdapter) (*InstallerClassification, error) {
	refuse := func(message string) *InstallerClassification {
		return &InstallerClassification{InstallerRefuse, ExitInconsistent, []string{message}}
	}

	kernel, err := KernelState(probes)
	if err != nil {
		return classifyError(refuse, err), nil
	}
	manifest, err := ReadInstallerManifest(probes)
	if err != nil {
		return classifyError(refuse, err), nil
	}

	if manifest == nil {
		if kernel == "awg" {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: the AWG kernel is running but no installer manifest exists at %s", ManifestPath)), nil
		}
		if kernel == "mixed" {
			return refuse("awg-setup: inconsistent state: the running kernel identity is ambiguous (one AWG marker present, the other absent)"), nil
		}
		return &InstallerClassification{
			InstallerStock, ExitNotInstalled,
			[]string{fmt.Sprintf("awg-setup: AmneziaWG is not installed on this host (no installer manifest at %s); nothing to plan.", ManifestPath)},
		}, nil
	}

	pair, err := VerifyInstalledPair(probes, manifest, kernel)
	if err != nil {
		var stateMismatch *StateMismatchError
		var probeUnreadable *ProbeUnreadableError
		var manifestErr *ManifestError
		var probeErr *ProbeError
		if errors.As(err, &stateMismatch) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: %s; refusing to plan on unverified state", stateMismatch)), nil
		}
		if errors.As(err, &probeUnreadable) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read host state (%s); run as root", probeUnreadable)), nil
		}
		if errors.As(err, &manifestErr) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: %s", manifestErr)), nil
		}
		if errors.As(err, &probeErr) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: probe failed (%s)", probeErr)), nil
		}
		return refuse(fmt.Sprintf("awg-setup: inconsistent state: %v", err)), nil
	}

	runningRelease, err := runProbe(probes, ProbeUnameR)
	if err != nil {
		return refuse(fmt.Sprintf("awg-setup: inconsistent state: probe failed (%s)", err)), nil
	}
	runningRelease = strings.TrimSpace(runningRelease)
	if manifest.UnameR != runningRelease {
		return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: the manifest was written for OpenBSD %s but this host runs %s", manifest.UnameR, runningRelease)), nil
	}

	if kernel == "mixed" {
		return refuse("awg-setup: inconsistent state: the running kernel identity is ambiguous (one AWG marker present, the other absent)"), nil
	}

	stock, err := ReadStockBaseline(probes)
	if err != nil {
		var probeUnreadable *ProbeUnreadableError
		var manifestErr *ManifestError
		var probeErr *ProbeError
		if errors.As(err, &probeUnreadable) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: the pre-install record is not usable (%s); refusing to plan on unverified state", probeUnreadable)), nil
		}
		if errors.As(err, &manifestErr) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: %s", manifestErr)), nil
		}
		if errors.As(err, &probeErr) {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: probe failed (%s)", probeErr)), nil
		}
		return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: the pre-install record is not usable (%v); refusing to plan on unverified state", err)), nil
	}

	onDisk, err := onDiskKernelIdentity(probes)
	if err != nil {
		return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read the on-disk kernel image (%s); run as root", err)), nil
	}
	if onDisk == "unknown" {
		configs := []string{KernelConfigAWG}
		configs = append(configs, strings.Split(KernelConfigsStock, ",")...)
		var expected []string
		for _, c := range configs {
			expected = append(expected, c+"#<build>")
		}
		return refuse(fmt.Sprintf("awg-setup: inconsistent installer state: the identity of the on-disk kernel cannot be established from its embedded version record (expected %s); refusing to plan for an unverified next boot.  Nothing was applied.", strings.Join(expected, " or "))), nil
	}

	if pair == PairStockRelink {
		if !StockBaselineRestored(manifest, stock) {
			return refuse("awg-setup: inconsistent installer state: the live kernel matches /var/db/kernel.SHA256 but not the staged artifact, and the manifest does not record the authenticated stock baseline; refusing to plan on unverified state.  Nothing was applied."), nil
		}
		if onDisk != "stock" {
			return refuse("awg-setup: inconsistent installer state: the live kernel matches /var/db/kernel.SHA256 but its image is not the stock OpenBSD kernel the manifest restored; refusing to plan on contradictory evidence.  Nothing was applied."), nil
		}
		// The oracle's sha256_file returns None for a file that is not there,
		// and only an unreadable file raises ProbeUnreadable.  /usr/include/
		// net/if_awg.h not existing is the healthy shape of a restored stock
		// host, not a reason to refuse it.
		header, err := probes.SHA256File(IfAwgHeader)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read host state (%s); run as root", err)), nil
			}
			header = ""
		}
		live, err := probes.SHA256File(BsdFile)
		if err != nil {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read host state (%s); run as root", err)), nil
		}
		dbText, err := probes.ReadFile(KernelDB)
		if err != nil {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read host state (%s); run as root", err)), nil
		}
		if header != "" {
			return refuse("awg-setup: inconsistent installer state: the manifest records the stock baseline and the stock image is on disk, but /usr/include/net/if_awg.h is still installed; refusing to plan on contradictory evidence.  Nothing was applied."), nil
		}
		recorded := ""
		if dbText != "" {
			recorded, _ = KernelDBSHA(dbText, BsdFile)
		}
		if !(live == recorded && live != manifest.InstalledBsdSHA256) {
			return refuse("awg-setup: inconsistent installer state: the live kernel matches /var/db/kernel.SHA256 but not the staged artifact, and the manifest does not record the authenticated stock baseline; refusing to plan on unverified state.  Nothing was applied."), nil
		}
		return &InstallerClassification{
			InstallerStock, ExitNotInstalled,
			[]string{
				"awg-setup: the manifest records the authenticated stock baseline and the live kernel matches /var/db/kernel.SHA256: KARL relinked the restored stock kernel at boot.  The stock kernel/ifconfig pair is in place and AmneziaWG is not installed, so there is nothing to plan.",
			},
		}, nil
	}

	if StockBaselineRestored(manifest, stock) {
		if onDisk != "stock" {
			return refuse("awg-setup: inconsistent installer state: the manifest records the authenticated stock baseline but the on-disk kernel is not the stock OpenBSD kernel; refusing to plan on contradictory evidence.  Nothing was applied."), nil
		}
		lines := []string{"awg-setup: the installer manifest records the authenticated stock baseline and the stock kernel/ifconfig pair is in place; AmneziaWG is not installed, so there is nothing to plan."}
		if kernel == "awg" {
			lines = append(lines, "awg-setup: the running kernel is still the pre-rollback kernel; the restored stock kernel takes effect on the next boot.")
		}
		return &InstallerClassification{InstallerStock, ExitNotInstalled, lines}, nil
	}

	if onDisk == "stock" {
		return refuse("awg-setup: inconsistent installer state: the on-disk kernel is the stock OpenBSD kernel while AmneziaWG userspace is still installed (a partial split-install generation: not the authenticated stock baseline and not a staged AWG pair); the next boot has no AmneziaWG kernel, so there is nothing to plan.  Nothing was applied."), nil
	}

	if kernel == "stock" {
		positive, err := StagedAWGKernel(probes, manifest, stock, onDisk)
		if err != nil {
			return refuse(fmt.Sprintf("awg-setup: inconsistent state: cannot read host state (%s); run as root", err)), nil
		}
		if !positive {
			return refuse("awg-setup: inconsistent installer state: the manifest does not record an AWG kernel staged for the next boot (matching hashes alone are not an installed AWG pair); refusing to plan on unverified state."), nil
		}
		return &InstallerClassification{
			InstallerStaged, ExitRebootRequired,
			[]string{"awg-setup: AmneziaWG is installed, but the running kernel is not the AWG kernel; reboot required before planning.  Nothing was applied."},
		}, nil
	}

	return &InstallerClassification{InstallerInstalled, ExitOK, nil}, nil
}

// KernelState classifies the running kernel: "awg", "stock", or "mixed".
// A probe that cannot run is an error, not a silent "stock": the oracle's
// kernel_state raises ProbeError and the classifier answers exit 5
// ("inconsistent state: probe failed (…)"), so a host whose `ifconfig -C`
// fails is never classified from half the evidence.
func KernelState(probes ProbeAdapter) (string, error) {
	clonersOut, err := runProbe(probes, ProbeCloners)
	if err != nil {
		return "", err
	}
	cloners := strings.Fields(clonersOut)
	versionOut, err := runProbe(probes, ProbeUnameV)
	if err != nil {
		return "", err
	}
	version := strings.TrimSpace(versionOut)

	clonerAWG := false
	for _, c := range cloners {
		if c == "awg" {
			clonerAWG = true
			break
		}
	}
	// RE2 has no lookbehind; match AWG.MP as a whole token manually
	versionAWG := false
	for _, match := range KernelVersionTokenRe.FindAllStringIndex(version, -1) {
		start, end := match[0], match[1]
		beforeOk := start == 0 || !isAlnum(version[start-1])
		afterOk := end == len(version) || !isAlnum(version[end])
		if beforeOk && afterOk {
			versionAWG = true
			break
		}
	}

	if clonerAWG && versionAWG {
		return "awg", nil
	}
	if !clonerAWG && !versionAWG {
		return "stock", nil
	}
	return "mixed", nil
}

// KernelVersionTokenRe matches AWG.MP as a token (RE2-compatible, no lookbehind)
var KernelVersionTokenRe = regexp.MustCompile(`AWG\.MP`)

func isAlnum(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

// ReadInstallerManifest reads and parses the installer manifest
// Trust checks match the Python oracle exactly (sbin/awg-setup:1321-1340)
func ReadInstallerManifest(probes ProbeAdapter) (*Manifest, error) {
	info, err := probes.Stat(InstallDB)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, NewProbeUnreadable(fmt.Sprintf("cannot read %s: %v", InstallDB, err))
	}
	if !info.Mode().IsDir() {
		return nil, NewStateMismatch(fmt.Sprintf("%s is not a directory", InstallDB))
	}
	// Installer makes INSTALL_DB a root-owned 0700 directory
	if info.Sys() != nil {
		if stat, ok := info.Sys().(*syscall.Stat_t); ok {
			if stat.Uid != 0 {
				return nil, NewStateMismatch(fmt.Sprintf("%s is not owned by root", InstallDB))
			}
		}
	}
	if info.Mode()&0o077 != 0 {
		return nil, NewStateMismatch(fmt.Sprintf("%s is not a private directory", InstallDB))
	}
	manifestInfo, err := probes.Stat(ManifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, NewProbeUnreadable(fmt.Sprintf("cannot read %s: %v", ManifestPath, err))
	}
	if !manifestInfo.Mode().IsRegular() {
		return nil, NewStateMismatch(fmt.Sprintf("%s is not a regular file", ManifestPath))
	}
	// Manifest must be root-owned, not group/other writable, no special bits
	if manifestInfo.Sys() != nil {
		if stat, ok := manifestInfo.Sys().(*syscall.Stat_t); ok {
			if stat.Uid != 0 {
				return nil, NewStateMismatch(fmt.Sprintf("%s is not owned by root", ManifestPath))
			}
		}
	}
	if manifestInfo.Mode()&0o022 != 0 {
		return nil, NewStateMismatch(fmt.Sprintf("%s is writable by group/others", ManifestPath))
	}
	if manifestInfo.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return nil, NewStateMismatch(fmt.Sprintf("%s carries special mode bits", ManifestPath))
	}
	text, err := probes.ReadFile(ManifestPath)
	if err != nil {
		return nil, err
	}
	return ParseManifest(text)
}

// ReadStockBaseline reads the installer's pre-install inventory
// Refuses empty inventory (oracle raises ManifestError "missing stock_bsd_sha256")
func ReadStockBaseline(probes ProbeAdapter) (*PreinstallInventory, error) {
	text, err := probes.ReadFile(PreinstallInventoryPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if text == "" {
		return nil, NewManifestError("pre-install inventory is missing stock_bsd_sha256")
	}
	return ParsePreinstallInventory(text)
}

// onDiskKernelIdentity reads the kernel image's version record and classifies it
func onDiskKernelIdentity(probes ProbeAdapter) (string, error) {
	records, err := probes.KernelVersionRecord(BsdFile)
	if err != nil {
		return "unknown", err
	}
	return OnDiskKernelIdentity(records), nil
}

// runProbe runs a single probe command and returns stdout
func runProbe(probes ProbeAdapter, argv []string) (string, error) {
	ctx := context.Background()
	stdout, _, _, err := probes.Run(ctx, argv)
	return stdout, err
}

// ExistingAWGState returns descriptions of pre-existing unmanaged AWG state
func ExistingAWGState(probes ProbeAdapter, interfaces []string) []string {
	var found []string

	// Runtime AWG interfaces
	var runtime []string
	for _, name := range interfaces {
		if AwgIfRe.MatchString(name) {
			runtime = append(runtime, name)
		}
	}
	if len(runtime) > 0 {
		found = append(found, fmt.Sprintf("runtime interface(s) %s", strings.Join(runtime, ", ")))
	}

	// Hostname files
	hostnameEntries, err := probes.ReadDir(HostnameDir)
	if err == nil {
		var hostnames []string
		for _, entry := range hostnameEntries {
			if HostnameAwgRe.MatchString(entry.Name()) {
				hostnames = append(hostnames, entry.Name())
			}
		}
		if len(hostnames) > 0 {
			found = append(found, fmt.Sprintf("hostname file(s) %s", strings.Join(hostnames, ", ")))
		}
	}

	// Config files
	configEntries, err := probes.ReadDir(AwgConfDir)
	if err == nil {
		var configs []string
		for _, entry := range configEntries {
			if strings.HasSuffix(entry.Name(), ".conf") {
				configs = append(configs, entry.Name())
			}
		}
		if len(configs) > 0 {
			found = append(found, fmt.Sprintf("configuration file(s) in %s", AwgConfDir))
		}
	}

	return found
}

// StaleStateLine returns the line printed when managed state outlives the install
func StaleStateLine(root string) string {
	return fmt.Sprintf("awg-setup: managed state from an earlier install is still present under %s (the %s tree), but AmneziaWG is no longer installed on this host; no device can be added for a tunnel this host cannot serve.  Nothing was written or offered, and the state was left untouched.", root, StateDirName)
}

// isDigitsOnly returns true if s contains only ASCII digits (like Python's str.isdigit)
func isDigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
