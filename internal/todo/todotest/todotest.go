// Package todotest is the contract suite for [todo.Service]
// implementations, in the style of testing/fstest.TestFS. Every
// implementation (the local service, the HTTP client) runs it to
// prove it behaves the same through the interface.
package todotest

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Run runs the contract suite. newService must return a fresh, empty
// service for each call; it is called once per subtest.
func Run(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Collections", func(t *testing.T) { testCollections(t, newService) })
	t.Run("MoveCollection", func(t *testing.T) { testMoveCollection(t, newService) })
	t.Run("RenameCollection", func(t *testing.T) { testRenameCollection(t, newService) })
	t.Run("DeleteCollection", func(t *testing.T) { testDeleteCollection(t, newService) })
	t.Run("Columns", func(t *testing.T) { testColumns(t, newService) })
	t.Run("TitleAndDone", func(t *testing.T) { testTitleAndDone(t, newService) })
	t.Run("Body", func(t *testing.T) { testBody(t, newService) })
	t.Run("Defaults", func(t *testing.T) { testDefaults(t, newService) })
	t.Run("Check", func(t *testing.T) { testCheck(t, newService) })
	t.Run("CollectionCheck", func(t *testing.T) { testCollectionCheck(t, newService) })
	t.Run("Tasks", func(t *testing.T) { testTasks(t, newService) })
	t.Run("Values", func(t *testing.T) { testValues(t, newService) })
	t.Run("Dates", func(t *testing.T) { testDates(t, newService) })
	t.Run("FirstDay", func(t *testing.T) { testFirstDay(t, newService) })
	t.Run("Options", func(t *testing.T) { testOptions(t, newService) })
	t.Run("Colors", func(t *testing.T) { testColors(t, newService) })
	t.Run("Status", func(t *testing.T) { testStatus(t, newService) })
	t.Run("UpdateTask", func(t *testing.T) { testUpdateTask(t, newService) })
	t.Run("GetTask", func(t *testing.T) { testGetTask(t, newService) })
	t.Run("DeleteTask", func(t *testing.T) { testDeleteTask(t, newService) })
	t.Run("MoveTasks", func(t *testing.T) { testMoveTasks(t, newService) })
	t.Run("CopyTasks", func(t *testing.T) { testCopyTasks(t, newService) })
	t.Run("Views", func(t *testing.T) { testViews(t, newService) })
	t.Run("MoveView", func(t *testing.T) { testMoveView(t, newService) })
	t.Run("DuplicateView", func(t *testing.T) { testDuplicateView(t, newService) })
	t.Run("DeleteView", func(t *testing.T) { testDeleteView(t, newService) })
	t.Run("QueryView", func(t *testing.T) { testQueryView(t, newService) })
	t.Run("QueryCollection", func(t *testing.T) { testQueryCollection(t, newService) })
	t.Run("FindTasks", func(t *testing.T) { testFindTasks(t, newService) })
	t.Run("MatchingViews", func(t *testing.T) { testMatchingViews(t, newService) })
	t.Run("Filters", func(t *testing.T) { testFilters(t, newService) })
	t.Run("Sorts", func(t *testing.T) { testSorts(t, newService) })
	t.Run("ColumnEntries", func(t *testing.T) { testColumnEntries(t, newService) })
	t.Run("ColumnRefs", func(t *testing.T) { testColumnRefs(t, newService) })
	t.Run("ChangeColumnType", func(t *testing.T) { testChangeColumnType(t, newService) })
	t.Run("Canvases", func(t *testing.T) { testCanvases(t, newService) })
	t.Run("Trash", func(t *testing.T) { testTrash(t, newService) })
	t.Run("Locks", func(t *testing.T) { testLocks(t, newService) })
	t.Run("Events", func(t *testing.T) { testEvents(t, newService) })
	t.Run("ControlCharacters", func(t *testing.T) { testControlCharacters(t, newService) })
}

func testCollections(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("ListEmpty", func(t *testing.T) {
		svc := newService(t)
		got, err := svc.ListCollections(t.Context())
		if err != nil {
			t.Fatalf("ListCollections: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("ListCollections on a new service = %v, want none", got)
		}
	})

	t.Run("CreateTrimsName", func(t *testing.T) {
		svc := newService(t)
		c, err := svc.CreateCollection(t.Context(), "  Groceries ")
		if err != nil {
			t.Fatalf("CreateCollection: %v", err)
		}
		if c.ID == 0 {
			t.Error("CreateCollection returned ID 0")
		}
		if c.Name != "Groceries" || c.TitleName != todo.TitleColumn || c.TaskCount != 0 {
			t.Errorf("CreateCollection = %+v, want Name %q, TitleName %q and TaskCount 0", c, "Groceries", todo.TitleColumn)
		}
	})

	t.Run("ListInCreationOrder", func(t *testing.T) {
		svc := newService(t)
		work := mustCreateCollection(t, svc, "Work")
		home := mustCreateCollection(t, svc, "Home")
		got, err := svc.ListCollections(t.Context())
		if err != nil {
			t.Fatalf("ListCollections: %v", err)
		}
		if want := []todo.Collection{work, home}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCollections = %+v, want %+v", got, want)
		}
	})

	t.Run("RejectsEmptyName", func(t *testing.T) {
		svc := newService(t)
		for _, name := range []string{"", "   "} {
			if _, err := svc.CreateCollection(t.Context(), name); !isKind(err, todo.ErrInvalid) {
				t.Errorf("CreateCollection(%q) error = %v, want ErrInvalid", name, err)
			}
		}
	})

	t.Run("RejectsDuplicateName", func(t *testing.T) {
		svc := newService(t)
		mustCreateCollection(t, svc, "Groceries")
		for _, name := range []string{"Groceries", "groceries", " GROCERIES "} {
			if _, err := svc.CreateCollection(t.Context(), name); !isKind(err, todo.ErrConflict) {
				t.Errorf("CreateCollection(%q) error = %v, want ErrConflict", name, err)
			}
		}
		if n := len(mustList(t, svc)); n != 1 {
			t.Errorf("after rejected duplicates, %d collections exist, want 1", n)
		}
	})
}

