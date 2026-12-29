package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// canvasPicker is the canvas picker overlay: every canvas, to open, rename,
// move up or down or move to the Trash one, then "+ New canvas…", which names a
// new one and opens it. It shows the root's live list of canvases, in the order
// of the tabs. They are searched by name.
type canvasPicker struct {
	env widget.Env
	// list returns every canvas and the open one's index, or -1.
	list   func() ([]canvasRef, int)
	cursor int // the number of canvases is "+ New canvas…"
	// on is the canvas the cursor is on, which it follows when that moves;
	// 0 for none.
	on       todo.CanvasID
	viewport widget.Viewport
	search   search.List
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

// Keymap stacks of the canvas picker, without Global: browsing it, typing a
// search, renaming a canvas, and naming a new one.
var (
	pickerContexts          = []keymap.Context{keymap.CanvasList, keymap.List}
	pickerSearchingContexts = []keymap.Context{keymap.Searching, keymap.CanvasList, keymap.List}
	pickerRenamingContexts  = []keymap.Context{keymap.Editing, keymap.CanvasList, keymap.List}
	pickerAskingContexts    = []keymap.Context{keymap.Prompt, keymap.CanvasList, keymap.List}
)

var _ widget.HintLabeler = (*canvasPicker)(nil)

func newCanvasPicker(env widget.Env, list func() ([]canvasRef, int)) *canvasPicker {
	_, current := list()
	return &canvasPicker{env: env, list: list, cursor: max(0, current)}
}

// Reconfigure implements [widget.Reconfigurer].
func (p *canvasPicker) Reconfigure(env widget.Env) { p.env = env }

func (p *canvasPicker) Init() tea.Cmd { return nil }

func (p *canvasPicker) Contexts() []keymap.Context {
	p.canvases()
	switch {
	case p.search.Typing():
		return pickerSearchingContexts
	case p.edit == nil:
		return pickerContexts
	case p.edit.id == 0:
		return pickerAskingContexts
	}
	return pickerRenamingContexts
}

// canvases returns every canvas and the open one's index, with the cursor on a
// row there is: that of the canvas it was on, wherever that is now, or of the
// one being named, while one is. A canvas that has gone isn't named any more.
func (p *canvasPicker) canvases() ([]canvasRef, int) {
	canvases, current := p.list()
	if i := slices.IndexFunc(canvases, func(c canvasRef) bool { return c.id == p.on }); i >= 0 {
		p.cursor = i
	}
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
	p.moveTo(canvases, p.search.Settle(canvasRows(canvases), p.cursor))
	return canvases, current
}

// moveTo puts the cursor on row i.
func (p *canvasPicker) moveTo(canvases []canvasRef, i int) {
	p.cursor, p.on = i, 0
	if i < len(canvases) {
		p.on = canvases[i].id
	}
}

// canvasRows are the picker's rows as a search reads them.
func canvasRows(canvases []canvasRef) []search.Row {
	out := make([]search.Row, len(canvases)+1)
	for i, c := range canvases {
		out[i] = search.Row{Key: c.id, Texts: []string{c.name}}
	}
	return out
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
	canvases, _ := p.canvases()
	cursor := p.cursor
	a := p.search.Click(&p.viewport, y, canvasRows(canvases), &cursor, keymap.Select)
	p.moveTo(canvases, cursor)
	return nil, a
}

func (p *canvasPicker) action(a keymap.Action, count int) (tea.Cmd, bool) {
	canvases, current := p.canvases()
	if p.edit != nil {
		return p.editAction(a)
	}
	if p.search.Action(a) {
		p.canvases() // moves the cursor to a match
		return nil, true
	}
	onNew := p.cursor == len(canvases)
	switch a {
	case keymap.AddItem:
		p.startNew()
		return nil, true
	case keymap.Select:
		if onNew {
			p.startNew()
			return nil, true
		}
		c := canvases[p.cursor]
		return func() tea.Msg { return openCanvasMsg{id: c.id} }, true
	case keymap.RenameItem:
		if !onNew {
			c := canvases[p.cursor]
			if c.locked {
				first := "open it"
				if p.cursor == current {
					first = ""
				}
				return widget.ErrorCmd(p.env.Locked("Canvas", c.name, first)), true
			}
			p.edit = &canvasNaming{field: textfield.New(c.name), id: c.id}
			p.search.Hold(c.id)
		}
		return nil, true
	case keymap.DeleteItem:
		if onNew {
			return nil, true
		}
		c := canvases[p.cursor]
		return p.env.Asking(func() tea.Msg { return deleteCanvasMsg{id: c.id} }), true
	case keymap.MoveItemUp, keymap.MoveItemDown:
		if onNew {
			return nil, true
		}
		msg := moveCanvasMsg{id: canvases[p.cursor].id, step: 1}
		if a == keymap.MoveItemUp {
			msg.step = -1
		}
		for _, i := range p.search.Shown(canvasRows(canvases)) {
			if i < len(canvases) {
				msg.shown = append(msg.shown, canvases[i].id)
			}
		}
		return p.env.Asking(func() tea.Msg { return msg }), true
	}
	i, ok := p.search.Move(a, count, canvasRows(canvases), p.cursor, p.viewport.RowsShown())
	p.moveTo(canvases, i)
	return nil, ok
}

// startNew asks for a new canvas's name. The search ends, as it does when a
// task is added.
func (p *canvasPicker) startNew() {
	p.search.Stop()
	p.edit = &canvasNaming{}
	p.canvases() // moves the cursor to its row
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
			return p.env.Asking(func() tea.Msg { return createCanvasMsg{name: name} }), true
		}
		return p.env.Asking(func() tea.Msg { return renameCanvasMsg{id: id, name: name} }), true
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
		return nil
	}
	p.search.Key(msg)
	p.canvases() // moves the cursor to a match
	p.viewport.Follow()
	return nil
}

