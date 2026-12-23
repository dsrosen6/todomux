// Package number is the Number view type: one figure for a view's tasks,
// computed by the service (a count, or the sum, average, minimum or
// maximum of a Number column), with an optional title, prefix and suffix.
// It is drawn as the view's style says, or else the number_style setting:
// in solid or thin big digits, in the larger of two sizes the widget has
// room for, or as plain bold text, as it is when neither size fits.
// Number widgets are read-only.
package number

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// contexts is the widget's keymap stack above Canvas and Global.
var contexts = []keymap.Context{keymap.Number, keymap.Widget}

// noValue is shown for an average, minimum or maximum of no values.
const noValue = "–"

// Model is a Number widget. It implements [widget.Widget].
type Model struct {
	env    widget.Env
	view   todo.View
	result todo.ViewResult
	loaded bool
}

// New returns a Number widget for v. It loads in Init.
func New(env widget.Env, v todo.View) *Model {
	return &Model{env: env, view: v}
}

// Reconfigure implements [widget.Reconfigurer].
func (m *Model) Reconfigure(env widget.Env) { m.env = env }

// Init implements [widget.Widget].
func (m *Model) Init() tea.Cmd { return m.env.Query(m.view.ID) }

// Contexts implements [widget.Widget].
func (m *Model) Contexts() []keymap.Context { return contexts }

// Action implements [widget.Widget]. A Number widget takes no actions of
// its own.
func (m *Model) Action(keymap.Action, int) (tea.Cmd, bool) { return nil, false }

// Text implements [widget.Widget].
func (m *Model) Text(tea.KeyPressMsg) tea.Cmd { return nil }

// Click implements [widget.Widget].
func (m *Model) Click(int, int) (tea.Cmd, keymap.Action) { return nil, "" }

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case widget.ResultMsg:
		if msg.Result.View.ID == m.view.ID {
			m.result, m.view, m.loaded = msg.Result, msg.Result.View, true
		}
	case todo.Event:
		if msg.Affects(m.view) {
			return m.env.Query(m.view.ID)
		}
	}
	return nil
}

// Title implements [widget.Widget]: the detail says what is counted, such
// as "Sum of Est".
func (m *Model) Title() widget.Title {
	t := widget.Title{Name: m.view.Name}
	if m.loaded {
		t.Detail = m.describe()
	}
	return t
}

// describe names the aggregate and its column.
func (m *Model) describe() string {
	s := m.view.Number
	if !s.Aggregate.NeedsColumn() {
		return s.Aggregate.String()
	}
	for _, c := range m.result.Columns {
		if c.Type == todo.TypeNumber && c.ID == s.Column {
			return s.Aggregate.String() + " of " + c.Name
		}
	}
	return s.Aggregate.String()
}

// Hints implements [widget.Widget]: a Number is changed in View settings.
func (m *Model) Hints() []keymap.Action {
	return []keymap.Action{keymap.ViewSettings, keymap.CollectionSettings}
}

// View implements [widget.Widget]. The number sits in the middle of the
// body, with its title above it when there is room.
func (m *Model) View(width, height int, _ bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	s := m.view.Number
	value := Format(m.result.Number)
	var lines []string
	style := cmp.Or(s.Style, m.env.NumberStyle, todo.NumberSolid)
	if style != todo.NumberPlain {
		room := height
		if s.Title != "" {
			room-- // a smaller number with its title beats a larger one without
		}
		lines = bigText(style, s.Prefix, value, s.Suffix, width, room)
		if lines == nil {
			lines = bigText(style, s.Prefix, value, s.Suffix, width, height)
		}
	}
	if lines == nil {
		lines = []string{Text(s, m.result.Number)}
	}
	for i, l := range lines {
		lines[i] = widget.Bold.Render(center(l, width))
	}
	if s.Title != "" {
		title := widget.Faint.Render(center(s.Title, width))
		switch {
		case len(lines)+2 <= height:
			lines = append([]string{title, ""}, lines...)
		case len(lines)+1 <= height:
			lines = append([]string{title}, lines...)
		}
	}
	top := max(0, (height-len(lines))/2)
	return widget.Block(append(make([]string, top), lines...), width, height)
}

// center centers s in width cells, or truncates it to fit.
func center(s string, width int) string {
	if ansi.StringWidth(s) > width {
		return widget.Fit(s, width)
	}
	return widget.Center(s, width)
}

// Text is a Number view's number n as plain text: between the prefix and
// suffix of s, the view's settings.
func Text(s todo.NumberSettings, n *float64) string {
	return s.Prefix + Format(n) + s.Suffix
}

