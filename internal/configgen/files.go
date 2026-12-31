// SPDX-License-Identifier: ISC

package configgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strings"
)

// WritePrivate writes data to a file with exclusive create and mode 0600.
// If replace is true, writes to a temp file and atomically renames.
func WritePrivate(path, text string, mode os.FileMode, replace bool) error {
	// O_NOFOLLOW is not available on all platforms (e.g., Windows)
	// On Unix it's typically 0x100000, but we'll skip it for portability
	// The security check is done via Lstat before opening

	if replace {
		if info, err := fileSys.Lstat(path); err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return refuse("%s is a symlink — refusing to write through it", path)
			}
		}
		tmp := path + ".new"
		if err := fileSys.CreateExclusive(tmp, []byte(text), mode); err != nil {
			return err
		}
		if err := fileSys.Rename(tmp, path); err != nil {
			fileSys.Remove(tmp)
			return err
		}
		return nil
	}

	if err := fileSys.CreateExclusive(path, []byte(text), mode); err != nil {
		if os.IsExist(err) {
			return refuse("%s already exists — refusing to overwrite", path)
		}
		return err
	}
	return nil
}

func sha256Text(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

func makeOutputDir(path string) error {
	// An existing directory keeps its mode: chmod'ing --output /etc to 0700
	// was a root footgun. Files written
	// into it are still created 0600.
	if info, err := fileSys.Stat(path); err == nil {
		if !info.IsDir() {
			return refuse("%s is not a directory", path)
		}
		return nil
	}
	if err := fileSys.MkdirAll(path, 0o700); err != nil {
		return refuse("cannot create %s: %v", path, err)
	}
	info, err := fileSys.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return refuse("%s is not a directory", path)
	}
	return fileSys.Chmod(path, 0o700)
}

// FileRecord represents a generated file entry in the manifest.
type FileRecord struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
}

// Manifest represents the generation manifest.
type Manifest struct {
	Tool        string   `json:"tool"`
	ToolVersion string   `json:"tool_version"`
	Profile     string   `json:"profile"`
	Protocol    string   `json:"protocol"`
	Seeded      bool     `json:"seeded"`
	Interface   string   `json:"interface"`
	ListenPort  int      `json:"listen_port"`
	Endpoint    string   `json:"endpoint"`
	Subnets     []string `json:"subnets"`
	DualStack   bool     `json:"dual_stack"`
	// NAT6 is the operator's global IPv6 address for NAT66. Omitted entirely
	// when --nat6 was not given, so such a manifest stays byte-identical to the
	// pre-NAT66 output, and `peer` reads it back to keep the rule in place.
	NAT6       string   `json:"nat6,omitempty"`
	Excluded   []string `json:"excluded"`
	DNS        []string `json:"dns"`
	DNSMode    string   `json:"dns_mode"`
	DNSSource  string   `json:"dns_source"`
	AllowedIPs []string `json:"allowed_ips"`
	MTU        MTUInfo  `json:"mtu"`
	PathMTU    int      `json:"path_mtu"`
	// Keepalive records an explicit --keepalive spelling ("" when the profile
	// default applied) so `peer` keeps the chosen value or range.
	Keepalive string `json:"keepalive,omitempty"`
	// BlockDOT records the strict { 53, 853 } choice; omitted on the default
	// (port 853 open through the tunnel for Android Private DNS) so existing
	// manifests stay byte-identical.
	BlockDOT      bool              `json:"block_dot,omitempty"`
	Server        ManifestServer    `json:"server"`
	Peers         []ManifestPeer    `json:"peers"`
	Fields        map[string]string `json:"fields"`
	FieldCoverage FieldCoverage     `json:"field_coverage"`
	Commands      map[string]any    `json:"commands"`
	PF            map[string]any    `json:"pf"`
	Files         []FileRecord      `json:"files"`
	Notes         []string          `json:"notes"`
}

type ManifestServer struct {
	PublicKey    string `json:"public_key"`
	Address      string `json:"address"`
	PresharedKey bool   `json:"preshared_key"`
}

type ManifestPeer struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	Address   string `json:"address"`
	// Address6 and AllowedIP6 are the IPv6 half of a dual-stack peer. They are
	// omitted entirely for a single-stack peer, so that manifest stays
	// byte-identical to the pre-v6 output.
	Address6     string `json:"address6,omitempty"`
	AllowedIP    string `json:"allowed_ip"`
	AllowedIP6   string `json:"allowed_ip6,omitempty"`
	PresharedKey bool   `json:"preshared_key"`
	File         string `json:"file"`
}

type FieldCoverage struct {
	ProfileFields   []string `json:"profile_fields"`
	Emitted         []string `json:"emitted"`
	RequiredPresent []string `json:"required_present"`
	MissingRequired []string `json:"missing_required"`
}

