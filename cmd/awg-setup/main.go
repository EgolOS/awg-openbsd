// Package main is the awg-setup command.
// Stage S3a-corr: hand-rolled dispatch matching Python main(argv) exactly.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"strings"
	"syscall"

	"github.com/EgolOS/awg-openbsd/internal/setup"
)

const (
	versionBanner = "awg-setup -- first-device wizard for AmneziaWG on OpenBSD (IPv4 split). (go)"
	usageText     = `usage: awg-setup [--endpoint IPv4] [--device IFACE] [--name DEVICE]
                 [--detect-public-ip] [--status] [--help]

First-device wizard for AmneziaWG on OpenBSD (IPv4 split), run as root.  With
no arguments the endpoint and the egress device are asked interactively; both
are validated.  A plan is printed and confirmed once (default: no).  Nothing
on the host changes either way -- no route, interface, pf(4) rule, resolver or
hostname file.  On acceptance the wizard creates the server config, the first
client config and the managed state under /var/db/awg-setup (directory
0700, files 0600) and starts no tunnel.

An empty answer at either question means "detect it": the endpoint is the
default egress interface's only globally routable IPv4 address, and the egress
device is the single interface the IPv4 default route leaves through.  A host
whose egress address is private or CGNAT cannot learn its public IPv4 address
from its interfaces, so it is asked for --endpoint instead.  With
--detect-public-ip, an empty endpoint answer may fall back to one HTTPS echo
request (see below).  Without that flag detection reads only the read-only
probes below: it makes no network call and runs no new command.

When that managed state already exists the wizard adds a device instead: the
tunnel (subnet, port, endpoint, split/no-DNS choice) is inherited from the
record, the next free address is allocated, and one confirmation appends one
client config and one server-side peer block.  Every existing device config
stays byte-identical.  --name may supply the new device name; otherwise it is
asked for.  --endpoint and --device are not accepted here: they are fixed by
the managed state.  Before anything is offered or published the add path
re-verifies that the installer still proves AmneziaWG installed; if it does
not, the wizard refuses with exit 3, names the state directory and leaves it
untouched.

--status prints the managed devices, the tunnel subnet, whether the tunnel
interface is up and, if it is, each device's last handshake age.  It takes no
confirmation, needs no TTY, changes nothing and prints no key material.

  --endpoint IPv4  AWG server address; an explicit unicast IPv4 literal,
                   never guessed and never resolved
  --device IFACE   egress interface that owns the single IPv4 default route
  --name DEVICE    name of the device to add (existing managed state only)
  --detect-public-ip
                   on an empty endpoint answer, when the only egress IPv4
                   address is not globally routable, learn the public IPv4
                   address from one HTTPS GET to api4.ipify.org (fixed host,
                   IPv4 only, 2-second total limit, no redirects, proxy,
                   retry or fallback); failure exits 2 before any write
  --status         read-only status of the managed tunnel and its devices
  --help           print this text and exit

exit codes: 0 plan shown and first-device state created, 1 cancelled,
            2 usage / no TTY / not root,
            3 not installed (including a verified rollback, or a rolled-back
              host whose managed state is still present), 4 reboot required,
            5 inconsistent state, 6 unsupported routing domain or egress,
            7 existing AWG state (unmanaged, or already provisioned here),
            8 generation or validation failed and nothing was created,
            9 duplicate device name, 10 tunnel subnet exhausted,
            11 another invocation holds the state lock,
            12 corrupt or hand-edited managed state,
            13 unsafe managed state directory (owner, mode or symlink),
            14 --status found no managed state,
            15 published, but the state root could not be flushed to disk:
               the new state is live and the previous copy is kept,
            16 --status found an interrupted publish needing recovery
`
)

const (
	exitOK                 = 0
	exitCancelled          = 1
	exitUsage              = 2
	exitNotInstalled       = 3
	exitRebootRequired     = 4
	exitInconsistent       = 5
	exitUnsupported        = 6
	exitExistingState      = 7
	exitGenFailed          = 8
	exitDupName            = 9
	exitSubnetExhausted    = 10
	exitStateLocked        = 11
	exitCorruptState       = 12
	exitUnsafeStateDir     = 13
	exitNoManagedState     = 14
	exitNotDurable         = 15
	exitInterruptedPublish = 16
)

type parsedArgs struct {
	endpoint       string
	device         string
	name           string
	nameSet        bool
	status         bool
	detectPublicIP bool
}

func main() {
	os.Exit(run(os.Args[1:]))
}

