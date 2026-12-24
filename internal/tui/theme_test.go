package tui_test

import (
	"errors"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/dsrosen6/todomux/internal/demo"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// wantTheme fails the test unless everything on screen is in a color of th,
// and text without any only where th has none for it.
func (h *harness) wantTheme(where string, th theme.Theme) {
	h.t.Helper()
	fgs := []string{sgr(th.Accent), sgr(th.Border), sgr(th.Text), sgr(th.Muted), sgr(th.Faint), sgr(th.Done), sgr(th.Warning), sgr(th.Selection)}
	for _, c := range todo.Colors() {
		fgs = append(fgs, sgr(th.Option(string(c))))
	}
	bgs := []string{"", sgr(th.Accent), sgr(th.Selection), sgr(th.Stripe), sgr(th.Cell)}
	for y := range strings.Count(h.m.View().Content, "\n") + 1 {
		for x, c := range cells(h.rawLine(y)) {
			plain := c.fg == "" && c.text == " " && !c.reversed && !c.underlined
			if !plain && !slices.Contains(fgs, c.fg) || !slices.Contains(bgs, c.bg) || c.ul != "" && c.ul != sgr(th.Border) && c.ul != sgr(th.Accent) {
				h.t.Errorf("%s: the cell at %d, %d isn't in the theme's colors: %+v\n%s", where, x, y, c, h.screen())
				return
			}
		}
	}
}

// themedScreens are ways to have every part of the app on screen, over the
// demo's tasks.
var themedScreens = []struct {
	name string
	// typing is set when text is being typed there, for which a change of
	// the settings waits.
	typing bool
	open   func(h *harness)
}{
	{"canvas", false, func(*harness) {}},
	{"second canvas", false, func(h *harness) { h.press("]") }},
	{"third canvas", false, func(h *harness) { h.press("]", "]") }},
	{"last canvas", false, func(h *harness) { h.press("[") }},
	{"empty widget", false, func(h *harness) { h.press("ctrl+w", "|") }},
	{"zoomed", false, func(h *harness) { h.press("z", "space", "down") }},
	{"selected", false, func(h *harness) { h.press("s", "down", "down", "space") }},
	{"selected in a table", false, func(h *harness) { h.press("tab", "s", "down", "down", "right") }},
	{"search", true, func(h *harness) { h.press("/"); h.typeText("e") }},
	{"kept search", false, func(h *harness) { h.press("/"); h.typeText("e"); h.press("enter", "tab") }},
	{"task page", false, func(h *harness) { h.press("o") }},
	{"editing", true, func(h *harness) { h.press("a"); h.typeText("x") }},
	{"help", false, func(h *harness) { h.press("?") }},
	{"settings", false, func(h *harness) { h.press(",") }},
	{"manager", false, func(h *harness) { h.press("M") }},
	{"confirm", false, func(h *harness) { h.press("M", "d") }},
	{"collection settings", false, func(h *harness) { h.press("M", "enter") }},
	{"options", false, func(h *harness) { h.press("tab"); h.openOptions("Priority") }},
	{"option colors", false, func(h *harness) { h.press("tab"); h.openOptions("Priority"); h.press("c") }},
	{"statuses", false, func(h *harness) { h.press("tab"); h.openOptions("Status"); h.press("down") }},
	{"status colors", false, func(h *harness) { h.press("tab"); h.openOptions("Status"); h.press("down", "c") }},
	{"browser", false, func(h *harness) { h.press("M", "enter", "down", "enter", "right") }},
	{"column menu", false, func(h *harness) { h.press("M", "enter", "down", "enter", "m") }},
	{"view settings", false, func(h *harness) { h.press("v") }},
	{"palette", true, func(h *harness) { h.press(":") }},
	{"trash", false, func(h *harness) { h.press("d", ":"); h.typeText("trash"); h.press("enter") }},
	{"assistant", false, (*harness).openAssistant},
	{"about", false, (*harness).openAbout},
	{"canvas picker", false, func(h *harness) { h.press("ctrl+w", "s") }},
	{"deleted", false, func(h *harness) { h.press("d") }},
	{"pending key", true, func(h *harness) { h.press("ctrl+w") }},
}

// seeded is the demo's tasks.
func seeded(t *testing.T) todo.Service {
	t.Helper()
	svc := localtest.New(t)
	if err := demo.Seed(t.Context(), svc, time.Now()); err != nil {
		t.Fatal(err)
	}
	return svc
}

// TestThemeEverywhere opens each part of the app, changes the theme there as
// the config file may at any time, and looks for anything left in another
// color, with every way a Table is divided.
func TestThemeEverywhere(t *testing.T) {
	own := map[string]string{"accent": "208", "border": "8"}
	themes := []struct {
		mode, light string
		colors      map[string]string
	}{{"light", "gruvbox-light", nil}, {"terminal", "todomux", nil}, {"light", "nord-light", own}}
	for i, s := range themedScreens {
		t.Run(s.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				to := themes[i%len(themes)]
				want := theme.Choice{Mode: theme.Mode(to.mode), Light: to.light, Colors: to.colors}.Theme(false)
				change := func(f *fakeSettings) {
					f.colors = to.colors
					f.elsewhere("theme", to.mode, "light_theme", to.light)
				}
				f := newFakeSettings()
				f.list[f.index("table_dividers")].Value = []string{"stripes", "underline", "full"}[i/len(themes)%3]
				opts := append(withAssistant(assistantSetup, nil), tui.WithSettings(f), withAbout(localAbout))
				h := start(t, seeded(t), 120, 40, append(opts, f.Options()...)...)
				s.open(h)
				h.wantTheme("before", defaultTheme)
				if s.typing {
					h.press("esc", "esc")
				}
				change(f)
				h.later()
				if s.typing {
					s.open(h)
				}
				h.wantTheme("after", want)
			})
		})
	}
}

