package table

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Line layout: a one-cell margin (the unfocused cursor marker), then the
// cells, a gap apart with a divider in its middle, under the header and
// the line below it. Rows follow one a line, or with a line between every
// two in the grid style.
const (
	margin     = 1
	gap        = 3 // " │ "
	headerRows = 2
)

// span is where a column was drawn: cells start to end (exclusive) of each
// line.
type span struct{ start, end int }

// row is one line of the table: a task, or the draft of a new one.
type row struct {
	task  todo.Task
	draft bool
}

// rows lists what the body shows, with a new task's draft in place, and
// the index of the cursor row.
func (m *Model) rows() ([]row, int) {
	rows := make([]row, 0, len(m.tasks)+1)
	for _, t := range m.tasks {
		rows = append(rows, row{task: t})
	}
	if m.edit != nil && m.edit.draft != nil {
		d := m.edit.draft
		at := min(d.at, len(rows))
		return slices.Insert(rows, at, row{task: d.task, draft: true}), at
	}
	return rows, m.row
}

// gapLines is how many lines go between two rows: one in the grid
// style, for the rule.
func (m *Model) gapLines() int {
	if m.env.Dividers == widget.DividersGrid {
		return 1
	}
	return 0
}

// View implements [widget.Widget]: the search line, while there is a
// search, then the table.
func (m *Model) View(width, height int, focused bool) string {
	return m.search.View(width, height, func(height int) string { return m.body(width, height, focused) })
}

// body draws the table. It scrolls so that the cursor row is
// shown (and its column, unless scrolled away), and remembers the layout
// for clicks, hovering, paging and resizing. A row is as tall as its
// tallest wrapped cell (see [Model.cellLines]); the rows still scroll one
// at a time.
func (m *Model) body(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	rows, cursor := m.rows()
	tasks := make([]todo.Task, len(rows))
	for i, r := range rows {
		tasks[i] = r.task
	}
	sized := tasks
	if m.search.Narrows() {
		sized = m.search.All() // the columns keep their widths as a search narrows
	}
	ws := naturalWidths(m.columns, sized, m.view)
	m.natural = slices.Clone(ws)
	if pv := m.datePreview(); pv != "" {
		// Room for the text, the caret, a space and the preview.
		ws[m.edit.col] = max(ws[m.edit.col], ansi.StringWidth(m.edit.field.Value())+2+ansi.StringWidth(pv))
	}
	m.scroll.cursor, m.scroll.hold = m.col, m.resizing.drag != nil
	p := place(ws, width, m.pinned(), m.scroll)
	m.scroll.first, m.placed = p.first, p

	lines := []string{m.header(p), m.rule(p, true)}
	m.rowAt = []int{-1, -1}
	if len(rows) == 0 {
		msg := widget.NoTasks(m.hidden, m.env.KeyFor(keymap.AddTask, widget.Stack(m)))
		if m.search.Narrows() {
			msg = search.NoMatches
		}
		lines = append(lines, " "+widget.Faint.Render(msg))
	}

	heights := make([]int, len(rows))
	for i, r := range rows {
		heights[i] = m.height(r, p)
	}
	first, shown := m.viewport.PlaceRows(cursor, heights, m.gapLines(), height-headerRows, headerRows)
	m.page = max(1, shown)
	for i := first; i < first+shown; i++ {
		if i > first && m.gapLines() > 0 {
			lines = append(lines, m.rule(p, false))
			m.rowAt = append(m.rowAt, -1)
		}
		lit := i == cursor && focused
		rl := m.rowLines(rows[i], p, heights[i], i == cursor, focused)
		for k, line := range rl[:min(len(rl), max(0, height-len(lines)))] {
			switch {
			case lit:
				line = widget.Highlight(line, width)
			case m.env.Dividers == widget.DividersStripes && i%2 == 1:
				line = widget.Stripe(line, width)
			}
			if m.env.Dividers == widget.DividersUnderline && i < len(rows)-1 && k == len(rl)-1 {
				line = widget.Underline(line, width)
			}
			lines = append(lines, line)
			m.rowAt = append(m.rowAt, i)
		}
	}
	m.bottom = headerRows - 1
	if shown > 0 {
		m.bottom = len(lines) - 1
	}
	body := widget.Block(lines, width, height)

	var box string
	var col, by int
	switch {
	case m.menu != nil:
		box, col, by = m.menu.view(height-headerRows), m.col, headerRows
	case m.picker != nil:
		// Below the cell being picked, or above it when there's no room.
		box, col = m.picker.view(width, height), m.picker.col
		top, end := m.linesOf(cursor)
		by = end
		if by+lipgloss.Height(box) > height {
			by = max(0, top-lipgloss.Height(box))
		}
	default:
		return body
	}
	bx := max(0, min(p.spans[col].start, width-lipgloss.Width(box)))
	at := widget.Box{X: bx, Y: by, W: lipgloss.Width(box), H: lipgloss.Height(box)}
	if m.menu != nil {
		m.menu.box = at
	} else {
		m.picker.box = at
	}
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(body),
		lipgloss.NewLayer(box).X(bx).Y(by),
	).Render()
}

