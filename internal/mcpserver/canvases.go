package mcpserver

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addCanvasTools() {
	addTool(s, tool{
		name: "list_canvases", title: "List canvases", effect: reads,
		description: "Lists the canvases, the screens of the user's app, in the order of their tabs, and how the widgets on each are laid out, in the form create_canvases and edit_canvases take. " +
			"left_to_right has parts side by side and top_to_bottom parts one above another, each with its share of the space unless all are equal. Every widget has a number and shows a view; one with view null is empty, and trashed_view is then the ID of a deleted view it shows again once that is restored.",
	}, s.listCanvases)
	addTool(s, tool{
		name: "create_canvases", title: "Create canvases", effect: adds,
		description: `Creates canvases: screens of the app, each a tab, after those there are, showing saved views in widgets. ` +
			`Example, Today on the left, two thirds wide, with Groceries above Errands on the right: {"canvases":[{"name":"Home","layout":{"left_to_right":[{"view":"Today","share":0.67},{"top_to_bottom":[{"view":"Groceries"},{"view":"Errands"}]}]}}]}. ` +
			`The views must exist: create_views makes them. One view can be on any number of canvases. A terminal has room for some two or three widgets side by side and three above each other; number views need little. ` + severalNote,
		refine: func(sc *jsonschema.Schema) { several(sc.Properties["canvases"]) },
	}, s.createCanvases)
	addTool(s, tool{
		name: "edit_canvases", title: "Edit canvases", effect: replaces,
		description: `Changes canvases: the name, the place among the tabs, single widgets, or the whole layout. With widgets, only the widgets named change, and sizes next to them. ` +
			`Example: {"canvases":[{"canvas":"Home","widgets":[{"widget":"Today","width":0.5},{"widget":3,"view":"Errands"},{"widget":"Groceries","add":{"side":"below","view":"Books"}}]}]}. ` +
			`To rearrange more, or to fill a canvas with no widgets, send layout, all of it, as create_canvases takes it: what it leaves out is closed, and the reply gives the layout there was. ` +
			`before moves a canvas in front of another; to set the whole order, name every canvas in that order, each with before null, as they are moved to the end one after the other. ` +
			`Views are kept whatever happens to their widgets. Put all changes to one canvas in one call. ` + severalNote,
		refine: func(sc *jsonschema.Schema) {
			canvas := several(sc.Properties["canvases"]).Items
			canvas.Properties["layout"] = layoutSchema(true)
			change := several(canvas.Properties["widgets"]).Items
			for _, size := range []string{"width", "height"} {
				change.Properties[size].ExclusiveMinimum, change.Properties[size].ExclusiveMaximum = new(0.0), new(1.0)
			}
			add := change.Properties["add"].Properties
			add["side"].Enum = enum(slices.Sorted(maps.Keys(sides)))
			add["share"].ExclusiveMinimum, add["share"].ExclusiveMaximum = new(0.0), new(1.0)
		},
	}, s.editCanvases)
	addTool(s, tool{
		name: "delete_canvases", title: "Delete canvases", effect: replaces,
		description: "Moves canvases to the Trash, from where restore_from_trash brings them back for 30 days. The views on them, and their tasks, stay. " + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["canvases"]) },
	}, s.deleteCanvases)
}

// canvasSchemas are the schemas of the argument types of canvases.
func canvasSchemas() map[reflect.Type]*jsonschema.Schema {
	return map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[layoutArg](): layoutSchema(false),
		reflect.TypeFor[widgetRef](): {Types: []string{"string", "integer"}},
	}
}

