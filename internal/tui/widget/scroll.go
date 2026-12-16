package widget

import "fmt"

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

// Position is the lines shown, as the frame writes them: "11–61 of 120".
func (s Scroll) Position() string {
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
}

// Place lays out a list of total lines in room lines, starting top lines
// down the body, with the cursor on line cursor (-1 for none), and returns
// the first line to draw. Call it as the list draws. With no room, no
// line shows.
func (v *Viewport) Place(cursor, total, room, top int) int {
	if cursor != v.cursor {
		v.cursor, v.free = cursor, false
	}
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
	}
	first = max(first, 0)
	v.scroll = Scroll{First: first, Shown: min(room, max(total-first, 0)), Total: total, Top: top}
	return first
}

// SetLines records how many body lines the lines placed take, when that
// isn't one each: see [Scroll.Lines]. Call it after Place.
func (v *Viewport) SetLines(n int) { v.scroll.Lines = n }

// First is the first line shown, as last placed.
func (v *Viewport) First() int { return v.scroll.First }

// Scroll implements [Scroller].
func (v *Viewport) Scroll() Scroll { return v.scroll }

// ScrollTo implements [Scroller].
func (v *Viewport) ScrollTo(first int) {
	s := &v.scroll
	s.First = max(0, min(first, s.Total-s.Shown))
	v.free = true
}

// Follow makes the list show the cursor again when it next draws, as a
// key does even when it leaves the cursor where it is.
func (v *Viewport) Follow() { v.free = false }