// linesOf returns the body lines row i was last drawn on, from top to
// end (exclusive), or the line under the header when it wasn't drawn.
func (m *Model) linesOf(i int) (top, end int) {
	top = slices.Index(m.rowAt, i)
	if top < 0 {
		return headerRows, headerRows
	}
	end = top
	for end < len(m.rowAt) && m.rowAt[end] == i {
		end++
	}
	return top, end
}

// rowOf returns the row drawn on body line y, if any.
func (m *Model) rowOf(y int) (int, bool) {
	if y < 0 || y >= len(m.rowAt) || m.rowAt[y] < 0 {
		return 0, false
	}
	return m.rowAt[y], true
}

// header renders the column names, with the ‹N and N› markers when
// scrolling columns are out of view and the setting shows them. ‹N goes
// at the start of the first scrolling column shown, whose name follows
// it, so the name is cut short at its end rather than hidden at its start;
// with no pinned columns before it, it takes the margin too.
func (m *Model) header(p placement) string {
	lead := " "
	l := leftMarker(p.first - p.pinned)
	marked := m.env.ColumnMarkers && p.first > p.pinned
	if marked && p.edge < 0 {
		lead = "" // the first column's header takes the margin
	}
	return m.cells(p, lead, func(i int, c column) string {
		w := p.widths[i]
		if marked && i == p.first {
			if p.edge < 0 {
				w += margin
			}
			lw := ansi.StringWidth(l)
			if w-lw-1 < 1 { // no room for the name
				return widget.Fit(widget.Accent.Render(ansi.Truncate(l, w, "")), w)
			}
			return widget.Accent.Render(l) + " " + widget.Bold.Render(align(c.name(), w-lw-1, c.rightAligned()))
		}
		return widget.Bold.Render(align(c.name(), w, c.rightAligned()))
	}, m.gapOn(false), m.env.ColumnMarkers)
}

// rule renders the line under the header (head set) or, in the grid
// style, between two rows: a line across the cells, crossing each
// divider.
func (m *Model) rule(p placement, head bool) string {
	cross := "┼"
	if head && m.env.Dividers == widget.DividersHeader {
		cross = "┴" // no dividers below
	}
	return m.cells(p, widget.Divider.Render("─"), func(i int, _ column) string {
		return widget.Divider.Render(strings.Repeat("─", p.widths[i]))
	}, func(i int, edge bool) string {
		switch {
		case m.lit(i):
			return widget.Divider.Render("─") + widget.Accent.Render("╋") + widget.Divider.Render("─")
		case edge:
			return widget.Divider.Render("─╂─") // the pinned columns' edge runs on down
		}
		return widget.Divider.Render("─" + cross + "─")
	}, false)
}

// gapOn returns what goes between column i and the next on a header
// (body unset) or row (body set) line: the divider with a space each side.
func (m *Model) gapOn(body bool) func(i int, edge bool) string {
	return func(i int, edge bool) string { return " " + m.divider(i, edge, body) + " " }
}

// divider is the divider after column i on a header (body unset) or row
// (body set) line, lit while it is hovered, dragged or resized. The one at
// the pinned columns' edge is heavier, in every style. The header style
// draws no other divider in the rows.
func (m *Model) divider(i int, edge, body bool) string {
	switch {
	case m.lit(i):
		return widget.Accent.Render("┃")
	case edge:
		return widget.Divider.Render("┃")
	case body && m.env.Dividers == widget.DividersHeader:
		return " "
	}
	return widget.Divider.Render("│")
}

// lit reports whether the divider after column i is lit: being dragged,
// or else under the mouse, or the resize mode's column's.
func (m *Model) lit(i int) bool {
	if d := m.resizing.drag; d != nil {
		return i < len(m.columns) && m.columns[i].custom.ID == d.column
	}
	return i == m.hover || (m.mode && i == m.col)
}

