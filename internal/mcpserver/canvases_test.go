package mcpserver_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

// newViews makes views of one collection, and returns their IDs.
func newViews(t *testing.T, svc todo.Service, names ...string) map[string]todo.ViewID {
	t.Helper()
	c := must(svc.CreateCollection(t.Context(), "Home"))(t)
	ids := map[string]todo.ViewID{}
	for _, n := range names {
		ids[n] = must(svc.SaveView(t.Context(), todo.View{Name: n, Type: todo.ViewChecklist, Collection: c.ID}))(t).ID
	}
	return ids
}

func leftRight(ratio float64, a, b todo.Node) todo.Node {
	return todo.Split{Dir: todo.LeftRight, Ratio: ratio, A: a, B: b}
}

func topBottom(ratio float64, a, b todo.Node) todo.Node {
	return todo.Split{Dir: todo.TopBottom, Ratio: ratio, A: a, B: b}
}

func show(id todo.ViewID) todo.Node { return todo.WidgetNode{ViewID: id} }

// canvasNow returns the canvas called name, as list_canvases gives it.
func (a *assistant) canvasNow(name string) object {
	a.t.Helper()
	for _, c := range list(a.ask("list_canvases", nil), "canvases") {
		if c["name"] == name {
			return c
		}
	}
	a.t.Fatalf("no canvas %q", name)
	return nil
}

// saved returns the layout of the canvas called name as the service has it.
func (a *assistant) saved(name string) todo.Node {
	a.t.Helper()
	for _, c := range must(a.svc.ListCanvases(a.t.Context()))(a.t) {
		if c.Name == name {
			return c.Root
		}
	}
	a.t.Fatalf("no canvas %q", name)
	return nil
}

func (a *assistant) wantRoot(name string, want todo.Node) {
	a.t.Helper()
	if got := a.saved(name); !reflect.DeepEqual(got, want) {
		a.t.Errorf("%s =\n%+v\nwant\n%+v", name, got, want)
	}
}

// editCanvas edits one canvas, which must work, and returns what it is then.
func (a *assistant) editCanvas(name string, e object) object {
	a.t.Helper()
	e["canvas"] = name
	return list(a.ask("edit_canvases", object{"canvases": []object{e}}), "edited")[0]
}

func (a *assistant) canvasFails(name string, e object, want ...string) {
	a.t.Helper()
	e["canvas"] = name
	a.fails("edit_canvases", object{"canvases": []object{e}}, want...)
}

