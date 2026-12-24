package textfield

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// buffer is what a [Field] and an [Area] have in common: text with a cursor,
// and Vim's modes over it. A change makes a new text rather than writing into
// the old, so copies of a field don't change with it, nor do the texts that
// undoing goes back to.
type buffer struct {
	text []rune
	pos  int // cursor, 0..len(text)
	// lines is set where the text may have several lines.
	lines bool
	// width is the width an Area was last drawn at, which up and down move
	// through.
	width int

	vim vim
}

// Value returns the text.
func (b buffer) Value() string { return string(b.text) }

// key applies a key that no action is bound to.
func (b *buffer) key(msg tea.KeyPressMsg) {
	if b.vim.memory != nil {
		b.modalKey(msg)
		return
	}
	b.typeKey(msg)
}

// typeKey applies a key as typing does, without modes or in insert mode.
func (b *buffer) typeKey(msg tea.KeyPressMsg) {
	k := msg.Key()
	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		b.edit(typed{text: k.Text})
		return
	}
	switch k.Code {
	case tea.KeyEnter:
		if b.lines {
			b.edit(typed{text: "\n"})
		}
	case tea.KeyBackspace:
		b.edit(typed{do: backspace})
	case tea.KeyDelete:
		b.edit(typed{do: deleteNext})
	case tea.KeyLeft:
		b.move(max(0, b.pos-1))
	case tea.KeyRight:
		b.move(min(len(b.text), b.pos+1))
	case tea.KeyHome:
		b.move(b.lineStart(b.pos))
	case tea.KeyEnd:
		b.move(b.lineEnd(b.pos))
	case tea.KeyUp:
		if b.lines {
			b.move(b.vertical(-1, b.column()))
		}
	case tea.KeyDown:
		if b.lines {
			b.move(b.vertical(1, b.column()))
		}
	}
}

// paste puts pasted text at the cursor. In normal mode it goes before the
// cursor's character, or after it when that ends its line, and in visual mode
// in place of the selection.
func (b *buffer) paste(s string) {
	if b.vim.memory != nil && b.vim.mode != Insert {
		b.modalPaste(s)
		return
	}
	b.edit(typed{text: s})
}

// Delete carries out a, one of the actions that delete text in a field:
// [keymap.DeleteWord] or [keymap.DeleteToStart]. In normal and visual mode,
// where Vim has other uses for their keys, they do nothing.
func (b *buffer) Delete(a keymap.Action) {
	if b.vim.memory != nil && b.vim.mode != Insert {
		b.vim.keys = nil
		return
	}
	switch a {
	case keymap.DeleteWord:
		b.edit(typed{do: deleteWord})
	case keymap.DeleteToStart:
		b.edit(typed{do: deleteToStart})
	}
}

// typed is one step of typing, kept so that it can be repeated: text put at
// the cursor, or do.
type typed struct {
	text string
	do   deletion
}

// deletion is a way to delete text while typing.
type deletion int

const (
	backspace deletion = iota + 1
	deleteNext
	// deleteWord deletes the word before the cursor and any spaces after
	// it, as ctrl+w does in a shell; at the start of a line it joins the
	// line to the one before.
	deleteWord
	// deleteToStart deletes from the cursor back to the start of its line,
	// however many rows that wraps onto. At the start of a line it does
	// nothing.
	deleteToStart
)

// edit carries out a step of typing, noting it where there are modes.
func (b *buffer) edit(t typed) {
	b.note(t)
	b.apply(t)
}

func (b *buffer) apply(t typed) {
	switch t.do {
	case backspace:
		if b.pos > 0 {
			b.replace(b.pos-1, b.pos, nil)
		}
	case deleteNext:
		if b.pos < len(b.text) {
			b.replace(b.pos, b.pos+1, nil)
		}
	case deleteWord:
		i := b.pos
		if i > 0 && b.text[i-1] == '\n' {
			i--
		} else {
			for i > 0 && b.text[i-1] != '\n' && unicode.IsSpace(b.text[i-1]) {
				i--
			}
			for i > 0 && !unicode.IsSpace(b.text[i-1]) {
				i--
			}
		}
		b.replace(i, b.pos, nil)
	case deleteToStart:
		b.replace(b.lineStart(b.pos), b.pos, nil)
	default:
		b.replace(b.pos, b.pos, b.clean(t.text))
	}
}

// clean is s as the text can hold it: with its line breaks as "\n", or as
// spaces where there is only one line.
func (b *buffer) clean(s string) []rune {
	s = lineBreaks(s)
	if !b.lines {
		s = strings.ReplaceAll(s, "\n", " ")
	}
	return []rune(s)
}

// replace puts with in place of text[from:to], and the cursor after it.
func (b *buffer) replace(from, to int, with []rune) {
	b.text = slices.Concat(b.text[:from], with, b.text[to:])
	b.pos = from + len(with)
}

// lineStart is where the line p is on starts.
func (b *buffer) lineStart(p int) int {
	for p > 0 && b.text[p-1] != '\n' {
		p--
	}
	return p
}

// lineEnd is where the line p is on ends: at its line break, or the end of
// the text.
func (b *buffer) lineEnd(p int) int {
	for p < len(b.text) && b.text[p] != '\n' {
		p++
	}
	return p
}

// column is how many cells into its row of the wrapped text the cursor is.
func (b *buffer) column() int {
	rows := wrapRows(b.text, b.width)
	return ansi.StringWidth(string(b.text[rows[cursorRow(rows, b.pos)].start:b.pos]))
}

// vertical is where the cursor goes moving n rows of the wrapped text down,
// or up when n is negative: as near column col as the row it gets to allows.
// It goes no further than the first or last row.
func (b *buffer) vertical(n, col int) int {
	rows := wrapRows(b.text, b.width)
	r := cursorRow(rows, b.pos)
	to := max(0, min(r+n, len(rows)-1))
	if to == r {
		return b.pos
	}
	row := rows[to]
	end := row.end
	if !row.last && end > row.start {
		end-- // the row's end is where the next row starts
	}
	p := row.start
	for p < end && ansi.StringWidth(string(b.text[row.start:p+1])) <= col {
		p++
	}
	return p
}

// draw renders text[from:to], all on one row, with what is selected and the
// cursor: a block in reverse video, or in insert mode a bar, which the app
// draws at the cell marked for it ([widget.BarCursor]). eol is set where a
// line ends at to, or the text does, so that the cursor may be after it.
func (b *buffer) draw(from, to int, eol bool) string {
	first, last := b.selection()
	selected := widget.CurrentMatch(lipgloss.NewStyle())
	cursor := widget.Cursor
	if b.vim.memory != nil && b.vim.mode == Insert {
		cursor = widget.BarCursor
	}
	var s strings.Builder
	for i := from; i < to; {
		if i == b.pos {
			s.WriteString(cursor.Render(string(b.text[i])))
			i++
			continue
		}
		in := i >= first && i < last
		j := i + 1
		for j < to && j != b.pos && (j >= first && j < last) == in {
			j++
		}
		if run := string(b.text[i:j]); in {
			s.WriteString(selected.Render(run))
		} else {
			s.WriteString(run)
		}
		i = j
	}
	switch {
	case !eol:
	case b.pos == to:
		s.WriteString(cursor.Render(" "))
	case to >= first && to < last && (b.width <= 0 || ansi.StringWidth(string(b.text[from:to])) < b.width):
		s.WriteString(selected.Render(" ")) // the line break
	}
	return s.String()
}
