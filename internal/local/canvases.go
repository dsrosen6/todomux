package local

import (
	"context"
	"fmt"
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
	if c.Root != nil {
		if err := checkNode(c.Root, exists); err != nil {
			return todo.Canvas{}, fmt.Errorf("canvas %q: %w", c.Name, err)
		}
	}

	canvases, err := s.store.ListCanvases(ctx)
	if err != nil {
		return todo.Canvas{}, err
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
	return c, nil
}

// checkNode validates a layout tree: splits are well formed and every
// widget's view exists.
func checkNode(n todo.Node, views map[todo.ViewID]bool) error {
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
		if err := checkNode(n.A, views); err != nil {
			return err
		}
		return checkNode(n.B, views)
	case todo.WidgetNode:
		if n.ViewID != 0 && !views[n.ViewID] {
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
	if err := s.store.DeleteCanvas(ctx, id); err != nil {
		return err
	}
	s.events.publish(todo.Event{Kind: todo.CanvasDeleted, CanvasID: id})
	return nil
}

// GetCanvas implements [todo.Service].
func (s *Service) GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error) {
	return s.store.GetCanvas(ctx, id)
}

// ListCanvases implements [todo.Service].
func (s *Service) ListCanvases(ctx context.Context) ([]todo.Canvas, error) {
	return s.store.ListCanvases(ctx)
}
