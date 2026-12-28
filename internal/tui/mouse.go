package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// mouse handles mouse input, when the mouse setting is on.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		return m.click(msg.Mouse())
	case tea.MouseMotionMsg:
		return m.dragTo(msg.Mouse())
	case tea.MouseReleaseMsg:
		return m.release()
	case tea.MouseWheelMsg:
		return m.wheel(msg.Mouse())
	}
	return nil
}

// click handles a mouse click. A left click on a scrollbar grabs its
// thumb, or scrolls there and grabs it, without focusing anything. A left
// click on a canvas tab in the footer opens that canvas. A left click on
// a divider starts dragging it. A left click on a widget focuses it, and
// a click inside its body goes to the widget with coordinates relative to
// the body (and, for a [widget.Dragger], so do the mouse's moves until
// the button is released: see [held]). While a confirm is open clicks are
// ignored, while help is open only its scrollbar takes them, and while an overlay is
// open only its scrollbars and, for a [clicker], its body. In every list, a
// widget's or an overlay's, a click on a row moves the cursor there and a
// double click does what enter does on it.
func (m *Model) click(ms tea.Mouse) tea.Cmd {
	if ms.Button != tea.MouseLeft || m.confirm != nil {
		return nil
	}
	if m.help != nil || m.overlay != nil {
		if m.grabThumb(0, ms.X, ms.Y) || m.help != nil {
			return nil
		}
		if c, ok := m.overlay.overlay.(clicker); ok {
			if body := m.chrome.body(m.overlay.box); body.Contains(ms.X, ms.Y) {
				m.status = ""
				if d, ok := c.(widget.Dragger); ok {
					m.held = &held{Dragger: d, overlay: m.overlay}
				}
				cmd, act := c.Click(ms.X-body.X, ms.Y-body.Y)
				return m.clicked(m.toOverlay(cmd), act)
			}
		}
		return nil
	}
	if ms.Y == m.height-1 {
		if i, ok := m.chrome.tabAt(m.width, m.statusLine(), ms.X); ok {
			return m.switchTo(m.canvases[i].id)
		}
		return nil
	}
	if !m.mouseOn() {
		return nil
	}
	t := m.tiling()
	// A scrollbar on a border shared with a neighbour wins over the
	// divider there; the neighbour's side of the border still grabs it.
	if id, ok := t.LeafAt(ms.X, ms.Y); ok && m.grabThumb(id, ms.X, ms.Y) {
		return nil
	}
	if h, ok := m.chrome.dividerAt(t, ms.X, ms.Y); ok {
		if m.refuse(cantChange) || m.refuseLayout() {
			return nil
		}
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
	body := m.chrome.body(r)
	if !body.Contains(ms.X, ms.Y) {
		return nil
	}
	if d, ok := w.(widget.Dragger); ok {
		m.held = &held{Dragger: d, leaf: id}
	}
	cmd, act := w.Click(ms.X-body.X, ms.Y-body.Y)
	return m.clicked(m.toLeaf(id, cmd), act)
}

// clicked is cmd and, unless it is "", what act does: it goes the way a key's
// action does, so that it is refused when that would be.
func (m *Model) clicked(cmd tea.Cmd, act keymap.Action) tea.Cmd {
	if act == "" {
		return cmd
	}
	return tea.Batch(cmd, m.action(act, 0))
}

// mouseOn reports whether the canvas takes mouse input: it has widgets and
// no confirm, help or overlay is open.
func (m *Model) mouseOn() bool {
	return m.confirm == nil && m.help == nil && m.overlay == nil && m.canvas != nil && m.canvas.root != nil
}

// held is a widget or overlay with the mouse button held in it.
type held struct {
	widget.Dragger
	// leaf is the widget's, or 0 for an overlay, which overlay then is.
	leaf    layout.LeafID
	overlay *openOverlay
}

// dragTo moves the divider being dragged to the mouse, or tells the
// widget or overlay held that the mouse moved. A move with no button held is a
// hover (see [Model.hover]), or nothing while something is held, as when the
// terminal hasn't reported the release.
func (m *Model) dragTo(ms tea.Mouse) tea.Cmd {
	if ms.Button == tea.MouseNone && m.thumb == nil && m.drag == nil {
		if m.held == nil {
			m.hover(ms)
		}
		return nil
	}
	if m.thumb != nil {
		m.dragThumb(ms.X, ms.Y)
		return nil
	}
	if r, ok := m.heldBox(); ok {
		body := m.chrome.body(r)
		return m.toHeld(m.held, m.held.Drag(ms.X-body.X, ms.Y-body.Y))
	}
	if m.canvas == nil || m.drag == nil {
		return nil
	}
	if root, ok := layout.SetRatio(m.canvas.root, m.drag.Split, m.drag.ratioAt(ms.X, ms.Y)); ok {
		m.canvas.root = root
		m.canvas.edits++
	}
	return nil
}

// hover tells every [widget.Hoverer] on the open canvas where the mouse
// is, relative to its body; while a modal is open, the mouse is on none
// of them.
func (m *Model) hover(ms tea.Mouse) {
	if m.canvas == nil || m.canvas.root == nil {
		return
	}
	on := m.mouseOn()
	for id, r := range m.tiling().Leaves {
		l, ok := m.canvas.leaves[id]
		if !ok {
			continue
		}
		h, ok := l.widget.(widget.Hoverer)
		if !ok {
			continue
		}
		body := m.chrome.body(r)
		if on {
			h.Hover(ms.X-body.X, ms.Y-body.Y)
		} else {
			h.Hover(-1, -1)
		}
	}
}

// heldBox returns the frame that what is held is drawn in, if it is still on
// screen.
func (m *Model) heldBox() (layout.Rect, bool) {
	switch {
	case m.held == nil:
		return layout.Rect{}, false
	case m.held.overlay != nil:
		return m.held.overlay.box, true
	case m.canvas == nil:
		return layout.Rect{}, false
	}
	l, ok := m.canvas.leaves[m.held.leaf]
	if !ok {
		return layout.Rect{}, false
	}
	if d, ok := l.widget.(widget.Dragger); !ok || d != m.held.Dragger {
		return layout.Rect{}, false // another shows there now
	}
	r, ok := m.tiling().Leaves[m.held.leaf]
	return r, ok
}

// toHeld tags the results of h's command as those of any other of its commands.
func (m *Model) toHeld(h *held, cmd tea.Cmd) tea.Cmd {
	if h.overlay != nil {
		return m.toOverlay(cmd)
	}
	return m.toLeaf(h.leaf, cmd)
}

// dropCovered ends the drag in a widget or overlay that something has opened
// over, or that has closed, as if the button had been released.
func (m *Model) dropCovered() tea.Cmd {
	if m.held == nil || m.confirm == nil && m.help == nil && m.overlay == m.held.overlay {
		return nil
	}
	return m.releaseHeld()
}

// releaseHeld ends the drag in what is held, if anything is.
func (m *Model) releaseHeld() tea.Cmd {
	h := m.held
	_, ok := m.heldBox()
	m.held = nil
	if !ok {
		return nil
	}
	return m.toHeld(h, h.Release())
}

// release ends a divider drag, saving the canvas, or tells the widget or
// overlay held that the button was released.
func (m *Model) release() tea.Cmd {
	if m.thumb != nil {
		m.thumb = nil
		return nil
	}
	if _, ok := m.heldBox(); ok {
		return m.releaseHeld()
	}
	m.held = nil
	if m.drag == nil {
		return nil
	}
	m.drag = nil
	if m.canvas == nil {
		return nil
	}
	return m.saveCanvas()
}

// wheel scrolls a list a line without moving its cursor: open help's or
// overlay's, wherever the mouse is, or else the widget's under the mouse,
// without focusing it. A list too long for its box over the body, such as
// a Table's picker, scrolls before the body does. Wheeling sideways (or with shift held) scrolls the
// widget under the mouse sideways, a step at a time, if it is a
// [widget.SideScroller], as it does an open large overlay. It does
// nothing while a confirm is open.
func (m *Model) wheel(ms tea.Mouse) tea.Cmd {
	var step, side int
	shift := ms.Mod.Contains(tea.ModShift)
	switch {
	case ms.Button == tea.MouseWheelLeft, ms.Button == tea.MouseWheelUp && shift:
		side = -1
	case ms.Button == tea.MouseWheelRight, ms.Button == tea.MouseWheelDown && shift:
		side = 1
	case ms.Button == tea.MouseWheelUp:
		step = -1
	case ms.Button == tea.MouseWheelDown:
		step = 1
	default:
		return nil
	}
	var leaf layout.LeafID
	switch {
	case m.confirm != nil:
		return nil
	case m.help == nil && m.overlay == nil:
		if !m.mouseOn() {
			return nil
		}
		id, ok := m.tiling().LeafAt(ms.X, ms.Y)
		if !ok {
			return nil
		}
		leaf = id
	case side != 0 && m.help != nil:
		return nil // help doesn't scroll sideways
	}
	if side != 0 {
		if s, _, ok := m.sideScroller(leaf); ok {
			s.ScrollSide(side)
		}
		return nil
	}
	s, _, ok := m.popupScroller(leaf)
	if !ok {
		s, _, ok = m.scroller(leaf)
	}
	if ok {
		s.ScrollTo(s.Scroll().First + step)
	}
	return nil
}

// thumbGrab is a scrollbar thumb held with the mouse.
type thumbGrab struct {
	// leaf is the widget whose scrollbar it is, or 0 for the open help
	// or overlay's.
	leaf layout.LeafID
	// at is the cell of the thumb held, counted from its top, or from
	// its left on a sideways scrollbar.
	at int
	// side is set for a sideways scrollbar, and popup for that of a list
	// open in a box over the body (see [Model.popupScroller]).
	side, popup bool
}

// scroller returns the list the mouse scrolls and the frame it is drawn
// in: leaf's widget's, or for leaf 0 open help's or else the open
// overlay's. false when that isn't a [widget.Scroller] or isn't shown.
func (m *Model) scroller(leaf layout.LeafID) (widget.Scroller, layout.Rect, bool) {
	var v any
	var r layout.Rect
	switch {
	case leaf != 0:
		if m.canvas == nil {
			return nil, r, false
		}
		l, ok := m.canvas.leaves[leaf]
		if r, ok = m.tiling().Leaves[leaf]; !ok || l == nil {
			return nil, r, false
		}
		v = l.widget
	case m.help != nil:
		v, r = m.help, m.help.box
	case m.overlay != nil:
		v, r = m.overlay.overlay, m.overlay.box
	}
	s, ok := v.(widget.Scroller)
	return s, r, ok
}

// popupScroller returns the overflowing list open in a box over leaf's
// body, or the open overlay's for leaf 0, and the box on screen; false when
// there is none.
func (m *Model) popupScroller(leaf layout.LeafID) (widget.Scroller, layout.Rect, bool) {
	v, r, ok := m.scroller(leaf)
	if !ok {
		return nil, r, false
	}
	p, ok := v.(widget.PopupScroller)
	if !ok {
		return nil, r, false
	}
	s, box, ok := p.PopupScroll()
	body := m.chrome.body(r)
	return s, layout.Rect{X: body.X + box.X, Y: body.Y + box.Y, W: box.W, H: box.H}, ok
}

// sideScroller returns leaf's widget and the frame it is drawn in, if it
// is a [widget.SideScroller] on the open canvas; for leaf 0, the open
// large overlay, if it is one and help isn't open over it.
func (m *Model) sideScroller(leaf layout.LeafID) (widget.SideScroller, layout.Rect, bool) {
	if leaf == 0 {
		if m.help != nil || m.overlay == nil {
			return nil, layout.Rect{}, false
		}
		if _, large := m.overlay.overlay.(largeOverlay); !large {
			return nil, layout.Rect{}, false
		}
		s, ok := m.overlay.overlay.(widget.SideScroller)
		return s, m.overlay.box, ok
	}
	if m.canvas == nil {
		return nil, layout.Rect{}, false
	}
	l, ok := m.canvas.leaves[leaf]
	r, shown := m.tiling().Leaves[leaf]
	if !ok || !shown || l == nil {
		return nil, r, false
	}
	s, ok := l.widget.(widget.SideScroller)
	return s, r, ok
}

// grabThumb holds the thumb of leaf's scrollbar (see [Model.scroller]),
// of a list open in a box over it, or of its sideways scrollbar, if the cell (x, y) is on one. A click on
// the track off the thumb first scrolls so that the thumb's middle is
// there. It reports whether (x, y) was on a scrollbar.
func (m *Model) grabThumb(leaf layout.LeafID, x, y int) bool {
	for _, popup := range []bool{true, false} {
		scroller := m.scroller
		if popup {
			scroller = m.popupScroller
		}
		s, r, ok := scroller(leaf)
		if !ok {
			continue
		}
		sc := s.Scroll()
		if track, ok := m.chrome.scrollTrack(r, sc); ok && track.Contains(x, y) {
			at := grab(sc, track.H, y-track.Y, s.ScrollTo)
			m.thumb = &thumbGrab{leaf: leaf, at: at, popup: popup}
			return true
		}
	}
	if s, r, ok := m.sideScroller(leaf); ok {
		sc := s.SideScroll()
		if track, ok := m.chrome.sideTrack(r, sc); ok && track.Contains(x, y) {
			at := grab(sc, track.W, x-track.X, s.ScrollSideTo)
			m.thumb = &thumbGrab{leaf: leaf, at: at, side: true}
			return true
		}
	}
	return false
}

// grab returns where in the thumb of sc's scrollbar, n cells long, a
// press at cell pos holds it. Off the thumb, it first scrolls with to so
// that the thumb's middle is at pos.
func grab(sc widget.Scroll, n, pos int, to func(int)) int {
	start, size := sc.Thumb(n)
	at := pos - start
	if at < 0 || at >= size {
		at = size / 2
		to(sc.FirstAt(n, pos-at))
	}
	return at
}

// dragThumb scrolls the list whose thumb is held so the thumb follows the
// mouse to (x, y): its row, or its column on a sideways scrollbar.
func (m *Model) dragThumb(x, y int) {
	if m.thumb.side {
		s, r, ok := m.sideScroller(m.thumb.leaf)
		if !ok {
			return
		}
		sc := s.SideScroll()
		if track, ok := m.chrome.sideTrack(r, sc); ok {
			s.ScrollSideTo(sc.FirstAt(track.W, x-track.X-m.thumb.at))
		}
		return
	}
	scroller := m.scroller
	if m.thumb.popup {
		scroller = m.popupScroller
	}
	s, r, ok := scroller(m.thumb.leaf)
	if !ok {
		return
	}
	sc := s.Scroll()
	if track, ok := m.chrome.scrollTrack(r, sc); ok {
		s.ScrollTo(sc.FirstAt(track.H, y-track.Y-m.thumb.at))
	}
}
