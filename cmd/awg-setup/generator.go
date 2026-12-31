// SPDX-License-Identifier: ISC

package main

// The generator the wizard drives: the config generator binary, run with a
// fixed argv list and no shell.  The oracle points at ../tools/awg-config-gen
// relative to itself; the Go build installs awg-config-gen beside awg-setup, so
// the lookup is the same idea with the paths this product actually ships.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/EgolOS/awg-openbsd/internal/setup"
)

// generatorTimeout bounds one generator run, as the oracle's 120 seconds do.
const generatorTimeout = 120 * time.Second

type cliGenerator struct {
	path      string
	trustedFd *os.File    // open fd to target (O_RDONLY|O_NOFOLLOW), held until after Start()
	lstatInfo os.FileInfo // Lstat result from initial check, for os.SameFile re-verify
	verified  bool        // true iff the path passed trustWalk (for root)
}

// newProbes is the host-facts seam: the command uses the real system, a test
// supplies a fake host with the same adapter interface.
var newProbes = func() setup.ProbeAdapter { return setup.NewSystemProbes() }

// geteuid is the privilege seam for the AWG_CONFIG_GEN rule below.
var geteuid = os.Geteuid

// trustWalkError is a sentinel error type for trust walk failures that carries
// the failing component path and reason, used by tests to assert exact failures.
type trustWalkError struct {
	component string
	reason    string
}

func (e *trustWalkError) Error() string {
	return fmt.Sprintf("trust walk failed at %s: %s", e.component, e.reason)
}

// isTrustWalkError reports whether err is a trustWalkError.
func isTrustWalkError(err error) bool {
	var twe *trustWalkError
	return errors.As(err, &twe)
}

// trustWalk verifies the trust chain for a path when running as root.
// It resolves the path to an absolute cleaned path, then walks every component
// from / down to the containing directory using os.Lstat (which does not follow
// symlinks), and finally opens the target file with syscall.Open(O_RDONLY|O_NOFOLLOW|O_CLOEXEC).
// Each directory component must be a directory, root-owned, not group/other-writable,
// and not a symlink (enforced by Lstat not following symlinks).
// The target must be a regular file, root-owned, mode &022==0, and not a symlink
// (enforced by O_NOFOLLOW on the final open).
// IMPORTANT: O_NOFOLLOW only guards the trailing component. The per-component
// Lstat walk is what rejects intermediate symlinks, because Lstat returns info
// about the symlink itself (not its target), and we require S_IFDIR which a
// symlink never satisfies.
// On success, returns an open *os.File (O_RDONLY|O_NOFOLLOW|O_CLOEXEC) to the
// target and its FileInfo from fstat. The caller owns the file and must close it.
func trustWalk(path string) (*os.File, os.FileInfo, error) {
	// Resolve to absolute cleaned path (handles ., .., but NOT symlinks - we verify those)
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, &trustWalkError{component: path, reason: fmt.Sprintf("resolve absolute: %v", err)}
	}
	absPath = filepath.Clean(absPath)

	// Must be absolute
	if !filepath.IsAbs(absPath) {
		return nil, nil, &trustWalkError{component: absPath, reason: "not an absolute path"}
	}

	// Split into components from root: /a/b/c -> ["a", "b", "c"]
	var comps []string
	rel := strings.TrimPrefix(absPath, "/")
	if rel != "" {
		comps = strings.Split(rel, "/")
	}
	if len(comps) == 0 {
		return nil, nil, &trustWalkError{component: absPath, reason: "path is root directory"}
	}

	// Walk each directory component from / down using os.Lstat (no symlink following)
	// Build prefix path incrementally: /, /a, /a/b, ...
	prefix := "/"
	for i, comp := range comps {
		isLast := i == len(comps)-1
		prefix = filepath.Join(prefix, comp)

		info, err := os.Lstat(prefix)
		if err != nil {
			return nil, nil, &trustWalkError{component: prefix, reason: fmt.Sprintf("lstat: %v", err)}
		}

		if isLast {
			// Last component: target file - open with O_NOFOLLOW and verify
			// O_NOFOLLOW ensures we don't follow a symlink at the final component
			flags := syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
			fd, err := syscall.Open(absPath, flags, 0)
			if err != nil {
				return nil, nil, &trustWalkError{component: absPath, reason: fmt.Sprintf("open: %v", err)}
			}

			var st syscall.Stat_t
			if err := syscall.Fstat(fd, &st); err != nil {
				syscall.Close(fd)
				return nil, nil, &trustWalkError{component: absPath, reason: fmt.Sprintf("fstat: %v", err)}
			}

			// Verify it's a regular file (not a symlink - O_NOFOLLOW would have failed)
			if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
				syscall.Close(fd)
				return nil, nil, &trustWalkError{component: absPath, reason: "not a regular file"}
			}
			if st.Uid != 0 {
				syscall.Close(fd)
				return nil, nil, &trustWalkError{component: absPath, reason: fmt.Sprintf("not root-owned (uid=%d)", st.Uid)}
			}
			if st.Mode&0o022 != 0 {
				syscall.Close(fd)
				return nil, nil, &trustWalkError{component: absPath, reason: fmt.Sprintf("group/other writable (mode=%o)", st.Mode&0o777)}
			}

			// Convert to *os.File and get FileInfo
			f := os.NewFile(uintptr(fd), absPath)
			fstatInfo, err := f.Stat()
			if err != nil {
				f.Close()
				return nil, nil, &trustWalkError{component: absPath, reason: fmt.Sprintf("stat from fd: %v", err)}
			}
			return f, fstatInfo, nil
		} else {
			// Directory component: must be a directory, root-owned, not group/other-writable
			// Lstat does not follow symlinks, so a symlink here fails the S_IFDIR check
			if !info.IsDir() {
				return nil, nil, &trustWalkError{component: prefix, reason: "not a directory"}
			}
			// Get uid/gid/mode from syscall.Stat_t via Sys()
			var st syscall.Stat_t
			if err := syscall.Stat(prefix, &st); err != nil {
				return nil, nil, &trustWalkError{component: prefix, reason: fmt.Sprintf("stat: %v", err)}
			}
			if st.Uid != 0 {
				return nil, nil, &trustWalkError{component: prefix, reason: fmt.Sprintf("not root-owned (uid=%d)", st.Uid)}
			}
			if st.Mode&0o022 != 0 {
				return nil, nil, &trustWalkError{component: prefix, reason: fmt.Sprintf("group/other writable (mode=%o)", st.Mode&0o777)}
			}
		}
	}

	// Should not reach here
	return nil, nil, &trustWalkError{component: absPath, reason: "unexpected end of walk"}
}