// wrap returns how column c wraps its values: off unless its type wraps
// and the view wraps it.
func (m *Model) wrap(c column) todo.Wrap {
	if !c.typ().Wraps() {
		return todo.WrapOff
	}
	return m.view.Wrap(c.custom.ID)
}

// cellLines returns column i's cell of task t as drawn width cells wide:
// one line, cut short with …, unless the column wraps, when a Text
// value's line breaks show too.
// Title's cell leaves room for [widget.BodyMark] after its last line
// when the task has a body.
func (m *Model) cellLines(c column, t todo.Task, width int) []string {
	if c.marked(t) && width > widget.BodyMarkWidth {
		width -= widget.BodyMarkWidth
	}
	w := m.wrap(c)
	if w == todo.WrapOff {
		return []string{ansi.Truncate(c.text(t), width, "…")}
	}
	return textfield.WrapUpTo(c.full(t), width, w.Lines())
}

// height is how many lines row r takes: as many as its tallest cell,
// counting every column, scrolled out of view or not, so that scrolling
// sideways doesn't change it. A cell being edited counts as its value.
func (m *Model) height(r row, p placement) int {
	h := 1
	for i, c := range m.columns {
		if m.wrap(c) != todo.WrapOff {
			h = max(h, len(m.cellLines(c, r.task, p.widths[i])))
		}
	}
	return h
}

// rowLines renders row r on lines lines. In a focused widget the cursor
// cell is marked (the caller highlights the row); otherwise the cursor
// row is marked with a faint ›. Rows the view's check marks done are
// faint, with the title struck through. A cell being edited shows the
// field on the row's first line. Letters the search matched are
// highlighted, and labels are in their options' colors, but for a done
// row's and the cursor cell's.
func (m *Model) rowLines(r row, p placement, lines int, cursor, focused bool) []string {
	checked := m.checks().Checked(r.task)
	cells := make([][]string, len(m.columns))
	marks := make([][][]bool, len(m.columns))
	colors := make([][][]todo.Color, len(m.columns))
	for i, c := range m.columns {
		if !m.editingCell(r, i) && p.widths[i] > 0 {
			cells[i] = m.cellLines(c, r.task, p.widths[i])
			if !c.toggled() { // searches don't read checkboxes
				marks[i] = m.search.Marks(c.full(r.task), cells[i])
			}
			if !checked {
				colors[i] = c.colors(r.task, cells[i])
			}
		}
	}
	// The cell under the cursor takes the space each side of it too, up to
	// the middle of the dividers, where their lines are drawn.
	under := func(i int) bool { return cursor && focused && i == m.col }
	space := func(i int) string {
		if under(i) {
			return widget.CursorCell(" ", 1)
		}
		return " "
	}
	leftmost := p.first
	if p.edge >= 0 {
		leftmost = 0
	}
	between := func(i int, edge bool) string {
		next := i + 1
		if edge {
			next = p.first
		}
		d := m.divider(i, edge, true)
		if d != " " && !m.lit(i) && (under(i) || under(next)) {
			d = widget.CursorCellEdge(d, under(next))
		}
		return space(i) + d + space(next)
	}
	out := make([]string, lines)
	for k := range out {
		lead := space(leftmost)
		if k == 0 && cursor && !focused {
			lead = widget.Faint.Render("›")
		}
		out[k] = m.cells(p, lead, func(i int, c column) string {
			s := m.cellLine(r, i, k, cellText{cells[i], marks[i], colors[i]}, checked, under(i))
			if under(i) {
				s = widget.CursorCell(s, p.widths[i])
			}
			return s
		}, between, false)
	}
	return out
}

// cellText is what a cell shows: its lines, which of their runes to
// highlight, if any, and what color each has, if any has one.
type cellText struct {
	lines  []string
	marks  [][]bool
	colors [][]todo.Color
}

