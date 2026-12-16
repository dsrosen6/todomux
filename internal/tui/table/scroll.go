package table

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"
)

// Horizontal scrolling. The pinned columns (Done, when shown, then Title)
// always show on the left. The rest scroll one whole column at a time so
// that the cursor's column is on screen, with ‹N and +N› markers in the
// header counting the columns off-screen on each side. A column is never
// left out for want of space unless scrolling past it.

// placement is where a table's columns go across a body.
type placement struct {
	// widths and spans are per column; a column scrolled out of view has
	// width 0 and an empty span.
	widths []int
	spans  []span
	// first and last bound the scrolling columns shown: [first, last).
	first, last int
	// before and after count the scrolling columns off-screen on the left
	// and right; left and right are where their markers go, if any.
	before, after int
	left, right   span
}

func leftMarker(n int) string  { return fmt.Sprintf("‹%d", n) }
func rightMarker(n int) string { return fmt.Sprintf("+%d›", n) }

// place lays out columns of the given natural widths in a body width
// cells wide. The first pin columns are pinned, the last of them Title,
// which takes the space left over (at least minTitle, unless the pinned
// columns alone don't fit). first is the first scrolling column shown last
// time, and cursor the column under the cursor: the result scrolls as
// little as it can to show it.
func place(natural []int, pin, width, first, cursor int) placement {
	n := len(natural)
	fixed := margin // everything pinned but Title, gaps included
	for _, w := range natural[:pin-1] {
		fixed += w + gap
	}
	// need is the width the scrolling columns [a, b) take after Title,
	// markers included.
	need := func(a, b int) int {
		w := 0
		for _, cw := range natural[a:b] {
			w += gap + cw
		}
		if a > pin {
			w += gap + ansi.StringWidth(leftMarker(a-pin))
		}
		if b < n {
			w += gap + ansi.StringWidth(rightMarker(n-b))
		}
		return w
	}

	first = max(pin, min(first, n))
	region := width - fixed - minTitle
	switch {
	case need(pin, n) <= region:
		first = pin // everything fits
	case cursor >= pin:
		// The cursor's column shows even if Title must shrink for it.
		region = max(region, min(need(cursor, cursor+1), width-fixed-1))
		first = min(first, cursor)
		for first < cursor && need(first, cursor+1) > region {
			first++
		}
	}
	last := first
	for last < n && need(first, last+1) <= region {
		last++
	}
	// After a resize there may be room to bring back columns on the left.
	for last == n && first > pin && need(first-1, n) <= region {
		first--
	}
	if cursor >= pin && last <= cursor {
		last = cursor + 1 // it doesn't fit even alone: it is cut short
	}

	p := placement{
		widths: make([]int, n),
		spans:  make([]span, n),
		first:  first,
		last:   last,
		before: first - pin,
		after:  n - last,
	}
	copy(p.widths[:pin-1], natural)
	for i := first; i < last; i++ {
		p.widths[i] = natural[i]
	}
	title := width - fixed - need(first, last)
	p.widths[pin-1] = max(1, title)
	if over := 1 - title; over > 0 && last > first {
		p.widths[last-1] = max(1, p.widths[last-1]-over)
	}

	x := margin
	put := func(w int) span {
		s := span{x, x + w}
		x += w + gap
		return s
	}
	for i := range pin {
		p.spans[i] = put(p.widths[i])
	}
	if p.before > 0 {
		p.left = put(ansi.StringWidth(leftMarker(p.before)))
	}
	for i := first; i < last; i++ {
		p.spans[i] = put(p.widths[i])
	}
	if p.after > 0 {
		p.right = put(ansi.StringWidth(rightMarker(p.after)))
	}
	return p
}

// shown reports whether column i is on screen.
func (p placement) shown(i int) bool { return p.spans[i].end > p.spans[i].start }