func TestCreateCanvases(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		v := newViews(t, a.svc, "Today", "Groceries", "Errands")
		side := func(parts ...any) object { return object{"left_to_right": parts} }
		above := func(parts ...any) object { return object{"top_to_bottom": parts} }
		view := func(name string, share any) object {
			o := object{"view": name}
			if share != nil {
				o["share"] = share
			}
			return o
		}
		today, groceries, errands := show(v["Today"]), show(v["Groceries"]), show(v["Errands"])
		r := a.ask("create_canvases", object{"canvases": []object{
			{"name": "Example", "layout": side(view("today", 0.67), above(view("Groceries", nil), view("Errands", nil)))},
			{"name": "Thirds", "layout": side(view("Today", nil), view("Groceries", nil), view("Errands", nil))},
			{"name": "Weights", "layout": side(view("Today", 2), view("Groceries", 1), view("Errands", 1))},
			{"name": "Last", "layout": above(view("Today", nil), view("Errands", 0.25))},
			{"name": "One", "layout": object{"view": "Today", "title": "Now"}},
			{"name": "Empty"},
			{"name": "Bare", "layout": nil},
		}})
		if len(list(r, "created")) != 7 || !strings.Contains(r["note"].(string), "Canvas: NAME") {
			t.Fatalf("create_canvases = %v", r)
		}
		for name, want := range map[string]todo.Node{
			"Example": leftRight(0.67, today, topBottom(0.5, groceries, errands)),
			"Thirds":  leftRight(1/3.0, today, leftRight(0.5, groceries, errands)),
			"Weights": leftRight(0.5, today, leftRight(0.5, groceries, errands)),
			"Last":    topBottom(0.75, today, errands),
			"One":     todo.WidgetNode{ViewID: v["Today"], TitleOverride: "Now"},
			"Empty":   todo.WidgetNode{},
			"Bare":    nil,
		} {
			a.wantRoot(name, want)
		}
		wantJSON(t, "Example", list(r, "created")[0], object{"name": "Example", "layout": object{"left_to_right": []object{
			{"widget": 1, "view": "Today", "share": 0.67},
			{"share": 0.33, "top_to_bottom": []object{{"widget": 2, "view": "Groceries"}, {"widget": 3, "view": "Errands"}}}}}})
		wantJSON(t, "Thirds", list(r, "created")[1]["layout"], object{"left_to_right": []object{
			{"widget": 1, "view": "Today"}, {"widget": 2, "view": "Groceries"}, {"widget": 3, "view": "Errands"}}})
		wantJSON(t, "Weights", list(r, "created")[2]["layout"], object{"left_to_right": []object{
			{"widget": 1, "view": "Today", "share": 0.5}, {"widget": 2, "view": "Groceries", "share": 0.25}, {"widget": 3, "view": "Errands", "share": 0.25}}})

		for _, tt := range []struct {
			layout any
			want   []string
		}{
			{view("Nope", nil), []string{`no view called "Nope"`, `"Today", "Groceries", "Errands"`}},
			{side(view("Today", 0.7), view("Errands", 0.3), view("Groceries", nil)), []string{"add up to 1", "leaves nothing"}},
			{side(view("Today", 67), view("Errands", nil)), []string{"add up to 67", "0.67"}},
			{side(view("Today", 0), view("Errands", nil)), []string{"more than 0"}},
			{side(object{"left_to_right": []any{}}, view("Today", nil)), []string{"two or more parts"}},
			{side(object{"widget": 3}, view("Today", nil)), []string{"no view and no parts", `{"view":null}`}},
			{side(object{"share": 0.5}, view("Today", nil)), []string{"no view and no parts"}},
			{side(object{"veiw": "Today"}, view("Today", nil)), []string{"veiw", "can't be read"}},
			{side("Today", "Errands"), []string{"object"}},
			{object{"left_to_right": []object{view("Today", nil)}, "top_to_bottom": []object{view("Today", nil)}}, []string{"both"}},
			{object{"left_to_right": []object{view("Today", nil)}, "view": "Today"}, []string{"put the widget among the parts"}},
			{view("Today", 0.5), []string{"share"}},
		} {
			a.fails("create_canvases", object{"canvases": []object{{"name": "X", "layout": tt.layout}}}, tt.want...)
		}
		a.fails("create_canvases", object{"canvases": []object{{"name": "example"}}}, "already exists")
		if n := len(must(a.svc.ListCanvases(t.Context()))(t)); n != 7 {
			t.Errorf("%d canvases, want 7", n)
		}
	})
}

// TestMisreadLayout checks that a mistake inside a layout is told in the
// tools' own words: where it is, and what belongs there.
func TestMisreadLayout(t *testing.T) {
	a := connect(t, localService(t), "")
	newViews(t, a.svc, "Today")
	a.ask("create_canvases", object{"canvases": []object{{"name": "Main"}}})
	in := func(part any) object { return object{"left_to_right": []any{object{"view": "Today"}, part}} }
	const at = "part 2 of left_to_right"
	for name, tt := range map[string]struct {
		layout object
		want   string
	}{
		"view":         {in(object{"view": 5}), "view of " + at + " must be text, the name of a view, or null"},
		"title":        {in(object{"title": []int{1}}), "title of " + at + " must be text"},
		"share":        {in(object{"view": "Today", "share": "wide"}), "share of " + at + " must be a number"},
		"widget":       {in(object{"widget": "Today"}), "widget of " + at + " must be a whole number"},
		"half widget":  {in(object{"widget": 1.5}), "widget of " + at + " must be a whole number"},
		"trashed_view": {in(object{"trashed_view": true}), "trashed_view of " + at + " must be a whole number"},
		"list":         {in(object{"top_to_bottom": object{"view": "Today"}}), "top_to_bottom of " + at + " must be a list of parts"},
		"part":         {in(object{"top_to_bottom": []any{"Today"}}), "part 1 of top_to_bottom in " + at + " must be an object"},
		"deep":         {in(object{"top_to_bottom": []any{in(object{"share": true})}}), "share of " + at + " in part 1 of top_to_bottom in " + at + " must be a number"},
		"unknown key":  {in(object{"veiw": "Today"}), at + ` has "veiw", which isn't a key it can have. Those are view, left_to_right, top_to_bottom, share, title, widget, trashed_view.`},
		"deep unknown": {in(object{"top_to_bottom": []any{object{"a/b": 1}}}), "part 1 of top_to_bottom in " + at + ` has "a/b"`},
	} {
		for tool, entry := range map[string]object{
			"create_canvases": {"name": "X", "layout": tt.layout},
			"edit_canvases":   {"canvas": "Main", "layout": tt.layout},
		} {
			args := object{"canvases": []object{entry}}
			a.fails(tool, args, "layout can't be read: "+tt.want, `Each part of it is a widget, such as {"view":"Today"}`)
			text, _ := a.call(tool, args)
			for _, bad := range []string{"Go", "json:", "jsontext", "unmarshal", "float64", "int", "mcpserver", "todo."} {
				if strings.Contains(text, bad) {
					t.Errorf("%s, %s: %s, want it without %q", tool, name, text, bad)
				}
			}
		}
	}
}

