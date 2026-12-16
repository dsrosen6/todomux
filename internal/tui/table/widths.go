package table

import (
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Column widths are automatic unless the view sets them by hand (see
// resize.go): each column fits its header and its cells across every task
// in the result (not only the rows on screen, so widths don't change while
// scrolling), within a range per type. The last column also takes the
// space left over: see [place].
const (
	minWidth = todo.MinColumnWidth // the narrowest column: a checkbox
	// minTitle and maxTitle are the range of Title's automatic width.
	minTitle = 20
	maxTitle = 40
)

// widthRange is the narrowest and widest a column of type t may be. Wider
// content is truncated with ….
func widthRange(c column) (lo, hi int) {
	if c.kind == titleColumn {
		return minTitle, maxTitle
	}
	switch c.typ() {
	case todo.TypeCheckbox:
		// Boxes are 3 wide; the range lets a short header such as Done
		// show in full rather than as "Do…".
		return minWidth, 12
	case todo.TypeDate:
		// 10, or 16 with a time of day; wider for a 12-hour clock.
		w := ansi.StringWidth(c.dates.Show(widestDate(c.custom.HasTime)))
		return w, w
	case todo.TypeNumber:
		return minWidth, 12
	case todo.TypeSelect, todo.TypeStatus:
		return minWidth, 16
	}
	return minWidth, 30 // Text and Multi-select
}

// naturalWidths returns each column's own width, given every task the
// table shows and the widths view v sets by hand.
func naturalWidths(cols []column, tasks []todo.Task, v todo.View) []int {
	ws := make([]int, len(cols))
	for i, c := range cols {
		if w := v.Width(c.custom.ID); w > 0 {
			ws[i] = w
			continue
		}
		lo, hi := widthRange(c)
		w := ansi.StringWidth(c.name())
		for _, t := range tasks {
			w = max(w, ansi.StringWidth(c.text(t))+markWidth(c, t))
		}
		ws[i] = max(lo, min(w, hi))
	}
	return ws
}

// markWidth is the width of the mark after task t's cell in column c.
func markWidth(c column, t todo.Task) int {
	if c.marked(t) {
		return widget.BodyMarkWidth
	}
	return 0
}

// widestDate is a date that shows as wide as any in every date format.
func widestDate(hasTime bool) todo.Date {
	if hasTime {
		return todo.NewDateTime(2026, time.December, 15, 12, 30)
	}
	return todo.NewDate(2026, time.December, 15)
}
