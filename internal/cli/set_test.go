package cli_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/todo"
)

// newSetting is [newShowing] whose Work collection also has columns with a "="
// and a comma in their names and labels.
func newSetting(t *testing.T) *showing {
	s := newShowing(t)
	s.addOddColumns()
	return s
}

func (s *showing) addOddColumns() {
	s.t.Helper()
	for _, c := range []todo.Column{
		{Name: "Memo=long", Type: todo.TypeText},
		{Name: "People", Type: todo.TypeMultiSelect, Options: []todo.Option{{Label: "Ann"}, {Label: "Bo"}, {Label: "Ann, Bo"}}},
	} {
		c.CollectionID = s.work.ID
		s.cols[c.Name] = must[todo.Column](s.t)(s.svc.AddColumn(s.t.Context(), c))
	}
}

// tasks returns Work's.
func (s *showing) tasks() []todo.Task {
	s.t.Helper()
	return must[todo.ViewResult](s.t)(s.svc.QueryCollection(s.t.Context(), s.work.ID, todo.QueryOptions{})).Tasks
}

// added runs `todomux add` with a --set for each of sets, and returns the
// task it added to Work.
func (s *showing) added(sets ...string) todo.Task {
	s.t.Helper()
	before := len(s.tasks())
	wantSuccess(s.t, s.run(addArgs(sets...)...))
	after := s.tasks()
	if len(after) != before+1 {
		s.t.Fatalf("add with %q made %d tasks, want 1", sets, len(after)-before)
	}
	return after[before]
}

func addArgs(sets ...string) []string {
	args := []string{"add", "-c", "Work", "Send the invoice"}
	for _, set := range sets {
		args = append(args, "--set", set)
	}
	return args
}

// wantValues checks a task's values, by column name.
func (s *showing) wantValues(got todo.Task, want map[string]todo.Value) {
	s.t.Helper()
	byID := map[todo.ColumnID]todo.Value{}
	for name, v := range want {
		byID[s.cols[name].ID] = v
	}
	if !maps.EqualFunc(got.Values, byID, func(a, b todo.Value) bool { return reflect.DeepEqual(a, b) }) {
		s.t.Errorf("values = %v, want %v", got.Values, byID)
	}
}

func today() todo.Date { return todo.DateOf(time.Now(), false) }

func TestAddSetsEachType(t *testing.T) {
	s := newSetting(t)
	for _, tt := range []struct {
		sets []string
		want map[string]todo.Value
	}{
		{[]string{"Due=today", "Status=Doing", "Tags=money,urgent"}, map[string]todo.Value{"Due": today(), "Status": s.status("Doing"), "Tags": todo.MultiSelect{1, 2}}},
		{[]string{"due=2026-12-20", " CALL =2026-12-20 2pm", "status=doing"}, map[string]todo.Value{
			"Due": todo.NewDate(2026, 12, 20), "Call": todo.NewDateTime(2026, 12, 20, 14, 0), "Status": s.status("Doing")}},
		{[]string{"Hours=2.5", "Done=true", "Area=office"}, map[string]todo.Value{"Hours": todo.Number(2.5), "Done": todo.Checkbox(true), "Area": todo.Select(1)}},
		{[]string{"Done=false", "Hours="}, nil},
		{[]string{"Memo=a=b, c"}, map[string]todo.Value{"Memo": todo.Text("a=b, c")}},
		{[]string{"memo=LONG=x"}, map[string]todo.Value{"Memo=long": todo.Text("x")}},
		{[]string{"Tags=money", "Tags=urgent"}, map[string]todo.Value{"Tags": todo.MultiSelect{1, 2}}},
		{[]string{"Tags=urgent, money,urgent"}, map[string]todo.Value{"Tags": todo.MultiSelect{1, 2}}},
		{[]string{"People=Ann, Bo"}, map[string]todo.Value{"People": todo.MultiSelect{3}}},
		{[]string{"People=ann,bo"}, map[string]todo.Value{"People": todo.MultiSelect{1, 2}}},
		{[]string{"People=Ann, Bo", "People=Bo"}, map[string]todo.Value{"People": todo.MultiSelect{2, 3}}},
	} {
		t.Run(strings.Join(tt.sets, " "), func(t *testing.T) { s.wantValues(s.added(tt.sets...), tt.want) })
	}
	if got := s.added("Notes=Ask Ann\nfirst"); got.Body != "Ask Ann\nfirst" || got.Title != "Send the invoice" || len(got.Values) != 0 {
		t.Errorf("task = %+v, want only a title and a body", got)
	}
}

