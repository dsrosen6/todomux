package tui_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// hours is a Work collection with an Est (Number) column, and the IDs a
// Number view over it needs.
type hours struct {
	work todo.Collection
	est  todo.Column
	view todo.View
}

// arrangeHours creates Work with tasks estimated at 3, 4.5 and nothing,
// and a Number view "Hours" over it with the given settings, shown in a
// canvas whose layout is root (a single widget when root is nil).
func arrangeHours(t *testing.T, svc todo.Service, settings todo.NumberSettings, root func(v todo.View) todo.Node) hours {
	t.Helper()
	var s hours
	s.work = mustCreateCollection(t, svc, "Work")
	s.est = mustAddColumn(t, svc, s.work.ID, "Est", todo.TypeNumber)
	for _, e := range []struct {
		title string
		est   float64
	}{{"Report", 3}, {"Slides", 4.5}} {
		task := todo.Task{CollectionID: s.work.ID, Title: e.title, Values: map[todo.ColumnID]todo.Value{s.est.ID: todo.Number(e.est)}}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: s.work.ID, Title: "Email"}, todo.QueryOptions{}); err != nil {
		t.Fatal(err)
	}
	if settings.Aggregate.NeedsColumn() && settings.Column == 0 {
		settings.Column = s.est.ID
	}
	s.view = mustSaveView(t, svc, todo.View{Name: "Hours", Type: todo.ViewNumber, Collection: s.work.ID, Number: settings})
	var node todo.Node = todo.WidgetNode{ViewID: s.view.ID}
	if root != nil {
		node = root(s.view)
	}
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: node})
	return s
}

// goldenNumber snapshots a Number view at each size.
func goldenNumber(t *testing.T, name string, settings todo.NumberSettings, root func(todo.View) todo.Node, opts ...tui.Option) {
	t.Helper()
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeHours(t, svc, settings, root)
				h := start(t, svc, size.w, size.h, opts...)
				tuitest.Golden(t, fmt.Sprintf("%s-%dx%d", name, size.w, size.h), h.m.View().Content)
			})
		})
	}
}

var hoursLeft = todo.NumberSettings{Aggregate: todo.AggSum, Title: "Hours left", Suffix: " h"}

func TestGoldenNumberSolid(t *testing.T) {
	goldenNumber(t, "number-solid", hoursLeft, nil)
}

func TestGoldenNumberPlain(t *testing.T) {
	goldenNumber(t, "number-plain", hoursLeft, nil, tui.WithNumberStyle(todo.NumberPlain))
}

func TestGoldenNumberPrefix(t *testing.T) {
	goldenNumber(t, "number-prefix", todo.NumberSettings{Aggregate: todo.AggMax, Prefix: "$", Suffix: " max"}, nil)
}

func TestGoldenNumberTiny(t *testing.T) {
	// A Checklist fills most of the canvas, leaving the Number a strip
	// too short and narrow for big digits.
	goldenNumber(t, "number-tiny", hoursLeft, func(v todo.View) todo.Node {
		return todo.Split{Dir: todo.TopBottom, Ratio: 0.87,
			A: todo.WidgetNode{},
			B: todo.Split{Dir: todo.LeftRight, Ratio: 0.9, A: todo.WidgetNode{}, B: todo.WidgetNode{ViewID: v.ID}},
		}
	})
}

func TestNumberAggregates(t *testing.T) {
	tests := []struct {
		settings todo.NumberSettings
		want     string
	}{
		{todo.NumberSettings{}, "Count ─╮"},
		{todo.NumberSettings{Aggregate: todo.AggCount}, "3"},
		{todo.NumberSettings{Aggregate: todo.AggSum}, "7.5"},
		{todo.NumberSettings{Aggregate: todo.AggAvg}, "3.75"},
		{todo.NumberSettings{Aggregate: todo.AggMin}, "Minimum of Est ─╮"},
		{todo.NumberSettings{Aggregate: todo.AggMax, Prefix: "~", Suffix: " h"}, "~4.5 h"},
	}
	for _, tt := range tests {
		t.Run(string(tt.settings.Aggregate), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeHours(t, svc, tt.settings, nil)
				h := start(t, svc, 80, 24, tui.WithNumberStyle(todo.NumberPlain))
				h.wantScreen(tt.want, "v view settings")
			})
		})
	}
}

func TestNumberEmpty(t *testing.T) {
	tests := []struct {
		agg  todo.Aggregate
		want string
	}{
		{todo.AggCount, "0"},
		{todo.AggSum, "0"},
		{todo.AggAvg, "–"},
		{todo.AggMin, "–"},
		{todo.AggMax, "–"},
	}
	for _, tt := range tests {
		t.Run(string(tt.agg), func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				c := mustCreateCollection(t, svc, "Work")
				est := mustAddColumn(t, svc, c.ID, "Est", todo.TypeNumber)
				v := mustSaveView(t, svc, todo.View{Name: "Hours", Type: todo.ViewNumber, Collection: c.ID,
					Number: todo.NumberSettings{Aggregate: tt.agg, Column: est.ID, Prefix: "<", Suffix: ">"}})
				mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
				h := start(t, svc, 80, 24, tui.WithNumberStyle(todo.NumberPlain))
				h.wantScreen("<" + tt.want + ">")
			})
		})
	}
}

