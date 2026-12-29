package cli_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
)

// must returns v, failing the test on err.
func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// showing is a database with a Work collection of every column type, two
// tasks in it, and views of each kind.
type showing struct {
	*harness
	svc  todo.Service
	work todo.Collection
	cols map[string]todo.Column
}

func newShowing(t *testing.T) *showing {
	h := newHarness(t)
	s := &showing{harness: h, svc: h.service(h.defaultDB()), cols: map[string]todo.Column{}}
	s.fill()
	return s
}

func (s *showing) fill() {
	t, ctx := s.t, s.t.Context()
	s.work = must[todo.Collection](t)(s.svc.CreateCollection(ctx, "Work"))
	createCollections(t, s.svc, "Home")
	for _, c := range []todo.Column{
		{Name: "Status", Type: todo.TypeStatus},
		{Name: "Due", Type: todo.TypeDate},
		{Name: "Call", Type: todo.TypeDate, HasTime: true},
		{Name: "Hours", Type: todo.TypeNumber},
		{Name: "Tags", Type: todo.TypeMultiSelect, Options: []todo.Option{{Label: "money"}, {Label: "urgent"}}},
		{Name: "Area", Type: todo.TypeSelect, Options: []todo.Option{{Label: "Office"}}},
		{Name: "Memo", Type: todo.TypeText},
	} {
		c.CollectionID = s.work.ID
		must[todo.Column](t)(s.svc.AddColumn(ctx, c))
	}
	for _, c := range must[[]todo.Column](t)(s.svc.ListColumns(ctx, s.work.ID)) {
		s.cols[c.Name] = c
	}
	s.task("Invoice", "Net 30\nto Ann", map[string]todo.Value{
		"Due": todo.NewDate(2026, time.December, 22), "Call": todo.NewDateTime(2026, time.December, 21, 14, 30),
		"Hours": todo.Number(2.5), "Tags": todo.MultiSelect{1, 2}, "Area": todo.Select(1), "Memo": todo.Text("first\nsecond"),
		"Status": nil,
	})
	s.task("Report", "", map[string]todo.Value{
		"Done": todo.Checkbox(true), "Hours": todo.Number(10), "Status": s.status("Doing"),
	})
	done := todo.Check{Column: s.cols["Done"].ID}
	s.view(todo.View{Name: "Today", Type: todo.ViewChecklist, Check: done})
	plain := s.view(todo.View{Name: "Plain list", Type: todo.ViewChecklist})
	plain.Check = todo.Check{} // a new view starts with one
	s.view(plain)
	s.view(todo.View{Name: "Board", Type: todo.ViewTable, Check: done, Columns: s.entries("Hours", "Due", "-Done", "-Status", "-Call", "-Tags", "-Area", "-Memo")})
	s.view(todo.View{Name: "Total", Type: todo.ViewNumber,
		Number: todo.NumberSettings{Aggregate: todo.AggSum, Column: s.cols["Hours"].ID, Title: "Hours", Prefix: "~", Suffix: " h"}})
}

func (s *showing) status(label string) todo.Value {
	for _, o := range s.cols["Status"].Statuses() {
		if o.Label == label {
			return todo.Status(o.ID)
		}
	}
	s.t.Fatalf("no status %q", label)
	return nil
}

// entries places columns, a "-" hiding one.
func (s *showing) entries(names ...string) []todo.ColumnEntry {
	var out []todo.ColumnEntry
	for _, n := range names {
		name, hidden := strings.CutPrefix(n, "-")
		out = append(out, todo.ColumnEntry{Column: s.cols[name].ID, Hidden: hidden})
	}
	return out
}

func (s *showing) task(title, body string, values map[string]todo.Value) todo.Task {
	s.t.Helper()
	byID := map[todo.ColumnID]todo.Value{}
	for name, v := range values {
		byID[s.cols[name].ID] = v
	}
	return must[todo.Task](s.t)(s.svc.CreateTask(s.t.Context(),
		todo.Task{CollectionID: s.work.ID, Title: title, Body: body, Values: byID}, todo.QueryOptions{}))
}

func (s *showing) view(v todo.View) todo.View {
	s.t.Helper()
	v.Collection = s.work.ID
	return must[todo.View](s.t)(s.svc.SaveView(s.t.Context(), v))
}

// wantOut runs the command and checks its whole output.
func (s *showing) wantOut(want string, args ...string) {
	s.t.Helper()
	r := s.run(args...)
	wantSuccess(s.t, r)
	if r.stdout != want {
		s.t.Errorf("%q printed:\n%s\nwant:\n%s", args, r.stdout, want)
	}
}

func lines(ls ...string) string { return strings.Join(ls, "\n") + "\n" }

