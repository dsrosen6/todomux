package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// canvasPicker is the canvas picker overlay: every canvas, to open, rename or
// move to the Trash one, then "+ New canvas…", which names a new one and opens
// it. It shows the root's live list of canvases, in creation order: they have
// none of the user's own, so none can be moved.
type canvasPicker struct {
	// list returns every canvas and the open one's index, or -1.
	list     func() ([]canvasRef, int)
	cursor   int // the number of canvases is "+ New canvas…"
	viewport widget.Viewport
	// edit is the open text field, if any, which the root closes once the
	// name is saved (see [Model.closeNaming]).
	edit *canvasNaming
}

// canvasNaming is a canvas's name being typed on its row in the picker: that of
// the canvas id, or of a new one when id is 0.
type canvasNaming struct {
	field textfield.Field
	id    todo.CanvasID
}

// Keymap stacks of the canvas picker, without Global: browsing it, renaming a
// canvas, and naming a new one.
var (
	pickerContexts         = []keymap.Context{keymap.CanvasList, keymap.List}
	pickerRenamingContexts = []keymap.Context{keymap.Editing, keymap.CanvasList, keymap.List}
	pickerAskingContexts   = []keymap.Context{keymap.Prompt, keymap.CanvasList, keymap.List}
)

var _ widget.HintLabeler = (*canvasPicker)(nil)

func newCanvasPicker(list func() ([]canvasRef, int)) *canvasPicker {
	_, current := list()
	return &canvasPicker{list: list, cursor: max(0, current)}
}

func (p *canvasPicker) Init() tea.Cmd { return nil }

func (p *canvasPicker) Contexts() []keymap.Context {
	p.canvases()
	switch {
	case p.edit == nil:
		return pickerContexts
	case p.edit.id == 0:
		return pickerAskingContexts
	}
	return pickerRenamingContexts
}

// canvases returns every canvas and the open one's index, with the cursor on a
// row there is: that of the canvas being named, while one is. A canvas that has
// gone isn't named any more.
func (p *canvasPicker) canvases() ([]canvasRef, int) {
	canvases, current := p.list()
	p.cursor = max(0, min(p.cursor, len(canvases)))
	if p.edit != nil {
		p.cursor = len(canvases)
		if p.edit.id != 0 {
			p.cursor = slices.IndexFunc(canvases, func(c canvasRef) bool { return c.id == p.edit.id })
		}
		if p.cursor < 0 {
			p.edit, p.cursor = nil, 0
		}
	}
	return canvases, current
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

// Click implements [clicker].
func (p *canvasPicker) Click(_, y int) (tea.Cmd, keymap.Action) {
	if p.edit != nil {
		return nil, ""
	}
	return nil, p.viewport.Click(y, &p.cursor, keymap.Select)
}

func (p *canvasPicker) action(a keymap.Action, count int) (tea.Cmd, bool) {
	canvases, _ := p.canvases()
	if p.edit != nil {
		return p.editAction(a)
	}
	onNew := p.cursor == len(canvases)
	switch a {
	case keymap.AddItem:
		p.cursor, p.edit = len(canvases), &canvasNaming{}
		return nil, true
	case keymap.Select:
		if onNew {
			p.edit = &canvasNaming{}
			return nil, true
		}
		c := canvases[p.cursor]
		return func() tea.Msg { return openCanvasMsg{id: c.id} }, true
	case keymap.RenameItem:
		if !onNew {
			c := canvases[p.cursor]
			p.edit = &canvasNaming{field: textfield.New(c.name), id: c.id}
		}
		return nil, true
	case keymap.DeleteItem:
		if onNew {
			return nil, true
		}
		c := canvases[p.cursor]
		return func() tea.Msg { return deleteCanvasMsg{id: c.id} }, true
	}
	i, ok := widget.MoveCursor(a, count, p.cursor, len(canvases)+1, p.viewport.RowsShown())
	p.cursor = i
	return nil, ok
}

// editAction handles an action while a canvas is being named.
func (p *canvasPicker) editAction(a keymap.Action) (tea.Cmd, bool) {
	switch a = widget.LeaveNamed(a, p.edit.field.Value()); a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		id, name := p.edit.id, strings.TrimSpace(p.edit.field.Value())
		switch {
		case name == "":
			return widget.EmptyCmd("the name"), true // the field stays open
		case id == 0:
			return func() tea.Msg { return createCanvasMsg{name: name} }, true
		}
		return func() tea.Msg { return renameCanvasMsg{id: id, name: name} }, true
	case keymap.CancelEdit:
		p.edit = nil
	case keymap.DeleteWord, keymap.DeleteToStart:
		p.edit.field.Delete(a)
	default:
		return nil, false
	}
	return nil, true
}

func (p *canvasPicker) Text(msg tea.KeyPressMsg) tea.Cmd {
	if p.edit != nil {
		p.edit.field.Key(msg)
	}
	return nil
}

func (p *canvasPicker) Update(msg tea.Msg) tea.Cmd {
	if paste, ok := msg.(tea.PasteMsg); ok && p.edit != nil {
		p.edit.field.Paste(paste.Content)
	}
	return nil
}

func (p *canvasPicker) Title() string { return "Canvases" }

func (p *canvasPicker) Hints() []keymap.Action {
	canvases, _ := p.canvases()
	switch {
	case p.edit != nil:
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	case p.cursor == len(canvases):
		return []keymap.Action{keymap.Select, keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.RenameItem, keymap.DeleteItem, keymap.AddItem, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler]: enter opens a canvas, and on the
// last row makes one.
func (p *canvasPicker) HintLabel(a keymap.Action) string {
	canvases, _ := p.canvases()
	switch {
	case a != keymap.Select:
		return ""
	case p.cursor == len(canvases):
		return "new canvas"
	}
	return "open"
}

// View lists the canvases numbered as the tabs are, the open one marked, then
// "+ New canvas…". The cursor row is reversed, or shows the open text field, and
// the list scrolled to keep it in view.
func (p *canvasPicker) View(width, maxHeight int) string {
	canvases, current := p.canvases()
	top := p.viewport.Place(p.cursor, len(canvases)+1, maxHeight, 0)
	var lines []string
	for i := top; i < top+p.viewport.Scroll().Shown; i++ {
		mark, name := "  ", "+ New canvas…"
		if i == current {
			mark = widget.Accent.Render("◆") + " "
		}
		if i < len(canvases) {
			name = canvases[i].name
		}
		row := mark + name
		switch {
		case i == p.cursor && p.edit != nil:
			row = mark + p.edit.field.View(width-2)
		case i == p.cursor:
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
	// id is the canvas being renamed, 0 for a new one. One with a name
	// already is a field like others that hold a value.
	id todo.CanvasID
}

func (p *namePrompt) Init() tea.Cmd { return nil }

func (p *namePrompt) Contexts() []keymap.Context {
	if p.id != 0 {
		return []keymap.Context{keymap.Editing}
	}
	return []keymap.Context{keymap.Prompt}
}

func (p *namePrompt) Action(a keymap.Action, _ int) (tea.Cmd, bool) {
	switch a = widget.LeaveNamed(a, p.field.Value()); a {
	case keymap.SaveEdit, keymap.SaveEditNext:
		name := strings.TrimSpace(p.field.Value())
		if name == "" {
			return widget.EmptyCmd("the name"), true // the prompt stays open
		}
		return func() tea.Msg { return p.request(name) }, true
	case keymap.CancelEdit:
		return widget.Close, true
	case keymap.DeleteWord, keymap.DeleteToStart:
		p.field.Delete(a)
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
