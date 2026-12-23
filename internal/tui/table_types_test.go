package tui_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
)

// workRow is a task of the Work table. Its Due (Date), At (Date with time)
// and Priority (Select) values are written as ISO dates and labels, its
// Tags (Multi-select) as labels joined by ","; "" is empty.
type workRow struct {
	title, due, at, priority, tags string
}

// arrangeWork creates Work with Due, At, Priority (Low, Med, High) and
// Tags (home, work, urgent) columns and the given tasks, and a canvas
// showing a Table view of it.
func arrangeWork(t *testing.T, svc todo.Service, rows ...workRow) todo.View {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	due := mustAddColumn(t, svc, c.ID, "Due", todo.TypeDate)
	at := mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "At", Type: todo.TypeDate, HasTime: true})
	prio := mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Priority", Type: todo.TypeSelect, Options: options("Low", "Med", "High")})
	tags := mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Tags", Type: todo.TypeMultiSelect, Options: options("home", "work", "urgent")})
	optionID := func(c todo.Column, label string) todo.OptionID {
		for _, o := range c.Options {
			if o.Label == label {
				return o.ID
			}
		}
		t.Fatalf("no option %q in %s", label, c.Name)
		return 0
	}
	for _, r := range rows {
		task := todo.Task{CollectionID: c.ID, Title: r.title, Values: map[todo.ColumnID]todo.Value{}}
		for col, s := range map[todo.ColumnID]string{due.ID: r.due, at.ID: r.at} {
			if s != "" {
				d, err := todo.ParseDate(s)
				if err != nil {
					t.Fatal(err)
				}
				task.Values[col] = d
			}
		}
		if r.priority != "" {
			task.Values[prio.ID] = todo.Select(optionID(prio, r.priority))
		}
		if r.tags != "" {
			var ids todo.MultiSelect
			for l := range strings.SplitSeq(r.tags, ",") {
				ids = append(ids, optionID(tags, l))
			}
			task.Values[tags.ID] = ids
		}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
	return v
}

var work = []workRow{
	{title: "Report", due: "2026-12-15", at: "2026-12-15T14:30", priority: "High", tags: "work,urgent"},
	{title: "Dishes", at: "2026-03-05", priority: "Low", tags: "home"},
	{title: "Taxes"},
}

func workApp(t *testing.T, f datefmt.Format, rows ...workRow) (*harness, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeWork(t, svc, rows...)
	// Wide enough for every column.
	return start(t, svc, 120, 24, tui.WithDateFormat(f)), v
}

// wantWork checks the view's tasks as workRows.
func (h *harness) wantWork(v todo.View, want ...workRow) {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	var got []workRow
	for _, task := range r.Tasks {
		row := workRow{title: task.Title}
		cells := []*string{&row.due, &row.at, &row.priority, &row.tags}
		for i, c := range r.Columns[1:] { // after Done
			if !todo.IsCustom(c.ID) {
				continue
			}
			val, ok := c.Value(task)
			if !ok {
				continue
			}
			switch val := val.(type) {
			case todo.Date:
				*cells[i] = val.String()
			case todo.Select:
				o, _ := c.Option(todo.OptionID(val))
				*cells[i] = o.Label
			case todo.MultiSelect:
				var ls []string
				for _, id := range val {
					o, _ := c.Option(id)
					ls = append(ls, o.Label)
				}
				*cells[i] = strings.Join(ls, ",")
			}
		}
		got = append(got, row)
	}
	if !reflect.DeepEqual(got, want) {
		h.t.Errorf("rows =\n%+v\nwant\n%+v", got, want)
	}
}

// wantOptions checks the options of the view's column named name.
func (h *harness) wantOptions(v todo.View, name string, want ...string) {
	h.t.Helper()
	r, err := h.svc.QueryView(h.t.Context(), v.ID, todo.QueryOptions{})
	if err != nil {
		h.t.Fatal(err)
	}
	for _, c := range r.Columns {
		if c.Name != name {
			continue
		}
		got := []string{}
		for _, o := range c.Options {
			got = append(got, o.Label)
		}
		if want == nil {
			want = []string{}
		}
		if !reflect.DeepEqual(got, want) {
			h.t.Errorf("options of %s = %q, want %q", name, got, want)
		}
		return
	}
	h.t.Errorf("no column %q", name)
}

func TestTableShowsDatesAndOptions(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := workApp(t, datefmt.Format{}, work...)
		h.wantScreen("Due", "At", "Priority", "Tags",
			"Report"+strings.Repeat(" ", 15)+"│ [ ]  │ 2026-12-15 │ 2026-12-15 14:30 │ High     │ work, urgent",
			"Dishes"+strings.Repeat(" ", 15)+"│ [ ]  │            │ 2026-03-05       │ Low      │ home")
	})
}

