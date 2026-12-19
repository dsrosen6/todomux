package mcpserver

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addReadTools() {
	addTool(s, tool{
		name: "list_collections", title: "List collections", effect: reads,
		description: "Lists the user's collections of tasks, with each one's columns: their names, types, options or statuses, and what they start as in a new task, all in the form create_collection and add_columns take. " +
			"Call it first: the other tools take these names. It also says what day it is for the user.",
	}, s.listCollections)
	addTool(s, tool{
		name: "list_views", title: "List views", effect: reads,
		description: "Lists the saved views with all their settings, in the form create_views and edit_views take; a table's widths and wrap leave out columns with none set. " +
			"A view's tasks come from read_view.",
	}, s.listViews)
	addTool(s, tool{
		name: "list_canvases", title: "List canvases", effect: reads,
		description: "Lists the canvases, the screens of the user's app: which views are on each, and how they are laid out. Only needed for questions about the app's layout.",
	}, s.listCanvases)
	addTool(s, tool{
		name: "read_view", title: "Read a view", effect: reads,
		description: "Gives what a saved view shows now, as the user sees it: its tasks in its order, with the columns it shows; a checklist shows titles alone, and a number view only its number. " +
			"To see other columns too, name them in columns. " + pagingNote + " " + listNote,
		refine: refineOffset,
	}, s.readView)
	addTool(s, tool{
		name: "find_tasks", title: "Find tasks", effect: reads,
		description: `Finds tasks in one collection by a filter, by words, or both, in any order, without saving anything. With neither, it gives every task. ` +
			`Examples: what is due this week, {"collection":"Work","filter":{"conditions":[{"column":"Due","operator":"within","value":"this week"}]},"sort":[{"column":"Due"}]}; ` +
			`anything about the dentist, {"collection":"Home","search":"dentist"}. ` + pagingNote + " " + listNote,
		refine: refineOffset,
	}, s.findTasks)
	addTool(s, tool{
		name: "read_task", title: "Read a task", effect: reads,
		description: "Gives one task in full: every value, its whole body (the notes written in it), when it was created and last changed, and the views it shows in.",
	}, s.readTask)
}

// What the tools that list tasks say of their replies.
const (
	pagingNote = "Gives up to 50 tasks a call, with the total. If next_offset is in the reply there are more: when the request needs all of them (to count, sum, compare or change them), call again with that offset until it is gone, yourself and without asking the user."
	listNote   = "Columns with no value are left out, and so are unticked checkboxes. has_body marks tasks with a body and too_long names values left out for their length: read_task gives both. done is the collection's or view's own idea of done."
)

// pageSize is the most tasks or entries a reply lists.
const pageSize = 50

// pageBytes is about the most JSON a reply lists, however few tasks that
// is: some 10,000 tokens, from where Claude Code warns of a long reply
// (it cuts one off at 25,000).
const pageBytes = 30_000

// A page is the part of a list a reply gives. It goes first in the reply's
// JSON.
type page struct {
	Total int `json:"total"`
	// Showing is the items given, counted from 1, as in "51-100".
	Showing    string `json:"showing,omitzero"`
	NextOffset int    `json:"next_offset,omitzero"`
	More       string `json:"more,omitzero"`
}

// paged returns the items of all from offset on that fit a reply, as make
// gives them.
func paged[T, R any](all []T, offset int, make func(T) R) ([]R, page, error) {
	p := page{Total: len(all)}
	if offset < 0 || offset > 0 && offset >= len(all) {
		return nil, p, fmt.Errorf("offset %d is past the end: there are %d in all, the first at offset 0", offset, len(all))
	}
	out := []R{}
	size := 0
	for _, item := range all[offset:] {
		r := make(item)
		b, err := json.Marshal(r, jsontext.AllowInvalidUTF8(true))
		if err != nil {
			return nil, p, err
		}
		size += len(b)
		if len(out) == pageSize || len(out) > 0 && size > pageBytes {
			break
		}
		out = append(out, r)
	}
	end := offset + len(out)
	if len(out) > 0 {
		p.Showing = fmt.Sprintf("%d-%d", offset+1, end)
	}
	if end < len(all) {
		p.NextOffset = end
		p.More = fmt.Sprintf("%d more. If the request needs them, call again with offset %d yourself, until next_offset is gone.", len(all)-end, end)
	}
	return out, p, nil
}

