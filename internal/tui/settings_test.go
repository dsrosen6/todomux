package tui_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// fakeSettings stands in for the config file: it keeps the settings in
// memory and, like the real thing, changes one only if "saving" works.
type fakeSettings struct {
	list []tui.Setting
	// fail, if set, is the error every save returns.
	fail error
	// saved lists the saves made, as "key=value".
	saved []string
	// problems are what is ignored, and removed the lines taken out.
	problems tui.ConfigProblems
	removed  []string
	// colors are the user's own in the config file.
	colors map[string]string
	// keymap is the one in the config file, the standard one if nil.
	keymap *keymap.Keymap

	mu sync.Mutex
	// news are the changes made elsewhere and not yet told: nil, or what
	// is wrong with them.
	news []error
}

// elsewhere changes the settings as another program does, each given as key
// and value.
func (f *fakeSettings) elsewhere(kv ...string) {
	for i := 0; i < len(kv); i += 2 {
		f.list[f.index(kv[i])].Value = kv[i+1]
	}
	f.tell(nil)
}

func (f *fakeSettings) tell(problem error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.news = append(f.news, problem)
}

// Changed looks for news every second, as the real thing looks at the file.
func (f *fakeSettings) Changed(ctx context.Context) error {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		f.mu.Lock()
		if len(f.news) > 0 {
			defer f.mu.Unlock()
			next := f.news[0]
			f.news = f.news[1:]
			return next
		}
		f.mu.Unlock()
	}
}

func (f *fakeSettings) Problems() tui.ConfigProblems {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.problems
}

func (f *fakeSettings) RemoveLines(lines []string) error {
	if f.fail != nil {
		return f.fail
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, lines...)
	f.problems.List = slices.DeleteFunc(slices.Clone(f.problems.List), func(p tui.ConfigProblem) bool { return slices.Contains(lines, p.Line) })
	return nil
}

// later lets the app see what was changed elsewhere.
func (h *harness) later() {
	synctest.Sleep(time.Second)
	h.settle()
}

func newFakeSettings() *fakeSettings {
	return &fakeSettings{list: []tui.Setting{
		{Key: "week_start", Label: "Week starts on", Value: "monday", Values: []string{"monday", "sunday"}},
		{Key: "vim_modes", Label: "Vim modes in text fields", Value: "true", Values: []string{"true", "false"}},
		{Key: "mouse", Label: "Mouse", Value: "true", Values: []string{"true", "false"}},
		{Key: "date_format", Label: "Date format", Value: "iso", Values: []string{"iso", "us", "eu"}},
		{Key: "time_format", Label: "Time format", Value: "24h", Values: []string{"24h", "12h"}},
		{Key: "theme", Label: "Theme", Value: "auto", Values: theme.Modes()},
		{Key: "dark_theme", Label: "Dark theme", Themes: tui.DarkThemes, Value: "todomux", Values: theme.DarkNames()},
		{Key: "light_theme", Label: "Light theme", Themes: tui.LightThemes, Value: "todomux", Values: theme.LightNames()},
		{Key: "paint_background", Label: "Paint background", Value: "false", Values: []string{"true", "false"}},
		{Key: "dim_unfocused", Label: "Dim unfocused widgets", Value: "false", Values: []string{"true", "false"}},
		{Key: "number_style", Label: "Number style", Value: "solid", Values: []string{"solid", "plain"}},
		{Key: "scrollbar_size", Label: "Scrollbar size", Value: "thin", Values: []string{"thin", "large"}},
		{Key: "scroll_indicator", Label: "Scroll indicator", Value: "both", Values: []string{"both", "scrollbar", "position"}},
		{Key: "column_markers", Label: "Column markers", Value: "true", Values: []string{"true", "false"}},
		{Key: "table_dividers", Label: "Table dividers", Value: "full", Values: []string{"full", "header", "grid", "underline", "stripes"}},
		{Key: "table_lines", Label: "Table lines", Value: "fitted", Values: []string{"fitted", "plain"}},
		{Key: "task_page_size", Label: "Task page size", Value: "centered", Values: []string{"centered", "side", "full"}},
		{Key: "browser_size", Label: "Collection browser size", Value: "large", Values: []string{"large", "full"}},
	}}
}

// setBy marks key as forced by an environment variable.
func (f *fakeSettings) setBy(key, by string) *fakeSettings {
	f.list[f.index(key)].SetBy = by
	return f
}

func (f *fakeSettings) index(key string) int {
	return slices.IndexFunc(f.list, func(s tui.Setting) bool { return s.Key == key })
}

func (f *fakeSettings) value(key string) string { return f.list[f.index(key)].Value }

func (f *fakeSettings) List() []tui.Setting { return slices.Clone(f.list) }

func (f *fakeSettings) Set(key, value string) error {
	if f.fail != nil {
		return f.fail
	}
	f.saved = append(f.saved, key+"="+value)
	f.list[f.index(key)].Value = value
	return nil
}

