// Package textfield is text entry: a single-line [Field] for titles,
// names and values, and a multi-line [Area] for a Text value on the task
// page, with [Wrap] to lay text out the way an Area does.
//
// It only edits text. Saving, cancelling, and deleting a word or back to the
// start of the line are actions the keymap resolves (in the Editing context).
// The owner carries out the first two and passes the others on (see
// [Field.Delete]); the field receives just the keys left over.
//
// In a keymap that is like Vim both have Vim's modes, which the app turns on:
// see [Editor].
package textfield

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// A Field is a line of text with a cursor. Its zero value is empty.
type Field struct {
	buffer
}

// New returns a field holding s with the cursor at the end.
func New(s string) Field {
	r := []rune(s)
	return Field{buffer{text: r, pos: len(r)}}
}

// Open returns a field on s, which opens as at says.
func Open(s string, at widget.EditAt) Field {
	f := New(s)
	switch at {
	case widget.AtStart:
		f.pos = 0
	case widget.Cleared:
		f = Field{}
	case widget.AtText:
		f.vim.toText = true
	}
	return f
}

// Key applies a key: typed text is inserted at the cursor; backspace,
// delete, left, right, home and end edit and move. Other keys are ignored.
// With modes on it is a command in normal and visual mode (see [Editor]).
func (f *Field) Key(msg tea.KeyPressMsg) { f.key(msg) }

// Paste inserts s at the cursor, with line breaks turned into spaces.
func (f *Field) Paste(s string) { f.paste(s) }

// View renders the field in width cells, scrolled so the cursor and what
// follows it are visible, as [buffer.draw] draws it.
func (f Field) View(width int) string {
	if width <= 0 {
		return ""
	}
	// Scroll by whole runes so the cursor stays on screen, with some of what
	// follows it: the last cell is a … when there is more.
	at, after := " ", 0
	if f.pos < len(f.text) {
		at = string(f.text[f.pos])
		after = min(ansi.StringWidth(string(f.text[f.pos+1:])), max(1, width/3))
	}
	start := 0
	for ansi.StringWidth(string(f.text[start:f.pos])+at)+after > width && start < f.pos {
		start++
	}
	return widget.Fit(f.draw(start, len(f.text), true), width)
}