type noArgs struct{}

type collectionResult struct {
	Name  string `json:"name"`
	Tasks int    `json:"tasks"`
	// BuiltIn are the built-in columns' names, by what they are.
	BuiltIn fields         `json:"built_in_columns"`
	Columns []columnResult `json:"columns"`
	// BodyDefault is the body a new task starts with.
	BodyDefault string      `json:"default_body,omitzero"`
	DoneWhen    *doneResult `json:"done_when,omitzero"`
}

// A columnResult is a column in the form [columnArg] takes.
type columnResult struct {
	Name    string          `json:"name"`
	Type    todo.ColumnType `json:"type"`
	HasTime bool            `json:"has_time,omitzero"`
	Options []string        `json:"options,omitzero"`
	// Categories are a Status column's, with the statuses of each.
	Categories []categoryResult `json:"categories,omitzero"`
	// Default is a value, or the words for a day counted from when a
	// task is added.
	Default any `json:"default,omitzero"`
}

// A categoryResult is a category both as tools give and as they take it.
type categoryResult struct {
	Name     string   `json:"name" jsonschema:"the category's name"`
	Statuses []string `json:"statuses" jsonschema:"its statuses, in order"`
}

// A doneResult is what marks a task done, as complete_tasks takes it.
type doneResult struct {
	Column   string `json:"column"`
	Status   string `json:"status,omitzero"`
	Category string `json:"category,omitzero"`
}

func labelsOf(opts []todo.Option) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Label
	}
	return out
}

func (s *server) listCollections(ctx context.Context, _ noArgs) (any, error) {
	all, err := s.svc.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	out := []collectionResult{}
	for _, c := range all {
		t, err := s.table(ctx, c)
		if err != nil {
			return nil, err
		}
		out = append(out, t.describe())
	}
	return struct {
		Today       string             `json:"today"`
		Collections []collectionResult `json:"collections"`
	}{s.now().Format("2006-01-02, a Monday"), out}, nil
}

// describe returns t's schema.
func (t table) describe() collectionResult {
	r := collectionResult{
		Name: t.Name, Tasks: t.TaskCount, Columns: []columnResult{}, BodyDefault: t.BodyDefault,
		BuiltIn:  fields{{"title", t.Title().Name}, {"body", t.Body().Name}, {"created", t.Created().Name}, {"updated", t.Updated().Name}},
		DoneWhen: t.doneWhen(todo.DefaultCheck(t.custom)),
	}
	for _, c := range t.custom {
		r.Columns = append(r.Columns, t.columnResult(c))
	}
	return r
}

// columnResult returns c, one of t's custom columns, as add_columns takes
// it.
func (t table) columnResult(c todo.Column) columnResult {
	cr := columnResult{Name: c.Name, Type: c.Type, HasTime: c.HasTime}
	if len(c.Options) > 0 {
		cr.Options = labelsOf(c.Options)
	}
	for _, k := range c.Categories {
		cr.Categories = append(cr.Categories, categoryResult{k.Name, labelsOf(k.Statuses)})
	}
	if d := t.Defaults[c.ID]; d.Day != "" {
		cr.Default = d.Day
	} else if !d.IsZero() {
		cr.Default = encode(c, d.Value)
	}
	return cr
}

// doneWhen returns c, a check of t's tasks, by names. It is nil for none.
func (t table) doneWhen(c todo.Check) *doneResult {
	for _, col := range t.custom {
		if col.ID != c.Column || !c.Fits(col) {
			continue
		}
		r := &doneResult{Column: col.Name}
		if o, ok := col.Option(c.Status); ok {
			r.Status = o.Label
		}
		if k, ok := col.Category(c.Category); ok {
			r.Category = k.Name
		}
		return r
	}
	return nil
}

