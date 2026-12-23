package local

import (
	"context"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// ListColumns implements [todo.Service].
func (s *Service) ListColumns(ctx context.Context, id todo.CollectionID) ([]todo.Column, error) {
	collections, err := s.store.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(collections, func(c todo.Collection) bool { return c.ID == id }) {
		return nil, fmt.Errorf("collection %d: %w", id, todo.ErrNotFound)
	}
	return s.store.ListColumns(ctx, id)
}

// AddColumn implements [todo.Service].
func (s *Service) AddColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	if !c.Type.Valid() {
		return todo.Column{}, fmt.Errorf("column type %q: %w", c.Type, todo.ErrInvalid)
	}
	c.ID = 0
	filled := fresh(&c)
	if err := cleanColumn(&c, todo.Column{}); err != nil {
		return todo.Column{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.store.InTx(ctx, func(tx Store) error {
		err := checkColumnName(ctx, tx, c)
		if err != nil {
			return err
		}
		if c, err = tx.CreateColumn(ctx, c); err != nil || !filled {
			return err
		}
		return checkComplete(ctx, tx, c)
	})
	if err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnCreated, CollectionID: c.CollectionID})
	return c, nil
}

// UpdateColumn implements [todo.Service].
func (s *Service) UpdateColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		changed []todo.Task
		views   []todo.ViewID
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		old, err := tx.GetColumn(ctx, c.ID)
		if err != nil {
			return err
		}
		return s.updateColumn(ctx, tx, old, &c, &changed, &views)
	})
	if err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.CollectionID})
	for _, t := range changed {
		s.events.publish(taskEvent(todo.TaskUpdated, t))
	}
	for _, id := range views {
		s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return c, nil
}

// updateColumn changes column old to c inside tx, adding the tasks whose
// values it changes to changed and the views whose filters it changes to
// views.
func (s *Service) updateColumn(ctx context.Context, tx Store, old todo.Column, c *todo.Column, changed *[]todo.Task, views *[]todo.ViewID) error {
	if c.Type != old.Type {
		return fmt.Errorf("column %q is %s: changing a column's type isn't supported; delete the column and add it again: %w",
			old.Name, old.Type, todo.ErrInvalid)
	}
	c.CollectionID = old.CollectionID
	if err := cleanColumn(c, old); err != nil {
		return err
	}
	if err := checkColumnName(ctx, tx, *c); err != nil {
		return err
	}
	if err := tx.UpdateColumn(ctx, *c); err != nil {
		return err
	}
	tasks, err := s.migrateValues(ctx, tx, old, *c)
	if err != nil {
		return err
	}
	*changed = append(*changed, tasks...)
	if err := dropCheck(ctx, tx, *c); err != nil {
		return err
	}
	vs, err := relabel(ctx, tx, old, *c)
	*views = append(*views, vs...)
	return err
}

// migrateValues brings the values of column old, now changed to c, in
// line with it: deleted options and statuses leave every task's value,
// and turning HasTime off cuts the time from every date. It returns the
// tasks it changed, leaving out those in the Trash.
func (s *Service) migrateValues(ctx context.Context, tx Store, old, c todo.Column) ([]todo.Task, error) {
	deleted := deletedOptions(old, c)
	cutTime := old.HasTime && !c.HasTime
	if len(deleted) == 0 && !cutTime {
		return nil, nil
	}
	if err := migrateDefault(ctx, tx, old, c); err != nil {
		return nil, err
	}

	tasks, err := tx.ListTasks(ctx, c.CollectionID)
	if err != nil {
		return nil, err
	}
	trashed, err := tx.ListTrashedTasks(ctx, c.CollectionID)
	if err != nil {
		return nil, err
	}
	var changed []todo.Task
	for i, t := range slices.Concat(tasks, trashed) {
		v, ok := t.Values[c.ID]
		if !ok {
			continue
		}
		nv := migrateValue(v, deleted, cutTime)
		if reflect.DeepEqual(nv, v) {
			continue
		}
		t.Values = maps.Clone(t.Values)
		if todo.IsEmpty(nv) {
			delete(t.Values, c.ID)
		} else {
			t.Values[c.ID] = nv
		}
		t.Values = nilIfEmpty(t.Values)
		if err := tx.SetValues(ctx, t); err != nil {
			return nil, err
		}
		if i < len(tasks) {
			changed = append(changed, t)
		}
	}
	return changed, nil
}