func TestThemeOfTheOtherWindows(t *testing.T) {
	light := []tui.Option{tui.WithTheme(theme.Choice{Mode: theme.Light, Light: "gruvbox-light"})}
	want := theme.Choice{}.Named(true, "gruvbox-light")
	test(t, func(t *testing.T) {
		h := startTrips(t, withProblems(badStyle, badColour), light...)
		h.wantScreen(problemsTitle)
		h.wantTheme(problemsTitle, want)
		h.press("esc")
	})
	test(t, func(t *testing.T) {
		m := newMachine(t, nil).start(t, light...)
		m.open()
		m.wantTheme(connectTitle, want)
		m.paste("nonsense")
		m.press("enter")
		m.wantTheme("an error", want)
	})
	test(t, func(t *testing.T) {
		h, _ := vimTable(t, groceries...)
		f := newFakeSettings()
		vim := keymap.Vim()
		f.keymap = &vim
		h = start(t, h.svc, 80, 24, append(light, tui.WithKeymap(vim))...)
		h.press("/")
		h.typeText("br")
		h.wantTheme("vim search", want)
	})
}

// background is the terminal's answer.
func background(hex string) tea.Msg { return tea.BackgroundColorMsg{Color: lipgloss.Color(hex)} }

func TestThemeFollowsTheBackground(t *testing.T) {
	dark, light := defaultTheme, theme.Choice{}.Theme(true)
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		// Nothing waits for the answer, or for one that never comes.
		h.wantScreen("Flight")
		h.wantTheme("without an answer", dark)
		if h.asked != 1 || !h.m.View().ReportFocus {
			t.Fatalf("asked %d times at launch, want once, and to hear of the focus", h.asked)
		}
		h.send(background("#FAFAFA"))
		h.wantTheme("on a light background", light)
		h.press("down", "up")
		if h.asked != 1 {
			t.Errorf("asked %d times, want only at launch", h.asked)
		}
		h.send(tea.BlurMsg{})
		h.send(tea.FocusMsg{})
		if h.asked != 2 {
			t.Errorf("asked %d times, want again with the focus", h.asked)
		}
		h.wantTheme("until the answer", light)
		h.send(background("#101010"))
		h.wantTheme("on a dark background", dark)

		// Any other theme needs no asking, until auto is back.
		f.elsewhere("theme", "light")
		h.later()
		h.send(tea.FocusMsg{})
		h.wantTheme("light", light)
		if h.asked != 2 || h.m.View().ReportFocus {
			t.Errorf("asked %d times for a theme that doesn't depend on it", h.asked)
		}
		f.elsewhere("theme", "auto")
		h.later()
		if h.asked != 3 {
			t.Errorf("asked %d times, want again for auto", h.asked)
		}
	})
}

