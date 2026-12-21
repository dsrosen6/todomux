package main

import (
	"bytes"
	"strings"
	"syscall"
	"testing"
)

// TestAppWithoutATerminal says what the app needs and what works without
// it, where there is no terminal to open it in, as under cron.
func TestAppWithoutATerminal(t *testing.T) {
	cmd := todomux(t, t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // no /dev/tty
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Error("todomux succeeded without a terminal")
	}
	const want = "todomux needs a terminal to open in: without one, 'todomux add' adds a task and 'todomux show' prints a view\n"
	if got := stderr.String(); got != want || strings.Contains(got, "bubbletea") {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}
