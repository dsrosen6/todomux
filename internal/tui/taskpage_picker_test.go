package tui_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// openField opens the task page on the Table's current row and edits the
// field n below the title: on arrangePage's, 4 is Priority, 5 Tags and 7
// Stage.
func (h *harness) openField(n int) {
	h.t.Helper()
	h.press("o")
	for range n {
		h.press("down")
	}
	h.press("enter")
}

// picked returns the labels of task title's options in the column named
// col, joined by ",".
func (h *harness) picked(v todo.View, title, col string) string {
	h.t.Helper()
	val := h.value(v, title, col)
	for _, c := range h.columns(v.Collection) {
		if c.Name != col {
			continue
		}
		var ids []todo.OptionID
		switch val := val.(type) {
		case todo.Select:
			ids = []todo.OptionID{todo.OptionID(val)}
		case todo.MultiSelect:
			ids = val
		}
		labels := make([]string, len(ids))
		for i, id := range ids {
			o, _ := c.Option(id)
			labels[i] = o.Label
		}
		return strings.Join(labels, ",")
	}
	return ""
}

// wantPicked fails the test unless picked returns want.
func (h *harness) wantPicked(v todo.View, title, col, want string) {
	h.t.Helper()
	if got := h.picked(v, title, col); got != want {
		h.t.Errorf("%s's %s = %q, want %q", title, col, got, want)
	}
}

// twoWindows starts the app on arrangePage's Table over one service, and
// returns another on the same database whose writes the app never hears
// of.
func twoWindows(t *testing.T) (*harness, todo.View, todo.Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todomux.db")
	svc := localtest.Open(t, path, local.WithPollInterval(1000*time.Hour))
	v := arrangePage(t, svc)
	return start(t, svc, 120, 40), v, localtest.Open(t, path)
}

func TestGoldenTaskPageNewOption(t *testing.T) {
	// Naming a new Priority, in place of "+ New option…".
	goldenPage(t, "task-page-new-option", func(h *harness) {
		h.openField(4)
		h.press("end", "enter")
		h.typeText("Some day")
	})
}

func TestTaskPageSelectAddsOption(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.openField(4)
		h.wantPageText("Low Med › ✓ High + New option…")
		h.press("down")
		h.wantPageText("✓ High › + New option…")
		h.wantFooter("enter new option · space toggle · esc cancel")

		// Naming it: its keys are text, and esc goes back to the list.
		h.press("enter")
		h.wantFooter("enter save · esc cancel")
		h.typeText("zq j")
		h.wantPageText("› + zq j")
		h.press("esc")
		h.wantPageText("› + New option…")
		h.wantFooter("enter new option · space toggle · esc cancel")

		// A blank label leaves the field open; space opens it too.
		h.press("space")
		h.wantPageText("› + Tags:")
		h.typeText("  ")
		h.press("enter")
		h.wantPageText("› + Tags:")
		h.wantFooter("the name can't be empty")

		// The option is added, chosen and saved, and the picker closes.
		h.typeText("Some day")
		h.press("enter")
		h.wantPageText("Priority: Some day Tags:")
		h.wantFooter("enter edit field · d delete task · esc cancel · z change size · ? help")
		h.wantPicked(v, "Report", "Priority", "Some day")
		h.wantOptions(v, "Priority", "Low", "Med", "High", "Some day")

		// A label it has, ignoring case, is chosen instead.
		h.press("enter", "end", "enter")
		h.typeText(" low ")
		h.press("enter")
		h.wantPageText("Priority: Low Tags:")
		h.wantPicked(v, "Report", "Priority", "Low")
		h.wantOptions(v, "Priority", "Low", "Med", "High", "Some day")
	})
}