// TestThemeSurvivesTheSource shows that what is known of the terminal stays
// when the app goes to a server.
func TestThemeSurvivesTheSource(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, nil).start(t)
		m.send(background("#FFFFFF"))
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen("Report")
		m.wantTheme("at the server", theme.Choice{}.Theme(true))
		if m.asked != 1 {
			t.Errorf("asked %d times, want once", m.asked)
		}
	})
}

// fgOf is the color that text is drawn in.
func (h *harness) fgOf(text string) string {
	h.t.Helper()
	for y, l := range strings.Split(h.screen(), "\n") {
		if before, _, ok := strings.Cut(l, text); ok {
			return cells(h.rawLine(y))[len([]rune(before))].fg
		}
	}
	h.t.Fatalf("no %q on screen:\n%s", text, h.screen())
	return ""
}

func TestGoldenThemes(t *testing.T) {
	f := newFakeSettings()
	goldenWith(t, "themes", []tui.Option{tui.WithSettings(f)}, nil, func(h *harness) {
		h.openSettings(f, "dark_theme")
		h.press("enter", "down")
	})
}

// TestPaintBackground gives the terminal the theme's background while a list
// of themes is open, and with the paint_background setting always, but in
// auto mode only once the terminal has said what its own is, which an echo
// of the painted one doesn't change.
func TestPaintBackground(t *testing.T) {
	bg := func(name string, light bool) color.Color { return theme.Choice{}.Named(light, name).Background }
	painted := func(h *harness) color.Color { return h.m.View().BackgroundColor }
	same := func(a, b color.Color) bool {
		if a == nil || b == nil {
			return a == b
		}
		ar, ag, ab, _ := a.RGBA()
		br, bgr, bb, _ := b.RGBA()
		return ar == br && ag == bgr && ab == bb
	}
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		if got := painted(h); got != nil {
			t.Fatalf("without the setting the background is %v, want the terminal's own", got)
		}
		h.openSettings(f, "light_theme")
		h.press("enter", "down")
		if got, want := painted(h), bg("catppuccin-latte", true); !same(got, want) {
			t.Errorf("while catppuccin-latte is previewed the background is %v, want %v", got, want)
		}
		h.send(background("#EFF1F5")) // the echo, on getting the focus
		h.press("esc")
		if got := painted(h); got != nil {
			t.Errorf("once the list closes the background is %v, want the terminal's own", got)
		}
		h.wantTheme("after the echo, on a dark terminal", theme.Choice{}.Named(false, "todomux"))
	})
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		f.elsewhere("paint_background", "true")
		h.later()
		if got := painted(h); got != nil {
			t.Fatalf("before the terminal says what its background is, it is %v, want the terminal's own", got)
		}
		h.send(background("#FFFFFF"))
		if got, want := painted(h), bg("todomux", true); !same(got, want) {
			t.Errorf("on a light terminal the background is %v, want %v", got, want)
		}
		f.elsewhere("theme", "dark")
		h.later()
		if got, want := painted(h), bg("todomux", false); !same(got, want) {
			t.Errorf("in dark mode the background is %v, want %v", got, want)
		}
	})
}

