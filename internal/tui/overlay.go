package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/collsettings"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/reorder"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/taskpage"
	"github.com/dsrosen6/todomux/internal/tui/viewsettings"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// An overlay is a modal panel drawn in a box over the canvas, such as
// View settings. While one is open it sits in front of the widgets: keys
// resolve against its contexts and then Global, where the keys that quit the
// app from the canvas cancel, every action goes to it alone (Cancel, if it
// doesn't handle it, closes it), and the mouse works in it alone: the wheel
// and its scrollbar scroll it, if it is a [widget.Scroller], and clicks go to
// the rows of its list, if it is a [clicker]. A click outside it does nothing.
// A confirm can still open on top of it.
//
// Its commands' results come back to it through Update, as do service
// events and pastes. It asks the canvas for things with the widget
// package's requests: [widget.ErrorMsg], [widget.ConfirmMsg],
// [widget.AssignViewMsg] (for the widget it was opened from; once the
// view is assigned, the overlay gets the message back through Update),
// [widget.CloseMsg], [widget.CloseAllMsg], [widget.CollectionSettingsMsg]
// (which opens that collection's settings page over it: it stays drawn,
// dimmed, behind the page, and closing the page brings it back, reloaded),
// [widget.EditMsg], [widget.AddMsg], [widget.FoundMsg], [widget.DeleteMsg], [widget.TrashMsg] (the Trash, over it likewise),
// [widget.BrowseMsg] (the collection browser, over it likewise) and
// [widget.OpenTaskMsg] (the task page, over it likewise). Its key hints go
// in the footer only: it lists them in Hints, and may word them as a
// [widget.HintLabeler]. The command palette asks the root to run an entry
// with its own paletteRunMsg, once the palette has closed.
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
	// maxHeight lines tall (the canvas less a margin, capped at
	// overlayMaxHeight with the borders). The box is maxHeight lines tall
	// however short the body, so it never changes height while open (but for help, a
	// [wideOverlay], and a [shortOverlay]); a body that can be taller
	// scrolls, as a [widget.Scroller].
	View(width, maxHeight int) string
}

// A clicker is an overlay with a list, whose rows take clicks: one moves the
// cursor to the row, and a double click does what enter does there.
type clicker interface {
	// Click handles a left click at (x, y) of the body as last drawn, as
	// that of a [widget.Widget] does. While a text field is open it does
	// nothing, but for one that searches the list.
	Click(x, y int) (cmd tea.Cmd, act keymap.Action)
}

// A shortOverlay, such as the canvas name prompt, is a small prompt whose
// box is as tall as its body, which never changes height, the About todomux
// window, whose body doesn't either, or the Config problems window, whose
// body does only when the file changes. Every other
// overlay's box keeps one height while it is open, as the task page's
// does.
type shortOverlay interface {
	overlay
	short()
}

// A wideOverlay, such as help or the About todomux window, may fill the
// whole canvas: it chooses its own body width, up to maxWidth, given at most maxHeight lines. Other
// overlays get a fixed width and a margin.
type wideOverlay interface {
	BodyWidth(maxWidth, maxHeight int) int
}

// A largeOverlay, such as the collection browser, fills the canvas less
// overlayMargin cells at each side and a line above and below, or the
// whole canvas at the browser's full-screen size, framed as a
// focused widget is: its title has a detail at the right, and content
// wider than its body has a scrollbar in the bottom edge. The mouse works
// in it as in a widget, but for hovering: it takes clicks, and drags if it is a
// [widget.Dragger], and the wheel and both scrollbars scroll it, if it is a
// [widget.Scroller] or a [widget.SideScroller].
type largeOverlay interface {
	overlay
	clicker
	// Frame is what its frame's top edge says.
	Frame() widget.Title
}

// An assigner is an overlay that can put a view in the widget it was
// opened from, such as Collection settings. Opening one tells it whether
// there is such a widget.
type assigner interface {
	CanAssign(ok bool)
}

// Overlay box sizing: at most overlayWidth wide and overlayMaxHeight tall,
// and kept overlayMargin cells inside the canvas on each side (lines above
// and below) when it is smaller.
const (
	overlayWidth  = 64
	overlayMargin = 2
	// overlayMaxHeight caps a popup's box, borders included, so a short
	// menu doesn't sit in a mostly empty box on a tall canvas.
	overlayMaxHeight = 20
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
	// from is the overlay.
	from overlay
}

