package mcpserver

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addViewTools() {
	addTool(s, tool{
		name: "create_views", title: "Create views", effect: adds,
		description: `Creates views: saved ways of looking at one collection, after those it has, as a checklist (titles with boxes to tick), a table, or a number (a count, sum, average, minimum or maximum). ` +
			`Example, unread books by rating: {"views":[{"name":"To read","type":"table","collection":"Reading","filter":{"conditions":[{"column":"Status","operator":"none_of","value":["Read"]}]},"sort":[{"column":"Rating","descending":true}],"columns":["Author","Rating"],"pinned":"Title"}]}. ` +
			`Hours left: {"name":"Hours","type":"number","collection":"Work","number":{"aggregate":"sum","column":"Estimate","suffix":" h"}}. ` +
			`Only name, type and collection are needed. To answer a question once, use find_tasks instead. ` + severalNote,
		refine: func(sc *jsonschema.Schema) { several(sc.Properties["views"]) },
	}, s.createViews)
	addTool(s, tool{
		name: "edit_views", title: "Edit views", effect: replaces,
		description: `Changes views: their name, type, collection, filter, order, columns and the rest, as list_views gives them, and their place among the views of their collection. Only what is named changes, and null clears a setting. ` +
			`Example: {"views":[{"view":"This week","hidden_columns":["Estimate"],"pinned":"Title"}]} hides one column and leaves the others alone. ` +
			`A filter or sort replaces the whole old one: to add to it, send all of it. Another collection drops what refers to the old one's columns, and the reply says what; the view goes last there. ` +
			`before moves a view in front of another of its collection; to set the whole order, name every view of the collection in that order, each with before null, as they are moved to the end one after the other. ` + severalNote,
		refine: func(sc *jsonschema.Schema) {
			several(sc.Properties["views"]).Items.Properties["filter"] = describe(nullable(filterSchema(true)), "which tasks it shows, as find_tasks takes it; null for all")
		},
	}, s.editViews)
	addTool(s, tool{
		name: "duplicate_views", title: "Duplicate views", effect: adds,
		description: `Copies views with all their settings, to change the copy with edit_views and keep the original. A copy is called "NAME copy", or "NAME copy 2" if that is taken, and goes right after its original. ` + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["views"]) },
	}, s.duplicateViews)
	addTool(s, tool{
		name: "delete_views", title: "Delete views", effect: replaces,
		description: "Moves views to the Trash, from where restore_from_trash brings them back for 30 days. Their tasks stay. The reply names the widgets on canvases that showed them, which are empty until then; edit_canvases can fill or close them. " + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["views"]) },
	}, s.deleteViews)
}

// A part is an argument that may be left out, which leaves what there is,
// or null, which clears it: then its value is zero.
type part[T any] struct {
	set   bool
	value T
}

// UnmarshalJSON is called for null too.
func (p *part[T]) UnmarshalJSON(b []byte) error {
	*p = part[T]{set: true}
	return json.Unmarshal(b, &p.value)
}

// MarshalJSON gives a zero value as null.
func (p part[T]) MarshalJSON() ([]byte, error) {
	if reflect.ValueOf(&p.value).Elem().IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(p.value)
}

// viewSchemas are the schemas of the argument types of views.
func viewSchemas() map[reflect.Type]*jsonschema.Schema {
	filter := filterSchema(false)
	filter.Examples = nil // create_views has one in its description
	done, err := jsonschema.For[doneArg](nil)
	if err != nil {
		panic(err) // a bug in doneArg
	}
	sorts, err := jsonschema.For[sortArg](nil)
	if err != nil {
		panic(err) // a bug in sortArg
	}
	return map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[todo.ViewType]():  {Type: "string", Enum: enum(viewTypes)},
		reflect.TypeFor[todo.Aggregate](): {Type: "string", Enum: enum(todo.Aggregates)},
		reflect.TypeFor[part[todo.NumberStyle]](): nullable(&jsonschema.Schema{
			Type: "string", Enum: append(enum(append([]todo.NumberStyle{styleDefault}, todo.NumberStyles...)), nil)}),
		reflect.TypeFor[part[string]]():    nullable(&jsonschema.Schema{Type: "string"}),
		reflect.TypeFor[part[filterArg]](): nullable(filter),
		reflect.TypeFor[part[[]sortArg]](): nullable(&jsonschema.Schema{Type: "array", Items: sorts}),
		reflect.TypeFor[part[doneArg]]():   nullable(done),
		reflect.TypeFor[columnNames]():     {Type: "array", Items: &jsonschema.Schema{Type: "string"}},
		reflect.TypeFor[widths](): {Type: "object", AdditionalProperties: &jsonschema.Schema{
			Types: []string{"integer", "null"}, Minimum: new(float64(todo.MinColumnWidth))}},
		reflect.TypeFor[wraps](): {Type: "object", AdditionalProperties: &jsonschema.Schema{
			Types: []string{"string", "integer", "null"}}},
	}
}

