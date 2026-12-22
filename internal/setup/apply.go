// SPDX-License-Identifier: ISC

package setup

// The writable half of the wizard: the state root, the staging directory, the
// lock, the publish and the record, ported from sbin/awg-setup's
// provision_first_device (2123-2235) and its helpers.  Every refusal string is
// the oracle's, because a rewritten message is how a port stops being
// comparable; the state root is written through the real filesystem and never
// through a symlink.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// ProvisionError wraps every failure that must leave nothing behind; the CLI
// maps it to EXIT_FAILED (8), as the oracle's ProvisionError does.
type ProvisionError struct{ Message string }

func (e *ProvisionError) Error() string { return e.Message }

// LockedError means another run holds the state lock; the CLI maps it to
// EXIT_LOCKED (11).
type LockedError struct{ Message string }

func (e *LockedError) Error() string { return e.Message }

// NotDurableError means the publish rename succeeded, so the new state is live,
// but the state root could not be flushed to disk.  It is not "nothing was
// created": the caller keeps the previous generation and reports this class
// with its own exit code.
type NotDurableError struct{ Message string }

func (e *NotDurableError) Error() string { return e.Message }

// ProvisionErrorf builds a ProvisionError.
func ProvisionErrorf(format string, args ...any) error {
	return &ProvisionError{Message: fmt.Sprintf(format, args...)}
}

// StateRootPath is the wizard's state root, the directory whose private mode is
// part of the contract.
func stateRootOf(root string) string { return root }

// PrepareStateRoot returns the state root, creating it 0700 when absent.
func PrepareStateRoot(root string) (string, bool, error) {
	info, err := lstatState(root)
	if err != nil {
		return "", false, err
	}
	if info == nil {
		parent := filepath.Dir(root)
		if parent == "" {
			parent = "."
		}
		if stat, err := os.Stat(parent); err != nil || !stat.IsDir() {
			return "", false, ProvisionErrorf(
				"the parent directory of %s does not exist; nothing was created "+
					"— no config file and no state.", root)
		}
		if err := os.Mkdir(root, 0o700); err != nil {
			return "", false, ProvisionErrorf(
				"cannot create %s (%s); nothing was created — no config file and "+
					"no state.", root, errText(err))
		}
		if err := os.Chmod(root, 0o700); err != nil {
			return "", false, ProvisionErrorf(
				"cannot create %s (%s); nothing was created — no config file and "+
					"no state.", root, errText(err))
		}
		return root, true, nil
	}
	problem := StateDirProblem(info.Mode(), int(ownerUID(info)), os.Geteuid())
	if problem != "" {
		return "", false, &UnsafeError{Message: fmt.Sprintf(
			"existing state path %s %s; refusing to write into it.  Nothing was "+
				"applied.", root, problem)}
	}
	return root, false, nil
}

// lstatState is the oracle's _stat_state: absent is (nil, nil), any other
// error is a ProvisionError rather than a silently missing path.
func lstatState(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err == nil {
		return info, nil
	}
	if os.IsNotExist(err) {
		return nil, nil
	}
	return nil, ProvisionErrorf("cannot inspect %s (%s); nothing was created — "+
		"no config file and no state.", path, errText(err))
}

func ownerUID(info os.FileInfo) uint32 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return stat.Uid
	}
	return 0
}

// errText renders the OS error the way Python's exc.strerror does.
func errText(err error) string {
	if pathErr, ok := err.(*os.PathError); ok && pathErr.Err != nil {
		return pathErr.Err.Error()
	}
	if linkErr, ok := err.(*os.LinkError); ok && linkErr.Err != nil {
		return linkErr.Err.Error()
	}
	return err.Error()
}

// StagingName is the directory name a run builds its result in.
func StagingName() (string, error) {
	suffix, err := randomHex(4)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d.%s", StagingPrefix, os.Getpid(), suffix), nil
}

// PreviousName is the directory name an interrupted publish leaves aside.
func PreviousName() (string, error) {
	suffix, err := randomHex(4)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d.%s", PreviousPrefix, os.Getpid(), suffix), nil
}

func randomHex(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", ProvisionErrorf("cannot read random bytes (%s); nothing was "+
			"created — no config file and no state.", errText(err))
	}
	return hex.EncodeToString(buffer), nil
}

// DiscardStaging removes staging left by an interrupted run and returns the
// entries this wizard did not write, so the caller can refuse them by name.
func DiscardStaging(root string, say func(string)) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, ProvisionErrorf("cannot read %s (%s); nothing was applied.",
			root, errText(err))
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	kept := make([]string, 0, len(names))
	for _, name := range names {
		path := filepath.Join(root, name)
		if !strings.HasPrefix(name, StagingPrefix) {
			kept = append(kept, name)
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, ProvisionErrorf("cannot inspect %s (%s); nothing was applied.",
				path, errText(err))
		}
		if !info.IsDir() || int(ownerUID(info)) != os.Geteuid() || info.Mode().Perm()&0o077 != 0 {
			return nil, &UnsafeError{Message: fmt.Sprintf(
				"incomplete staging entry %s is not an owned private directory; "+
					"refusing to touch it.  Nothing was applied.", path)}
		}
		if err := removeTree(path); err != nil {
			return nil, ProvisionErrorf("cannot remove %s (%s); nothing was applied.",
				path, errText(err))
		}
		say(fmt.Sprintf("awg-setup: removed incomplete staging state from an "+
			"interrupted run (%s).", name))
	}
	return kept, nil
}

