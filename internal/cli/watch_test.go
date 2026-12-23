package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
)

// follower waits for changes to the config file as the app does, on a
// clock of the test's bubble.
type follower struct {
	t    *testing.T
	s    *cli.Settings
	news chan error
}

// follow runs fn with the settings of an app started with file as its config
// file, waiting for changes to it.
func follow(t *testing.T, h *harness, file string, fn func(f *follower)) {
	t.Helper()
	s := settingsOf(t, h, file)
	synctest.Test(t, func(t *testing.T) {
		f := &follower{t: t, s: s, news: make(chan error, 100)}
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				err := s.Changed(ctx)
				if ctx.Err() != nil {
					return
				}
				f.news <- err
			}
		}()
		fn(f)
		stop()
		<-done
	})
}

// told returns what the app is told within two seconds.
func (f *follower) told() []error {
	synctest.Sleep(2 * time.Second)
	var out []error
	for len(f.news) > 0 {
		out = append(out, <-f.news)
	}
	return out
}

// wantChange fails the test unless the app is told once of good settings.
func (f *follower) wantChange(what string) {
	f.t.Helper()
	if got := f.told(); len(got) != 1 || got[0] != nil {
		f.t.Errorf("%s: told %v, want a change", what, got)
	}
}

// wantProblem fails the test unless the app is told once of a problem that
// says each of want.
func (f *follower) wantProblem(what string, want ...string) {
	f.t.Helper()
	got := f.told()
	if len(got) != 1 || got[0] == nil {
		f.t.Errorf("%s: told %v, want a problem", what, got)
		return
	}
	for _, w := range want {
		if !strings.Contains(got[0].Error(), w) {
			f.t.Errorf("%s: told %q, want it to say %q", what, got[0], w)
		}
	}
	wantNoSecret(f.t, got[0].Error())
}

func (f *follower) wantQuiet(what string) {
	f.t.Helper()
	if got := f.told(); len(got) != 0 {
		f.t.Errorf("%s: told %v, want nothing", what, got)
	}
}

func (f *follower) want(key, value string) {
	f.t.Helper()
	if got := valueOf(f.s, key); got != value {
		f.t.Errorf("%s = %s, want %s", key, got, value)
	}
}