// TestLayoutRoundTrip sends layouts of every shape back as they are given,
// to a new canvas and to their own: nothing may change, to the last digit.
func TestLayoutRoundTrip(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		v := newViews(t, a.svc, "A", "B", "Gone")
		rnd := rand.New(rand.NewPCG(1, 2))
		ratio := func() float64 {
			switch rnd.IntN(8) {
			case 0: // what no app makes
				return rnd.Float64()*0.998 + 0.001
			case 1, 2, 3: // a dragged divider
				size := 20 + rnd.IntN(400)
				return min(max(float64(1+rnd.IntN(size-1))/float64(size), 0.05), 0.95)
			}
			return float64(5+5*rnd.IntN(19)) / 100
		}
		widgets := []todo.WidgetNode{{ViewID: v["A"]}, {ViewID: v["B"]}, {}, {ViewID: v["Gone"]},
			{ViewID: v["Gone"], TitleOverride: "Was here"}, {ViewID: v["A"], TitleOverride: "Mine"}}
		var tree func(depth int) todo.Node
		tree = func(depth int) todo.Node {
			if depth == 0 || rnd.IntN(4) == 0 {
				return widgets[rnd.IntN(len(widgets))]
			}
			dir := []todo.Dir{todo.LeftRight, todo.TopBottom}[rnd.IntN(2)]
			return todo.Split{Dir: dir, Ratio: ratio(), A: tree(depth - 1), B: tree(depth - 1)}
		}
		roots := []todo.Node{nil,
			leftRight(1e-9, show(v["A"]), leftRight(1-1e-9, show(v["B"]), show(v["A"]))),
			leftRight(37.0/79, show(v["A"]), leftRight(0.35, show(v["B"]), leftRight(11.0/61, show(v["A"]), todo.WidgetNode{})))}
		for range 40 {
			roots = append(roots, tree(5))
		}
		for i, root := range roots {
			must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: fmt.Sprint("C", i), Root: root}))(t)
		}
		if err := a.svc.DeleteView(ctx, v["Gone"]); err != nil {
			t.Fatal(err)
		}
		given := list(a.ask("list_canvases", nil), "canvases")
		if parts := given[2]["layout"].(object)["left_to_right"].([]any); len(parts) != 4 {
			t.Errorf("dragged dividers give %d parts in a row, want 4: %v", len(parts), parts)
		}
		var edits, copies []object
		for _, c := range given {
			edits = append(edits, object{"canvas": c["name"], "layout": c["layout"]})
			copies = append(copies, object{"name": "Copy of " + c["name"].(string), "layout": c["layout"]})
		}
		edited := list(a.ask("edit_canvases", object{"canvases": edits}), "edited")
		copied := list(a.ask("create_canvases", object{"canvases": copies}), "created")
		if len(edited) != len(roots) || len(copied) != len(roots) {
			t.Fatalf("%d edited and %d copied, want %d", len(edited), len(copied), len(roots))
		}
		for i, c := range given {
			if edited[i]["unchanged"] != true || edited[i]["layout_before"] != nil {
				t.Errorf("%s sent back = %v, want it unchanged", c["name"], edited[i])
			}
			wantJSON(t, c["name"].(string)+" copied", copied[i]["layout"], c["layout"])
		}

		// Restored, the view is in every widget it was in, copies included.
		a.ask("restore_from_trash", object{"items": []object{trash("view", v["Gone"])}})
		for i, c := range must(a.svc.ListCanvases(ctx))(t) {
			if want := roots[i%len(roots)]; !reflect.DeepEqual(c.Root, want) {
				t.Errorf("%s =\n%+v\nwant\n%+v", c.Name, c.Root, want)
			}
		}
	})
}

