package tui_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// checklistApp starts the app at 80×24 on a canvas showing a Groceries
// Checklist of the given tasks. A title starting with "x " makes a done
// task.
func checklistApp(t *testing.T, titles ...string) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeChecklist(t, svc, titles...)
	return start(t, svc, 80, 24), v
}

func arrangeChecklist(t *testing.T, svc todo.Service, titles ...string) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Groceries")
	done := doneColumn(t, svc, c.ID)
	for _, title := range titles {
		task := todo.Task{CollectionID: c.ID, Title: title}
		if rest, ok := strings.CutPrefix(title, "x "); ok {
			task.Title, task.Values = rest, checked(done)
		}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewChecklist, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

// tasks returns the view's tasks as "title", or "x title" for a task its
// check marks done.
func tasks(t *testing.T, svc todo.Service, v todo.View) []string {
	t.Helper()
	r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, task := range r.Tasks {
		if r.Checked(task) {
			out = append(out, "x "+task.Title)
		} else {
			out = append(out, task.Title)
		}
	}
	return out
}

func (h *harness) wantTasks(v todo.View, want ...string) {
	h.t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := tasks(h.t, h.svc, v); !reflect.DeepEqual(got, want) {
		h.t.Errorf("tasks = %q, want %q", got, want)
	}
}

// wantCursor checks which task the focused widget's cursor is on, by
// opening its page and copying the first field, its title.
func (h *harness) wantCursor(title string) {
	h.t.Helper()
	h.clipboard = ""
	if h.vim {
		h.press("enter", "y", "y", "esc")
	} else {
		h.press("o", "y", "esc")
	}
	if h.clipboard != title {
		h.t.Errorf("the cursor is on %q, want %q:\n%s", h.clipboard, title, h.screen())
	}
}

func TestChecklistAdd(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs")

		// The new task's row opens below the cursor, ready for typing.
		h.press("a")
		h.wantScreen(" [ ] Milk\n [ ]\n [ ] Eggs", "enter save & next · esc stop adding")
		h.typeText("Bread and jam")
		h.wantScreen(" [ ] Milk\n [ ] Bread and jam\n [ ] Eggs")
		h.press("enter")

		// Tasks keep creation order, so it lands at the end, the cursor
		// follows it, and the next task's row opens below it.
		h.wantTasks(v, "Milk", "Eggs", "Bread and jam")
		h.wantScreen(" [ ] Milk\n [ ] Eggs\n [ ] Bread and jam\n [ ]\n", "3 tasks", "enter save & next · esc stop adding")

		// esc stops adding, discarding the empty row.
		h.press("esc")
		h.noScreen("Bread and jam\n [ ]")
		h.wantScreen("space toggle Done")
		h.wantCursor("Bread and jam")
	})
}

func TestChecklistAddContinues(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs")

		// Each enter saves the task and opens the next, below it.
		h.press("a")
		h.typeText("Bread")
		h.press("enter")
		h.typeText("Jam")
		h.press("tab") // saves like enter
		h.typeText("Tea")
		h.wantScreen(" [ ] Bread\n [ ] Jam\n [ ] Tea")
		h.press("enter")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam", "Tea")

		// enter on the empty row stops adding.
		h.press("enter")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam", "Tea")
		h.wantScreen("space toggle Done")
		h.wantCursor("Tea")

		// A half-typed task is discarded by esc.
		h.press("a")
		h.typeText("Cof")
		h.press("esc")
		h.wantTasks(v, "Milk", "Eggs", "Bread", "Jam", "Tea")
		h.noScreen("Cof")
	})
}

func TestChecklistAddToEmpty(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t)
		h.wantScreen("Nothing here yet", "press a to add your first task", "a add task")
		h.press("a")
		h.typeText("Milk")
		h.press("enter", "esc")
		h.wantTasks(v, "Milk")
		h.wantScreen(" [ ] Milk", "1 task")
	})
}

