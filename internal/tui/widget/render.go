package widget

import (
	"fmt"
	"strings"
	"sync/atomic"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// The palette: one fixed set of colours for the whole app. Bubble Tea
// downsamples them on terminals with fewer colours.
var (
	ColorAccent    = lipgloss.Color("#8AADF4")
	ColorBorder    = lipgloss.Color("#45475A")
	ColorText      = lipgloss.Color("#CDD6F4")
	ColorMuted     = lipgloss.Color("#7F849C")
	ColorFaint     = lipgloss.Color("#585B70")
	ColorDone      = lipgloss.Color("#A6DA95")
	ColorWarning   = lipgloss.Color("#ED8796")
	ColorSelection = lipgloss.Color("#313244")
)

// Styles shared by widget bodies, overlays and the chrome. Golden
// snapshots strip them.
var (
	// Primary is body text in the palette's text colour, for text that
	// must stand out among faint text.
	Primary = lipgloss.NewStyle().Foreground(ColorText)
	// Faint is secondary text: details, notes, empty states.
	Faint = lipgloss.NewStyle().Foreground(ColorMuted)
	// Fainter is tertiary text, such as separators.
	Fainter = lipgloss.NewStyle().Foreground(ColorFaint)
	Bold    = lipgloss.NewStyle().Bold(true)
	// Done is a done task's title.
	Done = lipgloss.NewStyle().Foreground(ColorFaint).Strikethrough(true)
	// Accent marks keys and what is active.
	Accent = lipgloss.NewStyle().Foreground(ColorAccent)
	// Warning is for errors and destructive questions.
	Warning = lipgloss.NewStyle().Foreground(ColorWarning)
	// Cursor is a text field's cursor. Rows under a list cursor use
	// [Highlight] instead.
	Cursor = lipgloss.NewStyle().Reverse(true)
	// CursorCell marks the cell under a table's cursor, inside a
	// highlighted row.
	CursorCell = lipgloss.NewStyle().Foreground(ColorAccent).Bold(true)
)

// basicColor is set on terminals with 16 colours or fewer, where the
// selection background would downsample to the terminal's own background.
var basicColor atomic.Bool

// SetColorProfile tells the renderer the terminal's colour profile, which
// Bubble Tea reports at startup. On 16-colour terminals [Highlight] uses
// reverse video instead of the selection background.
func SetColorProfile(p colorprofile.Profile) {
	basicColor.Store(p < colorprofile.ANSI256)
}

// Highlight fits s (which may hold ANSI styles) to width cells and paints
// the selection background across all of them. The background is put back
// after every reset inside s, so inner styles don't cut it short.
func Highlight(s string, width int) string {
	s = Fit(s, width)
	if s == "" {
		return ""
	}
	on := selectionOn()
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+on)
	s = strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+on)
	return on + s + "\x1b[m"
}

// selectionOn is the SGR sequence that turns the selection on.
func selectionOn() string {
	if basicColor.Load() {
		return "\x1b[7m"
	}
	r, g, b, _ := ColorSelection.RGBA()
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r>>8, g>>8, b>>8)
}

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