// layoutSchema describes a [layoutArg], or only names what it can have if
// brief is set. A part's own parts are read, and what is wrong with them
// said, by [layoutArg.tile]: not every assistant's app knows a schema that
// refers to itself.
func layoutSchema(brief bool) *jsonschema.Schema {
	one := jsonschema.Schema{Type: "object"}
	parts := func(text string) *jsonschema.Schema {
		return &jsonschema.Schema{Type: "array", Items: one.CloneSchemas(), Description: text}
	}
	sc := &jsonschema.Schema{
		Types: []string{"object", "null"},
		Properties: map[string]*jsonschema.Schema{
			"view": {Types: []string{"string", "null"}, Description: "for a widget: the name of the view it shows, or null for an empty one"},
			"left_to_right": parts("in place of view: the parts side by side, each a widget, or an object with left_to_right or top_to_bottom of its own. " +
				"Its share, such as 0.67, is its part of the whole width; parts without one divide the rest equally"),
			"top_to_bottom": parts("the same, for parts one above another, with shares of the height"),
			"title":         {Type: "string", Description: "for a widget: shown in place of the view's name; rarely needed"},
			"widget":        {Type: "integer", Description: "a widget's number, as list_canvases gives it; not needed"},
			"trashed_view":  {Type: "integer", Description: "for an empty widget: as list_canvases gives it, to be sent back unchanged"},
		},
		PropertyOrder:        []string{"view", "left_to_right", "top_to_bottom", "title", "widget", "trashed_view"},
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
		Description:          "what is on it: a widget, or parts. Left out, one empty widget",
	}
	if brief {
		for _, p := range sc.Properties {
			p.Description = ""
		}
		sc.Description = `the whole new layout, as create_canvases takes it, such as {"left_to_right":[{"view":"Today","share":0.67},{"top_to_bottom":[{"view":"Groceries"},{"view":"Errands"}]}]}; null for no widgets`
	}
	return sc
}

// seenLayouts are the canvases' layouts as the assistant was last given
// them. The user can rearrange a canvas at any time, after which the number
// of a widget is another's, and a whole layout would undo what they did.
type seenLayouts struct {
	mu   sync.Mutex
	last map[todo.CanvasID]todo.Node
}

// give records that the assistant is given c's layout.
func (l *seenLayouts) give(c todo.Canvas) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[todo.CanvasID]todo.Node{}
	}
	l.last[c.ID] = c.Root
}

// was returns c's layout as it was last given, if it has been.
func (l *seenLayouts) was(c todo.Canvas) (todo.Node, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, ok := l.last[c.ID]
	return n, ok
}

// showing returns n with each emptied widget showing its view again: a
// layout is no other for a view that was deleted or restored.
func showing(n todo.Node) todo.Node {
	n, _ = todo.MapWidgets(n, func(w todo.WidgetNode) todo.WidgetNode {
		return todo.WidgetNode{ViewID: cmp.Or(w.ViewID, w.Trashed), TitleOverride: w.TitleOverride}
	})
	return n
}

// shownBy returns the views n's widgets show, in order.
func shownBy(n todo.Node) []todo.ViewID {
	var out []todo.ViewID
	for _, w := range tileOf(showing(n)).widgets() {
		out = append(out, w.w.ViewID)
	}
	return out
}

// A canvasResult is a canvas in the form [newCanvas] and [canvasEdit] take.
type canvasResult struct {
	Name   string `json:"name"`
	Locked bool   `json:"locked,omitzero"`
	// Layout is null for a canvas with no widgets.
	Layout *layoutPart `json:"layout"`
}

// canvasResult returns c as the assistant is given it, with views' names.
func (s *server) canvasResult(c todo.Canvas, views []todo.View) canvasResult {
	s.seen.give(c)
	return canvasResult{c.Name, c.Locked, tileOf(c.Root).layout(namesOf(views))}
}

func namesOf(views []todo.View) map[todo.ViewID]string {
	names := map[todo.ViewID]string{}
	for _, v := range views {
		names[v.ID] = v.Name
	}
	return names
}

func (s *server) listCanvases(ctx context.Context, _ noArgs) (any, error) {
	canvases, err := s.svc.ListCanvases(ctx)
	if err != nil {
		return nil, err
	}
	views, err := s.svc.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	out := []canvasResult{}
	for _, c := range canvases {
		out = append(out, s.canvasResult(c, views))
	}
	return struct {
		Canvases []canvasResult `json:"canvases"`
	}{out}, nil
}

// canvas returns the canvas called name, and whether it is the only one.
func (s *server) canvas(ctx context.Context, name string) (c todo.Canvas, only bool, err error) {
	all, err := s.svc.ListCanvases(ctx)
	if err != nil {
		return todo.Canvas{}, false, err
	}
	c, err = byName("canvas", "", name, all, func(c todo.Canvas) string { return c.Name })
	return c, len(all) == 1, s.orInTrash(ctx, err)
}

