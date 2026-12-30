package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addColumnTools() {
	addTool(s, tool{
		name: "add_columns", title: "Add columns", effect: adds,
		description: `Adds columns to a collection that exists, after its others; tasks already there start with them empty. ` +
			`Example: {"collection":"Work","columns":[{"name":"Due","type":"date","default":"today"},{"name":"Tags","type":"multi_select","options":["Home","Errand"],"colors":{"Errand":"red"}}]}. ` + severalNote,
		refine: func(sc *jsonschema.Schema) { several(sc.Properties["columns"]) },
	}, s.addColumns)
	addTool(s, tool{
		name: "edit_columns", title: "Edit columns", effect: replaces,
		description: `Renames columns, sets or clears what they start as in new tasks (their default), and chooses whether a date column shows past dates as overdue. Only what is named changes, and no task does. ` +
			`Example: {"collection":"Work","columns":[{"column":"Due","name":"Deadline","default":"tomorrow"},{"column":"Size","default":null}]}. ` +
			`For options and statuses use edit_options, for the type or time of day change_column_type, and for the built-in columns edit_collection. ` + severalNote,
		refine: func(sc *jsonschema.Schema) { several(sc.Properties["columns"]) },
	}, s.editColumns)
	addTool(s, tool{
		name: "edit_options", title: "Edit options and statuses", effect: replaces,
		description: `Adds, renames, colors and moves the options of one select or multi_select column, or the statuses and categories of one status column. Name only those that change: the others stay, and nothing is deleted (delete_options does that). Tasks and views follow a rename. ` +
			`The changes are made in order, and saved together or not at all. Example: {"collection":"Work","column":"Status","changes":[{"action":"add","option":"Blocked","to_category":"In progress"},` +
			`{"action":"rename","option":"Doing","new_name":"Working"},{"action":"color","option":"Blocked","color":"orange"},{"action":"move","option":"Blocked","before":"Working"},{"action":"add","category":"Paused","before":"Complete"}]}.`,
		refine: func(sc *jsonschema.Schema) {
			changes := several(sc.Properties["changes"])
			changes.Items.Properties["action"].Enum = []any{actAdd, actRename, actMove, actColor}
		},
	}, s.editOptions)
	addTool(s, tool{
		name: "change_column_type", title: "Change a column's type", effect: replaces,
		description: `Changes the type of a column, or turns a date column's time of day on or off. Values are never converted: a new type deletes the column's value from every task and its default, and takes it out of views' filters and sorts and out of done_when, for good. ` +
			`Turning the time of day off cuts it from every date; give "type":"date","has_time":false for that. ` + twoStepNote + ` Where nothing can be lost (a time of day turned on, or off with no date that has one), the first call does it.`,
	}, s.changeColumnType)
	addTool(s, tool{
		name: "delete_columns", title: "Delete columns", effect: replaces,
		description: "Moves columns of a collection to the Trash, each with its value in every task, from where restore_from_trash brings them back for 30 days. The reply says how many tasks had a value, which views used it, and whether the collection loses its done_when, which comes back with the column. The built-in columns can't be deleted. " + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["columns"]) },
	}, s.deleteColumns)
	addTool(s, tool{
		name: "delete_options", title: "Delete options and statuses", effect: replaces,
		description: "Deletes options of a select or multi_select column, or statuses and categories of a status column, for good: tasks lose them, and so do views' filters. A category goes with its statuses: to keep those, first move them to another with edit_options. " + twoStepNote,
	}, s.deleteOptions)
}

// columnKind is a type of column with its settings, in the form
// list_collections gives them.
type columnKind struct {
	Type       todo.ColumnType  `json:"type" jsonschema:"what it holds: text, number, checkbox, date, select (one of its options), multi_select (several of them) or status (how far along a task is)"`
	HasTime    *bool            `json:"has_time,omitzero" jsonschema:"for a date column: whether its dates can have a time of day; false if left out"`
	Options    []string         `json:"options,omitzero" jsonschema:"for a select or multi_select column: its options, in order"`
	Categories []categoryResult `json:"categories,omitzero" jsonschema:"for a status column: its statuses in their categories, in order; left out, it gets Not started (To do), In progress (Doing) and Complete (Done, Cancelled)"`
	// Colors are the options' and statuses' by label, as their lists hold
	// labels alone.
	Colors map[string]todo.Color `json:"colors,omitzero" jsonschema:"the color of options or statuses, by name: none shows one as plain text. One left out gets a color by itself, so give one only if the user wants it"`
}