// run implements the exact Python main(argv) semantics:
// - --version: strictly additive, not in usage, prints to stdout, exit 0
// - -h/--help anywhere in argv: prints usage to stdout, exit 0
// - unknown flag: print error to stderr + usage, exit 2
// - non-flag args: print error to stderr + usage, exit 2
func run(argv []string) int {
	// --version: strictly additive, not in usage, prints to stdout, exit 0.
	if len(argv) == 1 && argv[0] == "--version" {
		fmt.Println(versionBanner)
		return exitOK
	}

	// -h / --help anywhere -> print usage to stdout, exit 0
	for _, arg := range argv {
		if arg == "-h" || arg == "--help" {
			fmt.Print(usageText)
			return exitOK
		}
	}

	// Parse the five options exactly as the oracle does
	args, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
		fmt.Fprint(os.Stdout, usageText)
		return exitUsage
	}

	// Create the probe adapter through the seam: a test supplies a fake host,
	// the command uses the real one.
	probes := newProbes()

	// Privilege is a precondition: the wizard publishes root-owned tunnel
	// state. Checked before anything is read, and never satisfied by a
	// command-line flag.
	euid := probes.EUID()
	if euid != 0 {
		if args.status {
			fmt.Fprintf(os.Stdout, "awg-setup: the managed state is root-only, so --status must run as root (euid %d); nothing was read.\n", euid)
			return exitUsage
		}
		fmt.Fprintf(os.Stdout, "awg-setup: this wizard creates root-owned tunnel configuration and must run as root (euid %d); nothing was applied.\n", euid)
		return exitUsage
	}

	// The status view is read-only: no confirmation, no TTY, no writes.
	if args.status {
		return runStatus(probes)
	}

	// Check if managed state exists (add-device path)
	hasManagedState := managedStatePresent(probes, setup.StateRoot)

	if hasManagedState {
		// Add-device path.  The state record is not evidence that the tunnel
		// exists: the installer classification is authoritative, so it runs
		// before the add path may offer, allocate or publish anything, and a
		// host that no longer proves AmneziaWG installed is refused with the
		// stale-state line instead of being offered a device.
		classification, err := setup.ClassifyInstaller(probes)
		if err != nil {
			fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: %s\n", err)
			return exitInconsistent
		}
		for _, line := range classification.Lines {
			fmt.Fprintf(os.Stdout, "%s\n", line)
		}
		if classification.Verdict == setup.InstallerRefuse {
			return classification.Code
		}
		if classification.Verdict == setup.InstallerStock {
			fmt.Fprintf(os.Stdout, "%s\n", setup.StaleStateLine(setup.StateRoot))
			return classification.Code
		}
		return runAddDevice(probes, args.name, args.nameSet, args.endpoint, args.device, args.detectPublicIP)
	}

	// First-device path: validate --endpoint and --device
	return runFirstDevice(probes, args.endpoint, args.device, args.name, args.nameSet, args.detectPublicIP)
}

// parseArgs parses the five options exactly as the Python oracle does.
// Supports --opt value and --opt=value forms, repeated options are errors,
// unknown options are errors, positional args are errors.
func parseArgs(argv []string) (parsedArgs, error) {
	var args parsedArgs
	index := 0
	for index < len(argv) {
		arg := argv[index]
		if arg == "--endpoint" || arg == "--device" || arg == "--name" {
			if index+1 >= len(argv) {
				return args, fmt.Errorf("%s requires a value", arg)
			}
			value := argv[index+1]
			index += 2
			switch arg {
			case "--endpoint":
				if args.endpoint != "" {
					return args, fmt.Errorf("--endpoint given twice")
				}
				args.endpoint = value
			case "--device":
				if args.device != "" {
					return args, fmt.Errorf("--device given twice")
				}
				args.device = value
			case "--name":
				if args.nameSet {
					return args, fmt.Errorf("--name given twice")
				}
				args.name = value
				args.nameSet = true
			}
		} else if strings.HasPrefix(arg, "--endpoint=") {
			if args.endpoint != "" {
				return args, fmt.Errorf("--endpoint given twice")
			}
			args.endpoint = strings.TrimPrefix(arg, "--endpoint=")
			index++
		} else if strings.HasPrefix(arg, "--device=") {
			if args.device != "" {
				return args, fmt.Errorf("--device given twice")
			}
			args.device = strings.TrimPrefix(arg, "--device=")
			index++
		} else if strings.HasPrefix(arg, "--name=") {
			if args.nameSet {
				return args, fmt.Errorf("--name given twice")
			}
			args.name = strings.TrimPrefix(arg, "--name=")
			args.nameSet = true
			index++
		} else if arg == "--detect-public-ip" {
			if args.detectPublicIP {
				return args, fmt.Errorf("--detect-public-ip given twice")
			}
			args.detectPublicIP = true
			index++
		} else if arg == "--status" {
			if args.status {
				return args, fmt.Errorf("--status given twice")
			}
			args.status = true
			index++
		} else {
			return args, fmt.Errorf("unexpected argument: '%s'", arg)
		}
	}

	if args.status && (args.endpoint != "" || args.device != "" || args.name != "" || args.detectPublicIP) {
		return args, fmt.Errorf("--status reports the managed state and takes no other argument")
	}
	if args.detectPublicIP && args.endpoint != "" {
		return args, fmt.Errorf("--detect-public-ip and --endpoint cannot be combined")
	}

	return args, nil
}

