// SPDX-License-Identifier: ISC

package configgen

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// manifestData is the typed view of a JSON manifest. Every field `peer` and
// `check` read is decoded once with its JSON type checked, so a malformed
// manifest is refused with a precise path instead of panicking in a type
// assertion.
type manifestData struct {
	Profile    string
	Interface  string
	ListenPort int
	Endpoint   string
	PathMTU    int
	DualStack  bool
	BlockDOT   bool
	Subnets    []string
	NAT6       string
	DNS        []string
	DNSMode    string
	AllowedIPs []string
	Excluded   []string
	Keepalive  string
	MTU        manifestMTUData
	Server     manifestServerData
	Peers      []map[string]any
	Fields     map[string]string
	Files      []FileRecord
}

type manifestMTUData struct {
	Present   bool
	Explicit  bool
	Tunnel    int
	TunnelSet bool
}

type manifestServerData struct {
	Present         bool
	PublicKey       string
	Address         string
	PresharedKey    bool
	PresharedKeySet bool
}

func unmarshalManifestJSON(text []byte) (map[string]any, error) {
	var manifest map[string]any
	if err := json.Unmarshal(text, &manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}

func decodeManifest(raw map[string]any) (*manifestData, error) {
	if raw == nil {
		return nil, refuse("manifest: expected object")
	}
	md := &manifestData{}
	var err error
	if md.Profile, err = decodeManifestString(raw, "profile", "profile"); err != nil {
		return nil, err
	}
	if md.Interface, err = decodeManifestString(raw, "interface", "interface"); err != nil {
		return nil, err
	}
	if md.ListenPort, err = decodeManifestInt(raw, "listen_port", "listen_port"); err != nil {
		return nil, err
	}
	if md.Endpoint, err = decodeManifestString(raw, "endpoint", "endpoint"); err != nil {
		return nil, err
	}
	if md.PathMTU, err = decodeManifestInt(raw, "path_mtu", "path_mtu"); err != nil {
		return nil, err
	}
	if md.DualStack, _, err = decodeManifestBool(raw, "dual_stack", "dual_stack"); err != nil {
		return nil, err
	}
	if md.BlockDOT, _, err = decodeManifestBool(raw, "block_dot", "block_dot"); err != nil {
		return nil, err
	}
	if md.Subnets, err = decodeManifestStringList(raw, "subnets", "subnets"); err != nil {
		return nil, err
	}
	if md.NAT6, err = decodeManifestString(raw, "nat6", "nat6"); err != nil {
		return nil, err
	}
	if md.DNS, err = decodeManifestStringList(raw, "dns", "dns"); err != nil {
		return nil, err
	}
	if md.DNSMode, err = decodeManifestString(raw, "dns_mode", "dns_mode"); err != nil {
		return nil, err
	}
	if md.AllowedIPs, err = decodeManifestStringList(raw, "allowed_ips", "allowed_ips"); err != nil {
		return nil, err
	}
	if md.Excluded, err = decodeManifestStringList(raw, "excluded", "excluded"); err != nil {
		return nil, err
	}
	if md.Keepalive, err = decodeManifestString(raw, "keepalive", "keepalive"); err != nil {
		return nil, err
	}
	if md.MTU, err = decodeManifestMTU(raw); err != nil {
		return nil, err
	}
	if md.Server, err = decodeManifestServer(raw); err != nil {
		return nil, err
	}
	if md.Peers, err = decodeManifestPeers(raw); err != nil {
		return nil, err
	}
	if md.Fields, err = decodeManifestStringMap(raw, "fields", "fields"); err != nil {
		return nil, err
	}
	if md.Files, err = decodeManifestFiles(raw); err != nil {
		return nil, err
	}
	return md, nil
}

func decodeManifestString(m map[string]any, key, path string) (string, error) {
	v, ok := m[key]
	if !ok {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", refuse("manifest: %s: expected string", path)
	}
	return s, nil
}

func decodeManifestRequiredString(m map[string]any, key, path string) (string, error) {
	s, ok := m[key].(string)
	if !ok {
		return "", refuse("manifest: %s: expected string", path)
	}
	return s, nil
}

func decodeManifestInt(m map[string]any, key, path string) (int, error) {
	v, ok := m[key]
	if !ok {
		return 0, nil
	}
	n, ok := v.(float64)
	if !ok {
		return 0, refuse("manifest: %s: expected number", path)
	}
	return int(n), nil
}

func decodeManifestBool(m map[string]any, key, path string) (bool, bool, error) {
	v, ok := m[key]
	if !ok {
		return false, false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, true, refuse("manifest: %s: expected boolean", path)
	}
	return b, true, nil
}

func decodeManifestStringList(m map[string]any, key, path string) ([]string, error) {
	v, ok := m[key]
	if !ok {
		return nil, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, refuse("manifest: %s: expected array", path)
	}
	out := make([]string, len(arr))
	for i, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, refuse("manifest: %s[%d]: expected string", path, i)
		}
		out[i] = s
	}
	return out, nil
}