type newCanvas struct {
	Name   string    `json:"name" jsonschema:"its name, which no other canvas has"`
	Locked bool      `json:"locked,omitzero" jsonschema:"ignored: a new canvas isn't locked"`
	Layout layoutArg `json:"layout,omitzero"`
}

type createCanvasesArgs struct {
	Canvases []newCanvas `json:"canvases"`
}

func (s *server) createCanvases(ctx context.Context, in createCanvasesArgs) (any, error) {
	b, err := each(ctx, "created", in.Canvases, func(a newCanvas) any { return a.Name }, func(a newCanvas) (any, error) {
		views, err := s.svc.ListViews(ctx)
		if err != nil {
			return nil, err
		}
		// As a canvas the app creates.
		c := todo.Canvas{Name: a.Name, Root: todo.WidgetNode{}}
		if a.Layout.set {
			t, err := a.Layout.tile(views, nil)
			if err != nil {
				return nil, s.orInTrash(ctx, err)
			}
			c.Root = t.node()
		}
		if c, err = s.svc.SaveCanvas(ctx, c); err != nil {
			return nil, err
		}
		return s.canvasResult(c, views), nil
	})
	if err == nil && len(b.done) > 0 {
		b.warn(`The app shows a tab for each, and stays on the canvas it is on: the user opens another by its tab, or with "Canvas: NAME" in the command palette.`)
	}
	return b, err
}

// A widgetRef names a widget of a canvas by what it shows or its number.
type widgetRef struct {
	name string
	n    int
}

// UnmarshalJSON reads a string or a number.
func (r *widgetRef) UnmarshalJSON(b []byte) error {
	*r = widgetRef{}
	if jsontext.Value(b).Kind() == jsontext.KindString {
		return json.Unmarshal(b, &r.name)
	}
	return json.Unmarshal(b, &r.n)
}

// sides are the sides of a widget another can be added on, with the split
// each takes and whether the new widget comes first.
var sides = map[string]struct {
	dir   todo.Dir
	first bool
}{"left": {todo.LeftRight, true}, "right": {todo.LeftRight, false}, "above": {todo.TopBottom, true}, "below": {todo.TopBottom, false}}

type addedWidget struct {
	Side  string       `json:"side"`
	View  part[string] `json:"view,omitzero" jsonschema:"the view it shows; left out, it is empty"`
	Title string       `json:"title,omitzero"`
	Share float64      `json:"share,omitzero" jsonschema:"the part of the widget's space it takes; half if left out"`
}

// A widgetChange is what to change of one widget.
type widgetChange struct {
	Widget widgetRef    `json:"widget" jsonschema:"the widget: the name of the view it shows, its title, or its number from list_canvases, for one that is empty or shows the same as another"`
	View   part[string] `json:"view,omitzero" jsonschema:"the name of the view to show in it, under its own name unless title is given too; null empties it"`
	Title  part[string] `json:"title,omitzero" jsonschema:"shown in place of the view's name; null for the view's name"`
	Width  float64      `json:"width,omitzero" jsonschema:"its share, such as 0.5, of the left_to_right it is in; the others there keep their proportions. From 0.05 to 0.95 is sensible"`
	Height float64      `json:"height,omitzero" jsonschema:"the same, of the top_to_bottom it is in"`
	Add    *addedWidget `json:"add,omitzero" jsonschema:"splits it: a new widget next to it, in part of its space"`
	Swap   *widgetRef   `json:"swap_with,omitzero" jsonschema:"another widget, named as in widget, to change places with; sizes stay with the places"`
	Close  bool         `json:"close,omitzero" jsonschema:"true takes the widget off the canvas, and its neighbour gets its space"`
}

type canvasEdit struct {
	Canvas  string         `json:"canvas" jsonschema:"the canvas's name now, as list_canvases gives it"`
	Name    string         `json:"name,omitzero" jsonschema:"a new name"`
	Locked  *bool          `json:"locked,omitzero" jsonschema:"as list_canvases gives it: only set_locks changes it"`
	Before  part[string]   `json:"before,omitzero" jsonschema:"moves it to just before this canvas, by name, in the order of the tabs; null moves it to the end"`
	Widgets []widgetChange `json:"widgets,omitzero" jsonschema:"changes to single widgets, in turn. Numbers are those from before the call"`
	Layout  layoutArg      `json:"layout,omitzero"`
}

