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
	v.Number.Title, v.Number.Prefix, v.Number.Suffix = oneLine(v.Number.Title), oneLine(v.Number.Prefix), oneLine(v.Number.Suffix)
	v.Filter = cleanFilter(v.Filter)
	if len(v.Sorts) == 0 {
		v.Sorts = nil
	}
	if !v.Type.Valid() {
		return todo.View{}, todo.Invalidf("there is no view type %q", v.Type)
	}
	if !v.Number.Aggregate.Valid() {
		return todo.View{}, todo.Invalidf("there is no aggregate %q", v.Number.Aggregate)
	}
	if !v.Number.Style.Valid() {
		return todo.View{}, todo.Invalidf("there is no number style %q", v.Number.Style)
	}
	if v.Collection == 0 {
		return todo.View{}, todo.Invalidf("view %q has no collection", v.Name)
	}
	if v.Columns, err = cleanEntries(v.Columns); err != nil {
		return todo.View{}, fmt.Errorf("view %q: %w", v.Name, err)
	}
	if v.Pin < 0 && !todo.IsBuiltIn(v.Pin) {
		return todo.View{}, todo.Invalidf("view %q can't pin column %d: it has no such column", v.Name, v.Pin)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	coll, err := s.collection(ctx, s.store, v.Collection)
	if err != nil {
		return todo.View{}, fmt.Errorf("view %q: %w", v.Name, err)
	}
	columns, err := s.store.ListColumns(ctx, v.Collection)
	if err != nil {
		return todo.View{}, err
	}
	var old todo.View // as stored
	if v.ID != 0 {
		if old, err = s.storedView(ctx, v.ID); err != nil {
			return todo.View{}, err
		}
	}
	v.Locked = old.Locked
	if old.Locked {
		shown, _ := v.DropRefs(todo.Strays(columns))
		if v.Name != old.Name || !unedited(old, shown, columns) {
			return todo.View{}, viewLocked(old)
		}
		return shown, nil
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
		v.Check = coll.Check
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	for _, other := range views {
		if other.ID != v.ID && strings.EqualFold(other.Name, v.Name) {
			return todo.View{}, todo.Conflictf("view %q already exists", other.Name)
		}
	}

	kind := todo.ViewUpdated
	if v.ID == 0 {
		kind = todo.ViewCreated
		if v, err = s.store.CreateView(ctx, v); err != nil {
			return todo.View{}, err
		}
	} else {
		// Unless this edits more than the name, the view keeps what it has
		// of columns in the Trash.
		stored := v
		if unedited(old, v, columns) {
			stored = old
			stored.Name = v.Name
		}
		err := s.store.InTx(ctx, func(tx Store) error {
			if err := tx.UpdateView(ctx, stored); err != nil || v.Collection == old.Collection {
				return err
			}
			return placeView(ctx, tx, v.ID, 0) // last in its new collection
		})
		if err != nil {
			return todo.View{}, err
		}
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
			return todo.Invalidf("view %q sorts by no column", v.Name)
		}
		i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == sort.Column })
		if i >= 0 && !columns[i].Sortable() {
			return todo.Invalidf("view %q can't sort by column %q", v.Name, columns[i].Name)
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
			return todo.Invalidf("view %q checks with a status or category of no column", v.Name)
		}
		return nil
	}
	i := slices.IndexFunc(columns, func(c todo.Column) bool { return c.ID == v.Check.Column })
	if i >= 0 && !v.Check.Fits(columns[i]) {
		return todo.Invalidf("view %q: \"Done when\" can't use %s column %q that way", v.Name, columns[i].Type, columns[i].Name)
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
			return todo.Invalidf("view %q can't wrap %s column %q", v.Name, columns[i].Type, columns[i].Name)
		}
	}
	return nil
}

// GetView implements [todo.Service].
func (s *Service) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	return s.view(ctx, id)
}

// ListViews implements [todo.Service].
func (s *Service) ListViews(ctx context.Context) ([]todo.View, error) {
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	trashed, err := trashedIDs[todo.ColumnID](ctx, s.store, todo.TrashColumn)
	if err != nil {
		return nil, err
	}
	for i, v := range views {
		views[i] = hideColumns(v, trashed)
	}
	return views, nil
}

// storedView returns the view with the given ID as it is stored.
func (s *Service) storedView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	v, err := s.store.GetView(ctx, id)
	return v, s.missing(ctx, s.store, todo.InTrash(id), err)
}

// view returns the view with the given ID as clients see it.
func (s *Service) view(ctx context.Context, id todo.ViewID) (todo.View, error) {
	v, err := s.storedView(ctx, id)
	if err != nil {
		return todo.View{}, err
	}
	trashed, err := trashedIDs[todo.ColumnID](ctx, s.store, todo.TrashColumn)
	if err != nil {
		return todo.View{}, err
	}
	return hideColumns(v, trashed), nil
}

// DuplicateView implements [todo.Service].
func (s *Service) DuplicateView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, err := s.view(ctx, id)
	if err != nil {
		return todo.View{}, err
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	v.ID, v.Locked = 0, false
	v.Name = freeName(v.Name+" copy", func(name string) bool { return viewNamed(views, name) })
	err = s.store.InTx(ctx, func(tx Store) error {
		if v, err = tx.CreateView(ctx, v); err != nil {
			return err
		}
		return placeView(ctx, tx, v.ID, id)
	})
	if err != nil {
		return todo.View{}, err
	}
	s.events.publish(todo.Event{Kind: todo.ViewCreated, ViewID: v.ID})
	return v, nil
}