// deletedOptions returns the options of column old that c no longer has.
func deletedOptions(old, c todo.Column) []todo.OptionID {
	var deleted []todo.OptionID
	for _, o := range slices.Concat(old.Options, old.Statuses()) {
		if _, ok := c.Option(o.ID); !ok {
			deleted = append(deleted, o.ID)
		}
	}
	return deleted
}

// migrateValue returns v without the deleted options, and without its
// time of day when cutTime is set. Other values are returned unchanged.
func migrateValue(v todo.Value, deleted []todo.OptionID, cutTime bool) todo.Value {
	switch v := v.(type) {
	case todo.Date:
		if cutTime {
			return v.DateOnly()
		}
	case todo.Select:
		if slices.Contains(deleted, todo.OptionID(v)) {
			return todo.Select(0)
		}
	case todo.Status:
		if slices.Contains(deleted, todo.OptionID(v)) {
			return todo.Status(0)
		}
	case todo.MultiSelect:
		return slices.DeleteFunc(slices.Clone(v), func(id todo.OptionID) bool { return slices.Contains(deleted, id) })
	}
	return v
}

// DeleteColumn implements [todo.Service].
func (s *Service) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		c     todo.Column
		views []todo.ViewID
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		var err error
		if c, err = tx.GetColumn(ctx, id); err != nil {
			return err
		}
		if views, err = viewsUsing(ctx, tx, id); err != nil {
			return err
		}
		return tx.Trash(ctx, todo.InTrash(id), s.now(), false)
	})
	if err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnDeleted, CollectionID: c.CollectionID})
	for _, id := range views {
		s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return nil
}

// fresh readies c's options, categories and statuses to be added as
// new: their IDs are cleared. A Status column with no categories gets
// [todo.DefaultCategories], which fresh reports.
func fresh(c *todo.Column) (filled bool) {
	c.Options = slices.Clone(c.Options)
	for i := range c.Options {
		c.Options[i].ID = 0
	}
	if c.Type == todo.TypeStatus && len(c.Categories) == 0 {
		c.Categories = todo.DefaultCategories()
		filled = true
	}
	c.Categories = slices.Clone(c.Categories)
	for i, k := range c.Categories {
		k.ID = 0
		k.Statuses = slices.Clone(k.Statuses)
		for j := range k.Statuses {
			k.Statuses[j].ID = 0
		}
		c.Categories[i] = k
	}
	return filled
}

// cleanColumn trims c's name and checks the rules that need no stored
// data: the name isn't empty, type-specific settings are only on the
// types that have them, the options follow cleanOptions and the
// categories cleanCategories. old is the column before the change, the
// zero Column for a new one.
func cleanColumn(c *todo.Column, old todo.Column) error {
	name, err := cleanName("column", c.Name)
	if err != nil {
		return err
	}
	c.Name = name
	setColors(c, old)
	if c.HasTime && c.Type != todo.TypeDate {
		return fmt.Errorf("a %s column has no time: %w", c.Type, todo.ErrInvalid)
	}
	if len(c.Options) > 0 && !hasOptions(c.Type) {
		return fmt.Errorf("a %s column has no options: %w", c.Type, todo.ErrInvalid)
	}
	if c.Options, err = cleanOptions("option", c.Options, old.Options); err != nil {
		return err
	}
	if c.Type != todo.TypeStatus {
		if len(c.Categories) > 0 {
			return fmt.Errorf("a %s column has no statuses: %w", c.Type, todo.ErrInvalid)
		}
		return nil
	}
	c.Categories, err = cleanCategories(c.Categories, old.Categories)
	return err
}

