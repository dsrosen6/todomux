package tui_test

import (
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// fieldsApp starts the app in the vim keymap on a Table of two tasks, with a
// Select, Size, and a Status, Stage, and a Checklist, Checks, to open its text
// fields from.
func fieldsApp(t *testing.T) *harness {
	t.Helper()
	svc := localtest.New(t)
	c := mustCreateCollection(t, svc, "Work")
	mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect, Options: options("Small", "Large")})
	mustAddColumn(t, svc, c.ID, "Stage", todo.TypeStatus)
	mustCreateTask(t, svc, c.ID, "Report")
	mustCreateTask(t, svc, c.ID, "Shop")
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
	mustSaveView(t, svc, todo.View{Name: "Checks", Type: todo.ViewChecklist, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	h := start(t, svc, 100, 30, tui.WithKeymap(keymap.Vim()))
	h.vim = true
	return h
}

// A blank name or title is refused in words, and its field stays open. esc, in
// the vim keymap, still leaves it without a word.
func TestBlankNamesAreRefused(t *testing.T) {
	const name, title = "the name can't be empty", "Title can't be empty"
	for _, tt := range []struct {
		field, want string
		open        func(h *harness)
	}{
		{"collection", name, func(h *harness) { h.press("C", "enter") }},
		{"view", name, func(h *harness) { h.press("C"); h.toRow("Checks"); h.press("r") }},
		{"built-in column", name, func(h *harness) { h.press("C"); h.toColumn("Title"); h.press("enter") }},
		{"column", name, func(h *harness) { h.press("C"); h.toColumn("Size"); h.press("enter") }},
		{"new column", name, func(h *harness) { h.press("C", "o") }},
		{"option", name, func(h *harness) { h.openOptions("Size"); h.press("enter") }},
		{"new option", name, func(h *harness) { h.openOptions("Size"); h.press("o") }},
		{"category", name, func(h *harness) { h.openOptions("Stage"); h.press("enter") }},
		{"status", name, func(h *harness) { h.openOptions("Stage"); h.press("down", "enter") }},
		{"new status", name, func(h *harness) { h.openOptions("Stage"); h.press("o") }},
		{"new category", name, func(h *harness) { h.openOptions("Stage"); h.press("end", "enter") }},
		{"column menu's column", name, func(h *harness) { h.press("m", "down", "enter") }},
		{"column menu's new column", name, func(h *harness) { h.press("m", "enter") }},
		{"column menu's option", name, func(h *harness) { h.press("right", "right", "m", "down", "down", "enter", "enter") }},
		{"column menu's new option", name, func(h *harness) { h.press("right", "right", "m", "down", "down", "enter", "o") }},
		{"option picker's new option", name, func(h *harness) { h.press("right", "right", "e", "end", "enter") }},
		{"task page's new option", name, func(h *harness) { h.press("enter", "down", "down", "enter", "end", "enter") }},
		{"manager's collection", name, func(h *harness) { h.press("M", "r") }},
		{"manager's new collection", name, func(h *harness) { h.press("M"); h.toRow("+ New collection"); h.press("enter") }},
		{"empty widget's new collection", name, func(h *harness) { h.runEntry("split right"); h.press("end", "enter") }},
		{"canvas", name, func(h *harness) { h.runEntry("rename canvas") }},
		{"new canvas", name, func(h *harness) { h.runEntry("new canvas") }},
		{"view settings", name, func(h *harness) { h.press("v"); h.toRow("Name"); h.press("enter") }},
		{"checklist", title, func(h *harness) { h.runEntry("show view: checks"); h.press("a") }},
		{"table", title, func(h *harness) { h.press("a") }},
		{"task page", title, func(h *harness) { h.press("enter", "a") }},
	} {
		t.Run(tt.field, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := fieldsApp(t)
				tt.open(h)
				typing := func() bool { return h.m.Stack()[0].IsText() }
				if !typing() {
					t.Fatalf("no field is open:\n%s", h.screen())
				}
				h.press("ctrl+u", "space", "enter")
				if want := tt.want; h.m.Stack()[0] == keymap.Editing {
					h.wantFooter(want + "  INSERT")
				} else {
					h.wantFooter(want)
				}
				if !typing() {
					t.Errorf("the field has closed:\n%s", h.screen())
				}
				if h.m.Stack()[0] == keymap.Editing {
					h.press("esc") // to normal mode
				}
				h.press("esc")
				h.noScreen("can't be empty")
				if typing() && h.m.Stack()[0] != keymap.OptionFilter {
					t.Errorf("esc leaves the field open:\n%s", h.screen())
				}
			})
		})
	}
}

