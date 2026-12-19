package sqlite

import (
	"context"
	"fmt"

	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

// CreateColumn inserts c after its collection's other columns and returns
// it with its new ID. A name already taken in the collection (ignoring
// ASCII case) gives an error wrapping [todo.ErrConflict]; a missing
// collection one wrapping [todo.ErrNotFound].
func (s *Store) CreateColumn(ctx context.Context, c todo.Column) (todo.Column, error) {
	cfg, err := encodeConfig(c)
	if err != nil {
		return todo.Column{}, err
	}
	id, err := s.q.CreateColumn(ctx, sqlcgen.CreateColumnParams{
		CollectionID: int64(c.CollectionID),
		Name:         c.Name,
		Type:         string(c.Type),
		Config:       cfg,
	})
	if err != nil {
		return todo.Column{}, fmt.Errorf("creating column %q: %w", c.Name, mapErr(err))
	}
	c.ID = todo.ColumnID(id)
	return c, nil
}

// GetColumn returns the column with the given ID, or an error wrapping
// [todo.ErrNotFound].
func (s *Store) GetColumn(ctx context.Context, id todo.ColumnID) (todo.Column, error) {
	r, err := s.q.GetColumn(ctx, int64(id))
	if err != nil {
		return todo.Column{}, fmt.Errorf("column %d: %w", id, mapErr(err))
	}
	return decodeColumn(r)
}

// ListColumns returns the columns of the given collection, ordered by
// position.
func (s *Store) ListColumns(ctx context.Context, collection todo.CollectionID) ([]todo.Column, error) {
	rows, err := s.q.ListColumns(ctx, int64(collection))
	if err != nil {
		return nil, fmt.Errorf("listing columns: %w", err)
	}
	cols := make([]todo.Column, len(rows))
	for i, r := range rows {
		if cols[i], err = decodeColumn(r); err != nil {
			return nil, err
		}
	}
	return cols, nil
}

// UpdateColumn writes c's name, type and type-specific settings over the
// column with c.ID. A missing column gives an error wrapping [todo.ErrNotFound].
func (s *Store) UpdateColumn(ctx context.Context, c todo.Column) error {
	cfg, err := encodeConfig(c)
	if err != nil {
		return err
	}
	n, err := s.q.UpdateColumn(ctx, sqlcgen.UpdateColumnParams{ID: int64(c.ID), Name: c.Name, Type: string(c.Type), Config: cfg})
	if err != nil {
		return fmt.Errorf("updating column %d: %w", c.ID, mapErr(err))
	}
	if n == 0 {
		return fmt.Errorf("column %d: %w", c.ID, todo.ErrNotFound)
	}
	return nil
}

// DeleteColumn deletes the column with the given ID for good, with its
// tasks' values, its default and its collection's check if it names the
// column. Call it in a transaction. A missing column gives an error
// wrapping [todo.ErrNotFound].
func (s *Store) DeleteColumn(ctx context.Context, id todo.ColumnID) error {
	coll, err := s.q.DeleteColumn(ctx, int64(id))
	if err != nil {
		return fmt.Errorf("column %d: %w", id, mapErr(err))
	}
	if err := s.q.DropColumnDefault(ctx, sqlcgen.DropColumnDefaultParams{Path: jsonKey(id), CollectionID: coll}); err != nil {
		return fmt.Errorf("dropping the default of column %d: %w", id, err)
	}
	if err := s.q.DropColumnDoneWhen(ctx, sqlcgen.DropColumnDoneWhenParams{CollectionID: coll, ColumnID: int64(id)}); err != nil {
		return fmt.Errorf("dropping the check with column %d: %w", id, err)
	}
	return s.ClearValues(ctx, todo.Column{ID: id, CollectionID: todo.CollectionID(coll)})
}

// jsonKey is the JSON path of column id's member in tasks.data and
// collections.defaults.
func jsonKey(id todo.ColumnID) string {
	return fmt.Sprintf(`$."%d"`, id)
}

// ClearValues removes c's value from every task in its collection.
func (s *Store) ClearValues(ctx context.Context, c todo.Column) error {
	err := s.q.ClearColumnValues(ctx, sqlcgen.ClearColumnValuesParams{
		Path:         jsonKey(c.ID),
		CollectionID: int64(c.CollectionID),
	})
	if err != nil {
		return fmt.Errorf("clearing values of column %d: %w", c.ID, err)
	}
	return nil
}

// columnTypes returns the type of every column in the given collection,
// leaving out those in the Trash: so no read returns a value or a default
// of theirs.
func (s *Store) columnTypes(ctx context.Context, collection todo.CollectionID) (map[todo.ColumnID]todo.ColumnType, error) {
	cols, err := s.ListColumns(ctx, collection)
	if err != nil {
		return nil, err
	}
	types := make(map[todo.ColumnID]todo.ColumnType, len(cols))
	for _, c := range cols {
		types[c.ID] = c.Type
	}
	return types, nil
}
