package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// chrome draws everything around widget bodies: title bars, dividers and
// the status bar, and finds dividers under the mouse. Each widget style
// (tmux now, boxed later) is one implementation; the split tree and its
// tiling don't change between styles.
type chrome interface {
	// gutter is the width of the space between split halves.
	gutter() int
	// body returns the part of a widget's rectangle its content fills.
	body(r layout.Rect) layout.Rect
	// widget draws a whole widget in r around its rendered body.
	widget(r layout.Rect, t widget.Title, body string, f frame) string
	// divider draws a split's divider.
	divider(d layout.Divider) string
	// dividerAt returns the divider under the cell (x, y).
	dividerAt(t layout.Tiling, x, y int) (layout.Divider, bool)
	// statusBar draws the bottom line.
	statusBar(width int, s status) string
	// tabAt returns the index of the canvas tab drawn at column x of the
	// status bar.
	tabAt(s status, x int) (int, bool)
	// overlay draws an overlay's box, width cells wide, around its body:
	// a border with the title in its top edge and one cell of padding on
	// each side, so the body is width-4 cells wide.
	overlay(title, body string, width int) string
}

// frame is the canvas's state of one widget, which its chrome shows.
type frame struct {
	focused bool
	// zoomed is set when the widget fills the canvas.
	zoomed bool
}

// status is what the status bar shows.
type status struct {
	tabs   []string
	active int
	// message is an error or notice; it replaces the hints while set.
	message string
	// confirm is an open yes/no question; it replaces everything else
	// on the right.
	confirm string
	// pending is the key sequence waiting for its next key.
	pending string
	// hints are the contextual key hints, "? help" last.
	hints string
}

// tmuxChrome is the tmux style: shared one-cell dividers, a one-row title
// bar per widget (coloured when focused) and a coloured status bar.
type tmuxChrome struct{}

var (
	colorAccent = lipgloss.Color("2") // green, as tmux
	colorDim    = lipgloss.Color("8")
	colorInk    = lipgloss.Color("0")

	titleStyle        = lipgloss.NewStyle().Foreground(colorInk).Background(colorDim)
	focusedTitleStyle = lipgloss.NewStyle().Foreground(colorInk).Background(colorAccent).Bold(true)
	dividerStyle      = lipgloss.NewStyle().Foreground(colorDim)
	statusStyle       = lipgloss.NewStyle().Foreground(colorInk).Background(colorAccent)
	overlayStyle      = lipgloss.NewStyle().Foreground(colorAccent)
)

func (tmuxChrome) gutter() int { return 1 }

func (tmuxChrome) body(r layout.Rect) layout.Rect {
	if r.H == 0 {
		return r
	}
	return layout.Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 1}
}

func (c tmuxChrome) widget(r layout.Rect, t widget.Title, body string, f frame) string {
	if r.W <= 0 || r.H <= 0 {
		return ""
	}
	style := titleStyle
	if f.focused {
		style = focusedTitleStyle
	}
	bar := style.Render(titleBar(t, f.zoomed, r.W))
	if r.H == 1 {
		return bar
	}
	return bar + "\n" + body
}

// zoomFlag marks a zoomed widget's title bar.
const zoomFlag = "ZOOM"

// titleBar lays out a title bar: the name on the left; the detail and,
// when zoomed, the zoom flag on the right. When there isn't room for
// everything the detail goes first, then the flag, so that the name stays
// readable.
func titleBar(t widget.Title, zoomed bool, width int) string {
	left := " " + t.Name
	var parts []string
	if t.Detail != "" {
		parts = append(parts, t.Detail)
	}
	if zoomed {
		parts = append(parts, zoomFlag)
	}
	for len(parts) > 0 {
		right := strings.Join(parts, " · ") + " "
		if ansi.StringWidth(left)+1+ansi.StringWidth(right) <= width {
			return widget.Fit(left, width-ansi.StringWidth(right)) + right
		}
		parts = parts[1:]
	}
	return widget.Fit(left, width)
}

