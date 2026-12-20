//go:build linux || darwin

package cli

import (
	"syscall"
	"unsafe"
)

// inForeground reports whether this process is in the foreground of the
// terminal open as fd: whether it may read from it.
func inForeground(fd uintptr) bool {
	var group int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGPGRP, uintptr(unsafe.Pointer(&group)))
	return errno == 0 && int(group) == syscall.Getpgrp()
}
