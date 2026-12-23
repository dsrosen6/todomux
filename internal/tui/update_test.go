package tui_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/tui"
)

// updater is a pretend way to update todomux: it says what it was told to,
// and an install waits until the test lets it finish.
type updater struct {
	check    tui.UpdateCheck
	checkErr error
	result   tui.UpdateResult
	err      error
	// release lets an install finish, and installed counts those asked.
	release   chan struct{}
	installed []string
	// newer is the newer release that the app is to say there is, or
	// newerErr why that can't be told, and looked counts the times it
	// asked. found, if set, holds the answer back until it is closed.
	newer    string
	newerErr error
	looked   int
	found    chan struct{}
}

func (u *updater) Check(context.Context) (tui.UpdateCheck, error) { return u.check, u.checkErr }

func (u *updater) Newer(ctx context.Context) (string, error) {
	u.looked++
	if u.found != nil {
		select {
		case <-u.found:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return u.newer, u.newerErr
}

func (u *updater) Install(ctx context.Context, version string) (tui.UpdateResult, error) {
	u.installed = append(u.installed, version)
	select {
	case <-u.release:
	case <-ctx.Done():
		return tui.UpdateResult{}, ctx.Err()
	}
	return u.result, u.err
}

func newUpdater(current, latest string) *updater {
	return &updater{
		check:   tui.UpdateCheck{Current: current, Latest: latest, Dev: current == "dev", Due: current != latest},
		result:  tui.UpdateResult{Version: latest, Path: "/home/me/go/bin/todomux", Notes: []string{"Restarted the service on it: the server answers at 127.0.0.1:8636."}},
		release: make(chan struct{}),
	}
}

// update chooses Update todomux in the command palette.
func (h *harness) update() {
	h.t.Helper()
	h.press(":")
	h.typeText("update todomux")
	h.wantModal("Command palette", "Update todomux")
	h.press("enter")
}

func TestUpdate(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.1.1")
		h := start(t, localtest.New(t), 160, 24, tui.WithUpdater(u))
		h.update()
		h.wantScreen("Updating todomux: v0.1.0 → v0.1.1…")

		// The app goes on meanwhile.
		h.press("a")
		h.typeText("milk")
		h.press("enter", "esc")
		h.wantScreen("milk")

		close(u.release)
		h.settle()
		h.wantScreen("Updated to v0.1.1: quit and reopen todomux to use it. Restarted the service on it: the server answers at 127.0.0.1:8636.")
		if len(u.installed) != 1 || u.installed[0] != "v0.1.1" {
			t.Errorf("installed %v", u.installed)
		}
	})
}

func TestUpdateUpToDate(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.1", "v0.1.1")
		h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u))
		h.update()
		h.wantScreen("todomux is up to date (v0.1.1)")
		if len(u.installed) != 0 {
			t.Errorf("installed %v", u.installed)
		}

		u.check = tui.UpdateCheck{Current: "v0.2.0", Latest: "v0.1.1"}
		h.update()
		h.wantScreen("This todomux, v0.2.0, is newer than the latest release, v0.1.1")
	})
}

func TestUpdateDevelopmentBuild(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("dev", "v0.1.1")
		close(u.release)
		h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u))
		h.update()
		h.wantConfirm("This replaces a development build of todomux with v0.1.1, the latest release. Go on?")
		h.noScreen("Checking for a newer todomux")
		h.wantFooter("y yes · n no")
		h.press("n")
		h.noScreen("Confirm")
		if len(u.installed) != 0 {
			t.Errorf("installed %v", u.installed)
		}
		h.update()
		h.press("y")
		h.wantScreen("Updated to v0.1.1: quit and reopen todomux to use it")
		if len(u.installed) != 1 {
			t.Errorf("installed %v", u.installed)
		}
	})
}

func TestUpdateFails(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.1.1")
		u.checkErr = errors.New("todomux updates itself with Go, and there is no go on the PATH")
		h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u))
		h.update()
		h.wantScreen("todomux updates itself with Go, and there is no go on the PATH")

		u.checkErr = nil
		u.err = errors.New("v0.1.1 is installed, but restarting the service failed")
		close(u.release)
		h.update()
		h.wantScreen("v0.1.1 is installed, but restarting the service failed")

		h = start(t, localtest.New(t), 120, 24)
		h.update()
		h.wantScreen("todomux can't update itself here")
	})
}

// TestUpdateOnAClient says that only this machine was updated.
func TestUpdateOnAClient(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.1.1")
		u.result.Notes = nil
		close(u.release)
		h := start(t, newRemote(localtest.New(t)), 120, 24, tui.WithUpdater(u))
		h.update()
		h.wantScreen("Updated to v0.1.1 on this machine, not the server: quit and reopen todomux to use it")
	})
}

// TestUpdateWhileDisconnected updates this machine, which needs no server.
func TestUpdateWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("dev", "v0.1.1")
		u.result.Notes = nil
		close(u.release)
		o := startOnline(t, localtest.New(t), 120, 24, tui.WithUpdater(u))
		o.drop(errors.New("connection refused"))
		o.update()
		o.wantConfirm("This replaces a development build")
		o.press("y")
		o.wantScreen("Updated to v0.1.1 on this machine, not the server")
	})
}

// TestUpdateAheadOfTheServer asks before updating a client past the
// todomux its server runs, once even when it is a development build too.
func TestUpdateAheadOfTheServer(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.1.1")
		u.check.ServerBehind = "v0.1.0"
		u.result.Notes = nil
		close(u.release)
		h := start(t, newRemote(localtest.New(t)), 200, 24, tui.WithUpdater(u))
		h.update()
		h.wantConfirm("The server runs v0.1.0, and this installs v0.1.1. Update the server first, or this machine may not be able to reach it until you do. Update anyway?")
		h.press("n")
		h.noScreen("Confirm")
		if len(u.installed) != 0 {
			t.Errorf("installed %v", u.installed)
		}
		h.update()
		h.press("y")
		h.wantScreen("Updated to v0.1.1 on this machine, not the server")
		if len(u.installed) != 1 {
			t.Errorf("installed %v", u.installed)
		}

		u.check = tui.UpdateCheck{Current: "dev", Latest: "v0.1.1", Dev: true, Due: true, ServerBehind: "v0.1.0"}
		h.update()
		h.wantConfirm("This replaces a development build of todomux with v0.1.1, the latest release, and the server runs v0.1.0. Update the server first, or this machine may not be able to reach it until you do. Update anyway?")
		h.press("y")
		h.noScreen("Confirm")
		if len(u.installed) != 2 {
			t.Errorf("installed %v", u.installed)
		}
	})
}
