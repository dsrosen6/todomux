package todotest

import (
	"slices"
	"testing"
	"time"
	_ "time/tzdata" // the zones below, on machines without a zone database

	"github.com/dsrosen6/todomux/internal/todo"
)

// wall is how a task's time reads: its wall clock and offset.
const wall = "2006-01-02 15:04 -0700"

// testZones covers [todo.QueryOptions]: dates follow the zone and week
// start of the client making the call, not the service's.
func testZones(t *testing.T, newService func(t *testing.T, now func() time.Time) todo.Service) {
	newYork, tokyo := mustZone(t, "America/New_York"), mustZone(t, "Asia/Tokyo")

	type fixture struct {
		svc         todo.Service
		clk         *clock
		coll        todo.Collection
		day, week   todo.Column // defaults "today" and "next week"
		all         todo.View
		due, create todo.View // Day is today, Created is today
	}
	setup := func(t *testing.T, now time.Time) fixture {
		t.Helper()
		f := fixture{clk: &clock{t: now}}
		f.svc = newService(t, f.clk.now)
		f.coll = mustCreateCollection(t, f.svc, "Work")
		f.day = mustAddColumn(t, f.svc, f.coll.ID, "Day", todo.TypeDate)
		f.week = mustAddColumn(t, f.svc, f.coll.ID, "Week", todo.TypeDate)
		for id, day := range map[todo.ColumnID]string{f.day.ID: "today", f.week.ID: "next week"} {
			if _, err := f.svc.SetDefault(t.Context(), id, todo.Default{Day: day}); err != nil {
				t.Fatalf("SetDefault %q: %v", day, err)
			}
		}
		view := func(name string, conds ...todo.Condition) todo.View {
			return mustSaveView(t, f.svc, todo.View{Name: name, Type: todo.ViewTable, Collection: f.coll.ID,
				Filter: todo.Filter{Conditions: conds}})
		}
		today := todo.DateOperand{Relative: todo.RelDay}
		f.all = view("All")
		f.due = view("Due today", todo.Condition{Column: f.day.ID, Op: todo.OpIs, Date: today})
		f.create = view("Created today", todo.Condition{Column: todo.CreatedColumnID, Op: todo.OpIs, Date: today})
		return f
	}
	create := func(t *testing.T, f fixture, title string, opts todo.QueryOptions) todo.Task {
		t.Helper()
		task, err := f.svc.CreateTask(t.Context(), todo.Task{CollectionID: f.coll.ID, Title: title}, opts)
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		return task
	}
	query := func(t *testing.T, f fixture, v todo.View, opts todo.QueryOptions) []todo.Task {
		t.Helper()
		r, err := f.svc.QueryView(t.Context(), v.ID, opts)
		if err != nil {
			t.Fatalf("QueryView %s: %v", v.Name, err)
		}
		return r.Tasks
	}
	matching := func(t *testing.T, f fixture, id todo.TaskID, opts todo.QueryOptions) []string {
		t.Helper()
		views, err := f.svc.MatchingViews(t.Context(), id, opts)
		if err != nil {
			t.Fatalf("MatchingViews: %v", err)
		}
		var names []string
		for _, v := range views {
			names = append(names, v.Name)
		}
		return names
	}

	// At the evening instant it is still Sunday in New York and already
	// Monday for the service; at the afternoon one it is Monday for the
	// service and already Tuesday in Tokyo.
	evening := time.Date(2026, time.December, 14, 3, 0, 0, 0, time.UTC)
	afternoon := time.Date(2026, time.December, 14, 20, 0, 0, 0, time.UTC)
	dec := func(d int) todo.Date { return todo.NewDate(2026, time.December, d) }
	for _, tt := range []struct {
		name      string
		now       time.Time
		opts      todo.QueryOptions
		day, week todo.Date
		created   string
	}{
		{"behind", evening, todo.QueryOptions{Zone: newYork, WeekStart: time.Monday}, dec(13), dec(14), "2026-12-13 22:00 -0500"},
		{"behind, weeks from Sunday", evening, todo.QueryOptions{Zone: newYork, WeekStart: time.Sunday}, dec(13), dec(20), "2026-12-13 22:00 -0500"},
		{"ahead", afternoon, todo.QueryOptions{Zone: tokyo, WeekStart: time.Monday}, dec(15), dec(21), "2026-12-15 05:00 +0900"},
		{"no zone", evening, todo.QueryOptions{WeekStart: time.Monday}, dec(14), dec(21), "2026-12-14 03:00 +0000"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := setup(t, tt.now)
			task := create(t, f, "Plan", tt.opts)
			if got := task.Values[f.day.ID]; got != tt.day {
				t.Errorf("default today = %v, want %v", got, tt.day)
			}
			if got := task.Values[f.week.ID]; got != tt.week {
				t.Errorf("default next week = %v, want %v", got, tt.week)
			}

			read := map[string]todo.Task{"CreateTask": task}
			var err error
			if read["GetTask"], err = f.svc.GetTask(t.Context(), task.ID, tt.opts); err != nil {
				t.Fatalf("GetTask: %v", err)
			}
			if read["UpdateTask"], err = f.svc.UpdateTask(t.Context(), task.ID, todo.TaskPatch{Title: new("Plans")}, tt.opts); err != nil {
				t.Fatalf("UpdateTask: %v", err)
			}
			r, err := f.svc.QueryCollection(t.Context(), f.coll.ID, tt.opts)
			if err != nil || len(r.Tasks) != 1 {
				t.Fatalf("QueryCollection tasks = %+v, %v; want one", r.Tasks, err)
			}
			read["QueryCollection"] = r.Tasks[0]
			r, err = f.svc.FindTasks(t.Context(), f.coll.ID, todo.TaskQuery{Filter: f.create.Filter}, tt.opts)
			if err != nil || len(r.Tasks) != 1 {
				t.Fatalf("FindTasks created today = %+v, %v; want one", r.Tasks, err)
			}
			read["FindTasks"] = r.Tasks[0]
			for _, v := range []todo.View{f.all, f.due, f.create} {
				tasks := query(t, f, v, tt.opts)
				if len(tasks) != 1 {
					t.Errorf("view %s has %d tasks, want 1", v.Name, len(tasks))
					continue
				}
				read["QueryView "+v.Name] = tasks[0]
			}
			for name, task := range read {
				if c, u := task.Created.Format(wall), task.Updated.Format(wall); c != tt.created || u != tt.created {
					t.Errorf("%s: Created, Updated = %s, %s; want both %s", name, c, u, tt.created)
				}
			}
			if got, want := matching(t, f, task.ID, tt.opts), []string{"All", "Due today", "Created today"}; !slices.Equal(got, want) {
				t.Errorf("MatchingViews = %v, want %v", got, want)
			}
		})
	}

	t.Run("each call has its own", func(t *testing.T) {
		f := setup(t, evening)
		ny := todo.QueryOptions{Zone: newYork, WeekStart: time.Monday}
		service := todo.QueryOptions{WeekStart: time.Monday}
		sunday := create(t, f, "Sunday", ny)
		monday := create(t, f, "Monday", service)
		if got := titles(query(t, f, f.due, ny)); !slices.Equal(got, []string{"Sunday"}) {
			t.Errorf("due today in New York = %v, want [Sunday]", got)
		}
		if got := titles(query(t, f, f.due, service)); !slices.Equal(got, []string{"Monday"}) {
			t.Errorf("due today for the service = %v, want [Monday]", got)
		}
		if got, want := matching(t, f, monday.ID, ny), []string{"All", "Created today"}; !slices.Equal(got, want) {
			t.Errorf("MatchingViews of Monday in New York = %v, want %v", got, want)
		}
		if got, want := matching(t, f, sunday.ID, ny), []string{"All", "Due today", "Created today"}; !slices.Equal(got, want) {
			t.Errorf("MatchingViews of Sunday in New York = %v, want %v", got, want)
		}
		got, err := f.svc.GetTask(t.Context(), sunday.ID, service)
		if err != nil || got.Created.Format(wall) != "2026-12-14 03:00 +0000" {
			t.Errorf("GetTask for the service = %s, %v; want 2026-12-14 03:00 +0000", got.Created.Format(wall), err)
		}
	})

	// New York's clocks went back at 2026-11-01 06:00 UTC. A time before
	// that reads with the offset of its own date, not of now.
	t.Run("daylight saving", func(t *testing.T) {
		f := setup(t, time.Date(2026, time.November, 1, 4, 10, 0, 0, time.UTC))
		ny := todo.QueryOptions{Zone: newYork, WeekStart: time.Monday}
		early := create(t, f, "Early", ny)
		f.clk.advance(24*time.Hour + 20*time.Minute) // still November 1, a 25-hour day
		late := create(t, f, "Late", ny)
		for _, task := range []todo.Task{early, late} {
			if got, want := task.Values[f.day.ID], todo.NewDate(2026, time.November, 1); got != want {
				t.Errorf("%s: default today = %v, want %v", task.Title, got, want)
			}
		}
		tasks := query(t, f, f.create, ny)
		if got := titles(tasks); !slices.Equal(got, []string{"Early", "Late"}) {
			t.Fatalf("created today = %v, want [Early Late]", got)
		}
		for i, want := range []string{"2026-11-01 00:10 -0400", "2026-11-01 23:30 -0500"} {
			if got := tasks[i].Created.Format(wall); got != want {
				t.Errorf("%s: Created = %s, want %s", tasks[i].Title, got, want)
			}
		}
		f.clk.advance(30 * time.Minute) // midnight
		if got := titles(query(t, f, f.create, ny)); len(got) != 0 {
			t.Errorf("created today, after midnight = %v, want none", got)
		}
		if task := create(t, f, "Next", ny); task.Values[f.day.ID] != todo.NewDate(2026, time.November, 2) {
			t.Errorf("after midnight, default today = %v, want 2026-11-02", task.Values[f.day.ID])
		}
	})
}

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return loc
}