// A viewResult is a view with everything that can be set, in the form
// [newView] and [viewEdit] take.
type viewResult struct {
	Name       string        `json:"name"`
	Type       todo.ViewType `json:"type"`
	Collection string        `json:"collection"`
	Filter     *filterArg    `json:"filter,omitzero"`
	Sort       []sortArg     `json:"sort,omitzero"`
	// DoneWhen is a *doneResult for a Checklist or Table, null when nothing
	// marks its tasks done: left out, a new view gets its collection's.
	DoneWhen any `json:"done_when,omitzero"`
	layoutResult
	Number *numberResult `json:"number,omitzero"`
}

// A layoutResult is how a Table places its columns. A Checklist has only
// its title's Wrap.
type layoutResult struct {
	// Columns are those it shows besides the title, in order, and Hidden
	// those it doesn't.
	Columns []string `json:"columns,omitzero"`
	Hidden  []string `json:"hidden_columns,omitzero"`
	// Widths and Wrap leave out what is automatic and off.
	Widths fields `json:"widths,omitzero"`
	Wrap   fields `json:"wrap,omitzero"`
	Pinned string `json:"pinned,omitzero"`
}

type numberResult struct {
	Aggregate todo.Aggregate `json:"aggregate"`
	// Column is a *string, null when one is needed and none chosen.
	Column any              `json:"column,omitzero"`
	Title  string           `json:"title,omitzero"`
	Prefix string           `json:"prefix,omitzero"`
	Suffix string           `json:"suffix,omitzero"`
	Style  todo.NumberStyle `json:"style"`
}

func (s *server) listViews(ctx context.Context, _ noArgs) (any, error) {
	views, err := s.svc.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	ts := s.tables()
	out := []viewResult{}
	for _, v := range views {
		t, err := ts.of(ctx, v.Collection)
		if err != nil {
			return nil, err
		}
		out = append(out, t.viewResult(v))
	}
	return struct {
		Views []viewResult `json:"views"`
	}{out}, nil
}

// viewResult returns v, a view of t, by names.
func (t table) viewResult(v todo.View) viewResult {
	r := viewResult{Name: v.Name, Type: v.Type, Collection: t.Name, Filter: t.filterOf(v.Filter), Sort: t.sortsOf(v.Sorts)}
	switch v.Type {
	case todo.ViewNumber:
		n := v.Number
		r.Number = &numberResult{Aggregate: cmp.Or(n.Aggregate, todo.AggCount), Title: n.Title, Prefix: n.Prefix, Suffix: n.Suffix, Style: cmp.Or(n.Style, styleDefault)}
		if n.Aggregate.NeedsColumn() {
			var column *string
			if name := t.nameOf(n.Column); name != "" {
				column = &name
			}
			r.Number.Column = column
		}
		return r
	case todo.ViewTable:
		r.layoutResult = t.layoutOf(v, func(todo.ColumnID) bool { return true })
	case todo.ViewChecklist:
		if w := v.Wrap(todo.TitleColumnID); w != todo.WrapOff {
			r.Wrap = fields{{t.Title().Name, wrapOf(w)}}
		}
	}
	r.DoneWhen = t.doneWhen(v.Check)
	return r
}

// layoutOf returns how v, a view of t, places those of t's columns that is
// reports true for.
func (t table) layoutOf(v todo.View, is func(todo.ColumnID) bool) layoutResult {
	r := layoutResult{Columns: []string{}}
	place := func(c todo.ViewColumn) {
		if w := v.Width(c.ID); w != 0 {
			r.Widths = append(r.Widths, field{c.Name, w})
		}
		if w := v.Wrap(c.ID); w != todo.WrapOff {
			r.Wrap = append(r.Wrap, field{c.Name, wrapOf(w)})
		}
	}
	if is(todo.TitleColumnID) {
		place(todo.ViewColumn{Column: t.Title()})
	}
	for _, c := range t.arranged(v) {
		if !is(c.ID) {
			continue
		}
		if c.Hidden {
			r.Hidden = append(r.Hidden, c.Name)
		} else {
			r.Columns = append(r.Columns, c.Name)
		}
		place(c)
	}
	if v.Pin != 0 && is(v.Pin) {
		r.Pinned = t.pinned(v)
	}
	return r
}

