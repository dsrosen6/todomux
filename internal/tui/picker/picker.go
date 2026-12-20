// Package picker is a list to choose one entry from, shown in place of a
// settings page while it is open: in View settings a new sort's column, a
// column's wrapping or the view's collection, and there and in Collection
// settings what marks tasks done (see [DoneWhen]). It is also the list of
// colors an option or status can have (see [Color]).
package picker

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Contexts is the keymap stack while a picker is open.
var Contexts = []keymap.Context{keymap.Picker, keymap.List}

// Picker is an open list.
type Picker struct {
	Title   string
	Choices []string
	// Looks are what each of Choices is drawn in, if they aren't plain.
	Looks []widget.Look
	// Cursor is the index of the entry under the cursor.
	Cursor int
	// Chosen is called with the index of the entry chosen, as the picker
	// closes. It can't open another.
	Chosen func(i int) tea.Cmd

	// viewport is the choices' scroll position.
	viewport widget.Viewport
}

// Action handles an action, with the count typed before it, reporting
// whether the picker is still open and whether it handled it.
func (p *Picker) Action(a keymap.Action, count int) (cmd tea.Cmd, open, ok bool) {
	switch a {
	case keymap.CursorUp:
		p.Cursor = max(0, p.Cursor-1)
	case keymap.CursorDown:
		p.Cursor = min(len(p.Choices)-1, p.Cursor+1)
	case keymap.CursorTop, keymap.CursorPageUp:
		p.Cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		p.Cursor = len(p.Choices) - 1
	case keymap.Select, keymap.ToggleItem:
		return p.Chosen(p.Cursor), false, true
	case keymap.Cancel:
		return nil, false, true
	default:
		i, ok := widget.Jump(a, count, p.Cursor, len(p.Choices), p.viewport.Scroll().Shown)
		if !ok {
			return nil, true, false
		}
		p.Cursor = i
	}
	p.viewport.Follow()
	return nil, true, true
}

// Scroll and ScrollTo are those of a [widget.Scroller].
func (p *Picker) Scroll() widget.Scroll { return p.viewport.Scroll() }

// ScrollTo scrolls the list so that entry first is the first shown.
func (p *Picker) ScrollTo(first int) { p.viewport.ScrollTo(first) }

// View renders the list, scrolled so that the cursor shows.
func (p *Picker) View(width, maxHeight int) string {
	lines := []string{widget.Bold.Render(widget.Fit(p.Title, width))}
	first := p.viewport.Place(p.Cursor, len(p.Choices), maxHeight-1, len(lines))
	for i, c := range p.Choices[first : first+p.viewport.Scroll().Shown] {
		if p.Looks != nil {
			c = p.Looks[first+i].Render(c)
		}
		s := "  " + c
		if first+i == p.Cursor {
			s = widget.Highlight(widget.Accent.Render("›")+" "+c, width)
		}
		lines = append(lines, s)
	}
	return widget.Block(lines, width, len(lines))
}