func TestShowPiped(t *testing.T) {
	s := newShowing(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"checklist", []string{"show", "Today"}, lines("[ ] Invoice", "[x] Report")},
		{"ignoring case and spaces around", []string{"show", " tODAY "}, lines("[ ] Invoice", "[x] Report")},
		{"checklist with no Done when", []string{"show", "Plain list"}, lines("Invoice", "Report")},
		{"table", []string{"show", "Board"}, lines(
			"Title    Hours  Due",
			"Invoice    2.5  2026-12-22",
			"Report      10")},
		{"number", []string{"show", "Total"}, lines("~12.5 h")},
		{"list", []string{"show"}, lines(
			"Work",
			"  Today       checklist",
			"  Plain list  checklist",
			"  Board       table",
			"  Total       number",
			"Home")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.t = t
			s.wantOut(tt.want, tt.args...)
		})
	}
}

// stamps matches Created and Updated, which the real clock gives.
var stamps = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d  \d{4}-\d\d-\d\d \d\d:\d\d`)

func TestShowCollection(t *testing.T) {
	s := newShowing(t)
	r := s.run("show", "-c", "work")
	wantSuccess(t, r)
	want := lines(
		"Title    Done  Status  Due         Call              Hours  Tags           Area    Memo     Created           Updated",
		"Invoice  [ ]           2026-12-22  2026-12-21 14:30    2.5  money, urgent  Office  first …  STAMPS",
		"Report   [x]   Doing                                    10                                  STAMPS")
	if got := stamps.ReplaceAllString(r.stdout, "STAMPS"); got != want {
		t.Errorf("printed:\n%s\nwant:\n%s", got, want)
	}
}

func TestShowFollowsTheDateSettings(t *testing.T) {
	s := newShowing(t)
	s.writeConfig(s.configFile(), `{"date_format": "us", "time_format": "12h"}`)
	s.view(todo.View{Name: "Dates", Type: todo.ViewTable, Columns: s.entries("Due", "Call", "-Hours", "-Done", "-Status", "-Tags", "-Area", "-Memo")})
	s.wantOut(lines(
		"Title    Due         Call",
		"Invoice  12/22/2026  12/21/2026 2:30 PM",
		"Report"), "show", "Dates")
}

func TestShowNumberWithNoValue(t *testing.T) {
	s := newShowing(t)
	hours := s.cols["Hours"].ID
	s.view(todo.View{Name: "Average", Type: todo.ViewNumber,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: hours, Op: todo.OpEmpty}}},
		Number: todo.NumberSettings{Aggregate: todo.AggAvg, Column: hours, Suffix: " h"}})
	s.wantOut("– h\n", "show", "Average")
	s.wantOut(`{
  "view": "Average",
  "type": "number",
  "collection": "Work",
  "number": null,
  "tasks": []
}
`, "show", "Average", "--json")
}

// TestShowIgnoresLayout shows that a view's saved widths and wraps don't
// matter, and that every value is on one line.
func TestShowIgnoresLayout(t *testing.T) {
	s := newShowing(t)
	v := todo.View{Name: "Wrapped", Type: todo.ViewTable, Columns: s.entries("Memo", "-Hours", "-Due", "-Call", "-Done", "-Status", "-Tags", "-Area")}
	s.view(v.WithWidth(s.cols["Memo"].ID, 4).WithWrap(s.cols["Memo"].ID, todo.WrapFull).WithWrap(todo.TitleColumnID, todo.WrapFull))
	s.wantOut(lines("Title    Memo", "Invoice  first …", "Report"), "show", "Wrapped")
}

func TestShowEmpty(t *testing.T) {
	s := newShowing(t)
	s.view(todo.View{Name: "None", Type: todo.ViewTable,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: todo.TitleColumnID, Op: todo.OpContains, Text: "zebra"}}}})
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"show", "None"}, "No tasks (2 hidden by the filter)\n"},
		{[]string{"show", "-c", "Home"}, "No tasks\n"},
	}
	for _, tt := range tests {
		if r := s.run(tt.args...); r != (result{0, "", tt.want}) {
			t.Errorf("%q gave %+v, want success with only %q on stderr", tt.args, r, tt.want)
		}
		r := s.run(append(tt.args, "--json")...)
		wantSuccess(t, r)
		if !strings.Contains(r.stdout, `"tasks": []`) {
			t.Errorf("%q --json = %s, want an empty list of tasks", tt.args, r.stdout)
		}
	}
}

func TestShowWithNothingYet(t *testing.T) {
	h := newHarness(t)
	if r := h.run("show"); r != (result{0, "", "No collections yet: run 'todomux' or 'todomux add' to create one\n"}) {
		t.Errorf("show = %+v", r)
	}
	if r := h.run("show", "--json"); r != (result{0, "{\n  \"collections\": []\n}\n", ""}) {
		t.Errorf("show --json = %+v", r)
	}
	wantFailure(t, h.run("show", "Today"), `no view named "Today": there are no views yet`)
	wantFailure(t, h.run("show", "-c", "Work"), "no collections yet: run 'todomux' or 'todomux add' to create one")
	h.wantNoDatabase()

	// It says the same of a database with nothing in it.
	h.service(h.defaultDB())
	if r := h.run("show"); r != (result{0, "", "No collections yet: run 'todomux' or 'todomux add' to create one\n"}) {
		t.Errorf("show with an empty database = %+v", r)
	}
	if got := taskCounts(t, h.service(h.defaultDB())); len(got) != 0 {
		t.Errorf("show made collections: %v", got)
	}
}

func TestShowErrors(t *testing.T) {
	s := newShowing(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown view", []string{"show", "Toda"}, `no view named "Toda"; views: Today, Plain list, Board, Total`},
		{"unknown collection", []string{"show", "-c", "Wor"}, `no collection named "Wor"; collections: Work, Home`},
		{"empty collection", []string{"show", "-c", ""}, `no collection named ""; collections: Work, Home`},
		{"both", []string{"show", "Today", "-c", "Work"}, "not both"},
		{"two views", []string{"show", "Today", "Board"}, "accepts at most 1 arg(s), received 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, args := range [][]string{tt.args, append(tt.args, "--json")} {
				r := s.run(args...)
				wantFailure(t, r, tt.want)
				if r.stdout != "" {
					t.Errorf("stdout = %q, want nothing", r.stdout)
				}
			}
		})
	}
}

// TestShowLeavesOutTheTrash shows that nothing deleted is found or printed,
// but for saying where a view asked for is.
func TestShowLeavesOutTheTrash(t *testing.T) {
	s := newShowing(t)
	v := s.view(todo.View{Name: "Old", Type: todo.ViewChecklist})
	gone := s.task("Gone", "", nil)
	for _, err := range []error{
		s.svc.DeleteView(t.Context(), v.ID),
		s.svc.DeleteTask(t.Context(), gone.ID),
		s.svc.DeleteColumn(t.Context(), s.cols["Hours"].ID),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	wantFailure(t, s.run("show", "Old"), `view "Old" is in the Trash and can be restored from there`)
	s.wantOut(lines("Title    Due", "Invoice  2026-12-22", "Report"), "show", "Board")
	if r := s.run("show", "Board", "--json"); strings.Contains(r.stdout, "Hours") || strings.Contains(r.stdout, "Gone") {
		t.Errorf("JSON has what is in the Trash:\n%s", r.stdout)
	}

	if err := s.svc.DeleteCollection(t.Context(), s.work.ID); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Board", "Old"} { // Old was deleted before its collection was
		wantFailure(t, s.run("show", strings.ToLower(name)), fmt.Sprintf(`view %q is in collection %q, which is in the Trash and can be restored from there`, name, s.work.Name))
	}
	wantFailure(t, s.run("show", "Never"), `no view named "Never"`)
}

func TestShowInATerminal(t *testing.T) {
	s := newShowing(t)
	s.task("日本語のとても長いタイトルです", "", map[string]todo.Value{"Memo": todo.Text(strings.Repeat("long ", 20))})
	s.view(todo.View{Name: "Wide", Type: todo.ViewTable, Columns: s.entries("Memo", "Due", "Hours", "-Done", "-Status", "-Call", "-Tags", "-Area")})
	tests := []struct {
		width int
		args  []string
		want  string
	}{
		{200, []string{"show", "Wide"}, lines(
			"Title                           Memo"+strings.Repeat(" ", 97)+"Due         Hours",
			"Invoice                         first …"+strings.Repeat(" ", 94)+"2026-12-22    2.5",
			"Report"+strings.Repeat(" ", 142)+"10",
			"日本語のとても長いタイトルです  "+strings.TrimSpace(strings.Repeat("long ", 20)))},
		{60, []string{"show", "Wide"}, lines(
			"Title                 Memo                 Due         Hours",
			"Invoice               first …              2026-12-22    2.5",
			"Report                                                    10",
			"日本語のとても長い…   long long long lon…")},
		{45, []string{"show", "Wide"}, lines(
			"Title                 Memo         Due",
			"Invoice               first …      2026-12-22",
			"Report",
			"日本語のとても長い…   long long …",
			"+1 column not shown")},
		{30, []string{"show", "Wide"}, lines(
			"Title", "Invoice", "Report", "日本語のとても長いタイトルです", "+3 columns not shown")},
		{12, []string{"show", "Wide"}, lines(
			"Title", "Invoice", "Report", "日本語のと…", "+3 columns …")},
		{20, []string{"show", "Today"}, lines("[ ] Invoice", "[x] Report", "[ ] 日本語のとても…")},
		{4, []string{"show", "Total"}, "~12…\n"},
		{20, []string{"show"}, lines("Work", "  Today    checklist", "  Plain …  checklist", "  Board    table", "  Total    number", "  Wide     table", "Home")},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.args[len(tt.args)-1], tt.width), func(t *testing.T) {
			s.terminal = &cli.Terminal{Width: tt.width, Colors: colorprofile.NoTTY}
			r := s.run(tt.args...)
			wantSuccess(t, r)
			if r.stdout != tt.want {
				t.Errorf("printed:\n%s\nwant:\n%s", r.stdout, tt.want)
			}
			for l := range strings.SplitSeq(r.stdout, "\n") {
				if ansi.StringWidth(l) > tt.width {
					t.Errorf("%q is wider than %d", l, tt.width)
				}
			}
		})
	}
}

// TestShowTerminalWithoutASize shows that nothing is cut for a terminal
// that doesn't say how wide it is.
func TestShowTerminalWithoutASize(t *testing.T) {
	s := newShowing(t)
	s.terminal = &cli.Terminal{Colors: colorprofile.NoTTY}
	s.wantOut(lines("Title    Hours  Due", "Invoice    2.5  2026-12-22", "Report      10"), "show", "Board")
}

func TestShowColors(t *testing.T) {
	s := newShowing(t)
	plain := lines("[ ] Invoice", "[x] Report")
	colored := lines("\x1b[38;2;205;214;244m[ ] Invoice\x1b[m", "\x1b[38;2;166;218;149m[x]\x1b[m \x1b[9m\x1b[38;2;88;91;112mReport\x1b[m")
	tests := []struct {
		name     string
		terminal *cli.Terminal
		noColor  string
		want     string
	}{
		{"terminal", &cli.Terminal{Width: 80, Colors: colorprofile.TrueColor}, "", colored},
		{"NO_COLOR", &cli.Terminal{Width: 80, Colors: colorprofile.TrueColor}, "yes", plain},
		{"a terminal without color", &cli.Terminal{Width: 80, Colors: colorprofile.NoTTY}, "", plain},
		{"pipe", nil, "", plain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.t, s.terminal, s.env["NO_COLOR"] = t, tt.terminal, tt.noColor
			s.wantOut(tt.want, "show", "Today")
		})
	}
	s.t, s.terminal, s.env["NO_COLOR"] = t, tests[0].terminal, ""
	r := s.run("show", "Board")
	if head, _, _ := strings.Cut(r.stdout, "\n"); !strings.HasPrefix(head, "\x1b[38;2;127;132;156mTitle") {
		t.Errorf("header = %q, want it faint", head)
	}
	if r := s.run("show", "Board", "--json"); strings.Contains(r.stdout, "\x1b") {
		t.Errorf("JSON in a terminal has colors: %q", r.stdout)
	}
}

// TestShowOptionColors shows labels in their colors, cut short or not, and
// those of a done task plain.
func TestShowOptionColors(t *testing.T) {
	s := newShowing(t)
	coll := must[todo.Collection](t)(s.svc.CreateCollection(t.Context(), "Colors"))
	col := func(c todo.Column) todo.Column {
		c.CollectionID = coll.ID
		return must[todo.Column](t)(s.svc.AddColumn(t.Context(), c))
	}
	status := col(todo.Column{Name: "Status", Type: todo.TypeStatus})
	tags := col(todo.Column{Name: "Tags", Type: todo.TypeMultiSelect, Options: []todo.Option{
		{Label: "Bug", Color: todo.ColorRed}, {Label: "Lo\x1b[31mw", Color: todo.ColorNone}, {Label: "Writing docs", Color: todo.ColorPink}}})
	for i, title := range []string{"One", "Two"} {
		must[todo.Task](t)(s.svc.CreateTask(t.Context(), todo.Task{CollectionID: coll.ID, Title: title, Values: map[todo.ColumnID]todo.Value{
			status.ID: todo.Status(status.Statuses()[1+i].ID), tags.ID: todo.MultiSelect{1, 2, 3},
		}}, todo.QueryOptions{}))
	}
	var hide []todo.ColumnEntry
	for _, c := range must[[]todo.Column](t)(s.svc.ListColumns(t.Context(), coll.ID)) {
		if c.Name == "Done" {
			hide = append(hide, todo.ColumnEntry{Column: c.ID, Hidden: true})
		}
	}
	must[todo.View](t)(s.svc.SaveView(t.Context(), todo.View{Name: "Colorful", Type: todo.ViewTable, Collection: coll.ID, Columns: hide,
		Check: todo.Check{Column: status.ID, Status: status.Statuses()[2].ID}}))

	const text, red, pink, blue, muted, off = "\x1b[38;2;205;214;244m", "\x1b[38;2;237;135;150m", "\x1b[38;2;245;189;230m", "\x1b[38;2;138;173;244m", "\x1b[38;2;127;132;156m", "\x1b[m"
	for _, tt := range []struct {
		width int
		docs  string
		plain string
	}{
		{80, "Writing docs", "Writing docs"}, {31, "Writi…", "Writi…"},
	} {
		s.terminal = &cli.Terminal{Width: tt.width, Colors: colorprofile.TrueColor}
		r := s.run("show", "Colorful")
		wantSuccess(t, r)
		got := strings.Split(r.stdout, "\n")
		if want := text + "One" + off + "    " + blue + "Doing" + off + "   " + red + "Bug" + off + text + ", Low, " + off + pink + tt.docs + off; got[1] != want {
			t.Errorf("at width %d, the first task is\n%q, want\n%q", tt.width, got[1], want)
		}
		if want := muted + "Done" + off + "    " + muted + "Bug, Low, " + tt.plain + off; !strings.HasSuffix(got[2], want) {
			t.Errorf("at width %d, the done task is\n%q, want it to end in\n%q", tt.width, got[2], want)
		}
	}
	s.terminal = nil
	if got := s.run("show", "Colorful", "--json").stdout; strings.Contains(got, "color") || !strings.Contains(got, `"Bug"`) {
		t.Errorf("JSON = %s, want labels and no colors", got)
	}
}

// TestShowOverdueDates shows past dates in the warning color where their column
// asks for it and the task isn't done, by the collection's Done when for a view
// without one.
func TestShowOverdueDates(t *testing.T) {
	s := newShowing(t)
	coll := must[todo.Collection](t)(s.svc.CreateCollection(t.Context(), "Bills"))
	due := must[todo.Column](t)(s.svc.AddColumn(t.Context(), todo.Column{CollectionID: coll.ID, Name: "Due", Type: todo.TypeDate, Overdue: true}))
	sent := must[todo.Column](t)(s.svc.AddColumn(t.Context(), todo.Column{CollectionID: coll.ID, Name: "Sent", Type: todo.TypeDate}))
	past, future := todo.NewDate(2001, 2, 3), todo.NewDate(9001, 2, 3)
	for title, values := range map[string]map[todo.ColumnID]todo.Value{
		"Rent":  {due.ID: past, sent.ID: past},
		"Power": {due.ID: future},
		"Water": {due.ID: past, coll.Check.Column: todo.Checkbox(true)},
	} {
		must[todo.Task](t)(s.svc.CreateTask(t.Context(), todo.Task{CollectionID: coll.ID, Title: title, Values: values}, todo.QueryOptions{}))
	}
	v := todo.View{Name: "Bills", Type: todo.ViewTable, Collection: coll.ID, Check: coll.Check, Columns: []todo.ColumnEntry{{Column: coll.Check.Column, Hidden: true}}}
	v = must[todo.View](t)(s.svc.SaveView(t.Context(), v))

	const text, warning, muted, off = "\x1b[38;2;205;214;244m", "\x1b[38;2;237;135;150m", "\x1b[38;2;127;132;156m", "\x1b[m"
	want := func(water string) {
		t.Helper()
		for _, args := range [][]string{{"show", "Bills"}, {"show", "-c", "Bills"}} {
			s.terminal = &cli.Terminal{Width: 80, Colors: colorprofile.TrueColor}
			r := s.run(args...)
			wantSuccess(t, r)
			for _, l := range []string{
				warning + "2001-02-03" + off + "  " + text + "2001-02-03" + off, // Rent, due and sent
				text + "9001-02-03" + off,
			} {
				if !strings.Contains(r.stdout, l) {
					t.Errorf("%q prints\n%q, want %q in it", args, r.stdout, l)
				}
			}
			if args[1] == "Bills" && !strings.Contains(r.stdout, water+"2001-02-03"+off+"\n") {
				t.Errorf("%q prints\n%q, want the done task's date in %q", args, r.stdout, water)
			}
			if n := strings.Count(r.stdout, warning); n != 1 {
				t.Errorf("%q prints %d overdue dates, want 1:\n%q", args, n, r.stdout)
			}
			s.terminal = nil
			if r := s.run(args...); strings.Contains(r.stdout, "\x1b") || !strings.Contains(r.stdout, "2001-02-03") {
				t.Errorf("%q prints %q piped, want plain dates", args, r.stdout)
			}
		}
	}
	want(muted)
	v.Check = todo.Check{}
	must[todo.View](t)(s.svc.SaveView(t.Context(), v))
	want(text)
}

// TestShowPrintsNoControlSequences shows that what the user typed or
// pasted can't drive the terminal, wherever it is printed.
func TestShowPrintsNoControlSequences(t *testing.T) {
	s := newShowing(t)
	const evil = "\x1b[31mred\x1b]0;owned\a\u009b2J\x07\x7f\tend"
	ctx := t.Context()
	// The service takes these out of what it stores now, so they are written
	// as a database from before that has them: straight into it.
	raw := must[*sqlite.Store](t)(sqlite.Open(ctx, s.defaultDB()))
	defer raw.Close()
	col := must[todo.Column](t)(raw.CreateColumn(ctx, todo.Column{CollectionID: s.work.ID, Name: "Col" + evil, Type: todo.TypeText}))
	must[todo.Task](t)(raw.CreateTask(ctx, todo.Task{CollectionID: s.work.ID, Title: evil + "\r\nmore", Body: evil,
		Values: map[todo.ColumnID]todo.Value{s.cols["Memo"].ID: todo.Text(evil), col.ID: todo.Text(evil)}}, time.Now()))
	list := s.view(todo.View{Name: "List", Type: todo.ViewChecklist})
	list.Name += evil
	if err := raw.UpdateView(ctx, list); err != nil {
		t.Fatal(err)
	}
	must[todo.View](t)(raw.CreateView(ctx, todo.View{Collection: s.work.ID, Name: "Sum", Type: todo.ViewNumber, Number: todo.NumberSettings{Prefix: evil, Suffix: evil}}))
	must[todo.Collection](t)(raw.CreateCollection(ctx, "Coll"+evil))

	for _, terminal := range []*cli.Terminal{nil, {Width: 300, Colors: colorprofile.NoTTY}} {
		s.terminal = terminal
		for _, args := range [][]string{
			{"show"}, {"show", "List" + evil}, {"show", "Sum"}, {"show", "-c", "Work"}, {"show", "nope"}, {"show", "-c", "nope"},
			{"show", "--json"}, {"show", "List" + evil, "--json"},
			{"__complete", "show", ""}, {"__complete", "show", "-c", ""},
			{"add", "New", "-c", "Work", "--set", "nope" + evil + "=1"}, {"__complete", "add", "-c", "Work", "--set", ""},
		} {
			r := s.run(args...)
			for _, c := range r.stdout + r.stderr {
				if c < 0x20 && c != '\n' || c >= 0x7f && c <= 0x9f {
					t.Errorf("%q printed control character %U:\n%q", args, c, r.stdout+r.stderr)
					break
				}
			}
		}
	}
	s.terminal = nil
	if got := s.run("show", "List"+evil).stdout; !strings.HasSuffix(got, "\n[ ] red2J end …\n") {
		t.Errorf("printed %q, want the title's readable text", got)
	}
	var got struct {
		Tasks []struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(s.run("show", "Today", "--json").stdout), &got); err != nil {
		t.Fatal(err)
	}
	if last := got.Tasks[2]; last.Title != evil+"\r\nmore" || last.Body != evil {
		t.Errorf("JSON has %q, want the title and body in full", last)
	}
}

func TestShowJSON(t *testing.T) {
	s := newShowing(t)
	r := s.run("show", "board", "--json")
	wantSuccess(t, r)
	stamp := regexp.MustCompile(`"(created|updated)": "([^"]*)"`)
	for _, m := range stamp.FindAllStringSubmatch(r.stdout, -1) {
		at, err := time.Parse(time.RFC3339, m[2])
		if err != nil || time.Since(at) > time.Hour || strings.Contains(m[2], ".") {
			t.Errorf("%s is %q, want a time just now to the second", m[1], m[2])
		}
		if _, want := at.Zone(); want != offset(at) {
			t.Errorf("%s is %q, want it in this machine's zone", m[1], m[2])
		}
	}
	want := `{
  "view": "Board",
  "type": "table",
  "collection": "Work",
  "tasks": [
    {
      "id": 1,
      "title": "Invoice",
      "done": false,
      "columns": {
        "Hours": 2.5,
        "Due": "2026-12-22",
        "Done": false,
        "Status": null,
        "Call": "2026-12-21T14:30",
        "Tags": [
          "money",
          "urgent"
        ],
        "Area": "Office",
        "Memo": "first\nsecond"
      },
      "body": "Net 30\nto Ann",
      "created": "T",
      "updated": "T"
    },
    {
      "id": 2,
      "title": "Report",
      "done": true,
      "columns": {
        "Hours": 10,
        "Due": null,
        "Done": true,
        "Status": "Doing",
        "Call": null,
        "Tags": null,
        "Area": null,
        "Memo": null
      },
      "body": "",
      "created": "T",
      "updated": "T"
    }
  ]
}
`
	if got := stamp.ReplaceAllString(r.stdout, `"$1": "T"`); got != want {
		t.Errorf("printed:\n%s\nwant:\n%s", got, want)
	}
}

