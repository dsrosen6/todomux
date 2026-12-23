package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// What an [optionChange] does.
const (
	actAdd    = "add"
	actRename = "rename"
	actMove   = "move"
	actColor  = "color"
)

// An optionChange is one change to a column's options, statuses or
// categories. None deletes: see [server.deleteOptions].
type optionChange struct {
	Action     string     `json:"action" jsonschema:"what to do"`
	Option     string     `json:"option,omitzero" jsonschema:"the option or status to add, rename, move or color"`
	Category   string     `json:"category,omitzero" jsonschema:"in place of option: the category of statuses to add, rename or move"`
	NewName    string     `json:"new_name,omitzero" jsonschema:"for rename: the new name"`
	Color      todo.Color `json:"color,omitzero" jsonschema:"for color, which needs it, and add: its color; none shows it as plain text. An option added without one gets a color by itself"`
	ToCategory string     `json:"to_category,omitzero" jsonschema:"for adding or moving a status: the category it goes in. Adding one needs this or before"`
	Before     string     `json:"before,omitzero" jsonschema:"for add and move: the option, status or category it goes in front of; it goes last without it"`
}

type editOptionsArgs struct {
	Collection string         `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Column     string         `json:"column" jsonschema:"the column's name"`
	Changes    []optionChange `json:"changes" jsonschema:"the changes, in order"`
}

func (s *server) editOptions(ctx context.Context, in editOptionsArgs) (any, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	t, c, err := s.columnOf(ctx, in.Collection, in.Column)
	if err != nil {
		return nil, err
	}
	l, err := optionsOf(c)
	if err != nil {
		return nil, err
	}
	for i, ch := range in.Changes {
		if err := l.change(ch); err != nil {
			return nil, fmt.Errorf("change %d (%s %q): %w. Nothing was changed", i+1, ch.Action, ch.Option+ch.Category, err)
		}
	}
	return changeOne(ctx, c, func() (savedColumn, error) { return s.saveColumn(ctx, t, c, l.column()) })
}

// columnOf returns a collection and its custom column called column, as
// they are now.
func (s *server) columnOf(ctx context.Context, collection, column string) (table, todo.Column, error) {
	var none todo.Column
	c, err := s.collection(ctx, collection)
	if err != nil {
		return table{}, none, err
	}
	t, err := s.table(ctx, c)
	if err != nil {
		return t, none, err
	}
	col, err := t.customColumn(column)
	return t, col, err
}

// An optionList is a column's options being changed. Those of a Select or
// Multi-select column are the only group; a Status column's groups are its
// categories.
type optionList struct {
	of     todo.Column
	groups []todo.Category
}

// optionsOf returns c's options to change, leaving c as it is.
func optionsOf(c todo.Column) (*optionList, error) {
	switch c.Type {
	case todo.TypeSelect, todo.TypeMultiSelect:
		return &optionList{c, []todo.Category{{Statuses: slices.Clone(c.Options)}}}, nil
	case todo.TypeStatus:
		l := &optionList{c, slices.Clone(c.Categories)}
		for i := range l.groups {
			l.groups[i].Statuses = slices.Clone(l.groups[i].Statuses)
		}
		return l, nil
	}
	return nil, fmt.Errorf("column %q is a %s column, which has no options or statuses", c.Name, c.Type)
}

func (l *optionList) isStatus() bool { return l.of.Type == todo.TypeStatus }

// column returns the column with its options as they are now.
func (l *optionList) column() todo.Column {
	c := l.of
	if l.isStatus() {
		c.Categories = l.groups
	} else {
		c.Options = l.groups[0].Statuses
	}
	return c
}

// find returns the group and place of the option called name.
func (l *optionList) find(name string) (group, at int, err error) {
	o, err := option(l.column(), name)
	if err != nil {
		return 0, 0, err
	}
	for g := range l.groups {
		if i := slices.Index(l.groups[g].Statuses, o); i >= 0 {
			return g, i, nil
		}
	}
	return 0, 0, fmt.Errorf("no option %q", name) // unreachable: option found it
}

// group returns the place of the category called name.
func (l *optionList) group(name string) (int, error) {
	k, err := category(l.column(), name)
	if err != nil {
		return 0, err
	}
	return slices.IndexFunc(l.groups, func(g todo.Category) bool { return g.Name == k.Name }), nil
}

// insert puts o in front of the option called before or, without it, last
// in the category called to, or in group home without that.
func (l *optionList) insert(o todo.Option, to, before string, home int) error {
	if to != "" {
		var err error
		if home, err = l.group(to); err != nil {
			return err
		}
	}
	at := len(l.groups[home].Statuses)
	if before != "" {
		g, i, err := l.find(before)
		if err != nil {
			return err
		}
		if to != "" && g != home {
			return fmt.Errorf("%q isn't in category %q: leave out to_category, or name one that is for before", before, to)
		}
		home, at = g, i
	}
	l.groups[home].Statuses = slices.Insert(l.groups[home].Statuses, at, o)
	return nil
}

// change makes ch.
func (l *optionList) change(ch optionChange) error {
	switch {
	case (ch.Option == "") == (ch.Category == ""):
		return errors.New("name either an option (or status) or a category")
	case !l.isStatus() && (ch.Category != "" || ch.ToCategory != ""):
		return errors.New("only a status column has categories")
	case ch.Category != "" && ch.ToCategory != "":
		return errors.New("to_category is where a status goes: to place a category, use before")
	case (ch.Action == actRename) != (ch.NewName != ""):
		return errors.New("new_name goes with rename, and rename needs it")
	case ch.Action == actRename && (ch.ToCategory != "" || ch.Before != ""):
		return errors.New("a rename doesn't move: use another change with action move")
	case ch.Category != "" && (ch.Color != "" || ch.Action == actColor):
		return errors.New("only options and statuses have colors, not categories")
	case ch.Action == actColor && ch.Color == "":
		return errors.New("color needs a color; none takes it away")
	case ch.Color != "" && ch.Action != actColor && ch.Action != actAdd:
		return errors.New("color goes with add and color: use another change with action color")
	case ch.Action == actColor && (ch.ToCategory != "" || ch.Before != ""):
		return errors.New("a color doesn't move: use another change with action move")
	case ch.Category != "":
		return l.changeCategory(ch)
	}
	if ch.Action == actAdd {
		if _, _, err := l.find(ch.Option); err == nil {
			return errors.New("there is one called that already")
		}
		if l.isStatus() && ch.ToCategory == "" && ch.Before == "" {
			return fmt.Errorf("say which category it goes in with to_category, one of %s", quoted(categoryNames(l.groups)))
		}
		return l.insert(todo.Option{Label: ch.Option, Color: ch.Color}, ch.ToCategory, ch.Before, 0)
	}
	g, i, err := l.find(ch.Option)
	if err != nil {
		return err
	}
	switch ch.Action {
	case actRename:
		l.groups[g].Statuses[i].Label = strings.TrimSpace(ch.NewName)
		return nil
	case actColor:
		l.groups[g].Statuses[i].Color = ch.Color
		return nil
	}
	if ch.Before != "" {
		if bg, bi, err := l.find(ch.Before); err == nil && bg == g && bi == i {
			return errors.New("it can't go before itself")
		}
	}
	o := l.groups[g].Statuses[i]
	l.groups[g].Statuses = slices.Delete(l.groups[g].Statuses, i, i+1)
	return l.insert(o, ch.ToCategory, ch.Before, g)
}

// changeCategory makes ch, a change to a category.
func (l *optionList) changeCategory(ch optionChange) error {
	i, err := l.group(ch.Category)
	k := todo.Category{Name: ch.Category}
	switch {
	case ch.Action == actAdd && err == nil:
		return errors.New("there is one called that already")
	case ch.Action == actAdd:
	case err != nil:
		return err
	case ch.Action == actRename:
		l.groups[i].Name = strings.TrimSpace(ch.NewName)
		return nil
	default:
		if at, err := l.group(ch.Before); ch.Before != "" && err == nil && at == i {
			return errors.New("it can't go before itself")
		}
		k = l.groups[i]
		l.groups = slices.Delete(l.groups, i, i+1)
	}
	at := len(l.groups)
	if ch.Before != "" {
		if at, err = l.group(ch.Before); err != nil {
			return err
		}
	}
	l.groups = slices.Insert(l.groups, at, k)
	return nil
}

func categoryNames(ks []todo.Category) []string {
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = k.Name
	}
	return out
}

// A changeLoss is the first step's reply of a change to a column that
// can't be undone: what would be lost, counted as the app's own question
// counts it, over every task of the collection.
type changeLoss struct {
	Would string `json:"would"`
	// Tasks counts those that lose something, of All.
	Tasks int `json:"tasks_losing_something"`
	All   int `json:"tasks_in_collection"`
	// ByOption counts the tasks that have each option deleted.
	ByOption fields `json:"tasks_by_option,omitzero"`
	// Default is the default lost, in whole or in part.
	Default any      `json:"default_lost,omitzero"`
	Views   []string `json:"views_losing_a_filter_sort_or_done_when,omitzero"`
	// DoneWhen is the collection's own, when it goes.
	DoneWhen *doneResult `json:"collection_done_when_lost,omitzero"`
	Code     string      `json:"code"`
	Next     string      `json:"next"`

	// tasks are those that lose something, for the code.
	tasks []todo.TaskID
}

// loses works out what changing c, a column of t, takes: from tasks, the
// values for which value is true, and from views what view says.
func (s *server) loses(ctx context.Context, t table, c todo.Column, value func(todo.Value) bool, view func(todo.View) bool) (changeLoss, []todo.Task, error) {
	var l changeLoss
	r, err := s.svc.FindTasks(ctx, t.ID, todo.TaskQuery{}, s.opts.Query())
	if err != nil {
		return l, nil, err
	}
	var losing []todo.Task
	for _, task := range r.Tasks {
		if v, ok := task.Values[c.ID]; ok && value(v) {
			losing = append(losing, task)
			l.tasks = append(l.tasks, task.ID)
		}
	}
	l.Tasks, l.All = len(losing), len(r.Tasks)
	if d := t.Defaults[c.ID]; !d.IsZero() && value(d.Value) {
		l.Default = t.columnResult(c).Default
	}
	// The collection's own goes as that of a view with nothing else does.
	if view(todo.View{Check: t.Check}) {
		l.DoneWhen = t.doneWhen(t.Check)
	}
	l.Views, err = s.viewsThat(ctx, t, view)
	return l, losing, err
}

// twoSteps is the rest of a tool that changes column c to changed, losing
// l: without code it describes that, and with the right one does it.
func (s *server) twoSteps(ctx context.Context, tool, code string, c, changed todo.Column, l changeLoss, do func() (savedColumn, error)) (any, error) {
	what := struct {
		From, To todo.Column
		Tasks    []todo.TaskID
		Default  any
		Views    []string
		DoneWhen *doneResult
	}{c, changed, l.tasks, l.Default, l.Views, l.DoneWhen}
	if code == "" {
		l.Code, l.Next = s.codes.ask(tool, what), fmt.Sprintf(twoStepNext, tool)
		return l, nil
	}
	if err := s.codes.take(code, tool, what); err != nil {
		return nil, err
	}
	return changeOne(ctx, c, do)
}

// changeOne makes the one change do to column c, and reports it as
// several are, its reply lost included.
func changeOne(ctx context.Context, c todo.Column, do func() (savedColumn, error)) (any, error) {
	return each(ctx, "changed", []todo.Column{c}, func(c todo.Column) any { return c.Name }, func(todo.Column) (any, error) { return do() })
}

type changeTypeArgs struct {
	Collection string `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Column     string `json:"column" jsonschema:"the column's name"`
	columnKind
	Code string `json:"code,omitzero" jsonschema:"the code the first call gave; leave it out of the first call"`
}