func TestEditWidgets(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		v := newViews(t, a.svc, "A", "B", "C", "D")
		va, vb, vc, vd := show(v["A"]), show(v["B"]), show(v["C"]), show(v["D"])
		none := todo.WidgetNode{}
		// A dragged divider's ratio, which edits elsewhere must keep.
		const dragged = 37.0 / 79
		row := leftRight(dragged, va, leftRight(0.35, vb, vc))
		for i, tt := range []struct {
			name   string
			root   todo.Node
			change []object
			want   todo.Node
		}{
			{"width", leftRight(0.5, va, vb), []object{{"widget": "a", "width": 0.67}}, leftRight(0.67, va, vb)},
			{"width of the second", leftRight(0.5, va, vb), []object{{"widget": "B", "width": 0.25}}, leftRight(0.75, va, vb)},
			{"width of the column around", leftRight(0.5, va, topBottom(dragged, vb, vc)), []object{{"widget": "C", "width": 0.4}}, leftRight(0.6, va, topBottom(dragged, vb, vc))},
			{"height inside", leftRight(dragged, va, topBottom(0.5, vb, vc)), []object{{"widget": "C", "height": 0.2}}, leftRight(dragged, va, topBottom(0.8, vb, vc))},
			{"width and height", leftRight(0.5, va, topBottom(0.5, vb, vc)), []object{{"widget": "B", "width": 0.3, "height": 0.1}}, leftRight(0.7, va, topBottom(0.1, vb, vc))},
			{"width among three", leftRight(1/3.0, va, leftRight(0.5, vb, vc)), []object{{"widget": "B", "width": 0.5}}, leftRight(0.25, va, leftRight(2/3.0, vb, vc))},
			{"the width it has", row, []object{{"widget": "A", "width": dragged}}, row},
			{"add on each side", va, []object{{"widget": "A", "add": object{"side": "right", "view": "B", "share": 0.3}}, {"widget": "A", "add": object{"side": "above", "view": "C", "title": "Up", "share": 0.2}}},
				leftRight(0.7, topBottom(0.2, todo.WidgetNode{ViewID: v["C"], TitleOverride: "Up"}, va), vb)},
			{"add an empty one", row, []object{{"widget": "B", "add": object{"side": "left"}}}, leftRight(dragged, va, leftRight(0.35, leftRight(0.5, none, vb), vc))},
			{"add below", row, []object{{"widget": 3, "add": object{"side": "below", "view": "D"}}}, leftRight(dragged, va, leftRight(0.35, vb, topBottom(0.5, vc, vd)))},
			{"close the first", row, []object{{"widget": "A", "close": true}}, leftRight(0.35, vb, vc)},
			{"close the middle one", row, []object{{"widget": "B", "close": true}}, leftRight(dragged, va, vc)},
			{"close the last", row, []object{{"widget": "C", "close": true}}, leftRight(dragged, va, vb)},
			{"close every one", leftRight(0.5, va, va), []object{{"widget": 1, "close": true}, {"widget": 2, "close": true}}, nil},
			{"numbers stay", row, []object{{"widget": 1, "close": true}, {"widget": 2, "view": "D"}, {"widget": "3", "title": "Sea"}}, leftRight(0.35, vd, todo.WidgetNode{ViewID: v["C"], TitleOverride: "Sea"})},
			{"swap", row, []object{{"widget": "A", "swap_with": "C"}, {"widget": "A", "title": "Ay"}}, leftRight(dragged, vc, leftRight(0.35, vb, todo.WidgetNode{ViewID: v["A"], TitleOverride: "Ay"}))},
			{"by title", leftRight(0.5, todo.WidgetNode{ViewID: v["A"], TitleOverride: "Mine"}, va), []object{{"widget": "mine", "title": nil}}, leftRight(0.5, va, va)},
			{"empty one", leftRight(dragged, va, vb), []object{{"widget": "B", "view": nil}}, leftRight(dragged, va, none)},
			{"another view drops the title", todo.WidgetNode{ViewID: v["A"], TitleOverride: "Mine"}, []object{{"widget": 1, "view": "B"}}, vb},
			{"another view with a title", todo.WidgetNode{ViewID: v["A"], TitleOverride: "Mine"}, []object{{"widget": 1, "view": "B", "title": "Bee"}}, todo.WidgetNode{ViewID: v["B"], TitleOverride: "Bee"}},
		} {
			name := fmt.Sprint(i, " ", tt.name)
			must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: name, Root: tt.root}))(t)
			a.canvasNow(name)
			got := a.editCanvas(name, object{"widgets": tt.change})
			a.wantRoot(name, tt.want)
			wantJSON(t, name, got["layout"], a.canvasNow(name)["layout"])
			if (got["unchanged"] == true) != reflect.DeepEqual(tt.root, tt.want) {
				t.Errorf("%s: unchanged = %v", name, got["unchanged"])
			}
		}

		main := todo.Canvas{Name: "Main", Root: leftRight(0.5, va, leftRight(0.5, todo.WidgetNode{ViewID: v["A"], TitleOverride: "Mine"}, none))}
		must(a.svc.SaveCanvas(ctx, main))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Bare"}))(t)
		a.ask("list_canvases", nil)
		for _, tt := range []struct {
			change object
			want   []string
		}{
			{object{"widget": "A", "close": true}, []string{`several widgets show "A"`, `1 "A", 2 "Mine" (showing "A"), 3 (empty)`}},
			{object{"widget": "B", "close": true}, []string{`no widget "B"`, "3 (empty)"}},
			{object{"widget": 4, "close": true}, []string{"no widget 4", "3 (empty)"}},
			{object{"widget": 0, "close": true}, []string{"no widget 0"}},
			{object{"widget": 1}, []string{"nothing to change"}},
			{object{"widget": 1, "view": "Nope"}, []string{`no view called "Nope"`, `"D"`}},
			{object{"widget": 1, "height": 0.5}, []string{"as high as the canvas"}},
			{object{"widget": 1, "width": 1}, []string{"width"}},
			{object{"widget": 1, "close": true, "title": "x"}, []string{"go alone"}},
			{object{"widget": 1, "swap_with": 2, "width": 0.4}, []string{"go alone"}},
			{object{"widget": 1, "swap_with": "Nope"}, []string{`no widget "Nope"`}},
			{object{"widget": 1, "add": object{"side": "under"}}, []string{"side"}},
		} {
			a.canvasFails("Main", object{"widgets": []object{{"widget": 3, "view": "B"}, tt.change}}, tt.want...)
		}
		a.canvasFails("Main", object{"widgets": []object{{"widget": 1, "close": true}, {"widget": 1, "title": "x"}}}, "closed earlier", "Nothing was changed")
		a.canvasFails("Main", object{}, "nothing to change")
		a.canvasFails("Main", object{"layout": nil, "widgets": []object{{"widget": 1, "close": true}}}, "either widgets or layout")
		a.canvasFails("Bare", object{"widgets": []object{{"widget": 1, "view": "A"}}}, "no widgets", "send layout")
		a.canvasFails("Nope", object{"name": "x"}, `no canvas called "Nope"`, `"Main", "Bare"`)
		a.canvasFails("Main", object{"name": "bare"}, "already exists")
		a.wantRoot("Main", main.Root)

		r := a.ask("edit_canvases", object{"canvases": []object{{"canvas": "main", "name": "Start"}, {"canvas": "start", "widgets": []object{{"widget": 1, "close": true}}}, {"canvas": "Bare", "name": "Bare"}}})
		if len(list(r, "edited")) != 2 || list(r, "edited")[0]["name"] != "Start" || list(r, "edited")[1]["unchanged"] != true || !strings.Contains(list(r, "failed")[0]["error"].(string), "twice") {
			t.Errorf("edit_canvases = %v", r)
		}
		a.wantRoot("Start", main.Root)
	})
}

