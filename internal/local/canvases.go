package local

import (
	"context"
	"fmt"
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
			return todo.Canvas{}, fmt.Errorf("canvas %d: %w", c.ID, todo.ErrNotFound)
		}
		old = canvases[i]
	}
	if c.Root != nil {
		// A client that hasn't heard yet that a view on the canvas was
		// deleted still shows it there.
		err := checkNode(c.Root, func(id todo.ViewID) bool {
			n, _ := todo.Usage([]todo.Canvas{old}, id)
			return exists[id] || trashed[id] && n > 0
		})
		if err != nil {
			return todo.Canvas{}, fmt.Errorf("canvas %q: %w", c.Name, err)
		}
		c.Root, _ = todo.MapWidgets(c.Root, func(w todo.WidgetNode) todo.WidgetNode {
			return linked(w, func(id todo.ViewID) bool { return exists[id] || trashed[id] })
		})
	}

	for _, other := range canvases {
		if other.ID != c.ID && strings.EqualFold(other.Name, c.Name) {
			return todo.Canvas{}, fmt.Errorf("canvas %q already exists: %w", other.Name, todo.ErrConflict)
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

// checkNode validates a layout tree: splits are well formed and every
// widget's view exists.
func checkNode(n todo.Node, exists func(todo.ViewID) bool) error {
	switch n := n.(type) {
	case todo.Split:
		if !n.Dir.Valid() {
			return fmt.Errorf("split direction %q: %w", n.Dir, todo.ErrInvalid)
		}
		if !(n.Ratio > 0 && n.Ratio < 1) {
			return fmt.Errorf("split ratio %v is not between 0 and 1: %w", n.Ratio, todo.ErrInvalid)
		}
		if n.A == nil || n.B == nil {
			return fmt.Errorf("split is missing a child: %w", todo.ErrInvalid)
		}
		if err := checkNode(n.A, exists); err != nil {
			return err
		}
		return checkNode(n.B, exists)
	case todo.WidgetNode:
		if n.ViewID != 0 && !exists(n.ViewID) {
			return fmt.Errorf("widget view %d: %w", n.ViewID, todo.ErrNotFound)
		}
		return nil
	}
	return fmt.Errorf("unknown layout node %T: %w", n, todo.ErrInvalid)
}

// DeleteCanvas implements [todo.Service].
func (s *Service) DeleteCanvas(ctx context.Context, id todo.CanvasID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.store.Trash(ctx, todo.InTrash(id), s.now(), false); err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.CanvasDeleted, CanvasID: id})
	return nil
}

// GetCanvas implements [todo.Service].
func (s *Service) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	c, err := s.store.GetCanvas(ctx, id)
	if err != nil {
		return todo.Canvas{}, err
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
