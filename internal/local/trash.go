package local

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// What is deleted goes to the Trash: the store marks it, and leaves it out
// of what it reads. What refers to it stays stored as it was, so that
// restoring it is only taking the mark away, and is kept out of sight here
// until then (ADR 0010):
//   - a task's value in a column, and a collection's default for one: the
//     store itself never returns them while the column is in the Trash;
//   - a view's references to a column: hideColumns drops them from every
//     view read, and SaveView keeps them when a save edits nothing;
//   - a canvas's widgets showing a view: hideViews makes them empty widgets
//     that carry a link to the view, which SaveCanvas takes back.
//
// Whatever rewrites stored references (a renamed option, a deleted status)
// rewrites those in the Trash too. Removing a thing for good takes the
// references to it away for real.

// tendInterval is how often a running service removes what has been in the
// Trash too long.
const tendInterval = time.Hour

// trashedIDs returns the IDs of everything in the Trash of the given kind,
// whose ID type is ID.
func trashedIDs[ID ~int64](ctx context.Context, store Store, kind todo.TrashKind) (map[ID]bool, error) {
	trash, err := store.ListTrash(ctx, kind)
	if err != nil {
		return nil, err
	}
	ids := make(map[ID]bool, len(trash))
	for _, t := range trash {
		ids[ID(t.ID)] = true
	}
	return ids, nil
}

// missing returns err, met in finding the thing ref names, unless err wraps
// [todo.ErrNotFound] and the thing is in the Trash, by itself or with its
// collection: then it returns one that says so. What has been there too
// long to be restored is gone.
func (s *Service) missing(ctx context.Context, store Store, ref todo.TrashRef, err error) error {
	if !errors.Is(err, todo.ErrNotFound) {
		return err
	}
	trash, terr := store.ListTrash(ctx, ref.Kind, todo.TrashCollection)
	if terr != nil {
		return terr
	}
	now := s.now()
	find := func(ref todo.TrashRef) (todo.Trashed, bool) {
		i := slices.IndexFunc(trash, func(t todo.Trashed) bool { return t.TrashRef == ref })
		if i < 0 || !now.Before(expiry(trash[i])) {
			return todo.Trashed{}, false
		}
		return trash[i], true
	}
	t, found := find(ref)
	with := t.Collection
	if ref.Kind == todo.TrashTask {
		// One deleted with its collection has no mark of its own.
		if with, terr = store.TaskCollection(ctx, todo.TaskID(ref.ID)); terr != nil {
			return err
		}
	}
	if with != 0 {
		if c, ok := find(todo.InTrash(with)); ok {
			return todo.NotFoundf("%s %d is in collection %q, which is in the Trash and can be restored from there", ref.Kind, ref.ID, c.Name)
		}
	}
	if !found {
		return err
	}
	return todo.NotFoundf("%s %d is in the Trash and can be restored from there", ref.Kind, ref.ID)
}

// task returns the task with the given ID, its times in UTC.
func (s *Service) task(ctx context.Context, id todo.TaskID) (todo.Task, error) {
	t, err := s.store.GetTask(ctx, id)
	return t, s.missing(ctx, s.store, todo.InTrash(id), err)
}

// column returns the custom column with the given ID.
func (s *Service) column(ctx context.Context, store Store, id todo.ColumnID) (todo.Column, error) {
	c, err := store.GetColumn(ctx, id)
	return c, s.missing(ctx, store, todo.InTrash(id), err)
}

// hideColumns returns v, as stored, without its references to columns in
// the Trash.
func hideColumns(v todo.View, trashed map[todo.ColumnID]bool) todo.View {
	if len(trashed) == 0 {
		return v
	}
	v, _ = v.DropRefs(func(id todo.ColumnID) bool { return trashed[id] })
	return v
}

// unedited reports whether v, about to be saved over the stored view old,
// differs from what clients see of old only in its name. columns are those
// of its collection.
func unedited(old, v todo.View, columns []todo.Column) bool {
	old, _ = old.DropRefs(todo.Strays(columns))
	old.Name = v.Name
	return reflect.DeepEqual(old, v)
}

// viewsUsing returns the views that refer to the column with the given ID.
func viewsUsing(ctx context.Context, store Store, id todo.ColumnID) ([]todo.ViewID, error) {
	views, err := store.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var out []todo.ViewID
	for _, v := range views {
		if _, n := v.DropRefs(func(c todo.ColumnID) bool { return c == id }); n > 0 {
			out = append(out, v.ID)
		}
	}
	return out, nil
}

