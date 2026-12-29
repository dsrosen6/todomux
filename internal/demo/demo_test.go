package demo_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/demo"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
)

var now = time.Date(2026, time.December, 16, 9, 30, 0, 0, time.Local)

// seeded returns a service over a new database holding the demo data.
func seeded(t *testing.T) todo.Service {
	t.Helper()
	svc := localtest.New(t, local.WithClock(func() time.Time { return now }))
	if err := demo.Seed(t.Context(), svc, now); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return svc
}

// queryAll queries every view, by name.
func queryAll(t *testing.T, svc todo.Service) map[string]todo.ViewResult {
	t.Helper()
	views, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]todo.ViewResult{}
	for _, v := range views {
		r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{WeekStart: time.Monday})
		if err != nil {
			t.Fatalf("QueryView %s: %v", v.Name, err)
		}
		out[v.Name] = r
	}
	return out
}

func TestSeedQueriesEveryView(t *testing.T) {
	svc := seeded(t)
	results := queryAll(t, svc)

	// What the demo is for: lists that overflow 80×24, relative filters
	// with matches, and numbers with values.
	for name, atLeast := range map[string]int{
		"Open work":      23,
		"All work":       40,
		"Due this week":  1,
		"Overdue":        1,
		"Reading list":   1,
		"Groceries":      1,
		"Billable":       1,
		"Meetings":       1,
		"Unassigned":     1,
		"Chores":         1,
		"Finished books": 1,
		"Shopping list":  1,
	} {
		if got := len(results[name].Tasks); got < atLeast {
			t.Errorf("%s shows %d tasks, want at least %d", name, got, atLeast)
		}
	}
	for _, name := range []string{"Hours left", "Done this week", "Still to spend", "Average rating", "Items left"} {
		if n := results[name].Number; n == nil || *n == 0 {
			t.Errorf("%s has no number", name)
		}
	}
	for name, want := range map[string]string{
		"Inbox":         "Done",
		"Open work":     todo.CategoryComplete,
		"Due this week": "Done",
		"Reading list":  "",
	} {
		if got := results[name].CheckLabel(); got != want {
			t.Errorf("%s is done when %q, want %q", name, got, want)
		}
	}

	// What new views start with: every collection has one.
	checks := map[string]string{}
	for _, r := range results {
		r.View.Check = r.Collection.Check
		checks[r.Collection.Name] = r.CheckLabel()
	}
	if want := map[string]string{"Inbox": "Done", "Work": "Complete", "Home": "Done", "Reading": "Finished", "Groceries": "Done"}; !reflect.DeepEqual(checks, want) {
		t.Errorf("collections are done when %v, want %v", checks, want)
	}

	// All work pins Task and Status, and only them.
	all := results["All work"]
	var pinned []string
	if all.View.Pinned(all.Columns, todo.TitleColumnID) {
		pinned = append(pinned, all.Collection.TitleName)
	}
	for _, c := range all.Columns {
		if all.View.Pinned(all.Columns, c.ID) {
			pinned = append(pinned, c.Name)
		}
	}
	if want := []string{"Task", "Status"}; !reflect.DeepEqual(pinned, want) {
		t.Errorf("All work pins %v, want %v", pinned, want)
	}

	// A wrapped Table column and a Checklist with wrapped titles.
	if w := all.View.Wrap(todo.BodyColumnID); w != 3 {
		t.Errorf("All work wraps the body %v, want up to 3 lines", w)
	}
	if w := results["Open work"].View.Wrap(todo.TitleColumnID); w != todo.WrapFull {
		t.Errorf("Open work wraps titles %v, want Full", w)
	}

	// A Text value and a body of several lines, for the task page, and
	// the body shown in All work.
	lines, bodies, links := false, 0, 0
	for _, r := range results {
		for _, task := range r.Tasks {
			for _, v := range task.Values {
				if s, ok := v.(todo.Text); ok && strings.Contains(string(s), "\n") {
					lines = true
				}
			}
			if strings.Contains(task.Body, "https://") {
				links++
			}
			if strings.Contains(task.Body, "\n") {
				bodies++
			}
		}
	}
	if !lines {
		t.Error("no task has a Text value of several lines")
	}
	if bodies == 0 {
		t.Error("no task has a body of several lines")
	}
	if links == 0 {
		t.Error("no task has a link to open")
	}
	if all.View.Hidden(todo.BodyColumnID) {
		t.Error("All work hides the body")
	}

	canvases, err := svc.ListCanvases(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range canvases {
		names = append(names, c.Name)
	}
	if want := []string{"Main", "Planning", "Home"}; !reflect.DeepEqual(names, want) {
		t.Errorf("canvases = %v, want %v", names, want)
	}

	// Collection settings' Views sections: several views in every
	// collection but the Inbox, and some views on no canvas.
	perCollection := map[string]int{}
	unused := 0
	for _, r := range results {
		perCollection[r.Collection.Name]++
		if n, _ := todo.Usage(canvases, r.View.ID); n == 0 {
			unused++
		}
	}
	for _, name := range []string{"Work", "Home", "Reading", "Groceries"} {
		if perCollection[name] < 3 {
			t.Errorf("%s has %d views, want at least 3", name, perCollection[name])
		}
	}
	if unused < 3 {
		t.Errorf("%d views are on no canvas, want at least 3", unused)
	}

	// Something of every kind in the Trash.
	trash, err := svc.ListTrash(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range todo.TrashKinds {
		if !slices.ContainsFunc(trash, func(e todo.TrashEntry) bool { return e.Kind == kind }) {
			t.Errorf("no %s is in the Trash", kind)
		}
	}

	// A task no Checklist or Table shows, for the collection browser.
	lost := false
	collections, err := svc.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range collections {
		r, err := svc.QueryCollection(t.Context(), c.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range r.Tasks {
			views, err := svc.MatchingViews(t.Context(), task.ID, todo.QueryOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(views, func(v todo.View) bool { return v.Type != todo.ViewNumber }) {
				lost = true
			}
		}
	}
	if !lost {
		t.Error("every task is in a Checklist or Table view")
	}
}

func TestSeedIsTheSameEveryTime(t *testing.T) {
	a, b := queryAll(t, seeded(t)), queryAll(t, seeded(t))
	if !reflect.DeepEqual(a, b) {
		t.Error("two seeds at the same time differ")
	}
}

func TestSeedRefusesADatabaseWithData(t *testing.T) {
	svc := seeded(t)
	if err := demo.Seed(t.Context(), svc, now); err == nil {
		t.Error("Seed into a seeded database: no error")
	}
}