func TestChecklistAddDiscardsEmpty(t *testing.T) {
	for name, keys := range map[string][]string{
		"enter":       {"a", "enter"},
		"blank enter": {"a", "space", "space", "enter"},
		"esc":         {"a", "M", "i", "esc"},
		"tab":         {"a", "space", "tab"},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := checklistApp(t, "Milk")
				h.press(keys...)
				h.wantTasks(v, "Milk")
				h.wantScreen("1 task", "space toggle Done")
				h.noScreen("[ ] Mi\n", "enter save")
			})
		})
	}
}

func TestChecklistToggle(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "x Eggs")
		h.press("space")
		h.wantTasks(v, "x Milk", "x Eggs")
		h.wantScreen(" [x] Milk\n [x] Eggs")

		h.press("down", "space")
		h.wantTasks(v, "x Milk", "Eggs")
		h.wantScreen(" [x] Milk\n [ ] Eggs")
	})
}

func TestChecklistDoneStyle(t *testing.T) {
	test(t, func(t *testing.T) {
		// The cursor is on Milk, so Eggs shows only the done style.
		h, _ := checklistApp(t, "Milk", "x Eggs")
		// The faint color is #585B70, and SGR 9 is strikethrough.
		if raw := h.m.View().Content; !strings.Contains(raw, "\x1b[38;2;88;91;112;9mEggs\x1b[m") {
			t.Errorf("the done task is not faint and struck through:\n%q", raw)
		}
	})
}

func TestChecklistEdit(t *testing.T) {
	for _, key := range []string{"enter", "e"} {
		t.Run(key, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := checklistApp(t, "Milk", "Eggs")
				h.press("down", key)
				h.wantScreen(" [ ] Eggs", "enter save · esc cancel edit")
				h.typeText(" x6")
				h.press("enter")
				h.wantTasks(v, "Milk", "Eggs x6")
				h.wantScreen(" [ ] Eggs x6")
				h.noScreen("enter save")
				h.wantCursor("Eggs x6")
			})
		})
	}
}

func TestChecklistEditKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Free range eggs")

		// ctrl+w deletes a word; printable keys are text, even q and
		// space.
		h.press("e", "ctrl+w", "ctrl+w")
		h.wantScreen(" [ ] Free\n")
		h.typeText("q eggs")
		if h.quit {
			t.Fatal("q quit while editing")
		}
		h.press("enter")
		h.wantTasks(v, "Free q eggs")

		// esc cancels.
		h.press("e")
		h.typeText(" nope")
		h.press("esc")
		h.wantTasks(v, "Free q eggs")
		h.wantScreen(" [ ] Free q eggs\n")
		h.noScreen("nope")

		// A task can't lose its title: saving it empty leaves the field
		// open and says so.
		h.press("e", "ctrl+w", "ctrl+w", "ctrl+w", "enter")
		h.wantFooter("Title can't be empty")
		h.press("esc")
		h.wantTasks(v, "Free q eggs")
		h.wantScreen(" [ ] Free q eggs\n")
	})
}

func TestChecklistDelete(t *testing.T) {
	for _, key := range []string{"d", "delete"} {
		t.Run(key, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := checklistApp(t, "Milk", "Eggs", "Bread")
				h.press("down", key)
				h.wantTasks(v, "Milk", "Bread")
				h.wantScreen(" [ ] Milk\n [ ] Bread", "2 tasks", `Deleted "Eggs" · u to undo`)
				// The cursor keeps its row: now the next task.
				h.wantCursor("Bread")
			})
		})
	}
}

func TestConfirmDeclined(t *testing.T) {
	for _, key := range []string{"n", "esc"} {
		t.Run(key, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := checklistApp(t, "Milk")
				h.press("ctrl+w", "x")
				h.wantConfirm(`Close widget "Groceries"`)
				h.noScreen("space toggle Done")

				// Keys that don't answer leave the question open.
				h.press("j", "space", "a", "u")
				h.wantConfirm(`Close widget "Groceries"`)

				h.press(key)
				h.noScreen("Close widget")
				h.wantScreen(" [ ] Milk")
				h.wantTasks(v, "Milk")
				if h.quit {
					t.Error("answering the confirm quit")
				}
			})
		})
	}
}

