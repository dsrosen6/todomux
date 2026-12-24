package tui

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/emptywidget"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
)

// resizeStep is how far one resize key moves a divider, as a share of
// its split's area.
const resizeStep = 0.05

// closeWidgetMsg closes the widget at leaf: the answer to its confirm.
type closeWidgetMsg struct {
	leaf layout.LeafID
}

// canvasAction carries out an action on the open canvas's layout and
// focus. Actions it doesn't know do nothing.
func (m *Model) canvasAction(a keymap.Action, count int) tea.Cmd {
	if slices.Contains(layoutActions, a) && m.refuseLayout() {
		return nil
	}
	switch a {
	case keymap.SplitRight:
		return m.split(todo.LeftRight)
	case keymap.SplitBelow:
		return m.split(todo.TopBottom)
	case keymap.FocusNext:
		m.cycleFocus(1)
	case keymap.FocusPrev:
		m.cycleFocus(-1)
	case keymap.FocusLeft:
		m.focusSide(layout.Left)
	case keymap.FocusRight:
		m.focusSide(layout.Right)
	case keymap.FocusUp:
		m.focusSide(layout.Up)
	case keymap.FocusDown:
		m.focusSide(layout.Down)
	case keymap.ResizeLeft:
		return m.resize(layout.Left, count)
	case keymap.ResizeRight:
		return m.resize(layout.Right, count)
	case keymap.ResizeUp:
		return m.resize(layout.Up, count)
	case keymap.ResizeDown:
		return m.resize(layout.Down, count)
	case keymap.NarrowWidget:
		return m.grow(todo.LeftRight, -1, count)
	case keymap.WidenWidget:
		return m.grow(todo.LeftRight, 1, count)
	case keymap.ShortenWidget:
		return m.grow(todo.TopBottom, -1, count)
	case keymap.HeightenWidget:
		return m.grow(todo.TopBottom, 1, count)
	case keymap.EvenOut:
		return m.evenOut()
	case keymap.Zoom:
		if m.canvas.focus != 0 {
			m.canvas.zoomed = !m.canvas.zoomed
		}
	case keymap.CloseWidget:
		m.askClose()
	}
	return nil
}

// The least a widget is split into: its frame and a little inside it. A
// smaller one can't be drawn, and would be focused all the same.
const (
	minWidgetWidth  = 8
	minWidgetHeight = 3
)

// split splits the focused widget in dir, placing a new empty widget
// right of or below it and focusing that. On a canvas with no widgets it
// adds the first one. The canvas is saved. A widget too small for two is
// left as it is, with a message.
func (m *Model) split(dir todo.Dir) tea.Cmd {
	c := m.canvas
	if r, ok := layout.Tile(c.root, m.canvasArea(), m.chrome.gutter()).Leaves[c.focus]; ok && m.width > 0 {
		if dir == todo.LeftRight && r.W < 2*minWidgetWidth || dir == todo.TopBottom && r.H < 2*minWidgetHeight {
			m.status = "No room to split this widget: close one, or make it or the window larger"
			return nil
		}
	}
	m.lastLeaf++
	id := m.lastLeaf
	if c.root == nil {
		c.root = layout.Leaf{ID: id}
	} else {
		c.root, _ = layout.SplitLeaf(c.root, c.focus, dir, id)
	}
	l := &leaf{widget: emptywidget.New(m.env)}
	c.leaves[id] = l
	c.focus, c.zoomed = id, false
	return tea.Batch(m.toLeaf(id, l.widget.Init()), m.saveCanvas())
}

// askClose asks before closing the focused widget. Pressing its keys again
// is a yes.
func (m *Model) askClose() {
	id, w := m.focused()
	if w == nil {
		return
	}
	prompt := "Close the empty widget?"
	if l := m.canvas.leaves[id]; l.node.ViewID != 0 {
		prompt = fmt.Sprintf("Close widget %q (the view is kept)?", l.title().Name)
	}
	m.ask(prompt, func() tea.Msg { return closeWidgetMsg{leaf: id} })
	if m.confirm != nil {
		m.confirm.again = keymap.CloseWidget
	}
}

// closeOrQuit closes the focused widget, asking first unless force is set,
// or quits if the canvas has no other, as Vim does with its windows.
func (m *Model) closeOrQuit(force bool) tea.Cmd {
	id, w := m.focused()
	switch {
	case w == nil || len(m.canvas.leaves) == 1:
		return tea.Quit
	case m.refuseLayout():
	case !force:
		m.askClose()
	case !m.refuse(cantChange):
		return m.closeWidget(id)
	}
	return nil
}

// closeWidget removes the widget at id from the canvas, keeping its view,
// and saves the canvas. Focus goes to the widget that takes its place.
func (m *Model) closeWidget(id layout.LeafID) tea.Cmd {
	c := m.canvas
	if c == nil {
		return nil
	}
	if _, ok := c.leaves[id]; !ok || m.refuseLayout() {
		return nil
	}
	was := m.tiling().Leaves[id]
	root, ok := layout.Remove(c.root, id)
	if !ok {
		return nil
	}
	c.root, c.zoomed = root, false
	delete(c.leaves, id)
	if c.focus == id {
		c.focus = 0
		if root != nil {
			c.focus = layout.Leaves(root)[0]
			if at, ok := m.tiling().LeafAt(was.X, was.Y); ok {
				c.focus = at
			}
		}
	}
	return m.saveCanvas()
}

// cycleFocus moves focus by step through the widgets in tab order,
// wrapping around. It ends a zoom.
func (m *Model) cycleFocus(step int) {
	c := m.canvas
	ids := layout.Leaves(c.root)
	if len(ids) == 0 {
		return
	}
	i := 0
	for j, id := range ids {
		if id == c.focus {
			i = j
		}
	}
	c.focus, c.zoomed = ids[(i+step+len(ids))%len(ids)], false
}

// focusSide moves focus to the nearest widget on side of the focused one.
// It ends a zoom.
func (m *Model) focusSide(side layout.Side) {
	c := m.canvas
	if c.focus == 0 {
		return
	}
	c.zoomed = false
	if id, ok := m.tiling().Neighbor(c.focus, side); ok {
		c.focus = id
	}
}

// resize moves the divider of the nearest split around the focused widget
// that divides along side, by count steps.
func (m *Model) resize(side layout.Side, count int) tea.Cmd {
	c := m.canvas
	return m.resized(layout.Resize(c.root, c.focus, side, resizeStep*float64(max(1, count))))
}

// grow makes the focused widget count steps larger along dir (by 1), or
// smaller (by -1).
func (m *Model) grow(dir todo.Dir, by, count int) tea.Cmd {
	c := m.canvas
	return m.resized(layout.Grow(c.root, c.focus, dir, resizeStep*float64(by*max(1, count))))
}

// evenOut divides every split of the canvas evenly and saves it. A zoomed
// widget stays zoomed, with the sizes underneath evened.
func (m *Model) evenOut() tea.Cmd {
	c := m.canvas
	root, ok := layout.EvenOut(c.root)
	if !ok {
		return nil
	}
	c.root = root
	return m.saveCanvas()
}

// resized takes root as the layout, if ok, and saves the canvas. It does
// nothing while zoomed, where no divider shows.
func (m *Model) resized(root layout.Node, ok bool) tea.Cmd {
	c := m.canvas
	if !ok || c.zoomed {
		return nil
	}
	c.root = root
	return m.saveCanvas()
}
