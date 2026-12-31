// SPDX-License-Identifier: ISC

package setup

// Publishing: the lock, the generator invocation, the manifest cross-check
// against the confirmed plan, and the first device's record.  Ported from
// sbin/awg-setup's provision_first_device (2123-2235), acquire_state_lock
// (2520-2557) and verify_generated_manifest (1919-1967).

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// GeneratorResult is one finished generator run.
type GeneratorResult struct {
	Stdout string
	Stderr string
	Code   int
}

// Generator runs the config generator with a fixed argv list and no shell.
// The wizard never reimplements the grammar, the key material or the DNS-less
// rule; it drives the generator and checks what it wrote.
type Generator interface {
	Run(argv []string) (GeneratorResult, error)
	// Missing reports the path a refusal has to name when the generator is
	// absent, and "" when there is nothing to say.
	Path() string
}

// StateLock is a kernel-held lock on the state root directory.  It lives on
// the directory itself, so it needs no lock file and never becomes state of
// its own; the kernel drops it when the holder exits or is killed.  Publishers
// take it exclusively; readers (--status) take it shared, so a read never
// lands between the two renames of a publish.
type StateLock struct {
	file *os.File
}

// acquireStateLock opens the root and takes the lock with flock(2).
func acquireStateLock(root string, how int, consequence string) (*StateLock, error) {
	handle, err := os.Open(root)
	if err != nil {
		return nil, ProvisionErrorf("cannot open the state directory %s (%s); %s.",
			root, errText(err), consequence)
	}
	if err := syscall.Flock(int(handle.Fd()), how|syscall.LOCK_NB); err != nil {
		handle.Close()
		return nil, &LockedError{Message: fmt.Sprintf(
			"another awg-setup run holds the state lock on %s; %s.  The lock "+
				"is released when that run exits.", root, consequence)}
	}
	return &StateLock{file: handle}, nil
}

// AcquireStateLock takes the exclusive lock or reports that another run holds it.
func AcquireStateLock(root string) (*StateLock, error) {
	return acquireStateLock(root, syscall.LOCK_EX, "nothing was applied")
}

// AcquireStateLockShared takes the shared (read) lock, the lock every read path
// uses so it never observes a publish between its two renames.  A concurrent
// exclusive holder is reported as locked, not as corrupt state.
func AcquireStateLockShared(root string) (*StateLock, error) {
	return acquireStateLock(root, syscall.LOCK_SH, "nothing was read")
}

// Release drops the lock; a nil lock is the no-op the oracle's release is.
func (l *StateLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}

// VerifyGeneratedManifest cross-checks the generator's record against the plan
// the operator confirmed.
func VerifyGeneratedManifest(manifest map[string]any, plan *Plan, endpoint netip.Addr) (map[string]any, error) {
	prefix := plan.Tunnel.Bits()
	expected := map[string]any{
		"tool":        GeneratorTool,
		"interface":   TunnelInterface,
		"listen_port": float64(plan.Port),
		"endpoint":    fmt.Sprintf("%s:%d", endpoint, plan.Port),
		"subnets":     []any{plan.Tunnel.String()},
		"allowed_ips": []any{plan.Tunnel.String()},
		"dual_stack":  false,
		"dns":         []any{},
		"dns_mode":    "none",
	}
	keys := make([]string, 0, len(expected))
	for key := range expected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !manifestEqual(manifest[key], expected[key]) {
			return nil, ProvisionErrorf("the generated manifest disagrees with the "+
				"plan (%s is %s, the plan says %s); nothing was created — no config "+
				"file and no state.", key, pyReprValue(manifest[key]), pyReprValue(expected[key]))
		}
	}
	server, _ := manifest["server"].(map[string]any)
	wantedServer := fmt.Sprintf("%s/%d", plan.Server, prefix)
	if !manifestEqual(server["address"], wantedServer) {
		return nil, ProvisionErrorf("the generated server address disagrees with "+
			"the plan (%s, the plan says %s); nothing was created — no config file "+
			"and no state.", pyReprValue(server["address"]), PyRepr(wantedServer))
	}
	peers, _ := manifest["peers"].([]any)
	if len(peers) != 1 {
		return nil, ProvisionErrorf("the generated pair has %d peers and the first "+
			"device needs exactly one; nothing was created — no config file and no "+
			"state.", len(peers))
	}
	peer, _ := peers[0].(map[string]any)
	for _, check := range []struct {
		key   string
		value string
	}{
		{"name", FirstPeer},
		{"address", fmt.Sprintf("%s/%d", plan.Client, prefix)},
		{"allowed_ip", fmt.Sprintf("%s/32", plan.Client)},
	} {
		if !manifestEqual(peer[check.key], check.value) {
			return nil, ProvisionErrorf("the generated peer disagrees with the plan "+
				"(%s is %s, the plan says %s); nothing was created — no config file "+
				"and no state.", check.key, pyReprValue(peer[check.key]), PyRepr(check.value))
		}
	}
	return manifest, nil
}