type editCanvasesArgs struct {
	Canvases []canvasEdit `json:"canvases"`
}

// A savedCanvas is a canvas just changed, as a reply gives it.
type savedCanvas struct {
	canvasResult
	Unchanged bool `json:"unchanged,omitzero"`
	// Was is the layout a whole new one replaced, which nothing else keeps.
	Was     *layoutPart `json:"layout_before,omitzero"`
	Warning string      `json:"warning,omitzero"`
}

func (s *server) editCanvases(ctx context.Context, in editCanvasesArgs) (any, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	edited := map[todo.CanvasID]bool{}
	return each(ctx, "edited", in.Canvases, func(e canvasEdit) any { return e.Canvas }, func(e canvasEdit) (any, error) {
		named, _, err := s.canvas(ctx, e.Canvas)
		if err != nil {
			return nil, err
		}
		if edited[named.ID] {
			// Its numbers may be others' by now.
			return nil, errors.New("this canvas is in the call twice: put everything for it in one entry")
		}
		edited[named.ID] = true
		return s.editCanvas(ctx, named.ID, e)
	})
}

// editCanvas makes the changes in e to the canvas with the given ID, all or
// none. s.saving must be held.
//
// The service takes a canvas whole, so what another client changes in it
// between reading and saving is lost. It is read last, just before it is
// saved, to keep that to a moment.
func (s *server) editCanvas(ctx context.Context, id todo.CanvasID, e canvasEdit) (any, error) {
	switch {
	case e.Name == "" && e.Locked == nil && !e.Before.set && len(e.Widgets) == 0 && !e.Layout.set:
		return nil, errors.New("nothing to change was given: send name, before, widgets or layout")
	case len(e.Widgets) > 0 && e.Layout.set:
		return nil, errors.New("send either widgets or layout, which is the whole canvas. Nothing was changed")
	}
	views, err := s.svc.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	move, place, err := s.moves(ctx, id, e.Before)
	if err != nil {
		return nil, fmt.Errorf("%w. Nothing was changed", err)
	}
	old, err := s.svc.GetCanvas(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := sameLock(e.Locked, old.Locked); err != nil {
		return nil, err
	}
	if err := s.current(old, e, views); err != nil {
		return nil, err
	}

	before := tileOf(old.Root)
	c, r := old, savedCanvas{}
	if e.Name != "" {
		c.Name = strings.TrimSpace(e.Name)
	}
	if e.Layout.set {
		t, err := e.Layout.tile(views, before)
		if err != nil {
			return nil, fmt.Errorf("%w. Nothing was changed", s.orInTrash(ctx, err))
		}
		c.Root = t.node()
		if !reflect.DeepEqual(c.Root, old.Root) {
			r.Was = before.layout(namesOf(views))
			r.Warning = lostLinks(old.Root, c.Root)
		}
	}
	if len(e.Widgets) > 0 {
		t, err := before.changed(e.Widgets, views)
		if err != nil {
			return nil, fmt.Errorf("%w. Nothing was changed", s.orInTrash(ctx, err))
		}
		c.Root = t.node()
	}
	if r.Unchanged = reflect.DeepEqual(c, old); !r.Unchanged {
		if c, err = s.svc.SaveCanvas(ctx, c); err != nil {
			return nil, err
		}
	}
	if move {
		if err := s.svc.MoveCanvas(ctx, id, place); err != nil {
			if !r.Unchanged {
				err = fmt.Errorf("the rest was changed, but the canvas wasn't moved: %w", err)
			}
			return nil, err
		}
		r.Unchanged = false
	}
	r.canvasResult = s.canvasResult(c, views)
	return r, nil
}

// moves returns whether to moves the canvas with the given ID, and the canvas
// it goes before, 0 for the end.
func (s *server) moves(ctx context.Context, id todo.CanvasID, to part[string]) (move bool, before todo.CanvasID, err error) {
	if !to.set {
		return false, 0, nil
	}
	all, err := s.svc.ListCanvases(ctx)
	if err != nil {
		return false, 0, err
	}
	if to.value != "" {
		c, err := byName("canvas", "", to.value, all, func(c todo.Canvas) string { return c.Name })
		if err != nil {
			return false, 0, s.orInTrash(ctx, err)
		}
		before = c.ID
	}
	next := todo.CanvasID(0) // the one after it now
	if i := slices.IndexFunc(all, func(c todo.Canvas) bool { return c.ID == id }); i+1 < len(all) {
		next = all[i+1].ID
	}
	return before != id && before != next, before, nil
}

// current returns an error, giving c as it is now, if e depends on a layout
// of c that the assistant doesn't know.
func (s *server) current(c todo.Canvas, e canvasEdit, views []todo.View) error {
	numbered := slices.ContainsFunc(e.Widgets, func(w widgetChange) bool {
		return w.Widget.name == "" || w.Swap != nil && w.Swap.name == ""
	})
	was, seen := s.seen.was(c)
	why := "has changed since you last saw it"
	switch {
	case numbered && !seen:
		why = "goes by the numbers of its widgets, which you haven't seen yet"
	case numbered && !slices.Equal(shownBy(was), shownBy(c.Root)):
	case e.Layout.set && seen && !reflect.DeepEqual(showing(was), showing(c.Root)):
	default:
		return nil
	}
	now, err := json.Marshal(s.canvasResult(c, views))
	if err != nil {
		return err
	}
	return fmt.Errorf("the canvas %s, so nothing was changed. This is what it is now: %s. Change that, if it is still needed", why, now)
}

// lostLinks says which deleted views have a widget to come back to in
// before and none in after.
func lostLinks(before, after todo.Node) string {
	kept := shownBy(after)
	var lost []string
	for _, w := range tileOf(before).widgets() {
		if id := w.w.Trashed; id != 0 && !slices.Contains(kept, id) {
			lost = append(lost, strconv.FormatInt(int64(id), 10))
		}
	}
	if len(lost) == 0 {
		return ""
	}
	return fmt.Sprintf("The widgets with trashed_view %s are gone, so those views won't be on this canvas when they are restored. If that wasn't meant, send the layout again with them.", strings.Join(lost, ", "))
}

// changed returns t with changes made in turn. Widgets go by the numbers
// and names they have in t, whatever earlier changes did.
func (t *tile) changed(changes []widgetChange, views []todo.View) (*tile, error) {
	if t == nil {
		return nil, errors.New("the canvas has no widgets to change: send layout to put some on it")
	}
	names := namesOf(views)
	first := tileOf(t.node())
	t = tileOf(t.node()) // the changes' own
	for _, c := range changes {
		n, err := first.number(c.Widget, names)
		if err != nil {
			return nil, err
		}
		if t, err = t.change(first, n, c, views); err != nil {
			return nil, fmt.Errorf("widget %s: %w", first.find(n).describe(names), err)
		}
	}
	return t, nil
}

// change returns t with c made to its widget numbered n. first is the
// canvas before any change.
func (t *tile) change(first *tile, n int, c widgetChange, views []todo.View) (*tile, error) {
	w := t.find(n)
	if w == nil {
		return nil, errors.New("it was closed earlier in the same call")
	}
	alone := c
	alone.Widget, alone.Swap, alone.Close = widgetRef{}, nil, false
	others := !reflect.DeepEqual(alone, widgetChange{})
	switch {
	case !others && c.Swap == nil && !c.Close:
		return nil, errors.New("nothing to change was given: send view, title, width, height, add, swap_with or close")
	case c.Close && (others || c.Swap != nil), c.Swap != nil && others:
		return nil, errors.New("close and swap_with go alone: put what else is to change in an entry of its own")
	case c.Close:
		return t.without(n), nil
	case c.Swap != nil:
		m, err := first.number(*c.Swap, namesOf(views))
		if err != nil {
			return nil, err
		}
		other := t.find(m)
		if other == nil {
			return nil, errors.New("the widget to swap with was closed earlier in the same call")
		}
		w.w, other.w, w.n, other.n = other.w, w.w, other.n, w.n
		return t, nil
	}

	if c.View.set {
		if err := w.show(c.View.value, views); err != nil {
			return nil, err
		}
	}
	if c.Title.set {
		w.w.TitleOverride = c.Title.value
	}
	for _, size := range []struct {
		dir   todo.Dir
		share float64
		what  string
	}{{todo.LeftRight, c.Width, "as wide"}, {todo.TopBottom, c.Height, "as high"}} {
		if size.share == 0 {
			continue
		}
		r := t.resized(n, size.dir, size.share)
		if r == nil {
			return nil, fmt.Errorf("it is %s as the canvas already, and nothing is next to it that way to give it another size", size.what)
		}
		t = r
	}
	if c.Add != nil {
		w = t.find(n)
		added := &tile{}
		if err := added.show(c.Add.View.value, views); err != nil {
			return nil, err
		}
		added.w.TitleOverride = c.Add.Title
		side, share := sides[c.Add.Side], cmp.Or(c.Add.Share, 0.5)
		split := tile{dir: side.dir, ratio: tidy(1 - share), a: new(*w), b: added}
		if side.first {
			split.ratio, split.a, split.b = share, split.b, split.a
		}
		*w = split
	}
	return t, nil
}

// show makes widget t show the view called name, or none if it is empty.
func (t *tile) show(name string, views []todo.View) error {
	if name == "" {
		// One whose view is in the Trash is empty already.
		if t.w.ViewID != 0 {
			t.w = todo.WidgetNode{}
		}
		return nil
	}
	v, err := byName("view", "", name, views, viewName)
	if err != nil {
		return err
	}
	if cmp.Or(t.w.ViewID, t.w.Trashed) != v.ID {
		t.w.TitleOverride = "" // it was for the view before, as the app has it
	}
	t.w.ViewID, t.w.Trashed = v.ID, 0
	return nil
}

// number returns the number of t's widget that r names.
func (t *tile) number(r widgetRef, names map[todo.ViewID]string) (int, error) {
	all := t.widgets()
	var list []string
	var found []int
	for _, w := range all {
		list = append(list, w.describe(names))
		if is := func(name string) bool { return name != "" && strings.EqualFold(name, strings.TrimSpace(r.name)) }; is(w.w.TitleOverride) || is(names[w.w.ViewID]) {
			found = append(found, w.n)
		}
	}
	n := r.n
	if r.name != "" && len(found) == 0 {
		if i, err := strconv.Atoi(r.name); err == nil {
			n = i
		}
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		return 0, fmt.Errorf("several widgets show %q, so name one by its number. The widgets are %s", r.name, strings.Join(list, ", "))
	case t.find(n) != nil:
		return n, nil
	}
	what := strconv.Itoa(r.n)
	if r.name != "" {
		what = strconv.Quote(r.name)
	}
	return 0, fmt.Errorf("the canvas has no widget %s. Its widgets are %s", what, strings.Join(list, ", "))
}

// describe names widget t in an error.
func (t *tile) describe(names map[todo.ViewID]string) string {
	view := names[t.w.ViewID]
	switch title := t.w.TitleOverride; {
	case view == "":
		return fmt.Sprintf("%d (empty)", t.n)
	case title != "" && title != view:
		return fmt.Sprintf("%d %q (showing %q)", t.n, title, view)
	}
	return fmt.Sprintf("%d %q", t.n, view)
}

type canvasNames struct {
	Canvases []string `json:"canvases" jsonschema:"the canvases' names, as list_canvases gives them"`
}

func (s *server) deleteCanvases(ctx context.Context, in canvasNames) (any, error) {
	last := false
	b, err := each(ctx, "moved_to_trash", in.Canvases, func(name string) any { return name }, func(name string) (any, error) {
		c, only, err := s.canvas(ctx, name)
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteCanvas(ctx, c.ID); err != nil {
			return nil, err
		}
		last = only
		return s.deleted(ctx, todo.InTrash(c.ID), c.Name), nil
	})
	switch {
	case err != nil || len(b.done) == 0:
	case last:
		b.warn("No canvas is left. The app always has one, so it makes a new one called Main, with an empty widget, at once if it is open and else when it next starts.")
	default:
		b.warn("If the app has one of these open, it changes to another canvas and says why.")
	}
	return b, err
}
