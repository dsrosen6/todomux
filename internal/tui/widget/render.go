package widget

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/theme"
)

// Styles are what the app is drawn in, made from one theme's colors.
type Styles struct {
	// Primary is text in the theme's text color: what has no other style,
	// or must stand out among faint text. [PaintText] gives it to the
	// app's unstyled text.
	Primary lipgloss.Style
	// Faint is secondary text: details, notes, empty states.
	Faint lipgloss.Style
	// Fainter is tertiary text, such as separators.
	Fainter lipgloss.Style
	// Done is a done task's title.
	Done lipgloss.Style
	// Accent marks keys and what is active.
	Accent lipgloss.Style
	// Good is for good news, such as being connected, and ticked boxes.
	Good lipgloss.Style
	// Warning is for errors and destructive questions.
	Warning lipgloss.Style
	// Divider is a line between a Table's cells, or a frame.
	Divider lipgloss.Style
	// CellDivider is Divider beside the cell under a Table's cursor.
	CellDivider lipgloss.Style

	theme theme.Theme
}

// StylesOf returns the styles for t, for what isn't drawn in the app's own
// theme (see [SetTheme]).
func StylesOf(t theme.Theme) *Styles {
	in := func(c color.Color) lipgloss.Style {
		if c == nil {
			return lipgloss.NewStyle()
		}
		return lipgloss.NewStyle().Foreground(c)
	}
	beside := t.Border
	if hardToTell(t.Border, t.Cell) {
		beside = t.Faint
	}
	return &Styles{
		Primary: in(t.Text),
		Faint:   in(t.Muted),
		Fainter: in(t.Faint),
		Done:    in(t.Faint).Strikethrough(true),
		Accent:  in(t.Accent),
		Good:    in(t.Done),
		Warning: in(t.Warning),
		Divider: in(t.Border),

		CellDivider: in(beside),
		theme:       t,
	}
}

// hardToTell reports whether a line in color a would be lost on a background
// of color b.
func hardToTell(a, b color.Color) bool {
	if a == nil || b == nil {
		return false
	}
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	near := func(x, y uint32) bool { return max(x, y)-min(x, y) < 0x2000 }
	return near(ar, br) && near(ag, bg) && near(ab, bb)
}

// current is what the app is drawn in. It is a pointer swapped whole, so
// that drawing in one goroutine and changing the theme in another, as tests
// may, is no race.
var current atomic.Pointer[Styles]

func init() { SetTheme(theme.Choice{}.Theme(false)) }

// SetTheme has everything drawn from now on in t. The app sets it each time
// it draws.
func SetTheme(t theme.Theme) {
	if in256.Load() {
		t = t.In256()
	}
	if s := current.Load(); s == nil || s.theme != t {
		current.Store(StylesOf(t))
	}
}

// A Look is one of the app's styles, in whatever theme is in use when it
// renders, so that a variable holding one follows a change of theme. Don't
// keep its Style.
type Look func(*Styles) lipgloss.Style

// Style returns the look as it is now.
func (l Look) Style() lipgloss.Style { return l(current.Load()) }

// Render renders s in the look as it is now.
func (l Look) Render(s string) string { return l.Style().Render(s) }

// Bold is the look in bold.
func (l Look) Bold() Look {
	return func(s *Styles) lipgloss.Style { return l(s).Bold(true) }
}

