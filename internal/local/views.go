package local

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// SaveView implements [todo.Service].
func (s *Service) SaveView(ctx context.Context, v todo.View) (todo.View, error) {
	name, err := cleanName("view", v.Name)
	if err != nil {
		return todo.View{}, err
	}
	v.Name = name
	if !v.Type.Valid() {
		return todo.View{}, fmt.Errorf("view type %q: %w", v.Type, todo.ErrInvalid)
	}
	if !v.Number.Aggregate.Valid() {
		return todo.View{}, fmt.Errorf("view aggregate %q: %w", v.Number.Aggregate, todo.ErrInvalid)
	}
	if v.Collection == 0 {
		return todo.View{}, fmt.Errorf("view %q has no collection: %w", v.Name, todo.ErrInvalid)
	}
	if v.Columns, err = cleanEntries(v.Columns); err != nil {
		return todo.View{}, fmt.Errorf("view %q: %w", v.Name, err)
	}
	if v.Pin < 0 && !todo.IsBuiltIn(v.Pin) {
		return todo.View{}, fmt.Errorf("view %q pins column %d: %w", v.Name, v.Pin, todo.ErrInvalid)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	coll, err := collection(ctx, s.store, v.Collection)
	if err != nil {
		return todo.View{}, fmt.Errorf("view collection: %w", err)
	}
	columns, err := s.store.ListColumns(ctx, v.Collection)
	if err != nil {
		return todo.View{}, err
	}
	// The body, Created and Updated are checked like the custom columns:
	// the body filters as Text and can't be sorted by, Created and
	// Updated sort and filter as Dates, and no check fits any of them.
	all := append(slices.Clone(columns), coll.Placed()...)
	if err := checkSorts(v, all); err != nil {
		return todo.View{}, err
	}
	if err := v.Filter.Check(arrange(all, nil)); err != nil {
		return todo.View{}, err
	}
	if err := checkCheck(v, all); err != nil {
		return todo.View{}, err
	}
	if err := checkWraps(v, all); err != nil {
		return todo.View{}, err
	}
	v, _ = v.DropRefs(todo.Strays(columns))
	if v.ID == 0 && v.Check.IsZero() {
		v.Check = todo.DefaultCheck(columns)
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	for _, other := range views {
		if other.ID != v.ID && strings.EqualFold(other.Name, v.Name) {
			return todo.View{}, fmt.Errorf("view %q already exists: %w", other.Name, todo.ErrConflict)
		}
	}

	kind := todo.ViewUpdated
	if v.ID == 0 {
		kind = todo.ViewCreated
		if v, err = s.store.CreateView(ctx, v); err != nil {
			return todo.View{}, err
		}
	} else if err := s.store.UpdateView(ctx, v); err != nil {
		return todo.View{}, err
	}
	s.events.publish(todo.Event{Kind: kind, ViewID: v.ID})
	return v, nil
}

// checkSorts rejects a sort by a column of v's collection (given as
// columns) that can't be sorted by, a Multi-select or the body, or by no
// column at all.
func checkSorts(v todo.View, columns []todo.Column) error {
	for _, sort := range v.Sorts {
		if sort.Column == 0 {
			return fmt.Errorf("view %q sorts by no column: %w", v.Name, todo.ErrInvalid)
		}
		i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == sort.Column })
		if i >= 0 && !columns[i].Sortable() {
			return fmt.Errorf("view %q can't sort by column %q: %w", v.Name, columns[i].Name, todo.ErrInvalid)
		}
	}
	return nil
}

// checkCheck rejects a check of a column of v's collection (given as
// columns) that it doesn't fit (see [todo.Check.Fits]): a column that
// isn't a Checkbox or Status column, or a status or category the column
// doesn't have. A check of a column the collection doesn't have is left
// for DropRefs to drop; a check with no column must have no status or
// category either.
func checkCheck(v todo.View, columns []todo.Column) error {
	if v.Check.Column == 0 {
		if !v.Check.IsZero() {
			return fmt.Errorf("view %q checks with a status or category of no column: %w", v.Name, todo.ErrInvalid)
		}
		return nil
	}
	i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == v.Check.Column })
	if i >= 0 && !v.Check.Fits(columns[i]) {
		return fmt.Errorf("view %q: \"Done when\" can't use %s column %q that way: %w", v.Name, columns[i].Type, columns[i].Name, todo.ErrInvalid)
	}
	return nil
}

// checkWraps rejects a column entry that wraps a column of v's collection
// (given as columns) whose type doesn't wrap (see [todo.ColumnType.Wraps]).
// Title wraps; an entry for a column the collection doesn't have is left
// for DropRefs to drop.
func checkWraps(v todo.View, columns []todo.Column) error {
	for _, e := range v.Columns {
		if e.Wrap == todo.WrapOff || e.Column == todo.TitleColumnID {
			continue
		}
		i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == e.Column })
		if i >= 0 && !columns[i].Type.Wraps() {
			return fmt.Errorf("view %q can't wrap %s column %q: %w", v.Name, columns[i].Type, columns[i].Name, todo.ErrInvalid)
		}
	}
	return nil
}

