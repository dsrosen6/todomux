package table

import (
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Column widths are automatic unless the view sets them by hand (see
// resize.go): each column fits its header and its cells across every task
// in the result (not only the rows on screen, so widths don't change while
// scrolling), within a range per type. Title takes what is left, at least
// minTitle or its width set by hand: see [place].
const (
	minWidth = todo.MinColumnWidth // the narrowest column: a checkbox
	minTitle = 20
)

// widthRange is the narrowest and widest a column of type t may be. Wider
// content is truncated with ….
func widthRange(c column) (lo, hi int) {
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

// naturalWidths returns the width each column would like, given every
// task the table shows and the widths view v sets by hand. Title's is the
// least it takes, minTitle unless set: it also takes the leftover space.
func naturalWidths(cols []column, tasks []todo.Task, v todo.View) []int {
	ws := make([]int, len(cols))
	for i, c := range cols {
		if w := v.Width(c.custom.ID); w > 0 {
			ws[i] = w
			continue
		}
		if c.kind == titleColumn {
			ws[i] = minTitle
			continue
		}
		lo, hi := widthRange(c)
		w := ansi.StringWidth(c.name())
		for _, t := range tasks {
			w = max(w, ansi.StringWidth(c.text(t)))
		}
		ws[i] = max(lo, min(w, hi))
	}
	return ws
}

// widestDate is a date that shows as wide as any in every date format.
func widestDate(hasTime bool) todo.Date {
	if hasTime {
		return todo.NewDateTime(2026, time.December, 15, 12, 30)
	}
	return todo.NewDate(2026, time.December, 15)
}
