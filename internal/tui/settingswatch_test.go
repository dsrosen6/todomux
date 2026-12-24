package tui_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// startTrips starts the app on a Table of three trips with dates.
func startTrips(t *testing.T, f *fakeSettings, opts ...tui.Option) *harness {
	t.Helper()
	svc := localtest.New(t)
	c := mustCreateCollection(t, svc, "Trips")
	due := mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
	for i, title := range []string{"Flight", "Train", "Boat"} {
		task := todo.Task{CollectionID: c.ID, Title: title, Values: map[todo.ColumnID]todo.Value{due.ID: todo.NewDate(2026, time.December, 15+i)}}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Trips", Type: todo.ViewTable, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return start(t, svc, 120, 40, append([]tui.Option{tui.WithSettings(f)}, opts...)...)
}

func TestSettingsChangedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		h.press("down")
		f.elsewhere("date_format", "us")
		h.later()
		h.wantScreen("12/15/2026")
		h.noScreen("2026-12-15")
		// The cursor is where it was, so that a key is for the same task.
		h.press("d")
		h.wantScreen("Flight", "Boat", `Deleted "Train"`, "2 tasks")

		// And again, with the task page and its own dates open.
		h.press("u", "o")
		h.wantScreen("Trips · task")
		f.elsewhere("date_format", "eu", "mouse", "false")
		h.later()
		h.wantScreen("Trips · task", "Due:       17/12/2026")
		if got := h.m.View().MouseMode; got != tea.MouseModeNone {
			t.Errorf("mouse mode = %v, want none", got)
		}
	})
}

// TestSettingsChangedWhileTyping shows that a change waits for what is being
// typed, which it would otherwise lose or read in another way.
func TestSettingsChangedWhileTyping(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		h.press("a")
		h.typeText("Bus, dra")
		f.elsewhere("date_format", "us")
		h.later()
		h.typeText("ft")
		h.wantScreen("Bus, draft", "2026-12-15")
		h.press("esc")
		h.wantScreen("12/15/2026")

		// A key sequence under way ends in the keymap it began in.
		k, err := keymap.Standard().WithOverrides(map[string][]string{"canvas.split-right": {"X"}})
		if err != nil {
			t.Fatal(err)
		}
		h.press("ctrl+w")
		f.keymap = &k
		f.tell(nil)
		h.later()
		h.press("|")
		h.wantScreen("Choose a collection")
	})
}

func TestKeysChangedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		k, err := keymap.Standard().WithOverrides(map[string][]string{"task.add": {"N"}})
		if err != nil {
			t.Fatal(err)
		}
		h.press("?")
		f.keymap = &k
		f.tell(nil)
		h.later()
		h.press("/")
		h.typeText("add task")
		h.wantModal("Help", "N add")
		h.press("esc", "esc")
		h.wantScreen("N add")
		h.press("a")
		h.typeText("x")
		h.press("N")
		h.typeText("Bus")
		h.press("enter", "esc")
		h.wantScreen("Bus")
	})
}

func TestSettingsProblemElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		f.tell(errors.New("config.json not used: it is odd"))
		h.later()
		h.wantScreen("config.json not used: it is odd", "2026-12-15")
		h.press("down")
		h.noScreen("not used")

		// It waits for what the footer says already, and goes once it is
		// put right.
		h.press("y")
		h.wantScreen("Copied Title")
		f.tell(errors.New("config.json not used: again"))
		h.later()
		h.wantScreen("Copied Title")
		h.press("up")
		h.wantScreen("config.json not used: again")
		f.tell(nil)
		h.later()
		h.noScreen("not used")
	})
}

// TestSettingsMenuFollows shows the open menu keeping in step, and a change
// made in it at the same time as one elsewhere losing neither.
func TestSettingsMenuFollows(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		h := startTrips(t, f)
		h.openSettings(f, "time_format")
		f.elsewhere("date_format", "eu")
		h.press("enter")
		h.wantScreen("Date format               eu", "Time format               12h")
		h.later()
		h.wantScreen("Date format               eu", "Time format               12h")
		f.elsewhere("time_format", "24h")
		h.later()
		h.wantScreen("Time format               24h")
		h.press("enter", "esc") // from the value shown
		if want := []string{"time_format=12h", "time_format=12h"}; !slices.Equal(f.saved, want) {
			t.Errorf("saved %q, want %q", f.saved, want)
		}
		h.wantScreen("15/12/2026")
	})
}

// TestWeekStartChangedElsewhere shows that what the service works out with a
// setting is asked for again.
func TestWeekStartChangedElsewhere(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t, local.WithClock(time.Now)) // Saturday, 2000-01-01
		c := mustCreateCollection(t, svc, "Trips")
		due := mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
		for title, day := range map[string]todo.Date{"Early": todo.NewDate(1999, time.December, 26), "Late": todo.NewDate(2000, time.January, 2)} {
			if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title, Values: map[todo.ColumnID]todo.Value{due.ID: day}}, todo.QueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		v := mustSaveView(t, svc, todo.View{Name: "Trips", Type: todo.ViewChecklist, Collection: c.ID, Filter: todo.Filter{
			Join: todo.And, Conditions: []todo.Condition{{Column: due.ID, Op: todo.OpWithin, Date: todo.DateOperand{Relative: todo.RelWeek}}}}})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		f := newFakeSettings()
		h := start(t, svc, 80, 24, tui.WithSettings(f))
		h.wantScreen("Late")
		h.noScreen("Early")
		f.elsewhere("week_start", "sunday")
		h.later()
		h.wantScreen("Early")
		h.noScreen("Late")
	})
}

// TestSettingsFollowTheSource shows that a change made while the app moves to
// a server isn't lost, and that later ones are followed there.
func TestSettingsFollowTheSource(t *testing.T) {
	test(t, func(t *testing.T) {
		rebound := func(key string) *keymap.Keymap {
			k, err := keymap.Standard().WithOverrides(map[string][]string{"task.add": {key}})
			if err != nil {
				t.Fatal(err)
			}
			return &k
		}
		f := newFakeSettings()
		var s *slow
		m := newMachine(t, func(svc todo.Service) todo.Service {
			s = &slow{Service: svc, gate: make(chan struct{})}
			return s
		}).start(t, tui.WithSettings(f))
		m.press("space")
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen(connectTitle, "Connecting")
		f.keymap = rebound("N")
		f.tell(nil)
		m.wait(time.Second)
		close(s.gate)
		m.settle()
		m.wantScreen("Report")
		m.press("esc")
		m.wantScreen("N add task")
		f.keymap = rebound("W")
		f.tell(nil)
		m.wait(time.Second)
		m.wantScreen("W add task")
	})
}

// TestSettingsChangedWhileDisconnected shows that settings are followed with
// the server out of reach, without a word about what can't be read.
func TestSettingsChangedWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		f := newFakeSettings()
		m := startConnected(t, tui.WithSettings(f))
		m.r.drop(errUnreachable)
		m.settle()
		f.elsewhere("week_start", "sunday", "dim_unfocused", "true")
		m.wait(time.Second)
		m.wantScreen("Report", "disconnected, retrying")
		m.noScreen("✕")
	})
}