func TestTableDateEntry(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{Order: datefmt.US, Clock: datefmt.H12}, work...)
		rows := []workRow{work[0], work[1], work[2]}

		// The field opens with the date as shown.
		h.press("down", "down", "right", "right", "enter")
		h.wantScreen("enter save")
		h.typeText("12/24/2026")
		h.press("enter")
		rows[2].due = "2026-12-24"
		h.wantWork(v, rows...)
		h.wantScreen("12/24/2026")

		// ISO works in any format.
		h.press("enter", "ctrl+w")
		h.typeText("2027-01-02")
		h.press("enter")
		rows[2].due = "2027-01-02"
		h.wantWork(v, rows...)

		// Invalid input shows an error and keeps the field open.
		h.press("enter", "ctrl+w")
		h.typeText("someday")
		h.press("enter")
		h.wantScreen(`"someday" isn't a date like 12/15/2026, tomorrow, fri or dec 20`)
		h.wantScreen("Taxes" + strings.Repeat(" ", 16) + "│ [ ]  │ someday") // still typing
		// So is the day that would be saved as none.
		h.press("ctrl+w")
		h.typeText("0001-01-01")
		h.press("enter")
		h.wantScreen("0001-01-01 can't be used as a date")
		// A time in a date-only column is refused too.
		h.press("ctrl+w", "ctrl+w")
		h.typeText("1/2/2027 9am")
		h.press("enter")
		h.wantScreen("Due has no time of day")
		h.press("esc")
		h.wantWork(v, rows...)

		// A timed column takes a time in either clock, or none, but not a time
		// alone, and its example has one.
		h.press("right", "enter")
		h.typeText("3pm")
		h.press("enter")
		h.wantScreen(`"3pm" isn't a date like 12/15/2026 2:30 PM`)
		h.press("ctrl+w")
		h.typeText("1/2/2027 9:15 pm")
		h.press("enter")
		rows[2].at = "2027-01-02T21:15"
		h.wantWork(v, rows...)
		h.wantScreen("01/02/2027 9:15 PM")
		h.press("enter", "ctrl+w", "ctrl+w", "ctrl+w")
		h.typeText("1/3/2027")
		h.press("enter")
		rows[2].at = "2027-01-03"
		h.wantWork(v, rows...)

		// Emptying it clears it.
		h.press("enter", "ctrl+w", "enter")
		rows[2].at = ""
		h.wantWork(v, rows...)
	})
}

func TestTableDateWords(t *testing.T) {
	test(t, func(t *testing.T) {
		us := datefmt.Format{Order: datefmt.US, Clock: datefmt.H12}
		h, v := workApp(t, us, work...)
		rows := []workRow{work[0], work[1], work[2]}
		// Expected days come from the bubble's clock in the local time
		// zone, as the table resolves them.
		now := time.Now()
		y, m, d := now.Date()
		day := func(n int) todo.Date { return todo.NewDate(y, m, d+n) }
		fri := (int(time.Friday) - int(now.Weekday()) + 7) % 7

		// A word shows the date it means beside the field, and saves it.
		h.press("down", "down", "right", "right", "enter")
		h.typeText("Tomorrow")
		h.wantScreen("Tomorrow  " + us.Show(day(1)))
		h.press("enter")
		rows[2].due = day(1).String()
		h.wantWork(v, rows...)
		h.wantScreen("Taxes" + strings.Repeat(" ", 16) + "│ [ ]  │ " + us.Show(day(1)))

		// A date typed as shown needs no preview; nor does one that
		// doesn't parse.
		h.press("enter")
		h.noScreen(us.Show(day(1)) + " " + us.Show(day(1)))
		h.press("ctrl+w")
		h.typeText("fri")
		h.wantScreen("fri  " + us.Show(day(fri)))
		h.typeText("x")
		h.noScreen(us.Show(day(fri)))
		h.press("backspace", "enter")
		rows[2].due = day(fri).String()
		h.wantWork(v, rows...)

		// A time in a date-only column is refused, with no preview.
		h.press("enter", "ctrl+w")
		h.typeText("fri 9am")
		h.noScreen(us.Show(day(fri)) + " ")
		h.press("enter")
		h.wantScreen("Due has no time of day")
		h.press("esc")
		h.wantWork(v, rows...)

		// A timed column takes one.
		h.press("right", "enter")
		h.typeText("next fri at 2:30 pm")
		at := todo.NewDateTime(y, m, d+fri+7, 14, 30)
		h.wantScreen("next fri at 2:30 pm  " + us.Show(at))
		h.press("enter")
		rows[2].at = at.String()
		h.wantWork(v, rows...)
		h.wantScreen(us.Show(at))

		// A new task's draft takes words too.
		h.press("a")
		h.typeText("Bills")
		h.press("tab")
		h.typeText("in 2 weeks")
		h.wantScreen("in 2 weeks  " + us.Show(day(14)))
		h.press("enter")
		h.wantWork(v, append(rows, workRow{title: "Bills", due: day(14).String()})...)
	})
}