func decodeManifestStringMap(m map[string]any, key, path string) (map[string]string, error) {
	v, ok := m[key]
	if !ok {
		return nil, nil
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, refuse("manifest: %s: expected object", path)
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(obj))
	for _, k := range keys {
		s, ok := obj[k].(string)
		if !ok {
			return nil, refuse("manifest: %s.%s: expected string", path, k)
		}
		out[k] = s
	}
	return out, nil
}

func decodeManifestPeers(raw map[string]any) ([]map[string]any, error) {
	v, ok := raw["peers"]
	if !ok {
		return nil, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, refuse("manifest: peers: expected array")
	}
	out := make([]map[string]any, len(arr))
	for i, item := range arr {
		peer, ok := item.(map[string]any)
		if !ok {
			return nil, refuse("manifest: peers[%d]: expected object", i)
		}
		prefix := fmt.Sprintf("peers[%d]", i)
		for _, key := range []string{"name", "public_key", "address", "address6", "allowed_ip", "allowed_ip6", "file"} {
			if _, err := decodeManifestString(peer, key, prefix+"."+key); err != nil {
				return nil, err
			}
		}
		if _, _, err := decodeManifestBool(peer, "preshared_key", prefix+".preshared_key"); err != nil {
			return nil, err
		}
		out[i] = peer
	}
	return out, nil
}

func decodeManifestFiles(raw map[string]any) ([]FileRecord, error) {
	v, ok := raw["files"]
	if !ok {
		return nil, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, refuse("manifest: files: expected array")
	}
	out := make([]FileRecord, len(arr))
	for i, item := range arr {
		rec, ok := item.(map[string]any)
		if !ok {
			return nil, refuse("manifest: files[%d]: expected object", i)
		}
		prefix := fmt.Sprintf("files[%d]", i)
		name, err := decodeManifestRequiredString(rec, "name", prefix+".name")
		if err != nil {
			return nil, err
		}
		path, err := decodeManifestRequiredString(rec, "path", prefix+".path")
		if err != nil {
			return nil, err
		}
		mode, err := decodeManifestRequiredString(rec, "mode", prefix+".mode")
		if err != nil {
			return nil, err
		}
		sum, err := decodeManifestRequiredString(rec, "sha256", prefix+".sha256")
		if err != nil {
			return nil, err
		}
		out[i] = FileRecord{Name: name, Path: path, Mode: mode, SHA256: sum}
	}
	return out, nil
}

func decodeManifestMTU(raw map[string]any) (manifestMTUData, error) {
	v, ok := raw["mtu"]
	if !ok {
		return manifestMTUData{}, nil
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return manifestMTUData{}, refuse("manifest: mtu: expected object")
	}
	out := manifestMTUData{Present: true}
	var err error
	if out.Explicit, _, err = decodeManifestBool(obj, "explicit", "mtu.explicit"); err != nil {
		return manifestMTUData{}, err
	}
	if tunnel, ok := obj["tunnel"]; ok {
		n, ok := tunnel.(float64)
		if !ok {
			return manifestMTUData{}, refuse("manifest: mtu.tunnel: expected number")
		}
		out.Tunnel = int(n)
		out.TunnelSet = true
	}
	return out, nil
}

