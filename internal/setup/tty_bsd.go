// SPDX-License-Identifier: ISC

//go:build openbsd || freebsd || netbsd || dragonfly || darwin

package setup

// isTerminalFD asks the kernel whether the descriptor has terminal settings.
// A character device such as /dev/null is not a terminal: TIOCGETA fails with
// ENOTTY there, while a real pty succeeds.  This is the OpenBSD target build.

import (
	"syscall"
	"unsafe"
)

func isTerminalFD(fd int) bool {
	if fd < 0 {
		return false
	}
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd),
		uintptr(syscall.TIOCGETA), uintptr(unsafe.Pointer(&termios)))
	return errno == 0
}
