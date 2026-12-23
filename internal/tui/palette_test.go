package tui_test

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

func TestGoldenPalette(t *testing.T) {
	golden(t, "palette", func(t *testing.T, svc todo.Service) { arrangeManaged(t, svc) }, func(h *harness) {
		h.press(":")
	})
}

func TestGoldenPaletteNarrowed(t *testing.T) {
	golden(t, "palette-narrowed", func(t *testing.T, svc todo.Service) { arrangeManaged(t, svc) }, func(h *harness) {
		h.press(":")
		h.typeText("work")
		h.press("down")
	})
}

func TestPaletteOpensNarrowsAndCloses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startShared(t)
		h.press(":")
		// The widget's own actions come first.
		h.wantScreen("Command palette", "Add task", "a", "Delete task", "enter select · esc cancel")
		// Words match in any order, ignoring case.
		h.typeText("R spli")
		got := h.modal("Command palette")
		if want := ": R spli ──"; len(got) < len(want) || got[:len(want)] != want {
			t.Errorf("palette reads %q", got)
		}
		h.wantScreen("Split right", "ctrl+w |")
		h.noScreen("Split below", "Zoom widget")
		h.typeText("xyz")
		h.wantScreen("No commands match")
		// Typed letters are text: q doesn't quit, ? doesn't open help.
		h.typeText("q?")
		if h.quit {
			t.Fatal("q in the palette quit")
		}
		h.press("esc")
		h.noScreen("Command palette")
	})
}

func TestPaletteRunsActions(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press(":")
		h.typeText("split right")
		h.press("enter")
		h.noScreen("Command palette")
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5,
			A: todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: s.view.ID}, B: todo.WidgetNode{}},
			B: todo.WidgetNode{ViewID: s.view.ID}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after Split right, canvas = %+v, want %+v", got, want)
		}

		// The empty widget has no View settings to offer.
		h.press(":")
		h.typeText("view settings")
		h.wantScreen("No commands match")
		h.press("esc")

		// A widget's own action acts on the widget it was opened from.
		h.press("H", ":")
		h.typeText("view settings")
		h.press("enter")
		h.wantScreen("View settings")
		h.noScreen("Command palette")
	})
}

func TestPaletteShowsReboundKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		sh := arrangeShared(t, svc)
		k, err := keymap.Standard().WithOverrides(map[string][]string{"palette.open": {"P"}, "widget.zoom": {"Z"}, "widget.close": {}})
		if err != nil {
			t.Fatal(err)
		}
		h := start(t, svc, 120, 40, tui.WithKeymap(k))
		h.press(":")
		h.noScreen("Command palette")
		h.press("P")
		h.typeText("zoom")
		if got := h.modal("Command palette"); !strings.Contains(got, "Zoom widget Z") {
			t.Errorf("palette reads %q, want Zoom widget with Z", got)
		}
		// An action with no keys is still found by name.
		h.press("ctrl+w")
		h.typeText("close widget")
		h.wantScreen("Close widget")
		h.press("enter")
		h.press("y") // closing a widget asks first, as its key does
		if got, want := h.root(), (todo.WidgetNode{ViewID: sh.view.ID}); !reflect.DeepEqual(got, want) {
			t.Errorf("after Close widget, canvas = %+v, want %+v", got, want)
		}
	})
}

func TestPaletteCanvasCollectionAndView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeManaged(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Other", Root: todo.WidgetNode{ViewID: s.workView.ID}})
		h := start(t, svc, 120, 40)

		h.press(":")
		h.typeText("canvas oth")
		h.press("enter")
		h.noScreen("Command palette")
		h.wantTabs("Main  ◆ Other")
		h.wantScreen("Nothing here yet")
		h.press("[")

		h.press(":")
		h.typeText("settings groc")
		h.press("enter")
		h.wantScreen("Groceries · collection settings")
		h.noScreen("Command palette")
		h.press("esc")

		h.press(":")
		h.typeText("show every")
		h.wantScreen("Show view: Everything", "Table · Work")
		h.press("enter")
		h.noScreen("Command palette")
		want := todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: mustViewNamed(t, svc, "Everything").ID}, B: todo.WidgetNode{ViewID: s.view.ID}}
		if got := h.root(); !reflect.DeepEqual(got, want) {
			t.Errorf("after Show view, canvas = %+v, want %+v", got, want)
		}
	})
}

func TestPaletteStaysCurrent(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.press(":")
		h.typeText("errands")
		h.wantScreen("No commands match")
		// Made elsewhere while the palette is open.
		c := mustCreateCollection(t, h.svc, "Errands")
		mustSaveView(t, h.svc, todo.View{Name: "Errands list", Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, h.svc, todo.Canvas{Name: "Errands", Root: todo.WidgetNode{ViewID: s.view.ID}})
		h.settle()
		h.wantScreen("Canvas: Errands", "Collection settings: Errands", "Show view: Errands list")
	})
}

func TestPaletteOnEmptyCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeManaged(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Bare"})
		h := start(t, svc, 120, 40, tui.WithCanvas("Bare"))
		h.press(":")
		h.wantScreen("Command palette", "Split right")
		h.typeText("settings")
		h.wantScreen("Collection settings: Groceries", "Collection settings: Work")
		// No widget to show a view in.
		h.press("ctrl+w")
		h.typeText("show")
		h.noScreen("Show view:")
		h.press("ctrl+w")
		h.typeText("split right")
		h.press("enter")
		h.noScreen("Empty canvas")
	})
}

// mustViewNamed returns the saved view called name.
func mustViewNamed(t *testing.T, svc todo.Service, name string) todo.View {
	t.Helper()
	for _, v := range mustListViews(t, svc) {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("no view %q", name)
	return todo.View{}
}

func TestPaletteMatchesLettersInOrder(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeManaged(t, svc)
		h := start(t, svc, 120, 40)
		h.press(":")
		// Each word's letters need only appear in order.
		h.typeText("browse wrk")
		h.wantScreen("Browse tasks: Work")
		h.noScreen("Browse tasks: Groceries", "No commands match")
		h.press("enter")
		h.wantScreen("Work · all tasks")
		h.press("esc")

		// Better matches come first: a canvas's name, at the start of its
		// label, ranks above the canvas actions that mention it later.
		h.press(":")
		h.typeText("canvas")
		got := h.modal("Command palette")
		canvas, action := strings.Index(got, "Canvas: Main"), strings.Index(got, "New canvas")
		if canvas < 0 || action < 0 || canvas > action {
			t.Errorf("palette reads %q, want Canvas: Main before New canvas", got)
		}
	})
}

// TestPaletteInATinyTerminal draws the palette in a terminal too narrow for
// anything, where it used to end the app.
func TestPaletteInATinyTerminal(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk")
		h.press(":")
		for _, size := range [][2]int{{3, 3}, {2, 2}, {1, 1}, {80, 24}} {
			h.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			h.settle()
		}
		h.wantScreen("Command palette")
	})
}

// TestPaletteKeepsLabelsBesideLongNames shows what an entry does in full
// where its detail, a long collection name, would take the row.
func TestPaletteKeepsLabelsBesideLongNames(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, strings.Repeat("é", 96))
		mustSaveView(t, svc, todo.View{Name: "Weekly", Type: todo.ViewChecklist, Collection: c.ID})
		h := start(t, svc, 80, 24)
		h.press(":")
		h.typeText("Weekly")
		h.wantScreen("Show view: Weekly  Checklist · ééé")
	})
}
