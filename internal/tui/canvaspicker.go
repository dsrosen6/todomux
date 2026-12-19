package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// canvasPicker is the canvas picker overlay: every canvas, to open one
// or move it to the Trash. It shows the root's live list of canvases.
type canvasPicker struct {
	// list returns every canvas and the open one's index, or -1.
	list     func() ([]canvasRef, int)
	cursor   int
	viewport widget.Viewport
}

func newCanvasPicker(list func() ([]canvasRef, int)) *canvasPicker {
	_, current := list()
	return &canvasPicker{list: list, cursor: max(0, current)}
}

func (p *canvasPicker) Init() tea.Cmd { return nil }

func (p *canvasPicker) Contexts() []keymap.Context {
	return []keymap.Context{keymap.CanvasList, keymap.List}
}

// Action handles an action, showing the cursor row again if the list was
// scrolled away from it.
func (p *canvasPicker) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := p.action(a, count)
	if ok {
		p.viewport.Follow()
	}
	return cmd, ok
}

// Scroll and ScrollTo implement [widget.Scroller].
func (p *canvasPicker) Scroll() widget.Scroll { return p.viewport.Scroll() }
func (p *canvasPicker) ScrollTo(first int)    { p.viewport.ScrollTo(first) }

func (p *canvasPicker) action(a keymap.Action, count int) (tea.Cmd, bool) {
	canvases, _ := p.list()
	last := len(canvases) - 1
	p.cursor = max(0, min(p.cursor, last))
	switch a {
	case keymap.CursorUp:
		p.cursor = max(0, p.cursor-1)
	case keymap.CursorDown:
		p.cursor = max(0, min(last, p.cursor+1))
	case keymap.CursorTop, keymap.CursorPageUp:
		p.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		p.cursor = max(0, last)
	case keymap.Select:
		if last < 0 {
			return nil, true
		}
		c := canvases[p.cursor]
		return func() tea.Msg { return openCanvasMsg{id: c.id} }, true
	case keymap.DeleteItem:
		if last < 0 {
			return nil, true
		}
		c := canvases[p.cursor]
		return func() tea.Msg { return deleteCanvasMsg{id: c.id} }, true
	default:
		i, ok := widget.Jump(a, count, p.cursor, len(canvases), p.viewport.Scroll().Shown)
		p.cursor = i
		return nil, ok
	}
	return nil, true
}

func (p *canvasPicker) Text(tea.KeyPressMsg) tea.Cmd { return nil }
func (p *canvasPicker) Update(tea.Msg) tea.Cmd       { return nil }
func (p *canvasPicker) Title() string                { return "Canvases" }

func (p *canvasPicker) Hints() []keymap.Action {
	return []keymap.Action{keymap.Select, keymap.DeleteItem, keymap.Cancel}
}

// View lists the canvases numbered as the tabs are, the open one marked
// and the cursor row reversed, scrolled to keep the cursor in view.
func (p *canvasPicker) View(width, maxHeight int) string {
	canvases, current := p.list()
	p.cursor = max(0, min(p.cursor, len(canvases)-1))
	top := p.viewport.Place(p.cursor, len(canvases), maxHeight, 0)
	var lines []string
	for i := top; i < top+p.viewport.Scroll().Shown; i++ {
		row := "  " + canvases[i].name
		if i == current {
			row = widget.Accent.Render("◆") + " " + canvases[i].name
		}
		if i == p.cursor {
			row = widget.Highlight(row, width)
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

// namePrompt is the overlay asking for a canvas's name, to create a
// canvas or rename the open one.
type namePrompt struct {
	title string
	field textfield.Field
	// request is the message asking the root to use the trimmed,
	// non-empty name.
	request func(name string) tea.Msg
	// renames is set when there is a name already, which makes it a field
	// like others that hold a value.
	renames bool
}

func (p *namePrompt) Init() tea.Cmd { return nil }

func (p *namePrompt) Contexts() []keymap.Context {
	if p.renames {
		return []keymap.Context{keymap.Editing}
	}
	return []keymap.Context{keymap.Prompt}
}

func (p *namePrompt) Action(a keymap.Action, _ int) (tea.Cmd, bool) {
	switch a = widget.LeaveNamed(a, p.field.Value()); a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(p.field.Value())
		if name == "" {
			return nil, true // a blank name keeps the prompt open
		}
		return func() tea.Msg { return p.request(name) }, true
	case keymap.CancelEdit:
		return widget.Close, true
	case keymap.DeleteWord:
		p.field.DeleteWord()
		return nil, true
	}
	return nil, false
}

func (p *namePrompt) Text(msg tea.KeyPressMsg) tea.Cmd {
	p.field.Key(msg)
	return nil
}

func (p *namePrompt) Update(msg tea.Msg) tea.Cmd {
	if paste, ok := msg.(tea.PasteMsg); ok {
		p.field.Paste(paste.Content)
	}
	return nil
}

func (p *namePrompt) Title() string { return p.title }

func (p *namePrompt) Hints() []keymap.Action {
	return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
}

func (p *namePrompt) View(width, _ int) string { return p.field.View(width) }

// short implements [shortOverlay]: a one-line prompt, as small as a
// confirm.
func (p *namePrompt) short() {}
