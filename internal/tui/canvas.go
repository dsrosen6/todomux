package tui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/checklist"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/emptywidget"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/number"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/table"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// firstCanvasName is the canvas created when none exists.
const firstCanvasName = "Main"

// canvas is the open canvas: its split tree, the widget at each leaf and
// which leaf has focus.
type canvas struct {
	id     todo.CanvasID
	name   string
	root   layout.Node // nil for a canvas with no widgets
	leaves map[layout.LeafID]*leaf
	focus  layout.LeafID // 0 when the canvas has no widgets
	// zoomed shows only the focused widget, filling the canvas. It is not
	// saved.
	zoomed bool
	// edits counts this process's changes to the layout, so that a saved
	// layout read before the latest change is not applied over it (see
	// [Model.refreshCanvas]).
	edits int
	// saved is the layout last saved or read, which a save that fails for
	// want of the server goes back to.
	saved layoutState
}

// leaf is one widget on the canvas: what is saved, and what is shown.
type leaf struct {
	node   todo.WidgetNode
	widget widget.Widget
	// viewType is the type of the view shown, "" for an empty widget.
	// When a view's type changes, its widgets are rebuilt.
	viewType todo.ViewType
	// search is the widget's search, kept here while the widget is
	// rebuilt and while its view is of a type that has none (a Number).
	// Ask for it with [leaf.searching].
	search search.State
}

// title is what l's border says: its widget's own title, under the name that
// was given to it in place of the view's, if any.
func (l *leaf) title() widget.Title {
	t := l.widget.Title()
	if l.node.ViewID != 0 {
		t.Name = cmp.Or(l.node.TitleOverride, t.Name)
	}
	return t
}

// searching is l's search, to carry to the widget that replaces it.
func (l *leaf) searching() search.State {
	if s, ok := l.widget.(search.Searcher); ok {
		return s.SearchState()
	}
	return l.search
}

// show makes l show v, with a new widget for v's type. A widget that
// showed v already keeps its search.
func (m *Model) show(l *leaf, v todo.View) {
	st := search.State{}
	if l.node.ViewID == v.ID {
		st = l.searching()
	}
	if cmp.Or(l.node.ViewID, l.node.Trashed) != v.ID {
		l.node.TitleOverride = "" // it was for the view before
	}
	l.node.ViewID, l.node.Trashed, l.viewType = v.ID, 0, v.Type
	l.widget = m.viewWidget(v)
	l.restore(st)
}

// restore gives l's widget the search st.
func (l *leaf) restore(st search.State) {
	l.search = st
	if s, ok := l.widget.(search.Searcher); ok {
		s.RestoreSearch(st)
	}
}

// empty makes l an empty widget. Its node keeps its link to the view it
// showed, so that saving the canvas doesn't lose it and the widget shows
// the view again if that is restored from the Trash.
func (m *Model) empty(l *leaf) {
	l.node, l.viewType, l.search = l.node.Emptied(), "", search.State{}
	l.widget = emptywidget.New(m.env)
}

// canvasRef is one canvas in the list of canvases: what the tabs and the
// canvas picker show.
type canvasRef struct {
	id   todo.CanvasID
	name string
}

// refs returns the list entries for canvases.
func refs(canvases []todo.Canvas) []canvasRef {
	out := make([]canvasRef, len(canvases))
	for i, c := range canvases {
		out[i] = canvasRef{id: c.ID, name: c.Name}
	}
	return out
}

// canvasTarget says which canvas to open: the one with id when set,
// otherwise the one called name, ignoring case. When none matches, the
// first canvas opens.
type canvasTarget struct {
	id   todo.CanvasID
	name string
}

// pick returns the canvas target names, or the first. canvases must not
// be empty.
func (t canvasTarget) pick(canvases []todo.Canvas) todo.Canvas {
	for _, c := range canvases {
		if t.id != 0 && c.ID == t.id {
			return c
		}
		if t.id == 0 && t.name != "" && strings.EqualFold(c.Name, t.name) {
			return c
		}
	}
	return canvases[0]
}

// canvasLoadedMsg carries the canvas to open, the views its widgets show
// and the list of every canvas.
type canvasLoadedMsg struct {
	canvas todo.Canvas
	views  map[todo.ViewID]todo.View
	list   []canvasRef
}

// fatalMsg ends the app with an error. What fails for want of the server
// doesn't: see [Model.canvasLoadFailed].
type fatalMsg struct {
	err error
}

// canvasSavedMsg reports that a canvas save finished.
type canvasSavedMsg struct {
	canvasSave
	err error
}

// canvasSave is a canvas to save, and its layout as shown then.
type canvasSave struct {
	canvas todo.Canvas
	state  layoutState
}