// pyReprValue renders a decoded JSON value the way Python's %r does.
func pyReprValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "None"
	case string:
		return PyRepr(typed)
	case bool:
		if typed {
			return "True"
		}
		return "False"
	case []any:
		parts := make([]string, 0, len(typed))
		for _, entry := range typed {
			parts = append(parts, pyReprValue(entry))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, PyRepr(key)+": "+pyReprValue(typed[key]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return fmt.Sprint(value)
	}
}

// ServerConfName and ClientConfName are the generated file names.
func ServerConfName() string   { return TunnelInterface + ".server.conf" }
func ClientConfName() string   { return ClientFile(TunnelInterface, FirstPeer) }
func ManifestFileName() string { return TunnelInterface + ".manifest.json" }

// FirstDeviceRecord is the schema-1 record the wizard publishes; it is never a
// secret and repeats what the operator confirmed so a later run can add a peer
// against the recorded tunnel.
func FirstDeviceRecord(plan *Plan, endpoint netip.Addr, device, directory string, names []string, manifest map[string]any) (map[string]any, error) {
	files := make(map[string]any, len(names))
	for _, name := range names {
		digest, err := FileSHA256(filepath.Join(directory, name))
		if err != nil {
			return nil, ProvisionErrorf("cannot hash %s (%s); nothing was created — "+
				"no config file and no state.", name, errText(err))
		}
		files[name] = digest
	}
	version := ""
	if text, ok := manifest["tool_version"].(string); ok {
		version = text
	}
	return map[string]any{
		"schema":            float64(StateSchemaLegacy),
		"phase":             StatePhaseLegacy,
		"interface":         TunnelInterface,
		"peer":              FirstPeer,
		"egress_device":     device,
		"endpoint":          endpoint.String(),
		"port":              float64(plan.Port),
		"subnet":            plan.Tunnel.String(),
		"server_address":    plan.Server.String(),
		"client_address":    plan.Client.String(),
		"mode":              PlanMode,
		"dns_mode":          "none",
		"tunnel_started":    false,
		"generator":         GeneratorTool,
		"generator_version": version,
		"files":             files,
	}, nil
}

