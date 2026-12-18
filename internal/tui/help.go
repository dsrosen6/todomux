package tui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// help is the help overlay. It is drawn like an [overlay], but the root
// holds it apart from the overlay host, in front of any open overlay, so
// that help works there too. It lists the bindings reachable from the
// context stack that was focused when it opened, generated from the
// active keymap, so it is always accurate after remapping. It lays them out
// in as many columns as fit and scrolls what is still too tall.
type help struct {
	sections []helpSection
	// rows scroll when the content is taller than the box. Help has no
	// cursor: keys scroll it as the wheel does.
	rows widget.Viewport
	// box is where help was last drawn, for the mouse.
	box layout.Rect
}

// helpStack is the keymap context stack while help is open: rows scroll
// it, and global keys close it or quit.
var helpStack = []keymap.Context{keymap.List, keymap.Global}

// openHelp opens help for the context stack focused now.
func (m *Model) openHelp() {
	m.help = &help{sections: helpSections(m.env.Keymap, m.stack())}
}

// helpAction handles an action while help is open: help and cancel close
// it, quit quits, and rows scroll it. Other actions are ignored.
func (m *Model) helpAction(a keymap.Action, count int) tea.Cmd {
	switch a {
	case keymap.Help, keymap.Cancel:
		m.help = nil
	case keymap.Quit:
		return tea.Quit
	default:
		m.help.scroll(a, count)
	}
	return nil
}

// helpSection is one context's bindings.
type helpSection struct {
	title string
	// prefix is the key every entry starts with, written once in the
	// heading ("Canvas · ctrl+w, then") rather than on every line.
	prefix  string
	entries []helpEntry
}

// helpEntry is one action and the keys that trigger it.
type helpEntry struct {
	keys string // e.g. "d, delete"
	desc string
}

// contextTitles name contexts as help headings.
var contextTitles = map[keymap.Context]string{
	keymap.Editing:        "Editing",
	keymap.EditingLines:   "Editing lines of text",
	keymap.CommandPalette: "Command palette",
	keymap.Confirm:        "Confirm",
	keymap.SettingsMenu:   "Settings",
	keymap.ManagerList:    "Views and collections",
	keymap.CanvasList:     "Canvases",
	keymap.ViewForm:       "View settings",
	keymap.CollectionForm: "Collection settings",
	keymap.Picker:         "Options",
	keymap.TaskPage:       "Task page",
	keymap.Browser:        "Collection browser",
	keymap.Checklist:      "Checklist",
	keymap.Table:          "Table",
	keymap.Number:         "Number",
	keymap.ColumnResizing: "Resizing columns",
	keymap.List:           "Rows",
	keymap.Widget:         "Every view",
	keymap.Canvas:         "Canvas",
	keymap.Global:         "Everywhere",
}

// helpSections groups the bindings reachable from stack by context, most
// specific first, and within a context by action in help order. An
// action's keys are listed together. When several of a context's bindings
// start with the same key (the canvas prefix), they get a section of their
// own with that key written once in the heading.
func helpSections(k keymap.Keymap, stack []keymap.Context) []helpSection {
	order := keymap.Actions()
	effective := k.Effective(stack)
	var sections []helpSection
	for _, c := range stack {
		var bindings []keymap.Binding
		for _, b := range effective {
			if b.Context == c {
				bindings = append(bindings, b)
			}
		}
		slices.SortStableFunc(bindings, func(a, b keymap.Binding) int {
			return slices.Index(order, a.Action) - slices.Index(order, b.Action)
		})
		title := cmp.Or(contextTitles[c], string(c))
		prefix := commonPrefix(bindings)
		plain, prefixed := helpSection{title: title}, helpSection{title: title, prefix: prefix}
		for _, b := range bindings {
			if prefix != "" && len(b.Keys) > 1 && b.Keys[0] == prefix {
				prefixed.add(strings.Join(b.Keys[1:], " "), b.Action)
			} else {
				plain.add(b.Sequence(), b.Action)
			}
		}
		for _, s := range []helpSection{plain, prefixed} {
			if len(s.entries) > 0 {
				sections = append(sections, s)
			}
		}
	}
	return sections
}

// add lists keys for action, beside its other keys if it is already listed
// last.
func (s *helpSection) add(keys string, action keymap.Action) {
	desc := action.Description()
	if n := len(s.entries); n > 0 && s.entries[n-1].desc == desc {
		s.entries[n-1].keys += ", " + keys
		return
	}
	s.entries = append(s.entries, helpEntry{keys: keys, desc: desc})
}

// commonPrefix returns the first key that starts the most key sequences
// among bindings, if at least two do; otherwise "".
func commonPrefix(bindings []keymap.Binding) string {
	counts := map[string]int{}
	best := ""
	for _, b := range bindings {
		if len(b.Keys) < 2 {
			continue
		}
		first := b.Keys[0]
		counts[first]++
		if counts[first] > counts[best] {
			best = first
		}
	}
	if counts[best] < 2 {
		return ""
	}
	return best
}

// helpGap is the space between columns.
const helpGap = 2

var helpHeading = lipgloss.NewStyle().Bold(true)