// offset is this machine's, in seconds, at the time at.
func offset(at time.Time) int {
	_, o := at.Local().Zone()
	return o
}

// TestShowJSONKeys shows which keys each kind of output has.
func TestShowJSONKeys(t *testing.T) {
	s := newShowing(t)
	if _, err := s.svc.RenameBuiltIn(t.Context(), s.work.ID, todo.TitleColumnID, "Name"); err != nil {
		t.Fatal(err)
	}
	// Switched from a checklist, so it still has a check.
	s.view(todo.View{Name: "Count", Type: todo.ViewNumber, Check: todo.Check{Column: s.cols["Done"].ID}})
	tests := []struct {
		args   []string
		want   map[string]any
		done   bool
		number any
	}{
		{[]string{"Today"}, map[string]any{"view": "Today", "type": "checklist", "collection": "Work"}, true, nil},
		{[]string{"Plain list"}, map[string]any{"view": "Plain list", "type": "checklist", "collection": "Work"}, false, nil},
		{[]string{"Total"}, map[string]any{"view": "Total", "type": "number", "collection": "Work", "number": 12.5}, false, nil},
		{[]string{"Count"}, map[string]any{"view": "Count", "type": "number", "collection": "Work", "number": 2.0}, false, nil},
		{[]string{"-c", "Work"}, map[string]any{"collection": "Work"}, false, nil},
	}
	for _, tt := range tests {
		r := s.run(append([]string{"show", "--json"}, tt.args...)...)
		wantSuccess(t, r)
		var got map[string]any
		if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
			t.Fatal(err)
		}
		tasks, _ := got["tasks"].([]any)
		delete(got, "tasks")
		if !reflect.DeepEqual(got, tt.want) || len(tasks) != 2 {
			t.Errorf("%q gave %v with %d tasks, want %v with 2", tt.args, got, len(tasks), tt.want)
		}
		for _, task := range tasks {
			m := task.(map[string]any)
			if _, ok := m["done"]; ok != tt.done {
				t.Errorf("%q: done is there = %v, want %v", tt.args, ok, tt.done)
			}
			if _, ok := m["title"]; !ok || len(m["columns"].(map[string]any)) != len(s.cols) {
				t.Errorf("%q: task %v, want title and all %d columns", tt.args, m, len(s.cols))
			}
		}
	}
}