// cleanCategories returns a Status column's categories with names and
// status labels trimmed, and new categories and statuses (ID 0) given IDs
// after the highest in use. There must be at least one category. Category
// names must not be empty and must be unique ignoring case, and so must
// status labels across all categories (see cleanOptions). Any other ID
// must be one of old's, once; a status may move to another category.
func cleanCategories(cats, old []todo.Category) ([]todo.Category, error) {
	if len(cats) == 0 {
		return nil, fmt.Errorf("a status column needs a category: %w", todo.ErrInvalid)
	}
	var next todo.CategoryID = 1
	for _, k := range slices.Concat(old, cats) {
		next = max(next, k.ID+1)
	}
	// Statuses are cleaned as one list, so labels and IDs are unique
	// across categories, and then dealt back.
	var statuses, oldStatuses []todo.Option
	for _, k := range old {
		oldStatuses = append(oldStatuses, k.Statuses...)
	}
	for _, k := range cats {
		statuses = append(statuses, k.Statuses...)
	}
	statuses, err := cleanOptions("status", statuses, oldStatuses)
	if err != nil {
		return nil, err
	}
	out := make([]todo.Category, 0, len(cats))
	for _, k := range cats {
		k.Name = strings.TrimSpace(oneLine(k.Name))
		if k.Name == "" {
			return nil, fmt.Errorf("category name is empty: %w", todo.ErrInvalid)
		}
		for _, prev := range out {
			if strings.EqualFold(prev.Name, k.Name) {
				return nil, fmt.Errorf("category %q is listed twice: %w", k.Name, todo.ErrInvalid)
			}
			if k.ID != 0 && prev.ID == k.ID {
				return nil, fmt.Errorf("category %d is listed twice: %w", k.ID, todo.ErrInvalid)
			}
		}
		switch {
		case k.ID == 0:
			k.ID = next
			next++
		case !slices.ContainsFunc(old, func(p todo.Category) bool { return p.ID == k.ID }):
			return nil, fmt.Errorf("category %d is not one of the column's: %w", k.ID, todo.ErrInvalid)
		}
		n := len(k.Statuses)
		k.Statuses, statuses = nilIfNone(statuses[:n:n]), statuses[n:]
		out = append(out, k)
	}
	return out, nil
}

// nilIfNone returns nil for an empty slice, so a column reads back the
// same way it was cleaned.
func nilIfNone[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return s
}

// setColors gives c's options and statuses that came without a color theirs,
// by the rules of [todo.Service.AddColumn] and [todo.Service.UpdateColumn].
// old is the column before the change. c's lists are copied, as they are the
// caller's.
func setColors(c *todo.Column, old todo.Column) {
	c.Options = slices.Clone(c.Options)
	c.Categories = slices.Clone(c.Categories)
	for i := range c.Categories {
		c.Categories[i].Statuses = slices.Clone(c.Categories[i].Statuses)
	}
	keep := func(opts []todo.Option) {
		for i, o := range opts {
			if was, ok := old.Option(o.ID); ok && o.Color == "" {
				opts[i].Color = was.Color
			}
		}
	}
	keep(c.Options)
	for _, k := range c.Categories {
		keep(k.Statuses)
	}
	for i, o := range c.Options {
		if o.Color == "" {
			c.Options[i].Color = todo.LeastUsedColor(c.Options)
		}
	}
	for _, k := range c.Categories {
		// The first of those there were, however the new ones are placed.
		first := max(0, slices.IndexFunc(k.Statuses, func(s todo.Option) bool { return s.ID != 0 }))
		for i, s := range k.Statuses {
			if s.Color != "" {
				continue
			}
			color := k.Statuses[first].Color
			if color == "" {
				color = todo.LeastUsedColor(c.Statuses())
			}
			k.Statuses[i].Color = color
		}
	}
}