// Option is text in the theme's shade of an option's color, as labels of
// options and statuses are drawn, or plain for [todo.ColorNone].
func (s *Styles) Option(c todo.Color) lipgloss.Style {
	fg := s.theme.Option(string(c))
	if fg == nil {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(fg)
}

// OptionLook is [Styles.Option] as a [Look].
func OptionLook(c todo.Color) Look {
	return func(s *Styles) lipgloss.Style { return s.Option(c) }
}

// OptionStyle is [Styles.Option] as it is now.
func OptionStyle(c todo.Color) lipgloss.Style { return OptionLook(c).Style() }

// OptionLabel is o's label in its color.
func OptionLabel(o todo.Option) string { return OptionLook(o.Color).Render(o.Label) }

// Looks shared by widget bodies, overlays and the chrome: see [Styles].
// Golden snapshots strip them.
var (
	Primary Look = func(s *Styles) lipgloss.Style { return s.Primary }
	Faint   Look = func(s *Styles) lipgloss.Style { return s.Faint }
	Fainter Look = func(s *Styles) lipgloss.Style { return s.Fainter }
	Done    Look = func(s *Styles) lipgloss.Style { return s.Done }
	Accent  Look = func(s *Styles) lipgloss.Style { return s.Accent }
	Good    Look = func(s *Styles) lipgloss.Style { return s.Good }
	Warning Look = func(s *Styles) lipgloss.Style { return s.Warning }
	Divider Look = func(s *Styles) lipgloss.Style { return s.Divider }

	CellDivider Look = func(s *Styles) lipgloss.Style { return s.CellDivider }
)

// Styles without a color, the same in every theme.
var (
	Bold = lipgloss.NewStyle().Bold(true)
	// Cursor is a text field's cursor. Rows under a list cursor use
	// [Highlight] instead.
	Cursor = lipgloss.NewStyle().Reverse(true)
	// BarCursor marks the cell a text field's cursor is a bar before, for
	// [TakeBar]. Nothing else in the app blinks, and neither does this: it
	// never reaches the terminal.
	BarCursor = lipgloss.NewStyle().Blink(true)
)

// TakeBar finds the cell on c drawn in [BarCursor] and takes the mark off it.
// ok is false when there is none.
func TakeBar(c *lipgloss.Canvas) (x, y int, ok bool) {
	for cy := range c.Height() {
		for cx := range c.Width() {
			if cell := c.CellAt(cx, cy); cell != nil && cell.Style.Attrs&uv.AttrBlink != 0 {
				cell.Style.Attrs &^= uv.AttrBlink
				if !ok {
					x, y, ok = cx, cy, true
				}
			}
		}
	}
	return x, y, ok
}

// TextColor is the theme's text color, nil for the terminal's own.
func TextColor() color.Color { return current.Load().theme.Text }

// PaintText gives the theme's text color to everything on c without a color
// of its own. Blank cells are left alone, so that Bubble Tea can still clear
// them in one go, but for single ones between words.
func PaintText(c *lipgloss.Canvas) {
	text := current.Load().theme.Text
	if text == nil {
		return
	}
	// blank reports whether the text color wouldn't show at (x, y): there
	// is a space, not underlined or in reverse video, or no cell at all.
	blank := func(x, y int) bool {
		cell := c.CellAt(x, y)
		return cell == nil || cell.Content == " " && cell.Style.Attrs == 0 && cell.Style.Underline == 0
	}
	for y := range c.Height() {
		for x := range c.Width() {
			cell := c.CellAt(x, y)
			if cell.Width == 0 || cell.Style.Fg != nil { // 0 is the rest of a wide character
				continue
			}
			if blank(x, y) && (blank(x-1, y) || blank(x+1, y)) {
				continue
			}
			cell.Style.Fg = text
		}
	}
}

// Match is style for letters a search matched, in text drawn in style:
// the accent color. Text already in it, as the cell under a table's
// cursor is, has them underlined in it too: a color of its own, as a row
// may be underlined in another (see [Underline]). What counts is how it
// looks, so that they show too where the user gave two things one color.
func Match(style lipgloss.Style) lipgloss.Style {
	t := current.Load().theme
	fg := style.GetForeground()
	if fg == (lipgloss.NoColor{}) {
		fg = t.Text // which PaintText gives it
	}
	if sameColor(fg, t.Accent) {
		return style.Underline(true).UnderlineColor(t.Accent)
	}
	return style.Foreground(t.Accent)
}

// LabelMatch is [Match] in an option's label of color c. The accent color
// is close to one or another of those in most themes, and the same as blue in
// some, so there a match is always underlined in it too.
func LabelMatch(c todo.Color) lipgloss.Style {
	style := OptionStyle(c)
	if c == todo.ColorNone {
		return Match(style)
	}
	accent := current.Load().theme.Accent
	return style.Foreground(accent).Underline(true).UnderlineColor(accent)
}

// sameColor reports whether a and b look the same. What the terminal's
// first 16 colors look like is its own business, so one of those is only
// the same as itself.
func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return false
	}
	_, basicA := a.(ansi.BasicColor)
	_, basicB := b.(ansi.BasicColor)
	if basicA || basicB {
		return a == b
	}
	return sgrColor(38, trueColor(a)) == sgrColor(38, trueColor(b))
}