func TestChooseTheme(t *testing.T) {
	for _, vim := range []bool{false, true} {
		test(t, func(t *testing.T) {
			f := newFakeSettings()
			down, last, first := "down", "end", "home"
			if vim {
				k := keymap.Vim()
				f.keymap, down, last, first = &k, "j", "G", "g"
			}
			h := startTrips(t, f, f.Options()...)
			frame := func() string { return cells(h.rawLine(0))[0].fg }
			h.openSettings(f, "light_theme")
			h.wantScreen("Light theme               todomux ▾", "light_theme")
			h.wantFooter("enter choose · / search · esc cancel · ? help")
			if got := frame(); got != sgr(defaultTheme.Faint) {
				t.Errorf("behind the menu the canvas is in %s, want it dimmed", got)
			}

			// Moving shows each theme on everything, in full color, though
			// the terminal is dark, and saves nothing.
			h.press("space")
			h.wantModal("Settings", "Light theme › todomux catppuccin-latte tokyo-night-day gruvbox-light nord-light")
			h.wantFooter("enter save · esc cancel · ? help")
			named := func(name string) theme.Theme { return theme.Choice{}.Named(true, name) }
			h.wantTheme("the first", named("todomux"))
			h.press(down, down, down)
			h.wantTheme("the fourth", named("gruvbox-light"))
			if got := frame(); got != sgr(named("gruvbox-light").Accent) {
				t.Errorf("the canvas's frame is in %s, want the theme's accent color", got)
			}
			if got := h.fgOf("Boat"); got != sgr(named("gruvbox-light").Text) {
				t.Errorf("a title is in %s, want the theme's text color", got)
			}
			h.press(last)
			h.wantTheme("the last", named("nord-light"))
			if vim {
				h.press(first)
			}
			h.press(first)
			h.wantTheme("the first again", named("todomux"))

			// esc goes back to how it was.
			h.press(down, "esc")
			h.wantScreen("Light theme               todomux ▾")
			h.wantTheme("after esc", defaultTheme)
			if len(f.saved) > 0 {
				t.Errorf("saved %q by looking", f.saved)
			}
			h.press("enter", down, "enter")
			if !slices.Equal(f.saved, []string{"light_theme=catppuccin-latte"}) {
				t.Errorf("saved %q", f.saved)
			}
			h.wantScreen("Light theme               catppuccin-latte ▾")
			h.wantTheme("dark, as the terminal", defaultTheme)

			// It opens on the current one, and the arrows step without it.
			h.press("enter")
			h.wantScreen("› catppuccin-latte")
			h.press("esc", "right", "left", "left")
			if want := []string{"light_theme=catppuccin-latte", "light_theme=tokyo-night-day", "light_theme=catppuccin-latte", "light_theme=todomux"}; !slices.Equal(f.saved, want) {
				t.Errorf("saved %q, want %q", f.saved, want)
			}
		})
	}
}

// TestChosenThemeStays shows that the colors chosen stay from the preview on,
// through saving them.
func TestChosenThemeStays(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		nord := theme.Choice{}.Named(false, "nord")
		h.openSettings(f, "dark_theme")
		h.press("enter", "end")
		_, cmd := h.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		h.wantTheme("while it is saved", nord)
		h.run(cmd)
		h.settle()
		h.wantScreen("nord ▾")
		h.wantTheme("once it is", nord)

		// If it can't be, the list is still there.
		f.fail = errors.New("disk full")
		h.press("enter", "home", "enter")
		h.wantScreen("disk full", "› todomux")
		h.press("esc")
		h.wantTheme("after a failure", nord)
	})
}

func TestThemeSetElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		// One set by a variable can be neither stepped nor opened.
		f := newFakeSettings().setBy("dark_theme", "TODOMUX_DARK_THEME")
		h := startTrips(t, f)
		h.openSettings(f, "dark_theme")
		h.wantScreen("Dark theme              todomux  set by TODOMUX_DARK_THEME")
		h.press("enter")
		h.wantScreen("Dark theme is set by TODOMUX_DARK_THEME", "Light theme")
		h.press("right")
		if len(f.saved) > 0 {
			t.Errorf("saved %q", f.saved)
		}
	})
	test(t, func(t *testing.T) {
		// A change of the file goes on under the preview, which stays, and
		// esc goes to what the file says now.
		f := newFakeSettings()
		h := startTrips(t, f)
		h.openSettings(f, "dark_theme")
		h.press("enter", "end")
		f.colors = map[string]string{"accent": "#FF9E64"}
		f.elsewhere("dark_theme", "gruvbox-dark")
		h.later()
		own := theme.Choice{Colors: f.colors}
		h.wantTheme("the preview", own.Named(false, "nord"))
		h.press("esc")
		h.wantScreen("gruvbox-dark ▾")
		h.wantTheme("after esc", own.Named(false, "gruvbox-dark"))
	})
	test(t, func(t *testing.T) {
		// Out of reach of the server, a theme can still be chosen.
		f := newFakeSettings()
		m := startConnected(t, tui.WithSettings(f))
		m.r.drop(errUnreachable)
		m.settle()
		m.openSettings(f, "dark_theme")
		m.press("enter", "down", "enter")
		if !slices.Equal(f.saved, []string{"dark_theme=catppuccin-frappe"}) {
			t.Errorf("saved %q\n%s", f.saved, m.screen())
		}
	})
}