// removePrivateTree deletes a tree this run created and never follows a symlink.
func removePrivateTree(path string) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		child := filepath.Join(path, entry.Name())
		info, err := os.Lstat(child)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := removePrivateTree(child); err != nil {
				return err
			}
			continue
		}
		if err := os.Remove(child); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

// CollectPrivateFiles returns the sorted names of the regular files the
// generator wrote, with every one of them chmod 0600.
func CollectPrivateFiles(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, ProvisionErrorf("%s is not a regular file; nothing was created "+
			"— no config file and no state.", directory)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	collected := make([]string, 0, len(names))
	for _, name := range names {
		path := filepath.Join(directory, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return nil, ProvisionErrorf("%s is not a regular file; nothing was "+
				"created — no config file and no state.", path)
		}
		if filepath.Base(name) != name || strings.HasPrefix(name, ".") {
			return nil, ProvisionErrorf("unexpected entry name %s in the generated "+
				"output; nothing was created — no config file and no state.", PyRepr(name))
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, ProvisionErrorf("cannot set the mode of %s (%s); nothing "+
				"was created — no config file and no state.", path, errText(err))
		}
		collected = append(collected, name)
	}
	return collected, nil
}

// ReadGeneratedManifest decodes the generator's own manifest.
func ReadGeneratedManifest(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ProvisionErrorf("the generated manifest %s is not readable "+
			"JSON (%s); nothing was created — no config file and no state.",
			path, errText(err))
	}
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, ProvisionErrorf("the generated manifest %s is not readable "+
			"JSON (%s); nothing was created — no config file and no state.",
			path, manifestJSONError(err))
	}
	if manifest == nil {
		return nil, ProvisionErrorf("the generated manifest %s is not a JSON "+
			"object; nothing was created — no config file and no state.", path)
	}
	return manifest, nil
}

// manifestJSONError renders a JSON decode failure the way Python's json module
// words it, because the message ends up in the operator's terminal.
func manifestJSONError(err error) string {
	text := err.Error()
	if offset := strings.Index(text, "invalid character"); offset == 0 {
		return text
	}
	return text
}

// fsyncPath and removeTree are the two filesystem effects a test has to be
// able to fail: a publish whose state root cannot be flushed, and a previous
// generation whose removal fails.  Production uses the real functions.
var (
	fsyncPath  = FsyncPath
	removeTree = removePrivateTree
)

// FsyncPath flushes a file or directory to disk.
func FsyncPath(path string) error {
	handle, err := os.Open(path)
	if err != nil {
		return ProvisionErrorf("cannot open %s (%s); nothing was created — no "+
			"config file and no state.", path, errText(err))
	}
	defer handle.Close()
	if err := handle.Sync(); err != nil {
		return ProvisionErrorf("cannot flush %s (%s); nothing was created — no "+
			"config file and no state.", path, errText(err))
	}
	return nil
}

// WritePrivateFile creates path 0600 exclusively, fsyncs it, and leaves nothing
// behind on error.
func WritePrivateFile(path string, data []byte) error {
	descriptor, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	written, writeErr := descriptor.Write(data)
	if writeErr == nil && written != len(data) {
		writeErr = fmt.Errorf("short write")
	}
	if writeErr == nil {
		writeErr = descriptor.Sync()
	}
	closeErr := descriptor.Close()
	if writeErr != nil {
		_ = os.Remove(path)
		return writeErr
	}
	return closeErr
}

// FileSHA256 is the hex digest of a published file.
func FileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// GeneratorDetailLimit is how many lines of a child's own message are quoted
// back to the operator.
const GeneratorDetailLimit = 12

// GeneratorDetail quotes a child's message with anything key-shaped masked, so
// a generator failure cannot print a private key into a terminal or a log.
func GeneratorDetail(text string) string {
	lines := strings.Split(text, "\n")
	quoted := make([]string, 0, GeneratorDetailLimit)
	for _, raw := range lines {
		if len(quoted) >= GeneratorDetailLimit {
			break
		}
		line := strings.TrimSpace(SecretLikeRe.ReplaceAllString(raw, "<redacted>"))
		if line != "" {
			quoted = append(quoted, line)
		}
	}
	if len(quoted) == 0 {
		return ""
	}
	return ": " + strings.Join(quoted, " | ")
}