// help implements [overlay] for drawing; it takes no commands, text or
// messages.
func (h *help) Init() tea.Cmd                             { return nil }
func (h *help) Contexts() []keymap.Context                { return helpStack[:1] }
func (h *help) Action(keymap.Action, int) (tea.Cmd, bool) { return nil, false }
func (h *help) Text(tea.KeyPressMsg) tea.Cmd              { return nil }
func (h *help) Update(tea.Msg) tea.Cmd                    { return nil }
func (h *help) Hints() []keymap.Action                    { return []keymap.Action{keymap.Cancel} }
func (h *help) Title() string                             { return "Help" }
func (h *help) lines() ([]string, map[int]bool)           { return helpLines(h.sections) }

// Scroll and ScrollTo implement [widget.Scroller].
func (h *help) Scroll() widget.Scroll { return h.rows.Scroll() }
func (h *help) ScrollTo(first int)    { h.rows.ScrollTo(first) }

// scroll moves the shown rows for a row action.
func (h *help) scroll(a keymap.Action, count int) {
	step := max(1, count)
	s := h.rows.Scroll()
	first := s.First
	switch a {
	case keymap.CursorDown:
		first += step
	case keymap.CursorUp:
		first -= step
	case keymap.CursorPageDown:
		first += max(1, s.Shown-1) * step
	case keymap.CursorPageUp:
		first -= max(1, s.Shown-1) * step
	case keymap.CursorTop:
		first = 0
	case keymap.CursorBottom:
		first = s.Total
	}
	h.rows.ScrollTo(first)
}

// BodyWidth implements [wideOverlay]: as wide as the columns help needs.
func (h *help) BodyWidth(maxWidth, maxHeight int) int {
	cols, colW := h.columns(maxWidth, maxHeight)
	return max(20, min(maxWidth, len(cols)*colW+(len(cols)-1)*helpGap))
}

// columns lays the content out in the fewest columns that fit in
// maxHeight lines, or failing that, the fewest rows; colW is each
// column's width.
func (h *help) columns(maxWidth, maxHeight int) (cols [][]string, colW int) {
	lines, heads := h.lines()
	for _, l := range lines {
		colW = max(colW, ansi.StringWidth(l))
	}
	colW = max(1, min(colW, maxWidth))
	cols = [][]string{lines}
	for n := 2; colRows(cols) > maxHeight && n*colW+(n-1)*helpGap <= maxWidth; n++ {
		if c := helpColumns(lines, heads, n); colRows(c) < colRows(cols) {
			cols = c
		}
	}
	return cols, colW
}

// View implements [overlay].
func (h *help) View(width, maxHeight int) string {
	cols, colW := h.columns(width, maxHeight)
	first := h.rows.Place(-1, colRows(cols), maxHeight, 0)
	shown := h.rows.Scroll().Shown
	body := make([]string, 0, shown)
	for r := first; r < first+shown; r++ {
		parts := make([]string, len(cols))
		for i, col := range cols {
			var l string
			if r < len(col) {
				l = col[r]
			}
			parts[i] = widget.Fit(l, colW)
		}
		body = append(body, strings.Join(parts, strings.Repeat(" ", helpGap)))
	}
	return strings.Join(body, "\n")
}

// helpLines renders the sections as lines: a heading, then one line per
// entry with the keys aligned, and a blank line between sections. heads
// marks the heading lines.
func helpLines(sections []helpSection) (lines []string, heads map[int]bool) {
	heads = map[int]bool{}
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		heading := s.title
		if s.prefix != "" {
			heading += " · " + s.prefix + ", then"
		}
		heads[len(lines)] = true
		lines = append(lines, helpHeading.Render(heading))
		keyW := 0
		for _, e := range s.entries {
			keyW = max(keyW, ansi.StringWidth(e.keys))
		}
		for _, e := range s.entries {
			lines = append(lines, "  "+widget.Fit(e.keys, keyW)+"  "+e.desc)
		}
	}
	return lines, heads
}

// helpColumns flows lines into at most n columns of about equal height,
// never ending a column with a heading or starting one with a blank line.
func helpColumns(lines []string, heads map[int]bool, n int) [][]string {
	for target := (len(lines) + n - 1) / n; ; target++ {
		if cols := flow(lines, heads, target); len(cols) <= n {
			return cols
		}
	}
}

// flow fills columns of up to target lines in order. A column that
// starts inside a section repeats its heading.
func flow(lines []string, heads map[int]bool, target int) [][]string {
	var cols [][]string
	var col []string
	heading := ""
	for i, l := range lines {
		if heads[i] {
			heading = l
		}
		if len(col) == 0 && l == "" {
			continue
		}
		full := len(col) >= target || (heads[i] && len(col)+1 >= target)
		if full && len(col) > 0 {
			cols = append(cols, col)
			col = nil
			if l == "" {
				continue
			}
			if !heads[i] {
				col = append(col, heading)
			}
		}
		col = append(col, l)
	}
	if len(col) > 0 {
		cols = append(cols, col)
	}
	return cols
}

// colRows is the height of the tallest column.
func colRows(cols [][]string) int {
	rows := 0
	for _, c := range cols {
		rows = max(rows, len(c))
	}
	return rows
}
