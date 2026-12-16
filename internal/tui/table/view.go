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
// cells, one cell of gap apart, under a header row.
const (
	margin     = 1
	gap        = 1
	headerRows = 1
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

// View implements [widget.Widget]. It scrolls so that the cursor row is
// shown, and remembers the scroll position, page size and column spans for
// clicks and paging.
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
	p := place(ws, pinned(m.columns), width, m.scroll, m.col)
	m.scroll, m.spans = p.first, p.spans

	lines := []string{m.header(p)}
	if len(rows) == 0 {
		msg := widget.NoTasks(m.hidden, m.env.KeyFor(keymap.AddTask, widget.Stack(m)))
		lines = append(lines, " "+widget.Faint.Render(msg))
	}

	m.page = max(1, height-headerRows)
	m.offset = max(0, min(m.offset, len(rows)-m.page))
	if cursor < m.offset {
		m.offset = cursor
	} else if cursor >= m.offset+m.page {
		m.offset = cursor - m.page + 1
	}
	for i := m.offset; i < min(len(rows), m.offset+m.page); i++ {
		line := m.line(rows[i], p, i == cursor, focused)
		if i == cursor && focused {
			line = widget.Highlight(line, width)
		}
		lines = append(lines, line)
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
		by = headerRows + cursor - m.offset + 1
		if by+lipgloss.Height(box) > height {
			by = max(0, by-1-lipgloss.Height(box))
		}
	default:
		return body
	}
	bx := max(0, min(m.spans[col].start, width-lipgloss.Width(box)))
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(body),
		lipgloss.NewLayer(box).X(bx).Y(by),
	).Render()
}

// header renders the column names, with the ‹N and +N› markers when
// columns are scrolled off-screen.
func (m *Model) header(p placement) string {
	return m.cells(p, " ", func(i int, c column) string {
		return widget.Bold.Render(align(c.name(), p.widths[i], c.rightAligned()))
	}, func(s string) string { return widget.Faint.Render(s) })
}

// line renders one row. In a focused widget the cursor cell is marked (the
// caller highlights the row); otherwise the cursor row is marked with a
// faint ›. Rows the view's check marks
// done are faint, with the title struck through. A cell being edited shows the field.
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
	}, func(s string) string { return strings.Repeat(" ", ansi.StringWidth(s)) })
}

// cells lays out one line: lead in the margin, then each column shown,
// drawn by cell, a gap apart, with the scroll markers drawn by marker in
// their places.
func (m *Model) cells(p placement, lead string, cell func(i int, c column) string, marker func(s string) string) string {
	var b strings.Builder
	b.WriteString(lead)
	x := margin
	to := func(at int) {
		b.WriteString(strings.Repeat(" ", max(0, at-x)))
		x = at
	}
	draw := func(at span, s string) {
		to(at.start)
		b.WriteString(s)
		x = at.end
	}
	pin := pinned(m.columns)
	for i := range pin {
		draw(p.spans[i], cell(i, m.columns[i]))
	}
	if p.before > 0 {
		draw(p.left, marker(leftMarker(p.before)))
	}
	for i := p.first; i < p.last; i++ {
		draw(p.spans[i], cell(i, m.columns[i]))
	}
	if p.after > 0 {
		draw(p.right, marker(rightMarker(p.after)))
	}
	return b.String()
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