// loadCanvas returns a command that loads the canvas target names,
// creating Main when no canvas exists (see [createFirstCanvas]).
func (m *Model) loadCanvas(target canvasTarget) tea.Cmd {
	env := m.env
	fail := func(err error) tea.Msg { return canvasLoadFailedMsg{target: target, err: err} }
	return func() tea.Msg {
		canvases, err := env.Service.ListCanvases(env.Ctx)
		if err != nil {
			return fail(fmt.Errorf("loading canvases: %w", err))
		}
		if len(canvases) == 0 {
			c, err := createFirstCanvas(env)
			if err != nil {
				return fail(err)
			}
			canvases = []todo.Canvas{c}
		}
		c := target.pick(canvases)
		views, err := loadViews(env, c.Root)
		if err != nil {
			return fail(fmt.Errorf("loading canvas %s: %w", c.Name, err))
		}
		return canvasLoadedMsg{canvas: c, views: views, list: refs(canvases)}
	}
}

// loadViews reads the views shown in a layout tree. A view that no longer
// exists is left out, and its widgets open empty.
func loadViews(env widget.Env, root todo.Node) (map[todo.ViewID]todo.View, error) {
	views := map[todo.ViewID]todo.View{}
	for _, id := range viewIDs(root) {
		v, err := env.Service.GetView(env.Ctx, id)
		switch {
		case errors.Is(err, todo.ErrNotFound):
			continue
		case err != nil:
			return nil, err
		}
		views[id] = v
	}
	return views, nil
}

// firstCollectionName is the collection created on a fresh database.
const firstCollectionName = "Inbox"

// createFirstCanvas creates Main: the canvas there is when there is no
// other. On a fresh database, with no collections either, it also creates
// the Inbox collection and a Checklist view of it, and Main shows that
// view, so the user can start adding tasks at once. Otherwise Main holds
// one empty widget.
func createFirstCanvas(env widget.Env) (todo.Canvas, error) {
	root := todo.WidgetNode{}
	collections, err := env.Service.ListCollections(env.Ctx)
	if err != nil {
		return todo.Canvas{}, fmt.Errorf("loading collections: %w", err)
	}
	if len(collections) == 0 {
		v, err := createInbox(env)
		if err != nil {
			return todo.Canvas{}, err
		}
		root.ViewID = v.ID
	}
	c, err := env.Service.SaveCanvas(env.Ctx, todo.Canvas{Name: firstCanvasName, Root: root})
	if err != nil {
		return todo.Canvas{}, fmt.Errorf("creating canvas %s: %w", firstCanvasName, err)
	}
	return c, nil
}

// createInbox creates the Inbox collection and a same-named Checklist view
// showing it.
func createInbox(env widget.Env) (todo.View, error) {
	c, err := env.Service.CreateCollection(env.Ctx, firstCollectionName)
	if err != nil {
		return todo.View{}, fmt.Errorf("creating collection %s: %w", firstCollectionName, err)
	}
	v, err := env.Service.SaveView(env.Ctx, todo.View{Name: c.Name, Type: todo.ViewChecklist, Collection: c.ID})
	if err != nil {
		return todo.View{}, fmt.Errorf("creating view %s: %w", c.Name, err)
	}
	return v, nil
}

// viewIDs lists the views shown in a layout tree.
func viewIDs(n todo.Node) []todo.ViewID {
	switch n := n.(type) {
	case todo.Split:
		return append(viewIDs(n.A), viewIDs(n.B)...)
	case todo.WidgetNode:
		if n.ViewID != 0 {
			return []todo.ViewID{n.ViewID}
		}
	}
	return nil
}

// open makes msg's canvas the open one, focusing its first widget, and
// returns the widgets' first commands. The canvas is remembered for the
// next launch. Its widgets' searches are as they were when it was last
// open.
func (m *Model) open(msg canvasLoadedMsg) tea.Cmd {
	m.keepSearches()
	m.waiting = nil
	c := &canvas{id: msg.canvas.ID, name: msg.canvas.Name, leaves: map[layout.LeafID]*leaf{}}
	c.root = m.fromTodo(c, msg.canvas.Root, msg.views)
	m.canvas = c
	m.restoreSearches()
	m.setCanvases(msg.list)

	cmds := []tea.Cmd{m.remember(c.name)}
	for _, id := range layout.Leaves(c.root) {
		if c.focus == 0 {
			c.focus = id
		}
		cmds = append(cmds, m.toLeaf(id, c.leaves[id].widget.Init()))
	}
	c.saved = c.state()
	return tea.Batch(append(cmds, m.undoWaiting())...)
}

