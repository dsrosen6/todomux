package tui_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/tui"
)

// backUp chooses Back up database in the command palette.
func (h *harness) backUp() {
	h.t.Helper()
	h.press(":")
	h.typeText("back up database")
	h.wantModal("Command palette", "Back up database")
	h.press("enter")
}

func TestBackup(t *testing.T) {
	const path = "/home/me/.local/share/todomux/todomux-2026-12-29-150405.db"
	for _, tt := range []struct {
		name string
		opts []tui.Option
		want string
	}{
		{"copied", []tui.Option{tui.WithBackup(func(context.Context) (string, error) { return path, nil })}, "Backed up to " + path},
		{"failed", []tui.Option{tui.WithBackup(func(context.Context) (string, error) { return "", errors.New("no database at x.db") })}, "no database at x.db"},
		{"no way to", nil, "todomux can't back up the database here"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := start(t, localtest.New(t), 80, 24, tt.opts...)
				h.backUp()
				h.wantScreen(tt.want)
			})
		})
	}
}

// TestBackupOnAClient says to do it on the server, with a connection or
// without.
func TestBackupOnAClient(t *testing.T) {
	test(t, func(t *testing.T) {
		o := startOnline(t, localtest.New(t), 120, 24, tui.WithBackup(func(context.Context) (string, error) {
			t.Error("the app made a copy")
			return "", nil
		}))
		const want = "Your tasks are on the server: run todomux backup there"
		o.backUp()
		o.wantScreen(want)
		o.press("esc")
		o.noScreen(want)
		o.drop(errors.New("connection refused"))
		o.backUp()
		o.wantScreen(want)
	})
}