// TestReplaceLayout checks that a whole new layout can be taken back.
func TestReplaceLayout(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		v := newViews(t, a.svc, "A", "B")
		was := leftRight(0.3, show(v["A"]), todo.WidgetNode{ViewID: v["B"], TitleOverride: "Bee"})
		must(a.svc.SaveCanvas(t.Context(), todo.Canvas{Name: "Main", Root: was}))(t)
		r := a.editCanvas("Main", object{"name": "Home", "layout": object{"top_to_bottom": []object{{"view": "B"}, {"view": "B"}, {"view": nil}}}})
		a.wantRoot("Home", topBottom(1/3.0, show(v["B"]), topBottom(0.5, show(v["B"]), todo.WidgetNode{})))
		if r["warning"] != nil {
			t.Errorf("warning = %v", r["warning"])
		}
		a.editCanvas("Home", object{"layout": r["layout_before"]})
		a.wantRoot("Home", was)
		a.editCanvas("Home", object{"layout": nil})
		a.wantRoot("Home", nil)
	})
}

// TestEditsKeepTrashedLinks checks that an emptied widget shows its view
// again once that is restored, whatever was done to the rest (ADR 0010).
func TestEditsKeepTrashedLinks(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		v := newViews(t, a.svc, "A", "B", "Gone")
		gone := todo.WidgetNode{ViewID: v["Gone"], TitleOverride: "Mine"}
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Main", Root: leftRight(0.5, show(v["A"]), topBottom(0.5, show(v["B"]), gone))}))(t)
		if err := a.svc.DeleteView(ctx, v["Gone"]); err != nil {
			t.Fatal(err)
		}
		layout := a.canvasNow("Main")["layout"]
		wantJSON(t, "Main", layout, object{"left_to_right": []object{{"widget": 1, "view": "A"},
			{"top_to_bottom": []object{{"widget": 2, "view": "B"}, {"widget": 3, "view": nil, "title": "Mine", "trashed_view": v["Gone"]}}}}})
		for _, e := range []object{
			{"widgets": []object{{"widget": 3, "height": 0.4}, {"widget": "A", "width": 0.6}}},
			{"widgets": []object{{"widget": 3, "add": object{"side": "right", "view": "A"}}}},
			{"widgets": []object{{"widget": 4, "close": true}, {"widget": "B", "swap_with": 3}}},
			{"widgets": []object{{"widget": 2, "view": nil}}},
			{"name": "Home"},
		} {
			a.editCanvas("Main", e)
		}
		// Left out of a layout but for its number, it is still that widget.
		a.editCanvas("Home", object{"layout": object{"left_to_right": []object{{"widget": 2, "view": nil}, {"widget": 1, "view": "A"}, {"view": nil}}}})
		a.ask("restore_from_trash", object{"items": []object{trash("view", v["Gone"])}})
		a.wantRoot("Home", leftRight(1/3.0, gone, leftRight(0.5, show(v["A"]), todo.WidgetNode{})))

		// Filled, it is another's; left out of a layout, it is gone.
		a.ask("delete_views", object{"views": []string{"Gone"}})
		r := a.editCanvas("Home", object{"layout": object{"view": "A"}})
		if w, _ := r["warning"].(string); !strings.Contains(w, fmt.Sprintf("trashed_view %d ", v["Gone"])) {
			t.Errorf("warning = %q", w)
		}
		a.editCanvas("Home", object{"layout": r["layout_before"]})
		a.editCanvas("Home", object{"widgets": []object{{"widget": 1, "view": "B"}}})
		a.ask("restore_from_trash", object{"items": []object{trash("view", v["Gone"])}})
		a.wantRoot("Home", leftRight(1/3.0, show(v["B"]), leftRight(0.5, show(v["A"]), todo.WidgetNode{})))
	})
}