func (s *server) changeColumnType(ctx context.Context, in changeTypeArgs) (any, error) {
	const name = "change_column_type"
	s.saving.Lock()
	defer s.saving.Unlock()
	t, c, err := s.columnOf(ctx, in.Collection, in.Column)
	if err != nil {
		return nil, err
	}
	changed, err := in.column(c.Name)
	if err != nil {
		return nil, err
	}
	if in.Type == c.Type {
		return s.changeTime(ctx, name, in, t, c)
	}
	l, _, err := s.loses(ctx, t, c, func(todo.Value) bool { return true }, refersTo(c))
	if err != nil {
		return nil, err
	}
	lost := "no task has a value in it"
	if l.Tasks > 0 {
		lost = fmt.Sprintf("this deletes its value from %s", countTasks(l.Tasks))
	}
	l.Would = fmt.Sprintf("change column %q of %s from %s to %s: %s", c.Name, t.Name, c.Type, in.Type, lost)
	changed.ID, changed.CollectionID = c.ID, c.CollectionID
	return s.twoSteps(ctx, name, in.Code, c, changed, l, func() (savedColumn, error) {
		saved, err := s.withColors(ctx, in.columnKind, changed, s.svc.ChangeColumnType)
		if err != nil {
			return savedColumn{}, err
		}
		r := savedColumn{columnResult: table{}.columnResult(saved)}
		// A new status column may mark the collection's tasks done from now.
		if t, err := s.tables().of(ctx, t.ID); err == nil && t.Check.Column == saved.ID {
			r.DoneWhen = t.doneWhen(t.Check)
		}
		return r, nil
	})
}