func TestChecklistCursor(t *testing.T) {
	titles := make([]string, 50)
	for i := range titles {
		titles[i] = fmt.Sprintf("Task %02d", i+1)
	}
	// The body is 21 rows: 24 less the borders and the footer.
	tests := []struct {
		keys []string
		want string
	}{
		{[]string{"down"}, "Task 02"},
		{[]string{"j", "j"}, "Task 03"},
		{[]string{"j", "j", "up"}, "Task 02"},
		{[]string{"j", "j", "k"}, "Task 02"},
		{[]string{"up"}, "Task 01"},
		{[]string{"3", "j"}, "Task 04"},
		{[]string{"end"}, "Task 50"},
		{[]string{"end", "down"}, "Task 50"},
		{[]string{"end", "home"}, "Task 01"},
		{[]string{"pgdown"}, "Task 21"},
		{[]string{"pgdown", "pgdown", "pgdown"}, "Task 50"},
		{[]string{"end", "pgup"}, "Task 30"},
		{[]string{"end", "pgup", "pgup", "pgup"}, "Task 01"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.keys, " "), func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, _ := checklistApp(t, titles...)
				h.press(tt.keys...)
				h.wantCursor(tt.want)
			})
		})
	}
}

func TestChecklistScrolls(t *testing.T) {
	titles := make([]string, 30)
	for i := range titles {
		titles[i] = fmt.Sprintf("Task %02d", i+1)
	}
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, titles...)
		h.wantScreen("Task 01", "Task 21")
		h.noScreen("Task 22")

		// Moving past the bottom scrolls one row.
		h.press("end", "home")
		h.press("2", "1", "j")
		h.wantScreen("Task 02", "Task 22")
		h.noScreen("Task 01")

		h.press("end")
		h.wantScreen("Task 10", "Task 30")
		h.noScreen("Task 09")

		// Moving above the top scrolls back.
		h.press("home")
		h.wantScreen("Task 01", "Task 21")
		h.noScreen("Task 22")

		// Clicks land on the rows as scrolled.
		h.press("end")
		h.click(10, 1)
		h.wantCursor("Task 10")
	})
}

func TestChecklistClick(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs", "Bread")
		// The widget's top border is screen row 0; its rows start at 1, and
		// its body at column 2.

		// Clicking a title selects the row.
		h.click(10, 2)
		h.wantCursor("Eggs")
		h.wantTasks(v, "Milk", "Eggs", "Bread")

		// Clicking the box toggles the task too.
		for _, x := range []int{3, 4, 5} {
			h.click(x, 3)
			h.wantCursor("Bread")
		}
		h.wantTasks(v, "Milk", "Eggs", "x Bread")

		// Clicks below the last row or on the border do nothing.
		h.click(2, 10)
		h.click(2, 0)
		h.wantCursor("Bread")
		h.wantTasks(v, "Milk", "Eggs", "x Bread")

		// Other buttons do nothing.
		h.send(tea.MouseClickMsg{X: 2, Y: 1, Button: tea.MouseRight})
		h.wantTasks(v, "Milk", "Eggs", "x Bread")
	})
}

func TestChecklistClickDuringConfirmOrEdit(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Eggs")
		h.press("ctrl+w", "x")
		h.click(2, 2)
		h.wantConfirm("Close widget")
		h.press("n")
		h.wantTasks(v, "Milk", "Eggs")

		h.press("e")
		h.click(2, 2)
		h.wantScreen("enter save")
		h.press("esc")
		h.wantTasks(v, "Milk", "Eggs")
		h.wantCursor("Milk")
	})
}

func TestChecklistFailedChangeIsUndone(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Eggs")
		h := start(t, svc, 80, 24)

		// Another client deletes Milk; ticking it off here fails, and
		// the list reloads.
		r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteTask(t.Context(), r.Tasks[0].ID); err != nil {
			t.Fatal(err)
		}
		h.press("space")
		h.wantScreen("is in the Trash and can be restored from there", " [ ] Eggs")
		h.noScreen("Milk")
		h.wantTasks(v, "Eggs")
	})
}

