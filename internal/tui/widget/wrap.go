package widget

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Choosing how a column wraps, the same way from a Table's column menu and
// View settings: a list of Off, Full and "Up to N lines…", the last asking
// for N.

// WrapChoices lists the ways to wrap for a picker, given the current wrap
// w, and the entry the cursor starts on: w's own, or Full when w is off,
// since turning wrapping on picks Full.
func WrapChoices(w todo.Wrap) (choices []string, cursor int) {
	lines := "Up to N lines…"
	if w.Lines() > 1 {
		lines = w.String() + "…"
	}
	cursor = 1
	if w.Lines() > 1 {
		cursor = 2
	}
	return []string{todo.WrapOff.String(), todo.WrapFull.String(), lines}, cursor
}

// WrapChosen returns the wrap entry i of [WrapChoices] picks, or false for
// "Up to N lines…", which asks for N: see [ParseWrapLines].
func WrapChosen(i int) (todo.Wrap, bool) {
	switch i {
	case 0:
		return todo.WrapOff, true
	case 1:
		return todo.WrapFull, true
	}
	return 0, false
}

// WrapLinesText is the text "Up to N lines…" starts its field with: w's
// number of lines, if it has one.
func WrapLinesText(w todo.Wrap) string {
	if w.Lines() > 1 {
		return strconv.Itoa(w.Lines())
	}
	return ""
}

// ParseWrapLines reads a typed number of lines to wrap onto, from
// [todo.MinWrapLines] to [todo.MaxWrapLines].
func ParseWrapLines(s string) (todo.Wrap, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if w := todo.Wrap(n); err == nil && w.Valid() && w.Lines() > 1 {
		return w, nil
	}
	return 0, fmt.Errorf("type a number of lines from %d to %d", todo.MinWrapLines, todo.MaxWrapLines)
}
