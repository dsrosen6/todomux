package local

import (
	"context"
	"slices"

	"github.com/dsrosen6/todomux/internal/todo"
)

// An order is the user's own order of the things of one kind, in the store.
type order[ID todo.CollectionID | todo.ViewID | todo.CanvasID] struct {
	// thing is what one is called, for errors.
	thing string
	// shown reads those the thing moves among, none of them in the Trash, and
	// all every one there is, both in their order. set changes that of all.
	shown, all func(Store) ([]ID, error)
	set        func(Store, []ID) error
}

// move moves the thing with the given ID to just before another, or to the end
// if before is 0, and reports whether that changed the order of those shown.
// The caller holds s.mu and publishes the event.
func (s *Service) move[ID todo.CollectionID | todo.ViewID | todo.CanvasID](ctx context.Context, id, before ID, o order[ID]) (moved bool, err error) {
	err = s.store.InTx(ctx, func(tx Store) error {
		shown, err := o.shown(tx)
		if err != nil {
			return err
		}
		named := []ID{id}
		if before != 0 {
			named = append(named, before)
		}
		for _, n := range named {
			if !slices.Contains(shown, n) {
				return s.missing(ctx, tx, todo.InTrash(n), todo.NotFoundf("there is no %s %d", o.thing, n))
			}
		}
		all, err := o.all(tx)
		if err != nil {
			return err
		}
		if all, moved = reorder(all, shown, id, before); !moved {
			return nil
		}
		return o.set(tx, all)
	})
	return moved, err
}

// reorder returns all, the order of things of one kind, with id moved to just
// before the one called before, or to the end if that is 0, and whether that
// changes the order of those shown.
//
// all has those in the Trash too, whose places matter once they are restored,
// and for views those of other collections; shown is all without them. The
// thing moved passes no more of these than it must to change places with what
// is shown.
func reorder[ID ~int64](all, shown []ID, id, before ID) ([]ID, bool) {
	if id == before {
		return all, false
	}
	isID := func(other ID) bool { return other == id }
	from := slices.Index(shown, id)
	others := slices.DeleteFunc(slices.Clone(shown), isID)
	to := len(others)
	if before != 0 {
		to = slices.Index(others, before)
	}
	if to == from {
		return all, false
	}
	all = slices.DeleteFunc(slices.Clone(all), isID)
	if to > from {
		return slices.Insert(all, slices.Index(all, others[to-1])+1, id), true
	}
	return slices.Insert(all, slices.Index(all, others[to]), id), true
}
