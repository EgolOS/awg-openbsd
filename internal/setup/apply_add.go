// SPDX-License-Identifier: ISC

package setup

// The add path: an interrupted publish is restored first, the result is built as
// a byte copy of the live state, and the swap happens only after every check
// passes.  Ported from sbin/awg-setup's recover_previous_publish (2558-2604),
// copy_state_files (2605-2629), verify_staged_add (2630-2673),
// added_state_record (2674-2696), verify_added_manifest (1986-2052) and
// publish_next_device (2697-2823).

import (
	"bytes"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RecoverPreviousPublish restores the state directory an interrupted publish
// left behind, or drops the debris of a publish whose removal failed.
func RecoverPreviousPublish(root, stateDir string, say func(string)) error {
	live, err := lstatState(stateDir)
	if err != nil {
		return err
	}
	// Staging trees are debris from a run that died before publishing.  The
	// first-device path discards them; the add recovery must do the same, or
	// an interrupted add leaves `.staging.` in the state root for ever.  An
	// absent root has nothing to discard.
	if _, statErr := os.Lstat(root); statErr == nil {
		if _, err := DiscardStaging(root, say); err != nil {
			return err
		}
	}
	entries, err := stateRootEntries(root)
	if err != nil {
		return err
	}
	leftovers := make([]string, 0, len(entries))
	for _, name := range entries {
		if strings.HasPrefix(name, PreviousPrefix) {
			leftovers = append(leftovers, name)
		}
	}

	if live != nil {
		for _, name := range leftovers {
			path := filepath.Join(root, name)
			if err := checkPrivateStateDir(path, "previous state directory"); err != nil {
				return err
			}
			if err := removeTree(path); err != nil {
				return &UnsafeError{Message: fmt.Sprintf(
					"cannot remove the previous state tree %s (%s); nothing was "+
						"applied.", path, errText(err))}
			}
			say(fmt.Sprintf("awg-setup: removed the previous state tree left behind "+
				"by an interrupted publish (%s).", name))
		}
		return nil
	}

	if len(leftovers) == 0 {
		return nil
	}
	if len(leftovers) != 1 {
		return &UnsafeError{Message: fmt.Sprintf(
			"the state root %s holds %d interrupted publishes (%s); refusing to "+
				"guess which one to restore.  Nothing was applied.",
			root, len(leftovers), strings.Join(leftovers, ", "))}
	}
	path := filepath.Join(root, leftovers[0])
	if err := checkPrivateStateDir(path, "interrupted state directory"); err != nil {
		return err
	}
	if err := os.Rename(path, stateDir); err != nil {
		return &UnsafeError{Message: fmt.Sprintf(
			"cannot restore %s from %s (%s); nothing was applied.",
			stateDir, path, errText(err))}
	}
	say(fmt.Sprintf("awg-setup: restored the state directory left behind by an "+
		"interrupted publish (%s).", leftovers[0]))
	return nil
}

// stateRootEntries lists the state root; an absent root has none.
func stateRootEntries(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, ProvisionErrorf("cannot read %s (%s); nothing was applied.",
			root, errText(err))
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

// checkPrivateStateDir refuses a path that is not this user's private directory.
func checkPrivateStateDir(path, what string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return &UnsafeError{Message: fmt.Sprintf("cannot read %s (%s); nothing was "+
			"applied.", path, errText(err))}
	}
	problem := StateDirProblem(info.Mode(), int(ownerUID(info)), os.Geteuid())
	if problem != "" {
		return &UnsafeError{Message: fmt.Sprintf("%s %s %s; refusing to use it.  "+
			"Nothing was applied.", what, path, problem)}
	}
	return nil
}

// CopyStateFiles copies the published files into the staging tree byte for byte.
func CopyStateFiles(stateDir, staging string, names []string) error {
	sorted := append([]string{}, names...)
	sort.Strings(sorted)
	for _, name := range sorted {
		data, err := os.ReadFile(filepath.Join(stateDir, name))
		if err != nil {
			return ProvisionErrorf("cannot read %s (%s); nothing was created — "+
				"the existing devices are unchanged.", filepath.Join(stateDir, name), errText(err))
		}
		target := filepath.Join(staging, name)
		if err := WritePrivateFile(target, data); err != nil {
			return ProvisionErrorf("cannot copy %s into the staging directory (%s); "+
				"nothing was created — the existing devices are unchanged.",
				name, errText(err))
		}
		digest, err := FileSHA256(target)
		if err != nil {
			return ProvisionErrorf("cannot read %s (%s); nothing was created — the "+
				"existing devices are unchanged.", target, errText(err))
		}
		original, err := FileSHA256(filepath.Join(stateDir, name))
		if err != nil || digest != original {
			return ProvisionErrorf("the staged copy of %s is not byte-identical; "+
				"nothing was created — the existing devices are unchanged.", name)
		}
	}
	return nil
}

// VerifyStagedAdd checks the three promises the operator was given: every
// existing device file is byte-identical, the server config changed only by one
// appended peer block, and the manifest says exactly one peer was added.
func VerifyStagedAdd(stateDir string, managed *ManagedState, staging, name string, address netip.Addr) (map[string]any, error) {
	refuse := func(format string, args ...any) error {
		return &ProvisionError{Message: strings.TrimSpace(fmt.Sprintf(format, args...)) +
			"; nothing was created — the existing devices are unchanged.  Re-run is safe."}
	}
	digest := func(path string) (string, error) {
		value, err := FileSHA256(path)
		if err != nil {
			return "", refuse("cannot read %s (%s)", path, errText(err))
		}
		return value, nil
	}

	for _, device := range managed.Devices {
		staged, err := digest(filepath.Join(staging, device.File))
		if err != nil {
			return nil, err
		}
		live, err := digest(filepath.Join(stateDir, device.File))
		if err != nil {
			return nil, err
		}
		if staged != live {
			return nil, refuse("the generator rewrote the existing client config %s", device.File)
		}
	}

	before, err := os.ReadFile(filepath.Join(stateDir, ServerConfName()))
	if err != nil {
		return nil, refuse("cannot compare the server config (%s)", errText(err))
	}
	after, err := os.ReadFile(filepath.Join(staging, ServerConfName()))
	if err != nil {
		return nil, refuse("cannot compare the server config (%s)", errText(err))
	}
	if !bytes.HasPrefix(after, before) {
		return nil, refuse("the generator rewrote the existing server config instead " +
			"of appending one peer")
	}
	delta := after[len(before):]
	wanted := []byte(fmt.Sprintf("AllowedIPs = %s/32", address))
	if bytes.Count(delta, []byte("[Peer]")) != 1 || !bytes.Contains(delta, wanted) {
		return nil, refuse("the server config changed by something other than one "+
			"peer block for %s", address)
	}

	stagedManifest, err := ReadGeneratedManifest(filepath.Join(staging, ManifestFileName()))
	if err != nil {
		return nil, err
	}
	return VerifyAddedManifest(managed.Manifest, stagedManifest, name, address, managed.State.Interface)
}

// VerifyAddedManifest checks that the generator appended exactly one peer and
// moved nothing else.
func VerifyAddedManifest(before, after map[string]any, name string, address netip.Addr, iface string) (map[string]any, error) {
	refuse := func(format string, args ...any) error {
		return &ProvisionError{Message: strings.TrimSpace(fmt.Sprintf(format, args...)) +
			"; nothing was created — the existing devices are unchanged.  Re-run is safe."}
	}

	for _, key := range []string{"tool", "interface", "listen_port", "endpoint",
		"subnets", "allowed_ips", "dns", "dns_mode", "dual_stack", "excluded"} {
		if !manifestEqual(after[key], before[key]) {
			return nil, refuse("the generator changed %s from %s to %s", key,
				pyReprValue(before[key]), pyReprValue(after[key]))
		}
	}
	if !manifestEqual(after["tool"], GeneratorTool) {
		return nil, refuse("the staged manifest was not written by %s", GeneratorTool)
	}
	if !manifestEqual(after["interface"], iface) {
		return nil, refuse("the staged manifest describes interface %s, not %s",
			pyReprValue(after["interface"]), PyRepr(iface))
	}
	if !manifestEqual(after["server"], before["server"]) {
		return nil, refuse("the generator changed the server key or address")
	}

	oldPeers, _ := before["peers"].([]any)
	newPeers, _ := after["peers"].([]any)
	if len(newPeers) != len(oldPeers)+1 {
		return nil, refuse("the generator wrote %d peers for %d existing devices",
			len(newPeers), len(oldPeers))
	}
	for index, peer := range oldPeers {
		if !manifestEqual(newPeers[index], peer) {
			return nil, refuse("the generator changed a peer entry that already existed")
		}
	}

	subnets, _ := after["subnets"].([]any)
	if len(subnets) == 0 {
		return nil, refuse("the staged manifest carries no usable tunnel subnet")
	}
	subnetText, _ := subnets[0].(string)
	tunnel, err := netip.ParsePrefix(subnetText)
	if err != nil {
		return nil, refuse("the staged manifest carries no usable tunnel subnet")
	}

	peer, _ := newPeers[len(newPeers)-1].(map[string]any)
	expected := map[string]any{
		"name":          name,
		"address":       fmt.Sprintf("%s/%d", address, tunnel.Bits()),
		"allowed_ip":    fmt.Sprintf("%s/32", address),
		"file":          ClientFile(iface, name),
		"preshared_key": true,
	}
	keys := make([]string, 0, len(expected))
	for key := range expected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !manifestEqual(peer[key], expected[key]) {
			return nil, refuse("the generated device disagrees with the plan (%s is "+
				"%s, the plan says %s)", key, pyReprValue(peer[key]), pyReprValue(expected[key]))
		}
	}
	publicKey, _ := peer["public_key"].(string)
	if !SecretLikeRe.MatchString(publicKey) {
		return nil, refuse("the generated device has no usable public key")
	}

	oldFiles := manifestFilesByName(before["files"])
	newFiles := manifestFilesByName(after["files"])
	for _, device := range oldPeers {
		entry, _ := device.(map[string]any)
		fileName, _ := entry["file"].(string)
		recorded, ok := oldFiles[fileName]
		if !ok {
			return nil, refuse("the existing manifest does not record %s", PyRepr(fileName))
		}
		if !manifestEqual(newFiles[fileName], recorded) {
			return nil, refuse("the generator changed the recorded entry of %s", PyRepr(fileName))
		}
	}
	if _, ok := newFiles[ClientFile(iface, name)]; !ok {
		return nil, refuse("the generator did not record the new client file")
	}
	return after, nil
}

