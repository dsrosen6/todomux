package textfield

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// An Area is text of several lines with a cursor, wrapped to its width:
// a Text value on the task page. Enter, which the owner's keymap context
// leaves to it, breaks the line. Its zero value is empty.
type Area struct {
	text []rune
	pos  int // cursor, 0..len(text)
	// width is the width last drawn, which up and down move through.
	width int
}

// NewArea returns an area holding s with the cursor at the end. Line
// breaks are kept, "\r\n" and "\r" becoming "\n".
func NewArea(s string) Area {
	r := []rune(lineBreaks(s))
	return Area{text: r, pos: len(r)}
}

// OpenArea returns an area on s, which opens as at says.
func OpenArea(s string, at widget.EditAt) Area {
	a := NewArea(s)
	switch at {
	case widget.AtStart:
		a.pos = 0
	case widget.Cleared:
		a = NewArea("")
	}
	return a
}

// lineBreaks turns "\r\n" and "\r" into "\n".
func lineBreaks(s string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}

// Value returns the text.
func (a Area) Value() string { return string(a.text) }

// Key applies a key: typed text is inserted at the cursor and enter
// breaks the line; backspace and delete edit; left and right move a
// character, up and down a row of the wrapped text, and home and end
// to the ends of the line. Other keys are ignored.
func (a *Area) Key(msg tea.KeyPressMsg) {
	k := msg.Key()
	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		a.insert(k.Text)
		return
	}
	switch k.Code {
	case tea.KeyEnter:
		a.insert("\n")
	case tea.KeyBackspace:
		if a.pos > 0 {
			a.text = slices.Delete(a.text, a.pos-1, a.pos)
			a.pos--
		}
	case tea.KeyDelete:
		if a.pos < len(a.text) {
			a.text = slices.Delete(a.text, a.pos, a.pos+1)
		}
	case tea.KeyLeft:
		a.pos = max(0, a.pos-1)
	case tea.KeyRight:
		a.pos = min(len(a.text), a.pos+1)
	case tea.KeyHome:
		for a.pos > 0 && a.text[a.pos-1] != '\n' {
			a.pos--
		}
	case tea.KeyEnd:
		for a.pos < len(a.text) && a.text[a.pos] != '\n' {
			a.pos++
		}
	case tea.KeyUp:
		a.vertical(-1)
	case tea.KeyDown:
		a.vertical(1)
	}
}

// vertical moves the cursor dir rows of the wrapped text up or down,
// keeping its column as near as the row allows.
func (a *Area) vertical(dir int) {
	rows := wrapRows(a.text, a.width)
	r := cursorRow(rows, a.pos)
	to := r + dir
	if to < 0 || to >= len(rows) {
		return
	}
	col := ansi.StringWidth(string(a.text[rows[r].start:a.pos]))
	row := rows[to]
	end := row.end
	if !row.last && end > row.start {
		end-- // the row's end is where the next row starts
	}
	a.pos = row.start
	for a.pos < end && ansi.StringWidth(string(a.text[row.start:a.pos+1])) <= col {
		a.pos++
	}
}

// Paste inserts s at the cursor, keeping its line breaks.
func (a *Area) Paste(s string) { a.insert(lineBreaks(s)) }

func (a *Area) insert(s string) {
	r := []rune(s)
	a.text = slices.Insert(a.text, a.pos, r...)
	a.pos += len(r)
}

// Delete is [Field.Delete].
func (a *Area) Delete(action keymap.Action) {
	switch action {
	case keymap.DeleteWord:
		a.DeleteWord()
	case keymap.DeleteToStart:
		a.DeleteToStart()
	}
}

// DeleteToStart deletes from the cursor back to the start of its line, however
// many rows that wraps onto. At the start of a line it does nothing.
func (a *Area) DeleteToStart() {
	i := a.pos
	for i > 0 && a.text[i-1] != '\n' {
		i--
	}
	a.text = slices.Delete(a.text, i, a.pos)
	a.pos = i
}