// fromTodo builds the layout tree for a saved one, creating a widget for
// each leaf. A widget whose view no longer exists opens empty.
func (m *Model) fromTodo(c *canvas, n todo.Node, views map[todo.ViewID]todo.View) layout.Node {
	switch n := n.(type) {
	case todo.Split:
		return layout.Split{Dir: n.Dir, Ratio: n.Ratio, A: m.fromTodo(c, n.A, views), B: m.fromTodo(c, n.B, views)}
	case todo.WidgetNode:
		m.lastLeaf++
		id := m.lastLeaf
		l := &leaf{node: n}
		if v, ok := views[n.ViewID]; ok {
			m.show(l, v)
		} else {
			m.empty(l)
		}
		c.leaves[id] = l
		return layout.Leaf{ID: id}
	}
	return nil
}

// toTodo returns the saved form of a layout tree.
func (c *canvas) toTodo(n layout.Node) todo.Node {
	switch n := n.(type) {
	case layout.Split:
		return todo.Split{Dir: n.Dir, Ratio: n.Ratio, A: c.toTodo(n.A), B: c.toTodo(n.B)}
	case layout.Leaf:
		return c.leaves[n.ID].node
	}
	return nil
}

// viewWidget returns the widget for a view's type. The service accepts
// only known types, so anything else is shown as a Checklist.
func (m *Model) viewWidget(v todo.View) widget.Widget {
	switch v.Type {
	case todo.ViewTable:
		return table.New(m.env, v)
	case todo.ViewNumber:
		return number.New(m.env, v)
	}
	return checklist.New(m.env, v)
}

// assign shows v in the widget at id and saves the canvas.
func (m *Model) assign(id layout.LeafID, v todo.View) tea.Cmd {
	if m.refuse(cantChange) {
		return nil
	}
	l := m.canvas.leaves[id]
	m.show(l, v)
	return tea.Batch(m.toLeaf(id, l.widget.Init()), m.saveCanvas())
}

// saveCanvas saves the open canvas as it is now. Saves never overlap: one
// asked for while another runs waits for it, and only the latest waiting
// save of each canvas is kept.
func (m *Model) saveCanvas() tea.Cmd {
	m.canvas.edits++
	s := canvasSave{
		canvas: todo.Canvas{ID: m.canvas.id, Name: m.canvas.name, Root: m.canvas.toTodo(m.canvas.root)},
		state:  m.canvas.state(),
	}
	if !m.saving {
		return m.startSave(s)
	}
	if i := slices.IndexFunc(m.queued, func(q canvasSave) bool { return q.canvas.ID == s.canvas.ID }); i >= 0 {
		m.queued[i] = s
	} else {
		m.queued = append(m.queued, s)
	}
	return nil
}

func (m *Model) startSave(s canvasSave) tea.Cmd {
	m.saving = true
	env := m.env
	return func() tea.Msg {
		_, err := env.Service.SaveCanvas(env.Ctx, s.canvas)
		return canvasSavedMsg{canvasSave: s, err: err}
	}
}

// saved handles the end of a canvas save: it starts the next waiting
// save, or, once none is left, what was waiting for saves to finish. When
// one fails for want of the server, the layout goes back to what was last
// saved, and the saves waiting, which hold the same change, are dropped.
func (m *Model) saved(msg canvasSavedMsg) tea.Cmd {
	m.saving = false
	open := m.canvas != nil && m.canvas.id == msg.canvas.ID
	gone := errors.Is(msg.err, todo.ErrNotFound) && !open
	var undone tea.Cmd
	switch {
	case connection.Lost(msg.err):
		m.report(msg.err)
		if open {
			latest := msg.state
			if i := slices.IndexFunc(m.queued, func(q canvasSave) bool { return q.canvas.ID == msg.canvas.ID }); i >= 0 {
				latest = m.queued[i].state
			}
			undone = m.layoutLost(latest)
		}
		m.queued = nil
	case msg.err != nil && !gone: // a canvas deleted elsewhere is followed, not an error
		m.status = fmt.Sprintf("saving canvas: %v", msg.err)
	case msg.err == nil && open:
		m.canvas.saved = msg.state
	}
	if len(m.queued) > 0 {
		s := m.queued[0]
		m.queued = m.queued[1:]
		return m.startSave(s)
	}
	cmds := append(m.afterSaves, undone)
	m.afterSaves = nil
	return tea.Batch(cmds...)
}

// whenSaved returns cmd if no canvas save is running. Otherwise it holds
// cmd until every save has finished, so that cmd (loading or deleting a
// canvas) sees the latest layouts.
func (m *Model) whenSaved(cmd tea.Cmd) tea.Cmd {
	if !m.saving {
		return cmd
	}
	m.afterSaves = append(m.afterSaves, cmd)
	return nil
}
