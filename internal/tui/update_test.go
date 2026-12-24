package tui_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// updater is a pretend way to update todomux: it says what it was told to,
// and an install waits until the test lets it finish.
type updater struct {
	mu       sync.Mutex
	check    tui.UpdateCheck
	checkErr error
	// downloaded, if set, has the check download the release, until it is
	// closed.
	downloaded chan struct{}
	result     tui.UpdateResult
	err        error
	// release lets an install finish, and installed counts those asked.
	release   chan struct{}
	installed []string
	// news is what comes of looking for a release by itself, and looked
	// counts the times the app did. found, if set, holds the answer back
	// until it is closed.
	news   tui.UpdateNews
	looked int
	found  chan struct{}
	// server is what comes of comparing with the server, each time, and
	// followed counts the times.
	server   tui.UpdateNews
	followed int
	// auto is whether it was last allowed to install something.
	auto bool
}

func (u *updater) Check(ctx context.Context, downloading func(string)) (tui.UpdateCheck, error) {
	if u.downloaded != nil {
		downloading(u.check.Latest)
		select {
		case <-u.downloaded:
		case <-ctx.Done():
			return tui.UpdateCheck{}, ctx.Err()
		}
	}
	return u.check, u.checkErr
}

func (u *updater) Look(ctx context.Context, auto bool) tui.UpdateNews {
	u.mu.Lock()
	u.looked, u.auto = u.looked+1, auto
	u.mu.Unlock()
	if u.found != nil {
		select {
		case <-u.found:
		case <-ctx.Done():
			return tui.UpdateNews{}
		}
	}
	return u.news
}

func (u *updater) Follow(_ context.Context, auto bool) tui.UpdateNews {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.followed, u.auto = u.followed+1, auto
	return u.server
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
		check:   tui.UpdateCheck{Current: current, Latest: latest, Due: current != latest},
		result:  tui.UpdateResult{Version: latest, Path: "/home/me/go/bin/todomux", Notes: []string{"Restarted the service on it: the server answers at 127.0.0.1:8636."}},
		release: make(chan struct{}),
	}
}

// newChoice is an updater that offers the server's version, v0.1.1, beside
// the latest.
func newChoice() *updater {
	u := newUpdater("v0.1.0", "v0.2.0")
	u.check.Reason, u.check.Instead = wontReach, "v0.1.1"
	return u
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

const devBuild = "This replaces a development build of todomux with v0.1.1, the latest release."

func TestUpdateDevelopmentBuild(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("dev", "v0.1.1")
		u.check.Reason = devBuild
		close(u.release)
		h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u))
		h.update()
		h.wantConfirm(devBuild + " Update anyway?")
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
		u.checkErr = errors.New("asking GitHub for the latest todomux: no such host")
		h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u))
		h.update()
		h.wantScreen("asking GitHub for the latest todomux: no such host")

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
		u.check.Reason = devBuild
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

const wontReach = "The server runs v0.1.1, which v0.2.0 can't talk to: this machine won't reach the server until that is updated."

// TestUpdateApartFromTheServer asks before updating a client to a release that
// can't talk to its server.
func TestUpdateApartFromTheServer(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.1", "v0.2.0")
		u.check.Reason = wontReach
		u.result.Notes = nil
		close(u.release)
		h := start(t, newRemote(localtest.New(t)), 200, 24, tui.WithUpdater(u))
		h.update()
		h.wantConfirm(wontReach + " Update anyway?")
		h.press("n")
		h.noScreen("Confirm")
		if len(u.installed) != 0 {
			t.Errorf("installed %v", u.installed)
		}
		h.update()
		h.press("y")
		h.wantScreen("Updated to v0.2.0 on this machine, not the server")
		if len(u.installed) != 1 {
			t.Errorf("installed %v", u.installed)
		}
	})
}