var viewTypes = []todo.ViewType{todo.ViewChecklist, todo.ViewTable, todo.ViewNumber}

// styleDefault is a Number view's style when it is left to the user's
// settings.
const styleDefault todo.NumberStyle = "default"

// How a column that isn't wrapped onto a number of lines wraps.
const (
	wrapOff  = "off"
	wrapFull = "full"
)

// nullable returns s, of one type, taking null too.
func nullable(s *jsonschema.Schema) *jsonschema.Schema {
	s.Type, s.Types = "", []string{s.Type, "null"}
	return s
}

func describe(s *jsonschema.Schema, text string) *jsonschema.Schema {
	s.Description = text
	return s
}

type (
	columnNames []string
	// widths are in cells, nil for automatic.
	widths map[string]*int
	// wraps are wrapOff, wrapFull or a number of lines, nil for off.
	wraps map[string]any
)

// viewSettings are a view's settings, in the form [viewResult] gives them.
type viewSettings struct {
	Filter   part[filterArg] `json:"filter,omitzero" jsonschema:"which tasks it shows; null for all"`
	Sort     part[[]sortArg] `json:"sort,omitzero" jsonschema:"the order, first key first; null for the collection's own order of tasks, which edit_tasks changes with before"`
	DoneWhen part[doneArg]   `json:"done_when,omitzero" jsonschema:"for a checklist or table: what marks a task done and its box ticks; null for nothing. A new view starts with the collection's own, if it has one"`

	Columns columnNames  `json:"columns,omitzero" jsonschema:"for a table: exactly the columns to show after the title, in order; all others are hidden. Left out of a new table, it shows all but the body, Created and Updated"`
	Hidden  columnNames  `json:"hidden_columns,omitzero" jsonschema:"for a table: columns to hide, leaving the others as they are"`
	Widths  widths       `json:"widths,omitzero" jsonschema:"for a table: widths in cells by column name, the title's too; null for automatic"`
	Wrap    wraps        `json:"wrap,omitzero" jsonschema:"how long values of text and multi_select columns show, by column name: full (on as many lines as they take), a number of lines from 2 to 20 at most, or off (cut short). A checklist takes only the title's"`
	Pinned  part[string] `json:"pinned,omitzero" jsonschema:"for a table: the last of the columns that stay in view at the left when it scrolls sideways, with all before it; the title's name pins it alone, and null nothing"`

	Number numberArg `json:"number,omitzero" jsonschema:"for a number view: what it shows"`
}

type numberArg struct {
	Aggregate todo.Aggregate         `json:"aggregate,omitzero" jsonschema:"count counts the tasks; the others work on the values of column"`
	Column    part[string]           `json:"column,omitzero" jsonschema:"the number column to add up, average and so on, which every aggregate but count needs"`
	Title     part[string]           `json:"title,omitzero" jsonschema:"text above the number"`
	Prefix    part[string]           `json:"prefix,omitzero" jsonschema:"text right before it, spaces kept, such as $"`
	Suffix    part[string]           `json:"suffix,omitzero" jsonschema:"text right after it, spaces kept"`
	Style     part[todo.NumberStyle] `json:"style,omitzero" jsonschema:"solid or thin big digits, or plain text; default follows the user's settings"`
}

type newView struct {
	Name       string        `json:"name" jsonschema:"its name, which no other view has"`
	Type       todo.ViewType `json:"type" jsonschema:"what it shows the tasks as"`
	Collection string        `json:"collection" jsonschema:"the name of the collection it shows"`
	Locked     bool          `json:"locked,omitzero" jsonschema:"ignored: a new view isn't locked"`
	viewSettings
}