// column returns a column of kind k with the given name.
func (k columnKind) column(name string) (todo.Column, error) {
	c := todo.Column{Name: name, Type: k.Type, HasTime: k.HasTime != nil && *k.HasTime}
	switch {
	case c.HasTime && k.Type != todo.TypeDate:
		return c, fmt.Errorf("column %q: only a date column has a time of day: leave out has_time", name)
	case len(k.Options) > 0 && k.Type == todo.TypeStatus:
		return c, fmt.Errorf("column %q: a status column's statuses go in categories, such as %s", name, `[{"name":"Not started","statuses":["To do"]},{"name":"Complete","statuses":["Done"]}]`)
	case len(k.Options) > 0 && k.Type != todo.TypeSelect && k.Type != todo.TypeMultiSelect:
		return c, fmt.Errorf("column %q: only a select or multi_select column has options", name)
	case len(k.Categories) > 0 && k.Type != todo.TypeStatus:
		return c, fmt.Errorf("column %q: only a status column has categories", name)
	case len(k.Colors) > 0 && k.Type != todo.TypeSelect && k.Type != todo.TypeMultiSelect && k.Type != todo.TypeStatus:
		return c, fmt.Errorf("column %q: only a select, multi_select or status column has colors", name)
	}
	for _, l := range k.Options {
		c.Options = append(c.Options, todo.Option{Label: l})
	}
	for _, g := range k.Categories {
		cat := todo.Category{Name: g.Name}
		for _, l := range g.Statuses {
			cat.Statuses = append(cat.Statuses, todo.Option{Label: l})
		}
		c.Categories = append(c.Categories, cat)
	}
	return c, k.color(&c)
}

// color gives c's options and statuses their colors.
func (k columnKind) color(c *todo.Column) error {
	if len(k.Colors) > 0 && c.Type == todo.TypeStatus && len(c.Categories) == 0 {
		c.Categories = todo.DefaultCategories()
	}
	given := map[todo.OptionID]string{}
	of := numbered(*c) // the IDs are only to tell them apart
	for _, name := range slices.Sorted(maps.Keys(k.Colors)) {
		o, err := option(of, name)
		if err != nil {
			return fmt.Errorf("colors of column %q: %w", c.Name, err)
		}
		if given[o.ID] != "" {
			return fmt.Errorf("colors of column %q: %q and %q are the same option", c.Name, given[o.ID], name)
		}
		given[o.ID] = name
	}
	set := func(to, numbered []todo.Option) {
		for i, o := range numbered {
			if name := given[o.ID]; name != "" {
				to[i].Color = k.Colors[name]
			}
		}
	}
	set(c.Options, of.Options)
	for i := range c.Categories {
		set(c.Categories[i].Statuses, of.Categories[i].Statuses)
	}
	return nil
}

// withColors has the service make c, a column of kind k, with do. The service
// fills in a status column's usual categories itself, and only then may the
// column become what marks the collection's tasks done, so when k has colors
// but no categories, the colors are given once the column is there.
func (s *server) withColors(ctx context.Context, k columnKind, c todo.Column, do func(context.Context, todo.Column) (todo.Column, error)) (todo.Column, error) {
	if k.Type != todo.TypeStatus || len(k.Categories) > 0 || len(k.Colors) == 0 {
		return do(ctx, c)
	}
	c.Categories = nil
	made, err := do(ctx, c)
	if err != nil {
		return made, err
	}
	colored := made
	if err = k.color(&colored); err == nil {
		colored, err = s.svc.UpdateColumn(ctx, colored)
	}
	if err != nil {
		return made, fmt.Errorf("column %q is a status column now, but setting its colors failed: %w", made.Name, err)
	}
	return colored, nil
}

