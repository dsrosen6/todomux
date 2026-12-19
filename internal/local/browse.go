package local

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// QueryCollection implements [todo.Service].
func (s *Service) QueryCollection(ctx context.Context, id todo.CollectionID, opts todo.QueryOptions) (todo.ViewResult, error) {
	return s.FindTasks(ctx, id, todo.TaskQuery{}, opts)
}

// FindTasks implements [todo.Service].
func (s *Service) FindTasks(ctx context.Context, id todo.CollectionID, q todo.TaskQuery, opts todo.QueryOptions) (todo.ViewResult, error) {
	coll, err := collection(ctx, s.store, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	columns, err := s.store.ListColumns(ctx, id)
	if err != nil {
		return todo.ViewResult{}, err
	}
	view, all := collectionView(coll, columns), append(columns, coll.Placed()...)
	view.Filter, view.Sorts = q.Filter, q.Sorts
	if err := checkQuery(view, all); err != nil {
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
	found := searchTasks(q.Search, arrange(all, view.Columns), tasks)
	r := computeView(view, all, found, now, opts.WeekStart)
	r.Hidden += len(tasks) - len(found)
	r.Collection = coll
	return r, nil
}

// checkQuery rejects a one-off query, as the view it makes, that no saved
// view could have. Where a saved view drops what refers to a column its
// collection doesn't have, a question about one is a mistake.
func checkQuery(v todo.View, columns []todo.Column) error {
	stray := todo.Strays(columns)
	var err error
	missing := func(id todo.ColumnID) {
		if err == nil && stray(id) {
			err = fmt.Errorf("collection %q has no column %d: %w", v.Name, id, todo.ErrInvalid)
		}
	}
	v.Filter.Rewrite(func(c todo.Condition) (todo.Condition, bool) {
		missing(c.Column)
		return c, true
	})
	for _, s := range v.Sorts {
		missing(s.Column)
	}
	if err != nil {
		return err
	}
	if err := v.Filter.Check(arrange(columns, nil)); err != nil {
		return err
	}
	return checkSorts(v, columns)
}

// searchTasks returns the tasks in which every word of search is found, as
// [todo.TaskQuery] says.
func searchTasks(search string, columns []todo.ViewColumn, tasks []todo.Task) []todo.Task {
	words := strings.Fields(foldCase(search))
	if len(words) == 0 {
		return tasks
	}
	var found []todo.Task
	for _, t := range tasks {
		texts := []string{foldCase(t.Title)}
		for _, c := range columns {
			if v, ok := c.Value(t); ok && !todo.IsStamp(c.ID) {
				for _, text := range textsOf(c.Column, v) {
					texts = append(texts, foldCase(text))
				}
			}
		}
		if !slices.ContainsFunc(words, func(w string) bool {
			return !slices.ContainsFunc(texts, func(s string) bool { return strings.Contains(s, w) })
		}) {
			found = append(found, t)
		}
	}
	return found
}

// textsOf returns the texts a search looks in for v, a value of column c.
func textsOf(c todo.Column, v todo.Value) []string {
	switch v := v.(type) {
	case todo.Text:
		return []string{string(v)}
	case todo.Number:
		return []string{strconv.FormatFloat(float64(v), 'f', -1, 64)}
	case todo.Date:
		return []string{v.String()}
	}
	return labelsOf(c, v)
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
	views, err := s.ListViews(ctx)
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