func TestTaskPageMultiSelectAddsOption(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.openField(5)
		h.press("end", "enter")
		h.typeText("errand")
		h.press("enter")
		// It joins the choice, and nothing is saved until enter.
		h.wantPageText("✓ work ✓ urgent › ✓ errand + New option…")
		h.wantFooter("space toggle · enter save · esc cancel")
		h.wantPicked(v, "Report", "Tags", "work,urgent")
		// One it has and that isn't chosen joins too; one already chosen
		// stays.
		for _, label := range []string{"HOME", "Work"} {
			h.press("end", "enter")
			h.typeText(label)
			h.press("enter")
		}
		h.wantPageText("✓ home › ✓ work ✓ urgent ✓ errand")
		h.press("enter")
		h.wantPageText("Tags: home, work, urgent, errand")
		h.wantPicked(v, "Report", "Tags", "home,work,urgent,errand")
		h.wantOptions(v, "Tags", "home", "work", "urgent", "errand")
	})
}

func TestTaskPagePickerWithoutOptions(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		mustAddColumn(t, svc, v.Collection, "Area", todo.TypeSelect)
		h := start(t, svc, 120, 40)
		h.openField(8)
		h.wantPageText("Area: empty type to filter › + New option…")
		h.press("enter")
		h.typeText("Garden")
		h.press("enter")
		h.wantPageText("Area: Garden")
		h.wantPicked(v, "Report", "Area", "Garden")
	})
}

func TestTaskPageStatusPickerAddsNone(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := pageApp(t)
		h.openField(7)
		h.wantPageText("✓ Doing", "Cancelled")
		h.press("end")
		h.wantPageText("› Cancelled")
		if strings.Contains(h.page(), "New option") {
			t.Errorf("a Status picker offers a new option:\n%s", h.screen())
		}
	})
}

func TestTaskPageNewOptionScrollsAndPastes(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		h := start(t, svc, 80, 12)
		h.openField(5)
		h.press("end")
		h.wantPageText("› + New option…")
		h.press("enter")
		// Scrolled away, typing and pasting both bring the field back.
		// Clicks do nothing.
		away := func() {
			t.Helper()
			for range 20 {
				h.wheel(40, 5, tea.MouseWheelUp)
			}
			if strings.Contains(h.page(), "› +") {
				t.Fatalf("the field still shows after scrolling away:\n%s", h.screen())
			}
		}
		away()
		h.typeText("a")
		h.wantPageText("› + a")
		away()
		h.send(tea.PasteMsg{Content: "b\nc"})
		h.wantPageText("› + ab c")
		h.click(20, 4)
		h.wantPageText("› + ab c")
		h.press("ctrl+w")
		h.typeText("d")
		h.press("enter", "enter")
		h.wantPicked(v, "Report", "Tags", "work,urgent,ab d")
	})
}

func TestTaskPageNewOptionFails(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v, other := twoWindows(t)
		h.openField(4)
		h.press("end", "enter")
		h.typeText("Someday")
		// The column goes in another window, which this one hasn't heard.
		if err := other.DeleteColumn(t.Context(), h.columnID(v, "Priority")); err != nil {
			t.Fatal(err)
		}
		h.press("enter")
		h.wantPageText("› + Someday")
		if f := h.footer(); !strings.Contains(f, `column "Priority" isn't there anymore`) {
			t.Errorf("footer = %q, want the error", f)
		}
		// The field still takes text, and esc leaves it.
		h.typeText("!")
		h.wantPageText("› + Someday!")
		h.press("esc")
		h.wantPageText("› + New option…")
	})
}

func TestNewOptionKeepsOthersChanges(t *testing.T) {
	// Options added in another window meanwhile aren't undone, whether
	// the new option is added from a Table cell or the task page.
	open := map[string]func(h *harness){
		"task page": func(h *harness) { h.openField(4) },
		"table":     func(h *harness) { h.press("right", "right", "right", "right", "enter") },
	}
	for name, open := range open {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v, other := twoWindows(t)
				open(h)
				h.press("end", "enter")
				h.typeText("Someday")
				for _, c := range h.columns(v.Collection) {
					if c.Name == "Priority" {
						c.Options = append(c.Options, todo.Option{Label: "Never"})
						if _, err := other.UpdateColumn(t.Context(), c); err != nil {
							t.Fatal(err)
						}
					}
				}
				h.press("enter")
				h.wantOptions(v, "Priority", "Low", "Med", "High", "Never", "Someday")
				h.wantPicked(v, "Report", "Priority", "Someday")
			})
		})
	}
}