type columnArg struct {
	Name string `json:"name" jsonschema:"its name, which no other column of the collection has"`
	columnKind
	Overdue bool  `json:"overdue,omitzero" jsonschema:"for a date column such as a due date: whether a date before today is shown in the warning color while its task isn't done; false if left out"`
	Default given `json:"default,omitzero" jsonschema:"what it starts as in new tasks: a value as add_tasks takes it. In a date column, words such as today, tomorrow or next monday are counted from the day each task is added"`
}

// newColumn reads a, a column to add to c, and reports what is wrong with
// it that can be told before it is added.
func (s *server) newColumn(c todo.Collection, a columnArg) (todo.Column, error) {
	col, err := a.column(a.Name)
	if err != nil {
		return col, err
	}
	if a.Overdue && a.Type != todo.TypeDate {
		return col, fmt.Errorf("column %q: only a date column has overdue dates: leave out overdue", a.Name)
	}
	col.Overdue = a.Overdue
	for _, b := range c.BuiltIns() {
		if strings.EqualFold(b.Name, strings.TrimSpace(a.Name)) {
			return col, fmt.Errorf("column %q is built in: every collection has it, so leave it out or choose another name", b.Name)
		}
	}
	if a.Default.set {
		_, err = s.defaultValue(numbered(col), a.Default.value)
	}
	return col, err
}

// numbered returns c, a column not yet added, with IDs for its options, so
// that values can be read for it.
func numbered(c todo.Column) todo.Column {
	if c.Type == todo.TypeStatus && len(c.Categories) == 0 {
		c.Categories = todo.DefaultCategories()
	}
	var id todo.OptionID
	number := func(opts []todo.Option) []todo.Option {
		opts = slices.Clone(opts)
		for i := range opts {
			id++
			opts[i].ID = id
		}
		return opts
	}
	c.Options = number(c.Options)
	c.Categories = slices.Clone(c.Categories)
	for i, k := range c.Categories {
		c.Categories[i].Statuses = number(k.Statuses)
	}
	return c
}

// addColumn adds a to c, with its default.
func (s *server) addColumn(ctx context.Context, c todo.Collection, a columnArg) (columnResult, error) {
	col, err := s.newColumn(c, a)
	if err != nil {
		return columnResult{}, err
	}
	col.CollectionID = c.ID
	if col, err = s.withColors(ctx, a.columnKind, col, s.svc.AddColumn); err != nil {
		return columnResult{}, err
	}
	if a.Default.set {
		d, err := s.defaultValue(col, a.Default.value)
		if err == nil {
			c, err = s.svc.SetDefault(ctx, col.ID, d)
		}
		if err != nil {
			return columnResult{}, fmt.Errorf("column %q was added, but setting its default failed: %w", col.Name, err)
		}
	}
	return table{Collection: c}.columnResult(col), nil
}

