package search

import (
	"slices"
	"unicode"

	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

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
	text := []rune(value)
	origins, cut := textfield.Origins(value, lines)
	out := make([][]bool, len(lines))
	for i, line := range origins {
		out[i] = make([]bool, len(line))
		for j, at := range line {
			switch {
			case at < 0 || unicode.IsSpace(text[at]):
			case cut && i == len(lines)-1 && j == len(line)-1:
				out[i][j] = slices.Contains(matched[at:], true)
			default:
				out[i][j] = matched[at]
			}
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
// [Search.Marks]) in match. A character made of several runes is never
// split: it is highlighted whole.
func Paint(line string, marks []bool, style, match lipgloss.Style) string {
	if !slices.Contains(marks, true) {
		return style.Render(line)
	}
	return widget.PaintRunes(line, func(from, to int) bool { return Marked(marks, from, to) }, func(on bool) lipgloss.Style {
		if on {
			return match
		}
		return style
	})
}

// Marked reports whether any of the runes from to to (exclusive) of a line
// is marked.
func Marked(marks []bool, from, to int) bool {
	to = min(len(marks), to)
	return from < to && slices.Contains(marks[from:to], true)
}
