package tui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// help is the help overlay. It is drawn like an [overlay], but the root
// holds it apart from the overlay host, in front of any open overlay, so
// that help works there too. It lists the bindings reachable from the
// context stack that was focused when it opened, generated from the
// active keymap, so it is always accurate after remapping. It lays them out
// in columns across the screen (see [help.layout]), each with its
// descriptions lined up, and scrolls what is still too tall. `/` searches
// it as the command palette does: only the bindings whose description,
// keys and section heading hold every word typed stay listed, best
// matches first.
type help struct {
	sections []helpSection
	// of is the context stack it is about.
	of []keymap.Context
	// searchKey is the key that searches it.
	searchKey string
	// search is the search field. Which bindings it leaves is help's own
	// business (see [help.shown]).
	search search.List
	// rows scroll when the content is taller than the box. Help has no
	// cursor: keys scroll it as the wheel does.
	rows widget.Viewport
	// box is where help was last drawn, for the mouse.
	box layout.Rect
}

// helpStack is the keymap context stack while help is open: `/`
// searches it, rows scroll it, and global keys close it. While the
// search is typed into, up and down still scroll, and other keys are text.
var (
	helpStack       = []keymap.Context{keymap.HelpPage, keymap.List, keymap.Global}
	helpTypingStack = []keymap.Context{keymap.Searching}
)

// stack is help's keymap context stack.
func (h *help) stack() []keymap.Context {
	if h.search.Typing() {
		return helpTypingStack
	}
	return helpStack
}

// openHelp opens help for the context stack focused now.
func (m *Model) openHelp() {
	stack := m.stack()
	m.help = &help{sections: m.helpSections(stack), of: stack, searchKey: m.env.KeyFor(keymap.FilterItems, helpStack)}
}

// helpAction handles an action while help is open: `/` opens the search,
// help closes it, cancel clears the search or else closes it, and rows
// scroll it. While the search is typed into, enter keeps it and esc clears
// it, both closing the field. Other actions are ignored.
func (m *Model) helpAction(a keymap.Action, count int) tea.Cmd {
	h := m.help
	before := h.search.Value()
	if h.search.Action(a) {
		h.searched(before)
		return nil
	}
	switch a {
	case keymap.Help, keymap.Cancel:
		m.help = nil
	default:
		scrollRows(&h.rows, a, count)
	}
	return nil
}

// text types a key into the search field, if it is open.
func (h *help) text(msg tea.KeyPressMsg) {
	before := h.search.Value()
	h.search.Key(msg)
	h.searched(before)
}

// paste types pasted text into the search field, if it is open.
func (h *help) paste(text string) {
	before := h.search.Value()
	h.search.Paste(text)
	h.searched(before)
}

// searched scrolls to the top if the search is no longer before.
func (h *help) searched(before string) {
	if h.search.Value() != before {
		h.rows.ScrollTo(0)
	}
}