// A canvasNode is one node of a canvas's layout: a split, or a widget.
type canvasNode struct {
	// Split is "left-right" or "top-bottom", with Ratio the share of the
	// first of its two parts.
	Split  todo.Dir    `json:"split,omitzero"`
	Ratio  float64     `json:"ratio,omitzero"`
	First  *canvasNode `json:"first,omitzero"`
	Second *canvasNode `json:"second,omitzero"`

	View string `json:"view,omitzero"`
	// Title is shown in place of the view's name.
	Title string `json:"title,omitzero"`
	// Empty says why a widget shows no view.
	Empty string `json:"empty,omitzero"`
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
	names := map[todo.ViewID]string{}
	for _, v := range views {
		names[v.ID] = v.Name
	}
	type canvas struct {
		Name   string      `json:"name"`
		Layout *canvasNode `json:"layout,omitzero"`
	}
	out := []canvas{}
	for _, c := range canvases {
		out = append(out, canvas{c.Name, layoutOf(c.Root, names)})
	}
	return struct {
		Canvases []canvas `json:"canvases"`
	}{out}, nil
}

// layoutOf returns n with the names of its views, or nil for no widgets.
func layoutOf(n todo.Node, names map[todo.ViewID]string) *canvasNode {
	switch n := n.(type) {
	case todo.Split:
		return &canvasNode{Split: n.Dir, Ratio: n.Ratio, First: layoutOf(n.A, names), Second: layoutOf(n.B, names)}
	case todo.WidgetNode:
		w := &canvasNode{View: names[n.ViewID], Title: n.TitleOverride}
		switch {
		case n.Trashed != 0:
			w.Empty = "its view is in the Trash, and comes back here when restored"
		case w.View == "":
			w.Empty = "no view chosen yet"
		}
		return w
	}
	return nil
}

// pageArgs are the arguments of every tool that lists tasks.
type pageArgs struct {
	Columns []string `json:"columns,omitzero" jsonschema:"names of the columns to give with each task, in place of the usual ones; the title always comes"`
	Offset  int      `json:"offset,omitzero" jsonschema:"how many tasks to skip: next_offset of the reply before, or left out for the first page"`
}

type readViewArgs struct {
	View string `json:"view" jsonschema:"the view's name, as list_views gives it"`
	pageArgs
}