// openOverlay opens o in front of everything, replacing any overlay
// already open. leaf is the widget it acts on, or 0. While the server is
// out of reach, one with nothing to show until it is read doesn't open.
func (m *Model) openOverlay(o overlay, leaf layout.LeafID) tea.Cmd {
	if readsAhead(o) && m.refuse(cantOpen) {
		return nil
	}
	return m.showOverlay(o, leaf)
}

// showOverlay is openOverlay whatever the server.
func (m *Model) showOverlay(o overlay, leaf layout.LeafID) tea.Cmd {
	m.overlayGen++
	m.overlay = &openOverlay{overlay: o, leaf: leaf, gen: m.overlayGen}
	if a, ok := o.(assigner); ok {
		there := false
		if m.canvas != nil && leaf != 0 {
			_, there = m.canvas.leaves[leaf]
		}
		a.CanAssign(there)
	}
	return m.toOverlay(o.Init())
}

// topOverlay is the open overlay, or nil.
func (m *Model) topOverlay() overlay {
	if m.overlay == nil {
		return nil
	}
	return m.overlay.overlay
}

// openOver opens o over the open overlay, which comes back when o
// closes.
func (m *Model) openOver(o overlay) tea.Cmd {
	if readsAhead(o) && m.refuse(cantOpen) {
		return nil
	}
	under := m.overlay
	cmd := m.showOverlay(o, under.leaf)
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
	gen, from := m.overlay.gen, m.overlay.overlay
	return widget.Tag(cmd, func(msg tea.Msg) tea.Msg { return overlayMsg{gen: gen, msg: msg, from: from} })
}

// overlayMsg handles an overlay command's result: requests are carried out
// here, and anything else goes back to the overlay. Results for an
// overlay that has closed are dropped, unless they hold text that couldn't
// be saved.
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
	if removed, ok := msg.msg.(linesRemovedMsg); ok {
		// They have been, even if the window has closed.
		m.linesRemoved(removed)
	}
	if cmd, ok := m.tasksRequest(msg.msg, func(cmd tea.Cmd) tea.Cmd {
		return widget.Tag(cmd, func(inner tea.Msg) tea.Msg { return overlayMsg{gen: msg.gen, msg: inner, from: msg.from} })
	}); ok {
		return cmd
	}
	if moved, ok := msg.msg.(reorder.SavedMsg); ok {
		// An overlay saves the moves that wait for it even if it is covered or
		// has closed.
		if moved.Err != nil {
			m.report(moved.Err)
		}
		cmd := msg.from.Update(moved)
		if o != nil && o.overlay == msg.from {
			return m.toOverlay(cmd)
		}
		return widget.Tag(cmd, func(inner tea.Msg) tea.Msg { return overlayMsg{gen: msg.gen, msg: inner, from: msg.from} })
	}
	if done, ok := msg.msg.(trashDoneMsg); ok {
		// What left the Trash has, even if the overlay has closed.
		m.trashDone(done)
	}
	if done, ok := msg.msg.(attemptMsg); ok && done.err == nil {
		// The source has changed, even if the dialog has closed.
		m.leave()
		return nil
	}
	if done, ok := msg.msg.(attemptMsg); ok && m.env.Service == nil && errors.Is(done.err, todo.ErrOtherVersion) {
		m.aside(m.followServer()) // as at the launch
	}
	if o == nil || o.gen != msg.gen {
		if lostText(msg.msg) != "" {
			m.keepUnsaved(msg.from, msg.msg)
		}
		if !m.quitting {
			return nil
		}
		// Quitting waits for a question, whose window opens again for it.
		if q, ok := msg.msg.(widget.ConfirmMsg); ok {
			open := m.showOverlay(msg.from, 0)
			m.ask(q.Prompt, m.toOverlay(q.Yes))
			return open
		}
		if cmd, ok := statusedit.Update(msg.msg); ok {
			return widget.Tag(cmd, func(inner tea.Msg) tea.Msg { return overlayMsg{gen: msg.gen, msg: inner, from: msg.from} })
		}
		return nil
	}
	switch inner := msg.msg.(type) {
	case nil:
		return nil
	case widget.ErrorMsg:
		m.report(inner.Err)
		return nil
	case widget.ConfirmMsg:
		m.ask(inner.Prompt, m.toOverlay(inner.Yes))
		return nil
	case widget.CloseMsg:
		return m.backOverlay()
	case widget.CloseAllMsg:
		m.closeOverlay()
		return nil
	case widget.CollectionSettingsMsg:
		return m.openOver(collsettings.New(m.env, inner.Collection))
	case paletteRunMsg:
		m.closeOverlay()
		return inner.run(m, o.leaf)
	case updateTodomuxMsg:
		m.updateTodomux()
		return nil
	case installMsg:
		m.install(inner)
		return m.backOverlay()
	case widget.BrowseMsg:
		return m.openOver(newBrowser(m.env, inner.Collection, true))
	case widget.TrashMsg:
		return m.openOver(newTrash(m.env))
	case widget.OpenTaskMsg:
		return m.openOver(taskpage.New(m.env, inner))
	case widget.CopyMsg:
		return m.copy(inner)
	case widget.OpenLinkMsg:
		return m.openLink(inner)
	case openCanvasMsg, deleteCanvasMsg, createCanvasMsg, renameCanvasMsg, moveCanvasMsg:
		return m.canvasRequest(inner)
	case widget.AssignViewMsg:
		if m.canvas == nil {
			return nil
		}
		if _, ok := m.canvas.leaves[o.leaf]; !ok {
			return nil // the widget has gone
		}
		if m.refuse(cantChange) || m.refuseLayout() {
			if _, ok := o.overlay.(*viewsettings.Model); ok && m.canvas.locked {
				m.status = fmt.Sprintf("Made %s, but this canvas is locked: the widget shows the view it did", shortName(inner.View.Name))
			}
			return nil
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
	case keymap.Quit: // only with no canvas to go back to: see [connectDialog.Contexts]
		return m.quit()
	case keymap.Undo:
		return m.undo()
	case keymap.Redo:
		return m.redo()
	case keymap.Cancel:
		return m.backOverlay()
	case keymap.Help:
		m.openHelp()
	case keymap.CycleSize:
		m.cycleSize()
	}
	return nil
}

