// Package textfield is text entry: a single-line [Field] for titles,
// names and values, and a multi-line [Area] for a Text value on the task
// page, with [Wrap] to lay text out the way an Area does.
//
// It only edits text. Saving, cancelling, and deleting a word or back to the
// start of the line are actions the keymap resolves (in the Editing context).
// The owner carries out the first two and passes the others on (see
// [Field.Delete]); the field receives just the keys left over.
package textfield

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// A Field is a line of text with a cursor. Its zero value is empty.
type Field struct {
	text []rune
	pos  int // cursor, 0..len(text)
}

// New returns a field holding s with the cursor at the end.
func New(s string) Field {
	r := []rune(s)
	return Field{text: r, pos: len(r)}
}

// Open returns a field on s, which opens as at says.
func Open(s string, at widget.EditAt) Field {
	f := New(s)
	switch at {
	case widget.AtStart:
		f.pos = 0
	case widget.Cleared:
		f = Field{}
	}
	return f
}

// Value returns the text.
func (f Field) Value() string { return string(f.text) }

// Key applies a key: typed text is inserted at the cursor; backspace,
// delete, left, right, home and end edit and move. Other keys are ignored.
func (f *Field) Key(msg tea.KeyPressMsg) {
	k := msg.Key()
	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		f.insert(k.Text)
		return
	}
	switch k.Code {
	case tea.KeyBackspace:
		if f.pos > 0 {
			f.text = append(f.text[:f.pos-1], f.text[f.pos:]...)
			f.pos--
		}
	case tea.KeyDelete:
		if f.pos < len(f.text) {
			f.text = append(f.text[:f.pos], f.text[f.pos+1:]...)
		}
	case tea.KeyLeft:
		f.pos = max(0, f.pos-1)
	case tea.KeyRight:
		f.pos = min(len(f.text), f.pos+1)
	case tea.KeyHome:
		f.pos = 0
	case tea.KeyEnd:
		f.pos = len(f.text)
	}
}

// Paste inserts s at the cursor, with line breaks turned into spaces.
func (f *Field) Paste(s string) {
	f.insert(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
}

func (f *Field) insert(s string) {
	r := []rune(s)
	f.text = append(f.text[:f.pos], append(r, f.text[f.pos:]...)...)
	f.pos += len(r)
}

// Delete carries out a, one of the actions that delete text in a field:
// [keymap.DeleteWord] or [keymap.DeleteToStart].
func (f *Field) Delete(a keymap.Action) {
	switch a {
	case keymap.DeleteWord:
		f.DeleteWord()
	case keymap.DeleteToStart:
		f.DeleteToStart()
	}
}

// DeleteToStart deletes everything before the cursor, as ctrl+u does in a
// shell.
func (f *Field) DeleteToStart() {
	f.text = append([]rune(nil), f.text[f.pos:]...)
	f.pos = 0
}

// DeleteWord deletes the word before the cursor and any spaces after it,
// as ctrl+w does in a shell.
func (f *Field) DeleteWord() {
	i := f.pos
	for i > 0 && unicode.IsSpace(f.text[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(f.text[i-1]) {
		i--
	}
	f.text = append(f.text[:i], f.text[f.pos:]...)
	f.pos = i
}

// View renders the field in width cells, scrolled so the cursor is
// visible. The cursor is drawn in reverse video.
func (f Field) View(width int) string {
	if width <= 0 {
		return ""
	}
	// Scroll by whole runes so the cursor cell stays on screen.
	start := 0
	for ansi.StringWidth(string(f.text[start:f.pos]))+1 > width && start < f.pos {
		start++
	}
	before := string(f.text[start:f.pos])
	under, after := " ", ""
	if f.pos < len(f.text) {
		under, after = string(f.text[f.pos]), string(f.text[f.pos+1:])
	}
	return widget.Fit(before+widget.Cursor.Render(under)+after, width)
}
