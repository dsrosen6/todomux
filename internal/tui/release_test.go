package tui_test

import (
	"errors"
	"slices"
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
	u.news, u.found = tui.UpdateNews{Latest: "v0.2.0"}, make(chan struct{})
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
		h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))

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
		h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(newRelease()), tui.WithUpdates(tui.UpdatesNotify))
		h.press("q")
		if !h.quit {
			t.Error("q didn't quit while the check hung")
		}
	})
}

// TestReleaseNoticeNothingToSay says nothing when there is no newer release,
// and by default doesn't look.
func TestReleaseNoticeNothingToSay(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.2.0", "v0.2.0")
		h := start(t, localtest.New(t), 80, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))
		h.wantFooter("? help")
		h.noScreen("is out")
		if u.looked != 1 || u.auto {
			t.Errorf("looked %d times, want once, and nothing installed", u.looked)
		}

		u = newUpdater("v0.1.0", "v0.2.0")
		u.news = tui.UpdateNews{Latest: "v0.2.0"}
		h = start(t, newRemote(localtest.New(t)), 80, 24, tui.WithUpdater(u))
		h.noScreen("is out")
		if u.looked != 0 || u.followed != 0 {
			t.Errorf("looked %d and followed the server %d times by default, want never", u.looked, u.followed)
		}
		start(t, localtest.New(t), 80, 24, tui.WithUpdates(tui.UpdatesNotify)) // with no updater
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
			h := start(t, localtest.New(t), 120, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))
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
		h := start(t, localtest.New(t), 160, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))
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
		h := start(t, localtest.New(t), 120, 40, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify), tui.WithSettings(f))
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
		m := startMachine(t, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))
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
			h := start(t, localtest.New(t), 80, 24, tui.WithKeymap(k), tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))
			h.find(u)
			h.wantFooter("todomux v0.2.0 is out: " + tt.want)
		}
	})
}

// TestUpdateNews words what the app did or found by itself.
func TestUpdateNews(t *testing.T) {
	const notes = "https://example.com/releases"
	for _, tt := range []struct {
		news tui.UpdateNews
		want string
	}{
		{tui.UpdateNews{Latest: "v0.4.0", Server: "v0.3.0"}, "todomux v0.4.0 is out, and the server runs v0.3.0: choose Update todomux in the : palette"},
		{tui.UpdateNews{Server: "v0.3.0"}, "The server runs the newer v0.3.0: choose Update todomux in the : palette"},
		{tui.UpdateNews{Installed: "v0.4.0"}, "Updated to v0.4.0: quit and reopen todomux to use it"},
		{tui.UpdateNews{Installed: "v0.4.0", Breaking: true, Notes: notes}, "Updated to v0.4.0, with breaking changes (see the release notes): quit and reopen todomux to use it. " + notes},
		{tui.UpdateNews{Installed: "v0.4.0", Notes: notes}, "Updated to v0.4.0: quit and reopen todomux to use it. It may have breaking changes: see " + notes},
		{tui.UpdateNews{Failed: errors.New("couldn't update todomux to v0.4.0: it took too long")}, "Couldn't update todomux to v0.4.0: it took too long"},
	} {
		test(t, func(t *testing.T) {
			u := newUpdater("v0.1.0", "v0.4.0")
			u.news = tt.news
			h := start(t, localtest.New(t), 160, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesAuto))
			h.wantFooter(tt.want)
			if !u.auto {
				t.Error("it wasn't allowed to install anything")
			}
			h.press("down")
			h.wantFooter("? help")
		})
	}
}

// TestUpdateNewsInTurn says one thing at a time.
func TestUpdateNewsInTurn(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newRelease()
		u.news.Server = "v0.1.5"
		u.server = tui.UpdateNews{Installed: "v0.1.5"}
		h := start(t, newRemote(localtest.New(t)), 160, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesAuto))
		h.find(u)
		h.wantScreen("Updated to v0.1.5")
		h.press("down")
		h.wantScreen("todomux v0.2.0 is out, and the server runs v0.1.5")
		h.press("down")
		h.wantFooter("? help")
	})
}

