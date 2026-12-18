package tui_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// search opens the focused widget's search and types s.
func (h *harness) search(s string) {
	h.t.Helper()
	h.press("/")
	h.typeText(s)
}

// accentFg is the accent colour as SGR parameters.
var accentFg = func() string {
	r, g, b, _ := widget.ColorAccent.RGBA()
	return "2;" + strconv.Itoa(int(r>>8)) + ";" + strconv.Itoa(int(g>>8)) + ";" + strconv.Itoa(int(b>>8))
}()

// noSearch fails the test if a search line shows.
func (h *harness) noSearch() {
	h.t.Helper()
	if strings.Contains(h.screen(), "│  / ") || strings.Contains(h.screen(), "│  /\n") {
		h.t.Errorf("a search line shows:\n%s", h.screen())
	}
}

// wantLit fails the test unless the letters highlighted as matches, on the
// line showing text, are want: those in the accent colour, and
// underlined as well in the cell under a Table's cursor, which is in that
// colour and bold anyway.
func (h *harness) wantLit(text, want string) {
	h.t.Helper()
	for y, l := range strings.Split(h.screen(), "\n") {
		if !strings.Contains(l, text) {
			continue
		}
		got := ""
		for _, c := range cells(h.rawLine(y)) {
			if c.fg == accentFg && (!c.bold || c.underlined) && !strings.Contains("│┃╭╮╰╯─", c.text) {
				got += c.text
			}
		}
		if got != want {
			h.t.Errorf("on the line showing %q, %q is highlighted, want %q", text, got, want)
		}
		return
	}
	h.t.Errorf("screen does not contain %q:\n%s", text, h.screen())
}

var chores = []string{"Call the dentist", "Buy milk", "Prefix the notes", "Dentist appointment", "Fix the tap"}

func TestChecklistSearchNarrows(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, chores...)
		h.wantFooter("space toggle Done · a add task · / search · d delete task · ? help")
		h.press("/")
		// The line shows at once, above the rows, which all still show.
		h.wantScreen(" /\n [ ] Call the dentist\n", "5 tasks")
		h.wantFooter("enter close search · esc clear search")
		h.typeText("fix")
		h.wantScreen(" / fix\n [ ] Prefix the notes\n [ ] Fix the tap\n\n", " 2 of 5 tasks ─╮")
		h.wantFooter("enter keep search · esc clear search")

		// Keys that act on rows are text.
		h.press("backspace", "backspace", "backspace")
		h.typeText("jkda?")
		h.wantScreen(" / jkda?", "No tasks match your search", "0 of 5 tasks")
		h.press("ctrl+w")
		h.typeText("dent appt")
		h.wantScreen(" / dent appt\n [ ] Dentist appointment\n\n", "1 of 5 tasks")

		// enter keeps it, and the line; `/` reopens it with its text.
		h.press("enter")
		h.wantScreen(" / dent appt\n [ ] Dentist appointment\n\n")
		h.wantFooter("space toggle Done · a add task · / search · esc clear search · ? help")
		h.press("/", "ctrl+w")
		h.wantScreen(" / dent\n [ ] Call the dentist\n [ ] Dentist appointment\n\n", "2 of 5 tasks")

		// esc clears it while typing, and on the rows.
		h.press("esc")
		h.noSearch()
		h.wantScreen(" [ ] Call the dentist\n [ ] Buy milk\n", "─ 5 tasks ─╮")
		h.search("milk")
		h.press("enter", "esc")
		h.noScreen(" / milk")
		h.wantScreen("─ 5 tasks ─╮")
		h.wantTasks(v, chores...)
	})
}

// enter on an empty search closes it.
func TestSearchEnterEmptyCloses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, chores...)
		for _, text := range []string{"", "  "} {
			h.search(text)
			h.press("enter")
			h.noSearch()
			h.wantCursor("Call the dentist")
		}
	})
}

func TestSearchCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, chores...)
		h.press("down", "down", "down")
		// It stays on its task while that matches.
		h.search("dent")
		h.press("enter")
		h.wantCursor("Dentist appointment")
		// Otherwise it goes to the first match.
		h.press("/", "ctrl+w")
		h.typeText("fix")
		h.press("enter")
		h.wantCursor("Prefix the notes")
		// up and down move it while typing; clearing keeps it there.
		h.press("/", "down", "esc")
		h.wantCursor("Fix the tap")
		h.search("the")
		h.press("up", "up", "enter")
		h.wantCursor("Call the dentist")
		h.press("esc")
		// A search that matched nothing goes back to the task it was on.
		h.press("down")
		h.search("zzz")
		h.press("enter", "d", "space", "e", "o") // act on nothing
		h.noScreen("Confirm")
		h.press("esc")
		h.wantCursor("Buy milk")
	})
}

func TestSearchAddClears(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, chores...)
		h.search("appt")
		h.press("enter", "a")
		h.noScreen(" / appt")
		// The draft opens below the task the cursor was on.
		h.wantScreen(" [ ] Dentist appointment\n [ ]\n [ ] Fix the tap")
		h.typeText("Floss")
		h.press("enter", "esc")
		h.wantScreen(" [ ] Fix the tap\n [ ] Floss\n", "6 tasks")
		h.wantTasks(v, append(append([]string{}, chores...), "Floss")...)
	})
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries...)
		h.search("bread")
		h.press("enter", "a")
		h.noScreen(" / bread")
		h.typeText("Butter")
		h.press("enter", "esc")
		h.wantScreen("4 tasks")
		h.wantCell("Butter", "Title")
	})
}

// A task edited so that it no longer matches stays until the cursor
// leaves it, wherever it was edited.
func TestSearchKeepsEditedTask(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, chores...)
		h.search("dent")
		h.press("enter", "e", "ctrl+w")
		h.typeText("plumber")
		h.press("enter")
		h.wantScreen(" / dent\n [ ] Call the plumber\n [ ] Dentist appointment\n\n", "1 of 5 tasks")
		h.wantTasks(v, "Call the plumber", "Buy milk", "Prefix the notes", "Dentist appointment", "Fix the tap")
		h.press("down")
		h.noScreen("plumber")
		h.wantCursor("Dentist appointment")

		// On the task page.
		h.press("o", "enter", "ctrl+w", "ctrl+w")
		h.typeText("Eye test")
		h.press("enter", "esc")
		h.wantScreen(" / dent\n [ ] Eye test\n\n", "0 of 5 tasks")
		// Typing drops it too.
		h.press("/", "ctrl+w")
		h.typeText("fix")
		h.noScreen("Eye test")
	})
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.search("aldi")
		h.press("enter", "right", "right", "enter", "ctrl+w")
		h.typeText("Coop")
		h.press("enter")
		h.wantScreen("Milk ", "Coop", "0 of 3 tasks")
		h.wantRows(v, "Milk|[ ]|Coop|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.press("down")
		h.wantCell("Milk", "Store") // the only row: the cursor is still on it
	})
}

// A ticked task follows done_linger whether or not a search is on.
func TestSearchTickedTaskLingers(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := todoList(t)
		h.search("e")
		h.wantScreen(" / e\n [ ] Eggs\n [ ] Bread\n\n", "2 of 3 tasks")
		h.press("enter", "space")
		h.wantScreen(" / e\n [x] Eggs\n [ ] Bread\n\n", "1 of 2 tasks")
		h.wait(2 * time.Second)
		h.wantScreen(" / e\n [ ] Bread\n\n", "1 of 2 tasks")
		h.wantCursor("Bread")

		// Cleared while a task lingers, it goes back to its place.
		h.press("space", "esc")
		h.wantScreen(" [ ] Milk\n [x] Bread\n\n", "1 task")
		h.press("up")
		h.noScreen("Bread")
	})
}

func TestTableSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries...)
		h.wantFooter("enter edit cell · a add task · / search · m column menu · ? help")
		before := strings.Split(h.content(), "\n")[1]
		// Words may match in different columns, here Title and Store.
		h.search("street br")
		h.press("enter")
		h.wantScreen(" / street br\n"+before+"\n", "1 of 3 tasks")
		h.noScreen("Milk", "Eggs")
		h.wantCell("Bread", "Title")
		h.wantLit("Bakery on", "Br"+"Br"+"Street") // Bread, then Bakery's B and r

		h.press("/", "ctrl+w", "ctrl+w")
		h.typeText("nothing")
		h.wantScreen(" / nothing\n", "No tasks match your search", "0 of 3 tasks")
		h.press("esc")
		h.wantScreen("3 tasks")
		h.wantCell("Bread", "Title")
	})
}

// Checkboxes aren't searched, ticked or not, nor lit when a title
// matches.
func TestTableSearchSkipsCheckboxes(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		for _, q := range []string{"x", "[x]", "[", "[ ]"} {
			h.search(q)
			h.wantScreen("No tasks match your search", "0 of 3 tasks")
			h.press("esc")
		}

		h.press("home", "enter", "ctrl+w")
		h.typeText("Wax")
		h.press("enter", "down", "enter", "ctrl+w")
		h.typeText("Box")
		h.press("enter")
		h.search("x")
		h.wantScreen("Wax", "Box", "[x]", "2 of 3 tasks")
		h.press("enter", "up")
		h.wantLit("Box", "x") // not the ticked box's
	})
}

// Values are searched whole: cut short, on lines the cell doesn't show,
// and in columns scrolled off to the side; hidden columns never.
func TestTableSearchesWholeValues(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		store := storeID(t, svc, v)
		v = mustSaveView(t, svc, v.WithWidth(store, 8))
		h := start(t, svc, 80, 24)
		milk := taskTitled(t, svc, v, "Milk")
		if _, err := svc.UpdateTask(t.Context(), milk.ID, todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{store: todo.Text("Aldi\nback shelf")}}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.search("main")
		h.wantScreen("Bakery …", "1 of 3 tasks")
		h.wantLit("Bakery …", "…")
		h.press("ctrl+w")
		h.typeText("shelf")
		h.wantScreen("Aldi …", "1 of 3 tasks")
		h.wantLit("Aldi …", "…")
		h.press("ctrl+w")
		h.typeText("12")
		h.wantLit("Eggs", "12") // right-aligned
		h.press("enter", "esc")

		// Hiding the column searched updates the results.
		h.search("shelf")
		h.press("enter")
		v = h.view(v.ID)
		for i := range v.Columns {
			if v.Columns[i].Column == store {
				v.Columns[i].Hidden = true
			}
		}
		mustSaveView(t, svc, v)
		h.settle()
		h.wantScreen(" / shelf\n", "No tasks match your search", "0 of 3 tasks")
	})
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries...)
		h.send(tea.WindowSizeMsg{Width: 40, Height: 24})
		h.noScreen("Bakery")
		h.search("bakery")
		h.wantScreen("Bread", "1 of 3 tasks")
	})
}

// Clicks, the scrollbar and the dividers are a line further down while
// the search line shows.
func TestSearchMouse(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, chores...)
		h.search("dent")
		h.click(20, 1) // the search line
		h.click(4, 3)  // the second row's box
		h.wantTasks(v, "Call the dentist", "Buy milk", "Prefix the notes", "x Dentist appointment", "Fix the tap")
		h.typeText("i") // still typing
		h.wantScreen(" / denti\n")
		h.press("enter")
		h.wantCursor("Dentist appointment")
		h.click(20, 2)
		h.wantCursor("Call the dentist")
		h.click(20, 4) // below the rows
		h.wantCursor("Call the dentist")
	})
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.search("r")
		h.press("enter")
		h.wantScreen("1 of 3 tasks")
		h.press("esc")
		h.search("i") // Milk and Bread
		h.press("enter")
		h.click(5, 5) // line 1 search, 2 header, 3 rule, 4 Milk, 5 Bread
		h.wantCell("Bread", "Title")

		// The divider after Title is dragged from its header, a line down.
		before, _, _ := strings.Cut(strings.Split(h.content(), "\n")[2], "│")
		x := len([]rune(before)) + 2
		h.click(x, 2)
		h.drag(x+5, 2)
		h.release(x+5, 2)
		if got := h.view(v.ID).Width(todo.TitleColumnID); got != 25 {
			t.Errorf("Title is %d wide after dragging its divider, want 25", got)
		}
		h.wantScreen(" / i\n")
	})
	test(t, func(t *testing.T) {
		h := longChecklist(t)
		h.search("task")
		h.press("enter")
		top := h.edge(79, 1)
		if top != "│" {
			t.Errorf("the scrollbar starts beside the search line: %q", top)
		}
		h.press("end")
		h.wantScreen(" of ")
	})
}

