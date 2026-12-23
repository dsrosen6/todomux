// Package picker is a list to choose one entry from, shown in place of a
// settings page while it is open: in View settings a new sort's column, a
// column's wrapping or the view's collection, and there and in Collection
// settings what marks tasks done (see [DoneWhen]). It is also the list of
// colors an option or status can have (see [Color]).
package picker

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Contexts is the keymap stack while a list of fixed choices is open. That of
// a [Picker], which may be searched, is [Picker.Contexts].
var Contexts = []keymap.Context{keymap.Choosing, keymap.List}

// The keymap stacks of a picker that is searched: choosing, and typing the
// search.
var (
	searchedContexts  = []keymap.Context{keymap.Choosing, keymap.Searchable, keymap.List}
	searchingContexts = append([]keymap.Context{keymap.Searching}, searchedContexts...)
)

// Picker is an open list.
type Picker struct {
	Title   string
	Choices []string
	// Looks are what each of Choices is drawn in, if they aren't plain.
	Looks []widget.Look
	// Searched is set for a list whose length follows the user's data, such
	// as one of columns, which can be searched. A list of fixed choices
	// can't.
	Searched bool
	// Things is what Choices are, such as "columns", for when a search leaves
	// none of them. A list that has Always needs none.
	Things string
	// Always is how many of the first choices aren't the user's data, such as
	// "None": every search leaves them.
	Always int
	// Keys tell the choices of a list that can be read again while it is open
	// apart (see [Picker.Relist]). Without them their places do.
	Keys []any
	// Cursor is the index of the entry under the cursor.
	Cursor int
	// Chosen is called with the index of the entry chosen, as the picker
	// closes. It can't open another.
	Chosen func(i int) tea.Cmd

	// viewport is the choices' scroll position.
	viewport widget.Viewport
	search   search.List
}

// Contexts is the keymap stack while the picker is open.
func (p *Picker) Contexts() []keymap.Context {
	switch {
	case !p.Searched:
		return Contexts
	case p.search.Typing():
		return searchingContexts
	}
	return searchedContexts
}

// rows are the choices as a search reads them.
func (p *Picker) rows() []search.Row {
	out := make([]search.Row, len(p.Choices))
	for i, c := range p.Choices {
		out[i].Key = i
		if p.Keys != nil {
			out[i].Key = p.Keys[i]
		}
		if i >= p.Always {
			out[i].Texts = []string{c}
		}
	}
	return out
}

// Relist gives the open list its choices again, as they are now, with their
// keys. The cursor stays on its choice, wherever that is, or goes to the next
// one if it has gone.
func (p *Picker) Relist(choices []string, keys []any) {
	was := p.Cursor
	if i := slices.Index(keys, p.Keys[was]); i >= 0 {
		p.Cursor = i
	}
	p.Choices, p.Keys = choices, keys
	p.Cursor = p.search.Settle(p.rows(), p.Cursor)
	if p.Cursor != was {
		p.viewport.Follow()
	}
}

// Action handles an action, with the count typed before it, reporting
// whether the picker is still open and whether it handled it.
func (p *Picker) Action(a keymap.Action, count int) (cmd tea.Cmd, open, ok bool) {
	rows := p.rows()
	if p.Searched && p.search.Action(a) {
		p.Cursor = p.search.Settle(rows, p.Cursor)
		p.viewport.Follow()
		return nil, true, true
	}
	switch a {
	case keymap.Select:
		if !p.search.Shows(rows, p.Cursor) {
			return nil, true, true // nothing matches
		}
		return p.Chosen(p.Cursor), false, true
	case keymap.Cancel:
		return nil, false, true
	default:
		i, ok := p.search.Move(a, count, rows, p.Cursor, p.viewport.RowsShown())
		if !ok {
			return nil, true, false
		}
		p.Cursor = i
	}
	p.viewport.Follow()
	return nil, true, true
}

// Text types a key into the search.
func (p *Picker) Text(msg tea.KeyPressMsg) {
	p.search.Key(msg)
	p.Cursor = p.search.Settle(p.rows(), p.Cursor)
	p.viewport.Follow()
}

// Paste types pasted text into the search.
func (p *Picker) Paste(text string) {
	p.search.Paste(text)
	p.Cursor = p.search.Settle(p.rows(), p.Cursor)
	p.viewport.Follow()
}

// Hints are what the keys do in the picker.
func (p *Picker) Hints() []keymap.Action {
	hints := []keymap.Action{keymap.Select, keymap.Cancel}
	if !p.Searched {
		return hints
	}
	return p.search.Hints(hints)
}

// HintLabel words the hints of its search, or returns "" for any other.
func (p *Picker) HintLabel(a keymap.Action) string { return p.search.HintLabel(a) }

// Click moves the cursor to the entry on line y of the list as last drawn, its
// title's being 0. It returns what to do then: see [widget.Viewport.Click].
func (p *Picker) Click(y int) keymap.Action {
	return p.search.Click(&p.viewport, y, p.rows(), &p.Cursor, keymap.Select)
}

// Scroll and ScrollTo are those of a [widget.Scroller].
func (p *Picker) Scroll() widget.Scroll { return p.viewport.Scroll() }

// ScrollTo scrolls the list so that entry first is the first shown.
func (p *Picker) ScrollTo(first int) { p.viewport.ScrollTo(first) }

// View renders the list, scrolled so that the cursor shows, under its title
// and, if it can be searched, the search line, which names env's key for that.
func (p *Picker) View(env widget.Env, width, maxHeight int) string {
	lines := []string{widget.Bold.Render(widget.Fit(p.Title, width))}
	if p.Searched {
		lines = append(lines, p.search.Line(env.KeyFor(keymap.FilterItems, searchedContexts), width))
	}
	shown := p.search.Shown(p.rows())
	first := p.viewport.Place(max(0, slices.Index(shown, p.Cursor)), len(shown), maxHeight-len(lines), len(lines))
	if len(shown) == 0 {
		lines = append(lines, "  "+widget.Faint.Render(search.NoneMatch(p.Things)))
	}
	for _, i := range shown[first : first+p.viewport.Scroll().Shown] {
		c := p.Choices[i]
		if p.Looks != nil {
			c = p.Looks[i].Render(c)
		}
		lines = append(lines, widget.ListRow(c, i == p.Cursor, width))
	}
	return widget.Block(lines, width, len(lines))
}