// verifyGeneratorOverride verifies the AWG_CONFIG_GEN override for root.
// For non-root callers, returns (nil, nil, nil) meaning no verification needed.
// For root: Lstats the path, runs trustWalk, compares Lstat and fstat via
// os.SameFile. Returns the open fd and Lstat FileInfo on success, or an error.
func verifyGeneratorOverride(path string) (*os.File, os.FileInfo, error) {
	if geteuid() != 0 {
		return nil, nil, nil
	}

	// Initial Lstat (does not follow symlinks)
	lstatInfo, err := os.Lstat(path)
	if err != nil {
		return nil, nil, &trustWalkError{component: path, reason: fmt.Sprintf("lstat: %v", err)}
	}
	if !lstatInfo.Mode().IsRegular() {
		return nil, nil, &trustWalkError{component: path, reason: "not a regular file"}
	}

	// Full trust walk
	fd, fstatInfo, err := trustWalk(path)
	if err != nil {
		return nil, nil, err
	}

	// Defence in depth: compare Lstat and fstat results
	if !os.SameFile(lstatInfo, fstatInfo) {
		fd.Close()
		return nil, nil, &trustWalkError{component: path, reason: "file replaced between lstat and trust walk"}
	}

	return fd, lstatInfo, nil
}

// trustedGeneratorOverride reports whether the AWG_CONFIG_GEN override may be
// used. Root must not execute a generator another account can replace: the
// override is honoured only for a root-owned, non-group/other-writable regular
// file with a fully trusted path chain. A non-root caller keeps the documented
// override (tests and the Python oracle rely on it, and there is no privilege to protect).
func trustedGeneratorOverride(path string) bool {
	_, _, err := verifyGeneratorOverride(path)
	return err == nil
}