func TestChangedFollowsTheFile(t *testing.T) {
	h := newHarness(t)
	follow(t, h, "", func(f *follower) { // no file at launch
		f.wantQuiet("nothing done")
		h.writeConfig(h.configFile(), `{"date_format": "us", "keys": {"app.quit": ["Q"]}}`)
		f.wantChange("a file made")
		f.want("date_format", "us")
		if got := f.s.Config().Keys["app.quit"]; len(got) != 1 || got[0] != "Q" {
			t.Errorf("keys = %v, want the file's", f.s.Config().Keys)
		}
		h.writeConfig(h.configFile(), `{ "keys": {"app.quit": ["Q"]}, "date_format": "us", "mouse": true }`)
		f.wantQuiet("the same settings, written otherwise")

		// An editor that replaces the file by renaming another over it.
		other := h.configFile() + "~"
		h.writeConfig(other, `{"date_format": "eu"}`)
		if err := os.Rename(other, h.configFile()); err != nil {
			t.Fatal(err)
		}
		f.wantChange("a file renamed into place")
		f.want("date_format", "eu")

		// The same length and time of change as before.
		info, err := os.Stat(h.configFile())
		if err != nil {
			t.Fatal(err)
		}
		h.writeConfig(h.configFile(), `{"date_format": "us"}`)
		if err := os.Chtimes(h.configFile(), info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
		f.wantChange("a file that looks the same")
		f.want("date_format", "us")

		if err := os.Remove(h.configFile()); err != nil {
			t.Fatal(err)
		}
		f.wantChange("no file any more")
		f.want("date_format", "iso")

		h.writeConfig(h.configFile(), `{"date_format": "us"}`)
		f.wantChange("a file again")
		h.writeConfig(h.configFile(), ``)
		f.wantChange("an empty file")
		f.want("date_format", "iso")
	})
}

func TestChangedWaitsForAWholeFile(t *testing.T) {
	h := newHarness(t)
	follow(t, h, `{"date_format": "us"}`, func(f *follower) {
		// Written in pieces, or by way of no file, between looks.
		for _, s := range []string{``, `{"date_f`, `{"date_format": "eu"}`} {
			h.writeConfig(h.configFile(), s)
			synctest.Sleep(500 * time.Millisecond)
		}
		f.wantChange("written in pieces")
		f.want("date_format", "eu")
		if err := os.Remove(h.configFile()); err != nil {
			t.Fatal(err)
		}
		synctest.Sleep(500 * time.Millisecond)
		h.writeConfig(h.configFile(), `{"date_format": "us"}`)
		f.wantChange("removed and written again")
		f.want("date_format", "us")
	})
}

func TestChangedKeepsWhatIsInUse(t *testing.T) {
	h := newHarness(t)
	good := `{"date_format": "us", "mouse": false}`
	follow(t, h, good, func(f *follower) {
		for _, tt := range []struct{ file, want string }{
			{`{"date_format": "eu",`, "config.json not used"},
			{`{"date_format": "eu", "db": ""}`, `key "db": got "", want a file path`},
			{`{"date_format": "eu", "token": "hunter2 hunter2"}`, `key "token": want`},
		} {
			h.writeConfig(h.configFile(), tt.file)
			f.wantProblem(tt.file, tt.want)
			f.wantQuiet("still bad")
			f.want("date_format", "us")
			f.want("mouse", "false")
		}
		h.writeConfig(h.configFile(), good)
		f.wantChange("put right") // so that what was said can go
		f.want("date_format", "us")

		if os.Getuid() != 0 {
			if err := os.Chmod(h.configFile(), 0); err != nil {
				t.Fatal(err)
			}
			f.wantProblem("unreadable", "permission denied")
			f.want("date_format", "us")
		}
	})
}

// TestChangedIgnoresBadLines shows that a line that can't be used costs an
// open app only that line, and is told once.
func TestChangedIgnoresBadLines(t *testing.T) {
	h := newHarness(t)
	follow(t, h, `{"number_style": "thin", "mouse": false, "keys": {"task.add": ["n"]}}`, func(f *follower) {
		h.writeConfig(h.configFile(), `{"date_format": "us", "number_style": "big", "mouse": false, "keys": {"task.add": ["N"], "app.quti": ["x"]}}`)
		f.wantProblem("bad lines", "config.json has 2 problems: ", `number_style: "big" isn't valid (solid, thin or plain), using solid; keys: app.quti: not an action todomux knows (the names are in docs/keys.md at github.com/dsrosen6/todomux)`)
		f.want("date_format", "us")
		f.want("number_style", "solid")
		f.want("mouse", "false")
		if got := f.s.Config().Keys; len(got) != 1 || got["task.add"][0] != "N" {
			t.Errorf("keys = %v, want the good one", got)
		}
		f.wantQuiet("still bad")

		// Another change says nothing of what has been told.
		h.writeConfig(h.configFile(), `{"date_format": "eu", "number_style": "big", "mouse": false, "keys": {"task.add": ["N"], "app.quti": ["x"]}}`)
		f.wantChange("another setting")
		f.want("date_format", "eu")
		h.writeConfig(h.configFile(), `{"number_style": "big"}`)
		f.wantProblem("one left", `config.json: number_style: "big"`)
		f.want("date_format", "iso")

		// A file that can't be used at all changes nothing, and what is
		// ignored is told again once it can be.
		h.writeConfig(h.configFile(), `{"number_style": "big", "date_format": "us", "token": "hunter2 hunter2"}`)
		f.wantProblem("a bad token", "config.json not used", `key "token"`)
		f.want("date_format", "iso")
		h.writeConfig(h.configFile(), `{"number_style": "big", "date_format": "us"}`)
		f.wantProblem("without it", "number_style")
		f.want("date_format", "us")
		h.writeConfig(h.configFile(), `{"date_format": "us"}`)
		f.wantChange("put right")
	})
}

func TestChangedLeavesOverriddenSettings(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_DATE_FORMAT"] = "eu"
	follow(t, h, "", func(f *follower) {
		h.writeConfig(h.configFile(), `{"date_format": "us"}`)
		f.wantQuiet("a setting set by the environment")
		f.want("date_format", "eu")
		h.writeConfig(h.configFile(), `{"date_format": "us", "time_format": "12h"}`)
		f.wantChange("another setting")
		f.want("date_format", "eu")
		if _, err := f.s.Set("date_format", "us"); err == nil || !strings.Contains(err.Error(), "TODOMUX_DATE_FORMAT") {
			t.Errorf("Set = %v, want it refused still", err)
		}
	})
}

// TestChangedLeavesTheSource shows that where the tasks come from stays as
// it was at launch, with nothing said about it.
func TestChangedLeavesTheSource(t *testing.T) {
	h := newHarness(t)
	follow(t, h, `{"db": "`+filepath.Join(h.home, "a.db")+`"}`, func(f *follower) {
		was := f.s.Config()
		for _, file := range []string{
			`{"db": "/nowhere/b.db", "token": "hunter2"}`,
			`{"server": "` + setupCode(t) + `"}`,
			`{"server": "hunter2"}`,
		} {
			h.writeConfig(h.configFile(), file)
			f.wantQuiet("another source")
		}
		h.writeConfig(h.configFile(), `{"server": "hunter2", "mouse": false}`)
		f.wantChange("with another setting")
		now := f.s.Config()
		if now.DB != was.DB || now.Server != was.Server || now.Token != was.Token || now.Mouse {
			t.Errorf("config = %+v, want the source of %+v and no mouse", now, was)
		}
		if _, err := f.s.Set("mouse", "true"); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, h.configFile()); !strings.Contains(got, `"server": "hunter2"`) || strings.Contains(got, `"db"`) {
			t.Errorf("file = %s, want its own server kept and no db of the app's", got)
		}
	})
}