// TestThemeListScrolls shows that the mouse scrolls the list as any other.
func TestThemeListScrolls(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := start(t, localtest.New(t), 80, 13, tui.WithSettings(f))
		h.openSettings(f, "dark_theme")
		h.press("enter")
		h.noScreen("gruvbox-dark")
		b := h.box("Settings")
		for range 9 {
			h.wheel(b.x+5, b.y+3, tea.MouseWheelDown)
		}
		h.wantScreen("nord")
		h.wantTheme("the cursor hasn't moved", defaultTheme)
	})
}

// TestTerminalTheme shows that the terminal theme, and any theme on a
// terminal with few colors, has the selection in reverse video, with the
// cell under the cursor out of it, and no stripes.
func TestTerminalTheme(t *testing.T) {
	for _, tt := range []struct {
		name    string
		choice  theme.Choice
		profile colorprofile.Profile
		accent  color.Color
		text    string // the row's one color, as the theme has text
	}{
		{"nord-light on 16 colors", theme.Choice{Mode: theme.Light, Light: "nord-light"}, colorprofile.ANSI, lipgloss.Color("#5E81AC"), sgr(lipgloss.Color("#2E3440"))},
		{"terminal with a selection on 16 colors", theme.Choice{Mode: theme.Terminal, Colors: map[string]string{"selection": "4", "stripe": "5"}}, colorprofile.ANSI, lipgloss.Cyan, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				f := newFakeSettings()
				f.list[f.index("table_dividers")].Value = "stripes"
				h := startTrips(t, f, tui.WithTableDividers("stripes"), tui.WithTheme(tt.choice))
				h.send(tea.ColorProfileMsg{Profile: tt.profile})
				defer h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
				h.wantScreen("Flight")
				for y := range 10 {
					for x, c := range cells(h.rawLine(y)) {
						if c.bg != "" {
							t.Fatalf("the cell at %d, %d has a background: %+v", x, y, c)
						}
					}
				}
				start, end := h.cellSpan(1, "Title")
				start, end = start-1, end+2 // the space each side of it, and the divider
				for x, c := range cells(h.rawLine(3))[2:118] {
					x += 2
					// Outside the cell the row is one even bar: any other
					// color would be a block of its own in reverse video.
					if in := x >= start && x < end; c.reversed == in || in && !strings.Contains(" │", c.text) && c.fg != sgr(tt.accent) || !in && c.fg != tt.text {
						t.Fatalf("column %d of the cursor's row is %+v", x, c)
					}
				}
			})
		})
	}
}

// TestTerminalShades shows the terminal theme's selection, stripes and cell
// in shades between the colors the terminal says it has, and its selection
// in its gray, without stripes or a background in the cell, if it says
// nothing.
func TestTerminalShades(t *testing.T) {
	for _, tt := range []struct {
		name                      string
		said                      []tea.Msg
		selection, stripe, inCell string
	}{
		{"not said", nil, "5;8", "", ""},
		{"said", []tea.Msg{background("#000000"), tea.ForegroundColorMsg{Color: lipgloss.Color("#FFFFFF")}}, "2;35;35;35", "2;12;12;12", "2;66;66;66"},
		{"half said", []tea.Msg{background("#000000")}, "5;8", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h := startTrips(t, newFakeSettings(), tui.WithTableDividers("stripes"), tui.WithTheme(theme.Choice{Mode: theme.Terminal}))
				for _, msg := range tt.said {
					h.send(msg)
				}
				h.wantScreen("Flight")
				start, end := h.cellSpan(1, "Title")
				for x, c := range cells(h.rawLine(3))[2:118] {
					x += 2
					want := tt.selection
					if x >= start-1 && x < end+2 { // the cell, the space each side and the line after it
						want = tt.inCell
					}
					if c.bg != want || c.reversed {
						t.Fatalf("column %d of the cursor's row is %+v, want background %q", x, c, want)
					}
				}
				if c := cells(h.rawLine(4))[100]; c.bg != tt.stripe {
					t.Errorf("the second row is %+v, want background %q", c, tt.stripe)
				}
			})
		})
	}
}

