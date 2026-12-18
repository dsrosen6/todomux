package local

import (
	"context"

	"github.com/dsrosen6/todomux/internal/todo"
)

// QueryCollection implements [todo.Service].
func (s *Service) QueryCollection(ctx context.Context, id todo.CollectionID, opts todo.QueryOptions) (todo.ViewResult, error) {
	coll, err := collection(ctx, s.store, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	columns, err := s.store.ListColumns(ctx, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	tasks, err := s.store.ListTasks(ctx, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	now := s.nowFor(opts)
	for i, t := range tasks {
		tasks[i] = inLocation(t, now.Location())
	}
	r := computeView(collectionView(coll, columns), append(columns, coll.Placed()...), tasks, now, opts.WeekStart)
	r.Collection = coll
	return r, nil
}

// collectionView is the fixed view of every task in c, whose custom
// columns are columns: each one listed, so that none is hidden, then
// Created and Updated shown and the body hidden.
func collectionView(c todo.Collection, columns []todo.Column) todo.View {
	v := todo.View{Name: c.Name, Type: todo.ViewTable, Collection: c.ID}
	for _, col := range columns {
		v.Columns = append(v.Columns, todo.ColumnEntry{Column: col.ID})
	}
	v.Columns = append(v.Columns,
		todo.ColumnEntry{Column: todo.CreatedColumnID},
		todo.ColumnEntry{Column: todo.UpdatedColumnID},
		todo.ColumnEntry{Column: todo.BodyColumnID, Hidden: true},
	)
	return v
}

// MatchingViews implements [todo.Service].
func (s *Service) MatchingViews(ctx context.Context, id todo.TaskID, opts todo.QueryOptions) ([]todo.View, error) {
	t, err := s.store.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	coll, err := collection(ctx, s.store, t.CollectionID)
	if err != nil {
		return nil, err
	}
	columns, err := s.store.ListColumns(ctx, t.CollectionID)
	if err != nil {
		return nil, err
	}
	views, err := s.store.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	now := s.nowFor(opts)
	t = inLocation(t, now.Location())
	all := append(columns, coll.Placed()...)
	var out []todo.View
	for _, v := range views {
		if v.Collection != t.CollectionID {
			continue
		}
		m := matcher{arrange(all, v.Columns), now, opts.WeekStart}
		if m.matchFilter(v.Filter, t) {
			out = append(out, v)
		}
	}
	return out, nil
}
