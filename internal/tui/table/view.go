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
	ws := widths(m.columns, tasks, width)
	m.spans = m.spans[:0]
	x := margin
	for _, w := range ws {
		m.spans = append(m.spans, span{x, x + w})
		x += w + gap
	}

	lines := []string{m.header(ws)}
	if len(rows) == 0 {
		msg := "No tasks yet"
		if key := m.env.KeyFor(keymap.AddTask, widget.Stack(m)); key != "" {
			msg += " · " + key + " to add"
		}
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
		lines = append(lines, m.line(rows[i], ws, i == cursor, focused))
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

// header renders the column names.
func (m *Model) header(ws []int) string {
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", margin))
	for i, c := range m.columns {
		if i > 0 {
			b.WriteString(strings.Repeat(" ", gap))
		}
		b.WriteString(widget.Bold.Render(align(c.name(), ws[i], c.rightAligned())))
	}
	return b.String()
}

// line renders one row. In a focused widget the cursor cell is reversed;
// otherwise the cursor row is marked with a faint ›. Done rows are faint,
// with the title struck through. A cell being edited shows the field.
func (m *Model) line(r row, ws []int, cursor, focused bool) string {
	var b strings.Builder
	switch {
	case cursor && !focused:
		b.WriteString(widget.Faint.Render("›"))
	default:
		b.WriteString(strings.Repeat(" ", margin))
	}
	for i, c := range m.columns {
		if i > 0 {
			b.WriteString(strings.Repeat(" ", gap))
		}
		if m.editingCell(r, i) {
			b.WriteString(m.edit.field.View(ws[i]))
			continue
		}
		style := lipgloss.NewStyle()
		if r.task.Done {
			style = widget.Faint
			if c.kind == titleColumn {
				style = widget.Done
			}
		}
		if cursor && focused && i == m.col {
			style = style.Inherit(widget.Cursor)
		}
		// Style each cell on its own: nesting styles breaks reverse video.
		b.WriteString(style.Render(align(c.text(r.task), ws[i], c.rightAligned())))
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

// align fits s to width cells, truncating with … and padding on the right,
// or on the left when right is set.
func align(s string, width int, right bool) string {
	if !right {
		return widget.Fit(s, width)
	}
	s = ansi.Truncate(s, width, "…")
	return strings.Repeat(" ", max(0, width-ansi.StringWidth(s))) + s
}
