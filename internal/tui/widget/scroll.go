package widget

import (
	"fmt"
	"slices"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// Scroll is what part of a list a widget or overlay showed when it last
// drew: the lines First to First+Shown of Total. The frame around it draws
// the scrollbar and the position ("11–61 of 120") from it while the list
// overflows, so no list draws its own.
//
// Lines are what the list scrolls by: rows, or lines of a form. A list
// with fixed lines above it in the body (a Table's header) sets Top to
// their count, so the scrollbar sits beside the list alone.
type Scroll struct {
	First, Shown, Total int
	// Top is the body line the list starts on.
	Top int
	// Lines is how many body lines the lines shown take, when that isn't
	// Shown: a Table with a rule between its rows. The scrollbar runs
	// beside them.
	Lines int
	// Rows is the rows the lines shown belong to, for a list whose rows
	// may take more than a line ([Viewport.PlaceRows]): the position
	// counts them, so it says which tasks show however they wrap, while
	// the scrollbar still measures lines. Its zero value means one line
	// a row.
	Rows Span
}

// Span is a run of rows: First to First+Shown of Total.
type Span struct {
	First, Shown, Total int
}

// Track is how many body lines the scrollbar beside the list runs.
func (s Scroll) Track() int {
	if s.Lines > 0 {
		return s.Lines
	}
	return s.Shown
}

// Overflows reports whether the list is longer than its space, so that
// the frame shows the scrollbar and position.
func (s Scroll) Overflows() bool { return s.Shown > 0 && s.Total > s.Shown }

// Position is the lines shown, as the frame writes them: "11–61 of 120",
// or the rows shown when they are counted apart ([Scroll.Rows]): every row
// at least partly shown, of all the rows.
func (s Scroll) Position() string {
	if r := s.Rows; r.Total > 0 {
		return fmt.Sprintf("%d–%d of %d", r.First+1, min(r.First+max(r.Shown, 1), r.Total), r.Total)
	}
	return fmt.Sprintf("%d–%d of %d", s.First+1, min(s.First+s.Shown, s.Total), s.Total)
}

// Thumb returns where the scrollbar's thumb sits in a track n cells long:
// its first cell and its size. Its size is the share of the list shown, at
// least one cell, and it reaches the track's end only at the list's end.
// It works the same for a vertical and a horizontal bar.
func (s Scroll) Thumb(n int) (start, size int) {
	if !s.Overflows() || n <= 0 {
		return 0, max(n, 0)
	}
	size = min(max(n*s.Shown/s.Total, 1), n)
	most := s.Total - s.Shown
	if n == size {
		return 0, size
	}
	// Round up, so the thumb leaves the track's start as soon as the list
	// does.
	start = (min(max(s.First, 0), most)*(n-size) + most - 1) / most
	return start, size
}

// FirstAt returns the first line to show so that the thumb starts at cell
// pos of a track n cells long: where dragging the thumb, or clicking the
// track, scrolls to.
func (s Scroll) FirstAt(n, pos int) int {
	_, size := s.Thumb(n)
	if !s.Overflows() || n <= size {
		return s.First
	}
	pos = min(max(pos, 0), n-size)
	return pos * (s.Total - s.Shown) / (n - size)
}

// A Scroller is a widget or overlay showing a list that can be longer
// than its space. Every one reports its [Scroll] and scrolls on request:
// the canvas draws its scrollbar and position, and scrolls it with the
// mouse wheel and the scrollbar, leaving the cursor where it is. Keys
// still move the cursor, and the list follows it. [Viewport] does the
// bookkeeping.
type Scroller interface {
	// Scroll reports what the last View showed.
	Scroll() Scroll
	// ScrollTo shows the list from line first, without moving the
	// cursor. It is clamped to the list.
	ScrollTo(first int)
}

// A PopupScroller is a widget that can have a list open in a box drawn over
// its body, such as a Table's option picker. While that list overflows,
// the scrollbar and position are drawn in the box's own border, apart from
// the widget's in its frame, and the wheel scrolls the list.
type PopupScroller interface {
	// PopupScroll returns the list and the box the last View drew it in,
	// with its Top counted from inside the box; false when none is open
	// or it fits.
	PopupScroll() (list Scroller, box Box, ok bool)
}

// Box is a bordered box drawn over a body: its top left cell in the body,
// and its size, border included.
type Box struct {
	X, Y, W, H int
}

// A SideScroller is a widget whose content can be wider than its body,
// such as a Table with more columns than fit. The frame draws a scrollbar
// in its bottom edge from its [Scroll] across, in cells, and the canvas
// scrolls it sideways with the wheel and that scrollbar, leaving the
// cursor where it is.
type SideScroller interface {
	// SideScroll reports what the last View showed across, in cells.
	SideScroll() Scroll
	// ScrollSideTo shows the content from about cell first: the widget
	// scrolls to the nearest place it stops at, such as a column's start.
	ScrollSideTo(first int)
	// ScrollSide scrolls n steps (a Table's columns) to the right, or
	// left when n is negative.
	ScrollSide(n int)
}

// Viewport is a list's scroll position. It follows the cursor whenever
// the cursor moves (or [Viewport.Follow] asks it to) and otherwise stays
// where [Viewport.ScrollTo] put it, so the wheel and the scrollbar can
// show lines away from the cursor. Its zero value is ready to use.
type Viewport struct {
	scroll Scroll
	cursor int
	// free is set while the list is scrolled away from the cursor.
	free bool
	// rows is set by [Viewport.PlaceRows]: see [rows].
	rows *rows
	// stops is set by [Viewport.SetStops], and nil when every line is a row.
	stops []Span
	// open is what [Viewport.PlaceOpen] was last given.
	open Span
	// held is set by a click or [Viewport.Hold] until the list next draws, and
	// clicks tells a double click: see [Viewport.Click].
	held   bool
	clicks Clicks
}

// at takes line cursor as the cursor's. The list follows it there if it has
// moved, unless a click moved it: that line is in sight, and a list that
// scrolled would have another under the mouse for the second click.
func (v *Viewport) at(cursor int) {
	switch {
	case v.held:
		v.free = true
	case cursor != v.cursor:
		v.free = false
	}
	v.cursor, v.held = cursor, false
}

// rows is where a list of rows taller than a line was last placed: the
// line each row starts on (counting no gaps), the first row shown, and
// the furthest the list scrolls.
type rows struct {
	starts      []int
	first, last int
}

// Place lays out a list of total lines in room lines, starting top lines
// down the body, with the cursor on line cursor (-1 for none), and returns
// the first line to draw. Call it as the list draws. With no room, no
// line shows.
func (v *Viewport) Place(cursor, total, room, top int) int {
	return v.PlaceWith(cursor, cursor, total, room, top)
}

// PlaceWith is [Viewport.Place] for a list whose line lead, above the
// cursor's, belongs with it, such as the text being typed that moves the
// cursor: following the cursor shows both when they fit.
func (v *Viewport) PlaceWith(lead, cursor, total, room, top int) int {
	v.rows, v.stops = nil, nil
	v.at(cursor)
	if room <= 0 {
		v.scroll = Scroll{First: v.scroll.First, Total: total, Top: top}
		return v.scroll.First
	}
	first := min(v.scroll.First, total-room)
	if !v.free && cursor >= 0 {
		if cursor < first {
			first = cursor
		} else if cursor >= first+room {
			first = cursor - room + 1
		}
		if lead < first && cursor-lead < room {
			first = lead
		}
	}
	first = max(first, 0)
	v.scroll = Scroll{First: first, Shown: min(room, max(total-first, 0)), Total: total, Top: top}
	return first
}

// PlaceOpen is [Viewport.PlaceWith] for a page with a list open under one of
// its rows: open is the lines of that row and its list, the cursor's among
// them, or none when no list is open. Following the cursor scrolls the page so
// that all of open shows. When it doesn't fit, only open shows, from the row
// if the cursor is near enough to it as the list opens.
func (v *Viewport) PlaceOpen(open Span, lead, cursor, total, room, top int) int {
	opened := open.Shown > 0 && (v.open.Shown == 0 || v.open.First != open.First)
	v.open = open
	v.at(cursor)
	if open.Shown == 0 || room <= 0 || v.free {
		return v.PlaceWith(lead, cursor, total, room, top)
	}
	if opened && cursor-open.First < room {
		lead = open.First
	}
	// From the row to the list's end: either all of it is between these two
	// first lines, or nothing else is.
	row, end := open.First, open.First+open.Shown-room
	v.scroll.First = max(min(row, end), min(v.scroll.First, max(row, end)))
	return v.PlaceWith(lead, cursor, total, room, top)
}

// PlaceRows is [Viewport.Place] for a list whose rows may take more than
// a line: row i takes heights[i] lines, with gap lines between two rows
// (a grid Table's rule). It scrolls and follows the cursor row a row at a
// time, showing the cursor row whole when it fits, but its [Scroll]
// counts lines (not the gaps), so the scrollbar says how much of the list
// shows, and its [Scroll.Rows] the rows, which the position counts. It
// returns the first row to draw and how many rows
// show, the last of them perhaps cut short at the bottom. With no room,
// no row shows.
func (v *Viewport) PlaceRows(cursor int, heights []int, gap, room, top int) (first, shown int) {
	v.at(cursor)
	n := len(heights)
	v.stops = nil
	r := &rows{starts: make([]int, n+1)}
	for i, h := range heights {
		r.starts[i+1] = r.starts[i] + h
	}
	// lines is how many body lines rows a to b (exclusive) take.
	lines := func(a, b int) int { return r.starts[b] - r.starts[a] + gap*max(0, b-a-1) }
	r.last = max(0, n-1)
	for i := range n {
		if lines(i, n) <= room {
			r.last = i
			break
		}
	}
	first = 0
	if v.rows != nil {
		first = v.rows.first
	}
	first = max(0, min(first, r.last))
	if !v.free && cursor >= 0 && cursor < n {
		if cursor < first {
			first = cursor
		}
		for first < cursor && lines(first, cursor+1) > room {
			first++
		}
	}
	r.first = first
	v.rows = r
	s := Scroll{Total: r.starts[n], Top: top}
	if n > 0 {
		s.First = r.starts[first]
	}
	used := 0
	for i := first; i < n && room > 0; i++ {
		if i > first {
			used += gap
		}
		if used >= room {
			break
		}
		h := min(heights[i], room-used)
		used += h
		s.Shown += h
		shown++
	}
	if used != s.Shown {
		s.Lines = used
	}
	s.Rows = Span{First: first, Shown: shown, Total: n}
	v.scroll = s
	return first, shown
}

// SetLines records how many body lines the lines placed take, when that
// isn't one each: see [Scroll.Lines]. Call it after Place.
func (v *Viewport) SetLines(n int) { v.scroll.Lines = n }

// SetStops records the lines the cursor stops on, for a list with others
// between them, such as a form's headings. Call it after Place.
func (v *Viewport) SetStops(lines []int) {
	rows := make([]Span, len(lines))
	for i, line := range lines {
		rows[i] = Span{First: line, Shown: 1}
	}
	v.SetRowStops(rows)
}

// SetRowStops is [Viewport.SetStops] for rows that may take more than a line,
// such as the task page's fields: the lines of each. The cursor stops on the
// first.
func (v *Viewport) SetRowStops(rows []Span) { v.stops = append([]Span{}, rows...) }

// Click handles a left click on line y of the body the list was last drawn in.
// It moves cursor to the row there, counted among those the cursor stops on,
// without scrolling the list. When that makes a double click it returns enter,
// the action that key has on the row, to be carried out; otherwise, and where
// there is no row, it returns "".
//
// A list placed by [Viewport.PlaceRows] finds its rows by the lines it drew
// instead.
func (v *Viewport) Click(y int, cursor *int, enter keymap.Action) keymap.Action {
	row, ok := v.rowOn(y)
	if !ok {
		v.clicks = Clicks{}
		return ""
	}
	*cursor, v.held = row, true
	if v.clicks.Double(row) {
		return enter
	}
	return ""
}

// Hold keeps the list where it is when it next draws, although the cursor has
// moved: to a row in sight, with the mouse.
func (v *Viewport) Hold() { v.held = true }

// more reports whether the list goes on past what shows, up for a negative dir and
// down for a positive one.
func (v *Viewport) more(dir int) bool {
	if dir < 0 {
		return v.scroll.First > 0
	}
	return v.scroll.First+v.scroll.Shown < v.scroll.Total
}

// rowOn returns the row drawn on line y of the body.
func (v *Viewport) rowOn(y int) (int, bool) {
	s := v.scroll
	y -= s.Top
	if v.rows != nil || y < 0 || y >= s.Shown {
		return 0, false
	}
	line := s.First + y
	if v.stops == nil {
		return line, true
	}
	i := slices.IndexFunc(v.stops, func(r Span) bool { return line >= r.First && line < r.First+r.Shown })
	return i, i >= 0
}

// RowsShown is how many rows the last draw showed that the cursor stops on,
// which is what a page is measured in: see [MoveCursor].
func (v *Viewport) RowsShown() int {
	switch s := v.scroll; {
	case v.rows != nil:
		return s.Rows.Shown
	case v.stops != nil:
		n := 0
		for _, row := range v.stops {
			if row.First >= s.First && row.First < s.First+s.Shown {
				n++
			}
		}
		return n
	default:
		return s.Shown
	}
}

// Scroll implements [Scroller].
func (v *Viewport) Scroll() Scroll { return v.scroll }

// ScrollTo implements [Scroller]. A list placed by
// [Viewport.PlaceRows] scrolls to the row line first falls in, or to the
// next row when that is no further down than it was, so a line's
// scroll down always moves a row.
func (v *Viewport) ScrollTo(first int) {
	s := &v.scroll
	v.free = true
	if r := v.rows; r != nil && len(r.starts) > 1 {
		i := 0
		for i+1 < len(r.starts)-1 && r.starts[i+1] <= first {
			i++
		}
		if first > s.First && i <= r.first {
			i = r.first + 1
		}
		r.first = max(0, min(i, r.last))
		s.First = r.starts[r.first]
		return
	}
	s.First = max(0, min(first, s.Total-s.Shown))
}

// Follow makes the list show the cursor again when it next draws, as a
// key does even when it leaves the cursor where it is. A click before the key
// is no half of a double click after it.
func (v *Viewport) Follow() { v.free, v.held, v.clicks = false, false, Clicks{} }