// newGenerator resolves the generator: an explicit AWG_CONFIG_GEN (subject to
// the root trust rule), then the directory holding this binary, then one level
// up in bin/, then PATH. For root, each candidate must pass the full trust
// chain verification; the first trusted candidate is used. If none is trusted,
// a cliGenerator with verified=false is returned, and Run() will fail with
// a ProvisionError for root. For non-root, the original simple Stat check applies.
func newGenerator() *cliGenerator {
	if explicit := os.Getenv("AWG_CONFIG_GEN"); explicit != "" {
		if fd, lstatInfo, err := verifyGeneratorOverride(explicit); err == nil {
			// verifyGeneratorOverride returns (nil,nil,nil) for non-root (no trust walk needed).
			// Only mark verified=true for root where trustWalk actually succeeded.
			verified := geteuid() == 0 && fd != nil
			return &cliGenerator{path: explicit, trustedFd: fd, lstatInfo: lstatInfo, verified: verified}
		}
		// For root, explicit override failed trust; do not fall through to candidates.
		// For non-root, verifyGeneratorOverride returns (nil,nil,nil) and we would have
		// returned above. So we only reach here for root with untrusted explicit.
		if geteuid() == 0 {
			return &cliGenerator{path: explicit, verified: false} // Run() will fail with ProvisionError
		}
	}

	candidates := make([]string, 0, 3)
	if self, err := os.Executable(); err == nil {
		directory := filepath.Dir(self)
		candidates = append(candidates,
			filepath.Join(directory, setup.GeneratorTool),
			filepath.Join(directory, "..", "bin", setup.GeneratorTool))
	}

	// For root, verify each candidate with the trust chain; skip untrusted.
	// For non-root, use the existing simple Stat check.
	if geteuid() == 0 {
		for _, candidate := range candidates {
			if fd, lstatInfo, err := verifyGeneratorOverride(candidate); err == nil {
				return &cliGenerator{path: candidate, trustedFd: fd, lstatInfo: lstatInfo, verified: true}
			}
		}
		if found, err := exec.LookPath(setup.GeneratorTool); err == nil {
			if fd, lstatInfo, err := verifyGeneratorOverride(found); err == nil {
				return &cliGenerator{path: found, trustedFd: fd, lstatInfo: lstatInfo, verified: true}
			}
		}
		// No trusted candidate found for root
		return &cliGenerator{path: setup.GeneratorTool, verified: false}
	}

	// Non-root: original simple check
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return &cliGenerator{path: filepath.Clean(candidate), verified: false}
		}
	}
	if found, err := exec.LookPath(setup.GeneratorTool); err == nil {
		return &cliGenerator{path: found, verified: false}
	}
	return &cliGenerator{path: setup.GeneratorTool, verified: false}
}

func (g *cliGenerator) Path() string { return g.path }

func (g *cliGenerator) Run(argv []string) (setup.GeneratorResult, error) {
	// For root, require verified generator (passed trustWalk). Never execute
	// an unverified path as root, even on second Run() after fd closed.
	if geteuid() == 0 && !g.verified {
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
			"refusing to run unverified config generator at %s as root; nothing was created — no config file and no state.", g.path)}
	}

	// For root with a verified generator, re-verify via os.SameFile right before Start.
	// For non-root or unverified (non-root only), do the original Stat check.
	if g.trustedFd != nil {
		currentInfo, err := g.trustedFd.Stat()
		if err != nil {
			g.trustedFd.Close()
			g.trustedFd = nil
			return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
				"cannot re-verify the config generator (%s); nothing was created — no config file and no state.", err)}
		}
		if !os.SameFile(g.lstatInfo, currentInfo) {
			g.trustedFd.Close()
			g.trustedFd = nil
			return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
				"the config generator at %s was replaced; nothing was created — no config file and no state.", g.path)}
		}
	} else {
		if info, err := os.Stat(g.path); err != nil || !info.Mode().IsRegular() {
			return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
				"the config generator is missing at %s; nothing was created — no config file and no state.", g.path)}
		}
	}

	command := exec.Command(g.path, argv...)
	command.Env = append([]string{
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin:/usr/local/sbin",
		"LC_ALL=C",
	}, "HOME=/root")
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	command.Stdin = nil

	done := make(chan error, 1)
	if err := command.Start(); err != nil {
		// Close trusted fd on Start failure
		if g.trustedFd != nil {
			g.trustedFd.Close()
			g.trustedFd = nil
		}
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
			"cannot run the config generator (%T); nothing was created — no config file and no state.", err)}
	}

	// Close the trusted fd after successful Start (defence in depth window closed)
	if g.trustedFd != nil {
		g.trustedFd.Close()
		g.trustedFd = nil
	}

	go func() { done <- command.Wait() }()

	select {
	case err := <-done:
		result := setup.GeneratorResult{Stdout: stdout.String(), Stderr: stderr.String()}
		if err == nil {
			return result, nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.Code = exitErr.ExitCode()
			return result, nil
		}
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: fmt.Sprintf(
			"cannot run the config generator (%T); nothing was created — no config file and no state.", err)}
	case <-time.After(generatorTimeout):
		_ = command.Process.Kill()
		<-done
		return setup.GeneratorResult{}, &setup.ProvisionError{Message: "cannot run the " +
			"config generator (TimeoutExpired); nothing was created — no config file " +
			"and no state."}
	}
}

// sayStdout is the wizard's only output stream: the oracle writes everything,
// refusals included, to stdout.
func sayStdout(message string) {
	fmt.Fprintln(os.Stdout, message)
}
