// Package awgsys provides the System facade: every external effect the tools perform.
// Production implementation uses os/exec with explicit argv, controlled env, never a shell.
// Recording is a fake that captures every call in order for testing.
package awgsys

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// System is the production facade for all external effects.
type System struct{}

// ExecOpts configures Exec.
type ExecOpts struct {
	Argv       []string
	Stdin      []byte
	Env        []string // nil = inherit the parent's environment
	ReplaceEnv bool     // true = Env is the complete environment
	Dir        string
	Timeout    time.Duration // 0 = none
}

// ErrTimeout is returned when Exec times out.
var ErrTimeout = errors.New("exec timeout")

// ErrEmptyArgv is returned when Exec is called with an empty argv.
var ErrEmptyArgv = errors.New("empty argv")

// Exec runs a command with explicit argv, optional stdin, and controlled environment.
// Returns stdout, stderr, exit code, and error. Never uses a shell.
// A timeout returns ErrTimeout and kills the child.
// A non-zero exit returns code set, err nil, stderr captured in full.
func (System) Exec(ctx context.Context, o ExecOpts) (stdout, stderr string, code int, err error) {
	if len(o.Argv) == 0 {
		return "", "", 1, ErrEmptyArgv
	}
	cmd := exec.CommandContext(ctx, o.Argv[0], o.Argv[1:]...)
	if len(o.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(o.Stdin)
	}
	if o.Env != nil {
		if o.ReplaceEnv {
			cmd.Env = o.Env
		} else {
			cmd.Env = append(os.Environ(), o.Env...)
		}
	}
	if o.Dir != "" {
		cmd.Dir = o.Dir
	}
	// Never use shell
	cmd.SysProcAttr = nil

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err = cmd.Run()
	stdout = stdoutBuf.String()
	stderr = stderrBuf.String()

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			// Check if it was a timeout (context killed the process)
			if exitErr.ExitCode() == -1 {
				// On Unix, ExitCode() == -1 means the process was killed by a signal
				// which happens when context times out
				if ctx.Err() == context.DeadlineExceeded {
					return stdout, stderr, 0, ErrTimeout
				}
			}
			return stdout, stderr, exitErr.ExitCode(), nil
		}
		// Check for timeout
		if errors.Is(err, context.DeadlineExceeded) {
			return stdout, stderr, 0, ErrTimeout
		}
		return stdout, stderr, 1, err
	}
	return stdout, stderr, 0, nil
}

// Stat returns file info for path.
func (System) Stat(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

// EUID returns the effective user id; the wizard's root precondition reads it
// through the probe facade so a test can pretend to be root.
func (System) EUID() int {
	return os.Geteuid()
}

// ReadFile reads the entire file.
func (System) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// WriteFile writes data to path with the given mode (creates or truncates).
func (System) WriteFile(path string, data []byte, mode os.FileMode) error {
	return os.WriteFile(path, data, mode)
}

// CreateExclusive writes data to a path that must not exist yet: O_CREATE|O_EXCL,
// so a concurrent writer or a planted symlink cannot be written through. The
// generator's files are born this way — a config file that already exists is a
// refusal, not an overwrite.
func (System) CreateExclusive(path string, data []byte, mode os.FileMode) error {
	fd, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := fd.Write(data); err != nil {
		fd.Close()
		os.Remove(path)
		return err
	}
	if err := fd.Chmod(mode); err != nil {
		fd.Close()
		os.Remove(path)
		return err
	}
	return fd.Close()
}

// Chmod changes the mode of path.
func (System) Chmod(path string, mode os.FileMode) error {
	return os.Chmod(path, mode)
}

// Rename renames (moves) oldpath to newpath atomically.
func (System) Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

// Mkdir creates a directory with the given mode.
func (System) Mkdir(path string, mode os.FileMode) error {
	return os.Mkdir(path, mode)
}

// MkdirAll creates a directory path with the given mode.
func (System) MkdirAll(path string, mode os.FileMode) error {
	return os.MkdirAll(path, mode)
}

// Lstat returns file info for path without following symlinks.
func (System) Lstat(path string) (os.FileInfo, error) {
	return os.Lstat(path)
}

// ReadDir reads the directory and returns a list of directory entries.
func (System) ReadDir(path string) ([]os.DirEntry, error) {
	return os.ReadDir(path)
}

// Remove removes a file (idempotent: not found is not an error).
func (System) Remove(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Chown changes ownership of path.
func (System) Chown(path string, uid, gid int) error {
	return os.Chown(path, uid, gid)
}

// Symlink creates a symlink.
func (System) Symlink(target, link string) error {
	return os.Symlink(target, link)
}

// Getenv returns the value of an environment variable.
func (System) Getenv(key string) string {
	return os.Getenv(key)
}

// ResolvConf returns the path to the system resolver configuration file.
func (System) ResolvConf() string {
	return "/etc/resolv.conf"
}

// HostnameFile returns the path to the system hostname file.
func (System) HostnameFile() string {
	if runtime.GOOS == "openbsd" {
		return "/etc/myname"
	}
	return "/etc/hostname"
}