// hideViews returns c, as stored, with the widgets that show a view in the
// Trash emptied.
func hideViews(c todo.Canvas, trashed map[todo.ViewID]bool) todo.Canvas {
	c.Root, _ = todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode {
		if trashed[w.ViewID] {
			return w.Emptied()
		}
		return w
	})
	return c
}

// linked returns widget w as it is stored: showing the view it has a link
// to, if it has no other, whether that view is in the Trash or back from
// it. A link to a view for which known reports false leaves nothing.
func linked(w todo.WidgetNode, known func(todo.ViewID) bool) todo.WidgetNode {
	if w.ViewID == 0 && w.Trashed != 0 {
		if !known(w.Trashed) {
			return todo.WidgetNode{}
		}
		w.ViewID = w.Trashed
	}
	w.Trashed = 0
	return w
}

// canvasesShowing returns those of canvases, as stored, with a widget that
// shows one of views.
func canvasesShowing(canvases []todo.Canvas, views ...todo.ViewID) []todo.CanvasID {
	var out []todo.CanvasID
	for _, c := range canvases {
		if slices.ContainsFunc(views, func(id todo.ViewID) bool {
			n, _ := todo.Usage([]todo.Canvas{c}, id)
			return n > 0
		}) {
			out = append(out, c.ID)
		}
	}
	return out
}

// listed reports whether t, one of trash, has an entry of its own in the
// Trash: it didn't go there with its collection, which isn't there either.
func listed(trash []todo.Trashed, t todo.Trashed) bool {
	return !t.WithCollection && !slices.ContainsFunc(trash, func(c todo.Trashed) bool {
		return c.Kind == todo.TrashCollection && t.Collection != 0 && c.ID == int64(t.Collection)
	})
}

// entries returns the Trash as clients see it.
func (s *Service) entries(ctx context.Context, store Store) ([]todo.TrashEntry, error) {
	trash, err := store.ListTrash(ctx)
	if err != nil {
		return nil, err
	}
	collections, err := store.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var out []todo.TrashEntry
	for _, t := range trash {
		if !listed(trash, t) {
			continue
		}
		e := todo.TrashEntry{TrashRef: t.TrashRef, Name: t.Name, Collection: t.Collection, Deleted: t.Deleted, Tasks: t.Tasks}
		if i := slices.IndexFunc(collections, func(c todo.Collection) bool { return c.ID == t.Collection }); i >= 0 {
			e.CollectionName = collections[i].Name
		}
		for _, v := range trash {
			if t.Kind == todo.TrashCollection && v.Kind == todo.TrashView && int64(v.Collection) == t.ID {
				e.ViewNames = append(e.ViewNames, v.Name)
				if v.WithCollection {
					e.Views++
				}
			}
		}
		const day = 24 * time.Hour
		left := expiry(t).Sub(now)
		e.DaysLeft = min(max(int((left+day-1)/day), 0), todo.TrashDays)
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b todo.TrashEntry) int {
		return cmp.Or(b.Deleted.Compare(a.Deleted), cmp.Compare(a.Kind, b.Kind), cmp.Compare(b.ID, a.ID))
	})
	return out, nil
}

// expiry is when t is removed for good.
func expiry(t todo.Trashed) time.Time {
	return t.Deleted.Add(todo.TrashDays * 24 * time.Hour)
}

// entry returns the Trash's entry for ref.
func (s *Service) entry(ctx context.Context, store Store, ref todo.TrashRef) (todo.TrashEntry, error) {
	entries, err := s.entries(ctx, store)
	if err != nil {
		return todo.TrashEntry{}, err
	}
	i := slices.IndexFunc(entries, func(e todo.TrashEntry) bool { return e.TrashRef == ref })
	if i < 0 {
		return todo.TrashEntry{}, todo.NotFoundf("%s %d is not in the Trash", ref.Kind, ref.ID)
	}
	return entries[i], nil
}

// ListTrash implements [todo.Service].
func (s *Service) ListTrash(ctx context.Context) ([]todo.TrashEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.expire(ctx); err != nil {
		return nil, err
	}
	return s.entries(ctx, s.store)
}

// Restore implements [todo.Service].
func (s *Service) Restore(ctx context.Context, ref todo.TrashRef) (todo.TrashEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.expire(ctx); err != nil {
		return todo.TrashEntry{}, err
	}
	var (
		e      todo.TrashEntry
		events []todo.Event
	)
	err := s.store.InTx(ctx, func(tx Store) error {
		var err error
		if e, err = s.entry(ctx, tx, ref); err != nil {
			return err
		}
		events, err = restore(ctx, tx, &e)
		return err
	})
	if err != nil {
		return todo.TrashEntry{}, err
	}
	for _, ev := range events {
		s.events.publish(ev)
	}
	return e, nil
}