func (f *fakeSettings) Options() []tui.Option {
	keys := keymap.Standard()
	if f.keymap != nil {
		keys = *f.keymap
	}
	week := time.Monday
	if f.value("week_start") == "sunday" {
		week = time.Sunday
	}
	return []tui.Option{
		tui.WithKeymap(keys),
		tui.WithQueryOptions(todo.QueryOptions{WeekStart: week}),
		tui.WithDateFormat(datefmt.Format{Order: datefmt.Order(f.value("date_format")), Clock: datefmt.Clock(f.value("time_format"))}),
		tui.WithNumberStyle(todo.NumberStyle(f.value("number_style"))),
		tui.WithVimModes(f.value("vim_modes") == "true"),
		tui.WithMouse(f.value("mouse") == "true"),
		tui.WithTheme(theme.Choice{Mode: theme.Mode(f.value("theme")), Dark: f.value("dark_theme"), Light: f.value("light_theme"), Colors: f.colors, Paint: f.value("paint_background") == "true"}),
		tui.WithDimUnfocused(f.value("dim_unfocused") == "true"),
		tui.WithScrollbarSize(tui.ScrollbarSize(f.value("scrollbar_size"))),
		tui.WithScrollIndicator(tui.ScrollIndicator(f.value("scroll_indicator"))),
		tui.WithColumnMarkers(f.value("column_markers") == "true"),
		tui.WithTableDividers(widget.Dividers(f.value("table_dividers"))),
		tui.WithTableLines(widget.Lines(f.value("table_lines"))),
		tui.WithTaskPageSize(tui.TaskPageSize(f.value("task_page_size"))),
		tui.WithBrowserSize(tui.BrowserSize(f.value("browser_size"))),
		tui.WithUpdates(f.updates()),
	}
}

// openSettings opens the Settings menu and moves the cursor to key.
func (h *harness) openSettings(f *fakeSettings, key string) {
	h.t.Helper()
	h.press(",")
	h.wantScreen("Settings")
	for range f.index(key) {
		h.press("down")
	}
}

func TestGoldenSettings(t *testing.T) {
	f := newFakeSettings().setBy("week_start", "TODOMUX_WEEK_START")
	goldenWith(t, "settings", []tui.Option{tui.WithSettings(f)}, nil, func(h *harness) {
		h.press(",", "down")
	})
}

func TestSettingsCycleNumberStyleLive(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHours(t, svc, hoursLeft, nil)
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		h.noScreen("7.5 h") // big digits

		h.openSettings(f, "number_style")
		h.press("enter")
		if !slices.Equal(f.saved, []string{"number_style=plain"}) {
			t.Errorf("saved %q, want number_style=plain", f.saved)
		}
		h.wantScreen("Number style              plain")
		h.press("esc")
		h.wantScreen("7.5 h")

		// The setting changes from the cycle's position: back to big.
		h.openSettings(f, "number_style")
		h.press("space", "esc")
		h.noScreen("7.5 h")
	})
}

func TestSettingsCycleDateFormatLive(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Trips")
		due := mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
		task := todo.Task{CollectionID: c.ID, Title: "Flight", Values: map[todo.ColumnID]todo.Value{due.ID: todo.NewDate(2026, time.December, 15)}}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Trips", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		h.wantScreen("2026-12-15")

		h.openSettings(f, "date_format")
		h.press("enter", "esc")
		h.wantScreen("12/15/2026")
	})
}

// faintBefore reports whether the raw screen draws text faint.
func faintBefore(screen, text string) bool {
	i := strings.Index(screen, text)
	if i < 0 {
		return false
	}
	// The muted color (#7F849C) is set in the SGR sequence just before
	// the text.
	j := strings.LastIndex(screen[:i], "\x1b[")
	return j >= 0 && strings.Contains(screen[j:i], "38;2;127;132;156m")
}

func TestSettingsDimUnfocusedLive(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		if faintBefore(h.m.View().Content, "Task B") {
			t.Fatal("an unfocused widget is dim before dim_unfocused is on")
		}

		h.openSettings(f, "dim_unfocused")
		h.press("enter", "esc")
		if f.value("dim_unfocused") != "true" {
			t.Fatalf("dim_unfocused = %s, want true", f.value("dim_unfocused"))
		}
		screen := h.m.View().Content
		if !faintBefore(screen, "Task B") {
			t.Errorf("unfocused widget B isn't dim with dim_unfocused on:\n%q", screen)
		}
		if faintBefore(screen, "Task A") {
			t.Error("the focused widget is dim")
		}
	})
}

func TestSettingsMouseOff(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		if h.m.View().MouseMode == tea.MouseModeNone {
			t.Fatal("mouse is off by default")
		}

		h.openSettings(f, "mouse")
		h.press("enter", "esc")
		if got := h.m.View().MouseMode; got != tea.MouseModeNone {
			t.Errorf("mouse mode = %v with mouse off, want none", got)
		}
		// A click that arrives anyway is ignored: focus stays on A.
		h.click(60, 15)
		h.wantFocus("Task A")
	})
}