// manifestFilesByName indexes a manifest's files list the way the oracle's dict
// comprehension does: later entries win, malformed entries are skipped.
func manifestFilesByName(value any) map[string]any {
	index := map[string]any{}
	list, _ := value.([]any)
	for _, raw := range list {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, ok := entry["name"].(string)
		if !ok {
			continue
		}
		if _, exists := index[name]; exists || true {
			index[name] = entry
		}
	}
	return index
}

// AddedStateRecord is the schema-2 record after one more device.
func AddedStateRecord(state *StateRecord, devices []Device, files map[string]string, manifest map[string]any) map[string]any {
	version := ""
	if text, ok := manifest["tool_version"].(string); ok {
		version = text
	}
	deviceList := make([]any, 0, len(devices))
	for _, device := range devices {
		deviceList = append(deviceList, map[string]any{
			"name":    device.Name,
			"address": device.Address,
			"file":    device.File,
		})
	}
	fileMap := make(map[string]any, len(files))
	for name, digest := range files {
		fileMap[name] = digest
	}
	return map[string]any{
		"schema":            float64(StateSchema),
		"phase":             StatePhaseManaged,
		"interface":         state.Interface,
		"peer":              devices[0].Name,
		"egress_device":     state.EgressDevice,
		"endpoint":          state.Endpoint,
		"port":              float64(state.Port),
		"subnet":            state.Subnet,
		"server_address":    state.ServerAddress,
		"client_address":    devices[0].Address,
		"mode":              state.Mode,
		"dns_mode":          state.DNSMode,
		"tunnel_started":    state.TunnelStarted,
		"generator":         GeneratorTool,
		"generator_version": version,
		"devices":           deviceList,
		"files":             fileMap,
	}
}

