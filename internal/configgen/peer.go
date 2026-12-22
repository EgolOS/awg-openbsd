// SPDX-License-Identifier: ISC

package configgen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/EgolOS/awg-openbsd/internal/awgconf"
)

// CmdPeer implements the 'peer' subcommand.
func CmdPeer(manifestPath, peerName, peerAddress, outdir, seed string) error {
	// Read and parse manifest
	manifestText, err := fileSys.ReadFile(manifestPath)
	if err != nil {
		return refuse("cannot read %s: %v", manifestPath, err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(manifestText, &manifest); err != nil {
		return refuse("cannot parse manifest: %v", err)
	}

	if outdir == "" {
		outdir = filepath.Dir(filepath.Clean(manifestPath))
	}

	if err := validatePeerName(peerName); err != nil {
		return err
	}
	tunnelName := tunnelNameFromManifest(manifest, manifestPath)
	if err := validateTunnelName(tunnelName); err != nil {
		return err
	}
	peers := getPeerSlice(manifest)
	for _, peer := range peers {
		name, _ := peer["name"].(string)
		if err := validatePeerName(name); err != nil {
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
	recorded := getStringMap(manifest, "fields")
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
	if serverMap, ok := manifest["server"].(map[string]any); ok {
		if v, ok := serverMap["preshared_key"].(bool); ok {
			pskOn = v
		}
	}

	// Build ParamsArgs from manifest
	args := &ParamsArgs{
		Profile:        getString(manifest, "profile"),
		Name:           tunnelName,
		Interface:      getString(manifest, "interface"),
		Port:           getInt(manifest, "listen_port"),
		Endpoint:       getString(manifest, "endpoint"),
		PathMTU:        getInt(manifest, "path_mtu"),
		DualStack:      getBool(manifest, "dual_stack"),
		BlockDOT:       getBool(manifest, "block_dot"),
		Subnet:         getStringSlice(manifest, "subnets"),
		NAT6:           getString(manifest, "nat6"),
		DNS:            getStringSlice(manifest, "dns"),
		NoDNS:          getString(manifest, "dns_mode") == "none",
		AllowedIPs:     getStringSlice(manifest, "allowed_ips"),
		Exclude:        getStringSlice(manifest, "excluded"),
		Keepalive:      getString(manifest, "keepalive"),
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

	// Override MTU with recorded value
	if mtuData, ok := manifest["mtu"].(map[string]any); ok {
		if explicit, _ := mtuData["explicit"].(bool); explicit {
			if tunnel, ok := mtuData["tunnel"].(float64); ok {
				t := int(tunnel)
				info, err := p.deriveMTU(&t)
				if err != nil {
					return err
				}
				p.MTU = info
			}
		} else {
			if tunnel, ok := mtuData["tunnel"].(float64); ok {
				info, err := p.deriveMTU(nil)
				if err != nil {
					return err
				}
				p.MTU = info
				p.MTU.Tunnel = int(tunnel)
			}
		}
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
		addrStr := peer["address"].(string)
		addr := strings.Split(addrStr, "/")[0]
		p.Allocator.claim(addr, fmt.Sprintf("existing peer %s", peer["name"]))
		// Claim existing peer's IPv6 address too if present (dual-stack)
		if v6, ok := peer["address6"].(string); ok && v6 != "" {
			addr6 := strings.Split(v6, "/")[0]
			p.Allocator.claim(addr6, fmt.Sprintf("existing peer %s", peer["name"]))
		}
	}

	serverAddrRaw := getString(manifest["server"].(map[string]any), "address")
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
		if oldPeer["preshared_key"].(bool) && peer["psk"] == "" {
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
	for _, f := range getFileRecords(manifest) {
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

func getString(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func getInt(m map[string]any, key string) int {
	if v, ok := m[key].(float64); ok {
		return int(v)
	}
	return 0
}

func getBool(m map[string]any, key string) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
}

func getStringSlice(m map[string]any, key string) []string {
	if v, ok := m[key].([]any); ok {
		out := make([]string, len(v))
		for i, item := range v {
			out[i] = item.(string)
		}
		return out
	}
	return nil
}

func getStringMap(m map[string]any, key string) map[string]string {
	if v, ok := m[key].(map[string]any); ok {
		out := make(map[string]string, len(v))
		for k, val := range v {
			out[k] = val.(string)
		}
		return out
	}
	return nil
}

// tunnelNameFromManifest recovers the full tunnel name (dots included) from
// the manifest itself: the generated server file name is authoritative, and
// the manifest file name is the fallback. Splitting at the first dot turned
// "vpn.prod" into "vpn" and made `peer` look for vpn.server.conf.
func tunnelNameFromManifest(manifest map[string]any, manifestPath string) string {
	for _, f := range getFileRecords(manifest) {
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
	if v, ok := m["peers"].([]any); ok {
		out := make([]map[string]any, len(v))
		for i, item := range v {
			out[i] = item.(map[string]any)
		}
		return out
	}
	return nil
}

func getFileRecords(m map[string]any) []FileRecord {
	if v, ok := m["files"].([]any); ok {
		out := make([]FileRecord, len(v))
		for i, item := range v {
			f := item.(map[string]any)
			out[i] = FileRecord{
				Name:   f["name"].(string),
				Path:   f["path"].(string),
				Mode:   f["mode"].(string),
				SHA256: f["sha256"].(string),
			}
		}
		return out
	}
	return nil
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
