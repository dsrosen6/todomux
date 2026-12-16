package todotest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func testViews(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("ListEmpty", func(t *testing.T) {
		svc := newService(t)
		if got := mustListViews(t, svc); len(got) != 0 {
			t.Errorf("ListViews on a new service = %+v, want none", got)
		}
	})

	t.Run("CreateGetList", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v, err := svc.SaveView(t.Context(), todo.View{Name: " Everything ", Type: todo.ViewTable, Sources: []todo.CollectionID{work.ID, home.ID, work.ID}})
		if err != nil {
			t.Fatalf("SaveView: %v", err)
		}
		if v.ID == 0 {
			t.Error("SaveView returned ID 0")
		}
		want := todo.View{ID: v.ID, Name: "Everything", Type: todo.ViewTable, Sources: []todo.CollectionID{work.ID, home.ID}}
		if !reflect.DeepEqual(v, want) {
			t.Errorf("SaveView = %+v, want %+v (trimmed name, sources deduplicated in order)", v, want)
		}
		got, err := svc.GetView(t.Context(), v.ID)
		if err != nil {
			t.Fatalf("GetView: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetView = %+v, want %+v", got, want)
		}

		second := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID}})
		if got, want := mustListViews(t, svc), []todo.View{want, second}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListViews = %+v, want %+v", got, want)
		}
	})

	t.Run("Update", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID}})

		v.Name = "Everything"
		v.Type = todo.ViewTable
		v.Sources = []todo.CollectionID{home.ID, work.ID}
		got, err := svc.SaveView(t.Context(), v)
		if err != nil {
			t.Fatalf("SaveView (update): %v", err)
		}
		if !reflect.DeepEqual(got, v) {
			t.Errorf("SaveView (update) = %+v, want %+v", got, v)
		}
		if list := mustListViews(t, svc); !reflect.DeepEqual(list, []todo.View{v}) {
			t.Errorf("after update, ListViews = %+v, want only %+v", list, v)
		}

		// Changing only the case of its own name is not a conflict.
		v.Name = "EVERYTHING"
		if _, err := svc.SaveView(t.Context(), v); err != nil {
			t.Errorf("SaveView renaming a view to a different case: %v", err)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID}})
		src := []todo.CollectionID{home.ID}
		tests := []struct {
			name string
			view todo.View
			want error
		}{
			{"empty name", todo.View{Name: "  ", Type: todo.ViewChecklist, Sources: src}, todo.ErrInvalid},
			{"duplicate name", todo.View{Name: " hOME ", Type: todo.ViewChecklist, Sources: src}, todo.ErrConflict},
			{"unknown type", todo.View{Name: "X", Type: "kanban", Sources: src}, todo.ErrInvalid},
			{"no sources", todo.View{Name: "X", Type: todo.ViewChecklist}, todo.ErrInvalid},
			{"missing source", todo.View{Name: "X", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID, 999}}, todo.ErrNotFound},
			{"missing view", todo.View{ID: 999, Name: "X", Type: todo.ViewChecklist, Sources: src}, todo.ErrNotFound},
		}
		for _, tt := range tests {
			if _, err := svc.SaveView(t.Context(), tt.view); !errors.Is(err, tt.want) {
				t.Errorf("SaveView with %s: error = %v, want %v", tt.name, err, tt.want)
			}
		}
		if n := len(mustListViews(t, svc)); n != 1 {
			t.Errorf("after rejected saves, %d views exist, want 1", n)
		}
	})

	t.Run("GetMissing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.GetView(t.Context(), 999); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("GetView(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testQueryView(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("CreationOrderAcrossSources", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		work := mustCreateCollection(t, svc, "Work")
		other := mustCreateCollection(t, svc, "Other")
		milk := mustCreateTask(t, svc, home.ID, "Milk")
		report := mustCreateTask(t, svc, work.ID, "Report")
		mustCreateTask(t, svc, other.ID, "Not in the view")
		eggs := mustCreateTask(t, svc, home.ID, "Eggs")

		v := mustSaveView(t, svc, todo.View{Name: "Both", Type: todo.ViewChecklist, Sources: []todo.CollectionID{work.ID, home.ID}})
		got, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{WeekStart: 1})
		if err != nil {
			t.Fatalf("QueryView: %v", err)
		}
		want := todo.ViewResult{View: v, Tasks: []todo.Task{milk, report, eggs}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("QueryView = %+v, want %+v", got, want)
		}
	})

	t.Run("Empty", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID}})
		got, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatalf("QueryView: %v", err)
		}
		if len(got.Tasks) != 0 || !reflect.DeepEqual(got.View, v) {
			t.Errorf("QueryView of an empty collection = %+v, want view %+v and no tasks", got, v)
		}
	})

	t.Run("Missing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.QueryView(t.Context(), 999, todo.QueryOptions{}); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("QueryView(999) error = %v, want ErrNotFound", err)
		}
	})
}