// shown is the sections as the search leaves them. As in the command
// palette, an entry stays when every word of the query matches its
// description, its keys or its section heading, ignoring case, the
// word's letters in that one field in order but not necessarily together
// ("splt" finds "split right", "tedl" nothing); see [fuzzyScore]. Entries go best match first, and sections by their best
// entry; ties keep help's order. Sections left with no entry go.
func (h *help) shown() []helpSection {
	words := strings.Fields(strings.ToLower(h.search.Value()))
	if len(words) == 0 {
		return h.sections
	}
	type scored struct {
		s    helpSection
		best int
	}
	var found []scored
	for _, s := range h.sections {
		type entry struct {
			e     helpEntry
			score int
		}
		var hits []entry
		for _, e := range s.entries {
			fields := [][]rune{
				[]rune(strings.ToLower(e.desc)),
				[]rune(strings.ToLower(e.keys)),
				[]rune(strings.ToLower(s.title + " " + s.prefix)),
			}
			total, ok := 0, true
			for _, w := range words {
				best, hit := 0, false
				for _, f := range fields {
					if sc, h := fuzzyScore([]rune(w), f); h && (!hit || sc > best) {
						best, hit = sc, true
					}
				}
				if !hit {
					ok = false
					break
				}
				total += best
			}
			if ok {
				hits = append(hits, entry{e, total})
			}
		}
		if len(hits) == 0 {
			continue
		}
		slices.SortStableFunc(hits, func(a, b entry) int { return b.score - a.score })
		kept := s
		kept.entries = make([]helpEntry, len(hits))
		for i, x := range hits {
			kept.entries[i] = x.e
		}
		found = append(found, scored{kept, hits[0].score})
	}
	slices.SortStableFunc(found, func(a, b scored) int { return b.best - a.best })
	out := make([]helpSection, len(found))
	for i, f := range found {
		out[i] = f.s
	}
	return out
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
	keymap.Prompt:         "Editing",
	keymap.EditingLines:   "Editing lines of text",
	keymap.CommandPalette: "Command palette",
	keymap.Searching:      "Search",
	keymap.OptionFilter:   "Filtering options",
	keymap.ServerForm:     "Server connection",
	keymap.AssistantSetup: "Connecting an assistant",
	keymap.ConfigProblems: "Config problems",
	keymap.Confirm:        "Confirm",
	keymap.SettingsMenu:   "Settings",
	keymap.ThemeList:      "Themes",
	keymap.ManagerList:    "Collections",
	keymap.CanvasList:     "Canvases",
	keymap.TrashList:      "Trash",
	keymap.ViewForm:       "View settings",
	keymap.OptionEditor:   "Options and statuses",
	keymap.OptionColor:    "Options and statuses",
	keymap.CollectionForm: "Collection settings",
	keymap.Choosing:       "Choosing",
	keymap.Searchable:     "Lists to choose from",
	keymap.Picker:         "Options",
	keymap.TaskPage:       "Task page",
	keymap.Browser:        "Collection browser",
	keymap.HelpPage:       "Help",
	keymap.Selecting:      "Selected tasks",
	keymap.Checklist:      "Checklist",
	keymap.Table:          "Table",
	keymap.Number:         "Number",
	keymap.ColumnResizing: "Resizing columns",
	keymap.List:           "Rows",
	keymap.Widget:         "Every view",
	keymap.Canvas:         "Canvas",
	keymap.Base:           "Main screen",
	keymap.Global:         "Everywhere",
}

// canvasOnly are the actions bound everywhere that do nothing in a window over
// the canvas.
var canvasOnly = []keymap.Action{keymap.FocusNext, keymap.FocusPrev, keymap.CloseWidget}

// helpBindings are the bindings help lists for stack: those reachable from it,
// less [canvasOnly] in a window over the canvas, and what does nothing while
// tasks are selected.
func helpBindings(k keymap.Keymap, stack []keymap.Context) []keymap.Binding {
	all := k.Effective(stack)
	if slices.Contains(stack, keymap.Selecting) {
		all = slices.DeleteFunc(all, func(b keymap.Binding) bool { return b.Action.ForOneTask() })
	}
	if slices.Contains(stack, keymap.Canvas) {
		return all
	}
	return slices.DeleteFunc(all, func(b keymap.Binding) bool { return slices.Contains(canvasOnly, b.Action) })
}

// helpSections are help's sections for stack.
func (m *Model) helpSections(stack []keymap.Context) []helpSection {
	sections := helpSections(m.env.Keymap, stack)
	if m.vimModes() {
		sections = append(sections, modesHelp(helpBindings(m.env.Keymap, stack))...)
	}
	return sections
}

// helpSections groups the bindings for stack ([helpBindings]) by context, most
// specific first, and within a context by action in help order. An
// action's keys are listed together. When several of a context's bindings
// start with the same key (the canvas prefix), they get a section of their
// own with that key written once in the heading. Contexts next to each other
// with the same title share a section.
func helpSections(k keymap.Keymap, stack []keymap.Context) []helpSection {
	order := keymap.Actions()
	effective := helpBindings(k, stack)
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
				prefixed.add(keymap.Label(b.Keys[1:]), b.Action)
			} else {
				plain.add(b.Label(), b.Action)
			}
		}
		plain.noteSelecting()
		for _, s := range []helpSection{plain, prefixed} {
			switch n := len(sections); {
			case len(s.entries) == 0:
			case n > 0 && sections[n-1].title == s.title && sections[n-1].prefix == s.prefix:
				sections[n-1].entries = append(sections[n-1].entries, s.entries...)
			default:
				sections = append(sections, s)
			}
		}
	}
	return sections
}

// add lists keys for action, beside its other keys if it is already listed
// last. What deletes or copies up to where a motion goes is one entry.
func (s *helpSection) add(keys string, action keymap.Action) {
	desc := action.Description()
	switch op, _, _ := action.Operated(); op {
	case keymap.DeleteTask:
		desc = "delete up to there"
	case keymap.Copy:
		desc = "copy up to there"
	}
	if n := len(s.entries); n > 0 && s.entries[n-1].desc == desc {
		s.entries[n-1].keys += ", " + keys
		return
	}
	s.entries = append(s.entries, helpEntry{keys: keys, desc: desc})
}

