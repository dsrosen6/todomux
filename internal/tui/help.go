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
// in columns across the screen (see [help.layout]), each with its
// descriptions lined up, and scrolls what is still too tall.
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
	keymap.ManagerList:    "Collections",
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

// helpGap is the space between columns; helpWideGap is used instead
// when it fits. helpMaxColumns is the most columns help lays out.
const (
	helpGap        = 2
	helpWideGap    = 4
	helpMaxColumns = 4
)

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
	return max(20, min(maxWidth, h.layout(maxWidth, maxHeight).width()))
}

// helpLayout is help's content laid out in columns: each column's lines,
// and the space between columns.
type helpLayout struct {
	cols [][]string
	gap  int
}

// width is the layout's width: its columns' and the gaps between them.
func (l helpLayout) width() int {
	w := l.gap * (len(l.cols) - 1)
	for _, c := range l.cols {
		w += colWidth(c)
	}
	return w
}

// layout lays the content out in columns across maxWidth: as many as fit
// side by side, up to [helpMaxColumns], while more of them make help
// shorter and it is still taller than half of maxHeight; so a wide screen
// shows more at once, and a short list stays in one column.
func (h *help) layout(maxWidth, maxHeight int) helpLayout {
	lines := helpLines(h.sections)
	best := helpLayout{cols: [][]string{renderHelpColumn(lines)}}
	for n := 2; n <= helpMaxColumns && colRows(best.cols) > maxHeight/2; n++ {
		l, ok := helpColumns(lines, n, maxWidth)
		if !ok || colRows(l.cols) >= colRows(best.cols) {
			break
		}
		best = l
	}
	return best
}

// View implements [overlay].
func (h *help) View(width, maxHeight int) string {
	l := h.layout(width, maxHeight)
	first := h.rows.Place(-1, colRows(l.cols), maxHeight, 0)
	shown := h.rows.Scroll().Shown
	widths := make([]int, len(l.cols))
	for i, c := range l.cols {
		widths[i] = colWidth(c)
	}
	body := make([]string, 0, shown)
	for r := first; r < first+shown; r++ {
		parts := make([]string, len(l.cols))
		for i, col := range l.cols {
			var line string
			if r < len(col) {
				line = col[r]
			}
			parts[i] = widget.Fit(line, widths[i])
		}
		body = append(body, widget.Fit(strings.Join(parts, strings.Repeat(" ", l.gap)), width))
	}
	return strings.Join(body, "\n")
}

// helpLine is one line of help: a section's heading, an entry, or the
// blank line between sections.
type helpLine struct {
	heading string
	entry   *helpEntry
}

// blank reports whether l is the blank line between sections.
func (l helpLine) blank() bool { return l.heading == "" && l.entry == nil }

// helpLines lists the sections as lines: a heading, then one line per
// entry, and a blank line between sections.
func helpLines(sections []helpSection) []helpLine {
	var lines []helpLine
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, helpLine{})
		}
		heading := s.title
		if s.prefix != "" {
			heading += " · " + s.prefix + ", then"
		}
		lines = append(lines, helpLine{heading: heading})
		for _, e := range s.entries {
			lines = append(lines, helpLine{entry: &e})
		}
	}
	return lines
}

// renderHelpColumn draws one column of help. Every entry's keys start in
// one column and its description in another, across all the column's
// sections.
func renderHelpColumn(lines []helpLine) []string {
	keyW := 0
	for _, l := range lines {
		if l.entry != nil {
			keyW = max(keyW, ansi.StringWidth(l.entry.keys))
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		switch {
		case l.entry != nil:
			out[i] = "  " + widget.Fit(l.entry.keys, keyW) + "  " + l.entry.desc
		case l.heading != "":
			out[i] = helpHeading.Render(l.heading)
		}
	}
	return out
}

// helpColumns flows lines into n columns of about equal height that fit
// in maxWidth together, never ending a column with a heading or starting
// one with a blank line. Where a column breaks changes how wide it is, so
// it tries taller columns until n fit, reporting false when they don't.
func helpColumns(lines []helpLine, n, maxWidth int) (helpLayout, bool) {
	for target := (len(lines) + n - 1) / n; ; target++ {
		flowed := flow(lines, target)
		if len(flowed) < n {
			return helpLayout{}, false
		}
		if len(flowed) > n {
			continue
		}
		l := helpLayout{gap: helpWideGap}
		for _, c := range flowed {
			l.cols = append(l.cols, renderHelpColumn(c))
		}
		if l.width() > maxWidth {
			l.gap = helpGap
		}
		if l.width() <= maxWidth {
			return l, true
		}
	}
}

// flow fills columns of up to target lines in order, or one more to keep
// a section's last entry with the rest. A column that starts inside a
// section repeats its heading.
func flow(lines []helpLine, target int) [][]helpLine {
	var cols [][]helpLine
	var col []helpLine
	var heading helpLine
	for i, l := range lines {
		head := l.heading != ""
		if head {
			heading = l
		}
		if len(col) == 0 && l.blank() {
			continue
		}
		full := len(col) >= target || (head && len(col)+1 >= target)
		if last := i+1 == len(lines) || lines[i+1].blank(); l.entry != nil && last && len(col) == target {
			full = false // a section's last entry stays with it, one line over
		}
		if full && len(col) > 0 {
			cols = append(cols, col)
			col = nil
			if l.blank() {
				continue
			}
			if !head {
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

// colWidth is the width of a column's widest line.
func colWidth(col []string) int {
	w := 0
	for _, l := range col {
		w = max(w, ansi.StringWidth(l))
	}
	return w
}

// colRows is the height of the tallest column.
func colRows[T any](cols [][]T) int {
	rows := 0
	for _, c := range cols {
		rows = max(rows, len(c))
	}
	return rows
}