// TestUpdateToTheServersVersion offers that version too.
func TestUpdateToTheServersVersion(t *testing.T) {
	const title = "Update todomux"
	for _, tt := range []struct {
		name string
		keys []string
		want string // the version installed
	}{
		{"the server's", []string{"enter"}, "v0.1.1"},
		{"the latest", []string{"down", "enter"}, "v0.2.0"},
		{"the latest, with space", []string{"down", "space"}, "v0.2.0"},
		{"neither", []string{"esc"}, ""},
		{"neither, with q", []string{"q"}, ""},
		{"neither, with ctrl+c", []string{"down", "ctrl+c"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				u := newChoice()
				o := startOnline(t, localtest.New(t), 80, 24, tui.WithUpdater(u))
				if tt.name == "the server's" {
					o.drop(errToken) // it needs no server
				}
				o.update()
				o.wantModal(title, wontReach, "› Install v0.1.1, which the server runs", "Install v0.2.0, the latest release")
				o.press(tt.keys...)
				o.noScreen("╭─ " + title)
				if o.quit {
					t.Error("it quit")
				}
				if tt.want == "" {
					if len(u.installed) != 0 {
						t.Errorf("installed %v", u.installed)
					}
					return
				}
				o.wantScreen("Updating todomux: v0.1.0 → " + tt.want)
				if len(u.installed) != 1 || u.installed[0] != tt.want {
					t.Errorf("installed %v, want %s", u.installed, tt.want)
				}
			})
		})
	}
	t.Run("golden", func(t *testing.T) {
		test(t, func(t *testing.T) {
			u := newChoice()
			h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(u))
			h.update()
			tuitest.Golden(t, "update-choice-80x24", h.m.View().Content)
		})
	})
}

// TestUpdateDownloadsToCheck says so while a check downloads the release, and
// the app goes on meanwhile.
func TestUpdateDownloadsToCheck(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newChoice()
		u.downloaded = make(chan struct{})
		h := start(t, newRemote(localtest.New(t)), 80, 24, tui.WithUpdater(u))
		h.update()
		h.wantScreen("Downloading todomux v0.2.0…")
		h.noScreen("Checking for a newer todomux")
		h.press("a")
		h.typeText("milk")
		h.press("enter", "esc")
		h.wantScreen("milk")
		close(u.downloaded)
		h.settle()
		h.wantModal("Update todomux", wontReach, "› Install v0.1.1")
		h.noScreen("Downloading")
	})
	// Quitting doesn't wait for it.
	test(t, func(t *testing.T) {
		u := newChoice()
		u.downloaded = make(chan struct{})
		h := start(t, newRemote(localtest.New(t)), 80, 24, tui.WithUpdater(u))
		h.update()
		h.press("q")
		if !h.quit {
			t.Error("q didn't quit while it downloaded")
		}
	})
}

// refusedVersion is why a server that speaks another API version can't be
// used at a launch.
type refusedVersion struct{ explained }

func (refusedVersion) Unwrap() []error { return []error{todo.ErrRefused, todo.ErrOtherVersion} }

var errOtherVersion = refusedVersion{explained{"Update this todomux: the todomux server on nas speaks API version 13 (it is todomux v0.1.1) and this todomux version 12 (v0.1.0).", "", false}}

// startRefused starts an app that its server refuses for its API version.
func startRefused(t *testing.T, err error, opts ...tui.Option) *machine {
	t.Helper()
	m := newMachine(t, nil)
	m.c.connected("nas")
	m.c.src.Service, m.c.open = nil, nil
	return m.start(t, append(opts, tui.WithProblem(err))...)
}

// TestUpdateAtLaunch updates from the Server connection dialog when the
// server refuses this todomux for its version, and there is no palette.
func TestUpdateAtLaunch(t *testing.T) {
	const row = "Update todomux on this machine"
	test(t, func(t *testing.T) {
		u := newChoice()
		u.result.Version, u.result.Notes = "v0.1.1", nil
		close(u.release)
		m := startRefused(t, errOtherVersion, tui.WithUpdater(u))
		m.wantModal(serverTitle, "Update this todomux", "› Try again", row, "Change the address")
		tuitest.Golden(t, "connect-launch-version-80x24", m.m.View().Content)
		m.press("down", "enter")
		m.wantModal("Update todomux", wontReach, "› Install v0.1.1")
		m.press("enter")
		m.wantModal(serverTitle, row)
		m.wantScreen("Updated to v0.1.1: quit and reopen todomux to use it")
		m.press("q")
		if !m.quit {
			t.Error("q didn't quit")
		}
	})
	// Only then, and where todomux can be updated.
	test(t, func(t *testing.T) {
		m := startRefused(t, errNoAnswer, tui.WithUpdater(newUpdater("v0.1.0", "v0.2.0")))
		m.wantModal(serverTitle, "› Try again")
		m.noScreen(row)
		m = startRefused(t, errOtherVersion)
		m.wantModal(serverTitle, "› Try again")
		m.noScreen(row)
	})
}

// TestUpdateAcrossServers says how an update went though the app changed to
// another server's tasks meanwhile, which doesn't wait for it.
func TestUpdateAcrossServers(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.2.0")
		u.result.Notes = nil
		m := startMachine(t, tui.WithUpdater(u))
		m.update()
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen("Report")
		close(u.release)
		m.settle()
		m.wantScreen("Updated to v0.2.0 on this machine, not the server")
	})
}
