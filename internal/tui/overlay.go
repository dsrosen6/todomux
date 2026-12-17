package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/tui/collsettings"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/taskpage"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// An overlay is a modal panel drawn in a box over the canvas, such as
// View settings. While one is open it sits in front of the widgets: keys
// resolve against its contexts and then Global, every action goes to it
// alone (Cancel, if it doesn't handle it, closes it; Quit quits), and
// the mouse only scrolls it, if it is a [widget.Scroller]: the wheel and
// its scrollbar. A confirm can still open on top of it.
//
// Its commands' results come back to it through Update, as do service
// events and pastes. It asks the canvas for things with the widget
// package's requests: [widget.ErrorMsg], [widget.ConfirmMsg],
// [widget.AssignViewMsg] (for the widget it was opened from; once the
// view is assigned, the overlay gets the message back through Update),
// [widget.CloseMsg], [widget.CollectionSettingsMsg] (which opens that
// collection's settings page over it: closing the page brings it back,
// reloaded), [widget.BrowseMsg] (the collection browser, over it likewise)
// and [widget.OpenTaskMsg] (the task page, over it likewise). The command
// palette asks the root to run an entry with its own paletteRunMsg, once
// the palette has closed.
type overlay interface {
	// Init returns the overlay's first command, such as loading its data.
	Init() tea.Cmd
	// Contexts returns the keymap contexts the overlay puts on the stack,
	// most specific first, without Global. With a text field open, a
	// text context (keymap.Editing, or keymap.EditingLines for several
	// lines) goes first, and keys it leaves unbound go to Text.
	Contexts() []keymap.Context
	// Action handles a resolved action, reporting whether it did.
	Action(a keymap.Action, count int) (cmd tea.Cmd, handled bool)
	// Text receives a key for the overlay's open text field.
	Text(msg tea.KeyPressMsg) tea.Cmd
	// Update receives every other message for the overlay.
	Update(msg tea.Msg) tea.Cmd
	// Title is shown in the box's top border.
	Title() string
	// Hints lists the actions worth showing in the footer now.
	Hints() []keymap.Action
	// View renders the overlay's body width cells wide and at most
	// maxHeight lines tall. The box is as tall as the body.
	View(width, maxHeight int) string
}

// A wideOverlay, such as help, may fill the whole canvas: it chooses its
// own body width, up to maxWidth, given at most maxHeight lines. Other
// overlays get a fixed width and a margin.
type wideOverlay interface {
	BodyWidth(maxWidth, maxHeight int) int
}

// A largeOverlay, such as the collection browser, fills the canvas less
// overlayMargin cells at each side and a line above and below, framed as a
// focused widget is: its title has a detail at the right, and content
// wider than its body has a scrollbar in the bottom edge. The mouse works
// in it as in a widget, but for drags and hovering: a left click in its
// body goes to Click, relative to the body, and the wheel and both
// scrollbars scroll it, if it is a [widget.Scroller] or a
// [widget.SideScroller].
type largeOverlay interface {
	overlay
	// Frame is what its frame's top edge says.
	Frame() widget.Title
	// Click receives a left click in its body.
	Click(x, y int) tea.Cmd
}

// Overlay box sizing: at most overlayWidth wide, and kept overlayMargin
// cells inside the canvas on each side when it is smaller.
const (
	overlayWidth  = 64
	overlayMargin = 2
)

// openOverlay is the overlay on screen.
type openOverlay struct {
	overlay
	// leaf is the widget it was opened from, 0 for none. Its
	// AssignViewMsg goes there.
	leaf layout.LeafID
	// gen tells this overlay's results from those of overlays closed
	// before it opened, which are dropped.
	gen int
	// box is where its box was last drawn, for the mouse.
	box layout.Rect
	// under is the overlay this one was opened over, which comes back
	// when it closes; nil for none.
	under *openOverlay
}

// overlayMsg is a message produced by an overlay's command, tagged with
// the overlay's generation.
type overlayMsg struct {
	gen int
	msg tea.Msg
}

// openOverlay opens o in front of everything, replacing any overlay
// already open. leaf is the widget it acts on, or 0.
func (m *Model) openOverlay(o overlay, leaf layout.LeafID) tea.Cmd {
	m.overlayGen++
	m.overlay = &openOverlay{overlay: o, leaf: leaf, gen: m.overlayGen}
	return m.toOverlay(o.Init())
}

// openOver opens o over the open overlay, which comes back when o
// closes.
func (m *Model) openOver(o overlay) tea.Cmd {
	under := m.overlay
	cmd := m.openOverlay(o, under.leaf)
	m.overlay.under = under
	return cmd
}

// closeOverlay closes the open overlay and every one it was opened over.
func (m *Model) closeOverlay() {
	m.overlay = nil
}

// backOverlay closes the open overlay, bringing back the one it was
// opened over, if any, reloaded: what it shows may have changed meanwhile.
func (m *Model) backOverlay() tea.Cmd {
	if m.overlay == nil || m.overlay.under == nil {
		m.closeOverlay()
		return nil
	}
	under := m.overlay.under
	m.overlayGen++
	under.gen = m.overlayGen
	m.overlay = under
	return m.toOverlay(under.Init())
}

// toOverlay tags cmd's results as the open overlay's.
func (m *Model) toOverlay(cmd tea.Cmd) tea.Cmd {
	if m.overlay == nil {
		return nil
	}
	gen := m.overlay.gen
	return tag(cmd, func(msg tea.Msg) tea.Msg { return overlayMsg{gen: gen, msg: msg} })
}