// selectingEntry says how to select text with the mouse, which the app
// captures: most terminals let a drag with shift held select as usual,
// and iTerm2 (among others) with option. It is kept short enough that
// an 80-column help still fits two columns.
var selectingEntry = helpEntry{keys: "shift+drag", desc: "select (iTerm2: opt)"}

// noteSelecting lists [selectingEntry] just after copying, if s lists
// it, as the other way to get text out of the app.
func (s *helpSection) noteSelecting() {
	copyDesc := keymap.Copy.Description()
	if i := slices.IndexFunc(s.entries, func(e helpEntry) bool { return e.desc == copyDesc }); i >= 0 {
		s.entries = slices.Insert(s.entries, i+1, selectingEntry)
	}
}

// commonPrefix returns the first key that starts the most key sequences
// among bindings, if at least two do; otherwise "". What takes a motion
// doesn't count, being one entry.
func commonPrefix(bindings []keymap.Binding) string {
	counts := map[string]int{}
	best := ""
	for _, b := range bindings {
		if _, _, motion := b.Action.Operated(); motion || len(b.Keys) < 2 {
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

var helpHeading = widget.Bold

// help implements [overlay] for drawing; it takes no commands, text or
// messages.
func (h *help) Init() tea.Cmd                             { return nil }
func (h *help) Contexts() []keymap.Context                { return h.stack()[:1] }
func (h *help) Action(keymap.Action, int) (tea.Cmd, bool) { return nil, false }
func (h *help) Text(tea.KeyPressMsg) tea.Cmd              { return nil }
func (h *help) Update(tea.Msg) tea.Cmd                    { return nil }
func (h *help) Hints() []keymap.Action {
	return h.search.Hints([]keymap.Action{keymap.Cancel})
}

// HintLabel implements [widget.HintLabeler].
func (h *help) HintLabel(a keymap.Action) string { return h.search.HintLabel(a) }
func (h *help) Title() string                    { return "Help" }

// Scroll and ScrollTo implement [widget.Scroller].
func (h *help) Scroll() widget.Scroll { return h.rows.Scroll() }
func (h *help) ScrollTo(first int)    { h.rows.ScrollTo(first) }

// scrollRows scrolls rows, a list without a cursor, for a row action. It
// reports whether a is one.
func scrollRows(rows *widget.Viewport, a keymap.Action, count int) bool {
	s := rows.Scroll()
	first, ok := widget.MoveCursor(a, count, s.First, s.Total, s.Shown)
	if !ok {
		return false
	}
	rows.ScrollTo(first)
	return true
}

// BodyWidth implements [wideOverlay]: as wide as the columns help needs
// unsearched, so that searching doesn't resize the box.
func (h *help) BodyWidth(maxWidth, maxHeight int) int {
	return max(20, min(maxWidth, layoutHelp(h.sections, maxWidth, maxHeight-1).width()))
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

// layoutHelp lays sections out in columns across maxWidth: as many as fit
// side by side, up to [helpMaxColumns], while more of them make help
// shorter and it is still taller than half of maxHeight; so a wide screen
// shows more at once, and a short list stays in one column.
func layoutHelp(sections []helpSection, maxWidth, maxHeight int) helpLayout {
	lines := helpLines(sections)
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

// View implements [overlay]: the search line above the bindings it
// leaves, as tall as help is unsearched, so that searching never resizes
// the box or moves the lines.
func (h *help) View(width, maxHeight int) string {
	height := min(maxHeight, 1+colRows(layoutHelp(h.sections, width, maxHeight-1).cols))
	head := []string{h.search.Line(h.searchKey, width)}
	room := max(1, height-len(head))
	sections := h.shown()
	if len(sections) == 0 {
		h.rows.Place(-1, 0, room, len(head))
		return widget.Block(append(head, "  "+widget.Faint.Render("No keys match")), width, len(head)+room)
	}
	l := layoutHelp(sections, width, maxHeight-1)
	first := h.rows.Place(-1, colRows(l.cols), room, len(head))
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
		// Without the padding at its end, a row that fits gets no ….
		row := strings.TrimRight(strings.Join(parts, strings.Repeat(" ", l.gap)), " ")
		body = append(body, widget.Fit(row, width))
	}
	return widget.Block(append(head, body...), width, len(head)+room)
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
