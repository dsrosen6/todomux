package tui

import (
	tea "charm.land/bubbletea/v2"
)

// click handles a mouse click. A left click on a widget focuses it, and a
// click inside its body goes to the widget with coordinates relative to
// the body. Clicks are ignored while a confirm is open.
func (m *Model) click(ms tea.Mouse) tea.Cmd {
	if ms.Button != tea.MouseLeft || m.confirm != nil || m.canvas == nil || m.canvas.root == nil {
		return nil
	}
	t := m.tiling()
	id, ok := t.LeafAt(ms.X, ms.Y)
	if !ok {
		return nil
	}
	m.status = ""
	m.canvas.focus = id
	body := m.chrome.body(t.Leaves[id])
	if !body.Contains(ms.X, ms.Y) {
		return nil
	}
	return m.toLeaf(id, m.canvas.leaves[id].widget.Click(ms.X-body.X, ms.Y-body.Y))
}
