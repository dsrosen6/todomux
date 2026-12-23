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
	Collection todo.CollectionID `json:"collection"`
	Sorts      []sortDefinition  `json:"sorts,omitempty"`
	Columns    []columnEntry     `json:"columns,omitempty"`
	Pin        todo.ColumnID     `json:"pin,omitzero"`
	Number     numberDefinition  `json:"number,omitzero"`
	Filter     filterDefinition  `json:"filter,omitzero"`
	Check      checkDefinition   `json:"check,omitzero"`
}

// checkDefinition is a view's or a collection's [todo.Check].
type checkDefinition struct {
	Column   todo.ColumnID   `json:"column,omitzero"`
	Status   todo.OptionID   `json:"status,omitzero"`
	Category todo.CategoryID `json:"category,omitzero"`
}

// sortDefinition is one of a view's [todo.Sort] keys.
type sortDefinition struct {
	Column todo.ColumnID `json:"column"`
	Desc   bool          `json:"desc,omitzero"`
}

// columnEntry is a [todo.ColumnEntry] in a view definition.
type columnEntry struct {
	Column todo.ColumnID `json:"column"`
	Hidden bool          `json:"hidden,omitzero"`
	Width  int           `json:"width,omitzero"`
	// Wrap is -1 for full, or a number of lines.
	Wrap todo.Wrap `json:"wrap,omitzero"`
}

// numberDefinition is a view's [todo.NumberSettings].
type numberDefinition struct {
	Aggregate todo.Aggregate   `json:"aggregate,omitempty"`
	Column    todo.ColumnID    `json:"column,omitzero"`
	Title     string           `json:"title,omitempty"`
	Prefix    string           `json:"prefix,omitempty"`
	Suffix    string           `json:"suffix,omitempty"`
	Style     todo.NumberStyle `json:"style,omitempty"`
}

// CreateView inserts v, after every other view, and returns it with its new
// ID. A name already taken (ignoring ASCII case) gives an error wrapping [todo.ErrConflict].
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

// UpdateView replaces the view with v.ID, which keeps its lock and its place. A
// missing view gives an error wrapping [todo.ErrNotFound].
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
		return todo.NotFoundf("there is no view %d", v.ID)
	}
	return nil
}

// GetView returns the view with the given ID, or an error wrapping
// [todo.ErrNotFound].
func (s *Store) GetView(ctx context.Context, id todo.ViewID) (todo.View, error) {
	row, err := s.q.GetView(ctx, int64(id))
	if err != nil {
		return todo.View{}, rowErr("view", id, err)
	}
	return decodeView(row)
}

// ViewOrder returns every view of every collection, those in the Trash too, in
// their order.
func (s *Store) ViewOrder(ctx context.Context) ([]todo.ViewID, error) {
	rows, err := s.q.ViewOrder(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the order of views: %w", err)
	}
	ids := make([]todo.ViewID, len(rows))
	for i, id := range rows {
		ids[i] = todo.ViewID(id)
	}
	return ids, nil
}

// SetViewOrder gives views the order of ids, which must be every view, as
// [Store.ViewOrder] returns them.
func (s *Store) SetViewOrder(ctx context.Context, ids []todo.ViewID) error {
	for i, id := range ids {
		if err := s.q.SetViewPosition(ctx, sqlcgen.SetViewPositionParams{ID: int64(id), Position: int64(i + 1)}); err != nil {
			return fmt.Errorf("ordering view %d: %w", id, err)
		}
	}
	return nil
}

// ListViews returns every view in the order of [Store.ViewOrder]. One that
// refers to a column in the Trash still does: the service keeps such references
// out of sight (see ADR 0010).
func (s *Store) ListViews(ctx context.Context) ([]todo.View, error) {
	rows, err := s.q.ListViews(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing views: %w", err)
	}
	return decodeViews(rows)
}

// ListTrashedViews is [Store.ListViews] for those in the Trash.
func (s *Store) ListTrashedViews(ctx context.Context) ([]todo.View, error) {
	rows, err := s.q.ListTrashedViews(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing views in the trash: %w", err)
	}
	return decodeViews(rows)
}

func decodeViews(rows []sqlcgen.View) ([]todo.View, error) {
	var err error
	views := make([]todo.View, len(rows))
	for i, r := range rows {
		if views[i], err = decodeView(r); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// LockView locks or unlocks the view with the given ID. A missing view gives an
// error wrapping [todo.ErrNotFound].
func (s *Store) LockView(ctx context.Context, id todo.ViewID, locked bool) error {
	n, err := s.q.LockView(ctx, sqlcgen.LockViewParams{ID: int64(id), Locked: boolInt(locked)})
	if err != nil {
		return fmt.Errorf("locking view %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no view %d", id)
	}
	return nil
}

// DeleteView deletes the view with the given ID for good. A missing view gives an
// error wrapping [todo.ErrNotFound].
func (s *Store) DeleteView(ctx context.Context, id todo.ViewID) error {
	n, err := s.q.DeleteView(ctx, int64(id))
	if err != nil {
		return fmt.Errorf("deleting view %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no view %d", id)
	}
	return nil
}

func encodeView(v todo.View) (string, error) {
	def := viewDefinition{Collection: v.Collection, Pin: v.Pin, Number: numberDefinition(v.Number), Filter: encodeFilter(v.Filter), Check: checkDefinition(v.Check)}
	for _, s := range v.Sorts {
		def.Sorts = append(def.Sorts, sortDefinition(s))
	}
	for _, e := range v.Columns {
		def.Columns = append(def.Columns, columnEntry(e))
	}
	b, err := json.Marshal(def)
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
	filter, err := decodeFilter(def.Filter)
	if err != nil {
		return todo.View{}, fmt.Errorf("decoding view %d: %w", r.ID, err)
	}
	v := todo.View{
		ID:         todo.ViewID(r.ID),
		Name:       r.Name,
		Type:       todo.ViewType(r.Type),
		Collection: def.Collection,
		Pin:        def.Pin,
		Number:     todo.NumberSettings(def.Number),
		Filter:     filter,
		Check:      todo.Check(def.Check),
		Locked:     r.Locked != 0,
	}
	for _, s := range def.Sorts {
		v.Sorts = append(v.Sorts, todo.Sort(s))
	}
	for _, e := range def.Columns {
		v.Columns = append(v.Columns, todo.ColumnEntry(e))
	}
	return v, nil
}
