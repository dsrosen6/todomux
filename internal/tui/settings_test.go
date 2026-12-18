package tui_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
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
}

func newFakeSettings() *fakeSettings {
	return &fakeSettings{list: []tui.Setting{
		{Key: "week_start", Value: "monday", Values: []string{"monday", "sunday"}},
		{Key: "mouse", Value: "true", Values: []string{"true", "false"}},
		{Key: "date_format", Value: "iso", Values: []string{"iso", "us", "eu"}},
		{Key: "time_format", Value: "24h", Values: []string{"24h", "12h"}},
		{Key: "dim_unfocused", Value: "false", Values: []string{"true", "false"}},
		{Key: "number_style", Value: "big", Values: []string{"big", "plain"}},
		{Key: "scrollbar_size", Value: "thin", Values: []string{"thin", "large"}},
		{Key: "scroll_indicator", Value: "both", Values: []string{"both", "scrollbar", "position"}},
		{Key: "column_markers", Value: "true", Values: []string{"true", "false"}},
		{Key: "table_dividers", Value: "full", Values: []string{"full", "header", "grid", "underline", "stripes"}},
		{Key: "task_page_size", Value: "centered", Values: []string{"centered", "side", "full"}},
		{Key: "browser_size", Value: "large", Values: []string{"large", "full"}},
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

func (f *fakeSettings) Set(key, value string) ([]tui.Option, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	f.saved = append(f.saved, key+"="+value)
	f.list[f.index(key)].Value = value
	week := time.Monday
	if f.value("week_start") == "sunday" {
		week = time.Sunday
	}
	return []tui.Option{
		tui.WithQueryOptions(todo.QueryOptions{WeekStart: week}),
		tui.WithDateFormat(datefmt.Format{Order: datefmt.Order(f.value("date_format")), Clock: datefmt.Clock(f.value("time_format"))}),
		tui.WithNumberStyle(widget.NumberStyle(f.value("number_style"))),
		tui.WithMouse(f.value("mouse") == "true"),
		tui.WithDimUnfocused(f.value("dim_unfocused") == "true"),
		tui.WithScrollbarSize(tui.ScrollbarSize(f.value("scrollbar_size"))),
		tui.WithScrollIndicator(tui.ScrollIndicator(f.value("scroll_indicator"))),
		tui.WithColumnMarkers(f.value("column_markers") == "true"),
		tui.WithTableDividers(widget.Dividers(f.value("table_dividers"))),
		tui.WithTaskPageSize(tui.TaskPageSize(f.value("task_page_size"))),
		tui.WithBrowserSize(tui.BrowserSize(f.value("browser_size"))),
	}, nil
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
		h.wantScreen("number_style      plain")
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
		if _, err := svc.CreateTask(t.Context(), task); err != nil {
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
	// The muted colour (#7F849C) is set in the SGR sequence just before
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
		h.wantScreen("week_start        monday  set by TODOMUX_WEEK_START")
		h.press("enter")
		h.wantScreen("week_start is set by TODOMUX_WEEK_START")
		if len(f.saved) != 0 || f.value("week_start") != "monday" {
			t.Errorf("an env-set value was changed: saved %q", f.saved)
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
		h.wantScreen("permission denied", "number_style      big")
		h.press("esc")
		h.noScreen("7.5 h") // still big digits
	})
}

func TestSettingsWithoutSettings(t *testing.T) {
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24)
		h.press(",")
		h.wantScreen("No settings to change")
	})
}
