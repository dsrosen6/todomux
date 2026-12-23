package tui_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

const problemsTitle = "Config problems"

var (
	badStyle   = tui.ConfigProblem{Name: "number_style", Wrong: `"big" isn't valid`, Allowed: "solid, thin or plain", Using: "solid", Line: "1"}
	badColour  = tui.ConfigProblem{Name: "colour", Wrong: "not a setting todomux knows", Line: "2"}
	badBinding = tui.ConfigProblem{Name: "keys: task.edit", Wrong: `"space" in checklist is already bound to task.toggle-check`, Using: "enter, e", Line: "3"}
	badEnv     = tui.ConfigProblem{Name: "TODOMUX_SCROLL_INDICATOR", Wrong: `"markers" isn't valid`, Allowed: "both, scrollbar or position", Using: "both", Variable: true}

	openFile = tui.ConfigProblem{Wrong: "it holds a token and a connection code, and others on this machine can read it",
		Allowed: "`chmod 600 ~/.config/todomux/config.json` keeps it to you", Warning: true}
	shortToken  = tui.ConfigProblem{Name: "TODOMUX_TOKEN", Wrong: "shorter than 16 characters, so it may be guessed", Allowed: "`openssl rand -hex 32` makes a good one", Variable: true, Warning: true}
	missingFile = tui.ConfigProblem{Wrong: "there is no such file", Using: "the defaults", Warning: true}
)

func withProblems(list ...tui.ConfigProblem) *fakeSettings {
	f := newFakeSettings()
	f.problems = tui.ConfigProblems{File: "config.json", Path: "~/.config/todomux/config.json", List: list}
	return f
}

func TestGoldenConfigProblems(t *testing.T) {
	for name, list := range map[string][]tui.ConfigProblem{
		"config-problems":          {badStyle, badColour},
		"config-problems-all":      {badStyle, badColour, badBinding, badEnv},
		"config-problems-variable": {badEnv},
		"config-problems-warnings": {badColour, openFile, shortToken},
	} {
		goldenWith(t, name, []tui.Option{tui.WithSettings(withProblems(list...))}, nil, func(*harness) {})
	}
}

func TestConfigProblemsAtLaunch(t *testing.T) {
	test(t, func(t *testing.T) {
		f := withProblems(badStyle, badColour)
		h := startTrips(t, f)
		h.wantModal(problemsTitle, "These lines in config.json were ignored:", `number_style "big" isn't valid using solid`, "(solid, thin or plain)",
			"colour not a setting todomux knows", "~/.config/todomux/config.json")
		h.wantFooter("d remove these lines · esc close · ? help")
		h.press("?")
		h.wantModal("Help", "d, delete remove bad lines")
		h.press("esc", "esc")
		h.noScreen(problemsTitle)

		// Once only: neither a setting changed here nor one changed
		// elsewhere opens it again.
		f.elsewhere("date_format", "us")
		h.later()
		h.wantScreen("12/15/2026")
		h.noScreen(problemsTitle)
		if f.removed != nil {
			t.Errorf("removed %q, want the file left alone", f.removed)
		}

		h = startTrips(t, f)
		h.press("enter")
		h.noScreen(problemsTitle, "Help")
		h = startTrips(t, newFakeSettings())
		h.noScreen(problemsTitle)
	})
}

func TestConfigProblemsRemoved(t *testing.T) {
	test(t, func(t *testing.T) {
		f := withProblems(badStyle, badColour, badEnv)
		h := startTrips(t, f)
		f.fail = errors.New("config.json can't be written")
		h.press("d")
		h.wantScreen(problemsTitle, "config.json can't be written")
		f.fail = nil
		// What is in the file by now applies as well.
		f.list[f.index("date_format")].Value = "us"
		h.press("d")
		h.noScreen(problemsTitle)
		h.wantFooter("Removed 2 lines from config.json")
		h.wantScreen("12/15/2026")
		if want := []string{"1", "2"}; !slices.Equal(f.removed, want) {
			t.Errorf("removed %q, want %q", f.removed, want)
		}
	})
}

// With only a variable, there is nothing to remove.
func TestConfigProblemsVariable(t *testing.T) {
	test(t, func(t *testing.T) {
		f := withProblems(badEnv)
		h := startTrips(t, f)
		h.wantModal(problemsTitle, "This environment variable was ignored:", "TODOMUX_SCROLL_INDICATOR", "using both")
		h.noScreen("config.json")
		h.wantFooter("esc close · ? help")
		h.press("d")
		h.wantScreen(problemsTitle)
		if f.removed != nil {
			t.Errorf("removed %q, want nothing", f.removed)
		}
		h.press("esc")
		h.noScreen(problemsTitle)
	})
}