func TestDeleteCanvases(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		v := newViews(t, a.svc, "A")
		one := must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "One", Root: show(v["A"])}))(t)
		must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Two", Root: show(v["A"])}))(t)
		r := a.ask("delete_canvases", object{"canvases": []string{"one", "Nope"}})
		wantJSON(t, "moved", r["moved_to_trash"], []object{{"kind": "canvas", "id": one.ID, "name": "One", "deleted": "2026-12-15T10:00", "days_left": 30}})
		if len(list(r, "failed")) != 1 || !strings.Contains(r["note"].(string), "another canvas") {
			t.Errorf("delete_canvases = %v", r)
		}
		if r = a.ask("delete_canvases", object{"canvases": []string{"Two"}}); !strings.Contains(r["note"].(string), "called Main") {
			t.Errorf("the last one: %v", r)
		}
		a.ask("restore_from_trash", object{"items": []object{trash("canvas", one.ID)}})
		a.wantRoot("One", show(v["A"]))
	})
}

// TestCanvasChangedByUser has the user rearrange a canvas after the
// assistant has seen it.
func TestCanvasChangedByUser(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		ctx := t.Context()
		v := newViews(t, a.svc, "A", "B")
		c := must(a.svc.SaveCanvas(ctx, todo.Canvas{Name: "Main", Root: leftRight(0.5, show(v["A"]), show(v["B"]))}))(t)
		closeSecond := object{"widgets": []object{{"widget": 2, "close": true}}}
		a.canvasFails("Main", closeSecond, "haven't seen", `"widget":2`)

		// A split moves the numbers on; names still say which is which.
		c.Root = leftRight(0.5, topBottom(0.5, show(v["A"]), todo.WidgetNode{}), show(v["B"]))
		c = must(a.svc.SaveCanvas(ctx, c))(t)
		a.canvasFails("Main", closeSecond, "has changed since", `"widget":3`, "nothing was changed")
		a.wantRoot("Main", c.Root)
		a.editCanvas("Main", closeSecond) // now knowing what it is
		a.wantRoot("Main", leftRight(0.5, show(v["A"]), show(v["B"])))

		// A dragged divider moves no number, but a whole layout would undo it.
		layout := a.canvasNow("Main")["layout"]
		c.Root = leftRight(0.8, show(v["A"]), show(v["B"]))
		must(a.svc.SaveCanvas(ctx, c))(t)
		a.canvasFails("Main", object{"layout": layout}, "has changed since", `"share":0.8`)
		a.wantRoot("Main", c.Root)
		a.editCanvas("Main", object{"layout": layout})
		must(a.svc.SaveCanvas(ctx, c))(t)
		a.editCanvas("Main", object{"widgets": []object{{"widget": 1, "title": "Ay"}}})
		a.wantRoot("Main", leftRight(0.8, todo.WidgetNode{ViewID: v["A"], TitleOverride: "Ay"}, show(v["B"])))
	})
}