func TestSettingsSetByEnvIsReadOnly(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings().setBy("week_start", "TODOMUX_WEEK_START")
		h := start(t, localtest.New(t), 80, 24, tui.WithSettings(f))
		h.openSettings(f, "week_start")
		h.wantScreen("Week starts on           monday  set by TODOMUX_WEEK_START")
		h.press("enter")
		h.wantScreen("Week starts on is set by TODOMUX_WEEK_START")
		if len(f.saved) != 0 || f.value("week_start") != "monday" {
			t.Errorf("an env-set value was changed: saved %q", f.saved)
		}
	})
}

// What sets a value is named in full, however long its label and value are.
func TestSettingsNameWhatSetsThem(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		f.list = append(f.list, tui.Setting{Key: "done_linger", Label: "Checked tasks linger (seconds)", Value: "10"})
		for i, s := range f.list {
			for _, v := range s.Values {
				if len(v) > len(f.list[i].Value) {
					f.list[i].Value = v
				}
			}
			f.setBy(s.Key, "TODOMUX_"+strings.ToUpper(s.Key))
		}
		h := start(t, localtest.New(t), 80, 24, tui.WithSettings(f))
		h.openSettings(f, f.list[0].Key)
		screens := h.modal("Settings")
		h.press("end")
		screens += h.modal("Settings")
		for _, s := range f.list {
			if want := s.Value + " set by " + s.SetBy; !strings.Contains(screens, want) {
				t.Errorf("no row reads %q:\n%s", want, screens)
			}
		}
	})
}

func TestSettingsSaveFailureKeepsValue(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHours(t, svc, hoursLeft, nil)
		f := newFakeSettings()
		f.fail = errors.New("config file /x/config.json: permission denied")
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		h.openSettings(f, "number_style")
		h.press("enter")
		h.wantScreen("permission denied", "Number style              solid")
		h.press("esc")
		h.noScreen("7.5 h") // still big digits
	})
}

func TestSettingsArrowsStepValues(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := start(t, localtest.New(t), 120, 40, tui.WithSettings(f))
		h.openSettings(f, "table_dividers")
		// The cursor row names the config key, faint at its right.
		h.wantScreen("Table dividers            full")
		if got := h.modal("Settings"); !strings.Contains(got, "table_dividers") || strings.Contains(got, "date_format") {
			t.Errorf("Settings reads %q, want only the cursor row's key", got)
		}
		h.press("right")
		h.wantScreen("Table dividers            header")
		h.press("l", "l")
		h.wantScreen("Table dividers            underline")
		h.press("left", "h")
		h.wantScreen("Table dividers            header")
		// Round from the first to the last.
		h.press("left", "left")
		h.wantScreen("Table dividers            stripes")
		want := []string{"table_dividers=header", "table_dividers=grid", "table_dividers=underline", "table_dividers=grid",
			"table_dividers=header", "table_dividers=full", "table_dividers=stripes"}
		if !slices.Equal(f.saved, want) {
			t.Errorf("saved %q, want %q", f.saved, want)
		}
	})
}

func TestSettingsWithoutSettings(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24)
		h.press(",")
		h.wantScreen("No settings to change")
	})
}

// TestSettingsInANarrowTerminal keeps each setting's value on screen where
// the longest label alone would fill the row: the labels are cut instead.
func TestSettingsInANarrowTerminal(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHours(t, svc, hoursLeft, nil)
		f := newFakeSettings()
		f.list = append(f.list, tui.Setting{Key: "done_linger", Label: "Checked tasks linger (seconds)", Value: "3"})
		h := start(t, svc, 36, 30, tui.WithSettings(f))
		h.press(",")
		screens := h.screen()
		h.press("end")
		screens += "\n" + h.screen()
		for _, st := range f.list {
			if st.Value != "" && !slices.ContainsFunc(strings.Split(screens, "\n"), func(line string) bool {
				label, _, _ := strings.Cut(st.Label, " ")
				return strings.Contains(line, label) && strings.Contains(line, st.Value)
			}) {
				t.Errorf("no row shows %s with its value %q:\n%s", st.Label, st.Value, screens)
				break
			}
		}
	})
}

// TestHelpInANarrowTerminal draws no … after a row that fits.
func TestHelpInANarrowTerminal(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk")
		h.send(tea.WindowSizeMsg{Width: 40, Height: 12})
		h.press("?")
		h.wantScreen("add task")
		for _, line := range strings.Split(h.screen(), "\n") {
			if strings.Contains(line, "add task") && strings.Contains(line, "…") {
				t.Errorf("help row = %q, want no …", line)
			}
		}
	})
}

// updates is the value of that setting, manual without one.
func (f *fakeSettings) updates() tui.Updates {
	if f.index("updates") < 0 {
		return tui.UpdatesManual
	}
	return tui.Updates(f.value("updates"))
}
