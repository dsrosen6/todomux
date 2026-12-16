package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
)

// mouse handles mouse input, when the mouse setting is on.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		return m.click(msg.Mouse())
	case tea.MouseMotionMsg:
		m.dragTo(msg.Mouse())
	case tea.MouseReleaseMsg:
		return m.release()
	case tea.MouseWheelMsg:
		return m.wheel(msg.Mouse())
	}
	return nil
}

// click handles a mouse click. A left click on a canvas tab in the footer
// opens that canvas. A left click on a divider starts dragging it. A left
// click on a widget focuses it; on the view type tag in its top border it
// also opens View settings, and a click inside its body goes to the
// widget with coordinates relative to the body. Clicks are ignored
// while a confirm or an overlay is open.
func (m *Model) click(ms tea.Mouse) tea.Cmd {
	if ms.Button != tea.MouseLeft || m.confirm != nil || m.overlay != nil {
		return nil
	}
	if ms.Y == m.height-1 {
		if i, ok := m.chrome.tabAt(m.statusLine(), ms.X); ok {
			return m.switchTo(m.canvases[i].id)
		}
		return nil
	}
	if !m.mouseOn() {
		return nil
	}
	t := m.tiling()
	if h, ok := m.chrome.dividerAt(t, ms.X, ms.Y); ok {
		m.drag = &h
		return nil
	}
	id, ok := t.LeafAt(ms.X, ms.Y)
	if !ok {
		return nil
	}
	m.status = ""
	m.canvas.focus = id
	r, w := t.Leaves[id], m.canvas.leaves[id].widget
	if m.chrome.typeTagAt(r, w.Title(), frame{focused: true, zoomed: m.canvas.zoomed}, ms.X, ms.Y) {
		return m.openViewSettings() // it opens on Show as
	}
	body := m.chrome.body(r)
	if !body.Contains(ms.X, ms.Y) {
		return nil
	}
	return m.toLeaf(id, m.canvas.leaves[id].widget.Click(ms.X-body.X, ms.Y-body.Y))
}

// mouseOn reports whether the canvas takes mouse input: it has widgets and
// no confirm, help or overlay is open.
func (m *Model) mouseOn() bool {
	return m.confirm == nil && m.help == nil && m.overlay == nil && m.canvas != nil && m.canvas.root != nil
}

// dragTo moves the divider being dragged to the mouse.
func (m *Model) dragTo(ms tea.Mouse) {
	if m.drag == nil || m.canvas == nil {
		return
	}
	if root, ok := layout.SetRatio(m.canvas.root, m.drag.Split, m.drag.ratioAt(ms.X, ms.Y)); ok {
		m.canvas.root = root
		m.canvas.edits++
	}
}

// release ends a divider drag, saving the canvas.
func (m *Model) release() tea.Cmd {
	if m.drag == nil {
		return nil
	}
	m.drag = nil
	if m.canvas == nil {
		return nil
	}
	return m.saveCanvas()
}

// wheel scrolls the widget under the mouse by moving its cursor, without
// focusing it.
func (m *Model) wheel(ms tea.Mouse) tea.Cmd {
	if !m.mouseOn() {
		return nil
	}
	var a keymap.Action
	switch ms.Button {
	case tea.MouseWheelUp:
		a = keymap.CursorUp
	case tea.MouseWheelDown:
		a = keymap.CursorDown
	default:
		return nil
	}
	id, ok := m.tiling().LeafAt(ms.X, ms.Y)
	if !ok {
		return nil
	}
	cmd, _ := m.canvas.leaves[id].widget.Action(a, 1)
	return m.toLeaf(id, cmd)
}