type addColumnsArgs struct {
	Collection string      `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Columns    []columnArg `json:"columns" jsonschema:"the new columns, in order"`
}

func (s *server) addColumns(ctx context.Context, in addColumnsArgs) (any, error) {
	c, err := s.collection(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	t, err := s.table(ctx, c)
	if err != nil {
		return nil, err
	}
	b, err := each(ctx, "added", in.Columns, func(a columnArg) any { return a.Name }, func(a columnArg) (any, error) { return s.addColumn(ctx, c, a) })
	if err != nil {
		return nil, err
	}
	addsStatus := slices.ContainsFunc(b.done, func(r any) bool { return r.(columnResult).Type == todo.TypeStatus })
	if !addsStatus {
		return b, nil
	}
	if done := t.doneWhen(t.Check); done != nil {
		if done.Status == "" && done.Category == "" {
			b.warn(fmt.Sprintf("%s still has its checkbox %q as well as the new status, and the checkbox is what marks its tasks done. If the user wants the status to do it, set done_when with edit_collection, and delete_columns takes the checkbox away.", c.Name, done.Column))
		}
		return b, nil
	}
	// It had none, so a status with the usual categories marks tasks done now.
	if len(b.unsure) > 0 || len(b.notTried) > 0 {
		return b, nil
	}
	if t, err = s.tables().of(ctx, c.ID); err != nil {
		return b, nil // the columns are there
	}
	if done := t.doneWhen(t.Check); done != nil {
		b.warn(fmt.Sprintf("Category %q of %q marks the tasks of %s done from now, as it had no done_when; edit_collection changes that. Views there are stay as they are.", done.Category, done.Column, c.Name))
	} else {
		b.warn(t.doneNote())
	}
	return b, nil
}

type columnEdit struct {
	Column  string `json:"column" jsonschema:"the column's name now"`
	Name    string `json:"name,omitzero" jsonschema:"a new name for it"`
	Default given  `json:"default,omitzero" jsonschema:"what it starts as in new tasks, as add_columns takes it; null for nothing"`
	Overdue *bool  `json:"overdue,omitzero" jsonschema:"for a date column: whether a date before today is shown in the warning color while its task isn't done"`
}

type editColumnsArgs struct {
	Collection string       `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Columns    []columnEdit `json:"columns"`
}

