package tui_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

const releaseNotice = "todomux v0.2.0 is out: choose Update todomux in the : palette"

// newRelease is an updater that finds v0.2.0, once found is closed.
func newRelease() *updater {
	u := newUpdater("v0.1.0", "v0.2.0")
	u.newer, u.found = "v0.2.0", make(chan struct{})
	return u
}

// find lets the app hear of the release.
func (h *harness) find(u *updater) {
	h.t.Helper()
	close(u.found)
	h.settle()
}

func TestReleaseNotice(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newRelease()
		h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(u), tui.WithReleaseNotice(true))

		// The app is there and works while the check hangs.
		h.noScreen("is out")
		h.press("a")
		h.typeText("milk")
		h.press("enter", "esc")
		h.wantScreen("milk")

		h.find(u)
		h.wantFooter(releaseNotice)
		h.press("down")
		h.noScreen("is out")
		if u.looked != 1 || len(u.installed) != 0 {
			t.Errorf("looked %d times and installed %v, want once and nothing", u.looked, u.installed)
		}
	})
}

// TestReleaseNoticeQuit quits while the check hangs.
func TestReleaseNoticeQuit(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(newRelease()), tui.WithReleaseNotice(true))
		h.press("q")
		if !h.quit {
			t.Error("q didn't quit while the check hung")
		}
	})
}

// TestReleaseNoticeNothingToSay says nothing when there is no newer release
// or that can't be told, and by default doesn't look.
func TestReleaseNoticeNothingToSay(t *testing.T) {
	test(t, func(t *testing.T) {
		failed := newUpdater("v0.1.0", "v0.2.0")
		failed.newerErr = errors.New("there is no go on the PATH")
		for _, u := range []*updater{newUpdater("v0.2.0", "v0.2.0"), failed} {
			h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(u), tui.WithReleaseNotice(true))
			h.wantFooter("? help")
			h.noScreen("is out")
			h.noScreen("no go on the PATH")
			if u.looked != 1 {
				t.Errorf("looked %d times, want once", u.looked)
			}
		}

		u := newUpdater("v0.1.0", "v0.2.0")
		u.newer = "v0.2.0"
		h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(u))
		h.noScreen("is out")
		if u.looked != 0 {
			t.Errorf("looked %d times without the notice, want never", u.looked)
		}
		start(t, localtest.New(t), 80, 24, tui.WithReleaseNotice(true)) // with no updater
	})
}

// TestReleaseNoticeGivesWay waits for the footer to be free: of a message,
// and of the keys of a window, a text field and a key sequence.
func TestReleaseNoticeGivesWay(t *testing.T) {
	test(t, func(t *testing.T) {
		for _, tt := range []struct {
			name       string
			open, shut []string
			footer     string
		}{
			{"message", []string{"a", "x", "enter", "esc", "d"}, []string{"down"}, "u to undo"},
			{"window", []string{"M"}, []string{"esc"}, "esc"},
			{"help", []string{"?"}, []string{"esc"}, "esc"},
			{"text field", []string{"a"}, []string{"esc"}, "esc"},
			{"key sequence", []string{"ctrl+w"}, []string{"esc"}, "split"},
		} {
			u := newRelease()
			h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u), tui.WithReleaseNotice(true))
			h.press(tt.open...)
			h.find(u)
			if f := h.footer(); !strings.Contains(f, tt.footer) || strings.Contains(f, "is out") {
				t.Errorf("%s: the footer says %q, want what it said, with %q", tt.name, f, tt.footer)
			}
			h.press(tt.shut...)
			h.wantFooter(releaseNotice)
		}
	})
}

// TestReleaseNoticeAfterUpdating isn't given once Update todomux, which says
// what the latest release is itself, has been chosen.
func TestReleaseNoticeAfterUpdating(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newRelease()
		close(u.release)
		h := start(t, localtest.New(t), 160, 24, tui.WithUpdater(u), tui.WithReleaseNotice(true))
		h.update()
		h.wantScreen("Updated to v0.2.0")
		h.find(u)
		h.press("down")
		h.noScreen("is out")
	})
}

// TestReleaseNoticeTurnedOff isn't given once the setting says so, though
// the app looked.
func TestReleaseNoticeTurnedOff(t *testing.T) {
	test(t, func(t *testing.T) {
		u, f := newRelease(), newFakeSettings()
		f.list = append(f.list, tui.Setting{Key: "updates", Label: "Updates", Value: "notify", Values: []string{"manual", "notify"}})
		h := start(t, localtest.New(t), 120, 40, tui.WithUpdater(u), tui.WithReleaseNotice(true), tui.WithSettings(f))
		h.openSettings(f, "updates")
		h.press("enter", "esc")
		if f.value("updates") != "manual" {
			t.Fatalf("updates = %q, want manual", f.value("updates"))
		}
		h.find(u)
		h.noScreen("is out")
	})
}

// TestReleaseNoticeAcrossServers looks once, whichever tasks the app shows
// when it hears of the release: changing them doesn't wait for the check.
func TestReleaseNoticeAcrossServers(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newRelease()
		m := startMachine(t, tui.WithUpdater(u), tui.WithReleaseNotice(true))
		m.press(":")
		m.typeText("connect")
		m.press("enter")
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen("Report")
		m.find(u)
		m.press("down")
		m.wantFooter(releaseNotice)
		if u.looked != 1 {
			t.Errorf("looked %d times, want once", u.looked)
		}
	})
}

// TestReleaseNoticeKeys names the palette's key as it is bound, or the
// command when it has none.
func TestReleaseNoticeKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		for _, tt := range []struct {
			keys []string
			want string
		}{
			{[]string{"P"}, "choose Update todomux in the P palette"},
			{[]string{}, "run todomux update"},
		} {
			k, err := keymap.Standard().WithOverrides(map[string][]string{"palette.open": tt.keys})
			if err != nil {
				t.Fatal(err)
			}
			u := newRelease()
			h := start(t, localtest.New(t), 80, 24, tui.WithKeymap(k), tui.WithUpdater(u), tui.WithReleaseNotice(true))
			h.find(u)
			h.wantFooter("todomux v0.2.0 is out: " + tt.want)
		}
	})
}