// runStatus implements the --status command: read-only status of the managed tunnel.
func runStatus(probes setup.ProbeAdapter) int {
	ctx := context.Background()
	stateDir := setup.StateRoot + "/" + setup.StateDirName

	// Read paths take the shared state lock so a publish is never observed
	// between its two renames.  No state root means no managed state and no
	// lock to take (--status must remain read-only and create nothing).
	if info, err := probes.Stat(setup.StateRoot); err == nil && info != nil {
		lock, err := setup.AcquireStateLockShared(setup.StateRoot)
		if err != nil {
			fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
			var locked *setup.LockedError
			if errors.As(err, &locked) {
				return exitStateLocked
			}
			return exitGenFailed
		}
		defer lock.Release()
	}

	// A `.previous.` tree is the fingerprint of an interrupted publish: either
	// the old tree was parked and the new one never landed, or the new tree is
	// live and the old one was never removed.  Report that state by name
	// instead of a bare corrupt/unsafe verdict.
	if previous := interruptedPublishLeftovers(probes, setup.StateRoot); len(previous) > 0 {
		names := strings.Join(previous, ", ")
		if info, err := probes.Stat(stateDir); err == nil && info != nil && info.IsDir() {
			fmt.Fprintf(os.Stdout, "awg-setup: an interrupted publish left the previous state tree %s behind; the live state at %s is intact but the publish did not finish cleaning up.  Run awg-setup to add a device and remove the leftover; nothing was applied.\n", names, stateDir)
		} else {
			fmt.Fprintf(os.Stdout, "awg-setup: an interrupted publish left the previous state tree %s; the live state directory %s is missing.  Run awg-setup to add a device and restore it; nothing was read.\n", names, stateDir)
		}
		return exitInterruptedPublish
	}

	// Check if managed state exists (pass StateRoot, managedStatePresent appends StateDirName)
	if !managedStatePresent(probes, setup.StateRoot) {
		fmt.Fprintf(os.Stdout, "awg-setup: no managed state at %s; nothing to report.  Run awg-setup with an endpoint and an egress device to create the first device.\n", stateDir)
		return exitNoManagedState
	}

	// Check state root and state directory are private
	if err := checkPrivateStateDir(probes, setup.StateRoot, "state root"); err != nil {
		fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
		return exitUnsafeStateDir
	}
	if err := checkPrivateStateDir(probes, stateDir, "managed state directory"); err != nil {
		fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
		return exitUnsafeStateDir
	}

	// Read and verify managed state
	managed, err := readManagedState(probes, stateDir)
	if err != nil {
		// The oracle's except clauses: StateUnsafe → 13, StateCorrupt → 12,
		// ProvisionError (everything read/manifest related) → 8.
		var unsafe *setup.UnsafeError
		var corrupt *setup.CorruptError
		switch {
		case errors.As(err, &unsafe):
			fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
			return exitUnsafeStateDir
		case errors.As(err, &corrupt):
			fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
			return exitCorruptState
		default:
			fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
			return exitGenFailed
		}
	}

	// Get interface list
	interfaces, err := getInterfaces(ctx, probes)
	if err != nil {
		fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: cannot read the interface list (%s)\n", err)
		return exitInconsistent
	}

	// Check tunnel interface status
	var iface *setup.IfaceStatus
	absence := ""
	if !contains(interfaces, setup.TunnelInterface) {
		absence = "no such interface"
	} else {
		iface, err = getIfaceStatus(ctx, probes)
		if err != nil {
			fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: the interface %s exists but its state cannot be read (%s)\n", setup.TunnelInterface, err)
			return exitInconsistent
		}
	}

	// Print status report
	lines := setup.StatusReport(managed.State, managed.Devices, iface, absence)
	for _, line := range lines {
		fmt.Println(line)
	}
	return exitOK
}

// interruptedPublishLeftovers lists the `.previous.` trees a publish that
// stopped between its renames (or before removing the old generation) left
// in the state root.  An unreadable or absent root has none.
func interruptedPublishLeftovers(probes setup.ProbeAdapter, root string) []string {
	entries, err := probes.ReadDir(root)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), setup.PreviousPrefix) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// managedStatePresent returns true when this wizard has published state under root.
func managedStatePresent(probes setup.ProbeAdapter, root string) bool {
	stateDir := root + "/" + setup.StateDirName
	info, err := probes.Stat(stateDir)
	if err == nil && info != nil && info.IsDir() {
		return true
	}
	entries, err := probes.ReadDir(root)
	if err != nil {
		// An absent root has no state (the oracle's state_root_entries returns
		// nothing for ENOENT); only a root that exists and cannot be inspected
		// counts as present, and then the add/status paths refuse it by name.
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		return true
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), setup.PreviousPrefix) {
			return true
		}
	}
	return false
}