// MoveView implements [todo.Service].
func (s *Service) MoveView(ctx context.Context, id, before todo.ViewID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	moved, err := s.move(ctx, id, before, order[todo.ViewID]{
		thing: "view",
		shown: func(tx Store) (ids []todo.ViewID, err error) {
			views, err := tx.ListViews(ctx)
			if err != nil {
				return nil, err
			}
			find := func(id todo.ViewID) int {
				return slices.IndexFunc(views, func(v todo.View) bool { return v.ID == id })
			}
			i, j := find(id), find(before)
			if i < 0 {
				return nil, nil // which move says
			}
			if j >= 0 && views[j].Collection != views[i].Collection {
				return nil, todo.Invalidf("view %q can't go before view %q, which is of another collection", views[i].Name, views[j].Name)
			}
			for _, v := range views {
				if v.Collection == views[i].Collection {
					ids = append(ids, v.ID)
				}
			}
			return ids, nil
		},
		all: func(tx Store) ([]todo.ViewID, error) { return tx.ViewOrder(ctx) },
		set: func(tx Store, ids []todo.ViewID) error { return tx.SetViewOrder(ctx, ids) },
	})
	if err != nil || !moved {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	return nil
}

// placeView puts the view with the given ID right after another, or last of all
// if after is 0.
func placeView(ctx context.Context, tx Store, id, after todo.ViewID) error {
	ids, err := tx.ViewOrder(ctx)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(other todo.ViewID) bool { return other == id })
	to := len(ids)
	if after != 0 {
		to = slices.Index(ids, after) + 1
	}
	return tx.SetViewOrder(ctx, slices.Insert(ids, to, id))
}

// viewNamed reports whether one of views has the given name, ignoring case.
func viewNamed(views []todo.View, name string) bool {
	return slices.ContainsFunc(views, func(v todo.View) bool { return strings.EqualFold(v.Name, name) })
}

// freeName returns the first of "<name>", "<name> 2", "<name> 3", … that
// isn't taken.
func freeName(name string, taken func(string) bool) string {
	free := name
	for n := 2; taken(free); n++ {
		free = fmt.Sprintf("%s %d", name, n)
	}
	return free
}

// DeleteView implements [todo.Service].
func (s *Service) DeleteView(ctx context.Context, id todo.ViewID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, err := s.storedView(ctx, id)
	if err != nil {
		return err
	}
	if v.Locked {
		return viewLocked(v)
	}
	canvases, err := s.store.ListCanvases(ctx)
	if err != nil {
		return err
	}
	if err := s.store.Trash(ctx, todo.InTrash(id), s.now(), false); err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ViewDeleted, ViewID: id})
	for _, c := range canvasesShowing(canvases, id) {
		s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: c})
	}
	return nil
}

// LockView implements [todo.Service].
func (s *Service) LockView(ctx context.Context, id todo.ViewID, locked bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, err := s.storedView(ctx, id)
	if err != nil || v.Locked == locked {
		return err
	}
	if err := s.store.LockView(ctx, id, locked); err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	return nil
}

// viewLocked is the refusal to change v, which is locked.
func viewLocked(v todo.View) error { return todo.Lockedf("view %q is locked against changes", v.Name) }

// QueryView implements [todo.Service].
func (s *Service) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	v, err := s.view(ctx, id)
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
			return nil, todo.Invalidf("the Title column can't be hidden")
		case e.Column <= 0 && !todo.IsBuiltIn(e.Column):
			return nil, todo.Invalidf("there is no column %d", e.Column)
		case e.Width < 0 || (e.Width > 0 && e.Width < todo.MinColumnWidth):
			return nil, todo.Invalidf("column %d can't be %d wide: want 0 for automatic, or at least %d",
				e.Column, e.Width, todo.MinColumnWidth)
		case !e.Wrap.Valid():
			return nil, todo.Invalidf("column %d can't wrap at %d: want 0 for off, %d for full, or %d to %d lines",
				e.Column, e.Wrap, todo.WrapFull, todo.MinWrapLines, todo.MaxWrapLines)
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

// cleanFilter is f with the text and labels of its conditions as they show on
// one line (see [oneLine]), in its groups too. A label is trimmed as an
// option's is, so that it still names the option. A number of -0 is 0, as a
// task's is.
func cleanFilter(f todo.Filter) todo.Filter {
	if f.Conditions = slices.Clone(f.Conditions); len(f.Conditions) == 0 {
		f.Conditions = nil
	}
	for i, c := range f.Conditions {
		c.Text = oneLine(c.Text)
		if c.Number == 0 {
			c.Number = 0 // never -0
		}
		if c.Labels = slices.Clone(c.Labels); len(c.Labels) == 0 {
			c.Labels = nil
		}
		for j, l := range c.Labels {
			if clean := oneLine(l); clean != l {
				c.Labels[j] = strings.TrimSpace(clean)
			}
		}
		if c.Group != nil {
			g := cleanFilter(*c.Group)
			c.Group = &g
		}
		f.Conditions[i] = c
	}
	return f
}