// GetView implements [todo.Service].
func (s *Service) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return s.store.GetView(ctx, id)
}

// ListViews implements [todo.Service].
func (s *Service) ListViews(ctx context.Context) ([]todo.View, error) {
	return s.store.ListViews(ctx)
}

// DuplicateView implements [todo.Service].
func (s *Service) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, err := s.store.GetView(ctx, id)
	if err != nil {
		return todo.View{}, err
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	v.ID = 0
	v.Name = copyName(v.Name, views)
	if v, err = s.store.CreateView(ctx, v); err != nil {
		return todo.View{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ViewCreated, ViewID: v.ID})
	return v, nil
}

// copyName returns the first of "<name> copy", "<name> copy 2", "<name>
// copy 3", … that no view in views has, ignoring case.
func copyName(name string, views []todo.View) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(views, func(v todo.View) bool { return strings.EqualFold(v.Name, n) })
	}
	candidate := name + " copy"
	for n := 2; taken(candidate); n++ {
		candidate = fmt.Sprintf("%s copy %d", name, n)
	}
	return candidate
}

// DeleteView implements [todo.Service].
func (s *Service) DeleteView(ctx context.Context, id todo.ViewID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.store.GetView(ctx, id); err != nil {
		return err
	}
	canvases, err := s.store.ListCanvases(ctx)
	if err != nil {
		return err
	}
	var changed []todo.Canvas
	for _, c := range canvases {
		root, n := todo.EmptyWidgets(c.Root, id)
		if n > 0 {
			c.Root = root
			changed = append(changed, c)
		}
	}
	err = s.store.InTx(ctx, func(tx Store) error {
		if err := tx.DeleteView(ctx, id); err != nil {
			return err
		}
		for _, c := range changed {
			if err := tx.UpdateCanvas(ctx, c); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ViewDeleted, ViewID: id})
	for _, c := range changed {
		s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: c.ID})
	}
	return nil
}

// QueryView implements [todo.Service].
func (s *Service) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	v, err := s.store.GetView(ctx, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	columns, err := s.store.ListColumns(ctx, v.Collection)
	if err != nil {
		return todo.ViewResult{}, err
	}
	tasks, err := s.store.ListTasks(ctx, v.Collection)
	if err != nil {
		return todo.ViewResult{}, err
	}
	coll, err := collection(ctx, s.store, v.Collection)
	if err != nil && !errors.Is(err, todo.ErrNotFound) {
		return todo.ViewResult{}, err
	}
	now := s.nowFor(opts)
	for i, t := range tasks {
		tasks[i] = inLocation(t, now.Location())
	}
	r := computeView(v, append(columns, coll.Placed()...), tasks, now, opts.WeekStart)
	r.Collection = coll
	return r, nil
}

// cleanEntries checks a view's column entries and drops repeats, keeping
// the first entry for each column.
func cleanEntries(entries []todo.ColumnEntry) ([]todo.ColumnEntry, error) {
	var out []todo.ColumnEntry
	for _, e := range entries {
		switch {
		// Title's entry carries only a width and a wrap: it can't be
		// hidden or moved. The body, Created and Updated have entries,
		// like custom columns.
		case e.Column == todo.TitleColumnID && e.Hidden:
			return nil, fmt.Errorf("column entry for Title: hidden: %w", todo.ErrInvalid)
		case e.Column <= 0 && !todo.IsBuiltIn(e.Column):
			return nil, fmt.Errorf("column entry for column %d: %w", e.Column, todo.ErrInvalid)
		case e.Width < 0 || (e.Width > 0 && e.Width < todo.MinColumnWidth):
			return nil, fmt.Errorf("column entry for column %d: width %d (want 0 for automatic, or at least %d): %w",
				e.Column, e.Width, todo.MinColumnWidth, todo.ErrInvalid)
		case !e.Wrap.Valid():
			return nil, fmt.Errorf("column entry for column %d: wrap %d (want 0 for off, %d for full, or %d to %d lines): %w",
				e.Column, e.Wrap, todo.WrapFull, todo.MinWrapLines, todo.MaxWrapLines, todo.ErrInvalid)
		}
		if !slices.ContainsFunc(out, func(o todo.ColumnEntry) bool { return o.Column == e.Column }) {
			out = append(out, e)
		}
	}
	return out, nil
}

// uniq returns ids without repeats, keeping the first of each.
func uniq[T comparable](ids []T) []T {
	var out []T
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
