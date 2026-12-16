package table

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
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

// stride is how many lines a row takes: two in the grid style, with the
// line between rows.
func (m *Model) stride() int {
	if m.env.Dividers == widget.DividersGrid {
		return 2
	}
	return 1
}

// lineOf is the body line row i is drawn on, counting from the first row
// shown.
func (m *Model) lineOf(i int) int { return headerRows + i*m.stride() }

// View implements [widget.Widget]. It scrolls so that the cursor row is
// shown (and its column, unless scrolled away), and remembers the layout
// for clicks, hovering, paging and resizing.
func (m *Model) View(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	rows, cursor := m.rows()
	tasks := make([]todo.Task, len(rows))
	for i, r := range rows {
		tasks[i] = r.task
	}
	ws := naturalWidths(m.columns, tasks, m.view)
	m.natural = slices.Clone(ws)
	if pv := m.datePreview(); pv != "" {
		// Room for the text, the caret, a space and the preview.
		ws[m.edit.col] = max(ws[m.edit.col], ansi.StringWidth(m.edit.field.Value())+2+ansi.StringWidth(pv))
	}
	m.scroll.cursor, m.scroll.hold = m.col, m.resizing.drag != nil
	p := place(ws, width, m.pinned(), m.scroll)
	m.scroll.first, m.placed = p.first, p

	lines := []string{m.header(p), m.rule(p, true)}
	if len(rows) == 0 {
		msg := widget.NoTasks(m.hidden, m.env.KeyFor(keymap.AddTask, widget.Stack(m)))
		lines = append(lines, " "+widget.Faint.Render(msg))
	}

	m.page = max(1, (height-headerRows+m.stride()-1)/m.stride())
	first := m.viewport.Place(cursor, len(rows), m.page, headerRows)
	shown := max(0, min(len(rows), first+m.page)-first)
	if m.stride() > 1 && shown > 0 {
		m.viewport.SetLines(shown*m.stride() - 1)
	}
	for i := first; i < first+shown; i++ {
		if i > first && m.stride() > 1 {
			lines = append(lines, m.rule(p, false))
		}
		lit := i == cursor && focused
		line := m.line(rows[i], p, i == cursor, focused)
		switch {
		case lit:
			line = widget.Highlight(line, width)
		case m.env.Dividers == widget.DividersStripes && i%2 == 1:
			line = widget.Stripe(line, width)
		}
		if m.env.Dividers == widget.DividersUnderline && i < len(rows)-1 {
			line = widget.Underline(line, width)
		}
		lines = append(lines, line)
	}
	m.bottom = headerRows - 1
	if shown > 0 {
		m.bottom = m.lineOf(shown - 1)
	}
	body := widget.Block(lines, width, height)

	var box string
	var col, by int
	switch {
	case m.menu != nil:
		box, col, by = m.menu.view(), m.col, headerRows
	case m.picker != nil:
		// Below the cell being picked, or above it when there's no room.
		box, col = m.picker.view(), m.picker.col
		by = m.lineOf(cursor-first) + 1
		if by+lipgloss.Height(box) > height {
			by = max(0, by-1-lipgloss.Height(box))
		}
	default:
		return body
	}
	bx := max(0, min(p.spans[col].start, width-lipgloss.Width(box)))
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(body),
		lipgloss.NewLayer(box).X(bx).Y(by),
	).Render()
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
// (body unset) or row (body set) line: the divider, lit while it is
// hovered, dragged or resized, with a space each side. The divider at the
// pinned columns' edge is heavier, in every style. The header style draws
// no other divider in the rows.
func (m *Model) gapOn(body bool) func(i int, edge bool) string {
	return func(i int, edge bool) string {
		switch {
		case m.lit(i):
			return " " + widget.Accent.Render("┃") + " "
		case edge:
			return " " + widget.Divider.Render("┃") + " "
		case body && m.env.Dividers == widget.DividersHeader:
			return "   "
		}
		return " " + widget.Divider.Render("│") + " "
	}
}

// lit reports whether the divider after column i is lit: being dragged,
// or else under the mouse, or the resize mode's column's.
func (m *Model) lit(i int) bool {
	if d := m.resizing.drag; d != nil {
		return i < len(m.columns) && m.columns[i].custom.ID == d.column
	}
	return i == m.hover || (m.mode && i == m.col)
}

// line renders one row. In a focused widget the cursor cell is marked (the
// caller highlights the row); otherwise the cursor row is marked with a
// faint ›. Rows the view's check marks done are faint, with the title
// struck through. A cell being edited shows the field.
func (m *Model) line(r row, p placement, cursor, focused bool) string {
	lead := " "
	if cursor && !focused {
		lead = widget.Faint.Render("›")
	}
	checked := m.checks().Checked(r.task)
	return m.cells(p, lead, func(i int, c column) string {
		if m.editingCell(r, i) {
			if pv := m.datePreview(); pv != "" && p.widths[i] > ansi.StringWidth(pv)+1 {
				w := p.widths[i] - ansi.StringWidth(pv) - 1
				return m.edit.field.View(w) + " " + widget.Faint.Render(pv)
			}
			return m.edit.field.View(p.widths[i])
		}
		style := lipgloss.NewStyle()
		if checked {
			style = widget.Faint
			if c.kind == titleColumn {
				style = widget.Done
			}
		}
		if cursor && focused && i == m.col {
			style = style.Inherit(widget.CursorCell)
		}
		// Style each cell on its own: a style inside another breaks.
		return style.Render(align(c.text(r.task), p.widths[i], c.rightAligned()))
	}, m.gapOn(true), false)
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
