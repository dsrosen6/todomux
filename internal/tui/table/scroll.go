package table

import (
	"fmt"
	"slices"
	"time"

	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Column layout and sideways scrolling. Columns keep their own widths
// (see widths.go), a gap apart with a divider in the middle of each gap.
// A view may pin a leading run of columns (see [todo.View.Pin]): they stay
// at the left edge, a heavier divider after them, and take at most half
// the body, so at least half is left to scroll in: beyond that the widest
// of them is cut short first, down to minPinned, and only then do they
// stop being pinned from the right, scrolling with the rest (see
// [fitPinned]). The last column always scrolls. The rest scroll sideways
// a whole column at a time; the scrollbar and the ‹N and N› markers count
// only them. The last column takes whatever is empty to its right in the
// current view: all the spare space when the table fits, the gap left
// after scrolling to the end when it doesn't. Its own width is the least
// it takes, and it has no divider.
//
// The table follows the cursor's column, scrolling as little as shows it,
// until the wheel or the scrollbar scroll it away; a key brings it back.
// While a border is dragged it doesn't scroll at all, so the border stays
// under the mouse.

// placement is where a table's columns go across a body.
type placement struct {
	// width is the body's width.
	width int
	// widths are the widths the columns are drawn at: the last one
	// filling, pinned ones cut short to fit (see [fitPinned]); a column scrolled out of
	// view keeps its own.
	widths []int
	// spans are where each column is drawn, cut short at the body's
	// right edge; a column out of view has an empty span.
	spans []span
	// dividers are where the divider after each column is drawn, or -1
	// when it isn't: after the last column, or out of view.
	dividers []int
	// pinned is how many columns stay pinned (those that fit), and edge
	// the last of them, whose divider is the heavier one, or -1.
	pinned, edge int
	// first is the first scrolling column shown, so first-pinned are out
	// of view on the left; after counts those cut short or out of view
	// on the right.
	first, after int
	// side is what of the scrolling columns shows across, in cells.
	side widget.Scroll
	// starts are where each scrolling column starts, in cells from the
	// first one's start; last is the furthest first goes.
	starts []int
	last   int
}

// scrolling is where a table was scrolled when it last drew, and what may
// move it.
type scrolling struct {
	// first is the first column shown; cursor is the cursor's column.
	first, cursor int
	// free is set while the table is scrolled away from the cursor: it
	// stays where it is rather than showing the cursor's column.
	free bool
	// hold is set while a border is dragged: nothing scrolls.
	hold bool
	// stepped is when the wheel last scrolled a column, and dir which
	// way: see [wheelInterval].
	stepped time.Time
	dir     int
}

// wheelInterval is the least time between two columns scrolled by the
// wheel in the same direction. A trackpad swipe or one notch of a
// sideways wheel sends a burst of events; a column per event scrolls far
// too fast to stop where you mean to, so events inside the interval are
// dropped.
const wheelInterval = 80 * time.Millisecond

func leftMarker(n int) string  { return fmt.Sprintf("‹%d", n) }
func rightMarker(n int) string { return fmt.Sprintf(" %d›", n) }

// place lays out columns of the given widths in a body width cells wide,
// the first pinned of them pinned to its left edge.
func place(own []int, width, pinned int, s scrolling) placement {
	n := len(own)
	ws := append([]int(nil), own...)
	p := placement{
		width:    width,
		spans:    make([]span, n),
		dividers: make([]int, n),
		starts:   make([]int, n),
		edge:     -1,
	}
	for i := range p.dividers {
		p.dividers[i] = -1
	}
	if n == 0 {
		return p
	}

	// The pinned columns, from the margin, each with its divider, ending
	// with the heavier one's gap by half the body.
	// Those that don't fit scroll with the rest, so they stay in reach.
	p.pinned = fitPinned(ws[:max(0, min(pinned, n-1))], width)
	x := margin
	for i := range p.pinned {
		w := ws[i]
		p.spans[i] = span{x, x + w}
		p.dividers[i] = x + w + 1
		p.edge = i
		x += w + gap
	}
	room := width - x

	sx := 0
	for i := p.pinned; i < n; i++ {
		p.starts[i] = sx
		sx += ws[i] + gap
	}
	total := p.starts[n-1] + ws[n-1]
	// The furthest the table scrolls: to the first column from which
	// the rest fit.
	p.last = n - 1
	for i := p.pinned; i < n; i++ {
		if total-p.starts[i] <= room {
			p.last = i
			break
		}
	}

	first := max(p.pinned, min(s.first, n-1))
	if !s.hold {
		if c := s.cursor; !s.free && c >= p.pinned && c < n {
			first = min(first, c)
			for first < c && p.starts[c]+ws[c]-p.starts[first] > room {
				first++
			}
		}
		first = min(first, p.last)
	}
	p.first = first
	for i := first; i < n; i++ {
		if p.starts[i]-p.starts[first]+ws[i] > room {
			p.after++
		}
	}
	ws[n-1] = max(ws[n-1], room-(p.starts[n-1]-p.starts[first]))
	p.widths = ws
	if room > 0 {
		p.side = widget.Scroll{First: p.starts[first], Shown: room, Total: total}
	}

	for i := first; i < n && x < width; i++ {
		p.spans[i] = span{x, min(x+ws[i], width)}
		if d := x + ws[i] + 1; i < n-1 && d < width {
			p.dividers[i] = d
		}
		x += ws[i] + gap
	}
	return p
}

// minPinned is the narrowest the pinned columns are cut to, the widest
// first, before one of them is left out.
const minPinned = 12

// pinnedRoom is how many cells k pinned columns may take between them, in
// a body width cells wide: half of it, less the margin and their gaps.
func pinnedRoom(width, k int) int { return width/2 - margin - k*gap }

// fitPinned fits the pinned columns of widths ws into half a body width
// cells wide, cutting the widest first a cell at a time, down to
// minPinned, and leaving columns out from the right when that isn't
// enough. It returns how many show, their widths cut in ws. A first column
// that doesn't fit even at minPinned is cut to what there is.
func fitPinned(ws []int, width int) int {
	for k := len(ws); k > 0; k-- {
		run := slices.Clone(ws[:k])
		if shrinkWidest(run, sum(run)-pinnedRoom(width, k), -1) == 0 {
			copy(ws, run)
			return k
		}
	}
	if len(ws) > 0 && pinnedRoom(width, 1) >= 1 {
		ws[0] = min(ws[0], pinnedRoom(width, 1))
		return 1
	}
	return 0
}

// shrinkWidest takes excess cells from the widths ws, a cell at a time
// from the widest wider than minPinned (the first of equals), leaving
// ws[keep] as it is (-1 for none). It returns the cells it couldn't take.
func shrinkWidest(ws []int, excess, keep int) int {
	for excess > 0 {
		j := -1
		for i, w := range ws {
			if i != keep && w > minPinned && (j < 0 || w > ws[j]) {
				j = i
			}
		}
		if j < 0 {
			break
		}
		ws[j]--
		excess--
	}
	return max(excess, 0)
}

func sum(ns []int) int {
	t := 0
	for _, n := range ns {
		t += n
	}
	return t
}

// shown reports whether column i is on screen.
func (p placement) shown(i int) bool { return p.spans[i].end > p.spans[i].start }

// leftmost is the first column drawn, next to the margin.
func (p placement) leftmost() int {
	if p.edge >= 0 {
		return 0
	}
	return p.first
}

// next is the column drawn after column i.
func (p placement) next(i int) int {
	if i == p.edge {
		return p.first
	}
	return i + 1
}

// nearest returns the scrolling column whose start is nearest cell x,
// as counted in p.side, within how far the table scrolls.
func (p placement) nearest(x int) int {
	best := -1
	for i := p.pinned; i <= p.last && i < len(p.starts); i++ {
		if best < 0 || abs(p.starts[i]-x) < abs(p.starts[best]-x) {
			best = i
		}
	}
	return max(best, p.pinned)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