func decodeManifestServer(raw map[string]any) (manifestServerData, error) {
	v, ok := raw["server"]
	if !ok {
		return manifestServerData{}, nil
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return manifestServerData{}, refuse("manifest: server: expected object")
	}
	out := manifestServerData{Present: true}
	var err error
	if out.PublicKey, err = decodeManifestString(obj, "public_key", "server.public_key"); err != nil {
		return manifestServerData{}, err
	}
	if out.Address, err = decodeManifestString(obj, "address", "server.address"); err != nil {
		return manifestServerData{}, err
	}
	if out.PresharedKey, out.PresharedKeySet, err = decodeManifestBool(obj, "preshared_key", "server.preshared_key"); err != nil {
		return manifestServerData{}, err
	}
	return out, nil
}

// CmdPeer implements the 'peer' subcommand.
func CmdPeer(manifestPath, peerName, peerAddress, outdir, seed string) error {
	// Read and parse manifest
	manifestText, err := fileSys.ReadFile(manifestPath)
	if err != nil {
		return refuse("cannot read %s: %v", manifestPath, err)
	}
	rawManifest, err := unmarshalManifestJSON(manifestText)
	if err != nil {
		return refuse("cannot parse manifest: %v", err)
	}
	manifest, err := decodeManifest(rawManifest)
	if err != nil {
		return err
	}
	if !manifest.Server.Present {
		return refuse("manifest: server: expected object")
	}

	if outdir == "" {
		outdir = filepath.Dir(filepath.Clean(manifestPath))
	}

	if err := validatePeerName(peerName); err != nil {
		return err
	}
	tunnelName := tunnelNameFromManifest(manifest.Files, manifestPath)
	if err := validateTunnelName(tunnelName); err != nil {
		return err
	}
	peers := manifest.Peers
	for _, peer := range peers {
		name := getString(peer, "name")
		if err := validatePeerName(name); err != nil {
			return err
		}
		if err := validateManifestPeer(peer); err != nil {
			return err
		}
		if name == peerName {
			return refuse("peer name %q already exists in the manifest; refusing to overwrite %s", peerName, fmt.Sprintf("%s.%s.conf", tunnelName, peerName))
		}
	}
	clientPath, err := safeOutputPath(outdir, fmt.Sprintf("%s.%s.conf", tunnelName, peerName))
	if err != nil {
		return err
	}
	if _, statErr := fileSys.Lstat(clientPath); statErr == nil {
		return refuse("%s already exists — refusing to overwrite", clientPath)
	}

	// Read the server config before building Params: the manifest masks the
	// HeaderProtectionKey, so the real value has to come from the server file.
	serverName := fmt.Sprintf("%s.server.conf", tunnelName)
	serverPath := filepath.Join(outdir, serverName)
	serverText, err := fileSys.ReadFile(serverPath)
	if err != nil {
		return refuse("cannot find the server config %s to extend", serverPath)
	}
	cfg, err := awgconf.Parse(string(serverText), serverPath)
	if err != nil {
		return refuse("cannot parse server config: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		return refuse("invalid server config: %v", err)
	}

	// Rebuild the interface field set from the manifest's recorded presence
	// and values, not from the profile defaults: a dropped field must stay
	// dropped and an explicit value must survive the peer round-trip.
	recorded := manifest.Fields
	fields := make(map[string]string, len(recorded))
	for k, v := range recorded {
		if k == "HeaderProtectionKey" && (v == SECRET_MARKER || v == "<generated>") {
			hpk := cfg.Interface.AWG["HeaderProtectionKey"]
			if hpk == "" {
				return refuse("manifest records a HeaderProtectionKey but %s has none", serverName)
			}
			fields[k] = hpk
			continue
		}
		if v == SECRET_MARKER || v == "<generated>" {
			return refuse("manifest field %s holds no usable value", k)
		}
		fields[k] = v
	}
	pskOn := true
	if manifest.Server.PresharedKeySet {
		pskOn = manifest.Server.PresharedKey
	}

	// Build ParamsArgs from manifest
	args := &ParamsArgs{
		Profile:        manifest.Profile,
		Name:           tunnelName,
		Interface:      manifest.Interface,
		Port:           manifest.ListenPort,
		Endpoint:       manifest.Endpoint,
		PathMTU:        manifest.PathMTU,
		DualStack:      manifest.DualStack,
		BlockDOT:       manifest.BlockDOT,
		Subnet:         manifest.Subnets,
		NAT6:           manifest.NAT6,
		DNS:            manifest.DNS,
		NoDNS:          manifest.DNSMode == "none",
		AllowedIPs:     manifest.AllowedIPs,
		Exclude:        manifest.Excluded,
		Keepalive:      manifest.Keepalive,
		MTU:            nil,
		TrailerBudget:  TRAILER_BUDGET,
		NoPSK:          !pskOn,
		Seed:           seed,
		PeerName:       peerName,
		PeerAddress:    peerAddress,
		RecordedFields: fields,
	}

	p, err := NewParams(args)
	if err != nil {
		return err
	}

	// Apply the recorded MTU through the same 576..9000 validation NewParams
	// uses, in both the explicit and the derived branch.
	if err := applyManifestMTU(p, manifest.MTU); err != nil {
		return err
	}

	source := NewKeySource(seed)
	if pk := cfg.Interface.PrivateKey; pk != "" {
		priv, err := ParseKey(pk)
		if err != nil {
			return refuse("invalid server private key: %v", err)
		}
		source.SetFixedServerPrivate(priv)
	}

	// Claim existing peer addresses
	for _, peer := range peers {
		addrStr := getString(peer, "address")
		addr := strings.Split(addrStr, "/")[0]
		p.Allocator.claim(addr, fmt.Sprintf("existing peer %s", getString(peer, "name")))
		// Claim existing peer's IPv6 address too if present (dual-stack)
		if v6, ok := peer["address6"].(string); ok && v6 != "" {
			addr6 := strings.Split(v6, "/")[0]
			p.Allocator.claim(addr6, fmt.Sprintf("existing peer %s", getString(peer, "name")))
		}
	}

	serverAddrRaw := manifest.Server.Address
	serverAddr := strings.Split(serverAddrRaw, "/")[0]
	keys, err := BuildKeys(p, source, peerName, peerAddress, len(peers), serverAddr, false)
	if err != nil {
		return err
	}

	// Build full peer list with existing peers
	existingPeers := make([]map[string]any, 0, len(peers)+1)
	for _, oldPeer := range peers {
		peer := map[string]any{
			"name":       oldPeer["name"],
			"public_key": oldPeer["public_key"],
			"address":    oldPeer["address"],
			"allowed_ip": oldPeer["allowed_ip"],
			"psk":        "",
		}
		// Preserve IPv6 fields for dual-stack peers (only when present so
		// single-stack output stays byte-identical)
		if v6, ok := oldPeer["address6"].(string); ok && v6 != "" {
			peer["address6"] = v6
		}
		if v6, ok := oldPeer["allowed_ip6"].(string); ok && v6 != "" {
			peer["allowed_ip6"] = v6
		}
		// Find PSK from server config
		for _, section := range cfg.Peers {
			if section.PublicKey == oldPeer["public_key"] && section.PresharedKey != "" {
				peer["psk"] = section.PresharedKey
			}
		}
		if ps, _ := oldPeer["preshared_key"].(bool); ps && peer["psk"] == "" {
			return refuse("peer %s is recorded with a PSK but %s has none", oldPeer["name"], serverName)
		}
		existingPeers = append(existingPeers, peer)
	}

	newPeer := keys["peers"].([]map[string]any)[0]
	keys["peers"] = append(existingPeers, newPeer)

	// Preserve server private key
	serverPriv := cfg.Interface.PrivateKey
	if serverPriv == "" {
		return refuse("%s carries no PrivateKey", serverPath)
	}
	privKey, err := ParseKey(serverPriv)
	if err != nil {
		return refuse("invalid server private key: %v", err)
	}
	pubKey := privKey.PublicKey()
	if KeyToBase64(&pubKey) != keys["server_public"] {
		return refuse("%s PrivateKey does not derive the manifest server public key — the file was changed after generation or belongs to another tunnel", serverName)
	}
	keys["server_private"] = serverPriv

	manifestNew, _, err := Generate(p, keys, outdir, map[string]bool{peerName: true}, true)
	if err != nil {
		return err
	}

	// Merge file records
	known := make(map[string]FileRecord)
	for _, f := range manifest.Files {
		known[f.Name] = f
	}
	for _, f := range manifestNew.Files {
		known[f.Name] = f
	}
	var mergedFiles []FileRecord
	for _, f := range known {
		mergedFiles = append(mergedFiles, f)
	}
	// Sort by name for deterministic output
	sortFileRecords(mergedFiles)
	manifestNew.Files = mergedFiles

	// Write merged manifest
	manifestBody, err := encodeJSONSorted(manifestNew)
	if err != nil {
		return err
	}
	written, err := safeOutputPath(outdir, fmt.Sprintf("%s.manifest.json", p.Name))
	if err != nil {
		return err
	}
	if err := WritePrivate(written, string(manifestBody), 0o600, true); err != nil {
		return err
	}
	if filepath.Clean(written) != filepath.Clean(manifestPath) {
		if err := WritePrivate(manifestPath, string(manifestBody), 0o600, true); err != nil {
			return err
		}
	}

	if _, err := os.Stdout.Write(manifestBody); err != nil {
		return err
	}
	return nil
}

// validateManifestPeer proves every manifest-sourced field that ends up in
// a generated shell script or config is what it claims to be. The manifest is
// input a provisioning bundle can carry, and .server-commands.sh is run as
// root: a newline in public_key or allowed_ip would turn a generated
// "awgctl add ... peer <key>" line into a second shell command.
func validateManifestPeer(peer map[string]any) error {
	name := getString(peer, "name")
	raw, ok := peer["public_key"].(string)
	if !ok || raw == "" {
		return refuse("peer %s: manifest has no public_key", name)
	}
	key, err := ParseKey(raw)
	if err != nil {
		return refuse("peer %s: manifest public_key is not a WireGuard key: %v", name, err)
	}
	if KeyToBase64(key) != raw {
		return refuse("peer %s: manifest public_key is not in canonical base64 form", name)
	}
	if _, ok := peer["address"].(string); !ok {
		return refuse("peer %s: manifest has no address", name)
	}
	for _, field := range []string{"address", "address6"} {
		v, present := peer[field]
		if !present {
			continue
		}
		s, ok := v.(string)
		if !ok || s == "" {
			return refuse("peer %s: manifest %s must be a non-empty address", name, field)
		}
		if _, err := netip.ParseAddr(strings.Split(s, "/")[0]); err != nil {
			return refuse("peer %s: manifest %s %s is not an address", name, field, pyRepr(s))
		}
	}
	for _, field := range []string{"allowed_ip", "allowed_ip6"} {
		v, present := peer[field]
		if !present {
			continue
		}
		s, ok := v.(string)
		if !ok || s == "" {
			return refuse("peer %s: manifest %s must be a non-empty address/prefix string", name, field)
		}
		if _, err := netip.ParsePrefix(s); err != nil {
			return refuse("peer %s: manifest %s %s is not an address/prefix", name, field, pyRepr(s))
		}
	}
	return nil
}

// applyManifestMTU validates the manifest's tunnel MTU through the same
// 576..9000 window as --mtu. In the derived (explicit=false) branch the
// recorded flag and derivation sentence are preserved while MaxMSS, cost and
// warning follow the manifest's validated tunnel value.
func applyManifestMTU(p *Params, m manifestMTUData) error {
	if !m.Present || !m.TunnelSet {
		return nil
	}
	t := m.Tunnel
	info, err := p.deriveMTU(&t)
	if err != nil {
		return err
	}
	if m.Explicit {
		p.MTU = info
		return nil
	}
	derived, err := p.deriveMTU(nil)
	if err != nil {
		return err
	}
	info.Explicit = false
	info.Derivation = derived.Derivation
	p.MTU = info
	return nil
}

func getString(m map[string]any, key string) string {
	s, _ := decodeManifestString(m, key, key)
	return s
}

func getInt(m map[string]any, key string) int {
	n, _ := decodeManifestInt(m, key, key)
	return n
}

func getBool(m map[string]any, key string) bool {
	b, _, _ := decodeManifestBool(m, key, key)
	return b
}

func getStringSlice(m map[string]any, key string) []string {
	out, _ := decodeManifestStringList(m, key, key)
	return out
}

func getStringMap(m map[string]any, key string) map[string]string {
	out, _ := decodeManifestStringMap(m, key, key)
	return out
}

// tunnelNameFromManifest recovers the full tunnel name (dots included) from
// the manifest itself: the generated server file name is authoritative, and
// the manifest file name is the fallback. Splitting at the first dot turned
// "vpn.prod" into "vpn" and made `peer` look for vpn.server.conf.
func tunnelNameFromManifest(files []FileRecord, manifestPath string) string {
	for _, f := range files {
		for _, suffix := range []string{".server.conf", ".server-commands.sh", ".pf.conf"} {
			if strings.HasSuffix(f.Name, suffix) {
				return strings.TrimSuffix(f.Name, suffix)
			}
		}
	}
	base := filepath.Base(manifestPath)
	return strings.TrimSuffix(base, ".manifest.json")
}

func getPeerSlice(m map[string]any) []map[string]any {
	out, _ := decodeManifestPeers(m)
	return out
}

func getFileRecords(m map[string]any) []FileRecord {
	out, _ := decodeManifestFiles(m)
	return out
}

func sortFileRecords(files []FileRecord) {
	// Simple bubble sort for small slices
	for i := 0; i < len(files)-1; i++ {
		for j := 0; j < len(files)-i-1; j++ {
			if files[j].Name > files[j+1].Name {
				files[j], files[j+1] = files[j+1], files[j]
			}
		}
	}
}

func addField(existing, field string) string {
	if existing == "" {
		return field
	}
	fields := strings.Split(existing, ",")
	for _, f := range fields {
		if f == field {
			return existing
		}
	}
	return existing + "," + field
}

func setRecordedField(args *ParamsArgs, field, value string) {
	v := value // copy for pointer
	switch field {
	case "Jc":
		args.Jc = &v
	case "Jmin":
		args.Jmin = &v
	case "Jmax":
		args.Jmax = &v
	case "S1":
		args.S1 = &v
	case "S2":
		args.S2 = &v
	case "S3":
		args.S3 = &v
	case "S4":
		args.S4 = &v
	case "H1":
		args.H1 = &v
	case "H2":
		args.H2 = &v
	case "H3":
		args.H3 = &v
	case "H4":
		args.H4 = &v
	case "I1":
		args.I1 = &v
	case "I2":
		args.I2 = &v
	case "I3":
		args.I3 = &v
	case "I4":
		args.I4 = &v
	case "I5":
		args.I5 = &v
	case "ContentPaddingAddition":
		args.ContentPaddingAddition = &v
	case "RekeyAfterTime":
		args.RekeyAfterTime = &v
	case "RekeyTimeout":
		args.RekeyTimeout = &v
	case "RejectAfterTime":
		args.RejectAfterTime = &v
	case "KeepaliveTimeout":
		args.KeepaliveTimeout = &v
	case "MaxHandshakeAttempts":
		args.MaxHandshakeAttempts = &v
	case "RandomTrailers":
		args.RandomTrailers = &v
	case "DisableCookies":
		args.DisableCookies = &v
	}
}