// A moveArg moves a column of a table.
type moveArg struct {
	Column string `json:"column"`
	Before string `json:"before,omitzero" jsonschema:"the column it goes in front of; it goes last without it"`
}

type viewEdit struct {
	View       string        `json:"view" jsonschema:"the view's name now, as list_views gives it"`
	Name       string        `json:"name,omitzero" jsonschema:"a new name"`
	Type       todo.ViewType `json:"type,omitzero" jsonschema:"what to show the tasks as"`
	Collection string        `json:"collection,omitzero" jsonschema:"the name of another collection to show"`
	Locked     *bool         `json:"locked,omitzero" jsonschema:"as list_views gives it: only set_locks changes it"`
	Before     part[string]  `json:"before,omitzero" jsonschema:"moves it to just before this view of its collection, by name, in the order the app lists them; null moves it to the end"`
	viewSettings
	Show  columnNames `json:"show_columns,omitzero" jsonschema:"for a table: hidden columns to show again, leaving the others as they are"`
	Moves []moveArg   `json:"move_columns,omitzero" jsonschema:"for a table: columns to move, in turn, leaving the others as they are"`
}

// A savedView is a view just made or changed, as a reply gives it.
type savedView struct {
	viewResult
	Unchanged bool           `json:"unchanged,omitzero"`
	Dropped   *droppedResult `json:"dropped,omitzero"`
	Warning   string         `json:"warning,omitzero"`
}

// onNoCanvas is what a reply says of views just made.
const onNoCanvas = `New views are on no canvas yet. If the user wants to see one in the app, put it in a widget with edit_canvases, or on a canvas of its own with create_canvases. They can also do it themselves: "Show view: NAME" in the command palette puts it in the focused widget.`

type createViewsArgs struct {
	Views []newView `json:"views"`
}

func (s *server) createViews(ctx context.Context, in createViewsArgs) (any, error) {
	var unmarked []string
	b, err := each(ctx, "created", in.Views, func(a newView) any { return a.Name }, func(a newView) (any, error) {
		c, err := s.collection(ctx, a.Collection)
		if err != nil {
			return nil, err
		}
		t, err := s.table(ctx, c)
		if err != nil {
			return nil, err
		}
		v, err := s.set(t, todo.View{}, todo.View{Name: a.Name, Type: a.Type, Collection: c.ID}, viewEdit{viewSettings: a.viewSettings})
		if err != nil {
			return nil, err
		}
		none := a.DoneWhen.set && v.Check.IsZero()
		if v, err = s.svc.SaveView(ctx, v); err != nil {
			return nil, err
		}
		r := savedView{}
		if none && !v.Check.IsZero() {
			// The service gives every new view its collection's.
			unticked := v
			unticked.Check = todo.Check{}
			if unticked, err = s.svc.SaveView(ctx, unticked); err != nil {
				r.Warning = fmt.Sprintf("It was created, but taking away what marks its tasks done failed: %v. Look at it with list_views, and use edit_views.", err)
			} else {
				v = unticked
			}
		}
		r.viewResult = t.viewResult(v)
		if v.Type != todo.ViewNumber && v.Check.IsZero() && !none {
			unmarked = append(unmarked, v.Name)
		}
		return r, nil
	})
	if err != nil {
		return nil, err
	}
	if len(unmarked) > 0 {
		b.warn(fmt.Sprintf("Nothing marks tasks done in %s, so they have no boxes to tick. With done_when, edit_views has a checkbox, a status or a category do it in a view, and edit_collection in the collection's new views.", quoted(unmarked)))
	}
	if len(b.done) > 0 {
		b.warn(onNoCanvas)
	}
	return b, nil
}

type editViewsArgs struct {
	Views []viewEdit `json:"views"`
}

func (s *server) editViews(ctx context.Context, in editViewsArgs) (any, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	return each(ctx, "edited", in.Views, func(e viewEdit) any { return e.View }, func(e viewEdit) (any, error) { return s.editView(ctx, e) })
}