// setDefaults gives Work a default for the columns TestAddEmptiesDefaults
// empties.
func (s *showing) setDefaults() {
	s.t.Helper()
	ctx := s.t.Context()
	for name, d := range map[string]todo.Default{
		"Due": {Day: "today"}, "Done": {Value: todo.Checkbox(true)}, "Tags": {Value: todo.MultiSelect{1}},
		"Memo": {Value: todo.Text("template")}, "Status": {Value: s.status("Doing")},
	} {
		must[todo.Collection](s.t)(s.svc.SetDefault(ctx, s.cols[name].ID, d))
	}
	must[todo.Collection](s.t)(s.svc.SetBodyDefault(ctx, s.work.ID, "Context:"))
}

// wantDefaultsEmptied checks that an empty value leaves a column empty.
func (s *showing) wantDefaultsEmptied() {
	s.t.Helper()
	s.setDefaults()
	got := s.added("Due=", "Done=false", "Tags=", "Memo=")
	s.wantValues(got, map[string]todo.Value{"Status": s.status("Doing")})
	if got.Body != "Context:" {
		s.t.Errorf("body = %q, want the default, as it isn't set", got.Body)
	}
	if got := s.added("notes="); got.Body != "" || len(got.Values) != 5 {
		s.t.Errorf("task = %+v, want no body and every other default", got)
	}
}

func TestAddEmptiesDefaults(t *testing.T) { newShowing(t).wantDefaultsEmptied() }

func TestAddSetsOnAServer(t *testing.T) {
	far, db := served(t)
	h := newHarness(t)
	s := &showing{harness: h, svc: h.service(db), cols: map[string]todo.Column{}}
	// Its Work collection is in the way of fill's.
	if err := s.svc.DeleteCollection(t.Context(), must[[]todo.Collection](t)(s.svc.ListCollections(t.Context()))[0].ID); err != nil {
		t.Fatal(err)
	}
	s.fill()
	s.env["TODOMUX_SERVER"] = far.code()

	s.wantValues(s.added("Due=today", "Status=Doing", "Tags=money,urgent"),
		map[string]todo.Value{"Due": today(), "Status": s.status("Doing"), "Tags": todo.MultiSelect{1, 2}})
	s.wantOffers([]string{"Status=To do"}, cobra.ShellCompDirectiveDefault, "-c", "Work", "--set", "Status=t")
	s.wantDefaultsEmptied()
	s.wantNoDatabase()
}

// TestAddReadsDatesWithTheWeekStart shows that words are read with the
// configured week start.
func TestAddReadsDatesWithTheWeekStart(t *testing.T) {
	s := newShowing(t)
	for name, day := range map[string]time.Weekday{"sunday": time.Sunday, "monday": time.Monday} {
		s.writeConfig(filepath.Join(s.home, ".config", "todomux", "config.json"), `{"week_start": "`+name+`"}`)
		want, _ := todo.ParseDay("next week", time.Now(), day)
		s.wantValues(s.added("Due=next week"), map[string]todo.Value{"Due": want})
	}
}

func TestAddSetMistakes(t *testing.T) {
	s := newSetting(t)
	before := len(s.tasks())
	const labels = `there is "Ann", "Bo", "Ann, Bo"`
	for _, tt := range []struct {
		sets []string
		want string
	}{
		{[]string{"Dew=friday"}, `there is no column in Work called "Dew"; there is "Done", "Status", "Due", "Call", "Hours", "Tags", "Area", "Memo", "Memo=long", "People", "Notes"`},
		{[]string{"Due"}, `--set takes a column's name, "=" and a value, not "Due"`},
		{[]string{"Status=Dong"}, `there is no status in Status called "Dong"; there is "To do", "Doing", "Done", "Cancelled"`},
		{[]string{"Area=Home"}, `there is no option in Area called "Home"; there is "Office"`},
		{[]string{"People=Ann,Cy,Di"}, `there is no option in People called "Cy"; ` + labels + `; there is no option in People called "Di"; ` + labels},
		{[]string{"Due=soon"}, `column "Due": "soon" isn't a date like 2026-12-15, tomorrow, fri or dec 20`},
		{[]string{"Due=2026-12-20 2pm"}, `column "Due" holds dates with no time of day: give 2026-12-20`},
		{[]string{"Hours=many"}, `column "Hours" takes a number such as 2.5, not "many"`},
		{[]string{"Hours=NaN"}, `column "Hours" takes a number such as 2.5, not "NaN"`},
		{[]string{"Done=yes"}, `column "Done" takes true or false, not "yes"`},
		{[]string{"Title=Other"}, `column "Title" can't be set with --set: it is the title that the command is given`},
		{[]string{"Created=today"}, `column "Created" can't be set: todomux keeps it`},
		{[]string{"Updated="}, `column "Updated" can't be set: todomux keeps it`},
		{[]string{"Due=today", "due=tomorrow", "Due="}, `column "Due" is given twice`},
		{[]string{"Notes=a", "Notes=b"}, `column "Notes" is given twice`},
		{[]string{"Hours=1", "Hours=many", "Done=yes", "Dew=1"}, `column "Hours" is given twice; column "Done" takes true or false, not "yes"; there is no column in Work called "Dew"`},
	} {
		t.Run(strings.Join(tt.sets, " "), func(t *testing.T) {
			r := s.run(addArgs(tt.sets...)...)
			wantFailure(t, r, tt.want)
			if strings.Contains(r.stderr, "null") {
				t.Errorf("stderr = %q, want nothing about null", r.stderr)
			}
		})
	}
	wantFailure(t, s.run("add", "-c", "Work", " ", "--set", "Done=yes"), `task title is empty; column "Done" takes`)
	if n := len(s.tasks()); n != before {
		t.Errorf("%d tasks were added, want none", n-before)
	}
}