func TestShowListJSON(t *testing.T) {
	s := newShowing(t)
	s.wantOut(`{
  "collections": [
    {
      "name": "Work",
      "views": [
        {
          "name": "Today",
          "type": "checklist"
        },
        {
          "name": "Plain list",
          "type": "checklist"
        },
        {
          "name": "Board",
          "type": "table"
        },
        {
          "name": "Total",
          "type": "number"
        }
      ]
    },
    {
      "name": "Home",
      "views": []
    }
  ]
}
`, "show", "--json")
}

// TestShowFromAServer shows that it uses the configured server, with the
// same output as the server's own, and makes no database here.
func TestShowFromAServer(t *testing.T) {
	far, db := served(t)
	h := newHarness(t)
	s := &showing{harness: h, svc: h.service(db), cols: map[string]todo.Column{}}
	// Its Work collection is in the way of fill's.
	if err := s.svc.DeleteCollection(t.Context(), must[[]todo.Collection](t)(s.svc.ListCollections(t.Context()))[0].ID); err != nil {
		t.Fatal(err)
	}
	s.fill()
	s.env["TODOMUX_SERVER"] = far.code()

	s.wantOut(lines("[ ] Invoice", "[x] Report"), "show", "Today")
	for _, args := range [][]string{{"show"}, {"show", "Board"}, {"show", "-c", "Work"}, {"show", "-c", "Work", "--json"}, {"show", "Total", "--json"}} {
		s.wantOut(s.run(append(args, "--db", db)...).stdout, args...)
	}
	s.wantCompletions([]string{"Today", "Total"}, "show", "to")
	s.wantNoDatabase()
}