// A task's own number shows as it was typed; what a Number view works out of
// it is rounded.
func TestNumberRoundsOnlyWhatItCalculates(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, tableRow{title: "Milk", qty: "2.123456789"})
		r, err := svc.QueryView(t.Context(), v.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		qty := r.Columns[slices.IndexFunc(r.Columns, func(c todo.ViewColumn) bool { return c.Name == "Qty" })]
		avg := mustSaveView(t, svc, todo.View{Name: "Average", Type: todo.ViewNumber, Collection: v.Collection,
			Number: todo.NumberSettings{Aggregate: todo.AggAvg, Column: qty.ID, Prefix: "<", Suffix: ">"}})
		canvases, err := svc.ListCanvases(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		c := canvases[0]
		c.Root = todo.Split{Dir: todo.TopBottom, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: avg.ID}}
		mustSaveCanvas(t, svc, c)
		h := start(t, svc, 120, 40, tui.WithNumberStyle(todo.NumberPlain))
		h.wantScreen("2.123456789", "<2.12>")
	})
}

func TestNumberWithoutColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewNumber, Collection: c.ID,
			Number: todo.NumberSettings{Aggregate: todo.AggSum, Prefix: "<", Suffix: ">"}})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24, tui.WithNumberStyle(todo.NumberPlain))
		h.wantScreen("<–>")
	})
}

func TestNumberBigEmpty(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Work")
		v := mustSaveView(t, svc, todo.View{Name: "Hours", Type: todo.ViewNumber, Collection: c.ID,
			Number: todo.NumberSettings{Aggregate: todo.AggAvg}})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24)
		h.wantScreen("██████")
	})
}

func TestNumberFollowsTasks(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeHours(t, svc, todo.NumberSettings{Aggregate: todo.AggSum}, nil)
		h := start(t, svc, 80, 24, tui.WithNumberStyle(todo.NumberPlain))
		h.wantScreen("7.5")
		task := todo.Task{CollectionID: s.work.ID, Title: "Review", Values: map[todo.ColumnID]todo.Value{s.est.ID: todo.Number(2)}}
		if _, err := svc.CreateTask(t.Context(), task, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.wantScreen("9.5")

		// Keys a list would take do nothing here.
		h.press("a", "space", "d")
		h.wantScreen("9.5")
		if n := len(tasks(t, svc, s.view)); n != 4 {
			t.Errorf("after list keys, %d tasks, want 4", n)
		}
	})
}

func TestViewSettingsNumber(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeHours(t, svc, todo.NumberSettings{}, nil)
		h := start(t, svc, 80, 24, tui.WithNumberStyle(todo.NumberPlain))

		// Show as, Name, Collection, the Filter's add row, then Aggregate:
		// sorts would change nothing here.
		h.press("v")
		h.wantScreen("Aggregate   Count", "Title       None", "Prefix      None", "Suffix      None")
		h.noScreen("Column", "Sort")
		h.press("down", "down", "down", "down", "space")
		got := h.view(s.view.ID).Number
		if want := (todo.NumberSettings{Aggregate: todo.AggSum, Column: s.est.ID}); got != want {
			t.Fatalf("after cycling the aggregate, Number = %+v, want %+v (the first Number column chosen)", got, want)
		}
		h.wantScreen("Aggregate   Sum", "Column      Est")
		// ← and → step the aggregate too.
		h.press("right")
		h.wantScreen("Aggregate   Average")
		h.press("left", "left")
		h.wantScreen("Aggregate   Count")
		h.press("l")
		h.wantScreen("Aggregate   Sum", "Column      Est")

		// Title, then a suffix with its leading space kept.
		h.press("down", "down", "enter")
		h.typeText("Hours left")
		h.press("enter", "down", "down", "enter")
		h.typeText(" h")
		h.press("enter")
		got = h.view(s.view.ID).Number
		if got.Title != "Hours left" || got.Suffix != " h" {
			t.Fatalf("after editing, Number = %+v, want title %q and suffix %q", got, "Hours left", " h")
		}
		h.wantScreen(`Title       "Hours left"`, `Suffix      " h"`)
		h.press("esc")
		h.wantScreen("╭─ Hours ─", "Hours left", "7.5 h", "Sum of Est ─╮")

		// Other view types have no Number settings.
		h.press("v", "space")
		h.noScreen("Aggregate")
		h.wantScreen("Sort        + New sort…")
	})
}

func TestNumberStyleOfAView(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeHours(t, svc, todo.NumberSettings{Aggregate: todo.AggSum}, nil)
		h := start(t, svc, 80, 24, tui.WithNumberStyle(todo.NumberPlain))
		const solid, thin = "██████", "╶───╮"
		h.wantScreen("7.5")

		// Style is the last row before Duplicate view and Delete view.
		h.press("v", "end", "up", "up")
		h.wantScreen("Style       default (plain, from Settings)")
		for _, tt := range []struct {
			key   string
			style todo.NumberStyle
			row   string
		}{
			{"space", todo.NumberSolid, "Style       solid"},
			{"right", todo.NumberThin, "Style       thin"},
			{"enter", todo.NumberPlain, "Style       plain"},
			{"right", "", "Style       default"},
			{"left", todo.NumberPlain, "Style       plain"},
			{"left", todo.NumberThin, "Style       thin"},
		} {
			h.press(tt.key)
			if got := h.view(s.view.ID).Number.Style; got != tt.style {
				t.Fatalf("after %s, the view's style = %q, want %q", tt.key, got, tt.style)
			}
			h.wantScreen(tt.row)
		}

		// The view's own style beats the setting.
		h.press("esc")
		h.wantScreen(thin)
		h.noScreen("7.5", solid)
	})
}

func TestViewSettingsNumberWithoutNumberColumn(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Home")
		v := mustSaveView(t, svc, todo.View{Name: "Chores", Type: todo.ViewNumber, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: v.ID}})
		h := start(t, svc, 80, 24)
		h.press("v", "down", "down", "down", "down", "space")
		h.wantScreen("Aggregate   Sum", "Column      None")
		h.press("down", "space")
		h.wantScreen("This view's collection has no Number column")
		h.press("esc")
		h.wantScreen("Sum ─╮")
	})
}
