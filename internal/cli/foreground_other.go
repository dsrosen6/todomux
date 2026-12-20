//go:build !linux && !darwin

package cli

// inForeground can't tell on this system, so nothing is asked of the
// terminal.
func inForeground(uintptr) bool { return false }