func TestTaskPagePickerFollowsColumn(t *testing.T) {
	// update changes Priority with fn elsewhere.
	update := func(h *harness, v todo.View, fn func(c *todo.Column)) {
		h.t.Helper()
		for _, c := range h.columns(v.Collection) {
			if c.Name == "Priority" {
				fn(&c)
				if _, err := h.svc.UpdateColumn(h.t.Context(), c); err != nil {
					h.t.Fatal(err)
				}
			}
		}
		h.settle()
	}
	test(t, func(t *testing.T) {
		h, v := pageApp(t)
		h.openField(4)
		// The cursor stays on its option, and on the new one's label.
		update(h, v, func(c *todo.Column) { c.Options = c.Options[1:] })
		h.wantPageText("Priority: High type to filter Med › ✓ High + New option…")
		h.press("down", "enter")
		h.typeText("Some")
		update(h, v, func(c *todo.Column) { c.Options = nil })
		h.wantPageText("Priority: empty type to filter › + Some")
		h.typeText("day")
		h.press("enter")
		h.wantPicked(v, "Report", "Priority", "Someday")
	})
	test(t, func(t *testing.T) {
		// The column deleted: the picker closes, the page stays.
		h, v := pageApp(t)
		h.openField(4)
		h.press("end", "enter")
		if err := h.svc.DeleteColumn(t.Context(), h.columnID(v, "Priority")); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantPageText("Report")
		h.wantFooter("enter edit field · d delete task · esc cancel · z change size · ? help")
	})
	test(t, func(t *testing.T) {
		// Its type changed: likewise.
		h, v := pageApp(t)
		h.openField(4)
		for _, c := range h.columns(v.Collection) {
			if c.Name == "Priority" {
				c.Type, c.Options = todo.TypeText, nil
				if _, err := h.svc.ChangeColumnType(t.Context(), c); err != nil {
					t.Fatal(err)
				}
			}
		}
		h.settle()
		h.wantPageText("Priority: empty Tags:")
		h.wantFooter("enter edit field · d delete task · esc cancel · z change size · ? help")
	})
}

func TestNewOptionAfterPickerClosed(t *testing.T) {
	// An option still being added when its picker closes is added, but
	// chosen nowhere: not in the picker opened next on the same column.
	for name, next := range map[string][]string{
		"table":     {"esc", "esc", "down", "enter"},
		"task page": {"esc", "esc", "enter"},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := pageApp(t)
				if name == "table" {
					h.press("right", "right", "right", "right", "enter")
				} else {
					h.openField(4)
				}
				h.press("end", "enter")
				h.typeText("Someday")
				for _, k := range append([]string{"enter"}, next...) {
					h.handle(tuitest.Key(t, k)) // without waiting for the add
				}
				h.settle()
				h.wantScreen("+ New option…")
				h.wantOptions(v, "Priority", "Low", "Med", "High", "Someday")
				h.wantPicked(v, "Report", "Priority", "High")
				h.wantPicked(v, "Dishes", "Priority", "Low")
			})
		})
	}
}

func TestTaskPageOverBrowserAddsOption(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangePage(t, svc)
		h := start(t, svc, 120, 40)
		h.press("C", "down", "enter")
		h.openField(4)
		h.press("end", "enter")
		h.typeText("Someday")
		h.press("enter")
		h.wantPageText("Priority: Someday")
		h.wantPicked(v, "Report", "Priority", "Someday")
		// Back in the browser, the cell has it.
		h.press("esc")
		h.wantScreen("╭─ Work · all tasks ", "│ Someday  │")
	})
}
