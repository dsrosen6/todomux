package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

// Trash puts the thing ref names in the Trash, deleted at the given time.
// with says that it is a view going with its collection. A thing that is
// missing, or there already, gives an error wrapping [todo.ErrNotFound].
func (s *Store) Trash(ctx context.Context, ref todo.TrashRef, at time.Time, with bool) error {
	stamp := sql.NullString{String: formatTime(at), Valid: true}
	var (
		n   int64
		err error
	)
	switch ref.Kind {
	case todo.TrashTask:
		n, err = s.q.TrashTask(ctx, sqlcgen.TrashTaskParams{ID: ref.ID, DeletedAt: stamp})
	case todo.TrashCollection:
		n, err = s.q.TrashCollection(ctx, sqlcgen.TrashCollectionParams{ID: ref.ID, DeletedAt: stamp})
	case todo.TrashView:
		p := sqlcgen.TrashViewParams{ID: ref.ID, DeletedAt: stamp}
		if with {
			p.WithCollection = 1
		}
		n, err = s.q.TrashView(ctx, p)
	case todo.TrashCanvas:
		n, err = s.q.TrashCanvas(ctx, sqlcgen.TrashCanvasParams{ID: ref.ID, DeletedAt: stamp})
	case todo.TrashColumn:
		n, err = s.q.TrashColumn(ctx, sqlcgen.TrashColumnParams{ID: ref.ID, DeletedAt: stamp})
	default:
		err = errors.ErrUnsupported
	}
	if err != nil {
		return fmt.Errorf("moving %s %d to the trash: %w", ref.Kind, ref.ID, err)
	}
	if n == 0 {
		return fmt.Errorf("%s %d: %w", ref.Kind, ref.ID, todo.ErrNotFound)
	}
	return nil
}

// Restore takes the thing ref names out of the Trash, called name (a task
// keeps its title). A thing that isn't there gives an error wrapping
// [todo.ErrNotFound], and a name already taken one wrapping
// [todo.ErrConflict].
func (s *Store) Restore(ctx context.Context, ref todo.TrashRef, name string) error {
	var (
		n   int64
		err error
	)
	switch ref.Kind {
	case todo.TrashTask:
		n, err = s.q.RestoreTask(ctx, ref.ID)
	case todo.TrashCollection:
		n, err = s.q.RestoreCollection(ctx, sqlcgen.RestoreCollectionParams{ID: ref.ID, Name: name})
	case todo.TrashView:
		n, err = s.q.RestoreView(ctx, sqlcgen.RestoreViewParams{ID: ref.ID, Name: name})
	case todo.TrashCanvas:
		n, err = s.q.RestoreCanvas(ctx, sqlcgen.RestoreCanvasParams{ID: ref.ID, Name: name})
	case todo.TrashColumn:
		n, err = s.q.RestoreColumn(ctx, sqlcgen.RestoreColumnParams{ID: ref.ID, Name: name})
	default:
		err = errors.ErrUnsupported
	}
	if err != nil {
		return fmt.Errorf("restoring %s %d: %w", ref.Kind, ref.ID, mapErr(err))
	}
	if n == 0 {
		return fmt.Errorf("%s %d: %w", ref.Kind, ref.ID, todo.ErrNotFound)
	}
	return nil
}

// ListTrash returns what is in the Trash of the given kinds, or of every
// kind when none is given, what went with its collection or was deleted
// from one since deleted included, in no promised order.
func (s *Store) ListTrash(ctx context.Context, kinds ...todo.TrashKind) ([]todo.Trashed, error) {
	var out []todo.Trashed
	var failed error
	add := func(kind todo.TrashKind, id int64, name string, deleted sql.NullString, rest todo.Trashed) {
		rest.TrashRef, rest.Name = todo.TrashRef{Kind: kind, ID: id}, name
		at, err := time.Parse(time.RFC3339Nano, deleted.String)
		if err != nil {
			failed = fmt.Errorf("%s %d: deleted_at: %w", kind, id, err)
		}
		rest.Deleted = at
		out = append(out, rest)
	}
	if len(kinds) == 0 {
		kinds = todo.TrashKinds
	}
	for _, kind := range kinds {
		var err error
		switch kind {
		case todo.TrashTask:
			var rows []sqlcgen.ListTaskTrashRow
			rows, err = s.q.ListTaskTrash(ctx)
			for _, r := range rows {
				add(kind, r.ID, r.Title, r.DeletedAt, todo.Trashed{Collection: todo.CollectionID(r.CollectionID)})
			}
		case todo.TrashCollection:
			var rows []sqlcgen.ListCollectionTrashRow
			rows, err = s.q.ListCollectionTrash(ctx)
			for _, r := range rows {
				add(kind, r.ID, r.Name, r.DeletedAt, todo.Trashed{Tasks: int(r.TaskCount)})
			}
		case todo.TrashView:
			var rows []sqlcgen.View
			rows, err = s.q.ListTrashedViews(ctx)
			for _, r := range rows {
				v, derr := decodeView(r)
				if derr != nil {
					return nil, derr
				}
				add(kind, r.ID, r.Name, r.DeletedAt, todo.Trashed{Collection: v.Collection, WithCollection: r.WithCollection != 0})
			}
		case todo.TrashCanvas:
			var rows []sqlcgen.Canvas
			rows, err = s.q.ListTrashedCanvases(ctx)
			for _, r := range rows {
				add(kind, r.ID, r.Name, r.DeletedAt, todo.Trashed{})
			}
		case todo.TrashColumn:
			var rows []sqlcgen.ListColumnTrashRow
			rows, err = s.q.ListColumnTrash(ctx)
			for _, r := range rows {
				add(kind, r.ID, r.Name, r.DeletedAt, todo.Trashed{Collection: todo.CollectionID(r.CollectionID), Tasks: int(r.TaskCount)})
			}
		}
		if err = errors.Join(err, failed); err != nil {
			return nil, fmt.Errorf("listing the trash: %w", err)
		}
	}
	return out, nil
}

// keepTrashed returns data, the new JSON object of a task's values or a
// collection's defaults, with what old, the one it replaces, has for
// columns in the Trash: whoever writes data never saw those, and they
// come back with the column.
func (s *Store) keepTrashed(ctx context.Context, collection todo.CollectionID, old, data string) (string, error) {
	if old == "{}" {
		return data, nil
	}
	trashed, err := s.q.ListTrashedColumnIDs(ctx, int64(collection))
	if err != nil {
		return "", fmt.Errorf("listing columns in the trash: %w", err)
	}
	if len(trashed) == 0 {
		return data, nil
	}
	var kept, values map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal([]byte(old), &kept), json.Unmarshal([]byte(data), &values)); err != nil {
		return "", fmt.Errorf("decoding values: %w", err)
	}
	for key, v := range kept {
		if id, err := strconv.ParseInt(key, 10, 64); err == nil && slices.Contains(trashed, id) {
			values[key] = v
		}
	}
	b, err := json.Marshal(values)
	if err != nil {
		return "", fmt.Errorf("encoding values: %w", err)
	}
	return string(b), nil
}
