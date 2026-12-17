package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/collsettings"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// palette is the command palette overlay (`:`): a search field over a
// list of everything that can be reached by name, which narrows as the
// user types. It lists the actions of the widget it was opened from, then
// each canvas, each collection's settings and browser, and each view,
// which goes into that widget. Canvases are the root's live list; collections and views
// are re-read after every change to them.
//
// An entry is run by the root once the palette has closed, so adding a
// kind of entry is a loop in [palette.entries] and a run function.
type palette struct {
	env widget.Env
	// actions are the entries for the widget's actions, built when the
	// palette opens, with the keys that trigger them there.
	actions []paletteEntry
	// canvases returns every canvas and the open one's index.
	canvases func() ([]canvasRef, int)
	// canAssign is set when the palette was opened from a widget, which
	// a view entry fills.
	canAssign bool

	views       []todo.View
	collections []todo.Collection

	field    textfield.Field
	cursor   int
	viewport widget.Viewport
}

// A paletteEntry is one thing the palette can do.
type paletteEntry struct {
	// label is what the entry is found by and shows, such as
	// "Split right" or "Canvas: Work".
	label string
	// detail is shown faint at the right: an action's key, or what a
	// view is.
	detail string
	// run does it, on the root, after the palette has closed. leaf is
	// the widget the palette was opened from, 0 for none.
	run func(m *Model, leaf layout.LeafID) tea.Cmd
}

// paletteRunMsg asks the root to close the palette and run an entry.
type paletteRunMsg struct {
	run func(m *Model, leaf layout.LeafID) tea.Cmd
}

// paletteLoadedMsg carries the collections and views the palette lists.
type paletteLoadedMsg struct {
	views       []todo.View
	collections []todo.Collection
}

// paletteSkips are actions the palette doesn't offer: moving through a
// list and cancelling mean nothing once it has closed, and opening it
// again from itself is pointless.
var paletteSkips = map[keymap.Action]bool{
	keymap.Cancel: true, keymap.Palette: true, keymap.Select: true,
	keymap.CursorUp: true, keymap.CursorDown: true, keymap.CursorTop: true, keymap.CursorBottom: true,
	keymap.CursorPageUp: true, keymap.CursorPageDown: true,
	keymap.CellLeft: true, keymap.CellRight: true,
}

// paletteRows is the most rows the list shows at once, so the box keeps
// one height while the list narrows.
const paletteRows = 12

// openPalette opens the command palette over the focused widget, or the
// canvas when no widget is focused.
func (m *Model) openPalette() tea.Cmd {
	id, w := m.focused()
	stack := []keymap.Context{keymap.Canvas, keymap.Global}
	if w != nil {
		stack = widget.Stack(w)
	}
	p := &palette{env: m.env, canvases: m.canvasList, canAssign: w != nil}
	for _, a := range m.env.Keymap.ActionsIn(stack) {
		if paletteSkips[a] {
			continue
		}
		p.actions = append(p.actions, paletteEntry{
			label:  capitalize(a.Description()),
			detail: m.env.KeyFor(a, stack),
			run:    func(m *Model, _ layout.LeafID) tea.Cmd { return m.action(a, 0) },
		})
	}
	return m.openOverlay(p, id)
}

// entries lists every entry, in order: actions, canvases, collections'
// settings and browsers, then views.
func (p *palette) entries() []paletteEntry {
	out := append([]paletteEntry(nil), p.actions...)
	canvases, current := p.canvases()
	for i, c := range canvases {
		e := paletteEntry{label: "Canvas: " + c.name, run: func(m *Model, _ layout.LeafID) tea.Cmd { return m.switchTo(c.id) }}
		if i == current {
			e.detail = "open"
		}
		out = append(out, e)
	}
	names := map[todo.CollectionID]string{}
	for _, c := range p.collections {
		names[c.ID] = c.Name
		out = append(out, paletteEntry{
			label: "Collection settings: " + c.Name,
			run: func(m *Model, leaf layout.LeafID) tea.Cmd {
				return m.openOverlay(collsettings.New(m.env, c.ID), leaf)
			},
		})
		// Opened from here, the browser closes straight to the canvas.
		out = append(out, paletteEntry{
			label: "Browse tasks: " + c.Name,
			run: func(m *Model, leaf layout.LeafID) tea.Cmd {
				return m.openOverlay(newBrowser(m.env, c.ID, false), leaf)
			},
		})
	}
	if p.canAssign {
		for _, v := range p.views {
			out = append(out, paletteEntry{
				label:  "Show view: " + v.Name,
				detail: widget.TypeName(v.Type) + " · " + names[v.Collection],
				run:    func(m *Model, leaf layout.LeafID) tea.Cmd { return m.showView(leaf, v) },
			})
		}
	}
	return out
}

