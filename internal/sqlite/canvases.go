package sqlite

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dsrosen6/todomux/internal/sqlite/sqlcgen"
	"github.com/dsrosen6/todomux/internal/todo"
)

// nodeJSON is a layout tree node as stored in canvases.layout. Exactly one
// field is set.
type nodeJSON struct {
	Split  *splitJSON  `json:"split,omitempty"`
	Widget *widgetJSON `json:"widget,omitempty"`
}

type splitJSON struct {
	Dir   todo.Dir  `json:"dir"`
	Ratio float64   `json:"ratio"`
	A     *nodeJSON `json:"a"`
	B     *nodeJSON `json:"b"`
}

type widgetJSON struct {
	ViewID        todo.ViewID `json:"view_id,omitzero"`
	TitleOverride string      `json:"title_override,omitempty"`
}

// CreateCanvas inserts c, after every other canvas, and returns it with its new ID. A name already
// taken (ignoring ASCII case) gives an error wrapping [todo.ErrConflict].
func (s *Store) CreateCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	layout, err := encodeLayout(c.Root)
	if err != nil {
		return todo.Canvas{}, fmt.Errorf("encoding canvas %q: %w", c.Name, err)
	}
	id, err := s.q.CreateCanvas(ctx, sqlcgen.CreateCanvasParams{Name: c.Name, Layout: layout})
	if err != nil {
		return todo.Canvas{}, fmt.Errorf("creating canvas %q: %w", c.Name, mapErr(err))
	}
	c.ID = todo.CanvasID(id)
	return c, nil
}

// UpdateCanvas replaces the canvas with c.ID, which keeps its place and its lock. A missing canvas gives an
// error wrapping [todo.ErrNotFound].
func (s *Store) UpdateCanvas(ctx context.Context, c todo.Canvas) error {
	layout, err := encodeLayout(c.Root)
	if err != nil {
		return fmt.Errorf("encoding canvas %q: %w", c.Name, err)
	}
	n, err := s.q.UpdateCanvas(ctx, sqlcgen.UpdateCanvasParams{ID: int64(c.ID), Name: c.Name, Layout: layout})
	if err != nil {
		return fmt.Errorf("updating canvas %d: %w", c.ID, mapErr(err))
	}
	if n == 0 {
		return todo.NotFoundf("there is no canvas %d", c.ID)
	}
	return nil
}

// LockCanvas locks or unlocks the canvas with the given ID. A missing canvas
// gives an error wrapping [todo.ErrNotFound].
func (s *Store) LockCanvas(ctx context.Context, id todo.CanvasID, locked bool) error {
	n, err := s.q.LockCanvas(ctx, sqlcgen.LockCanvasParams{ID: int64(id), Locked: boolInt(locked)})
	if err != nil {
		return fmt.Errorf("locking canvas %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no canvas %d", id)
	}
	return nil
}

// DeleteCanvas deletes the canvas with the given ID for good. A missing canvas
// gives an error wrapping [todo.ErrNotFound].
func (s *Store) DeleteCanvas(ctx context.Context, id todo.CanvasID) error {
	n, err := s.q.DeleteCanvas(ctx, int64(id))
	if err != nil {
		return fmt.Errorf("deleting canvas %d: %w", id, err)
	}
	if n == 0 {
		return todo.NotFoundf("there is no canvas %d", id)
	}
	return nil
}

// GetCanvas returns the canvas with the given ID, or an error wrapping
// [todo.ErrNotFound].
func (s *Store) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	row, err := s.q.GetCanvas(ctx, int64(id))
	if err != nil {
		return todo.Canvas{}, rowErr("canvas", id, err)
	}
	return decodeCanvas(row)
}

// ListCanvases returns every canvas in the order of [Store.CanvasOrder]. A widget whose view
// is in the Trash still names it: the service keeps such links out of
// sight (see ADR 0010).
func (s *Store) ListCanvases(ctx context.Context) ([]todo.Canvas, error) {
	rows, err := s.q.ListCanvases(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing canvases: %w", err)
	}
	return decodeCanvases(rows)
}

// CanvasOrder returns every canvas, those in the Trash too, in their order.
func (s *Store) CanvasOrder(ctx context.Context) ([]todo.CanvasID, error) {
	rows, err := s.q.CanvasOrder(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the order of canvases: %w", err)
	}
	ids := make([]todo.CanvasID, len(rows))
	for i, id := range rows {
		ids[i] = todo.CanvasID(id)
	}
	return ids, nil
}

// SetCanvasOrder gives canvases the order of ids, which must be every canvas,
// as [Store.CanvasOrder] returns them.
func (s *Store) SetCanvasOrder(ctx context.Context, ids []todo.CanvasID) error {
	for i, id := range ids {
		if err := s.q.SetCanvasPosition(ctx, sqlcgen.SetCanvasPositionParams{ID: int64(id), Position: int64(i + 1)}); err != nil {
			return fmt.Errorf("ordering canvas %d: %w", id, err)
		}
	}
	return nil
}

// ListTrashedCanvases returns every canvas in the Trash, in creation order.
func (s *Store) ListTrashedCanvases(ctx context.Context) ([]todo.Canvas, error) {
	rows, err := s.q.ListTrashedCanvases(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing canvases in the trash: %w", err)
	}
	return decodeCanvases(rows)
}

func decodeCanvases(rows []sqlcgen.Canvas) ([]todo.Canvas, error) {
	var err error
	canvases := make([]todo.Canvas, len(rows))
	for i, r := range rows {
		if canvases[i], err = decodeCanvas(r); err != nil {
			return nil, err
		}
	}
	return canvases, nil
}

func decodeCanvas(r sqlcgen.Canvas) (todo.Canvas, error) {
	var n *nodeJSON
	if err := json.Unmarshal([]byte(r.Layout), &n); err != nil {
		return todo.Canvas{}, fmt.Errorf("decoding canvas %d: %w", r.ID, err)
	}
	root, err := fromJSON(n)
	if err != nil {
		return todo.Canvas{}, fmt.Errorf("decoding canvas %d: %w", r.ID, err)
	}
	return todo.Canvas{ID: todo.CanvasID(r.ID), Name: r.Name, Root: root, Locked: r.Locked != 0}, nil
}

func encodeLayout(root todo.Node) (string, error) {
	b, err := json.Marshal(toJSON(root))
	return string(b), err
}

func toJSON(n todo.Node) *nodeJSON {
	switch n := n.(type) {
	case todo.Split:
		return &nodeJSON{Split: &splitJSON{Dir: n.Dir, Ratio: n.Ratio, A: toJSON(n.A), B: toJSON(n.B)}}
	case todo.WidgetNode:
		return &nodeJSON{Widget: &widgetJSON{ViewID: n.ViewID, TitleOverride: n.TitleOverride}}
	}
	return nil
}

func fromJSON(n *nodeJSON) (todo.Node, error) {
	switch {
	case n == nil:
		return nil, nil
	case n.Split != nil:
		a, err := fromJSON(n.Split.A)
		if err != nil {
			return nil, err
		}
		b, err := fromJSON(n.Split.B)
		if err != nil {
			return nil, err
		}
		return todo.Split{Dir: n.Split.Dir, Ratio: n.Split.Ratio, A: a, B: b}, nil
	case n.Widget != nil:
		return todo.WidgetNode{ViewID: n.Widget.ViewID, TitleOverride: n.Widget.TitleOverride}, nil
	}
	return nil, fmt.Errorf("layout node is neither a split nor a widget")
}
