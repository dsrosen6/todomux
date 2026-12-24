package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
)

// Text fields that hold a value have Vim's insert, normal and visual modes in
// a keymap that is like Vim, unless the setting is off. The fields do the
// editing ([textfield.Editor]); here is what goes to them, and what shows of
// the modes outside them. Prompts, searches and the palette have none.

// vimModes reports whether text fields that hold a value have modes.
func (m *Model) vimModes() bool { return m.opts.vimModes && m.env.Keymap.LikeVim() }

// field is the open text field that holds a value, or nil.
func (m *Model) field() textfield.Editor {
	if top := m.stack()[0]; top != keymap.Editing && top != keymap.EditingLines {
		return nil
	}
	var in any
	if m.overlay != nil {
		in = m.overlay.overlay
	} else {
		_, in = m.focused()
	}
	if o, ok := in.(textfield.Owner); ok {
		return o.OpenField()
	}
	return nil
}

// setModes turns the open field's modes on, or off.
func (m *Model) setModes() {
	f := m.field()
	switch {
	case f == nil:
	case m.vimModes():
		f.SetModes(&m.typed)
	default:
		f.SetModes(nil)
	}
}

// fieldTakes reports whether msg goes to the open field whatever is bound to
// it. A key sequence under way goes on first.
func (m *Model) fieldTakes(msg tea.KeyPressMsg) bool {
	f := m.field()
	return f != nil && m.resolver.Pending() == "" && f.Takes(msg)
}

// copyTyped puts what was just yanked in a field on the system clipboard.
func (m *Model) copyTyped() tea.Cmd {
	text, ok := m.typed.TakeCopied()
	if !ok || text == "" {
		return nil
	}
	m.status = "Copied"
	return func() tea.Msg { return clipboardMsg(text) }
}

// leaveUpOrDown is what j and k do in normal mode of a field of one line: they
// save and close it as esc does, and go on to a row below or above in its list,
// so that the list and its fields read as one. A field that stays open, as its
// text isn't valid, and one that is in no list keep them from doing anything
// more. stack is the context stack the key was pressed in.
func (m *Model) leaveUpOrDown(stack []keymap.Context) tea.Cmd {
	rows := m.typed.TakeMoved()
	if rows == 0 || !slices.Contains(stack, keymap.List) {
		return nil
	}
	leave := m.action(keymap.LeaveEdit, 0)
	if m.stack()[0].IsText() {
		return leave
	}
	if rows < 0 {
		return tea.Batch(leave, m.action(keymap.CursorUp, -rows))
	}
	return tea.Batch(leave, m.action(keymap.CursorDown, rows))
}

// modeHints is hints as they are in the open field's mode: esc goes to normal
// mode from the others, and only from there leaves the field.
func (m *Model) modeHints(hints []hint, stack []keymap.Context) []hint {
	f := m.field()
	if f == nil || !m.vimModes() {
		return hints
	}
	esc := func(h hint) bool { return h.key == "esc" }
	if f.Mode() != textfield.Normal {
		hints = slices.DeleteFunc(hints, esc)
		return slices.Insert(hints, min(1, len(hints)), hint{"esc", "normal mode"})
	}
	if slices.ContainsFunc(hints, esc) {
		return hints
	}
	// What esc does beside another key, which was the one to be listed.
	for _, a := range []keymap.Action{keymap.LeaveEdit, keymap.SaveEdit} {
		if slices.Contains(m.env.Keymap.KeysFor(a, stack), "esc") {
			return slices.Insert(hints, min(1, len(hints)), hint{"esc", keymap.LeaveEdit.Description()})
		}
	}
	return hints
}

// modesHelp is what help says of the modes, where a text field that has them
// can be opened from. The words are short enough for an 80-column help to have
// two columns.
func modesHelp(bindings []keymap.Binding) []helpSection {
	opens := []keymap.Action{
		keymap.EditTask, keymap.EditCell, keymap.EditField, keymap.EditAtStart, keymap.EditAtEnd, keymap.ClearEdit, keymap.AddTask,
		keymap.RenameItem, keymap.RenameCanvas,
	}
	if !slices.ContainsFunc(bindings, func(b keymap.Binding) bool { return slices.Contains(opens, b.Action) }) {
		return nil
	}
	return []helpSection{{title: "Text fields, normal mode", entries: []helpEntry{
		{"esc", "normal mode; leave"},
		{"i, a, I, A", "insert"},
		{"o, O", "insert on new line"},
		{"h, l", "move"},
		{"j, k", "by line; next row"},
		{"w, b, e", "by word"},
		{"0, ^, $", "in the line"},
		{"gg, G", "first, last line"},
		{"f, F, t, T, ;, ,", "to a character"},
		{"d, dd, D", "delete"},
		{"c, cc, C", "change"},
		{"y, yy", "copy"},
		{"iw, a(, i\"", "what d, c, y take"},
		{"x, r, ~", "cut, replace, case"},
		{"J", "join lines"},
		{"p, P", "put after, before"},
		{"v, V", "select text, lines"},
		{"u, ctrl+r", "undo, redo"},
		{".", "repeat change"},
	}}}
}
