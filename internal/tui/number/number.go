// Package number is the Number view type: one figure for a view's tasks,
// computed by the service (a count, or the sum, average, minimum or
// maximum of a Number column), with an optional title, prefix and suffix.
// It is drawn in big block digits when the widget has room and the
// number style allows, otherwise as plain bold text. Number widgets are
// read-only.
package number

import (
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
func (m *Model) Click(int, int) tea.Cmd { return nil }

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
	big, ok := bigText(s.Prefix, value, s.Suffix)
	if m.env.NumberStyle != widget.NumberPlain && ok && ansi.StringWidth(big[0]) <= width && len(big) <= height {
		for _, l := range big {
			lines = append(lines, widget.Bold.Render(center(l, width)))
		}
	} else {
		lines = []string{widget.Bold.Render(center(s.Prefix+value+s.Suffix, width))}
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

// glyphs is the block-digit font: every character Format produces, each
// three rows tall.
var glyphs = map[rune][3]string{
	'0': {"┏━┓", "┃ ┃", "┗━┛"},
	'1': {" ┓ ", " ┃ ", " ┻ "},
	'2': {"┏━┓", "┏━┛", "┗━━"},
	'3': {"┏━┓", " ━┫", "┗━┛"},
	'4': {"╻ ╻", "┗━┫", "  ╹"},
	'5': {"┏━━", "┗━┓", "┗━┛"},
	'6': {"┏━━", "┣━┓", "┗━┛"},
	'7': {"━━┓", "  ┃", "  ╹"},
	'8': {"┏━┓", "┣━┫", "┗━┛"},
	'9': {"┏━┓", "┗━┫", "┗━┛"},
	'.': {" ", " ", "╸"},
	'-': {"  ", "╺╸", "  "},
	'–': {"   ", "╺━╸", "   "},
}

// bigText draws value in block digits, with the prefix and suffix as
// plain text on the middle row. ok is false when value has a character
// the font lacks.
func bigText(prefix, value, suffix string) (rows [3]string, ok bool) {
	var digits [3][]string
	for _, r := range value {
		g, ok := glyphs[r]
		if !ok {
			return rows, false
		}
		for i := range 3 {
			digits[i] = append(digits[i], g[i])
		}
	}
	pad := func(s string) string { return strings.Repeat(" ", ansi.StringWidth(s)) }
	for i := range 3 {
		before, after := pad(prefix), pad(suffix)
		if i == 1 {
			before, after = prefix, suffix
		}
		rows[i] = before + strings.Join(digits[i], " ") + after
	}
	return rows, true
}