// DeleteWord deletes the word before the cursor and any spaces after it,
// as ctrl+w does in a shell; at the start of a line it joins the line to
// the one before.
func (a *Area) DeleteWord() {
	i := a.pos
	if i > 0 && a.text[i-1] == '\n' {
		i--
	} else {
		for i > 0 && a.text[i-1] != '\n' && unicode.IsSpace(a.text[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(a.text[i-1]) {
			i--
		}
	}
	a.text = slices.Delete(a.text, i, a.pos)
	a.pos = i
}

// View renders the text wrapped to width cells, a line per row, as
// [Wrap] wraps it, with the cursor in reverse video. A space that hangs
// past the width is left out, unless the cursor is on it, so no line is
// wider than width. It remembers width for moving up and down.
func (a *Area) View(width int) []string {
	a.width = width
	rows := wrapRows(a.text, width)
	r := cursorRow(rows, a.pos)
	out := make([]string, 0, len(rows)+1)
	for i, row := range rows {
		s := string(a.text[row.start:row.end])
		switch {
		case i != r:
			out = append(out, a.fit(s))
		case a.past(row):
			// No room for the cursor at the row's end: it starts a line
			// of its own.
			out = append(out, string(a.text[row.start:a.pos]), widget.Cursor.Render(" ")+string(a.text[a.pos:row.end]))
		default:
			under, after := " ", ""
			if a.pos < row.end {
				under, after = string(a.text[a.pos]), string(a.text[a.pos+1:row.end])
				if a.fit(s) != s && after != "" {
					after = after[:len(after)-1] // the space that hangs
				}
			}
			out = append(out, string(a.text[row.start:a.pos])+widget.Cursor.Render(under)+after)
		}
	}
	return out
}

// fit is the row s without the space that hangs past the width, if one
// does (see wrapLine).
func (a Area) fit(s string) string {
	if a.width > 0 && strings.HasSuffix(s, " ") && ansi.StringWidth(s) > a.width {
		return s[:len(s)-1]
	}
	return s
}

// past reports whether the cursor, on row, is at or past the width, so
// [Area.View] draws it on a line of its own.
func (a Area) past(r row) bool {
	return a.width > 0 && ansi.StringWidth(string(a.text[r.start:a.pos])) >= a.width
}

// CursorRow is the row of [Area.View]'s lines the cursor is on, at the
// width last drawn.
func (a Area) CursorRow() int {
	rows := wrapRows(a.text, a.width)
	r := cursorRow(rows, a.pos)
	if a.past(rows[r]) {
		r++
	}
	return r
}

// Wrap breaks s into lines at most width cells wide: at its line breaks,
// and after the last space that fits, or in mid-word when a word is
// longer than a line. An empty s is one empty line. A width of 0 or less
// breaks only at line breaks. It wraps as an [Area] does, so text keeps
// its shape when it opens for editing.
func Wrap(s string, width int) []string {
	text := []rune(lineBreaks(s))
	rows := wrapRows(text, width)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(text[r.start:r.end])
	}
	return out
}

// WrapUpTo is [Wrap] without the spaces lines end with, which an [Area]
// keeps for its cursor, keeping at most limit lines, the last cut short
// with … when more follow; a limit of 0 or less keeps them all. It is how
// a wrapped Table cell or Checklist title shows (see [todo.Wrap]).
func WrapUpTo(s string, width, limit int) []string {
	lines := Wrap(s, width)
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	if limit > 0 && len(lines) > limit {
		last := strings.TrimRight(ansi.Truncate(lines[limit-1], max(0, width-1), ""), " ")
		lines = append(lines[:limit-1], last+"…")
	}
	return lines
}

// FirstLine is s up to its first line break, with "…" after it when more
// lines follow: how a multi-line Text value shows on one line.
func FirstLine(s string) string {
	first, rest, ok := strings.Cut(lineBreaks(s), "\n")
	if !ok || strings.TrimSpace(rest) == "" {
		return first
	}
	return first + " …"
}

// ellipsis ends a value cut short.
const ellipsis = '…'

// Origins says which rune of value each rune of lines is, where lines are
// value as drawn: wrapped, cut short with …, or its first line only (see
// [WrapUpTo] and [FirstLine]). A … that isn't value's own is the first rune
// of what was cut off, and cut is set. A rune that is none of value's, such as
// a space added, is -1, and so is all that follows one value doesn't have.
func Origins(value string, lines []string) (origins [][]int, cut bool) {
	// Drawing drops or adds only spaces, line breaks and the …, so the
	// other runes of the lines are the value's, in order.
	text := []rune(value)
	origins = make([][]int, len(lines))
	at, lost := 0, false
	for i, l := range lines {
		runes := []rune(l)
		origins[i] = slices.Repeat([]int{-1}, len(runes))
		for j, r := range runes {
			if lost {
				continue
			}
			if unicode.IsSpace(r) {
				if at < len(text) && unicode.IsSpace(text[at]) {
					origins[i][j] = at
					at++
				}
				continue
			}
			for at < len(text) && unicode.IsSpace(text[at]) {
				at++
			}
			last := i == len(lines)-1 && j == len(runes)-1
			switch {
			case last && r == ellipsis && strings.TrimSpace(string(text[at:])) != string(ellipsis):
				if at < len(text) {
					origins[i][j], cut = at, true
				}
			case at >= len(text) || text[at] != r:
				lost = true // not drawn as it is
			default:
				origins[i][j] = at
				at++
			}
		}
	}
	return origins, cut
}

// row is one row of wrapped text: text[start:end], without a line break.
// last is set on the last row of its line.
type row struct {
	start, end int
	last       bool
}

// wrapRows wraps text to width cells: see [Wrap].
func wrapRows(text []rune, width int) []row {
	var rows []row
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\n' {
			continue
		}
		rows = append(rows, wrapLine(text, start, i, width)...)
		start = i + 1
	}
	return rows
}

// wrapLine wraps the line text[start:end].
func wrapLine(text []rune, start, end, width int) []row {
	var rows []row
	for {
		if width <= 0 || ansi.StringWidth(string(text[start:end])) <= width {
			return append(rows, row{start: start, end: end, last: true})
		}
		// cut is the first rune that doesn't fit.
		cut, w := start, 0
		for cut < end {
			rw := ansi.StringWidth(string(text[cut]))
			if w+rw > width {
				break
			}
			w += rw
			cut++
		}
		cut = max(cut, start+1) // a rune wider than the line still goes
		// Break after the last space that fits; a space just past the
		// width hangs at the row's end, unseen. A word longer than the
		// line breaks where it reaches the edge.
		brk := cut
		if unicode.IsSpace(text[cut]) {
			brk = cut + 1
		} else {
			for j := cut; j > start+1; j-- {
				if unicode.IsSpace(text[j-1]) {
					brk = j
					break
				}
			}
		}
		rows = append(rows, row{start: start, end: brk})
		start = brk
	}
}

// cursorRow is the index of the row pos is on: at a row's end, the row
// after it, unless the row ends its line.
func cursorRow(rows []row, pos int) int {
	for i, r := range rows {
		if pos >= r.start && (pos < r.end || (pos == r.end && r.last)) {
			return i
		}
	}
	return len(rows) - 1
}
