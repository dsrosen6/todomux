package textfield

import (
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// A Mode is one of Vim's modes.
type Mode int

const (
	// Insert types text. A field opens in it, but with [widget.AtText].
	Insert Mode = iota
	// Normal takes commands.
	Normal
	// Visual selects from where it started to the cursor, both included,
	// and VisualLine the whole lines from the one to the other.
	Visual
	VisualLine
)

// String is the mode's name as Vim shows it.
func (m Mode) String() string {
	return [...]string{"INSERT", "NORMAL", "VISUAL", "V-LINE"}[m]
}

// An Editor is an open text field with Vim's modes: a [Field] or an [Area].
//
// The app gives it its [Memory], which turns the modes on, and offers it each
// key before the keymap: those it Takes go to its Key, as do keys the keymap
// leaves unbound. The rest are actions as ever, so enter saves a line from any
// mode, and esc in normal mode leaves the field.
type Editor interface {
	// SetModes turns the modes on, with what is remembered from field to
	// field, or off if it is nil.
	SetModes(*Memory)
	// Mode is the mode the field is in.
	Mode() Mode
	// Takes reports whether the key is the field's own, whatever is bound to
	// it: esc, but in normal mode with nothing begun, and what may be a
	// command.
	Takes(tea.KeyPressMsg) bool
	// Pending is what is typed of a command so far, such as "2d".
	Pending() string
}

// An Owner is a widget or an overlay with text fields that hold the value of
// something. The ones that ask for something new, or search, have no modes.
type Owner interface {
	// OpenField returns the open one, or nil.
	OpenField() Editor
}

// Memory is what is remembered from one text field to the next: what was last
// yanked or deleted, the last change, and the last search for a character.
// The zero value is empty.
type Memory struct {
	yanked []rune
	lines  bool // whether yanked is whole lines, without the last's line break
	filled bool
	last   change
	find   command
	copied *string
	moved  int
}

// TakeCopied returns the text that has been yanked since it was last asked
// for, to put on the system clipboard, and whether there is any.
func (m *Memory) TakeCopied() (string, bool) {
	if m.copied == nil {
		return "", false
	}
	s := *m.copied
	m.copied = nil
	return s, true
}

// TakeMoved returns how many rows down j was to go in normal mode of a field of
// one line, or up for k as a negative number, since it was last asked for. The
// owner's list has those rows, so the field stays as it is.
func (m *Memory) TakeMoved() int {
	n := m.moved
	m.moved = 0
	return n
}

// change is a command that changed the text, with what was typed in the
// insert mode it went into.
type change struct {
	command command
	typed   []typed
	// span is how much a command on a selection covered, for repeating it.
	span span
}

// span is the size of a selection: how many line breaks are in it, and how
// many characters it has on its last line. whole is set for whole lines.
type span struct {
	breaks, tail int
	whole        bool
}

// vim is the state of a buffer's modes.
type vim struct {
	memory *Memory // nil while modes are off
	mode   Mode
	keys   []rune // the command typed so far
	anchor int    // where the selection started
	// toText has the modes start in normal mode, at the text's start.
	toText bool
	// want is one more than the column that moving up and down aims for, 0
	// when it is the cursor's.
	want int
	// insert is the change that typing is part of, nil when none has begun.
	insert *inserting
	// undo and redo are the texts to go back to and forward to, the next
	// one last.
	undo, redo []state
}

type state struct {
	text []rune
	pos  int
}

// inserting is a change being typed in insert mode, from before it.
type inserting struct {
	change
	before state
}

// SetModes implements [Editor].
func (b *buffer) SetModes(m *Memory) {
	if b.vim.memory == m {
		return
	}
	if m == nil {
		b.vim = vim{}
		return
	}
	b.vim.memory = m
	if b.vim.toText && len(b.text) > 0 {
		b.vim.mode, b.pos = Normal, 0
	}
	b.vim.toText = false
}

// Mode implements [Editor].
func (b *buffer) Mode() Mode { return b.vim.mode }

// Takes implements [Editor].
func (b *buffer) Takes(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	if b.vim.memory == nil {
		return false
	}
	if isKey(k, tea.KeyEscape) {
		return b.vim.mode != Normal || len(b.vim.keys) > 0
	}
	if b.vim.mode == Insert {
		return false
	}
	return k.Text != "" && k.Mod&^tea.ModShift == 0 || msg.String() == "ctrl+r"
}

func isKey(k tea.Key, code rune) bool { return k.Code == code && k.Mod == 0 }

// Pending implements [Editor].
func (b *buffer) Pending() string { return string(b.vim.keys) }

// The keys that aren't characters, as commands have them.
const (
	keyHome = -1 - iota
	keyRedo
)

// modalKey applies a key where there are modes.
func (b *buffer) modalKey(msg tea.KeyPressMsg) {
	k, v := msg.Key(), &b.vim
	if v.mode == Insert {
		if isKey(k, tea.KeyEscape) {
			b.leaveInsert()
			return
		}
		b.typeKey(msg)
		return
	}
	typed := k.Text != "" && k.Mod&^tea.ModShift == 0
	if !typed && len(v.keys) > 0 && takesCharacter(v.keys, v.mode != Normal) {
		// f, r and their like wait for a character, which r takes a line
		// break for.
		if b.lines && v.keys[len(v.keys)-1] == 'r' && isKey(k, tea.KeyEnter) {
			b.command('\n')
			return
		}
		v.keys = nil
		return
	}
	switch {
	case typed:
		for _, r := range k.Text {
			b.command(r)
		}
	case msg.String() == "ctrl+r":
		b.command(keyRedo)
	case isKey(k, tea.KeyEscape):
		if len(v.keys) == 0 {
			b.leaveVisual()
		}
		v.keys = nil
	case isKey(k, tea.KeyLeft), isKey(k, tea.KeyBackspace):
		b.command('h')
	case isKey(k, tea.KeyRight):
		b.command('l')
	case isKey(k, tea.KeyUp):
		b.command('k')
	case isKey(k, tea.KeyDown):
		b.command('j')
	case isKey(k, tea.KeyHome):
		b.command(keyHome)
	case isKey(k, tea.KeyEnd):
		b.command('$')
	case isKey(k, tea.KeyDelete):
		b.command('x')
	default:
		v.keys = nil
	}
}

// command adds r to the command being typed, and carries it out once it is
// whole. What can't be one is dropped.
func (b *buffer) command(r rune) {
	v := &b.vim
	v.keys = append(slices.Clip(v.keys), r)
	c, state := parse(v.keys, v.mode != Normal)
	if state == more {
		return
	}
	v.keys = nil
	if state == whole {
		b.run(c)
	}
}

// run carries out c in normal or visual mode, and remembers it if it changed
// the text.
func (b *buffer) run(c command) {
	v := &b.vim
	switch {
	case c.op == 0 && (c.name == 'j' || c.name == 'k'):
	case c.op == 0 && c.name == '$':
		v.want = math.MaxInt
	default:
		v.want = 0
	}
	switch c.name {
	case 'u':
		b.stepBack(c.times())
		return
	case keyRedo:
		b.stepForward(c.times())
		return
	case '.':
		b.repeat(c.count)
		return
	}
	ch := change{command: c}
	if v.mode != Normal && c.changes() {
		ch.span = b.spanOf()
	}
	before := state{b.text, b.pos}
	if v.mode == Visual || v.mode == VisualLine {
		if c.changes() {
			before.pos = min(b.pos, v.anchor)
		}
		b.visual(c)
	} else {
		b.normal(c)
	}
	b.settle()
	if v.mode == Insert {
		v.insert = &inserting{change: ch, before: before}
		return
	}
	if b.changed(before) {
		v.memory.last = ch
	}
}

// changed notes for undoing that the text was before, reporting whether it is
// any different now.
func (b *buffer) changed(before state) bool {
	if slices.Equal(before.text, b.text) {
		return false
	}
	b.vim.undo = append(slices.Clip(b.vim.undo), before)
	b.vim.redo = nil
	return true
}

// settle keeps the cursor on a character: in normal mode it can't be after a
// line's last.
func (b *buffer) settle() {
	b.pos = max(0, min(b.pos, len(b.text)))
	if b.vim.mode == Normal && b.pos == b.lineEnd(b.pos) && b.pos > b.lineStart(b.pos) {
		b.pos--
	}
}

// note adds t to the change being typed, beginning one if need be.
func (b *buffer) note(t typed) {
	v := &b.vim
	if v.memory == nil {
		return
	}
	if v.insert == nil {
		name := 'i'
		if b.pos == b.lineEnd(b.pos) && b.pos > b.lineStart(b.pos) {
			name = 'a'
		}
		v.insert = &inserting{change: change{command: command{name: name}}, before: state{b.text, b.pos}}
	}
	if n := len(v.insert.typed); n > 0 && t.do == 0 && v.insert.typed[n-1].do == 0 {
		v.insert.typed[n-1].text += t.text
		return
	}
	v.insert.typed = append(slices.Clip(v.insert.typed), t)
}

// move moves the cursor to p with a key such as left, while typing: as in
// Vim, what is typed next is a change of its own.
func (b *buffer) move(p int) {
	b.endInsert()
	b.pos = p
}

// endInsert ends the change being typed.
func (b *buffer) endInsert() {
	v := &b.vim
	in := v.insert
	v.insert = nil
	if in == nil {
		return
	}
	if b.changed(in.before) || len(in.typed) > 0 {
		v.memory.last = in.change
	}
}

// leaveInsert goes from insert mode to normal mode. A count before the
// command that began it has what was typed there that many times.
func (b *buffer) leaveInsert() {
	v := &b.vim
	if in := v.insert; in != nil && in.command.types() {
		b.again(in.change, in.command.times()-1)
	}
	b.endInsert()
	v.mode = Normal
	if b.pos > b.lineStart(b.pos) {
		b.pos--
	}
	b.settle()
}

// again types what ch typed n more times, on lines of its own for o and O.
func (b *buffer) again(ch change, n int) {
	size := 1
	for _, t := range ch.typed {
		size += len(t.text)
	}
	n = min(n, maxGrowth/size)
	if t := ch.typed; ch.command.name != 'o' && ch.command.name != 'O' && len(t) == 1 && t[0].do == 0 {
		b.apply(typed{text: strings.Repeat(t[0].text, max(0, n))}) // in one go
		return
	}
	for range min(n, maxRepeats) {
		if ch.command.name == 'o' || ch.command.name == 'O' {
			b.openLine('o')
		}
		for _, t := range ch.typed {
			b.apply(t)
		}
	}
}

// maxGrowth caps what a count can add to a text, in characters.
const maxGrowth = 1 << 16

// maxRepeats caps how often a count repeats what is more than text typed in
// one go, each time making the text anew.
const maxRepeats = 1000

// leaveVisual goes from visual mode to normal mode.
func (b *buffer) leaveVisual() {
	b.vim.mode = Normal
	b.settle()
}

// repeat carries out the last change again, with count in place of its own if
// one is given.
func (b *buffer) repeat(count int) {
	v := &b.vim
	ch := v.memory.last
	if ch.command.name == 0 || v.mode != Normal {
		return
	}
	if count > 0 {
		ch.command.count = count
	}
	before := state{b.text, b.pos}
	if ch.span != (span{}) {
		b.selectSpan(ch.span)
		b.visual(ch.command)
	} else {
		b.normal(ch.command)
	}
	if v.mode == Insert {
		n := 1
		if ch.command.types() {
			n = ch.command.times()
		}
		for _, t := range ch.typed {
			b.apply(t)
		}
		b.again(ch, n-1)
		v.mode = Normal
		if b.pos > b.lineStart(b.pos) {
			b.pos--
		}
	}
	b.settle()
	if b.changed(before) {
		v.memory.last = ch
	}
}

// stepBack undoes the last n changes.
func (b *buffer) stepBack(n int) {
	v := &b.vim
	for range min(n, len(v.undo)) {
		to := v.undo[len(v.undo)-1]
		v.undo = slices.Clip(v.undo[:len(v.undo)-1])
		v.redo = append(v.redo, state{b.text, b.pos})
		b.text, b.pos = to.text, to.pos
	}
	b.settle()
}

// stepForward makes the last n changes undone again, leaving the cursor where
// the last of them starts.
func (b *buffer) stepForward(n int) {
	v := &b.vim
	for range min(n, len(v.redo)) {
		to := v.redo[len(v.redo)-1]
		v.redo = slices.Clip(v.redo[:len(v.redo)-1])
		v.undo = append(v.undo, state{b.text, b.pos})
		p := 0
		for p < len(to.text) && p < len(b.text) && to.text[p] == b.text[p] {
			p++
		}
		b.text, b.pos = to.text, p
	}
	b.settle()
}

// modalPaste puts pasted text in normal or visual mode: see [buffer.paste].
func (b *buffer) modalPaste(s string) {
	v := &b.vim
	v.keys = nil
	before := state{b.text, b.pos}
	if v.mode != Normal {
		from, to := b.selection()
		v.mode = Normal
		b.replace(from, to, nil)
		b.replace(b.pos, b.pos, b.clean(s))
	} else {
		at := b.pos
		if at < b.lineEnd(at) && at+1 == b.lineEnd(at) {
			at++
		}
		b.replace(at, at, b.clean(s))
	}
	b.pos = max(0, b.pos-1)
	b.settle()
	b.changed(before)
}
