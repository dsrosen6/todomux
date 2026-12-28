package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/table"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// browser is the collection browser: every task of a collection in a
// Table with a fixed layout (see [table.NewCollection]), so that no task is
// lost behind views' filters. It is a large overlay, framed like a widget,
// opened from Collection settings' "Browse tasks" row; the task page opens
// over it.
type browser struct {
	table *table.Model
	// back is set when it was opened over another overlay (Collection
	// settings), which esc goes back to; otherwise esc closes it.
	back bool
}

var (
	_ largeOverlay         = (*browser)(nil)
	_ widget.HintLabeler   = (*browser)(nil)
	_ widget.SideScroller  = (*browser)(nil)
	_ widget.PopupScroller = (*browser)(nil)
	_ widget.Reconfigurer  = (*browser)(nil)
	_ widget.Selecter      = (*browser)(nil)
	_ widget.Dragger       = (*browser)(nil)
)

// newBrowser returns the browser of the collection with the given ID.
// back says whether it opens over another overlay.
func newBrowser(env widget.Env, id todo.CollectionID, back bool) *browser {
	return &browser{table: table.NewCollection(env, id), back: back}
}

// Reconfigure implements [widget.Reconfigurer].
func (b *browser) Reconfigure(env widget.Env) { b.table.Reconfigure(env) }

func (b *browser) Init() tea.Cmd                    { return b.table.Init() }
func (b *browser) Text(msg tea.KeyPressMsg) tea.Cmd { return b.table.Text(msg) }
func (b *browser) Update(msg tea.Msg) tea.Cmd       { return b.table.Update(msg) }

// Click implements [clicker].
func (b *browser) Click(x, y int) (tea.Cmd, keymap.Action) { return b.table.Click(x, y) }

// Drag and Release implement [widget.Dragger].
func (b *browser) Drag(x, y int) tea.Cmd { return b.table.Drag(x, y) }
func (b *browser) Release() tea.Cmd      { return b.table.Release() }

// Contexts are the table's, with Browser in front while nothing is open
// in it, for the browser's size.
func (b *browser) Contexts() []keymap.Context {
	c := b.table.Contexts()
	if c[0] == keymap.Table || c[0] == keymap.Selecting {
		return append([]keymap.Context{keymap.Browser}, c...)
	}
	return c
}

// Action passes a to the table. View settings says the layout is fixed;
// Collection settings goes back to the page under the browser, or opens
// over it when there is none.
func (b *browser) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	if cmd, ok := b.table.Action(a, count); ok {
		return cmd, true
	}
	switch a {
	case keymap.ViewSettings:
		return widget.ErrorCmd(table.ErrFixed), true
	case keymap.CollectionSettings:
		if b.back {
			return widget.Close, true
		}
		if id := b.table.Collection(); id != 0 {
			return func() tea.Msg { return widget.CollectionSettingsMsg{Collection: id} }, true
		}
	}
	return nil, false
}

// Selected implements [widget.Selecter].
func (b *browser) Selected() int { return b.table.Selected() }

// EndSelection implements [widget.Selecter].
func (b *browser) EndSelection() { b.table.EndSelection() }

// OpenField implements [textfield.Owner].
func (b *browser) OpenField() textfield.Editor {
	return b.table.OpenField()
}

// Title is the box's title for help and tests; the frame shows [Frame].
func (b *browser) Title() string { return b.Frame().Name }

// Frame implements [largeOverlay]: "<collection> · all tasks", with the
// task count at the right.
func (b *browser) Frame() widget.Title {
	t := b.table.Title()
	t.Name += separator + "all tasks"
	return t
}

// View draws the table, as a focused widget's.
func (b *browser) View(width, maxHeight int) string { return b.table.View(width, maxHeight, true) }

// Hints lists the table's, with esc early while nothing is open in it
// (the footer drops hints from the end) and the size last. While there is
// a search, the table's own esc clears it first.
func (b *browser) Hints() []keymap.Action {
	hints := b.table.Hints()
	if b.table.Contexts()[0] != keymap.Table {
		return hints
	}
	if !slices.Contains(hints, keymap.Cancel) {
		hints = slices.Insert(hints, min(3, len(hints)), keymap.Cancel)
	}
	return append(hints, keymap.CycleSize)
}

// HintLabel words esc by where it goes, and otherwise as the table does.
func (b *browser) HintLabel(a keymap.Action) string {
	if l := b.table.HintLabel(a); l != "" {
		return l
	}
	if a == keymap.Cancel && b.table.Contexts()[0] == keymap.Table {
		if b.back {
			return "back"
		}
		return "close"
	}
	return ""
}

// Scroll, ScrollTo, PopupScroll, SideScroll, ScrollSideTo and ScrollSide
// pass the table's scrolling to the frame and the mouse.
func (b *browser) Scroll() widget.Scroll { return b.table.Scroll() }
func (b *browser) ScrollTo(first int)    { b.table.ScrollTo(first) }
func (b *browser) PopupScroll() (widget.Scroller, widget.Box, bool) {
	return b.table.PopupScroll()
}
func (b *browser) SideScroll() widget.Scroll { return b.table.SideScroll() }
func (b *browser) ScrollSideTo(first int)    { b.table.ScrollSideTo(first) }
func (b *browser) ScrollSide(n int)          { b.table.ScrollSide(n) }