func hasOptions(t todo.ColumnType) bool {
	return t == todo.TypeSelect || t == todo.TypeMultiSelect
}

// cleanOptions returns opts with their labels trimmed and new options
// (ID 0) given IDs after the highest in use. Labels must not be empty and
// must be unique ignoring case; any other ID must be one of old's, once.
// noun names an option in errors: "option" or "status".
//
// yagni: deleting the highest option and adding another can reuse its ID.
// Harmless, since the delete removed it from every task, those in the
// Trash too, in the same transaction and filters match options by label.
func cleanOptions(noun string, opts, old []todo.Option) ([]todo.Option, error) {
	if len(opts) == 0 {
		return nil, nil
	}
	var next todo.OptionID = 1
	for _, o := range slices.Concat(old, opts) {
		next = max(next, o.ID+1)
	}
	out := make([]todo.Option, 0, len(opts))
	for _, o := range opts {
		o.Label = strings.TrimSpace(oneLine(o.Label))
		if o.Label == "" {
			return nil, fmt.Errorf("%s label is empty: %w", noun, todo.ErrInvalid)
		}
		if !o.Color.Valid() {
			return nil, fmt.Errorf("%s %q: there is no color %q: %w", noun, o.Label, o.Color, todo.ErrInvalid)
		}
		for _, prev := range out {
			if strings.EqualFold(prev.Label, o.Label) {
				return nil, fmt.Errorf("%s %q is listed twice: %w", noun, o.Label, todo.ErrInvalid)
			}
			if o.ID != 0 && prev.ID == o.ID {
				return nil, fmt.Errorf("%s %d is listed twice: %w", noun, o.ID, todo.ErrInvalid)
			}
		}
		switch {
		case o.ID == 0:
			o.ID = next
			next++
		case !slices.ContainsFunc(old, func(p todo.Option) bool { return p.ID == o.ID }):
			return nil, fmt.Errorf("%s %d is not one of the column's: %w", noun, o.ID, todo.ErrInvalid)
		}
		out = append(out, o)
	}
	return out, nil
}

// checkColumnName rejects c's name if another column of its collection,
// built-in ones included, already has it, ignoring case. A missing collection is
// [todo.ErrNotFound].
func checkColumnName(ctx context.Context, store Store, c todo.Column) error {
	coll, err := collection(ctx, store, c.CollectionID)
	if err != nil {
		return err
	}
	cols, err := store.ListColumns(ctx, c.CollectionID)
	if err != nil {
		return err
	}
	for _, other := range append(cols, coll.BuiltIns()...) {
		if other.ID != c.ID && strings.EqualFold(other.Name, c.Name) {
			return fmt.Errorf("column %q already exists: %w", other.Name, todo.ErrConflict)
		}
	}
	return nil
}

// columnsOf returns the columns of a collection by ID.
func (s *Service) columnsOf(ctx context.Context, id todo.CollectionID) (map[todo.ColumnID]todo.Column, error) {
	cols, err := s.store.ListColumns(ctx, id)
	if err != nil {
		return nil, err
	}
	byID := make(map[todo.ColumnID]todo.Column, len(cols))
	for _, c := range cols {
		byID[c.ID] = c
	}
	return byID, nil
}

// setValues writes set into values after checking each value against its
// column in cols. An empty value deletes the key: empty values are never
// stored.
func setValues(values map[todo.ColumnID]todo.Value, cols map[todo.ColumnID]todo.Column, set map[todo.ColumnID]todo.Value) error {
	for id, v := range set {
		c, ok := cols[id]
		if !ok {
			return fmt.Errorf("column %d not in the task's collection: %w", id, todo.ErrInvalid)
		}
		v, err := cleanValue(c, v)
		if err != nil {
			return err
		}
		if todo.IsEmpty(v) {
			delete(values, id)
		} else {
			values[id] = v
		}
	}
	return nil
}