// TestFirstAddSets shows that the first task can have values, and that a
// mistake in them makes no Inbox.
func TestFirstAddSets(t *testing.T) {
	h := newHarness(t)
	wantFailure(t, h.run("add", "Buy milk", "--set", "Due=today", "--set", "Done=yes"),
		`there is no column in Inbox called "Due"; there is "Done", "Notes"; column "Done" takes true or false, not "yes"`)
	svc := h.service(h.defaultDB())
	if cs, vs, cv := must[[]todo.Collection](t)(svc.ListCollections(t.Context())), must[[]todo.View](t)(svc.ListViews(t.Context())),
		must[[]todo.Canvas](t)(svc.ListCanvases(t.Context())); len(cs)+len(vs)+len(cv) != 0 {
		t.Fatalf("a mistake left %v, %v and %v", cs, vs, cv)
	}

	wantSuccess(t, h.run("add", "Buy milk", "--set", "Done=true", "--set", "Notes=Oat"))
	wantFirstStart(t, svc, "Buy milk")
	inbox := must[[]todo.Collection](t)(svc.ListCollections(t.Context()))[0]
	task := must[todo.ViewResult](t)(svc.QueryCollection(t.Context(), inbox.ID, todo.QueryOptions{})).Tasks[0]
	if task.Body != "Oat" || task.Values[inbox.Check.Column] != todo.Checkbox(true) {
		t.Errorf("task = %+v, want it done, with a body", task)
	}
}

// wantOffers checks what the shell offers for the last of args to
// `todomux add`, and that it is told so with directive besides the usual.
func (s *showing) wantOffers(want []string, directive cobra.ShellCompDirective, args ...string) {
	s.t.Helper()
	directive |= cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
	r := s.run(append([]string{"__complete", "add", "Milk"}, args...)...)
	got := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if want := append(slices.Clone(want), fmt.Sprintf(":%d", directive)); r.code != 0 || !slices.Equal(got, want) {
		s.t.Errorf("completing %q offers %q, want %q", args, got, want)
	}
}

func TestCompleteSets(t *testing.T) {
	s := newSetting(t)
	const name, label = cobra.ShellCompDirectiveNoSpace, cobra.ShellCompDirectiveDefault
	for _, tt := range []struct {
		typed     string
		directive cobra.ShellCompDirective
		want      []string
	}{
		{"", name, []string{"Done=", "Status=", "Due=", "Call=", "Hours=", "Tags=", "Area=", "Memo=", "Memo=long=", "People=", "Notes="}},
		{"d", name, []string{"Done=", "Due="}},
		{"Memo=", name, []string{"Memo=long="}},
		{"Status=", label, []string{"Status=To do", "Status=Doing", "Status=Done", "Status=Cancelled"}},
		{"status=do", label, []string{"status=Doing", "status=Done"}},
		{"Area=", label, []string{"Area=Office"}},
		{"Tags=", label, []string{"Tags=money", "Tags=urgent"}},
		{"Tags=money,u", label, []string{"Tags=money,urgent"}},
		{"People=Ann,", label, []string{"People=Ann, Bo", "People=Ann,Ann", "People=Ann,Bo"}},
		{"Area=Office,", label, nil},
		{"Due=", label, nil},
		{"Created=", label, nil},
		{"Nope=", label, nil},
	} {
		s.wantOffers(tt.want, tt.directive, "-c", "work", "--set", tt.typed)
	}
	s.wantOffers([]string{"Tags="}, name, "-c", "Work", "--set", "Due=today", "--set", "ta")
	s.wantOffers(nil, label, "--set", "")               // which collection?
	s.wantOffers(nil, label, "-c", "Nope", "--set", "") // no such one

	only := &showing{harness: newHarness(t)}
	only.wantOffers(nil, label, "--set", "")
	only.wantNoDatabase()
	createCollections(t, only.service(only.defaultDB()), "Home")
	only.wantOffers([]string{"Done=", "Notes="}, name, "--set", "")
}