// editView makes the changes in e, all or none. s.saving must be held.
//
// The service takes a view whole, so what another client changes in it
// between reading and saving is lost. The view is read last, just before
// it is saved, to keep that to a moment.
func (s *server) editView(ctx context.Context, e viewEdit) (savedView, error) {
	none := savedView{}
	if reflect.DeepEqual(e, viewEdit{View: e.View}) {
		return none, errors.New("nothing to change was given: name what to change, such as a name, before, filter, sort or hidden_columns")
	}
	named, err := s.view(ctx, e.View)
	if err != nil {
		return none, err
	}
	ts := s.tables()
	from, err := ts.of(ctx, named.Collection)
	if err != nil {
		return none, err
	}
	to := from
	if e.Collection != "" {
		c, err := s.collection(ctx, e.Collection)
		if err != nil {
			return none, err
		}
		if to, err = ts.of(ctx, c.ID); err != nil {
			return none, err
		}
	}
	move, before, err := s.viewMoves(ctx, named, to, e.Before)
	if err != nil {
		return none, fmt.Errorf("%w. Nothing was changed", err)
	}
	old, err := s.svc.GetView(ctx, named.ID)
	if err != nil {
		return none, err
	}
	if old.Collection != from.ID {
		return none, errors.New("it was changed from somewhere else at the same moment, so nothing was changed. Look at it with list_views, and try again if it is still needed")
	}

	if err := sameLock(e.Locked, old.Locked); err != nil {
		return none, err
	}
	v := old
	if e.Type != "" {
		v.Type = e.Type
	}
	var dropped *droppedResult
	if to.ID != from.ID {
		v, dropped = from.moved(v, to, e.viewSettings)
	}
	if v, err = s.set(to, old, v, e); err != nil {
		return none, fmt.Errorf("%w. Nothing was changed", err)
	}
	// Saved with nothing but another name, a view keeps what it has of
	// columns in the Trash (ADR 0010); so it must be told from an edit.
	if same(from, old, to, v) {
		v = old
	}
	if e.Name != "" {
		v.Name = strings.TrimSpace(e.Name)
	}
	r := savedView{Dropped: dropped, Unchanged: reflect.DeepEqual(v, old)}
	if !r.Unchanged {
		if v, err = s.svc.SaveView(ctx, v); err != nil {
			return none, err
		}
	}
	if move {
		if err := s.svc.MoveView(ctx, v.ID, before); err != nil {
			if !r.Unchanged {
				err = fmt.Errorf("the rest was changed, but the view wasn't moved: %w", err)
			}
			return none, err
		}
		r.Unchanged = false
	}
	r.viewResult = to.viewResult(v)
	return r, nil
}

// viewMoves returns whether to moves v, which is of the collection in or goes
// there first, and the view it goes before, 0 for the end.
func (s *server) viewMoves(ctx context.Context, v todo.View, in table, to part[string]) (move bool, before todo.ViewID, err error) {
	if !to.set {
		return false, 0, nil
	}
	all, err := s.svc.ListViews(ctx)
	if err != nil {
		return false, 0, err
	}
	if to.value != "" {
		other, err := byName("view", "", to.value, all, viewName)
		if err != nil {
			return false, 0, s.orInTrash(ctx, err)
		}
		if other.ID == v.ID {
			return false, 0, nil
		}
		if other.Collection != in.ID {
			return false, 0, fmt.Errorf("before takes a view of the same collection, %q, and %q is of another", in.Name, other.Name)
		}
		before = other.ID
	}
	if v.Collection != in.ID {
		return before != 0, before, nil // it goes last there by itself
	}
	siblings := slices.DeleteFunc(all, func(o todo.View) bool { return o.Collection != in.ID })
	next := todo.ViewID(0) // the one after it now
	if i := slices.IndexFunc(siblings, func(o todo.View) bool { return o.ID == v.ID }); i+1 < len(siblings) {
		next = siblings[i+1].ID
	}
	return before != next, before, nil
}

// same reports whether a, a view of t, and b, one of u, are set alike:
// what list_views gives of them, and the place of hidden columns.
func same(t table, a todo.View, u table, b todo.View) bool {
	return reflect.DeepEqual(t.viewResult(a), u.viewResult(b)) && reflect.DeepEqual(t.arranged(a), u.arranged(b))
}

