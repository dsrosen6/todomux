package widget

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Styles shared by widget bodies. Colour is kept basic (theming is out of
// scope); golden snapshots strip it.
var (
	Faint  = lipgloss.NewStyle().Faint(true)
	Bold   = lipgloss.NewStyle().Bold(true)
	Done   = lipgloss.NewStyle().Faint(true).Strikethrough(true)
	Cursor = lipgloss.NewStyle().Reverse(true)
)

// Fit truncates s (which may hold ANSI styles) to width cells with an
// ellipsis, and pads it with spaces to exactly width.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "…")
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// Block lays lines out as exactly width × height cells: each line fitted,
// missing lines blank, extra lines dropped.
func Block(lines []string, width, height int) string {
	if height <= 0 {
		return ""
	}
	out := make([]string, height)
	for i := range out {
		var l string
		if i < len(lines) {
			l = lines[i]
		}
		out[i] = Fit(l, width)
	}
	return strings.Join(out, "\n")
}

// Center pads s on the left to center it in width cells.
func Center(s string, width int) string {
	return strings.Repeat(" ", max(0, (width-ansi.StringWidth(s))/2)) + s
}
