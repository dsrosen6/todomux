package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// An AssistantSetup says how to connect an AI assistant to the tasks, as
// `todomux mcp setup` prints it.
type AssistantSetup struct {
	// Intro says what the settings below give the assistant.
	Intro string
	Parts []SetupPart
}

// A SetupPart is how to connect the assistant called Name.
type SetupPart struct {
	Name string
	// Steps say what to do with Copy, which What names.
	Steps, Copy string
	What        string
}

// openAssistant opens the dialog that says how to connect an assistant, if
// the app was told.
func (m *Model) openAssistant() tea.Cmd {
	if m.opts.assistant == nil {
		m.status = "No assistant can be connected here"
		return nil
	}
	setup, err := m.opts.assistant()
	return m.openOverlay(&assistantDialog{setup: setup, err: err}, 0)
}

// assistantDialog shows an [AssistantSetup]: the cursor is on one of its
// parts, whose settings or command can be copied. What is drawn is wrapped
// to fit; what is copied is not.
type assistantDialog struct {
	setup AssistantSetup
	// err is why there is none.
	err      error
	cursor   int
	viewport widget.Viewport
}

func (d *assistantDialog) Init() tea.Cmd                { return nil }
func (d *assistantDialog) Update(tea.Msg) tea.Cmd       { return nil }
func (d *assistantDialog) Text(tea.KeyPressMsg) tea.Cmd { return nil }
func (d *assistantDialog) Title() string                { return "Connect an assistant" }

func (d *assistantDialog) Contexts() []keymap.Context {
	return []keymap.Context{keymap.AssistantSetup, keymap.List}
}

// Scroll and ScrollTo implement [widget.Scroller].
func (d *assistantDialog) Scroll() widget.Scroll { return d.viewport.Scroll() }
func (d *assistantDialog) ScrollTo(first int)    { d.viewport.ScrollTo(first) }

// Action moves between the parts and copies one. The page keys scroll the
// text instead, so that all of it can be read on a small terminal.
func (d *assistantDialog) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch a {
	case keymap.Copy, keymap.Select:
		if d.err != nil || len(d.setup.Parts) == 0 {
			return nil, true
		}
		p := d.setup.Parts[d.cursor]
		return widget.Copy(p.Copy, p.What), true
	case keymap.CursorPageUp, keymap.CursorPageDown, keymap.HalfPageUp, keymap.HalfPageDown, keymap.CursorTop, keymap.CursorBottom:
		return nil, scrollRows(&d.viewport, a, count)
	}
	i, ok := widget.MoveCursor(a, count, d.cursor, len(d.setup.Parts), d.viewport.RowsShown())
	if ok {
		d.cursor = i
		d.viewport.Follow()
	}
	return nil, ok
}

// Click implements [clicker]: a click on any line of a part goes to it.
func (d *assistantDialog) Click(_, y int) (tea.Cmd, keymap.Action) {
	return nil, d.viewport.Click(y, &d.cursor, keymap.Copy)
}

func (d *assistantDialog) Hints() []keymap.Action {
	if d.err != nil {
		return []keymap.Action{keymap.Cancel}
	}
	return []keymap.Action{keymap.Copy, keymap.CursorDown, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler].
func (d *assistantDialog) HintLabel(a keymap.Action) string {
	switch a {
	case keymap.Copy:
		if len(d.setup.Parts) > 0 {
			return "copy for " + d.setup.Parts[d.cursor].Name
		}
	case keymap.CursorDown:
		return "next"
	case keymap.Cancel:
		return "close"
	}
	return ""
}

func (d *assistantDialog) View(width, maxHeight int) string {
	lines, parts := d.lines(width)
	head, end := 0, 0
	if len(parts) > 0 {
		p := parts[d.cursor]
		head, end = p.First, p.First+p.Shown-1
		if d.cursor == 0 {
			head = 0 // with the intro above it
		}
	}
	// Following the cursor shows the whole part when it fits, and its
	// name otherwise.
	if end-head >= maxHeight {
		end = head
	}
	first := d.viewport.PlaceWith(head, end, len(lines), maxHeight, 0)
	d.viewport.SetRowStops(parts)
	return widget.Block(lines[first:], width, maxHeight)
}

// lines draws all of the dialog, and returns the lines of each part. Lines
// break at spaces only, so that paths stay whole where they can.
func (d *assistantDialog) lines(width int) (lines []string, parts []widget.Span) {
	if d.err != nil {
		return explainIn(widget.WholeWordLines, d.err, width, overlayMaxHeight), nil
	}
	lines = widget.WholeWordLines(widget.Faint, d.setup.Intro, width)
	for i, p := range d.setup.Parts {
		lines = append(lines, "")
		head := len(lines)
		lines = append(lines, widget.ListRow(p.Name, i == d.cursor, width))
		lines = append(lines, indented(widget.WholeWordLines(nil, p.Steps, width-2))...)
		lines = append(lines, "")
		for l := range strings.SplitSeq(p.Copy, "\n") {
			lines = append(lines, indented(codeLines(l, width-2))...)
		}
		parts = append(parts, widget.Span{First: head, Shown: len(lines) - head})
	}
	return lines, parts
}

// codeLines wraps a line of what is to be copied to width, each further line
// set in as far as the first.
func codeLines(line string, width int) []string {
	text := strings.TrimLeft(line, " ")
	in := strings.Repeat(" ", min(len(line)-len(text), max(0, width-1)))
	lines := widget.WholeWordLines(nil, text, width-len(in))
	for i, l := range lines {
		lines[i] = in + l
	}
	return lines
}

// indented returns lines, set in by two cells.
func indented(lines []string) []string {
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return lines
}
