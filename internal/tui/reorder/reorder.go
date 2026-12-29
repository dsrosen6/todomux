// Package reorder moves things up and down in an overlay's list whose order is
// the user's own, as the manager's collections and Collection settings' views.
package reorder

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Moves saves the moves made in a list of things. Key repeat makes them faster
// than they are saved, and commands run side by side, so a move shows at once
// and is saved after the one before it: of several in a row of one thing only
// the last.
type Moves[T any] struct {
	id func(T) int64

	// count counts the moves made, saving is set while one is being saved,
	// and queued are those to save after it. unmoved is the order the service
	// has meanwhile, to go back to if one can't be saved.
	count   int
	saving  bool
	queued  []move
	unmoved []T
}

// New returns the moves of a list of things with the IDs id gives.
func New[T any](id func(T) int64) Moves[T] { return Moves[T]{id: id} }

// Save saves the move of a thing to just before another, or to the end when
// before is 0. It runs in a command.
type Save func(id, before int64) error

// A move puts the thing id before the first of after that is still in the list:
// the things that came after it when it was moved, one of which may be deleted
// before the move is saved. With none left it goes to the end.
type move struct {
	id    int64
	after []int64
}

// before is the thing that mv goes before in list, or 0 for the end.
func (m *Moves[T]) before(mv move, list []T) int64 {
	for _, id := range mv.after {
		if m.index(list, id) >= 0 {
			return id
		}
	}
	return 0
}

func (m *Moves[T]) index(list []T, id int64) int {
	return slices.IndexFunc(list, func(t T) bool { return m.id(t) == id })
}

// SavedMsg reports the end of saving a move. The root gives it to the overlay
// even once that is covered or closed, as more moves may wait for it, and
// reports Err itself.
type SavedMsg struct {
	move move
	Err  error
}

// Move moves the thing at index from past the one at index to, and returns the
// list as it then is, with what saves it, for [widget.Env.Saving]. With either
// index outside the list, as at its ends, it does nothing.
func (m *Moves[T]) Move(list []T, from, to int, save Save) ([]T, widget.Save) {
	if from == to || min(from, to) < 0 || max(from, to) >= len(list) {
		return list, nil
	}
	mv := move{id: m.id(list[from])}
	if to > from {
		to++ // past that one
	}
	for _, t := range list[to:] {
		if id := m.id(t); id != mv.id {
			mv.after = append(mv.after, id)
		}
	}
	if !m.saving {
		m.unmoved = list
	}
	m.count++
	if n := len(m.queued); n > 0 && m.queued[n-1].id == mv.id {
		m.queued[n-1] = mv
	} else {
		m.queued = append(m.queued, mv)
	}
	list = m.apply(mv, list)
	if m.saving {
		return list, nil
	}
	return list, m.next(list, save)
}

// Saved handles the end of saving a move of list. It returns the list as it is
// now and what saves the next move, or nil after the last, when the
// list is to be read again. A move of what has left the list since, as it was
// deleted, isn't saved. When one fails, those after it, which were made
// from the order it left, are dropped, and the list goes back to the order last
// saved.
func (m *Moves[T]) Saved(msg SavedMsg, list []T, save Save) ([]T, widget.Save) {
	m.saving = false
	if msg.Err != nil {
		list, m.queued = m.unmoved, nil
	}
	m.queued = slices.DeleteFunc(m.queued, func(mv move) bool { return m.index(list, mv.id) < 0 })
	if len(m.queued) > 0 {
		m.unmoved = m.apply(msg.move, m.unmoved)
		return list, m.next(list, save)
	}
	m.unmoved = nil
	return list, nil
}

// Count is how many moves were made. Whoever reads the list notes it first, for
// [Moves.Outdated].
func (m *Moves[T]) Count() int { return m.count }

// Outdated reports whether a list read when count moves had been made may lack
// one: it isn't to be shown, and is read again after the last move.
func (m *Moves[T]) Outdated(count int) bool { return m.saving || count != m.count }

// next saves the first move waiting, to its place in list as that is now.
func (m *Moves[T]) next(list []T, save Save) widget.Save {
	mv := m.queued[0]
	m.queued, m.saving = m.queued[1:], true
	before := m.before(mv, list)
	return func() (tea.Msg, error) {
		err := save(mv.id, before)
		return SavedMsg{move: mv, Err: err}, err
	}
}

// apply returns list with the move made.
func (m *Moves[T]) apply(mv move, list []T) []T {
	list = slices.Clone(list)
	from := m.index(list, mv.id)
	if from < 0 {
		return list
	}
	t := list[from]
	list = slices.Delete(list, from, from+1)
	to := m.index(list, m.before(mv, list))
	if to < 0 {
		to = len(list)
	}
	return slices.Insert(list, to, t)
}