// wantCompletions checks what the shell is offered, and that it is told
// not to offer files and, for canvases, collections and views, to keep their
// order.
func (s *showing) wantCompletions(want []string, args ...string) {
	s.t.Helper()
	directive := cobra.ShellCompDirectiveNoFileComp
	if n := len(args); n > 1 && slices.Contains([]string{"--canvas", "--collection", "-c", "show"}, args[n-2]) {
		directive |= cobra.ShellCompDirectiveKeepOrder
	}
	r := s.run(append([]string{"__complete"}, args...)...)
	got := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if n := len(got) - 1; r.code != 0 || got[n] != fmt.Sprintf(":%d", directive) || strings.Join(got[:n], "|") != strings.Join(want, "|") {
		s.t.Errorf("completing %q gave %+v, want %q", args, r, want)
	}
}

// The names of collections come in the order the user gave them.
func TestCollectionNamesInOrder(t *testing.T) {
	s := &showing{harness: newHarness(t)}
	svc := s.service(s.defaultDB())
	createCollections(t, svc, "Work", "Home", "Garden")
	cs := must[[]todo.Collection](t)(svc.ListCollections(t.Context()))
	if err := svc.MoveCollection(t.Context(), cs[2].ID, cs[0].ID); err != nil {
		t.Fatal(err)
	}
	want := []string{"Garden", "Work", "Home"}
	s.wantCompletions(want, "show", "-c", "")
	s.wantCompletions(want, "add", "Milk", "-c", "")
	wantFailure(t, s.run("show", "-c", "Nope"), `no collection named "Nope"; collections: Garden, Work, Home`)

	var at []int
	out := s.run("show").stdout
	for _, name := range want {
		at = append(at, strings.Index(out, name))
	}
	if at[0] < 0 || !slices.IsSorted(at) {
		t.Errorf("show lists\n%s\nwant them in the order %q", out, want)
	}
}

