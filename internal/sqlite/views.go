package sqlite

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

// viewDefinition is the JSON stored in views.definition: everything about
// a view except its ID, name and type. Later fields (filter, sorts, …) are
// added here without a migration.
type viewDefinition struct {
	Sources []todo.CollectionID `json:"sources"`
	Number  numberDefinition    `json:"number,omitzero"`
}

// numberDefinition is a view's [todo.NumberSettings].
type numberDefinition struct {
	Aggregate todo.Aggregate `json:"aggregate,omitempty"`
	Column    todo.ColumnID  `json:"column,omitzero"`
	Title     string         `json:"title,omitempty"`
	Prefix    string         `json:"prefix,omitempty"`
	Suffix    string         `json:"suffix,omitempty"`
}

// CreateView inserts v and returns it with its new ID. A name already
// taken (ignoring ASCII case) gives an error wrapping [todo.ErrConflict].
func (s *Store) CreateView(ctx context.Context, v todo.View) (todo.View, error) {
	def, err := encodeView(v)
	if err != nil {
		return todo.View{}, err
	}
	id, err := s.q.CreateView(ctx, sqlcgen.CreateViewParams{Name: v.Name, Type: string(v.Type), Definition: def})
	if err != nil {
		return todo.View{}, fmt.Errorf("creating view %q: %w", v.Name, mapErr(err))
	}
	v.ID = todo.ViewID(id)
	return v, nil
}

// UpdateView replaces the view with v.ID. A missing view gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) UpdateView(ctx context.Context, v todo.View) error {
	def, err := encodeView(v)
	if err != nil {
		return err
	}
	n, err := s.q.UpdateView(ctx, sqlcgen.UpdateViewParams{ID: int64(v.ID), Name: v.Name, Type: string(v.Type), Definition: def})
	if err != nil {
		return fmt.Errorf("updating view %d: %w", v.ID, mapErr(err))
	}
	if n == 0 {
		return fmt.Errorf("view %d: %w", v.ID, todo.ErrNotFound)
	}
	return nil
}

// GetView returns the view with the given ID, or an error wrapping
// [todo.ErrNotFound].
func (s *Store) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	row, err := s.q.GetView(ctx, int64(id))
	if err != nil {
		return todo.View{}, fmt.Errorf("view %d: %w", id, mapErr(err))
	}
	return decodeView(row)
}

// ListViews returns every view in creation order.
func (s *Store) ListViews(ctx context.Context) ([]todo.View, error) {
	rows, err := s.q.ListViews(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing views: %w", err)
	}
	views := make([]todo.View, len(rows))
	for i, r := range rows {
		if views[i], err = decodeView(r); err != nil {
			return nil, err
		}
	}
	return views, nil
}

// DeleteView deletes the view with the given ID. A missing view gives an
// error wrapping [todo.ErrNotFound].
func (s *Store) DeleteView(ctx context.Context, id todo.ViewID) error {
	n, err := s.q.DeleteView(ctx, int64(id))
	if err != nil {
		return fmt.Errorf("deleting view %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("view %d: %w", id, todo.ErrNotFound)
	}
	return nil
}

func encodeView(v todo.View) (string, error) {
	b, err := json.Marshal(viewDefinition{Sources: v.Sources, Number: numberDefinition(v.Number)})
	if err != nil {
		return "", fmt.Errorf("encoding view %q: %w", v.Name, err)
	}
	return string(b), nil
}

func decodeView(r sqlcgen.View) (todo.View, error) {
	var def viewDefinition
	if err := json.Unmarshal([]byte(r.Definition), &def); err != nil {
		return todo.View{}, fmt.Errorf("decoding view %d: %w", r.ID, err)
	}
	return todo.View{
		ID:      todo.ViewID(r.ID),
		Name:    r.Name,
		Type:    todo.ViewType(r.Type),
		Sources: def.Sources,
		Number:  todo.NumberSettings(def.Number),
	}, nil
}
