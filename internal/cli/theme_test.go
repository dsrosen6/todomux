package cli_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/tui/theme"
)

// fileAt is what the file at path holds, in one line.
func fileAt(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

// TestColors shows that each entry of colors counts by itself, in the theme
// and in what is said of it, and that r takes out just the bad ones.
func TestColors(t *testing.T) {
	h := newHarness(t)
	s, got := ignored(t, h, `{
		"dark_theme": "nrod",
		"colors": {"accent": "#FF9E64", "Border": 8, "bordr": "8", "text": "red", "faint": "256", "muted": null, "done": "2", "done": "2.5"},
		"light_theme": "nord-light",
		"keys": {"task.ad": ["n"]},
		"theme": "lihgt"
	}`)
	const allowed = `(a hex color such as "#FF9E64", or a terminal color number from 0 to 255), using the theme's own`
	want := []string{
		`dark_theme: "nrod" isn't valid (todomux, catppuccin-frappe, catppuccin-macchiato, catppuccin-mocha, tokyo-night, tokyo-night-storm, tokyo-night-moon, gruvbox-dark or nord), using todomux`,
		"colors: bordr: not a color todomux knows (background, accent, border, text, muted, faint, done, warning, selection, stripe, gray, red, orange, yellow, green, blue, purple or pink)",
		`colors: text: "red" isn't valid ` + allowed,
		`colors: faint: "256" isn't valid ` + allowed,
		`colors: muted: null isn't valid ` + allowed,
		`colors: done: "2.5" isn't valid ` + allowed,
		"keys: task.ad: not an action todomux knows (the names are in docs/keys.md at github.com/dsrosen6/todomux)",
		`theme: "lihgt" isn't valid (auto, dark, light or terminal), using auto`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("ignored:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	choice := s.Config().Theme()
	same := theme.Choice{Mode: theme.Auto, Dark: "todomux", Light: "nord-light", Colors: map[string]string{"accent": "#FF9E64", "border": "8", "done": "2"}}
	if choice.Theme(false) != same.Theme(false) || choice.Theme(true) != same.Theme(true) {
		t.Errorf("the theme is %+v, want %+v", choice, same)
	}

	if err := s.RemoveLines(linesOf(s.Problems())); err != nil {
		t.Fatal(err)
	}
	if got, want := fileAt(t, h.configFile()), `{ "colors": { "accent": "#FF9E64", "Border": 8, "done": "2" }, "light_theme": "nord-light" }`; got != want {
		t.Errorf("the file is now %s, want %s", got, want)
	}
	if left := texts(s.Problems()); len(left) > 0 {
		t.Errorf("still ignored: %q", left)
	}
	if got := s.Config().Theme(); got.Theme(true) != same.Theme(true) {
		t.Errorf("the theme is now %+v", got)
	}
}

// TestColorsAreAllBad shows that colors goes when nothing of it is left, and
// that one that isn't an object is one problem.
func TestColorsAreAllBad(t *testing.T) {
	for _, file := range []string{`{"colors": {"akcent": "1"}, "mouse": false}`, `{"colors": ["red"], "mouse": false}`} {
		h := newHarness(t)
		s, got := ignored(t, h, file)
		if len(got) != 1 || !strings.HasPrefix(got[0], "colors: ") {
			t.Errorf("%s: ignored %q, want one line about colors", file, got)
		}
		if err := s.RemoveLines(linesOf(s.Problems())); err != nil {
			t.Fatal(err)
		}
		if got := fileAt(t, h.configFile()); got != `{ "mouse": false }` {
			t.Errorf("%s: the file is now %q", file, got)
		}
	}
}

// TestSettingsDontSetColors shows that colors is the file's alone, as keys
// is.
func TestSettingsDontSetColors(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "")
	if _, err := s.Set("colors", "{}"); err == nil {
		t.Error("colors can be set")
	}
	if _, err := s.Set("light_theme", "nord"); err == nil {
		t.Error("a dark theme can be set as the light one")
	}
	if cfg, err := s.Set("light_theme", "nord-light"); err != nil || cfg.LightTheme != "nord-light" {
		t.Errorf("light_theme: %v, %v", cfg.LightTheme, err)
	}
}

// TestShowTheme shows that what is printed is in the theme the app has, and
// that the terminal is asked for its background only when that matters.
func TestShowTheme(t *testing.T) {
	const (
		dark  = "\x1b[38;2;205;214;244m"
		latte = "\x1b[38;2;76;79;105m"
	)
	tests := []struct {
		name   string
		config string
		colors colorprofile.Profile
		light  bool
		want   string // before the first task's title, in full color
		asked  bool
	}{
		{"auto, dark", `{"light_theme": "catppuccin-latte"}`, colorprofile.TrueColor, false, dark, true},
		{"auto, light", `{"light_theme": "catppuccin-latte"}`, colorprofile.TrueColor, true, latte, true},
		{"dark", `{"theme": "dark"}`, colorprofile.TrueColor, true, dark, false},
		{"light", `{"theme": "light", "light_theme": "catppuccin-latte"}`, colorprofile.TrueColor, false, latte, false},
		{"terminal", `{"theme": "terminal"}`, colorprofile.TrueColor, true, "", false},
		{"colors", `{"theme": "terminal", "colors": {"text": "208"}}`, colorprofile.TrueColor, true, "\x1b[38;5;208m", false},
		{"no colors", `{"theme": "auto"}`, colorprofile.ASCII, true, "\x1b[m", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newShowing(t)
			s.writeConfig(s.configFile(), tt.config)
			asked := false
			s.terminal = &cli.Terminal{Width: 80, Colors: tt.colors, Light: func() bool { asked = true; return tt.light }}
			for _, args := range [][]string{{"show", "Today"}, {"show", "Board"}} {
				out := s.run(args...).stdout
				title := "Invoice"
				if args[1] == "Today" {
					title = "[ ] Invoice"
				}
				before, _, found := strings.Cut(out, title)
				if !found || tt.want != "" && !strings.HasSuffix(before, tt.want) || tt.want == "" && strings.HasSuffix(before, "m") {
					t.Errorf("%q printed %q, want %q before the title", args, out, tt.want)
				}
			}
			if asked != tt.asked {
				t.Errorf("asked for the background: %t, want %t", asked, tt.asked)
			}
			// Nothing is asked when no colors are printed.
			asked = false
			s.env["NO_COLOR"] = "1"
			s.run("show", "Today")
			s.env["NO_COLOR"] = ""
			s.run("show", "Today", "--json")
			if asked {
				t.Error("asked for the background with nothing to color")
			}
		})
	}
}