// The names of views come in the order the user gave them, and `todomux show`
// lists each collection's so.
func TestViewNamesInOrder(t *testing.T) {
	s := newShowing(t)
	views := must[[]todo.View](t)(s.svc.ListViews(t.Context()))
	if err := s.svc.MoveView(t.Context(), views[3].ID, views[0].ID); err != nil {
		t.Fatal(err)
	}
	want := []string{"Total", "Today", "Plain list", "Board"}
	s.wantCompletions(want, "show", "")
	s.wantCompletions([]string{"Total", "Today"}, "show", "to")
	wantFailure(t, s.run("show", "Nope"), `no view named "Nope"; views: Total, Today, Plain list, Board`)

	var at []int
	out := s.run("show").stdout
	for _, name := range want {
		at = append(at, strings.Index(out, name))
	}
	if at[0] < 0 || !slices.IsSorted(at) {
		t.Errorf("show lists\n%s\nwant the views in the order %q", out, want)
	}
}

func TestCompleteNames(t *testing.T) {
	s := newShowing(t)
	s.wantCompletions([]string{"Today", "Plain list", "Board", "Total"}, "show", "")
	s.wantCompletions([]string{"Today", "Total"}, "show", "to")
	s.wantCompletions([]string{"Work", "Home"}, "show", "-c", "")
	s.wantCompletions([]string{"Home"}, "show", "--collection", "ho")
	s.wantCompletions([]string{"Work", "Home"}, "add", "Milk", "-c", "")
	s.wantCompletions(nil, "show", "Today", "")
	s.wantCompletions(nil, "show", "-c", "Work", "")
	for _, name := range []string{"Main", "Planning"} {
		must[todo.Canvas](t)(s.svc.SaveCanvas(t.Context(), todo.Canvas{Name: name}))
	}
	s.wantCompletions([]string{"Main", "Planning"}, "--canvas", "")
	s.wantCompletions([]string{"Planning"}, "--canvas", "pl")

	other := filepath.Join(t.TempDir(), "other.db")
	createCollections(t, s.service(other), "Garden")
	s.wantCompletions([]string{"Garden"}, "--db", other, "show", "-c", "")
}

// TestCompleteOffersNothingOnFailure shows that a broken setup doesn't
// get in the way of typing, nor is a database made to look in.
func TestCompleteOffersNothingOnFailure(t *testing.T) {
	s := &showing{harness: newHarness(t)}
	s.wantCompletions(nil, "show", "")
	s.wantCompletions(nil, "add", "Milk", "-c", "")
	s.wantNoDatabase()

	s.writeConfig(s.configFile(), `{"nonsense": 1}`)
	s.wantCompletions(nil, "show", "")

	broken := filepath.Join(t.TempDir(), "broken.db")
	if err := os.WriteFile(broken, []byte("not a database, but a text file"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.writeConfig(s.configFile(), `{}`)
	s.wantCompletions(nil, "--db", broken, "show", "")
}
