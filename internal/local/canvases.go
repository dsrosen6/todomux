package local

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// SaveCanvas implements [todo.Service].
func (s *Service) SaveCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error) {
	name, err := cleanName("canvas", c.Name)
	if err != nil {
		return todo.Canvas{}, err
	}
	c.Name = name
	c.Root, _ = todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode {
		w.TitleOverride = oneLine(w.TitleOverride)
		return w
	})

	s.mu.Lock()
	defer s.mu.Unlock()

	views, err := s.store.ListViews(ctx)
	if err != nil {
		return todo.Canvas{}, err
	}
	exists := make(map[todo.ViewID]bool, len(views))
	for _, v := range views {
		exists[v.ID] = true
	}
	trashed, err := trashedIDs[todo.ViewID](ctx, s.store, todo.TrashView)
	if err != nil {
		return todo.Canvas{}, err
	}
	canvases, err := s.store.ListCanvases(ctx)
	if err != nil {
		return todo.Canvas{}, err
	}
	var old todo.Canvas
	if c.ID != 0 {
		i := slices.IndexFunc(canvases, func(o todo.Canvas) bool { return o.ID == c.ID })
		if i < 0 {
			return todo.Canvas{}, s.missing(ctx, s.store, todo.InTrash(c.ID), todo.NotFoundf("there is no canvas %d", c.ID))
		}
		old = canvases[i]
	}
	known := func(id todo.ViewID) bool { return exists[id] || trashed[id] }
	c.Locked = old.Locked
	if old.Locked {
		root, _ := todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode { return linked(w, known) })
		if c.Name != old.Name || !reflect.DeepEqual(root, old.Root) {
			return todo.Canvas{}, canvasLocked(old)
		}
		return hideViews(old, trashed), nil
	}
	if c.Root != nil {
		// A client that hasn't heard yet that a view on the canvas was
		// deleted still shows it there.
		err := checkNode(c.Root, func(id todo.ViewID) error {
			n, _ := todo.Usage([]todo.Canvas{old}, id)
			if exists[id] || trashed[id] && n > 0 {
				return nil
			}
			return s.missing(ctx, s.store, todo.InTrash(id), todo.NotFoundf("there is no view %d", id))
		})
		if err != nil {
			return todo.Canvas{}, fmt.Errorf("canvas %q: %w", c.Name, err)
		}
		c.Root, _ = todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode {
			return linked(w, known)
		})
	}

	for _, other := range canvases {
		if other.ID != c.ID && strings.EqualFold(other.Name, c.Name) {
			return todo.Canvas{}, todo.Conflictf("canvas %q already exists", other.Name)
		}
	}

	kind := todo.CanvasUpdated
	if c.ID == 0 {
		kind = todo.CanvasCreated
		if c, err = s.store.CreateCanvas(ctx, c); err != nil {
			return todo.Canvas{}, err
		}
	} else if err := s.store.UpdateCanvas(ctx, c); err != nil {
		return todo.Canvas{}, err
	}
	s.events.publish(todo.Event{Kind: kind, CanvasID: c.ID})
	return hideViews(c, trashed), nil
}

// MoveCanvas implements [todo.Service].
func (s *Service) MoveCanvas(ctx context.Context, id, before todo.CanvasID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	moved := false
	err := s.store.InTx(ctx, func(tx Store) error {
		canvases, err := tx.ListCanvases(ctx)
		if err != nil {
			return err
		}
		shown := make([]todo.CanvasID, len(canvases))
		for i, c := range canvases {
			shown[i] = c.ID
		}
		named := []todo.CanvasID{id}
		if before != 0 {
			named = append(named, before)
		}
		for _, n := range named {
			if !slices.Contains(shown, n) {
				return s.missing(ctx, tx, todo.InTrash(n), todo.NotFoundf("there is no canvas %d", n))
			}
		}
		all, err := tx.CanvasOrder(ctx)
		if err != nil {
			return err
		}
		if all, moved = reorder(all, shown, id, before); !moved {
			return nil
		}
		return tx.SetCanvasOrder(ctx, all)
	})
	if err != nil || !moved {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: id})
	return nil
}

// checkNode validates a layout tree: splits are well formed and
// checkView finds nothing wrong with any widget's view.
func checkNode(n todo.Node, checkView func(todo.ViewID) error) error {
	switch n := n.(type) {
	case todo.Split:
		if !n.Dir.Valid() {
			return todo.Invalidf("there is no split direction %q", n.Dir)
		}
		if !(n.Ratio > 0 && n.Ratio < 1) {
			return todo.Invalidf("split ratio %v is not between 0 and 1", n.Ratio)
		}
		if n.A == nil || n.B == nil {
			return todo.Invalidf("split is missing a child")
		}
		if err := checkNode(n.A, checkView); err != nil {
			return err
		}
		return checkNode(n.B, checkView)
	case todo.WidgetNode:
		if n.ViewID == 0 {
			return nil
		}
		return checkView(n.ViewID)
	}
	return todo.Invalidf("unknown layout node %T", n)
}

// DeleteCanvas implements [todo.Service].
func (s *Service) DeleteCanvas(ctx context.Context, id todo.CanvasID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.store.GetCanvas(ctx, id)
	if err != nil {
		return s.missing(ctx, s.store, todo.InTrash(id), err)
	}
	if c.Locked {
		return canvasLocked(c)
	}
	if err := s.store.Trash(ctx, todo.InTrash(id), s.now(), false); err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.CanvasDeleted, CanvasID: id})
	return nil
}

// LockCanvas implements [todo.Service].
func (s *Service) LockCanvas(ctx context.Context, id todo.CanvasID, locked bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, err := s.store.GetCanvas(ctx, id)
	if err != nil {
		return s.missing(ctx, s.store, todo.InTrash(id), err)
	}
	if c.Locked == locked {
		return nil
	}
	if err := s.store.LockCanvas(ctx, id, locked); err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.CanvasUpdated, CanvasID: id})
	return nil
}

// canvasLocked is the refusal to change c, which is locked.
func canvasLocked(c todo.Canvas) error {
	return todo.Lockedf("canvas %q is locked against changes", c.Name)
}

// GetCanvas implements [todo.Service].
func (s *Service) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	c, err := s.store.GetCanvas(ctx, id)
	if err != nil {
		return todo.Canvas{}, s.missing(ctx, s.store, todo.InTrash(id), err)
	}
	trashed, err := trashedIDs[todo.ViewID](ctx, s.store, todo.TrashView)
	if err != nil {
		return todo.Canvas{}, err
	}
	return hideViews(c, trashed), nil
}

// ListCanvases implements [todo.Service].
func (s *Service) ListCanvases(ctx context.Context) ([]todo.Canvas, error) {
	canvases, err := s.store.ListCanvases(ctx)
	if err != nil {
		return nil, err
	}
	trashed, err := trashedIDs[todo.ViewID](ctx, s.store, todo.TrashView)
	if err != nil {
		return nil, err
	}
	for i, c := range canvases {
		canvases[i] = hideViews(c, trashed)
	}
	return canvases, nil
}