// ctrl+u deletes what is before the text cursor wherever text is typed.
func TestDeleteToStartOfLine(t *testing.T) {
	for _, tt := range []struct {
		field string
		open  func(h *harness)
	}{
		{"title", func(h *harness) { h.press("a") }},
		{"new canvas", func(h *harness) { h.runEntry("new canvas") }},
		{"body", func(h *harness) { h.press("enter", "end", "enter") }},
		{"palette", func(h *harness) { h.press(":") }},
		{"search", func(h *harness) { h.press("/") }},
		{"help's search", func(h *harness) { h.press("?", "/") }},
		{"trash's search", func(h *harness) { h.press("d", "d"); h.runEntry("trash"); h.press("/") }},
		{"option picker", func(h *harness) { h.press("right", "right", "e") }},
		{"new option", func(h *harness) { h.press("right", "right", "e", "end", "enter") }},
		{"column", func(h *harness) { h.press("m", "down", "enter") }},
		{"collection", func(h *harness) { h.press("C", "enter") }},
		{"body's default", func(h *harness) { h.press("C", "end", "enter") }},
		{"status", func(h *harness) { h.openOptions("Stage"); h.press("o") }},
		{"view", func(h *harness) { h.press("v"); h.toRow("Name"); h.press("enter") }},
		{"manager", func(h *harness) { h.press("M", "r") }},
		{"empty widget", func(h *harness) { h.runEntry("split right"); h.press("end", "enter") }},
	} {
		t.Run(tt.field, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := fieldsApp(t)
				tt.open(h)
				h.typeText("qqq zzz")
				h.wantScreen("qqq zzz")
				h.press("left", "left", "ctrl+u")
				h.typeText("xx")
				h.wantScreen("xxzz")
				h.noScreen("qqq", "zzz")
			})
		})
	}
}

// Prompts for something new don't speak of an edit.
func TestPromptsCancel(t *testing.T) {
	for name, open := range map[string]func(h *harness){
		"canvas":                 func(h *harness) { h.runEntry("new canvas") },
		"collection":             func(h *harness) { h.press("M"); h.toRow("+ New collection"); h.press("enter") },
		"empty widget":           func(h *harness) { h.runEntry("split right"); h.press("end", "enter") },
		"column":                 func(h *harness) { h.press("C", "o") },
		"option":                 func(h *harness) { h.openOptions("Size"); h.press("o") },
		"status":                 func(h *harness) { h.openOptions("Stage"); h.press("o") },
		"column menu's column":   func(h *harness) { h.press("m", "enter") },
		"column menu's option":   func(h *harness) { h.press("right", "right", "m", "down", "down", "enter", "o") },
		"option picker's option": func(h *harness) { h.press("right", "right", "e", "end", "enter") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, func(t *testing.T) {
				h := fieldsApp(t)
				open(h)
				h.wantFooter("enter save · esc cancel")
			})
		})
	}
}

// What Collection settings says fits its page and the footer.
func TestCollectionSettingsTextsFit(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Work")
		mustAddColumn(t, svc, c.ID, "Tags", todo.TypeMultiSelect)
		mustAddColumn(t, svc, c.ID, "Stage", todo.TypeStatus)
		mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
		v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		// The longest way to write a date and time.
		h := start(t, svc, 120, 40, tui.WithDateFormat(datefmt.Format{Order: datefmt.EU, Clock: datefmt.H12}))
		h.openOptions("Tags")
		h.wantScreen("+ New option…  (none to choose from yet) ")
		h.press("esc")
		h.wantScreen("Status · 4 statuses ")
		h.press("end", "up", "enter")
		h.typeText("fri 2pm")
		h.press("enter")
		h.wantFooter("a default like today can't have a time: type the day alone, or a fixed date like 15/12/2026 2:30 PM")
	})
}

// A long name is cut short before the counts and types beside it, and before
// the count in a widget's title.
func TestLongNamesLeaveCounts(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		long := strings.Repeat("Everything there is to do ", 6)
		c := mustCreateCollection(t, svc, "Work")
		mustCreateTask(t, svc, c.ID, "Report")
		mustCreateCollection(t, svc, long)
		v := mustSaveView(t, svc, todo.View{Name: long, Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveView(t, svc, todo.View{Name: "Short", Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{},
		}})
		h := start(t, svc, 80, 24)
		h.wantScreen("╭─ Everything there is to do…  1 task ─╮")
		h.press("tab")
		h.wantScreen("2 views │", "… ", "0 views │")
		h.press("enter")
		h.wantScreen("Checklist │", "Table     │")
	})
}

// Blank text where nothing is a value clears it: a Number view's title and a
// task's value.
func TestBlankValuesClear(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHours(t, svc, todo.NumberSettings{Title: "Hours left"}, nil)
		h := start(t, svc, 80, 24)
		h.press("v")
		h.toRow("Title")
		h.press("enter", "ctrl+u", "enter")
		h.wantScreen("› Title       None")
		h.noScreen("can't be empty")
	})
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHours(t, svc, todo.NumberSettings{}, func(v todo.View) todo.Node {
			table := mustSaveView(t, svc, todo.View{Name: "Table", Type: todo.ViewTable, Collection: v.Collection})
			return todo.WidgetNode{ViewID: table.ID}
		})
		h := start(t, svc, 80, 24)
		h.press("right", "right")
		h.wantScreen("4.5")
		h.press("down", "e", "ctrl+u", "enter")
		h.noScreen("4.5", "can't be empty")
	})
}
