package tui_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// tableRow is a task of the Groceries table: its Store, Qty and Urgent
// values ("" and false for empty).
type tableRow struct {
	title  string
	done   bool
	store  string
	qty    string
	urgent bool
}

// arrangeTable creates Groceries with Store (Text), Qty (Number) and
// Urgent (Checkbox) columns and the given tasks, and a canvas showing a
// Table view of it.
func arrangeTable(t *testing.T, svc todo.Service, rows ...tableRow) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Groceries")
	done := doneColumn(t, svc, c.ID)
	store := mustAddColumn(t, svc, c.ID, "Store", todo.TypeText)
	qty := mustAddColumn(t, svc, c.ID, "Qty", todo.TypeNumber)
	urgent := mustAddColumn(t, svc, c.ID, "Urgent", todo.TypeCheckbox)
	for _, r := range rows {
		task := todo.Task{CollectionID: c.ID, Title: r.title, Values: map[todo.ColumnID]todo.Value{}}
		if r.done {
			task.Values[done.ID] = todo.Checkbox(true)
		}
		if r.store != "" {
			task.Values[store.ID] = todo.Text(r.store)
		}
		if r.qty != "" {
			f, err := strconv.ParseFloat(r.qty, 64)
			if err != nil {
				t.Fatal(err)
			}
			task.Values[qty.ID] = todo.Number(f)
		}
		if r.urgent {
			task.Values[urgent.ID] = todo.Checkbox(true)
		}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Groceries", Type: todo.ViewTable, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

var groceries = []tableRow{
	{title: "Milk", store: "Aldi", qty: "2"},
	{title: "Eggs", done: true, qty: "12", urgent: true},
	{title: "Bread", store: "Bakery on Main Street", qty: "0.5"},
}

// tableApp starts the app at 80×24 on a canvas showing the Groceries
// Table with the given tasks.
func tableApp(t *testing.T, rows ...tableRow) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeTable(t, svc, rows...)
	return start(t, svc, 80, 24), v
}

// wantRows checks the view's tasks, each written as its cells joined by
// "|": Title, then every custom column (Done first; not Created or
// Updated), such as
// "Milk|[ ]|Aldi|2|[ ]".
func (h *harness) wantRows(v todo.View, want ...string) {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	got := []string{}
	for _, task := range r.Tasks {
		cells := []string{task.Title}
		for _, c := range r.Columns {
			if !todo.IsCustom(c.ID) {
				continue
			}
			val, ok := c.Value(task)
			switch val := val.(type) {
			case todo.Text:
				cells = append(cells, string(val))
			case todo.Number:
				cells = append(cells, strconv.FormatFloat(float64(val), 'f', -1, 64))
			case todo.Checkbox:
				cells = append(cells, box(bool(val)))
			default:
				if c.Type == todo.TypeCheckbox {
					cells = append(cells, box(ok))
				} else {
					cells = append(cells, "")
				}
			}
		}
		got = append(got, strings.Join(cells, "|"))
	}
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		h.t.Errorf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func box(b bool) string {
	if b {
		return "[x]"
	}
	return "[ ]"
}

// wantCell checks the cell cursor: the task, by asking to delete it, and
// the column, by opening the column menu, whose box is titled with it.
func (h *harness) wantCell(title, column string) {
	h.t.Helper()
	h.wantCursor(title)
	h.press("m")
	h.wantScreen("│ " + column + " ")
	h.press("esc")
	h.noScreen("Add column")
}

func TestTableShowsColumnsAndValues(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries...)
		h.wantScreen(
			"╭─ Groceries ─", "3 tasks",
			"Title", "Done │ Store", "Qty │ Urgent",
			"Milk", "[ ]  │ Aldi", "  2 │ [ ]",
			"Eggs", "[x]", " 12 │ [x]",
			"[ ]  │ Bakery on Main Street │ 0.5 │ [ ]",
		)
	})
}

func TestTableCellCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.wantCell("Milk", "Title")
		h.press("right")
		h.wantCell("Milk", "Done")
		h.press("right", "right", "down")
		h.wantCell("Eggs", "Qty")
		// The cursor stops at the edges.
		h.press("right", "right", "right", "down", "down", "down")
		h.wantCell("Bread", "Urgent")
		h.press("left", "up", "k")
		h.wantCell("Milk", "Qty")
		h.press("left", "left", "left", "left", "left")
		h.wantCell("Milk", "Title")
		h.press("end")
		h.wantCell("Bread", "Title")
		// h and l move like left and right; H and L still move focus.
		h.press("l", "l")
		h.wantCell("Bread", "Store")
		h.press("h")
		h.wantCell("Bread", "Done")
		// A text field types them.
		h.press("right", "enter", "ctrl+w")
		h.typeText("hl")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main hl|0.5|[ ]")
	})
}

func TestTableEditText(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.press("right", "right", "enter")
		h.wantScreen("enter save", "tab save and next")
		h.press("ctrl+w")
		h.typeText("Lidl")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Lidl|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")

		// Emptying a cell clears it; e edits too.
		h.press("e", "ctrl+w")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]||2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")

		// esc cancels.
		h.press("down", "e")
		h.typeText("Shop")
		h.press("esc")
		h.wantRows(v, "Milk|[ ]||2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.wantCell("Eggs", "Store")
	})
}

func TestTableEditTitle(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("e", "ctrl+w")
		h.typeText("Oat milk")
		h.press("enter")
		h.wantRows(v, "Oat milk|[ ]|Aldi|2|[ ]")

		// A title can't be emptied: the field stays open and says so.
		h.press("e", "ctrl+w", "ctrl+w", "enter")
		h.wantFooter("Title can't be empty")
		h.press("esc")
		h.wantRows(v, "Oat milk|[ ]|Aldi|2|[ ]")
	})
}

func TestTableEditNumber(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("right", "right", "right", "enter", "backspace")
		h.typeText("1.5e3")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Aldi|1500|[ ]")
		h.wantScreen("1500 │ [ ]")

		// Text that isn't a number is refused, and the field stays open.
		h.press("enter", "ctrl+w")
		h.typeText("lots")
		h.press("enter")
		h.wantScreen(`"lots" isn't a number`)
		h.press("ctrl+w")
		h.typeText("-3")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Aldi|-3|[ ]")

		// Emptying it clears it.
		h.press("enter", "ctrl+w", "backspace", "enter")
		h.wantRows(v, "Milk|[ ]|Aldi||[ ]")
	})
}

func TestTableTabSavesAndMovesRight(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("enter", "ctrl+w")
		h.typeText("Oat milk")
		h.press("tab")
		// Saved, and now typing in Store.
		h.wantRows(v, "Oat milk|[ ]|Aldi|2|[ ]")
		h.press("ctrl+w")
		h.typeText("Lidl")
		h.press("tab", "backspace")
		h.typeText("4")
		// tab skips the checkbox; with no typed cell left, it saves and
		// stops.
		h.press("tab")
		h.wantRows(v, "Oat milk|[ ]|Lidl|4|[ ]")
		h.noScreen("enter save")
		h.wantCell("Oat milk", "Qty")
	})
}

func TestTableToggle(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:2]...)
		// space on a Checkbox cell toggles it.
		h.press("right", "right", "right", "right", "space")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[x]||12|[x]")
		h.press("down", "space")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[x]||12|[ ]")
		// enter on a checkbox toggles it too.
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[x]||12|[x]")

		// On any other cell space toggles the view's check, Done, as in
		// a Checklist.
		h.press("left", "space")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[ ]||12|[x]")
		h.press("home", "left", "left", "enter")
		h.wantRows(v, "Milk|[x]|Aldi|2|[x]", "Eggs|[ ]||12|[x]")
	})
}

func TestTableAdd(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:2]...)
		// The draft row opens below the cursor, typing the title; tab
		// fills in the row, and enter creates the task.
		h.press("a")
		h.typeText("Butter")
		h.press("tab")
		h.typeText("Lidl")
		h.press("tab")
		h.typeText("1")
		h.wantScreen("Butter", "Lidl")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Butter|[ ]|Lidl|1|[ ]")

		// The next task's draft opens below it, typing the title; tab
		// past the last typed cell creates it too.
		h.wantScreen("enter save & next · tab next cell · esc stop adding")
		h.typeText("Jam")
		h.press("tab", "tab", "tab")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Butter|[ ]|Lidl|1|[ ]", "Jam|[ ]|||[ ]")

		// esc stops adding, and the cursor is on the last task added.
		h.wantScreen("esc stop adding")
		h.press("esc")
		h.noScreen("esc stop adding")
		h.wantCell("Jam", "Title")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Butter|[ ]|Lidl|1|[ ]", "Jam|[ ]|||[ ]")
	})
}

