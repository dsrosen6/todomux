package widget

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// lockMark follows the name of a locked canvas or view: Font Awesome's
// padlock, one cell wide, which every Nerd Font has.
const lockMark = "\uf023"

// LockName returns name cut short to width cells, followed by the mark of what
// is locked if it is. The mark stays when the name is cut.
func LockName(name string, locked bool, width int) string {
	if !locked {
		return ansi.Truncate(name, width, "…")
	}
	if width < 3 {
		return ansi.Truncate(lockMark, max(0, width), "")
	}
	return ansi.Truncate(name, width-2, "…") + " " + lockMark
}

// A LockedError is the app's own refusal to change something locked. It says
// how to unlock it, which an error of the service's doesn't.
type LockedError struct{ text string }

func (e *LockedError) Error() string { return e.text }

// Unwrap returns [todo.ErrLocked].
func (e *LockedError) Unwrap() error { return todo.ErrLocked }

// Locked is the refusal to change what, "canvas" or "view", called name, that
// is locked. first is what has to be done before the command palette can
// unlock it, such as "open it", or "".
func (e Env) Locked(what, name, first string) error {
	if first != "" {
		first += ", then "
	}
	return &LockedError{fmt.Sprintf("%s \"%s\" is locked: %s%s", what, ansi.Truncate(name, 24, "…"), first, e.HowToUnlock())}
}

// ViewLocked is [Env.Locked] for v, the view of the widget that the command
// palette unlocks.
func (e Env) ViewLocked(v todo.View) error { return e.Locked("View", v.Name, "") }

// WithUnlock is err's message, and how to unlock what it is about if it is the
// service's refusal to change something locked.
func (e Env) WithUnlock(err error) string {
	if _, ok := errors.AsType[*LockedError](err); ok || !errors.Is(err, todo.ErrLocked) {
		return err.Error()
	}
	return err.Error() + ": " + e.HowToUnlock()
}

// HowToUnlock says how to unlock something, as "unlock it …".
func (e Env) HowToUnlock() string {
	s := "unlock it in the command palette"
	if key := e.KeyFor(keymap.Palette, []keymap.Context{keymap.Canvas, keymap.Global}); key != "" {
		s += " (" + key + ")"
	}
	return s
}