// encodeJSONSorted writes v with object keys sorted recursively, matching
// Python's json.dumps(..., indent=2, sort_keys=True) + "\n". encoding/json
// sorts map keys but emits struct fields in declaration order, so the value is
// round-tripped through a decoded document (numbers kept as json.Number) and
// re-encoded as maps. This is what closes the Go/Python manifest key-order
// divergence without changing any manifest value. HTML escaping is off, as in
// the oracle.
func encodeJSONSorted(v any) ([]byte, error) {
	var raw bytes.Buffer
	first := json.NewEncoder(&raw)
	first.SetEscapeHTML(false)
	if err := first.Encode(v); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(&raw)
	dec.UseNumber()
	var generic any
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(generic); err != nil {
		return nil, err
	}
	return escapeNonASCII(out.Bytes()), nil
}

// escapeNonASCII reproduces Python's json.dumps(ensure_ascii=True): every
// non-ASCII code point is written as \uXXXX (surrogate pair above the BMP),
// lower-case hex. Go emits UTF-8, which differed from the oracle's manifest
// bytes even when the JSON values matched.
func escapeNonASCII(data []byte) []byte {
	ascii := true
	for _, b := range data {
		if b >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return data
	}
	var out bytes.Buffer
	for _, r := range string(data) {
		if r < 0x80 {
			out.WriteRune(r)
			continue
		}
		if r <= 0xFFFF {
			fmt.Fprintf(&out, "\\u%04x", r)
			continue
		}
		r -= 0x10000
		fmt.Fprintf(&out, "\\u%04x\\u%04x", 0xD800+(r>>10), 0xDC00+(r&0x3FF))
	}
	return out.Bytes()
}

// Generate writes all artifacts and returns the manifest and file contents.
func Generate(p *Params, keys map[string]any, outdir string, newPeers map[string]bool, replace bool) (Manifest, map[string]string, error) {
	// Validate every name before creating the output directory or writing a
	// single byte, so a bad name cannot leave a partially generated directory.
	if err := validateTunnelName(p.Name); err != nil {
		return Manifest{}, nil, err
	}
	if err := validateInterfaceName(p.Iface); err != nil {
		return Manifest{}, nil, err
	}
	if !hasIPv4Subnet(p.Subnets) {
		return Manifest{}, nil, refuse("--subnet: an IPv6-only tunnel subnet is not supported; pass an IPv4 --subnet (with --dual-stack and a second IPv6 --subnet for IPv6)")
	}
	peers := keys["peers"].([]map[string]any)
	for _, peer := range peers {
		if err := validatePeerName(peer["name"].(string)); err != nil {
			return Manifest{}, nil, err
		}
	}

	if err := makeOutputDir(outdir); err != nil {
		return Manifest{}, nil, err
	}

	files := make(map[string]string)
	var written []FileRecord

	emit := func(name, text string, mode os.FileMode) error {
		path, err := safeOutputPath(outdir, name)
		if err != nil {
			return err
		}
		if err := WritePrivate(path, text, mode, replace); err != nil {
			return err
		}
		files[name] = text
		written = append(written, FileRecord{
			Name:   name,
			Path:   path,
			Mode:   fmt.Sprintf("0o%o", mode),
			SHA256: sha256Text(text),
		})
		return nil
	}

	serverName := fmt.Sprintf("%s.server.conf", p.Name)
	serverText := ServerConf(p, keys)
	if err := emit(serverName, serverText, 0o600); err != nil {
		return Manifest{}, nil, err
	}
	keys["server_conf_path"] = fmt.Sprintf("/etc/amnezia/amneziawg/%s.conf", p.Iface)

	for _, peer := range peers {
		peerName := peer["name"].(string)
		if newPeers != nil && !newPeers[peerName] {
			continue
		}
		clientText := ClientConf(p, keys, mapStringString(peer))
		clientName := clientFileName(p, peerName)
		if err := emit(clientName, clientText, 0o600); err != nil {
			return Manifest{}, nil, err
		}
	}

	commands := ServerCommands(p, keys)
	pf := PFSnippet(p, keys)

	scriptName := fmt.Sprintf("%s.server-commands.sh", p.Name)
	if err := emit(scriptName, commands["script"].(string), 0o700); err != nil {
		return Manifest{}, nil, err
	}

	pfName := fmt.Sprintf("%s.pf.conf", p.Name)
	pfLines := pf["lines"].([]string)
	pfText := ""
	for i, line := range pfLines {
		pfText += line
		if i < len(pfLines)-1 || true {
			pfText += "\n"
		}
	}
	if err := emit(pfName, pfText, 0o600); err != nil {
		return Manifest{}, nil, err
	}

	serverPublic := keys["server_public"].(string)
	serverAddress := keys["server_address"].(string)
	firstPSK := false
	if len(peers) > 0 {
		if psk, ok := peers[0]["psk"].(string); ok && psk != "" {
			firstPSK = true
		}
	}

	manifest := Manifest{
		Tool:        "awg-config-gen",
		ToolVersion: TOOL_VERSION,
		Profile:     p.Profile,
		Protocol:    p.version(),
		Seeded:      p.Seeded,
		Interface:   p.Iface,
		ListenPort:  p.Port,
		Endpoint:    p.Endpoint,
		Subnets:     subnetStrings(p.Subnets),
		DualStack:   p.DualStack,
		NAT6:        p.NAT6,
		Excluded:    nonNilStringSlice(p.Excludes),
		DNS:         nonNilStringSlice(p.DNS),
		DNSMode:     dnsMode(p),
		DNSSource:   dnsSource(p),
		AllowedIPs:  p.AllowedIPs,
		MTU:         p.MTU,
		PathMTU:     p.PathMTU,
		Keepalive:   p.KeepaliveRaw,
		BlockDOT:    p.BlockDOT,
		Server: ManifestServer{
			PublicKey:    serverPublic,
			Address:      serverAddress,
			PresharedKey: firstPSK,
		},
		Peers:         make([]ManifestPeer, len(peers)),
		Fields:        manifestFields(p),
		FieldCoverage: manifestFieldCoverage(p),
		Commands:      commands,
		PF:            pf,
		Files:         written,
		Notes: []string{
			"No Version key in any config file, either side: the official client has no such key (docs/AWG-CONFIG-GEN.md), and a config carrying it was refused on a phone. The awgctl set command names the version explicitly; that is server-side CLI state, not the client import path.",
			"Private keys, PSKs and the header-protection key are in the 0600 files only.",
		},
	}

	for i, peer := range peers {
		peerMap := mapStringString(peer)
		manifest.Peers[i] = ManifestPeer{
			Name:         peerMap["name"],
			PublicKey:    peerMap["public_key"],
			Address:      peerMap["address"],
			Address6:     peerMap["address6"],
			AllowedIP:    peerMap["allowed_ip"],
			AllowedIP6:   peerMap["allowed_ip6"],
			PresharedKey: peerMap["psk"] != "",
			File:         clientFileName(p, peerMap["name"]),
		}
	}

	// Write manifest file
	manifestBody, err := encodeJSONSorted(manifest)
	if err != nil {
		return Manifest{}, nil, err
	}
	manifestName := fmt.Sprintf("%s.manifest.json", p.Name)
	manifestPath, err := safeOutputPath(outdir, manifestName)
	if err != nil {
		return Manifest{}, nil, err
	}
	if err := WritePrivate(manifestPath, string(manifestBody), 0o600, replace); err != nil {
		return Manifest{}, nil, err
	}

	return manifest, files, nil
}