func TestTableAddDiscards(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t)
		h.wantScreen("Title", "Done │ Store", "No tasks yet · a to add")

		// An empty title discards the draft, whatever else was typed.
		h.press("a", "tab")
		h.typeText("Lidl")
		h.press("enter")
		h.wantRows(v)

		// esc discards it.
		h.press("a")
		h.typeText("Butter")
		h.press("esc")
		h.wantRows(v)
		h.noScreen("Butter")

		// A bad number keeps the draft open.
		h.press("a")
		h.typeText("Butter")
		h.press("tab", "tab")
		h.typeText("x")
		h.press("enter")
		h.wantScreen(`"x" isn't a number`)
		h.press("backspace", "enter")
		h.wantRows(v, "Butter|[ ]|||[ ]")
		h.wantScreen("esc stop adding") // the next draft
		h.press("esc")
		h.noScreen("esc stop adding")
	})
}

func TestTableDelete(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.press("down", "d")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.wantCursor("Bread")
	})
}

func TestTableColumnMenuAdd(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("m")
		h.wantScreen("Add column", "Rename column", "Delete column", "enter select")
		h.press("enter")
		h.wantScreen("New column name")
		h.typeText("Aisle")
		h.press("enter")
		h.wantScreen(`Type of "Aisle"`, "Text", "Number", "Checkbox")
		h.press("down", "enter")
		h.noScreen("Add column")
		h.wantScreen("Aisle")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]|")
		// The cursor moves to the new column, ready to fill in.
		h.wantCell("Milk", "Aisle")
		h.press("enter")
		h.typeText("7")
		h.press("enter")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]|7")
	})
}

func TestTableColumnMenuAddRejectsName(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		// A taken name: the error shows and the menu goes back to the
		// name.
		h.press("m", "enter")
		h.typeText("qty")
		h.press("enter", "enter")
		h.wantScreen(`column "Qty" already exists`, "New column name")
		h.press("backspace", "backspace", "backspace")
		h.typeText("Title")
		h.press("enter", "enter")
		h.wantScreen(`column "Title" already exists`, "New column name")
		h.press("esc")
		h.noScreen("New column name")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]")

		// A blank name is refused.
		h.press("m", "enter", "space", "enter")
		h.wantScreen("New column name", "the name can't be empty")
	})
}

func TestTableColumnMenuRename(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:1]...)
		h.press("right", "right", "m", "down", "enter")
		h.wantScreen(`Rename "Store"`)
		h.press("ctrl+w")
		h.typeText("Shop")
		h.press("enter")
		h.wantScreen("Shop")
		h.noScreen("Store")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]")
		h.wantCell("Milk", "Shop")

		// A taken name is refused and the field stays open.
		h.press("m", "down", "enter", "ctrl+w")
		h.typeText("Urgent")
		h.press("enter")
		h.wantScreen(`column "Urgent" already exists`, `Rename "Shop"`)
	})
}

func TestTableColumnMenuDelete(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries...)
		h.press("right", "right", "m", "down", "down", "enter")
		h.wantConfirm(`Delete column "Store"? It goes to the Trash with its values in 2 tasks in Groceries.`)
		h.press("n")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]", "Bread|[ ]|Bakery on Main Street|0.5|[ ]")
		h.press("m", "down", "down", "enter", "y")
		h.wantScreen(`Deleted "Store" · u to undo`)
		h.press("home") // clears the footer
		h.noScreen("Store", "Aldi")
		h.wantRows(v, "Milk|[ ]|2|[ ]", "Eggs|[x]|12|[x]", "Bread|[ ]|0.5|[ ]")
		// The cursor keeps its place, now on the next column.
		h.wantCell("Milk", "Qty")
	})
}