// changeTime turns the time of day of c on or off, which is all that
// giving a column its own type can do. As in the app, only turning it off
// where some date has one needs a second step.
func (s *server) changeTime(ctx context.Context, name string, in changeTypeArgs, t table, c todo.Column) (any, error) {
	switch c.Type {
	case todo.TypeDate:
	case todo.TypeSelect, todo.TypeMultiSelect, todo.TypeStatus:
		return nil, fmt.Errorf("column %q is a %s column already. To change its options or statuses, use edit_options", c.Name, c.Type)
	default:
		return nil, fmt.Errorf("column %q is a %s column already: nothing would change", c.Name, c.Type)
	}
	if in.HasTime == nil || *in.HasTime == c.HasTime {
		return nil, fmt.Errorf("column %q is a date column already, with has_time %t: nothing would change", c.Name, c.HasTime)
	}
	changed := c
	changed.HasTime = *in.HasTime
	do := func() (savedColumn, error) {
		r, err := s.saveColumn(ctx, t, c, changed)
		if err != nil {
			return r, err
		}
		// The default may have lost its time too.
		if t, err := s.tables().of(ctx, t.ID); err == nil {
			r.columnResult = t.columnResult(r.column)
		}
		return r, nil
	}
	if changed.HasTime {
		return changeOne(ctx, c, do)
	}
	hasTime := func(v todo.Value) bool { d, ok := v.(todo.Date); return ok && d.HasTime }
	l, _, err := s.loses(ctx, t, c, hasTime, func(todo.View) bool { return false })
	if err != nil {
		return nil, err
	}
	if l.Tasks == 0 && in.Code == "" {
		return changeOne(ctx, c, do)
	}
	l.Would = fmt.Sprintf("turn off the time of day in column %q of %s: the dates of %s lose their time and stay as days", c.Name, t.Name, countTasks(l.Tasks))
	return s.twoSteps(ctx, name, in.Code, c, changed, l, do)
}