func subnetStrings(subnets []netip.Prefix) []string {
	out := make([]string, len(subnets))
	for i, n := range subnets {
		out[i] = n.String()
	}
	return out
}

func dnsMode(p *Params) string {
	if p.DNSNone {
		return "none"
	}
	return "resolver"
}

func dnsSource(p *Params) string {
	if p.DNSNone {
		return "none: a split profile ships no client resolver, so nothing is derived from the subnet"
	}
	return "single configured resolver, never derived from the peer subnet"
}

func manifestFields(p *Params) map[string]string {
	fields := make(map[string]string, len(p.Fields))
	keys := make([]string, 0, len(p.Fields))
	for k := range p.Fields {
		keys = append(keys, k)
	}
	// Sort keys to match Python's sort_keys=True
	sort.Strings(keys)
	for _, k := range keys {
		v := p.Fields[k]
		spec, ok := FIELD_BY_NAME[strings.ToLower(k)]
		if ok && spec.Kind == KindKey && v != "<generated>" {
			fields[k] = SECRET_MARKER
		} else {
			fields[k] = v
		}
	}
	return fields
}

func manifestFieldCoverage(p *Params) FieldCoverage {
	profileFields := make([]string, len(PROFILES[p.Profile]))
	copy(profileFields, PROFILES[p.Profile])
	sort.Strings(profileFields)

	emitted := make([]string, 0, len(p.Fields))
	for k := range p.Fields {
		emitted = append(emitted, k)
	}
	sort.Strings(emitted)

	requiredPresent := make([]string, 0)
	missingRequired := make([]string, 0)
	for _, req := range FIELDS_REQUIRED {
		if _, ok := p.Fields[req]; ok {
			requiredPresent = append(requiredPresent, req)
		} else {
			missingRequired = append(missingRequired, req)
		}
	}
	// The order is FIELDS_REQUIRED, not sorted: the oracle lists the required
	// fields in the order it declares them, and the manifest is compared byte
	// for byte against that.

	return FieldCoverage{
		ProfileFields:   profileFields,
		Emitted:         emitted,
		RequiredPresent: requiredPresent,
		MissingRequired: missingRequired,
	}
}

func nonNilStringSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