// TestParallelCanvasEdits has an assistant change one canvas in calls that
// run side by side: none may undo another.
func TestParallelCanvasEdits(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		names := []string{"A", "B", "C", "D", "E", "F"}
		v := newViews(t, a.svc, names...)
		root, want := show(v["A"]), todo.Node(todo.WidgetNode{ViewID: v["A"], TitleOverride: "My A"})
		for _, n := range names[1:] {
			root = leftRight(0.5, root, show(v[n]))
			want = leftRight(0.5, want, todo.WidgetNode{ViewID: v[n], TitleOverride: "My " + n})
		}
		must(a.svc.SaveCanvas(t.Context(), todo.Canvas{Name: "Main", Root: root}))(t)
		var wg sync.WaitGroup
		for _, n := range names {
			wg.Go(func() {
				if text, isError := a.call("edit_canvases", object{"canvases": []object{{"canvas": "Main", "widgets": []object{{"widget": n, "title": "My " + n}}}}}); isError {
					t.Error(text)
				}
			})
		}
		wg.Wait()
		a.wantRoot("Main", want)
	})
}

func TestMoveCanvases(t *testing.T) {
	everywhere(t, func(t *testing.T, a *assistant) {
		a.ask("create_canvases", object{"canvases": []object{{"name": "A"}, {"name": "B"}, {"name": "C"}, {"name": "D"}}})
		order := func(want string) {
			t.Helper()
			var names []string
			for _, c := range list(a.ask("list_canvases", nil), "canvases") {
				names = append(names, c["name"].(string))
			}
			if got := strings.Join(names, " "); got != want {
				t.Errorf("list_canvases has them in the order %s, want %s", got, want)
			}
		}
		order("A B C D")

		a.editCanvas("D", object{"before": "a"})
		order("D A B C")
		a.editCanvas("D", object{"before": nil})
		order("A B C D")
		if r := a.editCanvas("B", object{"before": "C"}); r["unchanged"] != true {
			t.Errorf("moving a canvas to where it is: %v, want it unchanged", r)
		}
		if r := a.editCanvas("D", object{"before": nil}); r["unchanged"] != true {
			t.Errorf("moving the last canvas to the end: %v, want it unchanged", r)
		}

		// The whole order in one call, as the description says.
		a.ask("edit_canvases", object{"canvases": []object{
			{"canvas": "C", "before": nil}, {"canvas": "A", "before": nil}, {"canvas": "D", "before": nil}, {"canvas": "B", "before": nil}}})
		order("C A D B")

		// Along with other changes, which aren't made if it can't be moved.
		if r := a.editCanvas("B", object{"name": "Bee", "before": "A"}); r["name"] != "Bee" || r["unchanged"] != nil {
			t.Errorf("renaming and moving: %v", r)
		}
		order("C Bee A D")
		a.canvasFails("Bee", object{"name": "X", "before": "Nope"}, `no canvas called "Nope"`, "Nothing was changed")
		a.ask("delete_canvases", object{"canvases": []string{"D"}})
		a.canvasFails("Bee", object{"name": "X", "before": "D"}, "Trash", "Nothing was changed")
		order("C Bee A")
	})
}