func testTasks(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("Create", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		got, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: " Buy milk "}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		if got.ID == 0 {
			t.Error("CreateTask returned ID 0")
		}
		if got.Created.IsZero() || !got.Updated.Equal(got.Created) {
			t.Errorf("CreateTask times = %v, %v; want both the time of creation", got.Created, got.Updated)
		}
		want := todo.Task{ID: got.ID, CollectionID: c.ID, Title: "Buy milk", Created: got.Created, Updated: got.Updated}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("CreateTask = %+v, want %+v", got, want)
		}
	})

	t.Run("CreateDone", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		doneCol := mustDone(t, svc, c.ID)
		got, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Buy milk", Values: done(doneCol)}, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		if !reflect.DeepEqual(got.Values, done(doneCol)) {
			t.Errorf("CreateTask(Done checked) = %+v, want Done checked", got)
		}
	})

	t.Run("CountedPerCollection", func(t *testing.T) {
		svc := newService(t)
		groceries := mustCreateCollection(t, svc, "Groceries")
		work := mustCreateCollection(t, svc, "Work")
		for _, title := range []string{"Milk", "Eggs"} {
			mustCreateTask(t, svc, groceries.ID, title)
		}
		mustCreateTask(t, svc, work.ID, "Report")

		counts := map[string]int{}
		for _, c := range mustList(t, svc) {
			counts[c.Name] = c.TaskCount
		}
		if want := map[string]int{"Groceries": 2, "Work": 1}; !reflect.DeepEqual(counts, want) {
			t.Errorf("task counts = %v, want %v", counts, want)
		}
	})

	t.Run("RejectsEmptyTitle", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		for _, title := range []string{"", "  "} {
			if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: title}, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
				t.Errorf("CreateTask(title %q) error = %v, want ErrInvalid", title, err)
			}
		}
	})

	t.Run("RejectsUnknownColumn", func(t *testing.T) {
		svc := newService(t)
		c := mustCreateCollection(t, svc, "Groceries")
		task := todo.Task{CollectionID: c.ID, Title: "Milk", Values: map[todo.ColumnID]todo.Value{999: todo.Text("x")}}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); !isKind(err, todo.ErrInvalid) {
			t.Errorf("CreateTask with an unknown column error = %v, want ErrInvalid", err)
		}
	})

	t.Run("MissingCollection", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: 999, Title: "Milk"}, todo.QueryOptions{}); !isKind(err, todo.ErrNotFound) {
			t.Errorf("CreateTask in a missing collection error = %v, want ErrNotFound", err)
		}
	})
}

func mustCreateCollection(t *testing.T, svc todo.Service, name string) todo.Collection {
	t.Helper()
	c, err := svc.CreateCollection(t.Context(), name)
	if err != nil {
		t.Fatalf("CreateCollection(%q): %v", name, err)
	}
	return c
}

func mustCreateTask(t *testing.T, svc todo.Service, id todo.CollectionID, title string) todo.Task {
	t.Helper()
	task, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: id, Title: title}, todo.QueryOptions{})
	if err != nil {
		t.Fatalf("CreateTask(%q): %v", title, err)
	}
	return task
}

func mustList(t *testing.T, svc todo.Service) []todo.Collection {
	t.Helper()
	cs, err := svc.ListCollections(t.Context())
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	return cs
}

// isKind reports whether err is of the given kind, one of the todo
// sentinels, and its message leaves saying so to code: a user reads
// "task title is empty", not "task title is empty: invalid".
func isKind(err, kind error) bool {
	return errors.Is(err, kind) && (kind == nil || !strings.HasSuffix(err.Error(), kind.Error()))
}

// wantSays checks that err is ErrNotFound with exactly the given message.
func wantSays(t *testing.T, what string, err error, want string) {
	t.Helper()
	if !isKind(err, todo.ErrNotFound) || err.Error() != want {
		t.Errorf("%s: error = %v, want ErrNotFound saying %q", what, err, want)
	}
}