// countTasks is n tasks in words.
func countTasks(n int) string {
	if n == 1 {
		return "1 task"
	}
	return fmt.Sprintf("%d tasks", n)
}

type deleteOptionsArgs struct {
	Collection string   `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Column     string   `json:"column" jsonschema:"the column's name"`
	Options    []string `json:"options,omitzero" jsonschema:"names of the options or statuses to delete"`
	Categories []string `json:"categories,omitzero" jsonschema:"for a status column: names of the categories to delete with their statuses"`
	Code       string   `json:"code,omitzero" jsonschema:"the code the first call gave; leave it out of the first call"`
}

func (s *server) deleteOptions(ctx context.Context, in deleteOptionsArgs) (any, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	t, c, err := s.columnOf(ctx, in.Collection, in.Column)
	if err != nil {
		return nil, err
	}
	list, err := optionsOf(c)
	if err != nil {
		return nil, err
	}
	if len(in.Options)+len(in.Categories) == 0 {
		return nil, errors.New("nothing to delete was given: name options or categories")
	}
	if len(in.Categories) > 0 && !list.isStatus() {
		return nil, fmt.Errorf("column %q is a %s column, which has no categories: name options", c.Name, c.Type)
	}
	// What goes, whatever order it was named in and however often.
	var errs []error
	var options []todo.OptionID
	var categories []todo.CategoryID
	for _, name := range in.Options {
		o, err := option(c, name)
		if err != nil {
			errs = append(errs, err)
		}
		options = append(options, o.ID)
	}
	for _, name := range in.Categories {
		k, err := category(c, name)
		if err != nil {
			errs = append(errs, err)
		}
		categories = append(categories, k.ID)
		for _, o := range k.Statuses {
			options = append(options, o.ID)
		}
	}
	if err := joined(errs); err != nil {
		return nil, fmt.Errorf("%w. Nothing was deleted", err)
	}
	goes := func(o todo.Option) bool { return slices.Contains(options, o.ID) }
	list.groups = slices.DeleteFunc(list.groups, func(k todo.Category) bool { return slices.Contains(categories, k.ID) })
	if len(list.groups) == 0 {
		return nil, errors.New("a status column needs at least one category. Nothing was deleted")
	}
	for i := range list.groups {
		list.groups[i].Statuses = slices.DeleteFunc(list.groups[i].Statuses, goes)
	}
	changed := list.column()

	has := func(v todo.Value, ids ...todo.OptionID) bool {
		switch v := v.(type) {
		case todo.Select:
			return slices.Contains(ids, todo.OptionID(v))
		case todo.Status:
			return slices.Contains(ids, todo.OptionID(v))
		case todo.MultiSelect:
			return slices.ContainsFunc(v, func(id todo.OptionID) bool { return slices.Contains(ids, id) })
		}
		return false
	}
	l, losing, err := s.loses(ctx, t, c, func(v todo.Value) bool { return has(v, options...) }, losesOptions(c, changed))
	if err != nil {
		return nil, err
	}
	for _, o := range slices.Concat(c.Options, c.Statuses()) {
		if !goes(o) {
			continue
		}
		n := 0
		for _, task := range losing {
			if has(task.Values[c.ID], o.ID) {
				n++
			}
		}
		l.ByOption = append(l.ByOption, field{o.Label, n})
	}
	lost := "which no task has"
	if l.Tasks > 0 {
		lost = "which is taken from " + countTasks(l.Tasks)
	}
	l.Would = fmt.Sprintf("delete from column %q of %s the %s, %s", c.Name, t.Name, goneNames(c, changed), lost)
	return s.twoSteps(ctx, "delete_options", in.Code, c, changed, l, func() (savedColumn, error) {
		r, err := s.saveColumn(ctx, t, c, changed)
		if err != nil {
			return r, err
		}
		// The default may have gone too.
		if t, err := s.tables().of(ctx, t.ID); err == nil {
			r.columnResult = t.columnResult(r.column)
		}
		return r, nil
	})
}

// goneNames lists what changed no longer has of c: whole categories, then
// options.
func goneNames(c, changed todo.Column) string {
	var parts []string
	for _, k := range c.Categories {
		if _, ok := changed.Category(k.ID); !ok {
			parts = append(parts, fmt.Sprintf("category %q with its statuses", k.Name))
		}
	}
	for _, o := range slices.Concat(c.Options, c.Statuses()) {
		k, inCategory := c.CategoryOf(o.ID)
		_, stays := changed.Category(k.ID)
		if _, ok := changed.Option(o.ID); ok || inCategory && !stays {
			continue
		}
		noun := "option"
		if inCategory {
			noun = "status"
		}
		parts = append(parts, fmt.Sprintf("%s %q", noun, o.Label))
	}
	return strings.Join(parts, ", ")
}

// losesOptions reports whether a view filters by an option, status or
// category of c that changed no longer has, or checks tasks off with one.
func losesOptions(c, changed todo.Column) func(todo.View) bool {
	gone := func(before, after []string) []string {
		return slices.DeleteFunc(before, func(n string) bool { return slices.Contains(after, n) })
	}
	options := gone(labelsOf(slices.Concat(c.Options, c.Statuses())), labelsOf(slices.Concat(changed.Options, changed.Statuses())))
	categories := gone(categoryNames(c.Categories), categoryNames(changed.Categories))
	return func(v todo.View) bool {
		loses := v.Check.LostBy(changed)
		v.Filter.Rewrite(func(cond todo.Condition) (todo.Condition, bool) {
			names := options
			if cond.Op.Categorical() {
				names = categories
			}
			if cond.Column == c.ID && slices.ContainsFunc(cond.Labels, func(l string) bool {
				return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, l) })
			}) {
				loses = true
			}
			return cond, true
		})
		return loses
	}
}