// busyCanvases is a service that another client changes just before a
// canvas is read to be changed, and whose saves of canvases from number at
// on fail with err.
type busyCanvases struct {
	todo.Service
	before    func()
	at, saves int
	err       error
}

func (b *busyCanvases) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	if b.before != nil {
		b.before()
	}
	return b.Service.GetCanvas(ctx, id)
}

func (b *busyCanvases) SaveCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	if b.saves++; b.at > 0 && b.saves >= b.at {
		return todo.Canvas{}, b.err
	}
	return b.Service.SaveCanvas(ctx, c)
}

func TestCanvasChangedElsewhere(t *testing.T) {
	svc := &busyCanvases{Service: localService(t)}
	a := connect(t, svc, "")
	v := newViews(t, svc, "A", "B")
	c := must(svc.SaveCanvas(t.Context(), todo.Canvas{Name: "Main", Root: leftRight(0.5, show(v["A"]), show(v["B"]))}))(t)
	a.ask("list_canvases", nil)
	theirs := c
	theirs.Root = leftRight(0.7, show(v["A"]), show(v["B"]))
	svc.before = func() { must(svc.Service.SaveCanvas(t.Context(), theirs))(t) }
	a.editCanvas("Main", object{"widgets": []object{{"widget": "B", "title": "Bee"}}})
	a.wantRoot("Main", leftRight(0.7, show(v["A"]), todo.WidgetNode{ViewID: v["B"], TitleOverride: "Bee"}))
	svc.before = func() { _ = svc.Service.DeleteCanvas(t.Context(), c.ID) }
	a.canvasFails("Main", object{"name": "Home"}, "is in the Trash and can be restored from there")

	svc.before, svc.at, svc.saves = nil, 2, 0
	svc.err = fmt.Errorf("%w (%w)", todo.ErrUnreachable, todo.ErrMaybeSaved)
	r := a.ask("create_canvases", object{"canvases": []object{{"name": "X"}, {"name": "Y"}, {"name": "Z"}}})
	wantJSON(t, "may_have_been_saved", r["may_have_been_saved"], []string{"Y"})
	wantJSON(t, "not_tried", r["not_tried"], []string{"Z"})
	if !strings.Contains(r["note"].(string), "list_canvases") || svc.saves != 2 {
		t.Errorf("create_canvases = %v after %d saves", r, svc.saves)
	}
	svc.err = errors.New("no more room")
	a.canvasFails("X", object{"name": "W"}, "no more room")
}
