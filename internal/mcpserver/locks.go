package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addLockTools() {
	addTool(s, tool{
		name: "set_locks", title: "Lock or unlock", effect: replaces,
		description: `Locks canvases and views, so that they can't be changed by accident, or unlocks them. It changes nothing else, and no other tool locks or unlocks. ` +
			`Example: {"canvases":["Home"],"views":["Today"],"locked":true}. ` +
			`While a canvas is locked, its widgets, layout and name can't be changed, nor can it be deleted, but it can be moved among the tabs. While a view is locked, its settings and name can't be changed, nor can it be deleted, but it can be duplicated and shown in widgets. ` +
			`Neither holds tasks back, and a canvas's lock doesn't lock the views on it. Unlock something only if the user wants it changed, and lock it again when that is done.`,
		refine: func(sc *jsonschema.Schema) {
			several(sc.Properties["canvases"])
			several(sc.Properties["views"])
		},
	}, s.setLocks)
}

type setLocksArgs struct {
	Canvases []string `json:"canvases,omitzero" jsonschema:"the canvases' names, as list_canvases gives them"`
	Views    []string `json:"views,omitzero" jsonschema:"the views' names, as list_views gives them"`
	Locked   bool     `json:"locked" jsonschema:"true locks them, false unlocks them"`
}

// A lockable names a canvas or a view.
type lockable struct {
	Canvas string `json:"canvas,omitzero"`
	View   string `json:"view,omitzero"`
}

func (s *server) setLocks(ctx context.Context, in setLocksArgs) (any, error) {
	var all []lockable
	for _, name := range in.Canvases {
		all = append(all, lockable{Canvas: name})
	}
	for _, name := range in.Views {
		all = append(all, lockable{View: name})
	}
	if len(all) == 0 {
		return nil, errors.New("nothing to lock or unlock was given: name canvases, views or both")
	}
	verb := "unlocked"
	if in.Locked {
		verb = "locked"
	}
	return each(ctx, verb, all, func(l lockable) any { return l }, func(l lockable) (any, error) {
		if l.View != "" {
			v, err := s.view(ctx, l.View)
			if err != nil {
				return nil, err
			}
			return lockable{View: v.Name}, s.svc.LockView(ctx, v.ID, in.Locked)
		}
		c, _, err := s.canvas(ctx, l.Canvas)
		if err != nil {
			return nil, err
		}
		return lockable{Canvas: c.Name}, s.svc.LockCanvas(ctx, c.ID, in.Locked)
	})
}

// advised returns err with how an assistant gets past it, if a lock is why
// something wasn't changed.
func advised(err error) error {
	if !errors.Is(err, todo.ErrLocked) {
		return err
	}
	return fmt.Errorf("%w, so nothing was changed. If the user wants it changed, unlock it first with set_locks, in a call of its own, and lock it again afterwards", err)
}

// sameLock returns an error if given, what an edit says of whether something
// is locked, isn't so. It is taken because lists give it.
func sameLock(given *bool, locked bool) error {
	if given == nil || *given == locked {
		return nil
	}
	return errors.New("only set_locks changes locked, in a call of its own. Nothing was changed")
}