// TestFollowServer compares todomux with its server whenever it connects or
// is refused, and not without one.
func TestFollowServer(t *testing.T) {
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.2.0")
		o := startOnline(t, localtest.New(t), 160, 24, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesAuto))
		want := func(when string, n int) {
			t.Helper()
			if u.followed != n {
				t.Errorf("%s: compared %d times, want %d", when, u.followed, n)
			}
		}
		want("connected", 1)
		o.drop(errUnreachable)
		want("disconnected", 1)
		o.drop(nil)
		want("connected again", 2)
		u.server = tui.UpdateNews{Installed: "v0.2.0"}
		o.drop(errToken)
		want("refused", 3)
		o.wantScreen("Updated to v0.2.0: quit and reopen todomux to use it")
	})
	test(t, func(t *testing.T) {
		u := newUpdater("v0.1.0", "v0.2.0")
		m := startMachine(t, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesNotify))
		if u.followed != 0 {
			t.Errorf("compared %d times without a server", u.followed)
		}
		m.open()
		m.paste(nasCode)
		m.press("enter")
		if u.followed != 1 || u.looked != 1 {
			t.Errorf("compared %d times and looked %d, want once each", u.followed, u.looked)
		}
	})
}

// TestUpdateNewsAtLaunch says what was installed though the server refuses
// this todomux, over the dialog that is all there is; what is only a notice
// waits, as the dialog says that the server runs another version.
func TestUpdateNewsAtLaunch(t *testing.T) {
	for _, updates := range []tui.Updates{tui.UpdatesNotify, tui.UpdatesAuto} {
		test(t, func(t *testing.T) {
			u := newUpdater("v0.1.0", "v0.2.0")
			close(u.release)
			u.news, u.server = tui.UpdateNews{Latest: "v0.2.0"}, tui.UpdateNews{Server: "v0.1.1"}
			if updates == tui.UpdatesAuto {
				u.server = tui.UpdateNews{Installed: "v0.1.1"}
			}
			m := startRefused(t, errOtherVersion, tui.WithUpdater(u), tui.WithUpdates(updates))
			if updates == tui.UpdatesAuto {
				m.wantScreen(serverTitle, "Updated to v0.1.1: quit and reopen todomux to use it")
				m.press("down")
			}
			m.wantFooter("enter select · q quit · ? help")

			// Refused again, once more; and once it isn't, the notice comes.
			m.c.fail = errOtherVersion
			m.press("home", "enter")
			if u.followed != 2 {
				t.Errorf("%s: compared %d times, want twice", updates, u.followed)
			}
			u.server = tui.UpdateNews{}
			m.press("home", "enter")
			m.wantScreen("Report")
			for range 3 {
				if strings.Contains(m.footer(), "v0.2.0 is out") {
					return
				}
				m.press("down")
			}
			t.Errorf("%s: the notice never came", updates)
		})
	}
}

// TestUpdateNewsIsSaidWhateverTheSetting is what was installed: the user has
// to hear of it, even once the setting is manual or Update todomux chosen.
func TestUpdateNewsIsSaidWhateverTheSetting(t *testing.T) {
	test(t, func(t *testing.T) {
		u, f := newRelease(), newFakeSettings()
		u.news = tui.UpdateNews{Installed: "v0.2.0"}
		f.list = append(f.list, tui.Setting{Key: "updates", Label: "Updates", Value: "auto", Values: []string{"manual", "notify", "auto"}})
		h := start(t, localtest.New(t), 120, 40, tui.WithUpdater(u), tui.WithUpdates(tui.UpdatesAuto), tui.WithSettings(f))
		h.openSettings(f, "updates")
		h.press("enter", "esc")
		if f.value("updates") != "manual" || !slices.Equal(u.installed, nil) {
			t.Fatalf("updates = %q, installed %v", f.value("updates"), u.installed)
		}
		h.find(u)
		h.wantScreen("Updated to v0.2.0")
	})
}