type findTasksArgs struct {
	Collection string    `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Filter     filterArg `json:"filter,omitzero" jsonschema:"which tasks to give"`
	Search     string    `json:"search,omitzero" jsonschema:"words that must all be somewhere in the task: its title, body or any column, case ignored, parts of words included"`
	Sort       []sortArg `json:"sort,omitzero" jsonschema:"the order, first key first; tasks come in the order they were created without it"`
	pageArgs
}

// A tasksResult is a list of tasks.
type tasksResult struct {
	View       string `json:"view,omitzero"`
	Collection string `json:"collection"`
	page
	// LeftOut counts the collection's other tasks, which tells an empty
	// collection from a strict filter.
	LeftOut  int          `json:"left_out,omitzero"`
	DoneWhen *doneResult  `json:"done_when,omitzero"`
	Tasks    []taskResult `json:"tasks"`
}

func (s *server) readView(ctx context.Context, in readViewArgs) (any, error) {
	v, err := s.view(ctx, in.View)
	if err != nil {
		return nil, err
	}
	r, err := s.svc.QueryView(ctx, v.ID, s.opts.Query)
	if err != nil {
		return nil, err
	}
	if r.View.Type == todo.ViewNumber {
		return numberShown(r), nil
	}
	cols := []todo.ViewColumn{} // a checklist shows titles alone
	if r.View.Type == todo.ViewTable {
		cols = visible(r.Columns)
	}
	out, err := s.tasks(r, in.pageArgs, cols)
	if err != nil {
		return nil, err
	}
	out.View = r.View.Name
	return out, nil
}

// numberShown is what a Number view's widget shows.
func numberShown(r todo.ViewResult) any {
	n := r.View.Number
	text := "no value: none of its tasks has one"
	if r.Number != nil {
		text = n.Prefix + strconv.FormatFloat(*r.Number, 'f', -1, 64) + n.Suffix
	}
	return struct {
		View       string   `json:"view"`
		Collection string   `json:"collection"`
		Title      string   `json:"title,omitzero"`
		Number     *float64 `json:"number,omitzero"`
		Shown      string   `json:"shown"`
		Of         string   `json:"of"`
	}{r.View.Name, r.Collection.Name, n.Title, r.Number, text,
		strings.ToLower(n.Aggregate.String()) + " over " + strconv.Itoa(len(r.Tasks)) + " tasks; find_tasks with the view's filter lists them"}
}

func (s *server) findTasks(ctx context.Context, in findTasksArgs) (any, error) {
	c, err := s.collection(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	t, err := s.table(ctx, c)
	if err != nil {
		return nil, err
	}
	q := todo.TaskQuery{Search: in.Search}
	if q.Filter, err = s.filter(t, in.Filter); err != nil {
		return nil, err
	}
	if q.Sorts, err = t.sorts(in.Sort); err != nil {
		return nil, err
	}
	r, err := s.svc.FindTasks(ctx, c.ID, q, s.opts.Query)
	if err != nil {
		return nil, err
	}
	r.View.Check = todo.DefaultCheck(t.custom)
	return s.tasks(r, in.pageArgs, shown(t.custom))
}

// visible returns the columns of cols that aren't hidden.
func visible(cols []todo.ViewColumn) []todo.ViewColumn {
	var out []todo.ViewColumn
	for _, c := range cols {
		if !c.Hidden {
			out = append(out, c)
		}
	}
	return out
}

// tasks returns the page of r's tasks that args asks for, with the values
// of cols unless it names others.
func (s *server) tasks(r todo.ViewResult, args pageArgs, cols []todo.ViewColumn) (*tasksResult, error) {
	t := table{Collection: r.Collection}
	for _, c := range r.Columns {
		if todo.IsCustom(c.ID) {
			t.custom = append(t.custom, c.Column)
		}
	}
	if len(args.Columns) > 0 {
		cols = nil
		for _, name := range args.Columns {
			c, err := t.column(name)
			if err != nil {
				return nil, err
			}
			cols = append(cols, todo.ViewColumn{Column: c})
		}
	}
	_, checks := r.CheckColumn()
	list, p, err := paged(r.Tasks, args.Offset, func(task todo.Task) taskResult {
		tr := listed(task, cols)
		if checks {
			tr.Done = new(r.Checked(task))
		}
		return tr
	})
	if err != nil {
		return nil, err
	}
	return &tasksResult{Collection: r.Collection.Name, page: p, LeftOut: r.Hidden, DoneWhen: t.doneWhen(r.View.Check), Tasks: list}, nil
}

type readTaskArgs struct {
	ID todo.TaskID `json:"id" jsonschema:"the task's ID, as the tools that list tasks give it"`
}

func (s *server) readTask(ctx context.Context, in readTaskArgs) (any, error) {
	task, err := s.svc.GetTask(ctx, in.ID, s.opts.Query)
	if err != nil {
		return nil, err
	}
	t, err := s.tables().of(ctx, task.CollectionID)
	if err != nil {
		return nil, err
	}
	views, err := s.svc.MatchingViews(ctx, in.ID, s.opts.Query)
	if err != nil {
		return nil, err
	}
	r := t.whole(task)
	r.Done = t.done(todo.DefaultCheck(t.custom), task)
	for _, v := range views {
		r.Views = append(r.Views, v.Name)
	}
	return r, nil
}

// refineOffset bounds a schema's offset.
func refineOffset(sc *jsonschema.Schema) { sc.Properties["offset"].Minimum = new(0.0) }
