package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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
	last := max(0, len(d.setup.Parts)-1)
	steps := max(1, count)
	s := d.viewport.Scroll()
	page := steps * max(1, s.Shown-1)
	to := d.cursor
	switch a {
	case keymap.CursorUp:
		to -= steps
	case keymap.CursorDown:
		to += steps
	case keymap.CursorPageUp:
		d.viewport.ScrollTo(s.First - page)
		return nil, true
	case keymap.CursorPageDown:
		d.viewport.ScrollTo(s.First + page)
		return nil, true
	case keymap.CursorTop:
		d.viewport.ScrollTo(0)
		return nil, true
	case keymap.CursorBottom:
		d.viewport.ScrollTo(s.Total)
		return nil, true
	case keymap.Copy, keymap.Select:
		if d.err != nil || len(d.setup.Parts) == 0 {
			return nil, true
		}
		p := d.setup.Parts[d.cursor]
		return widget.Copy(p.Copy, p.What), true
	case keymap.HalfPageUp, keymap.HalfPageDown:
		first, _ := widget.Jump(a, count, s.First, s.Total, s.Shown)
		d.viewport.ScrollTo(first)
		return nil, true
	default:
		i, ok := widget.Jump(a, count, d.cursor, last+1, s.Shown)
		if !ok {
			return nil, false
		}
		to = i
	}
	d.cursor = min(max(to, 0), last)
	d.viewport.Follow()
	return nil, true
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
	lines, head, end := d.lines(width)
	// Following the cursor shows the whole part when it fits, and its
	// name otherwise.
	if end-head >= maxHeight {
		end = head
	}
	first := d.viewport.PlaceWith(head, end, len(lines), maxHeight, 0)
	return widget.Block(lines[first:], width, maxHeight)
}

// lines draws all of the dialog. The cursor's part is lines head to end.
func (d *assistantDialog) lines(width int) (lines []string, head, end int) {
	if d.err != nil {
		return explain(d.err, width, overlayMaxHeight), 0, 0
	}
	lines = faintLines(d.setup.Intro, width)
	for i, p := range d.setup.Parts {
		lines = append(lines, "")
		if i == d.cursor {
			head = len(lines)
			if i == 0 {
				head = 0 // with the intro above it
			}
			lines = append(lines, widget.Highlight("› "+p.Name, width))
		} else {
			lines = append(lines, "  "+p.Name)
		}
		lines = append(lines, indented(strings.Join(widget.MessageLines(nil, p.Steps, width-2), "\n"))...)
		lines = append(lines, "")
		lines = append(lines, indented(ansi.Hardwrap(p.Copy, width-2, true))...)
		if i == d.cursor {
			end = len(lines) - 1
		}
	}
	return lines, head, end
}

// indented returns the lines of s, set in by two cells.
func indented(s string) []string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return lines
}