// OpenField implements [textfield.Owner].
func (p *canvasPicker) OpenField() textfield.Editor {
	if p.edit == nil {
		return nil
	}
	return &p.edit.field
}

func (p *canvasPicker) Update(msg tea.Msg) tea.Cmd {
	if paste, ok := msg.(tea.PasteMsg); ok {
		if p.edit != nil {
			p.edit.field.Paste(paste.Content)
			return nil
		}
		p.search.Paste(paste.Content)
		p.canvases() // moves the cursor to a match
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
		return p.search.Hints([]keymap.Action{keymap.Select, keymap.Cancel})
	}
	offered := []keymap.Action{keymap.Select, keymap.RenameItem, keymap.DeleteItem, keymap.AddItem, keymap.Cancel}
	if canvases[p.cursor].locked {
		offered = []keymap.Action{keymap.Select, keymap.AddItem, keymap.Cancel}
	}
	hints := p.search.Hints(offered)
	if i := slices.Index(hints, keymap.Cancel); i >= 0 { // not while a search is typed
		hints = slices.Insert(hints, i, keymap.MoveItemUp)
	}
	return hints
}

// HintLabel implements [widget.HintLabeler]: enter opens a canvas, and on the
// last row makes one.
func (p *canvasPicker) HintLabel(a keymap.Action) string {
	canvases, _ := p.canvases()
	switch {
	case p.edit != nil:
		return ""
	case a == keymap.MoveItemUp:
		return "move"
	case a != keymap.Select:
		return p.search.HintLabel(a)
	case p.cursor == len(canvases):
		return "new canvas"
	}
	return "open"
}

// View lists the canvases in the order of the tabs, the open one marked, then
// "+ New canvas…", all under the search line. The cursor row is marked and
// highlighted, or shows the open text field, and the list is scrolled to keep
// it in view.
func (p *canvasPicker) View(width, maxHeight int) string {
	canvases, current := p.canvases()
	shown := p.search.Shown(canvasRows(canvases))
	top := p.viewport.Place(slices.Index(shown, p.cursor), len(shown), maxHeight-1, 1)
	lines := []string{p.search.Line(p.env.KeyFor(keymap.FilterItems, pickerContexts), width)}
	for _, i := range shown[top : top+p.viewport.Scroll().Shown] {
		mark, name := "  ", "+ New canvas…"
		if i == current {
			mark = widget.Accent.Render("◆") + " "
		}
		if i < len(canvases) {
			name = widget.LockName(canvases[i].name, canvases[i].locked, width-4)
		}
		if i == p.cursor && p.edit != nil {
			lines = append(lines, "› "+mark+p.edit.field.View(width-4))
			continue
		}
		lines = append(lines, widget.ListRow(mark+name, i == p.cursor, width))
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

// OpenField implements [textfield.Owner].
func (p *namePrompt) OpenField() textfield.Editor {
	return &p.field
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
