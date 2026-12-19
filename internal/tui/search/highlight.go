package search

import (
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// ellipsis ends a value cut short.
const ellipsis = '…'

// Marks returns which runes of each of lines to highlight, where lines
// are value as drawn: wrapped, cut short with …, or its first line only.
// When matched letters are in the part cut off, the … is marked for
// them. It returns nil when nothing is to be highlighted.
func (s *Search) Marks(value string, lines []string) [][]bool {
	if !s.searches() {
		return nil
	}
	matched := s.query.marks(value)
	if matched == nil {
		return nil
	}
	// Drawing drops or adds only spaces, line breaks and the …, so the
	// other runes of the lines are the value's, in order.
	text := []rune(value)
	out := make([][]bool, len(lines))
	at := 0
	for i, l := range lines {
		runes := []rune(l)
		out[i] = make([]bool, len(runes))
		for j, r := range runes {
			if unicode.IsSpace(r) {
				continue
			}
			for at < len(text) && unicode.IsSpace(text[at]) {
				at++
			}
			last := i == len(lines)-1 && j == len(runes)-1
			if last && r == ellipsis && strings.TrimSpace(string(text[at:])) != string(ellipsis) {
				out[i][j] = slices.Contains(matched[at:], true)
				break
			}
			if at >= len(text) || text[at] != r {
				return out // not drawn as it is: leave the rest plain
			}
			out[i][j] = matched[at]
			at++
		}
	}
	return out
}

// Match is how the letters of text in style that the search matched are
// drawn, at being set where the cursor is: in place, the match there stands
// out from the others.
func (s *Search) Match(style lipgloss.Style, at bool) lipgloss.Style {
	if at && s.inPlace {
		return widget.CurrentMatch(style)
	}
	return widget.Match(style)
}

// Paint renders line in style, with the runes marked (see
// [Search.Marks]) in match. marks starts lead runes into the
// line, past any padding before the text. A character made of several
// runes is never split: it is highlighted whole.
func Paint(line string, lead int, marks []bool, style, match lipgloss.Style) string {
	if !slices.Contains(marks, true) {
		return style.Render(line)
	}
	lit := func(i int) bool { return i >= lead && i-lead < len(marks) && marks[i-lead] }
	var b, run strings.Builder
	on := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		st := style
		if on {
			st = match
		}
		b.WriteString(st.Render(run.String()))
		run.Reset()
	}
	i := 0
	for rest := line; rest != ""; {
		c, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		if c == "" {
			c = rest
		}
		rest = rest[len(c):]
		hit := false
		for range c {
			hit = hit || lit(i)
			i++
		}
		if hit != on {
			flush()
			on = hit
		}
		run.WriteString(c)
	}
	flush()
	return b.String()
}