// overlayLayers draws the open overlay and, dimmed behind it, each one it
// was opened over, so that what it was opened from stays in view.
func (m *Model) overlayLayers() []*lipgloss.Layer {
	var chain []*openOverlay
	for o := m.overlay; o != nil; o = o.under {
		chain = append(chain, o)
	}
	layers := make([]*lipgloss.Layer, 0, len(chain))
	for i := len(chain) - 1; i >= 0; i-- {
		layers = append(layers, m.overlayLayer(chain[i], i > 0))
	}
	return layers
}

// overlayLayer draws o: a large overlay in its frame, the task page in a
// box of its size, and any other in a box centred on the canvas. dimmed
// draws it faintly, behind the overlay opened over it.
func (m *Model) overlayLayer(o *openOverlay, dimmed bool) *lipgloss.Layer {
	var s string
	switch v := o.overlay.(type) {
	case largeOverlay:
		r := m.largeBox()
		body := m.chrome.body(r)
		text := m.withPopup(v, v.View(body.W, body.H)) // before scrollOf: it places the list
		f := frame{focused: !dimmed, scroll: scrollOf(v), side: sideScrollOf(v)}
		s, o.box = m.chrome.widget(r, v.Frame(), text, f), r
	case *taskpage.Model:
		r := m.pageBox()
		body := fill(v.View(r.W-4, r.H-2), r.H-2) // before scrollOf: it places the list
		s, o.box = m.chrome.modal(v.Title(), body, r.W, scrollOf(v)), r
	default:
		s, o.box = m.overlayBox(o.overlay)
	}
	if dimmed {
		s = dim(s, widget.Fainter)
	}
	return lipgloss.NewLayer(s).X(o.box.X).Y(o.box.Y)
}

// largeBox is where a large overlay's frame goes, per the browser's size:
// the canvas less overlayMargin cells at each side and a line above and
// below (all of it on a tiny screen), or the whole canvas.
func (m *Model) largeBox() layout.Rect {
	area := m.canvasArea()
	r := layout.Rect{X: area.X + overlayMargin, Y: area.Y + 1, W: area.W - 2*overlayMargin, H: area.H - 2}
	if m.browserSize == BrowserFull || r.W < 8 || r.H < 4 {
		return area
	}
	return r
}