// PublishNextDevice publishes one added device, or leaves the previous state
// exactly as it was.
func PublishNextDevice(root, stateDir string, managed *ManagedState, name string,
	address netip.Addr, generator Generator, say func(string)) int {

	var staging, previous string
	cleanup := func() {
		for _, path := range []string{staging, previous} {
			if path == "" {
				continue
			}
			if info, err := os.Lstat(path); err == nil && info.IsDir() {
				_ = removeTree(path)
			}
		}
	}
	defer cleanup()

	name_, err := StagingName()
	if err != nil {
		return applyFailure(err, say)
	}
	staging = filepath.Join(root, name_)
	if err := os.Mkdir(staging, 0o700); err != nil {
		return applyFailure(ProvisionErrorf("cannot create %s (%s); nothing was "+
			"created — the existing devices are unchanged.  Re-run is safe.",
			staging, errText(err)), say)
	}
	if err := os.Chmod(staging, 0o700); err != nil {
		return applyFailure(ProvisionErrorf("cannot create %s (%s); nothing was "+
			"created — the existing devices are unchanged.  Re-run is safe.",
			staging, errText(err)), say)
	}

	published := make([]string, 0, len(managed.State.Files))
	for fileName := range managed.State.Files {
		published = append(published, fileName)
	}
	if err := CopyStateFiles(stateDir, staging, published); err != nil {
		return applyFailure(err, say)
	}

	result, err := generator.Run(AddDeviceArgv(filepath.Join(staging, ManifestFileName()), name, address.String(), staging))
	if err != nil {
		return applyFailure(err, say)
	}
	if result.Code != 0 {
		return applyFailure(ProvisionErrorf("the config generator failed to add %s "+
			"(exit %d)%s; nothing was created — the existing devices are unchanged.  "+
			"Re-run is safe.", PyRepr(name), result.Code, GeneratorDetail(result.Stderr)), say)
	}

	names, err := CollectPrivateFiles(staging)
	if err != nil {
		return applyFailure(err, say)
	}
	required := []string{ManifestFileName(), ServerConfName(),
		TunnelInterface + ".server-commands.sh", TunnelInterface + ".pf.conf",
		ClientFile(TunnelInterface, name)}
	missing := make([]string, 0, len(required))
	for _, entry := range required {
		found := false
		for _, existing := range names {
			if existing == entry {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, entry)
		}
	}
	if len(missing) > 0 {
		return applyFailure(ProvisionErrorf("the config generator did not write %s; "+
			"nothing was created — the existing devices are unchanged.  Re-run is "+
			"safe.", strings.Join(missing, ", ")), say)
	}

	manifest, err := VerifyStagedAdd(stateDir, managed, staging, name, address)
	if err != nil {
		return applyFailure(err, say)
	}

	checked, err := generator.Run([]string{
		"check", filepath.Join(staging, ClientFile(TunnelInterface, name)),
		"--manifest", filepath.Join(staging, ManifestFileName()),
	})
	if err != nil {
		return applyFailure(err, say)
	}
	if checked.Code != 0 {
		return applyFailure(ProvisionErrorf("the generated client config for %s failed "+
			"validation (exit %d)%s; nothing was created — the existing devices are "+
			"unchanged.  Re-run is safe.", PyRepr(name), checked.Code,
			GeneratorDetail(checked.Stdout)), say)
	}

	devices := append(append([]Device{}, managed.Devices...), Device{
		Name:    name,
		Address: address.String(),
		File:    ClientFile(TunnelInterface, name),
	})
	files := make(map[string]string, len(names))
	for _, entry := range names {
		digest, err := FileSHA256(filepath.Join(staging, entry))
		if err != nil {
			return applyFailure(ProvisionErrorf("cannot hash %s (%s); nothing was "+
				"created — the existing devices are unchanged.", entry, errText(err)), say)
		}
		files[entry] = digest
	}
	record := AddedStateRecord(managed.State, devices, files, manifest)
	if err := writeRecord(filepath.Join(staging, StateRecordPath), record); err != nil {
		return applyFailure(err, say)
	}
	for _, entry := range append(append([]string{}, names...), StateRecordPath) {
		if err := fsyncPath(filepath.Join(staging, entry)); err != nil {
			return applyFailure(err, say)
		}
	}
	if err := fsyncPath(staging); err != nil {
		return applyFailure(err, say)
	}

	previousName, err := PreviousName()
	if err != nil {
		return applyFailure(err, say)
	}
	previous = filepath.Join(root, previousName)
	if err := os.Rename(stateDir, previous); err != nil {
		return applyFailure(ProvisionErrorf("cannot publish the new device (%s); "+
			"nothing was created — the existing devices are unchanged.", errText(err)), say)
	}
	if err := os.Rename(staging, stateDir); err != nil {
		publishErr := err
		if restoreErr := os.Rename(previous, stateDir); restoreErr != nil {
			message := fmt.Sprintf("cannot publish the new device (%s) and cannot "+
				"restore %s from %s (%s); the previous state is still at %s — move it "+
				"back by hand.", errText(publishErr), stateDir, previous,
				errText(restoreErr), previous)
			previous = ""
			return applyFailure(&ProvisionError{Message: message}, say)
		}
		previous = ""
		return applyFailure(ProvisionErrorf("cannot publish the new device (%s); "+
			"nothing was created — the existing devices are unchanged.", errText(publishErr)), say)
	}
	staging = ""
	if err := fsyncPath(root); err != nil {
		// The rename already made the new generation live.  Report the truth
		// ("published but not durable") and keep the previous copy: the
		// deferred cleanup must not delete the rollback generation here.
		kept := previous
		previous = ""
		return applyFailure(&NotDurableError{Message: fmt.Sprintf(
			"cannot flush %s after publishing the new device (%s); the new state "+
				"at %s is live but not durable.  The previous generation is kept "+
				"at %s; the next run removes it once the state is durable.",
			root, errText(err), stateDir, kept)}, say)
	}
	if err := removeTree(previous); err != nil {
		// The publish itself succeeded and is durable; the leftover previous
		// tree is debris the next add run will remove.  Report it rather than
		// swallowing the error.
		say(fmt.Sprintf("awg-setup: cannot remove the previous state tree %s (%s); "+
			"the new state is published and the previous state tree is left for "+
			"the next run to remove.", previous, errText(err)))
	}
	previous = ""

	say(fmt.Sprintf("awg-setup: added device %s to %s.", PyRepr(name), TunnelInterface))
	say(fmt.Sprintf("  device name     : %s", name))
	say(fmt.Sprintf("  client address  : %s", address))
	say(fmt.Sprintf("  client config   : %s", filepath.Join(stateDir, ClientFile(TunnelInterface, name))))
	say(fmt.Sprintf("  state directory : %s", stateDir))
	for _, device := range managed.Devices {
		say(fmt.Sprintf("  kept unchanged  : %s (sha256 %s…)", device.File, shortDigest(files[device.File])))
	}
	say("  server config   : one peer block appended; every earlier block unchanged")
	say(fmt.Sprintf("  state record    : %d devices", len(devices)))
	say("  the split client config carries no DNS line; import it on the device.")
	say("  nothing was started: no interface, no route, no pf(4) rule, no resolver change.")
	return ExitOK
}