// restore takes e out of the Trash, setting e.Name to a free name if its
// own is taken, and returns the events that report it.
func restore(ctx context.Context, tx Store, e *todo.TrashEntry) ([]todo.Event, error) {
	switch e.Kind {
	case todo.TrashTask:
		err := tx.Restore(ctx, e.TrashRef, "")
		return []todo.Event{{Kind: todo.TaskCreated, CollectionID: e.Collection, TaskIDs: []todo.TaskID{todo.TaskID(e.ID)}}}, err
	case todo.TrashView:
		return restoreViews(ctx, tx, func(v todo.Trashed) bool { return v.TrashRef == e.TrashRef }, &e.Name)
	case todo.TrashCanvas:
		canvases, err := tx.ListCanvases(ctx)
		if err != nil {
			return nil, err
		}
		e.Name = freeName(e.Name, func(name string) bool {
			return slices.ContainsFunc(canvases, func(c todo.Canvas) bool { return strings.EqualFold(c.Name, name) })
		})
		return []todo.Event{{Kind: todo.CanvasCreated, CanvasID: todo.CanvasID(e.ID)}}, tx.Restore(ctx, e.TrashRef, e.Name)
	case todo.TrashColumn:
		return restoreColumn(ctx, tx, e)
	}
	collections, err := tx.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	e.Name = freeName(e.Name, func(name string) bool {
		return slices.ContainsFunc(collections, func(c todo.Collection) bool { return strings.EqualFold(c.Name, name) })
	})
	if err := tx.Restore(ctx, e.TrashRef, e.Name); err != nil {
		return nil, err
	}
	views, err := restoreViews(ctx, tx, func(v todo.Trashed) bool {
		return v.WithCollection && int64(v.Collection) == e.ID
	}, new(string))
	return append([]todo.Event{{Kind: todo.CollectionCreated, CollectionID: todo.CollectionID(e.ID)}}, views...), err
}

// restoreColumn is restore for a column. Its values and default, and the
// references to it in views, have been in place all along.
func restoreColumn(ctx context.Context, tx Store, e *todo.TrashEntry) ([]todo.Event, error) {
	coll, err := collection(ctx, tx, e.Collection)
	if err != nil {
		return nil, err
	}
	columns, err := tx.ListColumns(ctx, e.Collection)
	if err != nil {
		return nil, err
	}
	columns = append(columns, coll.BuiltIns()...)
	e.Name = freeName(e.Name, func(name string) bool {
		return slices.ContainsFunc(columns, func(c todo.Column) bool { return strings.EqualFold(c.Name, name) })
	})
	if err := tx.Restore(ctx, e.TrashRef, e.Name); err != nil {
		return nil, err
	}
	views, err := viewsUsing(ctx, tx, todo.ColumnID(e.ID))
	if err != nil {
		return nil, err
	}
	events := []todo.Event{{Kind: todo.ColumnCreated, CollectionID: e.Collection}}
	for _, id := range views {
		events = append(events, todo.Event{Kind: todo.ViewUpdated, ViewID: id})
	}
	return events, nil
}