// Task page widths: the centered page's, and the least a side panel takes
// when a third of the canvas is narrower.
const (
	centeredWidth = 100
	sideWidth     = 40
)

// pageBox is where the task page's box goes, per its size: centred and
// centeredWidth cells wide, as tall as the canvas less overlayMargin
// lines above and below (centered); the canvas's right third, at least
// sideWidth cells, its full height (side); or the whole canvas (full, and
// tiny screens).
func (m *Model) pageBox() layout.Rect {
	area := m.canvasArea()
	var r layout.Rect
	switch m.pageSize {
	case TaskPageFull:
		return area
	case TaskPageSide:
		w := min(area.W, max(sideWidth, (area.W+2)/3))
		r = layout.Rect{X: area.X + area.W - w, Y: area.Y, W: w, H: area.H}
	default:
		w := min(centeredWidth, area.W-2*overlayMargin)
		r = layout.Rect{X: area.X + (area.W-w)/2, Y: area.Y + overlayMargin, W: w, H: area.H - 2*overlayMargin}
	}
	if r.W < 8 || r.H < 3 {
		return area
	}
	return r
}

// cycleSize changes the open overlay's size, if it has sizes: the task
// page's to the next of taskPageSizes, the browser's between large and
// full screen. The size holds for the session.
func (m *Model) cycleSize() {
	switch m.overlay.overlay.(type) {
	case *taskpage.Model:
		i := slices.Index(taskPageSizes, m.pageSize)
		m.pageSize = taskPageSizes[(i+1)%len(taskPageSizes)]
	case largeOverlay:
		if m.browserSize == BrowserFull {
			m.browserSize = BrowserLarge
		} else {
			m.browserSize = BrowserFull
		}
	}
}

// overlayBox draws o in a box centred on the canvas, and returns where
// the box is. The box is as tall as the canvas less overlayMargin lines
// above and below, as the centered task page is, but at most
// overlayMaxHeight, whatever o shows; only help, which keeps its own
// height, and a [shortOverlay] are as tall as what they show.
func (m *Model) overlayBox(o overlay) (string, layout.Rect) {
	area := m.canvasArea()
	w := min(overlayWidth, area.W-2*overlayMargin)
	maxBody := min(area.H-2*overlayMargin, overlayMaxHeight) - 2 // less the borders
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
	body := o.View(max(0, w-4), maxBody) // before scrollOf: it places the list
	_, wide := o.(wideOverlay)
	if _, short := o.(shortOverlay); !wide && !short {
		body = fill(body, maxBody)
	}
	box := m.chrome.modal(o.Title(), body, w, scrollOf(o))
	x := area.X + (area.W-w)/2
	y := area.Y + max(0, (area.H-lipgloss.Height(box))/2)
	return box, layout.Rect{X: x, Y: y, W: w, H: lipgloss.Height(box)}
}

// fill pads body with blank lines to height lines, so that its box keeps
// its height however short the body is.
func fill(body string, height int) string {
	if n := strings.Count(body, "\n") + 1; n < height {
		body += strings.Repeat("\n ", height-n)
	}
	return body
}

// scrollOf is what of its list v showed when it last drew, if it is a
// [widget.Scroller].
func scrollOf(v any) widget.Scroll {
	if s, ok := v.(widget.Scroller); ok {
		return s.Scroll()
	}
	return widget.Scroll{}
}

// withPopup is v's body, just drawn, with the scrollbar and position of the
// list open in a box over it, if v is a [widget.PopupScroller] with one.
func (m *Model) withPopup(v any, body string) string {
	if p, ok := v.(widget.PopupScroller); ok {
		if s, box, ok := p.PopupScroll(); ok {
			return m.chrome.popup(body, box, s.Scroll())
		}
	}
	return body
}

// sideScrollOf is what of v shows across, if it is a
// [widget.SideScroller].
func sideScrollOf(v any) widget.Scroll {
	if s, ok := v.(widget.SideScroller); ok {
		return s.SideScroll()
	}
	return widget.Scroll{}
}
