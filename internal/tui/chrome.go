package tui

import (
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
	// typeTagAt reports whether the cell (x, y) is on the view type tag
	// ("checklist ▾") in the top edge of the widget drawn in r.
	typeTagAt(r layout.Rect, t widget.Title, f frame, x, y int) bool
	// tabAt returns the index of the canvas tab drawn at column x of the
	// footer.
	tabAt(s status, x int) (int, bool)
	// modal draws a modal's box, width cells wide, around its body: a
	// border with the title in its top edge and one cell of padding on
	// each side, so the body is width-4 cells wide.
	modal(title, body string, width int) string
}

// frame is the canvas's state of one widget, which its chrome shows.
type frame struct {
	focused bool
	// zoomed is set when the widget fills the canvas.
	zoomed bool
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

// status is what the footer shows.
type status struct {
	// tabs are the canvases' names; active is the open one's index, or
	// -1.
	tabs   []string
	active int
	// message is an error or notice; it replaces the hints while set.
	message string
	// pending is the key sequence waiting for its next key.
	pending string
	// hints are the contextual key hints, "? help" last.
	hints []hint
}

// A hint is a key and what it does, such as "a" and "add task".
type hint struct {
	key, desc string
}

// roundedChrome draws each widget in its own rounded border, with the
// title and view type in the top edge. Neighbouring borders touch, so
// splits need no gutter.
type roundedChrome struct{}

// Chrome styles. Colours come from the widget package's palette.
var (
	borderStyle        = lipgloss.NewStyle().Foreground(widget.ColorBorder)
	focusedBorderStyle = lipgloss.NewStyle().Foreground(widget.ColorAccent)
	titleStyle         = lipgloss.NewStyle().Foreground(widget.ColorMuted)
	focusedTitleStyle  = lipgloss.NewStyle().Foreground(widget.ColorText).Bold(true)
	textStyle          = lipgloss.NewStyle().Foreground(widget.ColorText)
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
	lines := []string{topEdge(r.W, t, f.zoomed, bs, ts)}
	b := c.body(r)
	bodyLines := strings.Split(widget.Block(strings.Split(body, "\n"), b.W, b.H), "\n")
	side := bs.Render("│")
	for i := range r.H - 2 {
		inner := strings.Repeat(" ", r.W-2)
		if b.W > 0 {
			inner = " " + bodyLines[i] + " "
		}
		lines = append(lines, side+inner+side)
	}
	if r.H >= 2 {
		lines = append(lines, bs.Render("╰"+strings.Repeat("─", r.W-2)+"╯"))
	}
	return strings.Join(lines, "\n")
}

// zoomFlag marks a zoomed widget's top edge.
const zoomFlag = "zoomed"

// topEdge draws a widget's top border, w cells wide:
// "╭─ Name · type ▾ ───── detail ─╮". When there isn't room for
// everything the detail goes first, then the zoom flag, then the type tag,
// and then the name is cut short.
func topEdge(w int, t widget.Title, zoomed bool, bs, ts lipgloss.Style) string {
	inner := w - 2
	if inner < 3 {
		return bs.Render("╭" + strings.Repeat("─", inner) + "╮")
	}
	name, tag, right := fitTitle(inner, t, zoomed)

	var b strings.Builder
	b.WriteString(bs.Render("╭─ "))
	b.WriteString(ts.Render(name))
	if tag != "" {
		b.WriteString(widget.Fainter.Render(separator) + widget.Faint.Render(tag))
	}
	b.WriteString(" ")
	used := titleWidth(name, tag)
	var tail string
	if len(right) > 0 {
		parts := make([]string, len(right))
		for i, p := range right {
			style := widget.Faint
			if p == zoomFlag && zoomed && i == len(right)-1 {
				style = widget.Accent
			}
			parts[i] = style.Render(p)
		}
		tail = " " + strings.Join(parts, widget.Fainter.Render(separator)) + " " + bs.Render("─")
		used += ansi.StringWidth(tail)
	}
	b.WriteString(bs.Render(strings.Repeat("─", max(0, inner-used))))
	b.WriteString(tail)
	b.WriteString(bs.Render("╮"))
	return b.String()
}

// titleWidth is the width of the left part of a top edge, between the
// corner and the line: "─ name · tag ".
func titleWidth(name, tag string) int {
	n := 3 + ansi.StringWidth(name)
	if tag != "" {
		n += ansi.StringWidth(separator + tag)
	}
	return n
}

// fitTitle returns what of a title fits in a top edge inner cells wide
// (between the corners): the name, cut short if need be, the type tag
// with its ▾ ("" when dropped), and the parts on the right.
func fitTitle(inner int, t widget.Title, zoomed bool) (name, tag string, right []string) {
	name = t.Name
	if t.Type != "" {
		tag = t.Type + " ▾"
	}
	head := func() int { return titleWidth(name, tag) }
	if t.Detail != "" {
		right = append(right, t.Detail)
	}
	if zoomed {
		right = append(right, zoomFlag)
	}
	for len(right) > 0 && head()+ansi.StringWidth(" "+strings.Join(right, separator)+" ─") > inner {
		right = right[1:]
	}
	if head() > inner {
		tag = ""
	}
	if head() > inner {
		name = ansi.Truncate(name, inner-3, "…")
	}

	return name, tag, right
}

func (roundedChrome) typeTagAt(r layout.Rect, t widget.Title, f frame, x, y int) bool {
	if y != r.Y || r.W-2 < 3 {
		return false
	}
	name, tag, _ := fitTitle(r.W-2, t, f.zoomed)
	if tag == "" {
		return false
	}
	start := r.X + 3 + ansi.StringWidth(name+separator) // after "╭─ name · "
	return x >= start && x < start+ansi.StringWidth(tag)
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
		return "◆ " + s.tabs[i]
	}
	return s.tabs[i]
}