// Format shows a number with at most two decimal places and no trailing
// zeros, or "–" for no value.
func Format(n *float64) string {
	if n == nil {
		return noValue
	}
	v := math.Round(*n*100) / 100
	if v == 0 {
		v = 0 // no "-0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// glyphs is the font: every character Format produces, as five rows of
// pixels, # for a filled one. Every style and size is drawn from it.
var glyphs = map[rune][5]string{
	'0': {"###", "# #", "# #", "# #", "###"},
	'1': {"## ", " # ", " # ", " # ", "###"},
	'2': {"###", "  #", "###", "#  ", "###"},
	'3': {"###", "  #", "###", "  #", "###"},
	'4': {"# #", "# #", "###", "  #", "  #"},
	'5': {"###", "#  ", "###", "  #", "###"},
	'6': {"###", "#  ", "###", "# #", "###"},
	'7': {"###", "  #", "  #", "  #", "  #"},
	'8': {"###", "# #", "###", "# #", "###"},
	'9': {"###", "# #", "###", "  #", "###"},
	'.': {" ", " ", " ", " ", "#"},
	'-': {"  ", "  ", "##", "  ", "  "},
	'–': {"   ", "   ", "###", "   ", "   "},
}

// A size is one way to draw glyphs, all the same height, gap cells apart.
type size struct {
	draw func([5]string) []string
	gap  int
}

// sizes are each number style's sizes, largest first.
var sizes = map[todo.NumberStyle][]size{
	todo.NumberSolid: {{solidLarge, 2}, {solidSmall, 1}},
	todo.NumberThin:  {{thinLarge, 2}, {thinSmall, 1}},
}

// bigText draws value in style's digits, with the prefix and suffix as
// plain text on the middle row, in the largest size that fits width ×
// height cells. It is nil when none does, or when value has a character
// the font lacks.
func bigText(style todo.NumberStyle, prefix, value, suffix string, width, height int) []string {
	for _, sz := range sizes[style] {
		rows := sz.text(prefix, value, suffix)
		if rows != nil && len(rows) <= height && ansi.StringWidth(rows[0]) <= width {
			return rows
		}
	}
	return nil
}

// text sets value between the prefix and suffix. It is nil when the font
// lacks a character.
func (sz size) text(prefix, value, suffix string) []string {
	var rows []string
	for _, r := range value {
		g, ok := glyphs[r]
		if !ok {
			return nil
		}
		drawn := sz.draw(g)
		if rows == nil {
			rows = drawn
			continue
		}
		for y := range rows {
			rows[y] += strings.Repeat(" ", sz.gap) + drawn[y]
		}
	}
	for y := range rows {
		before, after := prefix, suffix
		if y != len(rows)/2 {
			before = strings.Repeat(" ", ansi.StringWidth(prefix))
			after = strings.Repeat(" ", ansi.StringWidth(suffix))
		}
		rows[y] = before + rows[y] + after
	}
	return rows
}

// filled reports whether g has a filled pixel at column x of row y.
func filled(g [5]string, x, y int) bool {
	return y >= 0 && y < len(g) && x >= 0 && x < len(g[y]) && g[y][x] == '#'
}

// solidLarge draws a glyph five rows tall, each pixel two cells wide.
func solidLarge(g [5]string) []string {
	rows := make([]string, len(g))
	for y, row := range g {
		rows[y] = strings.NewReplacer("#", "██", " ", "  ").Replace(row)
	}
	return rows
}

// solidSmall draws a glyph three rows tall, each pixel half a cell.
func solidSmall(g [5]string) []string {
	blocks := map[[2]bool]string{{true, true}: "█", {true, false}: "▀", {false, true}: "▄", {}: " "}
	var rows []string
	for y := 0; y < len(g); y += 2 {
		row := ""
		for x := range g[y] {
			row += blocks[[2]bool{filled(g, x, y), filled(g, x, y+1)}]
		}
		rows = append(rows, row)
	}
	return rows
}

// thinLarge draws a glyph as lines, five rows tall and with a cell
// between pixels.
func thinLarge(g [5]string) []string {
	rows := make([]string, len(g))
	for y, row := range g {
		for x := range row {
			if x > 0 {
				between := " "
				if filled(g, x-1, y) && filled(g, x, y) {
					between = "─"
				}
				rows[y] += between
			}
			rows[y] += line(g, x, y)
		}
	}
	return rows
}

// thinSmall draws a glyph as lines, three rows tall: the rows between
// are only what joins those above and below.
func thinSmall(g [5]string) []string {
	var rows []string
	for y := 0; y < len(g); y += 2 {
		row := ""
		for x := range g[y] {
			row += line(g, x, y)
		}
		rows = append(rows, row)
	}
	return rows
}

// lines are the line characters by which neighbours they join: left,
// right, up and down.
var lines = map[[4]bool]string{
	{}:                          "•",
	{true, false, false, false}: "╴",
	{false, true, false, false}: "╶",
	{false, false, true, false}: "╵",
	{false, false, false, true}: "╷",
	{true, true, false, false}:  "─",
	{false, false, true, true}:  "│",
	{false, true, false, true}:  "╭",
	{true, false, false, true}:  "╮",
	{false, true, true, false}:  "╰",
	{true, false, true, false}:  "╯",
	{false, true, true, true}:   "├",
	{true, false, true, true}:   "┤",
	{true, true, false, true}:   "┬",
	{true, true, true, false}:   "┴",
	{true, true, true, true}:    "┼",
}

// line is the character joining the pixel at column x of row y to its
// filled neighbours, or a space for an empty one.
func line(g [5]string, x, y int) string {
	if !filled(g, x, y) {
		return " "
	}
	return lines[[4]bool{filled(g, x-1, y), filled(g, x+1, y), filled(g, x, y-1), filled(g, x, y+1)}]
}