// Wrapped titles stay searchable and highlighted over their lines, and a
// click on any of them picks the row.
func TestSearchWrapped(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc, "Milk", "Call the dentist about the appointment on Tuesday")
		mustSaveView(t, svc, v.WithWrap(todo.TitleColumnID, todo.WrapFull))
		h := start(t, svc, 30, 12)
		h.search("appt tues")
		h.press("enter")
		h.wantScreen(" / appt tues\n [ ] Call the dentist\n     about the appointment\n     on Tuesday")
		h.wantLit("appointment", "appt")
		h.wantLit("Tuesday", "Tues")
		h.click(10, 4)
		h.wantCursor("Call the dentist about the appointment on Tuesday")
	})
}

func TestSearchHighlights(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Prefix it", "Fix 牛乳 crème", "x Fixed")
		h.search("fix")
		// On the cursor row, whose highlight still spans the row, on
		// others, and on a done task's title.
		h.wantLit("Prefix", "fix")
		h.wantLit("crème", "Fix")
		h.wantLit("Fixed", "Fix")
		h.wantHighlight(2, 2, 78, hasSelectionBg)
		h.press("ctrl+w")
		h.typeText("牛乳")
		h.wantLit("crème", "牛乳")
	})
	test(t, func(t *testing.T) {
		// The cell under a Table's cursor is in the accent colour already:
		// the match is underlined in it.
		h, _ := tableApp(t, groceries...)
		h.search("mi")
		h.wantLit("Milk", "Mi")
		h.wantHighlight(4, 2, 78, hasSelectionBg)
	})
}

func TestBrowserSearch(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startBrowser(t)
		h.wantFooter("enter edit cell · a add task · / search · esc back · o open task · d delete task · m column menu · ? help")
		h.search("bre")
		h.wantScreen(" / bre", "1 of 2 tasks", "Bread")
		h.noScreen("Aldi")
		h.press("enter")
		// The task page opens over it, and comes back to the search.
		h.press("o")
		h.wantScreen("Groceries · task")
		h.press("esc")
		h.wantScreen(" / bre", "1 of 2 tasks")
		// esc clears the search, and then closes the browser.
		h.press("esc")
		h.wantScreen("╭─ Groceries · all tasks ", " 2 tasks ─╮")
		h.noScreen(" / bre")
		h.wantCursor("Bread")
		h.press("esc")
		if h.browser() != "" {
			t.Error("a second esc left the browser open")
		}
		// It starts afresh each time.
		h.press("enter")
		h.noScreen(" / bre")
	})
}