// tabGap separates canvas tabs.
const tabGap = "  "

func (roundedChrome) tabAt(s status, x int) (int, bool) {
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

func (roundedChrome) footer(width int, s status) string {
	if width <= 0 {
		return ""
	}
	left := " "
	for i := range s.tabs {
		if i > 0 {
			left += tabGap
		}
		if i == s.active {
			left += widget.Accent.Bold(true).Render("◆") + " " + textStyle.Bold(true).Render(s.tabs[i])
		} else {
			left += widget.Faint.Render(s.tabs[i])
		}
	}

	var right string
	switch {
	case s.message != "":
		right = widget.Warning.Render(s.message)
	case s.pending != "":
		right = widget.Accent.Render(s.pending+" …") + "  " + hintText(s.hints)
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
// colour.
func hintText(hints []hint) string {
	parts := make([]string, len(hints))
	for i, h := range hints {
		parts[i] = widget.Accent.Render(h.key) + " " + widget.Faint.Render(h.desc)
	}
	return strings.Join(parts, widget.Fainter.Render(separator))
}

func (roundedChrome) modal(title, body string, width int) string {
	inner := width - 2
	if inner < 2 {
		return ""
	}
	bs := focusedBorderStyle
	lines := []string{modalTop(title, inner, bs)}
	side := bs.Render("│")
	for l := range strings.SplitSeq(body, "\n") {
		lines = append(lines, side+" "+widget.Fit(l, inner-2)+" "+side)
	}
	lines = append(lines, bs.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(lines, "\n")
}

// modalTop draws a modal's top border with its title. A title in parts,
// such as "Inbox · collection settings", has its first part bold and the
// rest muted.
func modalTop(title string, inner int, bs lipgloss.Style) string {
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
	fill := max(0, inner-ansi.StringWidth("─ "+title+" "))
	return bs.Render("╭─ ") + styled + " " + bs.Render(strings.Repeat("─", fill)+"╮")
}