func (tmuxChrome) divider(d layout.Divider) string {
	r := d.Rect
	if r.W <= 0 || r.H <= 0 {
		return ""
	}
	if d.Dir == todo.LeftRight {
		return dividerStyle.Render(strings.TrimSuffix(strings.Repeat("│\n", r.H), "\n"))
	}
	return dividerStyle.Render(strings.Repeat("─", r.W))
}

func (tmuxChrome) dividerAt(t layout.Tiling, x, y int) (layout.Divider, bool) {
	for _, d := range t.Dividers {
		if d.Rect.Contains(x, y) {
			return d, true
		}
	}
	return layout.Divider{}, false
}

// statusLabel starts the status bar, before the canvas tabs.
const statusLabel = " [todomux] "

// tabText is how a canvas tab reads: its label, with the active one
// marked.
func tabText(s status, i int) string {
	if i == s.active {
		return s.tabs[i] + "*"
	}
	return s.tabs[i]
}

func (tmuxChrome) tabAt(s status, x int) (int, bool) {
	start := ansi.StringWidth(statusLabel)
	for i := range s.tabs {
		// Each tab owns the space after it.
		end := start + ansi.StringWidth(tabText(s, i)) + 1
		if x >= start && x < end {
			return i, true
		}
		start = end
	}
	return 0, false
}

func (tmuxChrome) statusBar(width int, s status) string {
	bold := statusStyle.Bold(true)
	type segment struct {
		text  string
		style lipgloss.Style
	}
	segs := []segment{{statusLabel, statusStyle}}
	for i := range s.tabs {
		if i == s.active {
			segs = append(segs, segment{tabText(s, i), bold}, segment{" ", statusStyle})
		} else {
			segs = append(segs, segment{tabText(s, i) + " ", statusStyle})
		}
	}

	var right []segment
	switch {
	case s.confirm != "":
		right = []segment{{s.confirm, bold}}
	case s.message != "":
		right = []segment{{s.message, bold}}
	case s.pending != "":
		right = []segment{{s.pending + " …  ", bold}, {s.hints, statusStyle}}
	default:
		right = []segment{{s.hints, statusStyle}}
	}
	right = append(right, segment{" ", statusStyle})

	used := 0
	for _, seg := range segs {
		used += ansi.StringWidth(seg.text)
	}
	rightWidth := 0
	for _, seg := range right {
		rightWidth += ansi.StringWidth(seg.text)
	}
	if pad := width - used - rightWidth; pad > 0 {
		segs = append(segs, segment{strings.Repeat(" ", pad), statusStyle})
	}
	segs = append(segs, right...)

	// Lay the segments out in width cells, truncating the last that
	// doesn't fit and padding a short bar.
	var b strings.Builder
	left := width
	for _, seg := range segs {
		if left <= 0 {
			break
		}
		text := seg.text
		if w := ansi.StringWidth(text); w > left {
			text = ansi.Truncate(text, left, "…")
		}
		left -= ansi.StringWidth(text)
		b.WriteString(seg.style.Render(text))
	}
	if left > 0 {
		b.WriteString(statusStyle.Render(strings.Repeat(" ", left)))
	}
	return b.String()
}

func (tmuxChrome) overlay(title, body string, width int) string {
	inner := width - 2
	if inner < 2 {
		return ""
	}
	// Each part is rendered on its own, so the body's styles survive.
	head := "─ " + title + " "
	if ansi.StringWidth(head) > inner {
		head = ansi.Truncate(head, inner, "…")
	}
	lines := []string{overlayStyle.Render("╭" + head + strings.Repeat("─", inner-ansi.StringWidth(head)) + "╮")}
	side := overlayStyle.Render("│")
	for l := range strings.SplitSeq(body, "\n") {
		lines = append(lines, side+" "+widget.Fit(l, inner-2)+" "+side)
	}
	lines = append(lines, overlayStyle.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(lines, "\n")
}