// cleanValue checks v against its column c and returns it in the form it
// is stored in.
func cleanValue(c todo.Column, v todo.Value) (todo.Value, error) {
	if v == nil || v.Type() != c.Type {
		return nil, fmt.Errorf("column %q holds %s values, not %T: %w", c.Name, c.Type, v, todo.ErrInvalid)
	}
	switch v := v.(type) {
	case todo.Text:
		return todo.Text(lines(string(v))), nil
	case todo.Number:
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, fmt.Errorf("column %q: %v is not a number that can be stored: %w", c.Name, v, todo.ErrInvalid)
		}
		if v == 0 {
			return todo.Number(0), nil // never -0
		}
	case todo.Date:
		if v.IsZero() {
			return v, nil
		}
		if v.HasTime && !c.HasTime {
			return nil, fmt.Errorf("column %q has no time of day: %w", c.Name, todo.ErrInvalid)
		}
		if y := v.Time.Year(); y < 1 || y > 9999 {
			return nil, fmt.Errorf("column %q: year %d is out of range: %w", c.Name, y, todo.ErrInvalid)
		}
		return todo.DateOf(v.Time, v.HasTime), nil
	case todo.Select:
		if _, ok := c.Option(todo.OptionID(v)); v != 0 && !ok {
			return nil, fmt.Errorf("column %q has no option %d: %w", c.Name, v, todo.ErrInvalid)
		}
	case todo.Status:
		if _, ok := c.Option(todo.OptionID(v)); v != 0 && !ok {
			return nil, fmt.Errorf("column %q has no status %d: %w", c.Name, v, todo.ErrInvalid)
		}
	case todo.MultiSelect:
		for _, id := range v {
			if _, ok := c.Option(id); !ok {
				return nil, fmt.Errorf("column %q has no option %d: %w", c.Name, id, todo.ErrInvalid)
			}
		}
		var ids todo.MultiSelect
		for _, o := range c.Options {
			if slices.Contains(v, o.ID) {
				ids = append(ids, o.ID)
			}
		}
		return ids, nil
	}
	return v, nil
}

// nilIfEmpty returns nil for an empty map, so a task with no values always
// reads back the same way.
func nilIfEmpty[K comparable, V any](m map[K]V) map[K]V {
	if len(m) == 0 {
		return nil
	}
	return m
}

// ChangeColumnType implements [todo.Service].
func (s *Service) ChangeColumnType(ctx context.Context, c todo.Column) (todo.Column, error) {
	if !c.Type.Valid() {
		return todo.Column{}, fmt.Errorf("column type %q: %w", c.Type, todo.ErrInvalid)
	}
	filled := fresh(&c)

	s.mu.Lock()
	defer s.mu.Unlock()

	var views []todo.ViewID
	err := s.store.InTx(ctx, func(tx Store) error {
		old, err := tx.GetColumn(ctx, c.ID)
		if err != nil {
			return err
		}
		if c.Type == old.Type {
			return fmt.Errorf("column %q is already %s: %w", old.Name, old.Type, todo.ErrInvalid)
		}
		c.Name, c.CollectionID = old.Name, old.CollectionID
		if err := cleanColumn(&c, todo.Column{}); err != nil {
			return err
		}
		if views, err = retyped(ctx, tx, old); err != nil {
			return err
		}
		// retyped has already saved the views it changed: re-read.
		unwrapped, err := unwrap(ctx, tx, c)
		if err != nil {
			return err
		}
		views = uniq(append(views, unwrapped...))
		if err := dropDefault(ctx, tx, old); err != nil {
			return err
		}
		if err := tx.UpdateColumn(ctx, c); err != nil {
			return err
		}
		if err := tx.ClearValues(ctx, c); err != nil {
			return err
		}
		if err := dropCheck(ctx, tx, c); err != nil || !filled {
			return err
		}
		return checkComplete(ctx, tx, c)
	})
	if err != nil {
		return todo.Column{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ColumnUpdated, CollectionID: c.CollectionID})
	for _, id := range views {
		s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return c, nil
}
