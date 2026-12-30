package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// byName returns the one of things called name, ignoring case unless that
// leaves several. An unknown name is an error saying which there are.
func byName[T any](kind, where, name string, things []T, nameOf func(T) string) (T, error) {
	var found []T
	names := make([]string, len(things))
	for i, t := range things {
		names[i] = nameOf(t)
		if names[i] == name {
			return t, nil
		}
		if strings.EqualFold(names[i], strings.TrimSpace(name)) {
			found = append(found, t)
		}
	}
	if len(found) > 0 {
		return found[0], nil
	}
	var none T
	if len(names) == 0 {
		return none, unknownName{kind, name, fmt.Sprintf("there is no %s%s called %q: there are none at all", kind, where, name)}
	}
	return none, unknownName{kind, name, fmt.Sprintf("there is no %s%s called %q; there is %s", kind, where, name, quoted(names))}
}

// An unknownName is the error for a name that no thing of a kind has.
type unknownName struct{ kind, name, text string }

func (e unknownName) Error() string { return e.text }

// orInTrash returns err, adding to it, if it is that no view, collection or
// canvas has a name, that one in the Trash does, by itself or with its
// collection: the one deleted last.
func (s *server) orInTrash(ctx context.Context, err error) error {
	unknown, ok := errors.AsType[unknownName](err)
	if !ok {
		return err
	}
	switch kind := todo.TrashKind(unknown.kind); kind {
	case todo.TrashView, todo.TrashCollection, todo.TrashCanvas:
		trash, terr := s.svc.ListTrash(ctx)
		if terr != nil {
			return terr
		}
		name, e, ok := todo.FindTrashed(trash, kind, unknown.name)
		switch {
		case !ok:
		case e.Kind != kind:
			return fmt.Errorf("%w. The %s %q is in the collection %q, which is in the Trash: restore_from_trash brings that collection back, given its ID, %d", err, kind, name, e.Name, e.ID)
		default:
			return fmt.Errorf("%w. The %s %q is in the Trash: restore_from_trash brings it back, given its ID, %d", err, kind, name, e.ID)
		}
	}
	return err
}

// maxListed is how many names an error lists.
const maxListed = 60

// quoted lists names for an error.
func quoted(names []string) string {
	more := ""
	if n := len(names) - maxListed; n > 0 {
		names, more = names[:maxListed], fmt.Sprintf(" and %d more", n)
	}
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	return strings.Join(q, ", ") + more
}

// collection returns the collection called name.
func (s *server) collection(ctx context.Context, name string) (todo.Collection, error) {
	all, err := s.svc.ListCollections(ctx)
	if err != nil {
		return todo.Collection{}, err
	}
	c, err := byName("collection", "", name, all, func(c todo.Collection) string { return c.Name })
	return c, s.orInTrash(ctx, err)
}

// view returns the view called name.
func (s *server) view(ctx context.Context, name string) (todo.View, error) {
	all, err := s.svc.ListViews(ctx)
	if err != nil {
		return todo.View{}, err
	}
	v, err := byName("view", "", name, all, func(v todo.View) string { return v.Name })
	return v, s.orInTrash(ctx, err)
}

// A table is a collection with its custom columns: what is needed to read
// and write its tasks by name.
type table struct {
	todo.Collection
	custom []todo.Column
}

// table returns the collection c with its columns.
func (s *server) table(ctx context.Context, c todo.Collection) (table, error) {
	cols, err := s.svc.ListColumns(ctx, c.ID)
	return table{c, cols}, err
}

// tables reads the collections of tasks, each once.
type tables struct {
	s    *server
	byID map[todo.CollectionID]table
}

func (s *server) tables() *tables { return &tables{s: s, byID: map[todo.CollectionID]table{}} }

// of returns the collection with the given ID.
func (ts *tables) of(ctx context.Context, id todo.CollectionID) (table, error) {
	if t, ok := ts.byID[id]; ok {
		return t, nil
	}
	all, err := ts.s.svc.ListCollections(ctx)
	if err != nil {
		return table{}, err
	}
	i := slices.IndexFunc(all, func(c todo.Collection) bool { return c.ID == id })
	if i < 0 {
		return table{}, todo.NotFoundf("its collection is gone")
	}
	t, err := ts.s.table(ctx, all[i])
	if err == nil {
		ts.byID[id] = t
	}
	return t, err
}

// fresh is [tables.of] as the collection is now, not as it was read.
func (ts *tables) fresh(ctx context.Context, id todo.CollectionID) (table, error) {
	delete(ts.byID, id)
	return ts.of(ctx, id)
}

// columns are all of t's columns, by the collection's names for them: Title,
// the custom ones, then the other built-in ones.
func (t table) columns() []todo.Column {
	return slices.Concat([]todo.Column{t.Title()}, t.custom, t.Placed())
}

// column returns t's column called name.
func (t table) column(name string) (todo.Column, error) {
	return ColumnNamed(name, t.Collection, t.columns())
}

// ColumnNamed returns the one of cols, columns of c, called name. An unknown
// name is an error saying which there are.
func ColumnNamed(name string, c todo.Collection, cols []todo.Column) (todo.Column, error) {
	return byName("column", " in "+c.Name, name, cols, func(c todo.Column) string { return c.Name })
}

// nameOf returns the name of t's column with the given ID.
func (t table) nameOf(id todo.ColumnID) string {
	cols := t.columns()
	if i := slices.IndexFunc(cols, func(c todo.Column) bool { return c.ID == id }); i >= 0 {
		return cols[i].Name
	}
	return ""
}

func labelOf(o todo.Option) string { return o.Label }

// option returns c's option, or status, with the given label.
func option(c todo.Column, label string) (todo.Option, error) {
	if c.Type == todo.TypeStatus {
		return byName("status", " in "+c.Name, label, c.Statuses(), labelOf)
	}
	return byName("option", " in "+c.Name, label, c.Options, labelOf)
}

// category returns Status column c's category called name.
func category(c todo.Column, name string) (todo.Category, error) {
	return byName("category", " in "+c.Name, name, c.Categories, func(k todo.Category) string { return k.Name })
}
