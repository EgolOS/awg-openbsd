// SPDX-License-Identifier: ISC

//go:build !linux && !openbsd && !freebsd && !netbsd && !dragonfly && !darwin

package setup

// Without a termios ioctl the wizard cannot prove a descriptor is a terminal;
// fail closed so a non-interactive session is never offered a prompt.
func isTerminalFD(int) bool { return false }
