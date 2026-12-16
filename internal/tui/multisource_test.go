package tui_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

// arrangeEverything creates Home (Due, a Date, and Est, a Number) and Work
// (due, a Date, Est, a Text, and Owner), a task in each, and a canvas
// showing a view of both of the given type, named Everything.
func arrangeEverything(t *testing.T, svc todo.Service, typ todo.ViewType) todo.View {
	t.Helper()
	home := mustCreateCollection(t, svc, "Home")
	work := mustCreateCollection(t, svc, "Work")
	homeDue := mustAddColumn(t, svc, home.ID, "Due", todo.TypeDate)
	homeEst := mustAddColumn(t, svc, home.ID, "Est", todo.TypeNumber)
	workDue := mustAddColumn(t, svc, work.ID, "due", todo.TypeDate)
	workEst := mustAddColumn(t, svc, work.ID, "Est", todo.TypeText) // doesn't align
	owner := mustAddColumn(t, svc, work.ID, "Owner", todo.TypeText)
	day := todo.NewDate(2026, time.December, 15)
	for _, task := range []todo.Task{
		{CollectionID: home.ID, Title: "Water plants", Values: map[todo.ColumnID]todo.Value{homeDue.ID: day, homeEst.ID: todo.Number(1)}},
		{CollectionID: work.ID, Title: "Ship report", Values: map[todo.ColumnID]todo.Value{workDue.ID: day, workEst.ID: todo.Text("2h"), owner.ID: todo.Text("Ann")}},
	} {
		if _, err := svc.CreateTask(t.Context(), task); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Everything", Type: typ, Sources: []todo.CollectionID{home.ID, work.ID}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

func everythingApp(t *testing.T, typ todo.ViewType) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeEverything(t, svc, typ)
	return start(t, svc, 100, 24), v
}

// wantColumns checks the view's columns, each written as its name and its
// members' collections, such as "Due:Home,Work".
func (h *harness) wantColumns(v todo.View, want ...string) {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	var got []string
	for _, c := range r.Columns {
		var colls []string
		for _, m := range c.Members {
			src, _ := r.Source(m.CollectionID)
			colls = append(colls, src.Name)
		}
		got = append(got, c.Name+":"+strings.Join(colls, ","))
	}
	if !slices.Equal(got, want) {
		h.t.Errorf("columns = %q, want %q", got, want)
	}
}

func TestMultiSourceChecklist(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := everythingApp(t, todo.ViewChecklist)
		h.wantScreen("Water plants · Home", "Ship report · Work")

		// A new task goes into the collection of the task above it.
		h.press("down", "a")
		h.typeText("Invoice")
		h.press("enter")
		h.wantScreen("Invoice · Work")
		h.wantTasks(v, "Water plants", "Ship report", "Invoice")
	})
}

func TestMultiSourceTableCollectionColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := everythingApp(t, todo.ViewTable)
		// It follows Title. Due aligns; the two Ests don't (Number and
		// Text), and a column a collection lacks is blank.
		h.wantScreen("Title", "Collection Due", "Est Est", "Owner")
		h.wantScreen("Water plants", "Home", "2026-12-15", "1")
		h.wantScreen("Ship report", "Work", "2026-12-15", "2h", "Ann")

		// It's read-only: it can't be edited, renamed, deleted or sorted
		// by, but it moves and hides.
		h.press("right", "right", "enter")
		h.noScreen("New column name")
		h.press("m")
		h.wantScreen("│ Collection ", "Move right", "Hide column")
		h.noScreen("Sort ascending")
		// Down skips Rename, Delete and Move left, to Move right.
		h.press("down", "enter")
		h.wantScreen("Due        Collection")
		h.wantCell("Water plants", "Collection")
		h.press("m", "end", "enter")
		h.noScreen("Collection")
		if !h.view(v.ID).Hidden(todo.CollectionColumnID) {
			t.Error("Collection column not hidden in the view's entries")
		}

		// View settings brings it back.
		h.press("v")
		h.wantScreen("[x] Due", "[ ] Collection")
		// Name, Type, Home, Work, + Add condition, + Add sort…, Done, Due,
		// Collection; Title is skipped.
		h.press("down", "down", "down", "down", "down", "down", "down", "down", "space")
		h.wantScreen("[x] Collection")
		h.press("esc")
		h.wantScreen("Due        Collection")
	})
}

func TestMultiSourceTableAddColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := everythingApp(t, todo.ViewTable)
		addColumn := func(name string, typeDowns int, source ...string) {
			h.press("m", "enter")
			h.typeText(name)
			h.press("enter")
			for range typeDowns {
				h.press("down")
			}
			h.press("enter")
			h.wantScreen("Add \""+name+"\" to", "All sources", "Home", "Work")
			h.press(source...)
		}

		// Columns come in source order: Home's, then those only Work has.
		addColumn("Notes", 0, "enter")
		h.wantColumns(v, "Due:Home,Work", "Est:Home", "Notes:Home,Work", "Est:Work", "Owner:Work")

		// One source only.
		addColumn("Room", 0, "down", "enter")
		h.wantColumns(v, "Due:Home,Work", "Est:Home", "Notes:Home,Work", "Room:Home", "Est:Work", "Owner:Work")

		// All sources skips those that have the column already, and the
		// new member takes the existing one's name …
		addColumn("owner", 0, "enter")
		h.wantColumns(v, "Due:Home,Work", "Est:Home", "Notes:Home,Work", "Room:Home", "Owner:Home,Work", "Est:Work")

		// … and fails, naming the collection, on a type clash. The menu
		// goes back to the name.
		addColumn("Room", 1, "enter")
		h.wantScreen(`"Home" already has a Text column "Room"`, "New column name")
		h.press("esc")
		h.wantColumns(v, "Due:Home,Work", "Est:Home", "Notes:Home,Work", "Room:Home", "Owner:Home,Work", "Est:Work")
	})
}

func TestMultiSourceTableRenameAligned(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := everythingApp(t, todo.ViewTable)
		h.press("right", "right", "right", "m", "down", "enter", "ctrl+w")
		h.typeText("Deadline")
		h.press("enter")
		h.wantScreen(`Rename "Due" to "Deadline" in Home and Work? y/n`)
		h.press("n")
		h.wantColumns(v, "Due:Home,Work", "Est:Home", "Est:Work", "Owner:Work")

		h.press("m", "down", "enter", "ctrl+w")
		h.typeText("Deadline")
		h.press("enter", "y")
		h.wantColumns(v, "Deadline:Home,Work", "Est:Home", "Est:Work", "Owner:Work")
		h.wantScreen("Deadline")

		// All or nothing: Work has an Owner, so Home's column keeps
		// its name too.
		h.press("m", "down", "enter", "ctrl+w")
		h.typeText("Owner")
		h.press("enter", "y")
		h.wantScreen(`in "Work": column "Owner" already exists`)
		h.wantColumns(v, "Deadline:Home,Work", "Est:Home", "Est:Work", "Owner:Work")
	})
}

func TestMultiSourceTableDeleteAligned(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := everythingApp(t, todo.ViewTable)
		h.press("right", "right", "right", "m", "down", "down", "down", "enter")
		h.wantScreen(`Delete column "Due" from Home and Work? 2 tasks lose their value. y/n`)
		h.press("y")
		h.wantColumns(v, "Est:Home", "Est:Work", "Owner:Work")
		h.noScreen("2026-12-15")
	})
}

func TestMultiSourceTableOptionsSpread(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		mustAddColumnWith(t, svc, todo.Column{CollectionID: home.ID, Name: "Prio", Type: todo.TypeSelect, Options: options("Low", "High")})
		mustAddColumnWith(t, svc, todo.Column{CollectionID: work.ID, Name: "Prio", Type: todo.TypeSelect, Options: options("Low", "Urgent", "High")})
		v := mustSaveView(t, svc, todo.View{Name: "Both", Type: todo.ViewTable, Sources: []todo.CollectionID{home.ID, work.ID}})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24)

		// Edit options lists the first member's (Home's) options; a
		// rename and a new option reach Work too.
		h.press("right", "right", "right", "m", "down", "down", "enter")
		h.wantScreen(`Options of "Prio"`, "Low", "High", "+ New option…")
		h.press("enter", "ctrl+w")
		h.typeText("Minor")
		h.press("enter", "a")
		h.typeText("Med")
		h.press("enter")
		h.wantOptions(v, "Prio", "Minor", "High", "Med")
		labels := func(r todo.ViewResult) []string {
			var out []string
			for _, o := range r.Columns[0].Members[1].Options {
				out = append(out, o.Label)
			}
			return out
		}
		r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := labels(r), []string{"Minor", "Urgent", "High", "Med"}; !slices.Equal(got, want) {
			t.Errorf("Work's options = %q, want %q", got, want)
		}
	})
}

func TestGoldenMultiSourceTable(t *testing.T) {
	golden(t, "multi-source-table", func(t *testing.T, svc todo.Service) {
		arrangeEverything(t, svc, todo.ViewTable)
	}, func(h *harness) {
		h.press("down", "right", "right")
	})
}

func TestGoldenMultiSourceChecklist(t *testing.T) {
	golden(t, "multi-source-checklist", func(t *testing.T, svc todo.Service) {
		arrangeEverything(t, svc, todo.ViewChecklist)
	}, func(h *harness) {
		h.press("down")
	})
}