// shortDigest is the first 16 hex characters, as the oracle prints them.
func shortDigest(digest string) string {
	if len(digest) <= 16 {
		return digest
	}
	return digest[:16]
}

// DisplayAddPlan prints the plan for the next device.  No host path and no key
// appears in it.
func DisplayAddPlan(state *StateRecord, devices []Device, name string, address netip.Addr) []string {
	names := make([]string, 0, len(devices))
	files := make([]string, 0, len(devices))
	for _, device := range devices {
		names = append(names, device.Name)
		files = append(files, device.File)
	}
	return []string{
		"Read-only plan for the next device (nothing is applied until you confirm):",
		fmt.Sprintf("  managed devices : %d (%s)", len(devices), strings.Join(names, ", ")),
		fmt.Sprintf("  tunnel subnet   : %s", state.Subnet),
		fmt.Sprintf("  interface       : %s", state.Interface),
		fmt.Sprintf("  device name     : %s", name),
		fmt.Sprintf("  client address  : %s", address),
		fmt.Sprintf("  client DNS      : inherited from the state: no DNS line (dns_mode=%s)", state.DNSMode),
		fmt.Sprintf("  endpoint        : %s:%d (inherited)", state.Endpoint, state.Port),
		fmt.Sprintf("  kept as is      : %s", strings.Join(files, ", ")),
		"  rewritten       : the server config (one appended peer block), the server " +
			"command script, the packet filter snippet and the generator manifest",
		fmt.Sprintf("  created         : %s and the updated state record",
			ClientFile(state.Interface, name)),
		"  keys            : a new keypair and PSK, generated into the private state directory",
		"  tunnel          : not started (phase 4)",
	}
}