// overlayMsg handles an overlay command's result: requests are carried out
// here, and anything else goes back to the overlay. Results for an
// overlay that has closed are dropped.
func (m *Model) overlayMsg(msg overlayMsg) tea.Cmd {
	o := m.overlay
	if saved, ok := msg.msg.(settingSavedMsg); ok {
		// Applied even if the menu has closed: the file holds it now.
		cmd := m.settingSaved(saved)
		if o != nil && o.gen == msg.gen {
			cmd = tea.Batch(cmd, m.toOverlay(o.Update(saved)))
		}
		return cmd
	}
	if o == nil || o.gen != msg.gen {
		return nil
	}
	switch inner := msg.msg.(type) {
	case nil:
		return nil
	case widget.ErrorMsg:
		m.status = inner.Err.Error()
		return nil
	case widget.ConfirmMsg:
		m.ask(inner.Prompt, m.toOverlay(inner.Yes))
		return nil
	case widget.CloseMsg:
		return m.backOverlay()
	case widget.CollectionSettingsMsg:
		return m.openOver(collsettings.New(m.env, inner.Collection))
	case paletteRunMsg:
		m.closeOverlay()
		return inner.run(m, o.leaf)
	case widget.BrowseMsg:
		return m.openOver(newBrowser(m.env, inner.Collection, true))
	case widget.OpenTaskMsg:
		return m.openOver(taskpage.New(m.env, inner.Task, inner.Edit))
	case openCanvasMsg, deleteCanvasMsg, createCanvasMsg, renameCanvasMsg:
		return m.canvasRequest(inner)
	case widget.AssignViewMsg:
		if m.canvas == nil {
			return nil
		}
		if _, ok := m.canvas.leaves[o.leaf]; !ok {
			return nil // the widget has gone
		}
		// The overlay hears that it's done, and may close.
		return tea.Batch(m.assign(o.leaf, inner.View), m.toOverlay(o.Update(inner)))
	}
	return m.toOverlay(o.Update(msg.msg))
}

// overlayAction handles an action while an overlay is open.
func (m *Model) overlayAction(a keymap.Action, count int) tea.Cmd {
	if cmd, ok := m.overlay.Action(a, count); ok {
		return m.toOverlay(cmd)
	}
	switch a {
	case keymap.Quit:
		return tea.Quit
	case keymap.Cancel:
		return m.backOverlay()
	case keymap.Help:
		m.openHelp()
	}
	return nil
}

// overlayLayer draws the open overlay in a box centred on the canvas, or
// a large overlay in its frame.
func (m *Model) overlayLayer() *lipgloss.Layer {
	if lo, ok := m.overlay.overlay.(largeOverlay); ok {
		r := m.largeBox()
		body := m.chrome.body(r)
		s := lo.View(body.W, body.H) // before scrollOf: it places the list
		m.overlay.box = r
		f := frame{focused: true, scroll: scrollOf(lo), side: sideScrollOf(lo)}
		return lipgloss.NewLayer(m.chrome.widget(r, lo.Frame(), s, f)).X(r.X).Y(r.Y)
	}
	l, box := m.overlayBox(m.overlay.overlay)
	m.overlay.box = box
	return l
}

// largeBox is where a large overlay's frame goes: the canvas less
// overlayMargin cells at each side and a line above and below, or all of
// it on a tiny screen.
func (m *Model) largeBox() layout.Rect {
	area := m.canvasArea()
	r := layout.Rect{X: area.X + overlayMargin, Y: area.Y + 1, W: area.W - 2*overlayMargin, H: area.H - 2}
	if r.W < 8 || r.H < 4 {
		return area
	}
	return r
}

// overlayBox draws o in a box centred on the canvas, and returns where
// the box is.
func (m *Model) overlayBox(o overlay) (*lipgloss.Layer, layout.Rect) {
	area := m.canvasArea()
	w := min(overlayWidth, area.W-2*overlayMargin)
	maxBody := area.H - 2*overlayMargin - 2 // less the borders
	if wo, ok := o.(wideOverlay); ok {
		maxBody = area.H - 2
		w = wo.BodyWidth(area.W-4, maxBody) + 4
		if area.W-w < 2*overlayMargin {
			// Nearly full width: cover the widget borders entirely
			// rather than leave slivers of them beside the box.
			w = area.W
		}
	}
	if w < 8 || maxBody < 1 {
		w, maxBody = area.W, max(1, area.H-2) // tiny screens: use it all
	}
	body := o.View(w-4, maxBody) // before scrollOf: it places the list
	box := m.chrome.modal(o.Title(), body, w, scrollOf(o))
	x := area.X + (area.W-w)/2
	y := area.Y + max(0, (area.H-lipgloss.Height(box))/2)
	return lipgloss.NewLayer(box).X(x).Y(y), layout.Rect{X: x, Y: y, W: w, H: lipgloss.Height(box)}
}

// scrollOf is what of its list v showed when it last drew, if it is a
// [widget.Scroller].
func scrollOf(v any) widget.Scroll {
	if s, ok := v.(widget.Scroller); ok {
		return s.Scroll()
	}
	return widget.Scroll{}
}

// sideScrollOf is what of v shows across, if it is a
// [widget.SideScroller].
func sideScrollOf(v any) widget.Scroll {
	if s, ok := v.(widget.SideScroller); ok {
		return s.SideScroll()
	}
	return widget.Scroll{}
}