// Warnings have no line to remove, and the window follows them until there is
// nothing left to show.
func TestConfigWarnings(t *testing.T) {
	test(t, func(t *testing.T) {
		f := withProblems(openFile, shortToken)
		h := startTrips(t, f)
		h.wantModal(problemsTitle, "These work, but should be put right:", "config.json it holds a token", "TODOMUX_TOKEN shorter than 16", "~/.config/todomux/config.json")
		h.noScreen("ignored")
		h.wantFooter("esc close · ? help")
		h.press("d")
		if f.removed != nil {
			t.Errorf("removed %q, want nothing", f.removed)
		}
		f.problems.List = []tui.ConfigProblem{shortToken}
		f.tell(nil)
		h.later()
		h.wantModal(problemsTitle, "This works, but should be put right:", "TODOMUX_TOKEN")
		h.noScreen("config.json")
		f.problems.List = nil
		f.tell(nil)
		h.later()
		h.noScreen(problemsTitle)

		// Beside a line, only the line goes.
		f = withProblems(badColour, missingFile)
		h = startTrips(t, f)
		h.wantModal(problemsTitle, "This line in config.json was ignored:", "This works, but should be put right:", "there is no such file", "using the defaults")
		h.wantFooter("d remove this line · esc close · ? help")
		h.press("d")
		h.wantFooter("Removed 1 line from config.json")
		if want := []string{"2"}; !slices.Equal(f.removed, want) {
			t.Errorf("removed %q, want %q", f.removed, want)
		}
	})
}

// The window follows the file while it is open, and closes once nothing in
// it is wrong.
func TestConfigProblemsPutRightElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		f := withProblems(badStyle, badColour)
		h := startTrips(t, f)
		f.problems.List = []tui.ConfigProblem{badColour}
		f.tell(errors.New("config.json: colour: not a setting todomux knows"))
		h.later()
		h.wantModal(problemsTitle, "This line in config.json was ignored:", "colour")
		if got := h.modal(problemsTitle); strings.Contains(got, "number_style") {
			t.Errorf("window = %s, want only what is left", got)
		}
		f.problems.List = nil
		f.tell(nil)
		h.later()
		h.noScreen(problemsTitle, "colour")
	})
}

// Every problem can be read on a small terminal.
func TestConfigProblemsScroll(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startMachine(t, tui.WithSettings(withProblems(badStyle, badColour, badBinding, badEnv)))
		h.send(tea.WindowSizeMsg{Width: 44, Height: 14})
		seen := h.modal(problemsTitle)
		for range 10 {
			h.press("pgdown")
			seen += h.modal(problemsTitle)
		}
		for _, want := range []string{"number_style", "using solid", "colour", "task.edit", "using enter, e", "~/.config", "TODOMUX_"} {
			if !strings.Contains(seen, want) {
				t.Errorf("scrolling never shows %q:\n%s", want, seen)
			}
		}
	})
}

// The Server connection dialog comes first at a launch without its server.
func TestConfigProblemsAfterTheServer(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.connected("nas")
		m.c.src.Service, m.c.open = nil, nil
		f := withProblems(badStyle)
		m.start(t, tui.WithProblem(errNoAnswer), tui.WithSettings(f))
		m.wantScreen(serverTitle)
		m.noScreen(problemsTitle)
		m.press("enter")
		m.wantScreen(problemsTitle, "number_style", "Connected to nas")
		m.press("esc")
		m.wantScreen("Report")

		// Changing the source later doesn't bring it back.
		m.open()
		m.press("end", "enter")
		m.wantScreen("Milk")
		m.noScreen(problemsTitle)
	})
}

// TestBadLineElsewhere shows an open app taking what is good of a changed
// file and telling the rest in the footer, once there is room and without
// touching what is being typed.
func TestBadLineElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		h.press("a")
		h.typeText("Bus")
		f.list[f.index("date_format")].Value = "us"
		f.problems = tui.ConfigProblems{File: "config.json", List: []tui.ConfigProblem{badColour}}
		f.tell(errors.New("config.json: colour: not a setting todomux knows"))
		h.later()
		h.wantScreen("Bus", "2026-12-15", "config.json: colour")
		h.noScreen(problemsTitle)
		// Another change leaves it, as it is still so.
		f.elsewhere("time_format", "12h")
		h.later()
		h.wantScreen("config.json: colour")
		h.typeText("es")
		h.wantScreen("Buses")
		h.noScreen("config.json: colour")
		h.press("esc")
		h.wantScreen("12/15/2026")
	})
}

// A window whose keys the user has changed says so.
func TestConfigProblemsRebound(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"config.remove-lines": {"X"}})
		if err != nil {
			t.Fatal(err)
		}
		f := withProblems(badStyle)
		f.keymap = &k
		h := startTrips(t, f, tui.WithKeymap(k))
		h.wantFooter("X remove this line · esc close · ? help")
		h.press("X")
		h.wantFooter("Removed 1 line from config.json")
		h.noScreen(problemsTitle)
	})
}

// The window works the same with the vim keymap, where a single d removes
// nothing.
func TestVimConfigProblems(t *testing.T) {
	test(t, func(t *testing.T) {
		k := keymap.Vim()
		f := withProblems(badStyle)
		f.keymap = &k
		h := startTrips(t, f, withVim())
		h.wantFooter("dd remove this line · esc close · ? help")
		h.press("d", "j")
		h.wantScreen(problemsTitle)
		if f.removed != nil {
			t.Errorf("a single d removed %q", f.removed)
		}
		h.press("d", "d")
		h.wantFooter("Removed 1 line from config.json")
		h.noScreen(problemsTitle)
	})
}