// ProvisionFirstDevice publishes the first device's server side, or leaves
// nothing behind: the whole attempt is built in a staging directory inside the
// state root and published with a single rename.
func ProvisionFirstDevice(root string, plan *Plan, endpoint netip.Addr, device string,
	generator Generator, say func(string)) int {

	createdRoot := false
	var staging string
	var lock *StateLock
	cleanup := func() {
		lock.Release()
		if staging != "" {
			if info, err := os.Lstat(staging); err == nil && info.IsDir() {
				_ = removeTree(staging)
			}
		}
		if createdRoot {
			if entries, err := os.ReadDir(root); err == nil && len(entries) == 0 {
				_ = os.Remove(root)
			}
		}
	}

	prepared, created, err := PrepareStateRoot(root)
	if err != nil {
		return applyFailure(err, say)
	}
	root, createdRoot = prepared, created
	if lock, err = AcquireStateLock(root); err != nil {
		return applyFailure(err, say)
	}
	defer cleanup()

	kept, err := DiscardStaging(root, say)
	if err != nil {
		return applyFailure(err, say)
	}
	if len(kept) > 0 {
		return applyFailure(&UnsafeError{Message: fmt.Sprintf(
			"the state root %s holds entries this wizard did not write (%s); "+
				"refusing to provision into it.  Nothing was applied.",
			root, strings.Join(kept, ", "))}, say)
	}

	name, err := StagingName()
	if err != nil {
		return applyFailure(err, say)
	}
	staging = filepath.Join(root, name)
	if err := os.Mkdir(staging, 0o700); err != nil {
		return applyFailure(ProvisionErrorf("cannot create %s (%s); nothing was "+
			"created — no config file and no state.", staging, errText(err)), say)
	}
	if err := os.Chmod(staging, 0o700); err != nil {
		return applyFailure(ProvisionErrorf("cannot create %s (%s); nothing was "+
			"created — no config file and no state.", staging, errText(err)), say)
	}

	result, err := generator.Run(NewDeviceArgv(plan, endpoint, staging))
	if err != nil {
		return applyFailure(err, say)
	}
	if result.Code != 0 {
		return applyFailure(ProvisionErrorf("the config generator failed (exit %d)%s; "+
			"nothing was created — no config file and no state.  Re-run is safe.",
			result.Code, GeneratorDetail(result.Stderr)), say)
	}

	names, err := CollectPrivateFiles(staging)
	if err != nil {
		return applyFailure(err, say)
	}
	missing := make([]string, 0, 3)
	for _, required := range []string{ServerConfName(), ClientConfName(), ManifestFileName()} {
		found := false
		for _, name := range names {
			if name == required {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, required)
		}
	}
	if len(missing) > 0 {
		return applyFailure(ProvisionErrorf("the config generator did not write %s; "+
			"nothing was created — no config file and no state.  Re-run is safe.",
			strings.Join(missing, ", ")), say)
	}

	manifest, err := ReadGeneratedManifest(filepath.Join(staging, ManifestFileName()))
	if err != nil {
		return applyFailure(err, say)
	}
	if manifest, err = VerifyGeneratedManifest(manifest, plan, endpoint); err != nil {
		return applyFailure(err, say)
	}

	checked, err := generator.Run([]string{
		"check", filepath.Join(staging, ClientConfName()),
		"--manifest", filepath.Join(staging, ManifestFileName()),
	})
	if err != nil {
		return applyFailure(err, say)
	}
	if checked.Code != 0 {
		return applyFailure(ProvisionErrorf("the generated client config failed "+
			"validation (exit %d)%s; nothing was created — no config file and no "+
			"state.  Re-run is safe.", checked.Code, GeneratorDetail(checked.Stdout)), say)
	}

	record, err := FirstDeviceRecord(plan, endpoint, device, staging, names, manifest)
	if err != nil {
		return applyFailure(err, say)
	}
	if err := writeRecord(filepath.Join(staging, StateRecordPath), record); err != nil {
		return applyFailure(err, say)
	}
	for _, name := range append(append([]string{}, names...), StateRecordPath) {
		if err := fsyncPath(filepath.Join(staging, name)); err != nil {
			return applyFailure(err, say)
		}
	}
	if err := fsyncPath(staging); err != nil {
		return applyFailure(err, say)
	}

	final := filepath.Join(root, StateDirName)
	if err := os.Rename(staging, final); err != nil {
		return applyFailure(ProvisionErrorf("cannot publish %s (%s); nothing was "+
			"created — no config file and no state.", final, errText(err)), say)
	}
	staging = ""
	if err := fsyncPath(root); err != nil {
		// The rename already made the state live; the flush failed.  Saying
		// "nothing was created" here would be false, and the deferred cleanup
		// must not touch the published directory.
		return applyFailure(&NotDurableError{Message: fmt.Sprintf(
			"cannot flush %s after publishing the state directory (%s); the new "+
				"state at %s is live but not durable.  The published state is "+
				"kept; nothing was rolled back.", root, errText(err), final)}, say)
	}

	say("awg-setup: created the server-side configuration for the first device.")
	say(fmt.Sprintf("  state directory : %s (0700, root only)", final))
	say(fmt.Sprintf("  server config   : %s", filepath.Join(final, ServerConfName())))
	say(fmt.Sprintf("  client config   : %s", filepath.Join(final, ClientConfName())))
	say(fmt.Sprintf("  state record    : %s", filepath.Join(final, StateRecordPath)))
	say(fmt.Sprintf("  files written   : %d, every one mode 0600", len(names)+1))
	say("  the split client config carries no DNS line; import it on the device.")
	say("  nothing was started: no interface, no route, no pf(4) rule, no " +
		"resolver change.")
	return ExitOK
}