// TestOwnColors shows the user's own colors in their places, the terminal's
// numbered ones included.
func TestOwnColors(t *testing.T) {
	test(t, func(t *testing.T) {
		choice := theme.Choice{Colors: map[string]string{"selection": "236", "border": "8", "stripe": "235", "text": "15"}}
		h := startTrips(t, newFakeSettings(), tui.WithTheme(choice), tui.WithTableDividers("stripes"))
		row := func(y int) []cell { return cells(h.rawLine(y)) }
		if c := row(3)[100]; c.bg != "5;236" {
			t.Errorf("the row under the cursor is %+v, want background 236", c)
		}
		if c := row(4)[100]; c.bg != "5;235" {
			t.Errorf("the second row is %+v, want background 235", c)
		}
		if got := h.fgOf("Boat"); got != "5;15" {
			t.Errorf("a title is in %s, want 15", got)
		}
		h.wantTheme("own colors", choice.Theme(false))
	})
	test(t, func(t *testing.T) {
		choice := theme.Choice{Colors: map[string]string{"border": "8"}}
		h := startTrips(t, newFakeSettings(), tui.WithTheme(choice), tui.WithTableDividers("underline"))
		if c := cells(h.rawLine(4))[100]; !c.underlined || c.ul != "5;8" {
			t.Errorf("the second row is %+v, want it underlined in 8", c)
		}
	})
}

// TestMatchesShowInEqualColors shows that a search's matches stand out where
// text has the accent color too.
func TestMatchesShowInEqualColors(t *testing.T) {
	for _, colors := range []map[string]string{
		{"accent": "#ff9e64", "text": "#FF9E64"}, {"accent": "4", "text": "4"}, {"accent": "231", "text": "#FFFFFF"},
	} {
		test(t, func(t *testing.T) {
			h := startTrips(t, newFakeSettings(), tui.WithTheme(theme.Choice{Colors: colors}))
			h.search("oa")
			h.press("tab")
			for y, l := range strings.Split(h.screen(), "\n") {
				before, _, ok := strings.Cut(l, "Boat")
				if !ok {
					continue
				}
				got := cells(h.rawLine(y))[len([]rune(before)):]
				if got[0].underlined || !got[1].underlined || !got[2].underlined || got[3].underlined {
					t.Errorf("%v: Boat is %+v, want only oa underlined", colors, got[:4])
				}
			}
		})
	}
}

// TestBackgroundsIn256Colors draws the selection, the stripes and the cursor's
// cell in the terminal's nearest grays where it has 256 colors, not in the
// navy that the dark theme's stripes would otherwise become.
func TestBackgroundsIn256Colors(t *testing.T) {
	test(t, func(t *testing.T) {
		h := startTrips(t, newFakeSettings(), tui.WithTableDividers("stripes"), tui.WithTheme(theme.Choice{Mode: theme.Dark}))
		h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
		t.Cleanup(func() { widget.SetColorProfile(colorprofile.TrueColor) })
		h.wantScreen("Flight")
		start, _ := h.cellSpan(1, "Title")
		if c := cells(h.rawLine(3))[100]; c.bg != "5;237" {
			t.Errorf("the row under the cursor is %+v, want background 237", c)
		}
		if c := cells(h.rawLine(3))[start]; c.bg != "5;239" {
			t.Errorf("the cell under the cursor is %+v, want background 239", c)
		}
		if c := cells(h.rawLine(4))[100]; c.bg != "5;236" {
			t.Errorf("the second row is %+v, want background 236", c)
		}
	})
}