// showView puts v in the widget leaf, if it is still on the canvas.
func (m *Model) showView(leaf layout.LeafID, v todo.View) tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	if _, ok := m.canvas.leaves[leaf]; !ok {
		return nil
	}
	return m.assign(leaf, v)
}

// matches returns the entries whose label holds every word typed,
// ignoring case, in any order.
func (p *palette) matches() []paletteEntry {
	words := strings.Fields(strings.ToLower(p.field.Value()))
	var out []paletteEntry
	for _, e := range p.entries() {
		label := strings.ToLower(e.label)
		ok := true
		for _, w := range words {
			if !strings.Contains(label, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, e)
		}
	}
	return out
}

// capitalize upper-cases s's first letter: "split right" is listed as
// "Split right".
func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// Init loads the collections and views.
func (p *palette) Init() tea.Cmd {
	env := p.env
	return func() tea.Msg {
		views, err := env.Service.ListViews(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return paletteLoadedMsg{views: views, collections: collections}
	}
}

func (p *palette) Contexts() []keymap.Context {
	return []keymap.Context{keymap.CommandPalette}
}

// Action moves through the list and runs the entry under the cursor.
// Cancel is left to the root, which closes the palette.
func (p *palette) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	list := p.matches()
	last := len(list) - 1
	steps := max(1, count)
	p.cursor = max(0, min(p.cursor, last))
	switch a {
	case keymap.CursorUp:
		p.cursor = max(0, p.cursor-steps)
	case keymap.CursorDown:
		p.cursor = max(0, min(last, p.cursor+steps))
	case keymap.CursorPageUp:
		p.cursor = max(0, p.cursor-paletteRows)
	case keymap.CursorPageDown:
		p.cursor = max(0, min(last, p.cursor+paletteRows))
	case keymap.Select:
		if last < 0 {
			return nil, true
		}
		run := list[p.cursor].run
		return func() tea.Msg { return paletteRunMsg{run: run} }, true
	case keymap.DeleteWord:
		p.field.DeleteWord()
		p.cursor = 0
	default:
		return nil, false
	}
	p.viewport.Follow()
	return nil, true
}

// Scroll and ScrollTo implement [widget.Scroller].
func (p *palette) Scroll() widget.Scroll { return p.viewport.Scroll() }
func (p *palette) ScrollTo(first int)    { p.viewport.ScrollTo(first) }

// Text types into the search field. The list narrows, and the cursor
// goes back to its best match, the first.
func (p *palette) Text(msg tea.KeyPressMsg) tea.Cmd {
	before := p.field.Value()
	p.field.Key(msg)
	if p.field.Value() != before {
		p.cursor = 0
		p.viewport.Follow()
	}
	return nil
}

// Update takes the loaded lists, re-reads them after a change to
// collections or views, and pastes into the field.
func (p *palette) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case paletteLoadedMsg:
		p.views, p.collections = msg.views, msg.collections
	case todo.Event:
		if msg.Kind != todo.TaskUpdated {
			return p.Init()
		}
	case tea.PasteMsg:
		p.field.Paste(msg.Content)
		p.cursor = 0
	}
	return nil
}

func (p *palette) Title() string { return "Command palette" }

func (p *palette) Hints() []keymap.Action {
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// View draws the search field, a rule, and the matching entries, each
// label with its detail faint at the right, the cursor row highlighted.
// The list always takes the same room, so the box doesn't change height
// as it narrows.
func (p *palette) View(width, maxHeight int) string {
	lines := []string{
		widget.Accent.Render(":") + " " + p.field.View(width-2),
		widget.Faint.Render(strings.Repeat("─", width)),
	}
	room := max(0, min(paletteRows, maxHeight-len(lines)))
	list := p.matches()
	p.cursor = max(0, min(p.cursor, len(list)-1))
	first := p.viewport.Place(p.cursor, len(list), room, len(lines))
	if len(list) == 0 && room > 0 {
		lines = append(lines, widget.Faint.Render("No matches"))
	}
	for i := first; i < first+p.viewport.Scroll().Shown; i++ {
		lines = append(lines, paletteLine(list[i], width, i == p.cursor))
	}
	return widget.Block(lines, width, min(maxHeight, 2+room))
}

// paletteLine draws one entry width cells wide, the cursor's marked and
// highlighted as the manager's is.
func paletteLine(e paletteEntry, width int, cursor bool) string {
	marker := "  "
	if cursor {
		marker = "› "
	}
	room := max(1, width-ansi.StringWidth(marker))
	detailW := ansi.StringWidth(e.detail)
	labelW := room
	if detailW > 0 {
		labelW = max(1, room-detailW-2)
	}
	text := marker + widget.Fit(e.label, labelW)
	detail := ""
	if detailW > 0 {
		detail = "  " + widget.Fit(e.detail, room-labelW-2)
	}
	if cursor {
		return widget.Highlight(text+widget.Faint.Render(detail), width)
	}
	return text + widget.Faint.Render(detail)
}