// Each widget has its own search, which survives focus moves and
// rebuilds.
func TestSearchIsPerWidgetAndSurvives(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Chores")
		for _, title := range chores {
			mustCreateTask(t, svc, c.ID, title)
		}
		v := mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{
			Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: v.ID},
		}})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Work", Root: todo.WidgetNode{ViewID: v.ID}})
		f := newFakeSettings()
		h := start(t, svc, 120, 40, tui.WithSettings(f))
		both := func() {
			t.Helper()
			h.wantScreen(" / dent", " / fix")
			if n := strings.Count(h.screen(), "2 of 5 tasks"); n != 2 {
				t.Errorf("%d widgets show 2 of 5 tasks, want 2:\n%s", n, h.screen())
			}
		}
		h.search("dent")
		h.press("enter", "L")
		h.search("fix")
		h.press("enter", "H")
		both()

		// Another canvas showing the view has none, and coming back finds
		// both.
		h.press("]")
		h.wantScreen("5 tasks")
		h.noSearch()
		h.press("[")
		both()

		// A Settings change rebuilds every widget.
		h.openSettings(f, "date_format")
		h.press("enter", "esc")
		both()

		// So does showing the view as another type, even by way of one
		// that has no search.
		for _, typ := range []todo.ViewType{todo.ViewTable, todo.ViewNumber, todo.ViewChecklist} {
			v = h.view(v.ID)
			v.Type = typ
			mustSaveView(t, svc, v)
			h.settle()
			if typ == todo.ViewNumber {
				h.noSearch()
			} else {
				both()
			}
		}

		// A change elsewhere shows as it comes.
		mustCreateTask(t, svc, c.ID, "Fix the gate")
		h.settle()
		h.wantScreen("3 of 6 tasks", "2 of 6 tasks", "Fix the gate")

		// Another view in the widget ends its search, and only its.
		mustSaveView(t, svc, todo.View{Name: "Other", Type: todo.ViewChecklist, Collection: c.ID})
		h.press(":")
		h.typeText("show view other")
		h.press("enter")
		h.noScreen(" / dent")
		h.wantScreen(" / fix")
	})
}

// Menus, pickers and fields open over the rows a search leaves, and esc
// closes them before it clears the search.
func TestTableSearchMenus(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.search("bread")
		h.press("enter", "right", "right", "m")
		h.wantScreen(" / bread", "Add column")
		h.press("esc")
		h.wantScreen(" / bread")
		h.noScreen("Add column")
		h.press("enter", "esc") // a field, cancelled
		h.wantScreen(" / bread")
		h.press("esc")
		h.noScreen(" / bread")

		h.press("home")
		h.search("bread")
		h.press("enter", "space") // toggles Bread, not the first row
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[x]|Bakery on Main Street|0.5|[ ]")
	})
	test(t, func(t *testing.T) {
		// Resize mode keeps its keys.
		svc := localtest.New(t)
		arrangeTable(t, svc, groceries...)
		k, err := keymap.Standard().WithOverrides(map[string][]string{"column.resize": {"R"}})
		if err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 80, 24, tui.WithKeymap(k))
		h.search("bread")
		h.press("enter", "R")
		h.wantScreen("resizing Title", " / bread")
		h.press("right", "esc")
		h.noScreen("resizing Title")
		h.wantScreen(" / bread")
	})
}

// Overrides rebind the search, and its hints follow.
func TestSearchRemapped(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, chores...)
		k, err := keymap.Standard().WithOverrides(map[string][]string{"item.filter": {"f"}, "cursor.down": {"n", "ctrl+n"}})
		if err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 80, 24, tui.WithKeymap(k))
		h.wantFooter("space toggle Done · a add task · f search · d delete task · ? help")
		h.press("f")
		h.typeText("fn") // text in the field
		h.wantScreen(" / fn")
		h.press("backspace", "ctrl+n", "enter")
		h.wantCursor("Fix the tap")
	})
}

func TestSearchPasteAndPalette(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, chores...)
		h.press(":")
		h.typeText("search")
		h.press("enter")
		h.send(tea.PasteMsg{Content: "appt"})
		h.wantScreen(" / appt\n [ ] Dentist appointment\n\n", "1 of 5 tasks")
	})
}

func TestGoldenSearch(t *testing.T) {
	golden(t, "search-checklist", func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, chores...) }, func(h *harness) {
		h.search("dent")
		h.press("enter")
	})
	golden(t, "search-table", func(t *testing.T, svc todo.Service) { arrangeTable(t, svc, groceries...) }, func(h *harness) {
		h.search("i")
	})
	golden(t, "search-none", func(t *testing.T, svc todo.Service) { arrangeTable(t, svc, groceries...) }, func(h *harness) {
		h.search("zzz")
		h.press("enter")
	})
}