// trueColor is c as a 24-bit color.
func trueColor(c color.Color) color.Color { return color.RGBAModel.Convert(c) }

// CurrentMatch is style for letters a search matched where the cursor is,
// when the search leaves what doesn't match in place and they must stand out
// from the other matches: the selection's color on the accent color.
func CurrentMatch(style lipgloss.Style) lipgloss.Style {
	t := current.Load().theme
	if t.Selection == nil {
		return style.Foreground(t.Accent).Reverse(true)
	}
	return style.Foreground(t.Selection).Background(t.Accent)
}

// The look of the cell under a Table's cursor, inside a highlighted row,
// is here alone: [CursorCellText] for its text and [CursorCell] for the
// cell behind it.

// CursorCellText is style for text in the cell under a Table's cursor:
// bold and in the accent color, whatever color style has. The rest of
// style stays, such as a done title's strikethrough.
func CursorCellText(style lipgloss.Style) lipgloss.Style {
	return style.Foreground(current.Load().theme.Accent).Bold(true)
}

// CursorCell fits s, one line of the cell under a Table's cursor (which
// may hold ANSI styles), to width cells and gives all of them a lighter
// background than [Highlight] gives the row around it. Where the row is in
// reverse video, the cell is left out of it, so that it stands out even
// without colors.
func CursorCell(s string, width int) string {
	cell := current.Load().theme.Cell
	if basicColor.Load() || cell == nil {
		return paint(s, width, cellOn)
	}
	return paint(s, width, sgrColor(48, cell))
}

// BodyMark follows a task's title in a Checklist or Table when the task
// has a body, drawn [Faint]. BodyMarkWidth is its width in cells.
const (
	BodyMark      = " ≡"
	BodyMarkWidth = 2
)

// basicColor is set on terminals with 16 colors or fewer, where the
// selection background would downsample to the terminal's own background.
var basicColor atomic.Bool

// in256 is set on terminals with 256 colors, where [SetTheme] takes the
// theme's backgrounds from those colors itself ([theme.Theme.In256]).
var in256 atomic.Bool

// SetColorProfile tells the renderer the terminal's color profile, which
// Bubble Tea reports at startup. On 16-color terminals [Highlight] uses
// reverse video instead of the selection background, in every theme, and
// with 256 colors the backgrounds are the nearest of those.
func SetColorProfile(p colorprofile.Profile) {
	basicColor.Store(p < colorprofile.ANSI256)
	in256.Store(p == colorprofile.ANSI256)
}

// Highlight fits s (which may hold ANSI styles) to width cells and paints
// the selection background across all of them, or reverse video in a theme
// without one. It is put back after every reset inside s, so inner styles
// don't cut it short.
func Highlight(s string, width int) string {
	on := selectionOn()
	if on == reverseOn {
		s = plain(s)
	}
	return paint(s, width, on)
}

// ListRow draws one row of a list in a window, width cells wide: text after
// two cells, which on the cursor's row are "› ", and that row highlighted.
func ListRow(text string, cursor bool, width int) string {
	if cursor {
		return Highlight("› "+text, width)
	}
	return Fit("  "+text, width)
}

// reverseOn turns on reverse video, the selection where there is no
// selection background. cellOn is where [CursorCell] turns it back off.
const (
	reverseOn = "\x1b[7m"
	cellOn    = "\x1b[27;49m"
)

// plain takes the colors out of s, a line about to be put in reverse video,
// so that it is one even bar: in reverse video each color would be a block
// of its own. The accent color stays, as it marks what a search matched.
// The cell under a Table's cursor keeps all of its colors, as it is left
// out of the reverse video. It runs from cellOn to the first reset after
// it that cellOn doesn't follow.
func plain(s string) string {
	accent := colorKey(strings.Split(strings.TrimSuffix(strings.TrimPrefix(sgrColor(38, current.Load().theme.Accent), "\x1b["), "m"), ";"))
	var b strings.Builder
	inCell := false
	for s != "" {
		i := strings.Index(s, "\x1b[")
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		s = s[i:]
		end := strings.IndexFunc(s[2:], func(r rune) bool { return r < '0' || r > ';' })
		if end < 0 || s[2+end] != 'm' {
			b.WriteString(s[:2])
			s = s[2:]
			continue
		}
		seq, params := s[:3+end], s[2:2+end]
		s = s[3+end:]
		switch {
		case seq == cellOn:
			inCell = true
		case params == "" || params == "0":
			inCell = inCell && strings.HasPrefix(s, cellOn)
		}
		if inCell {
			b.WriteString(seq)
		} else if kept := uncolored(params, accent); kept != "" || params == "" {
			b.WriteString("\x1b[" + kept + "m")
		}
	}
	return b.String()
}