// set returns v, a view of t, with the settings e names. was is the view as
// it is stored, zero for a new one. Every mistake is reported, so that one
// more call can put them all right.
func (s *server) set(t table, was, v todo.View, e viewEdit) (todo.View, error) {
	var errs []error
	failed := func(err error) bool {
		if err != nil {
			errs = append(errs, err)
		}
		return err != nil
	}
	if e.Filter.set {
		var err error
		v.Filter, err = s.filter(t, e.Filter.value)
		failed(err)
	}
	if e.Sort.set {
		var err error
		v.Sorts, err = t.sorts(e.Sort.value)
		failed(err)
	}
	if e.DoneWhen.set && !failed(only(v, "done_when", todo.ViewChecklist, todo.ViewTable)) {
		v.Check = todo.Check{}
		if e.DoneWhen.value != (doneArg{}) {
			var err error
			v.Check, err = t.check(e.DoneWhen.value)
			failed(err)
		}
	}
	laidOut, err := t.layOut(v, e)
	if !failed(err) {
		v = laidOut
	}
	if e.Number != (numberArg{}) && !failed(only(v, "number", todo.ViewNumber)) {
		var err error
		v.Number, err = t.number(was.Number, v.Number, e.Number)
		failed(err)
	}
	return v, joined(errs)
}

// only returns an error saying that setting isn't one of v's, unless v is
// of one of types.
func only(v todo.View, setting string, types ...todo.ViewType) error {
	if slices.Contains(types, v.Type) {
		return nil
	}
	var names []string
	for _, t := range types {
		names = append(names, string(t))
	}
	return fmt.Errorf("%s is for a %s view, and this one is a %s: leave it out, or give another type too", setting, strings.Join(names, " or "), v.Type)
}

// arranged returns t's columns besides the title as v, a view of t, places
// them: in order, with those it hides marked.
func (t table) arranged(v todo.View) []todo.ViewColumn {
	var out []todo.ViewColumn
	place := func(id todo.ColumnID) {
		i := slices.IndexFunc(t.columns(), func(c todo.Column) bool { return c.ID == id })
		if i < 0 || id == todo.TitleColumnID || slices.ContainsFunc(out, func(c todo.ViewColumn) bool { return c.ID == id }) {
			return
		}
		out = append(out, todo.ViewColumn{Column: t.columns()[i], Hidden: v.Hidden(id)})
	}
	for _, e := range v.Columns {
		place(e.Column)
	}
	for _, c := range t.columns() {
		place(c.ID)
	}
	return out
}

func indexOf(cols []todo.ViewColumn, id todo.ColumnID) int {
	return slices.IndexFunc(cols, func(c todo.ViewColumn) bool { return c.ID == id })
}

