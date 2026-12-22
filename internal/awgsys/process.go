// SPDX-License-Identifier: ISC

package awgsys

import (
	"bufio"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// LineStream yields the borrowed stdout lines of a running command.
type LineStream interface {
	// Next returns the next line (including its newline when present) and
	// whether one was read. ok is false when stdout ends.
	Next() (line string, ok bool)
	// Close terminates the command and reaps it, waiting briefly before
	// falling back to SIGKILL.
	Close() error
}

// StartDetached launches argv in its own session with stdin, stdout and stderr
// on /dev/null, and returns the child's pid without waiting for it. It is the
// facade side of the route monitor's detached child: the caller keeps running
// and the child survives the caller's exit.
func (System) StartDetached(argv []string) (int, error) {
	if len(argv) == 0 {
		return 0, ErrEmptyArgv
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer devnull.Close()

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = devnull
	cmd.Stdout = devnull
	cmd.Stderr = devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	// Release the Process handle: the child is not waited for, and must not
	// become a zombie tied to this process.
	_ = cmd.Process.Release()
	return pid, nil
}

// Terminate sends SIGTERM to pid. An already-dead process reports an error
// (ESRCH), which the caller treats as the oracle's ignored OSError.
func (System) Terminate(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Signal(syscall.SIGTERM)
}

// OpenStream starts argv and returns a line reader over its stdout. stdin and
// stderr go to /dev/null, matching the oracle's subprocess.Popen for
// `route -n monitor`.
func (System) OpenStream(argv []string) (LineStream, error) {
	if len(argv) == 0 {
		return nil, ErrEmptyArgv
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		devnull.Close()
		return nil, err
	}
	cmd.Stdin = devnull
	cmd.Stderr = devnull
	if err := cmd.Start(); err != nil {
		devnull.Close()
		return nil, err
	}
	return &commandStream{
		cmd:     cmd,
		reader:  bufio.NewReader(stdout),
		devnull: devnull,
	}, nil
}

type commandStream struct {
	cmd     *exec.Cmd
	reader  *bufio.Reader
	devnull *os.File
	closed  bool
}

func (s *commandStream) Next() (string, bool) {
	for {
		line, err := s.reader.ReadString('\n')
		if line != "" {
			return line, true
		}
		if err != nil {
			return "", false
		}
	}
}

func (s *commandStream) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Signal(syscall.SIGTERM)
	}
	done := make(chan struct{})
	go func() {
		_ = s.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		<-done
	}
	if s.devnull != nil {
		_ = s.devnull.Close()
	}
	return nil
}