// uncolored is the SGR parameters params without those setting the text
// or background color, but for text in the color whose [colorKey] is
// accent. Underline colors stay.
func uncolored(params, accent string) string {
	ps := strings.Split(params, ";")
	var kept []string
	for i := 0; i < len(ps); {
		n, _ := strconv.Atoi(ps[i])
		span := 1 // the parameters of this one setting
		if (n == 38 || n == 48 || n == 58) && i+1 < len(ps) {
			span = map[string]int{"5": 3, "2": 5}[ps[i+1]]
			span = max(1, min(span, len(ps)-i))
		}
		one := ps[i : i+span]
		switch {
		case (n >= 30 && n <= 38 || n >= 90 && n <= 97) && colorKey(one) == accent:
			kept = append(kept, one...)
		case n >= 30 && n <= 49, n >= 90 && n <= 97, n >= 100 && n <= 107:
		default:
			kept = append(kept, one...)
		}
		i += span
	}
	return strings.Join(kept, ";")
}

// colorKey names the text color that the SGR parameters of one setting
// give, the same however it is written: "" if they give none.
func colorKey(ps []string) string {
	n, _ := strconv.Atoi(ps[0])
	switch {
	case n >= 30 && n <= 37:
		return strconv.Itoa(n - 30)
	case n >= 90 && n <= 97:
		return strconv.Itoa(n - 90 + 8)
	case n == 38 && len(ps) == 3 && ps[1] == "5":
		return ps[2]
	case n == 38 && len(ps) == 5 && ps[1] == "2":
		return strings.Join(ps[2:], ",")
	}
	return ""
}

// Underline fits s (which may hold ANSI styles) to width cells and
// underlines all of them in the border color, as [Highlight] paints.
// Terminals without colored underlines underline in the text's color.
func Underline(s string, width int) string {
	return paint(s, width, "\x1b[4m"+sgrColor(58, current.Load().theme.Border))
}

// Stripe fits s (which may hold ANSI styles) to width cells and shades
// all of them, as [Highlight] paints. On 16-color terminals, where the
// shade would be lost, and in a theme without one it only fits s.
func Stripe(s string, width int) string {
	stripe := current.Load().theme.Stripe
	if basicColor.Load() || stripe == nil {
		return Fit(s, width)
	}
	return paint(s, width, sgrColor(48, stripe))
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

// sgrColor is the SGR sequence setting color c, as one of the terminal's own
// colors if it is one and else as a 24-bit color: kind is 38 for text, 48
// for background and 58 for underline.
func sgrColor(kind int, c color.Color) string {
	switch c := c.(type) {
	case ansi.BasicColor:
		return fmt.Sprintf("\x1b[%d;5;%dm", kind, c)
	case ansi.IndexedColor:
		return fmt.Sprintf("\x1b[%d;5;%dm", kind, c)
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", kind, r>>8, g>>8, b>>8)
}

// PaintRunes renders line in runs of one look each: kind says which that of
// the runes from to to (exclusive) is, and style what it looks like. It is
// asked about one character at a time, so that one made of several runes is
// never split.
func PaintRunes[K comparable](line string, kind func(from, to int) K, style func(K) lipgloss.Style) string {
	var b, run strings.Builder
	var on K
	flush := func() {
		if run.Len() > 0 {
			b.WriteString(style(on).Render(run.String()))
			run.Reset()
		}
	}
	i := 0
	for rest := line; rest != ""; {
		c, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		if c == "" {
			c = rest
		}
		rest = rest[len(c):]
		from := i
		i += utf8.RuneCountInString(c)
		if k := kind(from, i); k != on {
			flush()
			on = k
		}
		run.WriteString(c)
	}
	flush()
	return b.String()
}

// selectionOn is the SGR sequence that turns the selection on.
func selectionOn() string {
	selection := current.Load().theme.Selection
	if basicColor.Load() || selection == nil {
		return reverseOn
	}
	return sgrColor(48, selection)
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
