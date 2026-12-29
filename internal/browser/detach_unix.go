//go:build unix

package browser

import (
	"os/exec"
	"syscall"
)

// detach keeps cmd away from the terminal: it can't write to it, and a browser
// it starts doesn't close with it.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