// checkPrivateStateDir refuses a state path that is not this user's private directory.
func checkPrivateStateDir(probes setup.ProbeAdapter, path, what string) error {
	info, err := probes.Stat(path)
	if err != nil {
		return &setup.UnsafeError{Message: fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	if info == nil {
		return &setup.UnsafeError{Message: fmt.Sprintf("%s %s is missing; nothing was applied.", what, path)}
	}
	problem := setup.StateDirProblem(info.Mode(), int(info.Sys().(*syscall.Stat_t).Uid), probes.EUID())
	if problem != "" {
		return &setup.UnsafeError{Message: fmt.Sprintf("%s %s %s; refusing to use it.  Nothing was applied.", what, path, problem)}
	}
	return nil
}

// readManagedState loads and verifies the state record and the generator manifest.
func readManagedState(probes setup.ProbeAdapter, stateDir string) (*managedState, error) {
	recordPath := stateDir + "/" + setup.StateRecordPath
	// state.json gets the same regular-file and 0600 checks as every other
	// state file.  An absent or unreadable record falls through to ReadFile so
	// its "cannot read the state record" message is preserved.
	if info, statErr := probes.Stat(recordPath); statErr == nil && info != nil {
		if !info.Mode().IsRegular() {
			return nil, &setup.CorruptError{Message: fmt.Sprintf("%s is not a regular file", setup.StateRecordPath)}
		}
		if info.Mode().Perm() != 0o600 {
			return nil, &setup.UnsafeError{Message: fmt.Sprintf("state file %s is not private (mode %04o); refusing to use it.  Nothing was applied.", setup.StateRecordPath, info.Mode().Perm())}
		}
	}
	data, err := probes.ReadFile(recordPath)
	if err != nil {
		return nil, &setup.CorruptError{Message: fmt.Sprintf("cannot read the state record %s (%v)", recordPath, err)}
	}
	var rec setup.StateRecord
	if err := json.Unmarshal([]byte(data), &rec); err != nil {
		return nil, &setup.CorruptError{Message: fmt.Sprintf("the state record %s is not readable JSON (%v)", recordPath, err)}
	}
	if err := setup.ValidateStateRecord(&rec); err != nil {
		return nil, err
	}

	// Verify state directory contents match record
	entries, err := probes.ReadDir(stateDir)
	if err != nil {
		return nil, &setup.CorruptError{Message: fmt.Sprintf("cannot read the state directory %s (%v)", stateDir, err)}
	}
	onDisk := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if name == setup.StateRecordPath {
			continue
		}
		info, err := probes.Stat(stateDir + "/" + name)
		if err != nil || !info.Mode().IsRegular() {
			return nil, &setup.CorruptError{Message: fmt.Sprintf("%s is not a regular file", name)}
		}
		if info.Mode().Perm() != 0o600 {
			return nil, &setup.UnsafeError{Message: fmt.Sprintf("state file %s is not private (mode %04o); refusing to use it.  Nothing was applied.", name, info.Mode().Perm())}
		}
		onDisk[name] = true
	}

	recordFiles := make(map[string]bool)
	for name := range rec.Files {
		recordFiles[name] = true
	}

	// Check files match
	if len(recordFiles) != len(onDisk) {
		return nil, &setup.CorruptError{Message: fmt.Sprintf("the state directory does not match the state record (missing: %s; not in the record: %s)", diffKeys(recordFiles, onDisk), diffKeys(onDisk, recordFiles))}
	}
	for name := range recordFiles {
		if !onDisk[name] {
			return nil, &setup.CorruptError{Message: fmt.Sprintf("the state directory does not match the state record (missing: %s; not in the record: %s)", name, diffKeys(onDisk, recordFiles))}
		}
	}

	// Verify file hashes
	for name, expectedHash := range rec.Files {
		hash, err := probes.SHA256File(stateDir + "/" + name)
		if err != nil {
			return nil, &setup.CorruptError{Message: fmt.Sprintf("cannot hash %s (%v)", name, err)}
		}
		if hash != expectedHash {
			return nil, &setup.CorruptError{Message: fmt.Sprintf("the hash of %s does not match the state record — the file was changed after it was published", name)}
		}
	}

	manifestName := setup.TunnelInterface + ".manifest.json"
	if _, recorded := rec.Files[manifestName]; !recorded {
		return nil, &setup.CorruptError{Message: "the generator manifest is not recorded in the state; nothing was applied."}
	}
	manifestPath := stateDir + "/" + manifestName
	manifestData, err := probes.ReadFile(manifestPath)
	if err != nil {
		return nil, &setup.CorruptError{Message: fmt.Sprintf("the generator manifest %s is not readable JSON (%v); nothing was applied.", manifestPath, err)}
	}
	var manifest map[string]interface{}
	if err := json.Unmarshal([]byte(manifestData), &manifest); err != nil {
		return nil, &setup.CorruptError{Message: fmt.Sprintf("the generator manifest %s is not readable JSON (%v); nothing was applied.", manifestPath, err)}
	}

	// Build devices list
	var devices []setup.Device
	if rec.Schema == setup.StateSchema {
		devices = rec.Devices
	} else {
		devices = []setup.Device{{Name: rec.Peer, Address: rec.ClientAddress, File: setup.ClientFile(rec.Interface, rec.Peer)}}
	}

	// The record is only half of the truth: the generator's own manifest has to
	// agree with it field by field, or a file was swapped after the publish and
	// the state is corrupt, never something to plan against.
	if err := setup.CrossCheckManifest(&rec, devices, manifest); err != nil {
		return nil, err
	}

	return &managedState{
		State:    &rec,
		Manifest: manifest,
		Devices:  devices,
	}, nil
}

type managedState struct {
	State    *setup.StateRecord
	Manifest map[string]interface{}
	Devices  []setup.Device
}

// getInterfaces returns the list of interface names from netstat -in.
func getInterfaces(ctx context.Context, probes setup.ProbeAdapter) ([]string, error) {
	stdout, _, _, err := probes.Run(ctx, setup.ProbeIfaces)
	if err != nil {
		return nil, err
	}
	return setup.ParseInterfaces(stdout)
}

// getIfaceStatus returns the parsed ifconfig awg0 output.
func getIfaceStatus(ctx context.Context, probes setup.ProbeAdapter) (*setup.IfaceStatus, error) {
	stdout, _, _, err := probes.Run(ctx, setup.ProbeAwgIface)
	if err != nil {
		return nil, err
	}
	return setup.ParseInterfaceStatus(stdout, setup.TunnelInterface)
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func diffKeys(a, b map[string]bool) string {
	var diff []string
	for k := range a {
		if !b[k] {
			diff = append(diff, k)
		}
	}
	if len(diff) == 0 {
		return "none"
	}
	return strings.Join(diff, ", ")
}

// runFirstDevice handles the first-device wizard path.
func runFirstDevice(probes setup.ProbeAdapter, endpointArg, deviceArg, nameArg string, nameSet bool, detectPublicIP bool) int {
	ctx := context.Background()

	// The oracle's order matters: option sources, then the TTY refusal, then the
	// prompts, then classification, then the probes. Two reviews caught this
	// function going straight to the probes, which dropped the --device source
	// from the plan line, skipped the installer classification entirely and made
	// the wizard speak into a non-TTY session.
	if nameSet {
		fmt.Fprintf(os.Stdout, "awg-setup: --name names an additional device and needs existing "+
			"managed state; there is none at %s; nothing was applied.\n",
			setup.StateRoot+"/"+setup.StateDirName)
		return exitUsage
	}

	var endpointSource, egressSource string
	if endpointArg != "" {
		endpointSource = "operator-supplied (--endpoint)"
	}
	if deviceArg != "" {
		egressSource = "operator-supplied (--device)"
	}

	if !probes.IsTTY() {
		fmt.Fprintf(os.Stdout, "awg-setup: this planner requires a TTY for its confirmation; "+
			"refusing to plan from a non-interactive session\n")
		return exitUsage
	}

	detectEndpoint, detectDevice := false, false
	if endpointArg == "" {
		fmt.Fprintf(os.Stdout, "Endpoint IPv4 address: ")
		raw, ok := probes.ReadLine()
		if !ok {
			fmt.Fprintf(os.Stdout, "\nawg-setup: cancelled (end of input); nothing was applied.\n")
			return exitCancelled
		}
		if strings.TrimSpace(raw) == "" {
			detectEndpoint = true
		} else {
			endpointArg = raw
		}
	}
	if deviceArg == "" {
		fmt.Fprintf(os.Stdout, "Egress device: ")
		raw, ok := probes.ReadLine()
		if !ok {
			fmt.Fprintf(os.Stdout, "\nawg-setup: cancelled (end of input); nothing was applied.\n")
			return exitCancelled
		}
		if strings.TrimSpace(raw) == "" {
			detectDevice = true
		} else {
			deviceArg = raw
		}
	}

	// A typed answer is validated at the prompt, before any probe; only an empty
	// answer is deferred to the host facts.
	var endpoint netip.Addr
	if !detectEndpoint {
		ep, err := setup.ValidateEndpoint(endpointArg)
		if err != nil {
			fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
			return exitUsage
		}
		endpoint = ep
		if endpointSource == "" {
			endpointSource = "operator-supplied (answer)"
		}
	}
	device := ""
	if !detectDevice {
		dev, err := setup.ValidateDevice(deviceArg)
		if err != nil {
			fmt.Fprintf(os.Stdout, "awg-setup: %s\n", err)
			return exitUsage
		}
		device = dev
		if egressSource == "" {
			egressSource = "operator-supplied (answer)"
		}
	}

	// One read-only classification, printed exactly as the oracle prints it.
	classification, err := setup.ClassifyInstaller(probes)
	if err != nil {
		fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: %s\n", err)
		return exitInconsistent
	}
	for _, line := range classification.Lines {
		fmt.Fprintf(os.Stdout, "%s\n", line)
	}
	if classification.Verdict != setup.InstallerInstalled {
		return classification.Code
	}

	// The read-only probes run in the oracle's order: the interface table first
	// (interfaces, their IPv4 addresses and the unmanaged-state check), then the
	// routing-domain context, then the route and UDP tables.  A host whose
	// netstat row cannot be parsed answers before any other table is read, which
	// is what the oracle's single try block does.
	ifacesText, _, _, err := probes.Run(ctx, setup.ProbeIfaces)
	if err != nil {
		return probeRefusal(err)
	}
	interfaces, err := setup.ParseInterfaces(ifacesText)
	if err != nil {
		return probeRefusal(err)
	}
	ifaceAddrs, err := setup.ParseIPv4InterfaceAddresses(ifacesText)
	if err != nil {
		return probeRefusal(err)
	}
	if existing := setup.ExistingAWGState(probes, interfaces); len(existing) > 0 {
		fmt.Fprintf(os.Stdout, "awg-setup: existing unmanaged AWG state (%s); refusing to plan over it.\n",
			strings.Join(existing, "; "))
		return exitExistingState
	}

	rtableText, _, _, err := probes.Run(ctx, setup.ProbeRtable)
	if err != nil {
		return probeRefusal(err)
	}
	domainsText, _, _, err := probes.Run(ctx, setup.ProbeDomains)
	if err != nil {
		return probeRefusal(err)
	}
	if _, _, err := setup.ParseRoutingContext(rtableText, domainsText); err != nil {
		fmt.Fprintf(os.Stdout, "awg-setup: unsupported routing domain/table: %s; only the default "+
			"domain/table %d is supported, and the context could not be verified\n",
			err, setup.SupportedTable)
		return exitUnsupported
	}

	routesText, _, _, err := probes.Run(ctx, setup.ProbeRoutes)
	if err != nil {
		return probeRefusal(err)
	}
	routes, err := setup.ParseIPv4Routes(routesText)
	if err != nil {
		return outputRefusal(err)
	}

	udpText, _, _, err := probes.Run(ctx, setup.ProbeUDP)
	if err != nil {
		return probeRefusal(err)
	}
	ports, err := setup.ParseUDPPorts(udpText)
	if err != nil {
		return outputRefusal(err)
	}

	// A typed device that the host does not carry is a usage error and runs no
	// detection.
	if device != "" {
		found := false
		for _, name := range interfaces {
			if name == device {
				found = true
				break
			}
		}
		if !found {
			fmt.Fprintf(os.Stdout, "awg-setup: device %s is not in this host's interface list\n", setup.PyRepr(device))
			return exitUsage
		}
	}

	// Resolve egress (always validate, even with --device). The detected source
	// must not overwrite an operator-supplied one.
	egressDevice, detected, err := setup.ResolveEgress(routes, interfaces, device)
	if err != nil {
		var detErr *setup.DetectionRefusalError
		if errors.As(err, &detErr) {
			fmt.Fprintf(os.Stdout, "%s\n", detErr.Message)
			return detErr.Code
		}
		fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: cannot resolve egress (%s)\n", err)
		return exitInconsistent
	}
	if egressSource == "" {
		egressSource = detected
	}

	// Egress addresses
	addrs, err := setup.EgressAddresses(ifaceAddrs, egressDevice)
	if err != nil {
		var detErr *setup.DetectionRefusalError
		if errors.As(err, &detErr) {
			fmt.Fprintf(os.Stdout, "%s\n", detErr.Message)
			return detErr.Code
		}
		fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: cannot get egress addresses (%s)\n", err)
		return exitInconsistent
	}

	// Derive endpoint
	if endpointArg == "" {
		ep, src, err := setup.DeriveEndpoint(addrs, egressDevice)
		if err != nil {
			var detErr *setup.DetectionRefusalError
			if errors.As(err, &detErr) {
				// KI-25 opt-in fallback: only the single non-global IPv4
				// address case can use the HTTPS echo.  Multiple addresses,
				// no address and link-local-only terms keep their old
				// refusals and make no network call.
				if detectPublicIP && len(addrs) == 1 && !setup.IsGlobalEndpoint(addrs[0]) {
					public, echoErr := publicIPFetch(ctx)
					if echoErr == nil && (!public.Is4() || !setup.IsGlobalEndpoint(public)) {
						echoErr = publicIPFailuref("response is not a single globally routable IPv4 address")
					}
					if echoErr != nil {
						fmt.Fprintf(os.Stdout, "awg-setup: cannot detect the public IPv4 endpoint: the only IPv4 address on %s is %s, which is not globally routable, and the HTTPS echo request to %s failed (%s); pass --endpoint with the public address, or type it at the prompt.\n",
							egressDevice, addrs[0], publicIPServiceURL, echoErr)
						return exitUsage
					}
					endpoint = public
					endpointSource = publicIPSource
				} else {
					fmt.Fprintf(os.Stdout, "%s\n", detErr.Message)
					return detErr.Code
				}
			} else {
				fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: cannot derive endpoint (%s)\n", err)
				return exitInconsistent
			}
		} else {
			endpoint = ep
			endpointSource = src
		}
	}
	// No extra gate here: the oracle's validate_endpoint refuses unspecified,
	// loopback, multicast, link-local and reserved literals, and accepts every
	// other explicit IPv4 — including a private endpoint, which is a legitimate
	// address on a private network.  A second "is it global" test refused
	// 203.0.113.10 and would have refused 10.66.0.1 too.

	// Select plan
	plan, err := setup.SelectPlan(routes, ports, endpoint)
	if err != nil {
		// The oracle answers a PlanError with "unsupported routing domain: ..."
		// and EXIT_UNSUPPORTED (6), not with the generation-failure code: the
		// candidate space is exhausted, nothing was generated, and the operator's
		// next move is to change the routing domain, not to re-run the generator.
		var planErr *setup.PlanError
		if errors.As(err, &planErr) {
			fmt.Fprintf(os.Stdout, "awg-setup: unsupported routing domain: %s\n", planErr.Message)
			return exitUnsupported
		}
		fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: cannot select plan (%s)\n", err)
		return exitInconsistent
	}

	// Render and print plan
	reasoning := &setup.PlanReasoning{
		EgressDevice:   egressDevice,
		EgressSource:   egressSource,
		EndpointSource: endpointSource,
	}
	fmt.Print(setup.RenderPlan(plan, reasoning, endpointSource, egressDevice, egressSource))
	fmt.Fprintf(os.Stdout, "\n")
	fmt.Fprintf(os.Stdout, "On confirmation this wizard writes, under %s:\n",
		setup.StateRoot+"/"+setup.StateDirName)
	fmt.Fprintf(os.Stdout, "  the server config, the first client config and the managed state record.\n")
	fmt.Fprintf(os.Stdout, "Nothing is started: no interface, no route, no pf(4) rule, no resolver change.\n")
	fmt.Fprintf(os.Stdout, "\n")
	fmt.Fprintf(os.Stdout, "Create these files? [y/N] ")
	answer, ok := probes.ReadLine()
	if !ok {
		fmt.Fprintf(os.Stdout, "\nawg-setup: cancelled (end of input); nothing was applied.\n")
		return exitCancelled
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
	default:
		fmt.Fprintf(os.Stdout, "awg-setup: cancelled; nothing was applied.\n")
		return exitCancelled
	}
	return setup.ProvisionFirstDevice(setup.StateRoot, plan, endpoint, egressDevice,
		newGenerator(), sayStdout)
}

// runAddDevice plans the next device and, on one confirmation, publishes it.
// The endpoint, the egress device and the split/no-DNS choice are inherited
// from the managed state and cannot be re-decided from the command line.
func runAddDevice(probes setup.ProbeAdapter, nameArg string, nameSet bool, endpointArg, deviceArg string, detectPublicIP bool) int {
	stateDir := setup.StateRoot + "/" + setup.StateDirName
	say := sayStdout

	if detectPublicIP {
		say(fmt.Sprintf("awg-setup: --detect-public-ip applies only when creating the first device; the endpoint is fixed by the managed state in %s and is not re-decided when a device is added; nothing was applied.", stateDir))
		return exitUsage
	}

	// The endpoint and the egress device are inherited from the record; passing
	// them is a usage error, checked before anything is read or locked, exactly
	// as the oracle's add_device does.
	if endpointArg != "" || deviceArg != "" {
		say(fmt.Sprintf("awg-setup: the endpoint and the egress device are fixed by the managed state in %s and are not re-decided when a device is added; nothing was applied.", stateDir))
		return exitUsage
	}

	if err := checkPrivateStateDir(probes, setup.StateRoot, "state root"); err != nil {
		say("awg-setup: " + err.Error())
		return exitUnsafeStateDir
	}
	if !probes.IsTTY() {
		say("awg-setup: adding a device requires a TTY for its confirmation; " +
			"refusing to plan from a non-interactive session")
		return exitUsage
	}
	lock, err := setup.AcquireStateLock(setup.StateRoot)
	if err != nil {
		return stateFailure(err)
	}
	defer lock.Release()

	if err := setup.RecoverPreviousPublish(setup.StateRoot, stateDir, say); err != nil {
		return stateFailure(err)
	}
	if err := checkPrivateStateDir(probes, stateDir, "managed state directory"); err != nil {
		say("awg-setup: " + err.Error())
		return exitUnsafeStateDir
	}
	managed, err := setup.ReadManagedState(probes, stateDir)
	if err != nil {
		return stateFailure(err)
	}

	name := nameArg
	if !nameSet {
		fmt.Fprintf(os.Stdout, "Device name: ")
		answer, ok := probes.ReadLine()
		if !ok {
			fmt.Fprintf(os.Stdout, "\nawg-setup: cancelled (end of input); nothing was applied.\n")
			return exitCancelled
		}
		name = answer
	}
	valid, err := setup.ValidateDevice(name)
	if err != nil {
		say("awg-setup: " + err.Error())
		return exitUsage
	}
	name = valid
	existing := make([]string, 0, len(managed.Devices))
	for _, device := range managed.Devices {
		if device.Name == name {
			for _, entry := range managed.Devices {
				existing = append(existing, entry.Name)
			}
			say(fmt.Sprintf("awg-setup: device %s already exists in the managed state "+
				"(%s); nothing was applied.", setup.PyRepr(name), strings.Join(existing, ", ")))
			return exitDupName
		}
	}

	tunnel, err := netip.ParsePrefix(managed.State.Subnet)
	if err != nil {
		say(fmt.Sprintf("awg-setup: inconsistent state: cannot read the tunnel subnet (%s)", err))
		return exitInconsistent
	}
	claimed := make([]string, 0, len(managed.Devices)+1)
	claimed = append(claimed, managed.State.ServerAddress)
	for _, device := range managed.Devices {
		claimed = append(claimed, device.Address)
	}
	excluded := make([]string, 0, 2)
	if manifestExcluded, ok := managed.Manifest["excluded"].([]any); ok {
		for _, entry := range manifestExcluded {
			if text, ok := entry.(string); ok {
				excluded = append(excluded, text)
			}
		}
	}
	address := setup.NextFreeAddress(tunnel, claimed, excluded)
	if address == nil {
		say(fmt.Sprintf("awg-setup: no free address left in the tunnel subnet %s; %d "+
			"devices already claim every usable host; nothing was applied.",
			tunnel, len(managed.Devices)))
		return exitSubnetExhausted
	}

	for _, line := range setup.DisplayAddPlan(managed.State, managed.Devices, name, *address) {
		say(line)
	}
	say("")
	say(fmt.Sprintf("On confirmation this wizard writes, under %s:", stateDir))
	say(fmt.Sprintf("  %s, and the updated server config, command script, packet "+
		"filter snippet, manifest and state record.", setup.ClientFile(setup.TunnelInterface, name)))
	say("Existing device configs are kept byte for byte; nothing is started.")
	say("")
	fmt.Fprintf(os.Stdout, "Add this device? [y/N] ")
	answer, ok := probes.ReadLine()
	if !ok {
		fmt.Fprintf(os.Stdout, "\nawg-setup: cancelled (end of input); nothing was applied.\n")
		return exitCancelled
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
	default:
		say("awg-setup: cancelled; nothing was applied.")
		return exitCancelled
	}
	return setup.PublishNextDevice(setup.StateRoot, stateDir, managed, name, *address,
		newGenerator(), say)
}

// probeRefusal prints the oracle's two inconsistent-state refusals for a probe
// that could not be read or run: "cannot read host state" for an unreadable
// source, "probe failed" for a command that exited non-zero.
func probeRefusal(err error) int {
	var unreadable *setup.ProbeUnreadableError
	if errors.As(err, &unreadable) {
		fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: cannot read host state (%s); run as root\n", err)
		return exitInconsistent
	}
	fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: probe failed (%s)\n", err)
	return exitInconsistent
}

// outputRefusal prints the oracle's refusal for a probe whose output parsed but
// did not match the native layout.
func outputRefusal(err error) int {
	fmt.Fprintf(os.Stdout, "awg-setup: inconsistent state: unexpected probe output (%s); refusing to guess\n", err)
	return exitInconsistent
}

// stateFailure maps a verified-state failure to the oracle's exit code.

func stateFailure(err error) int {
	say := sayStdout
	say("awg-setup: " + err.Error())
	var unsafe *setup.UnsafeError
	var corrupt *setup.CorruptError
	var locked *setup.LockedError
	switch {
	case errors.As(err, &unsafe):
		return exitUnsafeStateDir
	case errors.As(err, &corrupt):
		return exitCorruptState
	case errors.As(err, &locked):
		return exitStateLocked
	default:
		return exitGenFailed
	}
}
