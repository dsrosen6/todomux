package widget

import (
	"fmt"
	"image/color"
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
	// ColorStripe shades every other row of a striped Table: between the
	// background and the selection.
	ColorStripe = lipgloss.Color("#262637")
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
	// Good is for good news, such as being connected.
	Good = lipgloss.NewStyle().Foreground(ColorDone)
	// Warning is for errors and destructive questions.
	Warning = lipgloss.NewStyle().Foreground(ColorWarning)
	// Cursor is a text field's cursor. Rows under a list cursor use
	// [Highlight] instead.
	Cursor = lipgloss.NewStyle().Reverse(true)
	// Divider is a line between a Table's cells.
	Divider = lipgloss.NewStyle().Foreground(ColorBorder)
)

// Match is style for letters a search matched, in text drawn in style:
// the accent colour. Text already in it, as the cell under a table's
// cursor is, has them underlined in it too: a colour of its own, as a row
// may be underlined in another (see [Underline]).
func Match(style lipgloss.Style) lipgloss.Style {
	if style.GetForeground() == ColorAccent {
		return style.Underline(true).UnderlineColor(ColorAccent)
	}
	return style.Foreground(ColorAccent)
}

// CurrentMatch is style for letters a search matched where the cursor is,
// when the search leaves what doesn't match in place and they must stand out
// from the other matches: dark on the accent colour.
func CurrentMatch(style lipgloss.Style) lipgloss.Style {
	return style.Foreground(ColorSelection).Background(ColorAccent)
}

// The look of the cell under a Table's cursor, inside a highlighted row,
// is here alone: [CursorCellText] for its text and [CursorCell] for the
// cell behind it.

// CursorCellText is style for text in the cell under a Table's cursor:
// bold and in the accent colour, whatever colour style has. The rest of
// style stays, such as a done title's strikethrough.
func CursorCellText(style lipgloss.Style) lipgloss.Style {
	return style.Foreground(ColorAccent).Bold(true)
}

// CursorCell fits s, one line of the cell under a Table's cursor (which
// may hold ANSI styles), to width cells and gives all of them a lighter
// background than [Highlight] gives the row around it. On 16-colour
// terminals, where the row is in reverse video, the cell is left out of
// it, so that it stands out even without colours.
func CursorCell(s string, width int) string {
	if basicColor.Load() {
		return paint(s, width, "\x1b[27m")
	}
	return paint(s, width, sgrColor(48, ColorBorder))
}

// CursorCellEdge is divider, next to the cell under a Table's cursor, as
// the half of it on the cell's side, in the cell's background: a line drawn
// in the middle would leave a gap between the two. before is set for the
// divider before the cell. On 16-colour terminals the line stays.
func CursorCellEdge(divider string, before bool) string {
	if basicColor.Load() {
		return divider
	}
	half := "▌"
	if before {
		half = "▐"
	}
	return lipgloss.NewStyle().Foreground(ColorBorder).Render(half)
}

// BodyMark follows a task's title in a Checklist or Table when the task
// has a body, drawn [Faint]. BodyMarkWidth is its width in cells.
const (
	BodyMark      = " ≡"
	BodyMarkWidth = 2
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
	return paint(s, width, selectionOn())
}

// Underline fits s (which may hold ANSI styles) to width cells and
// underlines all of them in the border colour, as [Highlight] paints.
// Terminals without coloured underlines underline in the text's colour.
func Underline(s string, width int) string {
	return paint(s, width, "\x1b[4m"+sgrColor(58, ColorBorder))
}

// Stripe fits s (which may hold ANSI styles) to width cells and shades
// all of them, as [Highlight] paints. On 16-colour terminals, where the
// shade would be lost, it only fits s.
func Stripe(s string, width int) string {
	if basicColor.Load() {
		return Fit(s, width)
	}
	return paint(s, width, sgrColor(48, ColorStripe))
}

// paint fits s to width cells and turns on the SGR sequence on across all
// of them, putting it back after every reset inside s.
func paint(s string, width int, on string) string {
	s = Fit(s, width)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+on)
	s = strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+on)
	return on + s + "\x1b[m"
}

// sgrColor is the SGR sequence setting colour c as a 24-bit colour: kind
// is 38 for text, 48 for background and 58 for underline.
func sgrColor(kind int, c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", kind, r>>8, g>>8, b>>8)
}

// selectionOn is the SGR sequence that turns the selection on.
func selectionOn() string {
	if basicColor.Load() {
		return "\x1b[7m"
	}
	return sgrColor(48, ColorSelection)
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