func testCanvases(t *testing.T, newService func(t *testing.T) todo.Service) {
	t.Run("ListEmpty", func(t *testing.T) {
		svc := newService(t)
		if got := mustListCanvases(t, svc); len(got) != 0 {
			t.Errorf("ListCanvases on a new service = %+v, want none", got)
		}
	})

	t.Run("CreateGetList", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID}})

		layout := todo.Split{
			Dir: todo.LeftRight, Ratio: 0.6,
			A: todo.WidgetNode{ViewID: v.ID, TitleOverride: "Chores"},
			B: todo.Split{Dir: todo.TopBottom, Ratio: 0.25, A: todo.WidgetNode{}, B: todo.WidgetNode{ViewID: v.ID}},
		}
		c, err := svc.SaveCanvas(t.Context(), todo.Canvas{Name: " Main ", Root: layout})
		if err != nil {
			t.Fatalf("SaveCanvas: %v", err)
		}
		if c.ID == 0 {
			t.Error("SaveCanvas returned ID 0")
		}
		want := todo.Canvas{ID: c.ID, Name: "Main", Root: layout}
		if !reflect.DeepEqual(c, want) {
			t.Errorf("SaveCanvas = %+v, want %+v", c, want)
		}
		got, err := svc.GetCanvas(t.Context(), c.ID)
		if err != nil {
			t.Fatalf("GetCanvas: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetCanvas = %+v, want %+v", got, want)
		}

		empty := mustSaveCanvas(t, svc, todo.Canvas{Name: "Empty"})
		single := mustSaveCanvas(t, svc, todo.Canvas{Name: "Single", Root: todo.WidgetNode{}})
		if got, want := mustListCanvases(t, svc), []todo.Canvas{want, empty, single}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListCanvases = %+v, want %+v", got, want)
		}
	})

	t.Run("Update", func(t *testing.T) {
		svc := newService(t)
		home := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Home", Type: todo.ViewChecklist, Sources: []todo.CollectionID{home.ID}})
		c := mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{}})

		c.Name = "Today"
		c.Root = todo.WidgetNode{ViewID: v.ID}
		got, err := svc.SaveCanvas(t.Context(), c)
		if err != nil {
			t.Fatalf("SaveCanvas (update): %v", err)
		}
		if !reflect.DeepEqual(got, c) {
			t.Errorf("SaveCanvas (update) = %+v, want %+v", got, c)
		}
		if list := mustListCanvases(t, svc); !reflect.DeepEqual(list, []todo.Canvas{c}) {
			t.Errorf("after update, ListCanvases = %+v, want only %+v", list, c)
		}
	})

	t.Run("Rejects", func(t *testing.T) {
		svc := newService(t)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"})
		leaf := todo.WidgetNode{}
		tests := []struct {
			name   string
			canvas todo.Canvas
			want   error
		}{
			{"empty name", todo.Canvas{Name: " "}, todo.ErrInvalid},
			{"duplicate name", todo.Canvas{Name: "MAIN"}, todo.ErrConflict},
			{"ratio 0", todo.Canvas{Name: "X", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0, A: leaf, B: leaf}}, todo.ErrInvalid},
			{"ratio 1", todo.Canvas{Name: "X", Root: todo.Split{Dir: todo.LeftRight, Ratio: 1, A: leaf, B: leaf}}, todo.ErrInvalid},
			{"bad direction", todo.Canvas{Name: "X", Root: todo.Split{Dir: "diagonal", Ratio: 0.5, A: leaf, B: leaf}}, todo.ErrInvalid},
			{"missing child", todo.Canvas{Name: "X", Root: todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: leaf}}, todo.ErrInvalid},
			{"missing view", todo.Canvas{Name: "X", Root: todo.WidgetNode{ViewID: 999}}, todo.ErrNotFound},
			{"missing canvas", todo.Canvas{ID: 999, Name: "X"}, todo.ErrNotFound},
		}
		for _, tt := range tests {
			if _, err := svc.SaveCanvas(t.Context(), tt.canvas); !errors.Is(err, tt.want) {
				t.Errorf("SaveCanvas with %s: error = %v, want %v", tt.name, err, tt.want)
			}
		}
		if n := len(mustListCanvases(t, svc)); n != 1 {
			t.Errorf("after rejected saves, %d canvases exist, want 1", n)
		}
	})

	t.Run("GetMissing", func(t *testing.T) {
		svc := newService(t)
		if _, err := svc.GetCanvas(t.Context(), 999); !errors.Is(err, todo.ErrNotFound) {
			t.Errorf("GetCanvas(999) error = %v, want ErrNotFound", err)
		}
	})
}

func mustSaveView(t *testing.T, svc todo.Service, v todo.View) todo.View {
	t.Helper()
	saved, err := svc.SaveView(t.Context(), v)
	if err != nil {
		t.Fatalf("SaveView(%q): %v", v.Name, err)
	}
	return saved
}

func mustListViews(t *testing.T, svc todo.Service) []todo.View {
	t.Helper()
	vs, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatalf("ListViews: %v", err)
	}
	return vs
}

func mustSaveCanvas(t *testing.T, svc todo.Service, c todo.Canvas) todo.Canvas {
	t.Helper()
	saved, err := svc.SaveCanvas(t.Context(), c)
	if err != nil {
		t.Fatalf("SaveCanvas(%q): %v", c.Name, err)
	}
	return saved
}

func mustListCanvases(t *testing.T, svc todo.Service) []todo.Canvas {
	t.Helper()
	cs, err := svc.ListCanvases(t.Context())
	if err != nil {
		t.Fatalf("ListCanvases: %v", err)
	}
	return cs
}