func (s *server) editColumns(ctx context.Context, in editColumnsArgs) (any, error) {
	c, err := s.collection(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	s.saving.Lock()
	defer s.saving.Unlock()
	ts := s.tables()
	return each(ctx, "edited", in.Columns, func(e columnEdit) any { return e.Column }, func(e columnEdit) (any, error) {
		if e.Name == "" && !e.Default.set && e.Overdue == nil {
			return nil, errors.New("nothing to change was given: name a name, a default or overdue")
		}
		t, err := ts.fresh(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		col, err := t.customColumn(e.Column)
		if err != nil {
			return nil, err
		}
		if e.Overdue != nil && col.Type != todo.TypeDate {
			return nil, fmt.Errorf("column %q is a %s column: only a date column has overdue dates", col.Name, col.Type)
		}
		var d todo.Default
		if e.Default.set {
			if d, err = s.defaultValue(col, e.Default.value); err != nil {
				return nil, err
			}
		}
		var r savedColumn
		if e.Name != "" || e.Overdue != nil {
			changed := col
			if e.Name != "" {
				changed.Name = e.Name
			}
			if e.Overdue != nil {
				changed.Overdue = *e.Overdue
			}
			if r, err = s.saveColumn(ctx, t, col, changed); err != nil {
				return nil, err
			}
			col = r.column
		}
		if e.Default.set {
			if t.Collection, err = s.svc.SetDefault(ctx, col.ID, d); err != nil {
				switch {
				case e.Name != "" && e.Overdue != nil:
					err = fmt.Errorf("it was renamed to %q and overdue was set, but setting its default failed: %w", col.Name, err)
				case e.Name != "":
					err = fmt.Errorf("it was renamed to %q, but setting its default failed: %w", col.Name, err)
				case e.Overdue != nil:
					err = fmt.Errorf("overdue was set, but setting its default failed: %w", err)
				}
				return nil, err
			}
		}
		r.columnResult = t.columnResult(col)
		return r, nil
	})
}

// customColumn returns t's custom column called name: only those can be
// changed beyond their name.
func (t table) customColumn(name string) (todo.Column, error) {
	c, err := t.column(name)
	if err == nil && !todo.IsCustom(c.ID) {
		err = fmt.Errorf("column %q is built in: it can't be deleted or have its type changed. edit_collection renames it, with built_in_columns, and sets the body's default, with default_body", c.Name)
	}
	return c, err
}

// A savedColumn is a column just changed, as a reply gives it.
type savedColumn struct {
	columnResult
	// Warning says that another client's change may have been undone.
	Warning string `json:"warning,omitzero"`
	// DoneWhen is the collection's own, when the change set it.
	DoneWhen *doneResult `json:"collection_done_when_now,omitzero"`

	column todo.Column
}

// saveColumn saves c in place of old, as which it was read from t just
// before. s.saving must be held.
//
// The service takes a column whole, so an option that another client added
// since old was read goes again, as if c deleted it. That is a moment, and
// it shows when c adds one itself: the service numbers new options on from
// the last one there is. One it renamed or moved can't be told.
func (s *server) saveColumn(ctx context.Context, t table, old, c todo.Column) (savedColumn, error) {
	saved, err := s.svc.UpdateColumn(ctx, c)
	if err != nil {
		if errors.Is(err, todo.ErrInvalid) || errors.Is(err, todo.ErrNotFound) {
			now, readErr := s.svc.ListColumns(ctx, t.ID)
			if i := slices.IndexFunc(now, func(n todo.Column) bool { return n.ID == old.ID }); readErr == nil && (i < 0 || !reflect.DeepEqual(now[i], old)) {
				err = fmt.Errorf("column %q was changed or deleted from somewhere else at the same moment, so nothing was changed (%w). Look at it with list_collections, and try again if it is still needed", old.Name, err)
			}
		}
		return savedColumn{}, err
	}
	r := savedColumn{columnResult: t.columnResult(saved), column: saved}
	if skips(optionIDs(old), optionIDs(saved)) || skips(categoryIDs(old), categoryIDs(saved)) {
		r.Warning = "This column was changed from somewhere else at the same moment, and an option, status or category added there is gone again. Tell the user, and add it back if they know which."
	}
	return r, nil
}

func optionIDs(c todo.Column) []int64 {
	var out []int64
	for _, o := range slices.Concat(c.Options, c.Statuses()) {
		out = append(out, int64(o.ID))
	}
	return out
}

func categoryIDs(c todo.Column) []int64 {
	var out []int64
	for _, k := range c.Categories {
		out = append(out, int64(k.ID))
	}
	return out
}

// skips reports whether the IDs in now that aren't in old leave out any
// that would have come next after old's.
func skips(old, now []int64) bool {
	last := slices.Max(append(old, 0))
	added := slices.DeleteFunc(slices.Clone(now), func(id int64) bool { return slices.Contains(old, id) })
	return len(added) > 0 && slices.Max(added) > last+int64(len(added))
}

type deleteColumnsArgs struct {
	Collection string   `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Columns    []string `json:"columns" jsonschema:"the columns' names"`
}

func (s *server) deleteColumns(ctx context.Context, in deleteColumnsArgs) (any, error) {
	c, err := s.collection(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	s.saving.Lock()
	defer s.saving.Unlock()
	ts := s.tables()
	return each(ctx, "moved_to_trash", in.Columns, func(name string) any { return name }, func(name string) (any, error) {
		t, err := ts.fresh(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		col, err := t.customColumn(name)
		if err != nil {
			return nil, err
		}
		usedBy, err := s.viewsThat(ctx, t, refersTo(col))
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteColumn(ctx, col.ID); err != nil {
			return nil, err
		}
		r := s.deleted(ctx, todo.InTrash(col.ID), col.Name)
		r.UsedBy = usedBy
		if t.Check.Column == col.ID {
			r.DoneWhen = t.doneWhen(t.Check)
		}
		return r, nil
	})
}

// viewsThat returns the names of t's views that lose something, as loses
// says.
func (s *server) viewsThat(ctx context.Context, t table, loses func(todo.View) bool) ([]string, error) {
	views, err := s.svc.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, v := range views {
		if v.Collection == t.ID && loses(v) {
			names = append(names, v.Name)
		}
	}
	return names, nil
}

// refersTo reports whether a view has a filter, sort, number or Done when
// by c. Its place in the view is no loss.
func refersTo(c todo.Column) func(todo.View) bool {
	return func(v todo.View) bool {
		v.Columns, v.Pin = nil, 0
		_, n := v.DropRefs(func(id todo.ColumnID) bool { return id == c.ID })
		return n > 0
	}
}