func TestGoldenChecklistAdding(t *testing.T) {
	golden(t, "checklist-adding", func(t *testing.T, svc todo.Service) {
		arrangeChecklist(t, svc, "Milk", "x Eggs", "Bread")
	}, func(h *harness) {
		h.press("a")
		h.typeText("Butter")
	})
}

func TestGoldenChecklistDeleted(t *testing.T) {
	golden(t, "checklist-deleted", func(t *testing.T, svc todo.Service) {
		arrangeChecklist(t, svc, "Milk", "x Eggs", "Bread")
	}, func(h *harness) {
		h.press("down", "d")
	})
}

// A Checklist wraps its titles as View settings' Wrap row says: turning
// it on picks Full, and a long title then takes as many lines as it
// needs, lined up under its first; clicking any of them picks the task.
func TestChecklistWrapsTitles(t *testing.T) {
	test(t, func(t *testing.T) {
		long := "Oat milk, " + strings.Repeat("the kind in the blue carton ", 4) + "end"
		h, v := checklistApp(t, long, "Eggs")
		h.wantScreen("Oat milk, the kind in the blue carton the kind in the blue carton the … │")
		h.press("v")
		// Show as, Name, Collection, + New condition…, + New sort…, Done
		// when, then Wrap.
		h.press("down", "down", "down", "down", "down", "down")
		h.wantScreen("Wrap        Off")
		h.press("enter")
		h.wantScreen("Wrap Title", "Up to N lines…")
		h.press("enter")
		h.wantScreen("Wrap        Full")
		if got := h.view(v.ID).Wrap(todo.TitleColumnID); got != todo.WrapFull {
			t.Errorf("Title wrap = %v, want Full", got)
		}
		h.press("esc")
		for y, want := range map[int]string{1: " [ ] Oat milk,", 2: "     kind in the blue carton the kind in the blue carton end", 3: " [ ] Eggs"} {
			if line := screenLine(h.screen(), y); !strings.Contains(line, want) {
				t.Errorf("line %d = %q, want %q in it:\n%s", y, line, want, h.screen())
			}
		}
		h.click(10, 2)
		h.wantCursor(long)
		h.click(10, 3)
		h.wantCursor("Eggs")
	})
}

// A Checklist's Wrap row steps along Off, Full and Up to N lines with ←
// and →; the last asks for N.
func TestChecklistWrapArrows(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		h.press("v", "down", "down", "down", "down", "down", "down")
		h.wantScreen("Wrap        Off")
		h.press("right")
		h.wantScreen("Wrap        Full")
		h.press("right")
		h.typeText("3")
		h.press("enter")
		h.wantScreen("Wrap        Up to 3 lines")
		if got := h.view(v.ID).Wrap(todo.TitleColumnID); got.Lines() != 3 {
			t.Errorf("Title wrap = %v, want up to 3 lines", got)
		}
		h.press("right")
		h.wantScreen("Wrap        Off")
		// Round the other way, from Off to Up to N lines, which asks;
		// esc keeps it off.
		h.press("left")
		h.wantScreen("enter save · esc cancel edit")
		h.press("esc")
		h.wantScreen("Wrap        Off")
		h.press("l")
		h.wantScreen("Wrap        Full")
		h.press("h")
		h.wantScreen("Wrap        Off")
	})
}

func TestGoldenChecklistWrapped(t *testing.T) {
	golden(t, "checklist-wrapped", func(t *testing.T, svc todo.Service) {
		v := arrangeChecklist(t, svc,
			"Call the plumber about the kitchen sink, the one that drips all night, and ask whether Tuesday works",
			"x Buy stamps",
			"Renew the passport before the trip in March: photos, the old passport and the form from the post office, signed")
		mustSaveView(t, svc, v.WithWrap(todo.TitleColumnID, 2))
	}, nil)
}