// writeRecord writes state.json the way the oracle does: indent 2, keys sorted,
// one trailing newline, mode 0600, created exclusively.
func writeRecord(path string, record map[string]any) error {
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return ProvisionErrorf("cannot encode the state record (%s); nothing was "+
			"created — no config file and no state.", err)
	}
	text := string(encoded) + "\n"
	if err := WritePrivateFile(path, []byte(text)); err != nil {
		return ProvisionErrorf("cannot write %s (%s); nothing was created — no "+
			"config file and no state.", path, errText(err))
	}
	return nil
}

// applyFailure maps a provisioning error to the oracle's exit code, printing it
// the way every other message of this wizard is printed.
func applyFailure(err error, say func(string)) int {
	say("awg-setup: " + err.Error())
	switch err.(type) {
	case *UnsafeError:
		return ExitUnsafeStateDir
	case *CorruptError:
		return ExitCorruptState
	case *LockedError:
		return ExitStateLocked
	case *NotDurableError:
		return ExitNotDurable
	default:
		return ExitGenFailed
	}
}

// ManagedState is what a verified state directory yields: the record, the
// generator's manifest and the facts a later device is planned against.
type ManagedState struct {
	State    *StateRecord
	Manifest map[string]any
	Devices  []Device
}

// ReadManagedState loads and verifies the state record and the generator
// manifest, then returns the devices the record describes.
func ReadManagedState(probes ProbeAdapter, stateDir string) (*ManagedState, error) {
	recordPath := filepath.Join(stateDir, StateRecordPath)
	// state.json is not exempt from the regular-file and 0600 checks the other
	// state files get.  An absent or unreadable record falls through to the
	// ReadFile path below so its message stays the oracle's.
	if info, statErr := probes.Stat(recordPath); statErr == nil && info != nil {
		if !info.Mode().IsRegular() {
			return nil, &CorruptError{Message: fmt.Sprintf(
				"%s is not a regular file; nothing was applied.", recordPath)}
		}
		if info.Mode().Perm() != 0o600 {
			return nil, &UnsafeError{Message: fmt.Sprintf(
				"state file %s is not private (mode %04o); refusing to use it.  "+
					"Nothing was applied.", recordPath, info.Mode().Perm())}
		}
	}
	text, err := probes.ReadFile(recordPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &CorruptError{Message: fmt.Sprintf(
				"the state record %s is missing; nothing was applied.", recordPath)}
		}
		return nil, &CorruptError{Message: fmt.Sprintf(
			"cannot read the state record %s (%s); nothing was applied.", recordPath, errText(err))}
	}
	var record StateRecord
	if err := json.Unmarshal([]byte(text), &record); err != nil {
		return nil, &CorruptError{Message: fmt.Sprintf(
			"the state record %s is not readable JSON (%s); nothing was applied.",
			recordPath, err)}
	}
	if err := ValidateStateRecord(&record); err != nil {
		return nil, err
	}

	entries, err := probes.ReadDir(stateDir)
	if err != nil {
		return nil, &CorruptError{Message: fmt.Sprintf(
			"cannot read the state directory %s (%s); nothing was applied.", stateDir, errText(err))}
	}
	onDisk := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if name == StateRecordPath {
			continue
		}
		info, err := probes.Stat(filepath.Join(stateDir, name))
		if err != nil || info == nil || !info.Mode().IsRegular() {
			return nil, &CorruptError{Message: fmt.Sprintf(
				"%s is not a regular file; nothing was applied.", filepath.Join(stateDir, name))}
		}
		if info.Mode().Perm() != 0o600 {
			return nil, &UnsafeError{Message: fmt.Sprintf(
				"state file %s is not private (mode %04o); refusing to use it.  "+
					"Nothing was applied.", filepath.Join(stateDir, name), info.Mode().Perm())}
		}
		onDisk = append(onDisk, name)
	}

	recorded := make([]string, 0, len(record.Files))
	for name := range record.Files {
		recorded = append(recorded, name)
	}
	sort.Strings(recorded)
	sortedDisk := append([]string{}, onDisk...)
	sort.Strings(sortedDisk)
	if !equalStringSlices(recorded, sortedDisk) {
		missing := difference(recorded, sortedDisk)
		extra := difference(sortedDisk, recorded)
		return nil, &CorruptError{Message: fmt.Sprintf(
			"the state directory does not match the state record (missing: %s; not "+
				"in the record: %s); nothing was applied.", joinOrNone(missing), joinOrNone(extra))}
	}

	for _, name := range recorded {
		digest, err := probes.SHA256File(filepath.Join(stateDir, name))
		if err != nil {
			return nil, &CorruptError{Message: fmt.Sprintf("cannot hash %s (%s); "+
				"nothing was applied.", name, errText(err))}
		}
		if digest != record.Files[name] {
			return nil, &CorruptError{Message: fmt.Sprintf(
				"the hash of %s does not match the state record — the file was "+
					"changed after it was published; nothing was applied.", name)}
		}
	}

	manifestName := TunnelInterface + ".manifest.json"
	if _, ok := record.Files[manifestName]; !ok {
		return nil, &CorruptError{Message: "the generator manifest is not recorded in " +
			"the state; nothing was applied."}
	}
	manifestText, err := probes.ReadFile(filepath.Join(stateDir, manifestName))
	if err != nil {
		return nil, &CorruptError{Message: fmt.Sprintf("the generator manifest %s is "+
			"not readable JSON (%s); nothing was applied.",
			filepath.Join(stateDir, manifestName), errText(err))}
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(manifestText), &manifest); err != nil {
		return nil, &CorruptError{Message: fmt.Sprintf("the generator manifest %s is "+
			"not readable JSON (%s); nothing was applied.",
			filepath.Join(stateDir, manifestName), err)}
	}

	devices := record.Devices
	if record.Schema != StateSchema || len(devices) == 0 {
		devices = []Device{{
			Name:    record.Peer,
			Address: record.ClientAddress,
			File:    ClientFile(record.Interface, record.Peer),
		}}
	}
	if err := CrossCheckManifest(&record, devices, manifest); err != nil {
		return nil, err
	}
	return &ManagedState{State: &record, Manifest: manifest, Devices: devices}, nil
}

func equalStringSlices(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func difference(left, right []string) []string {
	present := make(map[string]bool, len(right))
	for _, value := range right {
		present[value] = true
	}
	out := make([]string, 0, len(left))
	for _, value := range left {
		if !present[value] {
			out = append(out, value)
		}
	}
	return out
}

func joinOrNone(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}
