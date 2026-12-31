// SPDX-License-Identifier: ISC

//go:build linux

package setup

// isTerminalFD asks the kernel whether the descriptor has terminal settings.
// A character device such as /dev/null is not a terminal: TCGETS fails with
// ENOTTY there, while a real pty succeeds.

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
		uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&termios)))
	return errno == 0
}