// restoreViews takes the views in the Trash for which which reports true
// out of it, each under a free name, and returns the events that report it
// and the canvases that show them again. name is set to the last one's
// name.
func restoreViews(ctx context.Context, tx Store, which func(todo.Trashed) bool, name *string) ([]todo.Event, error) {
	trash, err := tx.ListTrash(ctx, todo.TrashView)
	if err != nil {
		return nil, err
	}
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var (
		events []todo.Event
		ids    []todo.ViewID
	)
	for _, t := range trash {
		if !which(t) {
			continue
		}
		*name = freeName(t.Name, func(name string) bool { return viewNamed(views, name) })
		if err := tx.Restore(ctx, t.TrashRef, *name); err != nil {
			return nil, err
		}
		id := todo.ViewID(t.ID)
		views = append(views, todo.View{ID: id, Name: *name})
		ids = append(ids, id)
		events = append(events, todo.Event{Kind: todo.ViewCreated, ViewID: id})
	}
	canvases, err := tx.ListCanvases(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range canvasesShowing(canvases, ids...) {
		events = append(events, todo.Event{Kind: todo.CanvasUpdated, CanvasID: id})
	}
	return events, nil
}

// DeleteForGood implements [todo.Service].
func (s *Service) DeleteForGood(ctx context.Context, ref todo.TrashRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.expire(ctx); err != nil {
		return err
	}
	return s.purge(ctx, func(trash []todo.Trashed, t todo.Trashed) bool {
		return t.TrashRef == ref && listed(trash, t)
	}, todo.NotFoundf("%s %d is not in the Trash", ref.Kind, ref.ID))
}

// EmptyTrash implements [todo.Service].
func (s *Service) EmptyTrash(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.expire(ctx); err != nil {
		return 0, err
	}
	entries, err := s.entries(ctx, s.store)
	if err != nil {
		return 0, err
	}
	return len(entries), s.purge(ctx, func([]todo.Trashed, todo.Trashed) bool { return true }, nil)
}

// TendTrash removes what has been in the Trash for [todo.TrashDays] days
// for good, now and every hour, until ctx is done. A service with
// subscribers does it by itself; a server, which may go for months without
// one, calls it. An error is left for the next time.
func (s *Service) TendTrash(ctx context.Context) {
	tick := time.NewTicker(tendInterval)
	defer tick.Stop()
	for {
		s.mu.Lock()
		_ = s.expire(ctx)
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// expire removes what has been in the Trash for [todo.TrashDays] days for
// good. s.mu must be held. Everything that shows or changes the Trash calls
// it first, so that nothing is found there any longer than promised.
func (s *Service) expire(ctx context.Context) error {
	now := s.now()
	return s.purge(ctx, func(_ []todo.Trashed, t todo.Trashed) bool { return !now.Before(expiry(t)) }, nil)
}

// purge removes everything in the Trash for which which reports true, given
// all that is there, for good. If that is nothing, it returns none. s.mu
// must be held.
func (s *Service) purge(ctx context.Context, which func([]todo.Trashed, todo.Trashed) bool, none error) error {
	trash, err := s.store.ListTrash(ctx)
	if err != nil {
		return err
	}
	var gone []todo.Trashed
	for _, t := range trash {
		// A view that went with its collection goes with it here too.
		if !t.WithCollection && which(trash, t) {
			gone = append(gone, t)
		}
	}
	if len(gone) == 0 {
		return none
	}
	err = s.store.InTx(ctx, func(tx Store) error {
		for _, t := range gone {
			if err := remove(ctx, tx, t); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.TrashPurged})
	return nil
}

// remove removes t from the store with every reference to it. It is no
// error if it is already gone with its collection.
func remove(ctx context.Context, tx Store, t todo.Trashed) error {
	var err error
	switch t.Kind {
	case todo.TrashTask:
		err = tx.DeleteTask(ctx, todo.TaskID(t.ID))
	case todo.TrashCanvas:
		err = tx.DeleteCanvas(ctx, todo.CanvasID(t.ID))
	case todo.TrashView:
		err = removeViews(ctx, tx, todo.ViewID(t.ID))
	case todo.TrashColumn:
		_, err = eachView(ctx, tx, t.Collection, func(v todo.View) (todo.View, bool) {
			v, n := v.DropRefs(func(id todo.ColumnID) bool { return int64(id) == t.ID })
			return v, n > 0
		})
		if err == nil {
			err = tx.DeleteColumn(ctx, todo.ColumnID(t.ID))
		}
	case todo.TrashCollection:
		// Its views are all in the Trash by now, whether they went with it
		// or before. Its tasks and columns go with its row.
		var views []todo.View
		if views, err = tx.ListTrashedViews(ctx); err != nil {
			return err
		}
		var ids []todo.ViewID
		for _, v := range views {
			if int64(v.Collection) == t.ID {
				ids = append(ids, v.ID)
			}
		}
		if err = removeViews(ctx, tx, ids...); err == nil {
			err = tx.DeleteCollection(ctx, todo.CollectionID(t.ID))
		}
	}
	if errors.Is(err, todo.ErrNotFound) {
		return nil
	}
	return err
}

// removeViews removes views in the Trash, and the links to them from every
// canvas, those in the Trash too.
func removeViews(ctx context.Context, tx Store, ids ...todo.ViewID) error {
	canvases, err := tx.ListCanvases(ctx)
	if err != nil {
		return err
	}
	trashed, err := tx.ListTrashedCanvases(ctx)
	if err != nil {
		return err
	}
	for _, c := range slices.Concat(canvases, trashed) {
		root, changed := todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode {
			if slices.Contains(ids, w.ViewID) {
				return todo.WidgetNode{}
			}
			return w
		})
		if !changed {
			continue
		}
		c.Root = root
		if err := tx.UpdateCanvas(ctx, c); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := tx.DeleteView(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