// A filtered view shows only some tasks, but the column goes from all
// of them: the prompt counts the collection's tasks with a value in it,
// not the view's.
func TestTableColumnMenuDeleteFiltered(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "Milk"}}}
		v = mustSaveView(t, svc, v)
		h := start(t, svc, 80, 24)
		h.noScreen("Bread")
		h.press("right", "right", "m", "down", "down", "enter")
		h.wantConfirm(`Delete column "Store"? It goes to the Trash with its values in 2 tasks in Groceries.`)
		h.press("y")
		h.wantScreen(`Deleted "Store" · u to undo`)
		h.press("home") // clears the footer
		h.noScreen("Store", "Aldi")
		h.wantRows(v, "Milk|[ ]|2|[ ]")
		// The tasks the view hides lose the column too.
		cols, err := svc.ListColumns(t.Context(), v.Collection)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cols {
			if c.Name == "Store" {
				t.Fatalf("column Store still in the collection: %+v", cols)
			}
		}
	})
}

// The delete prompt says "1 task" for one, and says plainly when no task
// has a value in the column.
func TestTableColumnMenuDeleteCounts(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries[:1]...)
		h.press("right", "right", "m", "down", "down", "enter")
		h.wantConfirm(`Delete column "Store"? It goes to the Trash with its value in 1 task in Groceries.`)
		h.press("n", "right", "right", "m", "down", "down", "enter")
		h.wantConfirm(`Delete column "Urgent"? It goes to the Trash. No task in Groceries has a value in it.`)
	})
}

func TestTableColumnMenuOnBuiltins(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := tableApp(t, groceries[:1]...)
		// Title can't be deleted, moved or hidden: the cursor can't
		// reach those items, and skips from Rename column to Sort
		// ascending.
		h.press("m", "down", "down", "up", "up", "enter")
		h.wantScreen("New column name")
		h.press("esc")
		// It can be renamed: the collection's name for it changes.
		h.press("m", "down", "enter")
		h.wantScreen(`Rename "Title"`)
		h.press("ctrl+w")
		h.typeText("Item")
		h.press("enter")
		h.wantScreen("Item", "Done │ Store")
		h.wantCell("Milk", "Item")
		// Done is an ordinary column: it can be hidden, the last item.
		h.press("right", "m", "end", "enter")
		h.noScreen("Done")
		h.wantCell("Milk", "Store")
	})
}

func TestTableClick(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := tableApp(t, groceries[:2]...)
		// The top border is screen row 0, the header row 1, the line
		// under it row 2, and the tasks start at row 3. The body starts
		// at column 2.
		done, qty, urgent := h.headerX("Done"), h.headerX("Qty"), h.headerX("Urgent")

		h.click(qty+1, 4)
		h.wantCell("Eggs", "Qty")
		h.wantRows(v, "Milk|[ ]|Aldi|2|[ ]", "Eggs|[x]||12|[x]")

		// Clicking a checkbox toggles it.
		h.click(urgent, 3)
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[x]||12|[x]")
		h.click(done+1, 4)
		h.wantRows(v, "Milk|[ ]|Aldi|2|[x]", "Eggs|[ ]||12|[x]")

		// The header, the line under it and the gaps between columns do
		// nothing.
		h.click(qty, 1)
		h.click(qty, 2)
		h.click(qty-1, 3)
		h.wantCell("Eggs", "Done")
	})
}

func TestGoldenTable(t *testing.T) {
	golden(t, "table", func(t *testing.T, svc todo.Service) {
		arrangeTable(t, svc, groceries...)
	}, func(h *harness) {
		h.press("down", "right", "right", "right")
	})
}

func TestGoldenTableColumnMenu(t *testing.T) {
	golden(t, "table-column-menu", func(t *testing.T, svc todo.Service) {
		arrangeTable(t, svc, groceries...)
	}, func(h *harness) {
		h.press("right", "right", "m")
	})
}

func TestGoldenTableEditing(t *testing.T) {
	golden(t, "table-adding", func(t *testing.T, svc todo.Service) {
		arrangeTable(t, svc, groceries...)
	}, func(h *harness) {
		h.press("a")
		h.typeText("Butter")
		h.press("tab")
		h.typeText("Lidl")
	})
}

func mustAddColumn(t *testing.T, svc todo.Service, id todo.CollectionID, name string, typ todo.ColumnType) todo.Column {
	t.Helper()
	c, err := svc.AddColumn(t.Context(), todo.Column{CollectionID: id, Name: name, Type: typ})
	if err != nil {
		t.Fatalf("AddColumn(%q): %v", name, err)
	}
	return c
}