// cellLine renders line k of row r's cell in column i, which shows
// t. checked is set on a
// done task's row, and under for the cell under the cursor, whose
// background the caller paints.
func (m *Model) cellLine(r row, i, k int, t cellText, checked, under bool) string {
	c, width := m.columns[i], m.placed.widths[i]
	if k == 0 && m.editingCell(r, i) {
		if pv := m.datePreview(); pv != "" && width > ansi.StringWidth(pv)+1 {
			return m.edit.field.View(width-ansi.StringWidth(pv)-1) + " " + widget.Faint.Render(pv)
		}
		return m.edit.field.View(width)
	}
	text := ""
	var lit []bool
	var colors []todo.Color
	if k < len(t.lines) {
		text = t.lines[k]
		if t.marks != nil {
			lit = t.marks[k]
		}
		if t.colors != nil && !under {
			colors = t.colors[k]
		}
	}
	style, mark := lipgloss.NewStyle(), widget.Faint.Style()
	if checked {
		style = widget.Faint.Style()
		if c.kind == titleColumn {
			style = widget.Done.Style()
		}
	}
	if under {
		style, mark = widget.CursorCellText(style), widget.CursorCellText(mark)
	}
	match := m.search.Match(style, under)
	blank := style.Strikethrough(false) // only text is struck through
	// Style each part on its own: a style inside another breaks.
	if k == len(t.lines)-1 && c.marked(r.task) && width > widget.BodyMarkWidth {
		rest := max(0, width-ansi.StringWidth(text)-widget.BodyMarkWidth)
		return search.Paint(text, lit, style, match) + mark.Render(widget.BodyMark) + blank.Render(strings.Repeat(" ", rest))
	}
	pad := blank.Render(strings.Repeat(" ", max(0, width-ansi.StringWidth(text))))
	if c.rightAligned() {
		return pad + search.Paint(text, lit, style, match)
	}
	if colors == nil {
		return search.Paint(text, lit, style, match) + pad
	}
	type look struct {
		color todo.Color
		lit   bool
	}
	return widget.PaintRunes(text, func(from, to int) look {
		l := look{color: todo.ColorNone, lit: search.Marked(lit, from, to)}
		if from < len(colors) {
			l.color = colors[from]
		}
		return l
	}, func(l look) lipgloss.Style {
		switch {
		case l.lit && l.color == todo.ColorNone:
			return match
		case l.lit:
			return widget.LabelMatch(l.color)
		case l.color == todo.ColorNone:
			return style
		}
		return widget.OptionStyle(l.color)
	}) + pad
}

// cells lays out one line: lead in the margin, then the pinned columns
// shown and the scrolling ones, drawn by cell, with between drawn by
// between (edge set at the pinned columns' edge), cut short at the body's
// right edge. With markers set, N› goes over the end of the line.
func (m *Model) cells(p placement, lead string, cell func(i int, c column) string, between func(i int, edge bool) string, markers bool) string {
	width := p.width
	if width <= margin {
		return lead
	}
	var b strings.Builder
	b.WriteString(lead)
	for i := 0; i <= p.edge; i++ {
		b.WriteString(cell(i, m.columns[i]))
		b.WriteString(between(i, i == p.edge))
	}
	n := len(m.columns)
	for i := p.first; i < n; i++ {
		b.WriteString(cell(i, m.columns[i]))
		if i < n-1 {
			b.WriteString(between(i, false))
		}
	}
	line := widget.Fit(ansi.Truncate(b.String(), width, ""), width)
	if r := rightMarker(p.after); markers && p.after > 0 && ansi.StringWidth(r) < p.side.Shown {
		line = ansi.Cut(line, 0, width-ansi.StringWidth(r)) + widget.Accent.Render(r)
	}
	return line
}

// editingCell reports whether column i of row r is the cell being edited.
func (m *Model) editingCell(r row, i int) bool {
	e := m.edit
	if e == nil || e.col != i {
		return false
	}
	if e.draft != nil {
		return r.draft
	}
	return !r.draft && r.task.ID == e.task
}

// datePreview returns the date that the Date cell being edited would
// store, as the user's date format shows it, such as "12/18/2026" for
// "fri", to draw faintly beside the field. It is "" when no Date cell is
// being edited, or its text is blank, doesn't parse, or already reads as
// the preview would.
func (m *Model) datePreview() string {
	e := m.edit
	if e == nil || e.col >= len(m.columns) {
		return ""
	}
	c := m.columns[e.col]
	if c.kind != customColumn || c.custom.Type != todo.TypeDate {
		return ""
	}
	if _, ok := m.editing(); !ok {
		return ""
	}
	v, err := m.parseDate(c, e.field.Value())
	if err != nil || v == nil {
		return ""
	}
	shown := c.dates.Show(v.(todo.Date))
	if strings.EqualFold(strings.TrimSpace(e.field.Value()), shown) {
		return ""
	}
	return shown
}

// align fits s to width cells, truncating with … and padding on the right,
// or on the left when right is set.
func align(s string, width int, right bool) string {
	if !right {
		return widget.Fit(s, width)
	}
	s = ansi.Truncate(s, width, "…")
	return strings.Repeat(" ", max(0, width-ansi.StringWidth(s))) + s
}