// layOut returns v, a view of t, with its columns as e says.
func (t table) layOut(v todo.View, e viewEdit) (todo.View, error) {
	var errs []error
	tableOnly := func(setting string, given bool) {
		if err := only(v, setting, todo.ViewTable); given && err != nil {
			errs = append(errs, err)
		}
	}
	tableOnly("columns", e.Columns != nil)
	tableOnly("hidden_columns", len(e.Hidden) > 0)
	tableOnly("show_columns", len(e.Show) > 0)
	tableOnly("move_columns", len(e.Moves) > 0)
	tableOnly("widths", len(e.Widths) > 0)
	tableOnly("pinned", e.Pinned.set)
	if err := only(v, "wrap", todo.ViewChecklist, todo.ViewTable); len(e.Wrap) > 0 && err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return v, joined(errs)
	}
	if e.Columns == nil && len(e.Hidden)+len(e.Show)+len(e.Moves)+len(e.Widths)+len(e.Wrap) == 0 && !e.Pinned.set {
		return v, nil
	}

	cols, err := t.reorder(t.arranged(v), v.ID == 0, e)
	if err != nil {
		return v, err
	}
	// Every column gets its entry, so that a width or a pin moves none.
	v = v.Arrange(cols)
	for _, name := range slices.Sorted(maps.Keys(e.Widths)) {
		c, err := t.column(name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		w := 0
		if e.Widths[name] != nil {
			w = *e.Widths[name]
		}
		v = v.WithWidth(c.ID, w)
	}
	for _, name := range slices.Sorted(maps.Keys(e.Wrap)) {
		c, err := t.column(name)
		if err == nil {
			var w todo.Wrap
			w, err = wrapping(c, e.Wrap[name])
			if v.Type == todo.ViewChecklist && c.ID != todo.TitleColumnID {
				err = fmt.Errorf("a checklist shows titles alone, so wrap takes only %q there, not %q", t.Title().Name, c.Name)
			}
			v = v.WithWrap(c.ID, w)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if e.Pinned.set {
		if err := t.pin(&v, e.Pinned.value); err != nil {
			errs = append(errs, err)
		}
	}
	return v, joined(errs)
}

// reorder returns cols, t's columns as a view places them, ordered, hidden
// and shown as e says. fresh is set for a new view.
func (t table) reorder(cols []todo.ViewColumn, fresh bool, e viewEdit) ([]todo.ViewColumn, error) {
	var errs []error
	// find returns the place of the column called name, or -1 with an
	// error: the title has none.
	find := func(setting, name string) int {
		c, err := t.column(name)
		if err == nil && c.ID == todo.TitleColumnID {
			err = fmt.Errorf("%s can't have %q: the title always shows, first", setting, c.Name)
		}
		if err != nil {
			errs = append(errs, err)
			return -1
		}
		return indexOf(cols, c.ID)
	}

	if e.Columns != nil {
		listed := []todo.ViewColumn{}
		for i, name := range e.Columns {
			if c, err := t.column(name); i == 0 && err == nil && c.ID == todo.TitleColumnID {
				continue // where it is anyway
			}
			at := find("columns", name)
			if at < 0 {
				continue
			}
			c := cols[at]
			if indexOf(listed, c.ID) >= 0 {
				errs = append(errs, fmt.Errorf("columns has %q twice", c.Name))
				continue
			}
			c.Hidden = false
			listed = append(listed, c)
		}
		if fresh {
			// What a new view hides comes last, as it is given.
			for _, name := range e.Hidden {
				if c, err := t.column(name); err == nil && indexOf(listed, c.ID) < 0 && c.ID != todo.TitleColumnID {
					hidden := cols[indexOf(cols, c.ID)]
					hidden.Hidden = true
					listed = append(listed, hidden)
				}
			}
		}
		// Each of the others stays behind the column it was behind.
		after := todo.ColumnID(0)
		for _, c := range cols {
			if indexOf(listed, c.ID) < 0 {
				c.Hidden = true
				at := indexOf(listed, after) + 1
				if fresh {
					at = len(listed)
				}
				listed = slices.Insert(listed, at, c)
			}
			after = c.ID
		}
		if len(errs) > 0 {
			return nil, joined(errs)
		}
		cols = listed
	}

	shown := map[todo.ColumnID]bool{}
	for _, name := range e.Columns {
		if c, err := t.column(name); err == nil {
			shown[c.ID] = true
		}
	}
	for _, name := range e.Show {
		if at := find("show_columns", name); at >= 0 {
			cols[at].Hidden = false
			shown[cols[at].ID] = true
		}
	}
	for _, name := range e.Hidden {
		at := find("hidden_columns", name)
		if at < 0 {
			continue
		}
		if shown[cols[at].ID] {
			errs = append(errs, fmt.Errorf("column %q is to be both hidden and shown", cols[at].Name))
		}
		cols[at].Hidden = true
	}
	for _, m := range e.Moves {
		at := find("move_columns", m.Column)
		if at < 0 {
			continue
		}
		c := cols[at]
		rest := slices.Delete(slices.Clone(cols), at, at+1)
		to := len(rest)
		if m.Before != "" {
			before := find("before", m.Before)
			if before < 0 {
				continue
			}
			if cols[before].ID == c.ID {
				errs = append(errs, fmt.Errorf("column %q can't go before itself", c.Name))
				continue
			}
			to = indexOf(rest, cols[before].ID)
		}
		cols = slices.Insert(rest, to, c)
	}
	return cols, joined(errs)
}

// wrapping reads v, how column c wraps.
func wrapping(c todo.Column, v any) (todo.Wrap, error) {
	var w todo.Wrap
	switch v := v.(type) {
	case nil:
		return todo.WrapOff, nil
	case string:
		switch v {
		case wrapOff:
			return todo.WrapOff, nil
		case wrapFull:
			w = todo.WrapFull
		}
	case float64:
		if n := todo.Wrap(v); float64(n) == v && n >= todo.MinWrapLines && n <= todo.MaxWrapLines {
			w = n
		}
	}
	switch {
	case w == todo.WrapOff:
		return w, fmt.Errorf("column %q wraps %q, %q, or onto a number of lines from %d to %d, not %v", c.Name, wrapOff, wrapFull, todo.MinWrapLines, todo.MaxWrapLines, v)
	case !c.Type.Wraps():
		return todo.WrapOff, fmt.Errorf("column %q is %s, which doesn't wrap: only the title, text and multi_select columns do", c.Name, c.Type)
	}
	return w, nil
}

// wrapOf returns w as [wrapping] reads it.
func wrapOf(w todo.Wrap) any {
	switch w {
	case todo.WrapOff:
		return wrapOff
	case todo.WrapFull:
		return wrapFull
	}
	return int(w)
}

// pin pins v's columns up to the one called name, or none if it is empty.
func (t table) pin(v *todo.View, name string) error {
	if name == "" {
		v.Pin = 0
		return nil
	}
	c, err := t.column(name)
	if err != nil {
		return err
	}
	if c.ID != todo.TitleColumnID && v.Hidden(c.ID) {
		return fmt.Errorf("column %q is hidden, so it can't be the last one pinned: show it too, or name another", c.Name)
	}
	// A pin on a hidden column, which the app can set, may come to the
	// same already.
	if t.pinned(*v) != c.Name {
		v.Pin = c.ID
	}
	return nil
}

// pinned returns the name of the last of v's pinned columns that shows, or
// "" when none is pinned.
func (t table) pinned(v todo.View) string {
	if v.Pin == 0 {
		return ""
	}
	cols := t.arranged(v)
	for _, c := range slices.Backward(cols[:indexOf(cols, v.Pin)+1]) {
		if !c.Hidden {
			return c.Name
		}
	}
	return t.Title().Name
}

// number returns n, a Number view's settings, with what a names changed. was
// is those settings as they are stored: one that has no column but needs one,
// which the app can save, may be sent back as it is listed.
func (t table) number(was, n todo.NumberSettings, a numberArg) (todo.NumberSettings, error) {
	if a.Aggregate != "" {
		n.Aggregate = a.Aggregate
	}
	if a.Title.set {
		n.Title = strings.TrimSpace(a.Title.value)
	}
	if a.Prefix.set {
		n.Prefix = a.Prefix.value
	}
	if a.Suffix.set {
		n.Suffix = a.Suffix.value
	}
	if a.Style.set {
		if n.Style = a.Style.value; n.Style == styleDefault {
			n.Style = ""
		}
	}

	var cols []todo.Column
	var names []string
	for _, c := range t.custom {
		if c.Type == todo.TypeNumber {
			cols = append(cols, c)
			names = append(names, c.Name)
		}
	}
	has := slices.ContainsFunc(cols, func(c todo.Column) bool { return c.ID == n.Column })
	needed := func() error {
		return fmt.Errorf("%s works on a number column, so choose one and name it in column: %s", n.Aggregate, t.numbers(names))
	}
	switch {
	case a.Column.set && a.Column.value == "":
		if n.Aggregate.NeedsColumn() && (was.Aggregate != n.Aggregate || was.Column != 0) {
			return n, needed()
		}
		n.Column = 0
	case a.Column.set && !n.Aggregate.NeedsColumn():
		return n, fmt.Errorf("a count counts tasks and takes no column: leave column out, or give one of the aggregates %s", quoted([]string{string(todo.AggSum), string(todo.AggAvg), string(todo.AggMin), string(todo.AggMax)}))
	case a.Column.set:
		c, err := t.column(a.Column.value)
		if err != nil {
			return n, err
		}
		if c.Type != todo.TypeNumber {
			return n, fmt.Errorf("column %q is %s: %s needs a number column, %s", c.Name, c.Type, n.Aggregate, t.numbers(names))
		}
		n.Column = c.ID
	case a.Aggregate == "" || !n.Aggregate.NeedsColumn() || has:
	case len(cols) == 1:
		n.Column = cols[0].ID
	default:
		return n, needed()
	}
	return n, nil
}

// numbers says which number columns t has, given their names.
func (t table) numbers(names []string) string {
	if len(names) == 0 {
		return "and " + t.Name + " has none (add_columns can add one)"
	}
	return "one of " + quoted(names)
}

// A droppedResult is what a view loses when it moves to another
// collection: what referred to the old one's columns.
type droppedResult struct {
	Filter   []conditionArg `json:"filter_conditions,omitzero"`
	Sort     []sortArg      `json:"sort,omitzero"`
	DoneWhen *doneResult    `json:"done_when,omitzero"`
	// Layout is the place, width, wrap and pin of columns.
	Layout *layoutResult `json:"layout,omitzero"`
	Number string        `json:"number_column,omitzero"`
}

// moved returns v, a view of t, as one of to, marking tasks done as a new
// view of to does. It also returns what that drops, or nil, less what a
// sets anew.
func (t table) moved(v todo.View, to table, a viewSettings) (todo.View, *droppedResult) {
	goes := todo.Strays(to.custom)
	old := v
	v, _ = v.DropRefs(goes)
	v.Collection, v.Check = to.ID, to.Check

	d := &droppedResult{}
	if !a.Filter.set {
		old.Filter.Rewrite(func(c todo.Condition) (todo.Condition, bool) {
			if goes(c.Column) {
				d.Filter = append(d.Filter, t.conditionOf(c))
			}
			return c, true
		})
	}
	if !a.Sort.set {
		d.Sort = t.sortsOf(slices.DeleteFunc(slices.Clone(old.Sorts), func(s todo.Sort) bool { return !goes(s.Column) }))
	}
	if was := t.doneWhen(old.Check); !a.DoneWhen.set && v.Type != todo.ViewNumber && !reflect.DeepEqual(was, to.doneWhen(v.Check)) {
		d.DoneWhen = was
	}
	if goes(old.Pin) && old.Pin != 0 || slices.ContainsFunc(old.Columns, func(e todo.ColumnEntry) bool { return goes(e.Column) }) {
		l := t.layoutOf(old, goes)
		d.Layout = &l
	}
	if goes(old.Number.Column) && !a.Number.Column.set {
		d.Number = t.nameOf(old.Number.Column)
	}
	if reflect.DeepEqual(d, &droppedResult{}) {
		d = nil
	}
	return v, d
}

type viewNames struct {
	Views []string `json:"views" jsonschema:"the views' names, as list_views gives them"`
}

func (s *server) duplicateViews(ctx context.Context, in viewNames) (any, error) {
	ts := s.tables()
	b, err := each(ctx, "created", in.Views, func(name string) any { return name }, func(name string) (any, error) {
		v, err := s.view(ctx, name)
		if err != nil {
			return nil, err
		}
		t, err := ts.of(ctx, v.Collection)
		if err != nil {
			return nil, err
		}
		if v, err = s.svc.DuplicateView(ctx, v.ID); err != nil {
			return nil, err
		}
		return t.viewResult(v), nil
	})
	if err == nil && len(b.done) > 0 {
		b.warn(onNoCanvas)
	}
	return b, err
}

// A widgetResult is a widget that a deleted view leaves empty.
type widgetResult struct {
	Canvas string `json:"canvas"`
	// Widget is its title: the view's name, unless it has its own.
	Widget string `json:"widget"`
}

type deletedView struct {
	deletedResult
	Emptied []widgetResult `json:"emptied,omitzero"`
}

func (s *server) deleteViews(ctx context.Context, in viewNames) (any, error) {
	return each(ctx, "moved_to_trash", in.Views, func(name string) any { return name }, func(name string) (any, error) {
		v, err := s.view(ctx, name)
		if err != nil {
			return nil, err
		}
		canvases, err := s.svc.ListCanvases(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteView(ctx, v.ID); err != nil {
			return nil, err
		}
		r := deletedView{deletedResult: s.deleted(ctx, todo.InTrash(v.ID), v.Name)}
		for _, c := range canvases {
			todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode {
				if w.ViewID == v.ID {
					r.Emptied = append(r.Emptied, widgetResult{c.Name, cmp.Or(w.TitleOverride, v.Name)})
				}
				return w
			})
		}
		return r, nil
	})
}
