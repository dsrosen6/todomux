package tui

import (
	"math"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// chrome draws everything around widget bodies: borders, modals and the
// footer, and finds dividers under the mouse. The split tree and its tiling
// don't depend on it, so another style (borderless, say) is another
// implementation.
type chrome interface {
	// gutter is the width of the space between split halves.
	gutter() int
	// body returns the part of a widget's rectangle its content fills.
	body(r layout.Rect) layout.Rect
	// widget draws a whole widget in r around its rendered body.
	widget(r layout.Rect, t widget.Title, body string, f frame) string
	// dividerAt returns the divider handle under the cell (x, y).
	dividerAt(t layout.Tiling, x, y int) (handle, bool)
	// footer draws the bottom line.
	footer(width int, s status) string
	// tabAt returns the index of the canvas tab drawn at column x of the
	// footer.
	tabAt(width int, s status, x int) (int, bool)
	// modal draws a modal's box, width cells wide, around its body: a
	// border with the title in its top edge and one cell of padding on
	// each side, so the body is width-4 cells wide. Like a widget's frame,
	// it shows the scrollbar and position of a body that scrolls.
	modal(title, body string, width int, s widget.Scroll) string
	// popup draws the scrollbar and position for s in the border of box,
	// a box already drawn over a widget's body.
	popup(body string, box widget.Box, s widget.Scroll) string
	// scrollTrack returns the cells of the scrollbar drawn for s in the
	// frame or modal box drawn in r, top to bottom; false when there is
	// none.
	scrollTrack(r layout.Rect, s widget.Scroll) (layout.Rect, bool)
	// sideTrack returns the cells of the sideways scrollbar drawn for s
	// in the frame drawn in r, left to right; false when there is none.
	sideTrack(r layout.Rect, s widget.Scroll) (layout.Rect, bool)
}

// frame is the canvas's state of one widget, which its chrome shows.
type frame struct {
	focused bool
	// zoomed is set when the widget fills the canvas.
	zoomed bool
	// scroll is what of its list the widget shows, if it is a
	// [widget.Scroller]; side is what it shows across, if it is a
	// [widget.SideScroller].
	scroll, side widget.Scroll
}

// A handle is a divider grabbed with the mouse at some cell. Offset is
// added to the mouse position to find where the split falls, so that
// grabbing either side of a divider doesn't move it.
type handle struct {
	layout.Divider
	dx, dy int
}

// ratioAt is the split's ratio with the handle dragged to (x, y).
func (h handle) ratioAt(x, y int) float64 {
	return h.RatioAt(x+h.dx, y+h.dy)
}

// A tab is a canvas in the footer.
type tab struct {
	name   string
	locked bool
}

// width is how wide the tab's name is, with its mark if it is locked.
func (t tab) width() int { return ansi.StringWidth(t.text()) }

func (t tab) text() string { return widget.LockName(t.name, t.locked, math.MaxInt) }

// status is what the footer shows.
type status struct {
	// tabs are the canvases'; active is the open one's index, or -1.
	tabs   []tab
	active int
	// message is an error or notice; it replaces the hints while set. good
	// says it is good news.
	message string
	good    bool
	// pending is the key sequence waiting for its next key.
	pending string
	// hints are the contextual key hints, "? help" last. The last must of
	// them have to show: a question's answers, or else the way to help.
	hints []hint
	must  int
	// mode is the mode of the open text field, or how many tasks are selected,
	// or "" when there is neither. It stands at the right end, so that nothing
	// else moves for it.
	mode string
	// solo is set by fitTabs when only the open canvas's tab is drawn, to
	// the cells its name gets.
	solo int
	// disconnected is set while the server can't be reached, and refusal
	// is then why it never will be, or "" while todomux keeps trying.
	disconnected bool
	refusal      string
}

// What the footer's right end says for as long as the server can't be
// reached.
const (
	retryingMark = "disconnected, retrying"
	refusedMark  = "✕ disconnected"
)

// A hint is a key and what it does, such as "a" and "add task".
type hint struct {
	key, desc string
}

// roundedChrome draws each widget in its own rounded border, with the
// title and view type in the top edge. Neighbouring borders touch, so
// splits need no gutter. A list that overflows has its scrollbar in the
// right edge, beside the list's lines, and its position at the right of
// the top edge; content wider than the body has its scrollbar in the
// bottom edge.
type roundedChrome struct {
	scrollbar ScrollbarSize
	indicator ScrollIndicator
}

// newChrome returns the chrome the options ask for.
func newChrome(o options) roundedChrome {
	return roundedChrome{scrollbar: o.scrollbar, indicator: o.indicator}
}

// Chrome styles.
var (
	borderStyle        = widget.Divider
	focusedBorderStyle = widget.Accent
	titleStyle         = widget.Faint
	focusedTitleStyle  = widget.Primary.Bold()
)

// separator goes between parts of a title and between hints.
const separator = " · "

func (roundedChrome) gutter() int { return 0 }

func (roundedChrome) body(r layout.Rect) layout.Rect {
	return layout.Rect{X: r.X + 2, Y: r.Y + 1, W: max(0, r.W-4), H: max(0, r.H-2)}
}

func (c roundedChrome) widget(r layout.Rect, t widget.Title, body string, f frame) string {
	if r.W < 2 || r.H < 1 {
		return widget.Block(nil, r.W, r.H)
	}
	bs, ts := borderStyle, titleStyle
	if f.focused {
		bs, ts = focusedBorderStyle, focusedTitleStyle
	}
	lines := []string{topEdge(r.W, t, f.zoomed, c.position(f.scroll), bs, ts)}
	b := c.body(r)
	bodyLines := strings.Split(widget.Block(strings.Split(body, "\n"), b.W, b.H), "\n")
	side := bs.Render("│")
	right := c.rightEdge(r.H-2, f.scroll, side)
	for i := range r.H - 2 {
		inner := strings.Repeat(" ", r.W-2)
		if b.W > 0 {
			inner = " " + bodyLines[i] + " "
		}
		lines = append(lines, side+inner+right[i])
	}
	if r.H >= 2 {
		lines = append(lines, c.bottomEdge(r.W, f.side, bs))
	}
	return strings.Join(lines, "\n")
}

// bottomEdge draws a widget's bottom border, w cells wide, with the
// sideways scrollbar's thumb in it while s overflows and the setting
// shows scrollbars.
func (c roundedChrome) bottomEdge(w int, s widget.Scroll, bs widget.Look) string {
	inner := w - 2
	if !s.Overflows() || !c.indicator.scrollbar() || inner <= 0 {
		return bs.Render("╰" + strings.Repeat("─", inner) + "╯")
	}
	start, size := s.Thumb(inner)
	return bs.Render("╰"+strings.Repeat("─", start)) +
		widget.Accent.Render(strings.Repeat(c.scrollbar.thumbs().horizontal, size)) +
		bs.Render(strings.Repeat("─", inner-start-size)+"╯")
}

// zoomFlag marks a zoomed widget's top edge.
const zoomFlag = "zoomed"

// topEdge draws a widget's top border, w cells wide:
// "╭─ Name ───── detail · mode · position ─╮", with the scroll position
// pos ("" for none). When there isn't room for everything see [fitTitle].
func topEdge(w int, t widget.Title, zoomed bool, pos string, bs, ts widget.Look) string {
	inner := w - 2
	if inner < 3 {
		return bs.Render("╭" + strings.Repeat("─", inner) + "╮")
	}
	name, right := fitTitle(inner, t, zoomed, pos)

	var b strings.Builder
	b.WriteString(bs.Render("╭─ "))
	b.WriteString(ts.Render(name))
	b.WriteString(" ")
	used := titleWidth(name)
	var tail string
	if len(right) > 0 {
		parts := make([]string, len(right))
		for i, p := range right {
			parts[i] = p.style.Render(p.text)
		}
		tail = " " + strings.Join(parts, widget.Fainter.Render(separator)) + " " + bs.Render("─")
		used += ansi.StringWidth(tail)
	}
	b.WriteString(bs.Render(strings.Repeat("─", max(0, inner-used))))
	b.WriteString(tail)
	b.WriteString(bs.Render("╮"))
	return b.String()
}

// titlePart is one of the parts at the right of a top edge.
type titlePart struct {
	text  string
	style widget.Look
}

// titleWidth is the width of the left part of a top edge, between the
// corner and the line: "─ name ".
func titleWidth(name string) int {
	return 3 + ansi.StringWidth(name)
}

// minName is how short a name is cut to make room for the parts at the right.
const minName = 8

// fitTitle returns what of a title fits in a top edge inner cells wide
// (between the corners): the name, and the parts on the right, the scroll
// position pos last. The name is cut short first, down to minName cells, so
// that a long one doesn't push out the count. Then the detail goes, the mode,
// the zoom flag and the position, and then the rest of the name.
func fitTitle(inner int, t widget.Title, zoomed bool, pos string) (name string, right []titlePart) {
	name = widget.LockName(t.Name, t.Locked, math.MaxInt)
	if t.Detail != "" {
		right = append(right, titlePart{t.Detail, widget.Faint})
	}
	if t.Mode != "" {
		right = append(right, titlePart{t.Mode, widget.Accent})
	}
	if zoomed {
		right = append(right, titlePart{zoomFlag, widget.Accent})
	}
	if pos != "" {
		right = append(right, titlePart{pos, widget.Faint})
	}
	width := func() int {
		n := 3 // " " before, " ─" after
		for i, p := range right {
			if i > 0 {
				n += ansi.StringWidth(separator)
			}
			n += ansi.StringWidth(p.text)
		}
		return n
	}
	shortest := minName
	if t.Locked {
		shortest += 2 // the mark, which stays
	}
	least := 3 + min(ansi.StringWidth(name), shortest)
	for len(right) > 0 && least+width() > inner {
		right = right[1:]
	}
	room := inner - 3
	if len(right) > 0 {
		room -= width()
	}
	return widget.LockName(t.Name, t.Locked, room), right
}

// dividerAt finds the divider whose borders are under (x, y). A
// left-right divider is grabbed by either of the two border columns that
// meet there. A top-bottom one is grabbed only by the upper widget's
// bottom border: the lower one's top border holds its title, which a
// click focuses.
func (roundedChrome) dividerAt(t layout.Tiling, x, y int) (handle, bool) {
	for _, d := range t.Dividers {
		r := d.Rect
		if d.Dir == todo.LeftRight {
			if y >= r.Y && y < r.Y+r.H && (x == r.X-1 || x == r.X) {
				return handle{Divider: d, dx: r.X - x}, true
			}
			continue
		}
		if x >= r.X && x < r.X+r.W && y == r.Y-1 {
			return handle{Divider: d, dy: 1}, true
		}
	}
	return handle{}, false
}

// tabText is how a canvas tab reads: the open one is marked with ◆.
func tabText(s status, i int) string {
	if i == s.active {
		return "◆ " + s.tabs[i].text()
	}
	return s.tabs[i].text()
}

// tabGap separates canvas tabs.
const tabGap = "  "

func (c roundedChrome) tabAt(width int, s status, x int) (int, bool) {
	if s = c.fitTabs(width-ansi.StringWidth(modeText(s.mode)), s); s.solo > 0 {
		return 0, false // only the open one, which a click wouldn't change
	}
	start := 1
	for i := range s.tabs {
		// Each tab owns the gap after it.
		end := start + ansi.StringWidth(tabText(s, i)+tabGap)
		if x >= start && x < end {
			return i, true
		}
		start = end
	}
	return 0, false
}

// fitTabs decides which tabs the footer draws in width cells. What its right
// end has to say comes first: a message in full, a pending sequence, a
// question's answers or the way to help. When the tabs would leave no room
// for that, only the open canvas's is drawn (s.solo), its name cut short if
// it must be, and none at all when even that leaves too little.
func (roundedChrome) fitTabs(width int, s status) status {
	need := 0
	switch {
	case s.message != "":
		need = ansi.StringWidth(widget.Unmarked(s.message))
	case s.pending != "":
		need = ansi.StringWidth(s.pending + " …")
	case len(s.hints) > 0:
		need = ansi.StringWidth(hintText(s.hints[len(s.hints)-max(1, min(s.must, len(s.hints))):]))
	}
	all := 1
	for i := range s.tabs {
		all += ansi.StringWidth(tabText(s, i) + tabGap)
	}
	room := width - need - 3 // a space before the tabs, and one each side of the rest
	switch {
	case len(s.tabs) == 0 || all-1 <= room+1:
	case s.active >= 0 && room >= minSoloTab:
		s.solo = min(room-2, s.tabs[s.active].width())
	default:
		s.tabs = nil
	}
	return s
}

// minSoloTab is the least room worth drawing the open canvas's tab in.
const minSoloTab = 8

// footer draws the canvas tabs at the left and, at the right, the message,
// the pending sequence or the hints. While the server can't be reached its
// right end says so, whatever else it shows: the rest gets the room left.
// A refusal takes the place of the hints, and of the tabs too when it needs
// their room to be read.
func (c roundedChrome) footer(width int, s status) string {
	if width <= 0 {
		return ""
	}
	if mode := modeText(s.mode); mode != "" {
		s.mode = ""
		return widget.Fit(c.footer(width-ansi.StringWidth(mode), s)+mode, width)
	}
	mark := ""
	switch {
	case s.refusal != "" && s.message == "" && s.pending == "":
		s.message = "✕ " + s.refusal
		tabs := 1
		for i := range s.tabs {
			tabs += ansi.StringWidth(tabText(s, i) + tabGap)
		}
		if tabs+ansi.StringWidth(widget.Unmarked(s.message))+1 > width {
			s.tabs = nil
		}
	case s.refusal != "":
		mark = refusedMark
	case s.disconnected:
		mark = retryingMark
	}
	if mark != "" {
		s.disconnected, s.refusal = false, ""
		mark = " " + widget.Warning.Render(mark) + " "
		mw := ansi.StringWidth(mark)
		return widget.Fit(c.footer(width-mw, s)+mark, width)
	}
	s = c.fitTabs(width, s)
	left := " "
	for i := range s.tabs {
		if s.solo > 0 && i != s.active {
			continue
		}
		if i > 0 && s.solo == 0 {
			left += tabGap
		}
		if s.solo > 0 {
			left += widget.Accent.Bold().Render("◆") + " " + focusedTitleStyle.Render(widget.Fit(widget.LockName(s.tabs[i].name, s.tabs[i].locked, s.solo), s.solo))
		} else if i == s.active {
			left += widget.Accent.Bold().Render("◆") + " " + focusedTitleStyle.Render(s.tabs[i].text())
		} else {
			left += widget.Faint.Render(s.tabs[i].text())
		}
	}

	var right string
	switch {
	case s.message != "" && s.good:
		right = widget.Message(widget.Good, s.message)
	case s.message != "":
		right = widget.Message(widget.Warning, s.message)
	case s.pending != "":
		right = widget.Accent.Render(s.pending + " …")
		if len(s.hints) > 0 {
			right += "  " + hintText(s.hints)
		}
	default:
		right = hintText(fitHints(s.hints, width-ansi.StringWidth(left)-2))
	}
	right += " "

	lw, rw := ansi.StringWidth(left), ansi.StringWidth(right)
	if lw >= width {
		return widget.Fit(left, width)
	}
	if room := width - lw - 1; rw > room {
		right = ansi.Truncate(right, room, "…")
		rw = ansi.StringWidth(right)
	}
	return left + strings.Repeat(" ", width-lw-rw) + right
}

// modeText is how the footer names a text field's mode, or says how many tasks
// are selected.
func modeText(mode string) string {
	if mode == "" {
		return ""
	}
	return " " + widget.Accent.Bold().Render(mode) + " "
}

// fitHints drops hints from the end, keeping the last ("? help"), until
// they fit in room cells or one is left: a widget lists its hints most
// useful first.
func fitHints(hints []hint, room int) []hint {
	for len(hints) > 1 && ansi.StringWidth(hintText(hints)) > room {
		hints = slices.Delete(slices.Clone(hints), len(hints)-2, len(hints)-1)
	}
	return hints
}

// hintText lays hints out as "key desc · key desc", keys in the accent
// color.
func hintText(hints []hint) string {
	parts := make([]string, len(hints))
	for i, h := range hints {
		parts[i] = widget.Accent.Render(h.key) + " " + widget.Faint.Render(h.desc)
	}
	return strings.Join(parts, widget.Fainter.Render(separator))
}

func (c roundedChrome) modal(title, body string, width int, s widget.Scroll) string {
	inner := width - 2
	if inner < 2 {
		return ""
	}
	bs := focusedBorderStyle
	lines := []string{modalTop(title, c.position(s), inner, bs)}
	side := bs.Render("│")
	body = strings.TrimSuffix(body, "\n")
	right := c.rightEdge(strings.Count(body, "\n")+1, s, side)
	for i, l := range strings.Split(body, "\n") {
		lines = append(lines, side+" "+widget.Fit(l, inner-2)+" "+right[i])
	}
	lines = append(lines, bs.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(lines, "\n")
}

// modalTop draws a modal's top border with its title, and the scroll
// position pos at the right ("" for none; it is dropped when the title
// needs the room). A title in parts, such as "Inbox · collection
// settings", has its first part bold and the rest muted.
func modalTop(title, pos string, inner int, bs widget.Look) string {
	if ansi.StringWidth("─ "+title+" ") > inner {
		title = ansi.Truncate(title, max(0, inner-3), "…")
	}
	if inner < 3 {
		return bs.Render("╭" + strings.Repeat("─", inner) + "╮")
	}
	parts := strings.Split(title, separator)
	styled := focusedTitleStyle.Render(parts[0])
	for _, p := range parts[1:] {
		styled += widget.Fainter.Render(separator) + widget.Faint.Render(p)
	}
	var tail string
	if pos != "" {
		tail = " " + widget.Faint.Render(pos) + " " + bs.Render("─")
		if ansi.StringWidth("─ "+title+" ")+ansi.StringWidth(tail) > inner {
			tail = ""
		}
	}
	fill := max(0, inner-ansi.StringWidth("─ "+title+" ")-ansi.StringWidth(tail))
	return bs.Render("╭─ ") + styled + " " + bs.Render(strings.Repeat("─", fill)) + tail + bs.Render("╮")
}

// position is the scroll position the top edge shows for s, or "" when
// the list fits or the setting leaves it out.
func (c roundedChrome) position(s widget.Scroll) string {
	if !s.Overflows() || !c.indicator.position() {
		return ""
	}
	return s.Position()
}

// rightEdge returns the right edge beside n body lines: the border side,
// with the scrollbar's thumb in it beside the list's lines while s
// overflows and the setting shows the scrollbar.
func (c roundedChrome) rightEdge(n int, s widget.Scroll, side string) []string {
	edge := make([]string, max(n, 0))
	for i := range edge {
		edge[i] = side
	}
	if !s.Overflows() || !c.indicator.scrollbar() {
		return edge
	}
	start, size := s.Thumb(s.Track())
	thumb := widget.Accent.Render(c.scrollbar.thumbs().vertical)
	for i := start; i < start+size; i++ {
		if y := s.Top + i; y >= 0 && y < n {
			edge[y] = thumb
		}
	}
	return edge
}

// popup implements [chrome]: the scrollbar goes in the box's right edge and
// the position in its top edge, as in a modal's.
func (c roundedChrome) popup(body string, box widget.Box, s widget.Scroll) string {
	layers := []*lipgloss.Layer{lipgloss.NewLayer(body)}
	if track, ok := c.scrollTrack(layout.Rect(box), s); ok {
		start, size := s.Thumb(track.H)
		thumb := strings.TrimSuffix(strings.Repeat(c.scrollbar.thumbs().vertical+"\n", size), "\n")
		layers = append(layers, lipgloss.NewLayer(widget.Accent.Render(thumb)).X(track.X).Y(track.Y+start))
	}
	if pos := c.position(s); pos != "" {
		// " pos " before the edge's last "─╮".
		if w := ansi.StringWidth(pos) + 2; w <= box.W-4 {
			layers = append(layers, lipgloss.NewLayer(" "+widget.Faint.Render(pos)+" ").X(box.X+box.W-2-w).Y(box.Y))
		}
	}
	return lipgloss.NewCompositor(layers...).Render()
}

// scrollTrack implements [chrome]: the track runs down the right edge,
// beside the list's lines.
func (c roundedChrome) scrollTrack(r layout.Rect, s widget.Scroll) (layout.Rect, bool) {
	if !s.Overflows() || !c.indicator.scrollbar() {
		return layout.Rect{}, false
	}
	track := layout.Rect{X: r.X + r.W - 1, Y: r.Y + 1 + s.Top, W: 1, H: s.Track()}
	track.H = min(track.H, r.Y+r.H-1-track.Y) // above the bottom edge
	return track, track.H > 0 && r.W >= 2
}

// sideTrack implements [chrome]: the track runs along the bottom edge,
// between the corners.
func (c roundedChrome) sideTrack(r layout.Rect, s widget.Scroll) (layout.Rect, bool) {
	if !s.Overflows() || !c.indicator.scrollbar() || r.W < 3 || r.H < 2 {
		return layout.Rect{}, false
	}
	return layout.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, true
}