func TestTableSelectPicker(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{}, work...)
		rows := []workRow{work[0], work[1], work[2]}

		// The picker opens on the chosen option.
		h.press("right", "right", "right", "right", "enter")
		h.wantScreen("(•) High", "( ) Low", "+ New option…", "enter select", "space toggle")
		// enter chooses the option under the cursor.
		h.press("up", "enter")
		h.noScreen("+ New option…")
		rows[0].priority = "Med"
		h.wantWork(v, rows...)

		// space on the chosen option clears the cell.
		h.press("enter", "space")
		rows[0].priority = ""
		h.wantWork(v, rows...)

		// esc closes without a change.
		h.press("enter", "down", "enter")
		h.noScreen("+ New option…")
		h.press("e", "esc")
		rows[0].priority = "Med"
		h.wantWork(v, rows...)

		// A new option is added from the picker and chosen.
		h.press("enter", "end", "enter")
		h.wantScreen("New option")
		h.typeText("Someday")
		h.press("enter")
		rows[0].priority = "Someday"
		h.wantWork(v, rows...)
		h.wantOptions(v, "Priority", "Low", "Med", "High", "Someday")

		// Typing a label the column has (ignoring case) chooses it.
		h.press("enter", "end", "space")
		h.typeText("low")
		h.press("enter")
		rows[0].priority = "Low"
		h.wantWork(v, rows...)
		h.wantOptions(v, "Priority", "Low", "Med", "High", "Someday")
	})
}

func TestTableMultiSelectPicker(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{}, work...)
		rows := []workRow{work[0], work[1], work[2]}

		h.press("down", "right", "right", "right", "right", "right", "enter")
		h.wantScreen("[x] home", "[ ] work", "[ ] urgent", "space toggle", "enter save")
		// space toggles and stays open; enter saves.
		h.press("down", "down", "space", "up", "up", "space")
		h.wantScreen("[ ] home", "[x] urgent")
		h.press("enter")
		rows[1].tags = "urgent"
		h.wantWork(v, rows...)

		// esc drops the changes.
		h.press("enter", "space", "esc")
		h.wantWork(v, rows...)

		// A new option joins the choice and the picker stays open.
		h.press("enter", "end", "enter")
		h.typeText("errand")
		h.press("enter")
		h.wantScreen("[x] errand")
		h.press("enter")
		rows[1].tags = "urgent,errand"
		h.wantWork(v, rows...)

		// Unticking everything clears the cell.
		h.press("enter", "space", "down", "space", "enter")
		rows[1].tags = ""
		h.wantWork(v, rows...)
	})
}

func TestTableEditOptions(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{}, work...)
		rows := []workRow{work[0], work[1], work[2]}

		h.press("right", "right", "right", "right", "m")
		h.wantScreen("Edit options…")
		h.press("down", "down", "enter")
		h.wantScreen(`Options of "Priority"`, "a add", "d delete")

		// Rename Med.
		h.press("down", "enter", "ctrl+w")
		h.typeText("Medium")
		h.press("enter")
		h.wantOptions(v, "Priority", "Low", "Medium", "High")
		h.wantScreen(`Options of "Priority"`)

		// Move High to the top.
		h.press("down", "shift+up", "shift+up")
		h.wantOptions(v, "Priority", "High", "Low", "Medium")

		// Add one.
		h.press("a")
		h.typeText("Urgent")
		h.press("enter")
		h.wantOptions(v, "Priority", "High", "Low", "Medium", "Urgent")

		// A label already taken is refused, and the field stays open.
		h.press("a")
		h.typeText("high")
		h.press("enter")
		h.wantScreen("listed twice")
		h.press("esc")
		h.wantScreen(`Options of "Priority"`)

		// Deleting High asks first, then removes it from Report.
		h.press("home", "d")
		h.wantConfirm(`Delete option "High"? This removes it from 1 task.`)
		h.press("n")
		h.wantOptions(v, "Priority", "High", "Low", "Medium", "Urgent")
		h.press("d", "y")
		h.wantOptions(v, "Priority", "Low", "Medium", "Urgent")
		rows[0].priority = ""
		h.wantWork(v, rows...)
		h.wantScreen(`Options of "Priority"`)
		h.press("esc")
		h.noScreen(`Options of "Priority"`)
	})
}