func TestChangedAndTheMenu(t *testing.T) {
	h := newHarness(t)
	follow(t, h, `{}`, func(f *follower) {
		set := func(key, value string) {
			t.Helper()
			if _, err := f.s.Set(key, value); err != nil {
				t.Fatal(err)
			}
		}
		set("mouse", "false")
		f.wantQuiet("the menu's own change")

		// Both at once: neither is lost.
		h.writeConfig(h.configFile(), `{"mouse": false, "date_format": "us"}`)
		set("time_format", "12h")
		f.want("time_format", "12h")
		f.wantChange("a change beside the menu's")
		f.want("date_format", "us")
		f.want("time_format", "12h")
		f.want("mouse", "false")

		// A change here while what was found isn't settled yet.
		h.writeConfig(h.configFile(), `{"date_format": "eu"}`)
		synctest.Sleep(600 * time.Millisecond)
		set("number_style", "plain")
		f.want("number_style", "plain")
		f.wantChange("a change just before the menu's")
		f.want("date_format", "eu")
		f.want("number_style", "plain")

		// Beside a bad line, the menu's change is saved and used, and the
		// problem isn't told again for it.
		h.writeConfig(h.configFile(), `{"date_format": "eu", "number_style": "plain", "task_page_size": "huge"}`)
		f.wantProblem("a bad value", "task_page_size")
		set("mouse", "false")
		f.want("mouse", "false")
		f.wantQuiet("the menu's change to a bad file")
		f.want("mouse", "false")
		set("task_page_size", "full")
		f.wantChange("put right by the menu")
		f.want("task_page_size", "full")

		h.writeConfig(h.configFile(), `{"mouse": `)
		f.wantProblem("a broken file", "not used")
		if _, err := f.s.Set("mouse", "true"); err == nil {
			t.Error("Set wrote over a broken file")
		}
	})
}

func TestSettingsThroughSymlinks(t *testing.T) {
	h := newHarness(t)
	dotfiles := filepath.Join(h.home, "dotfiles")
	real := filepath.Join(dotfiles, "todomux.json")
	h.writeConfig(real, `{"mouse": false}`)
	if err := os.MkdirAll(filepath.Dir(h.configFile()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../dotfiles/todomux.json", h.configFile()); err != nil {
		t.Fatal(err)
	}
	follow(t, h, "", func(f *follower) {
		f.want("mouse", "false")
		h.writeConfig(real, `{"mouse": false, "date_format": "us"}`)
		f.wantChange("the file it leads to")
		f.want("date_format", "us")
		if _, err := f.s.Set("date_format", "eu"); err != nil {
			t.Fatal(err)
		}
		f.wantQuiet("the menu's own change")
		if info, err := os.Lstat(h.configFile()); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("the link is now %v, %v", info, err)
		}
		if got := readFile(t, real); !strings.Contains(got, `"eu"`) {
			t.Errorf("the file it leads to = %s, want the change in it", got)
		}
		other := filepath.Join(dotfiles, "other.json")
		h.writeConfig(other, `{"date_format": "iso"}`)
		if err := errors.Join(os.Remove(h.configFile()), os.Symlink(other, h.configFile())); err != nil {
			t.Fatal(err)
		}
		f.wantChange("a link to another file")
		f.want("date_format", "iso")
		f.want("mouse", "true")
	})
}

func TestRefresh(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, `{}`)
	h.writeConfig(h.configFile(), `{"week_start": "sunday"}`)
	if err := s.Refresh(); err != nil || s.Config().Weekday() != time.Sunday {
		t.Errorf("Refresh = %v, the week starts on %v; want Sunday", err, s.Config().Weekday())
	}
	h.writeConfig(h.configFile(), `{"week_start": "monday", "token": " "}`)
	for range 2 { // for as long as it lasts
		if err := s.Refresh(); err == nil || !strings.Contains(err.Error(), "token") || s.Config().Weekday() != time.Sunday {
			t.Errorf("Refresh = %v, the week starts on %v; want a problem and Sunday kept", err, s.Config().Weekday())
		}
	}
	h.writeConfig(h.configFile(), `{"week_start": "friday"}`)
	if err := s.Refresh(); err != nil || len(s.Problems().List) != 1 || s.Config().Weekday() != time.Monday {
		t.Errorf("Refresh = %v, ignoring %v, the week starts on %v; want friday ignored and Monday", err, s.Problems().List, s.Config().Weekday())
	}
	h.writeConfig(h.configFile(), `{}`)
	if err := s.Refresh(); err != nil || len(s.Problems().List) != 0 || s.Config().Weekday() != time.Monday {
		t.Errorf("Refresh = %v, the week starts on %v; want Monday", err, s.Config().Weekday())
	}
}