// An option goes from every task of the collection, so its delete
// counts them all, not only the view's, in a Multi-select as in a Select.
func TestTableDeleteOptionCounts(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWork(t, svc, append(slices.Clone(work), workRow{title: "Call", tags: "work"})...)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "Dishes"}}}
		mustSaveView(t, svc, v)
		h := start(t, svc, 120, 24)
		h.noScreen("Report", "Call")
		h.press("right", "right", "right", "right", "right", "m", "down", "down", "enter")
		h.wantScreen(`Options of "Tags"`)
		// home, work, urgent.
		h.press("down", "d")
		h.wantConfirm(`Delete option "work"? This removes it from 2 tasks.`)
		h.press("n", "down", "d")
		h.wantConfirm(`Delete option "urgent"? This removes it from 1 task.`)
		h.press("n", "esc", "left", "m", "down", "down", "enter")
		h.wantScreen(`Options of "Priority"`)
		// Low, Med, High: no task has Med.
		h.press("down", "d")
		h.wantConfirm(`Delete option "Med"? No task has it.`)
	})
}

func TestTableToggleTime(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{}, work...)
		rows := []workRow{work[0], work[1], work[2]}

		// Turning time on for Due needs no confirm.
		h.press("right", "right", "m", "down", "down")
		h.wantScreen("Time of day: off")
		h.press("enter")
		h.press("m")
		h.wantScreen("Time of day: on")
		h.press("esc")

		// Turning it off for At cuts Report's time, after asking.
		h.press("right", "m", "down", "down", "enter")
		h.wantConfirm(`Turn off the time of day in "At"? 1 task's date in it loses its time.`)
		h.press("y")
		rows[0].at = "2026-12-15"
		h.wantWork(v, rows...)
		h.press("enter", "ctrl+w")
		h.typeText("2026-12-15 10:00")
		h.press("enter")
		h.wantScreen("At has no time of day")
	})
}

// Turning off the time of day counts the collection's tasks whose date
// has a time, not only the view's, and asks nothing when none has one.
func TestTableToggleTimeCounts(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeWork(t, svc, append(slices.Clone(work), workRow{title: "Call", at: "2026-12-16T09:00"})...)
		v.Filter = todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "Dishes"}}}
		mustSaveView(t, svc, v)
		h := start(t, svc, 120, 24)
		h.noScreen("Report", "Call")
		h.press("right", "right", "right", "m", "down", "down", "enter")
		h.wantConfirm(`Turn off the time of day in "At"? 2 tasks' dates in it lose their time.`)
	})
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{}, work[1:]...)
		h.press("right", "right", "right", "m", "down", "down", "enter")
		h.noScreen("Confirm")
		h.press("m")
		h.wantScreen("Time of day: off")
		h.wantWork(v, work[1:]...)
	})
}

func TestTableAddDateAndOptionColumns(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := workApp(t, datefmt.Format{})
		for _, typ := range []string{"Date", "Select", "Multi-select"} {
			h.press("m", "enter")
			h.typeText("New " + typ)
			h.press("enter")
			h.wantScreen(typ)
			for range map[string]int{"Date": 3, "Select": 4, "Multi-select": 5}[typ] {
				h.press("down")
			}
			h.press("enter")
		}
		r, err := h.svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range r.Columns[5:] { // after Done, Due, At, Priority and Tags
			if !todo.IsCustom(c.ID) {
				continue
			}
			got = append(got, c.Name+":"+string(c.Type))
		}
		if want := []string{"New Date:date", "New Select:select", "New Multi-select:multi_select"}; !reflect.DeepEqual(got, want) {
			t.Errorf("added columns = %q, want %q", got, want)
		}
	})
}

func TestGoldenTableDateFormats(t *testing.T) {
	for _, f := range []datefmt.Format{
		{Order: datefmt.ISO, Clock: datefmt.H24},
		{Order: datefmt.US, Clock: datefmt.H12},
		{Order: datefmt.EU, Clock: datefmt.H24},
	} {
		t.Run(string(f.Order), func(t *testing.T) {
			goldenWith(t, "table-dates-"+string(f.Order)+"-"+string(f.Clock), []tui.Option{tui.WithDateFormat(f)},
				func(t *testing.T, svc todo.Service) { arrangeWork(t, svc, work...) }, nil)
		})
	}
}

func TestGoldenTablePicker(t *testing.T) {
	golden(t, "table-picker", func(t *testing.T, svc todo.Service) {
		arrangeWork(t, svc, work...)
	}, func(h *harness) {
		h.press("right", "right", "right", "right", "right", "enter")
	})
}

func options(labels ...string) []todo.Option {
	opts := make([]todo.Option, len(labels))
	for i, l := range labels {
		opts[i] = todo.Option{Label: l}
	}
	return opts
}

func mustAddColumnWith(t *testing.T, svc todo.Service, c todo.Column) todo.Column {
	t.Helper()
	got, err := svc.AddColumn(t.Context(), c)
	if err != nil {
		t.Fatalf("AddColumn(%+v): %v", c, err)
	}
	return got
}
