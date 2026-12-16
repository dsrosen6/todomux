package tui

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/checklist"
	"github.com/dsrosen6/todomux/internal/tui/emptywidget"
	"github.com/dsrosen6/todomux/internal/tui/layout"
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
}

// leaf is one widget on the canvas: what is saved, and what is shown.
type leaf struct {
	node   todo.WidgetNode
	widget widget.Widget
	// viewType is the type of the view shown, "" for an empty widget.
	// When a view's type changes, its widgets are rebuilt.
	viewType todo.ViewType
}

// show makes l show v, with a new widget for v's type.
func (m *Model) show(l *leaf, v todo.View) {
	l.node.ViewID, l.viewType = v.ID, v.Type
	l.widget = m.viewWidget(v)
}

// empty makes l an empty widget.
func (m *Model) empty(l *leaf) {
	l.node, l.viewType = todo.WidgetNode{}, ""
	l.widget = emptywidget.New(m.env)
}

// canvasLoadedMsg carries the canvas to open and the views its widgets
// show.
type canvasLoadedMsg struct {
	canvas todo.Canvas
	views  map[todo.ViewID]todo.View
}

// fatalMsg ends the app with an error.
type fatalMsg struct {
	err error
}

// canvasSavedMsg reports that a canvas save finished.
type canvasSavedMsg struct {
	err error
}

// loadCanvas returns a command that loads the canvas to open, creating
// Main with one empty widget when no canvas exists.
func (m *Model) loadCanvas() tea.Cmd {
	env := m.env
	return func() tea.Msg {
		canvases, err := env.Service.ListCanvases(env.Ctx)
		if err != nil {
			return fatalMsg{fmt.Errorf("loading canvases: %w", err)}
		}
		// yagni: the last-used canvas comes from the state file once
		// there are several.
		var c todo.Canvas
		if len(canvases) > 0 {
			c = canvases[0]
		} else {
			c, err = env.Service.SaveCanvas(env.Ctx, todo.Canvas{Name: firstCanvasName, Root: todo.WidgetNode{}})
			if err != nil {
				return fatalMsg{fmt.Errorf("creating canvas %s: %w", firstCanvasName, err)}
			}
		}

		views := map[todo.ViewID]todo.View{}
		for _, id := range viewIDs(c.Root) {
			v, err := env.Service.GetView(env.Ctx, id)
			switch {
			case errors.Is(err, todo.ErrNotFound):
				continue // the widget opens empty
			case err != nil:
				return fatalMsg{fmt.Errorf("loading canvas %s: %w", c.Name, err)}
			}
			views[id] = v
		}
		return canvasLoadedMsg{canvas: c, views: views}
	}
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
// returns the widgets' first commands.
func (m *Model) open(msg canvasLoadedMsg) tea.Cmd {
	c := &canvas{id: msg.canvas.ID, name: msg.canvas.Name, leaves: map[layout.LeafID]*leaf{}}
	c.root = m.fromTodo(c, msg.canvas.Root, msg.views)
	m.canvas = c

	var cmds []tea.Cmd
	for _, id := range layout.Leaves(c.root) {
		if c.focus == 0 {
			c.focus = id
		}
		cmds = append(cmds, m.toLeaf(id, c.leaves[id].widget.Init()))
	}
	return tea.Batch(cmds...)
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

// viewWidget returns the widget for a view's type.
func (m *Model) viewWidget(v todo.View) widget.Widget {
	switch v.Type {
	case todo.ViewChecklist:
		return checklist.New(m.env, v)
	case todo.ViewTable:
		return table.New(m.env, v)
	}
	return newPlaceholder(v)
}

// assign shows v in the widget at id and saves the canvas.
func (m *Model) assign(id layout.LeafID, v todo.View) tea.Cmd {
	l := m.canvas.leaves[id]
	m.show(l, v)
	return tea.Batch(m.toLeaf(id, l.widget.Init()), m.saveCanvas())
}

// saveCanvas saves the open canvas. Saves never overlap: one asked for
// while another runs happens when it finishes, with the latest layout.
func (m *Model) saveCanvas() tea.Cmd {
	if m.saving {
		m.saveAgain = true
		return nil
	}
	m.saving = true
	env := m.env
	c := todo.Canvas{ID: m.canvas.id, Name: m.canvas.name, Root: m.canvas.toTodo(m.canvas.root)}
	return func() tea.Msg {
		_, err := env.Service.SaveCanvas(env.Ctx, c)
		return canvasSavedMsg{err: err}
	}
}

// saved handles the end of a canvas save.
func (m *Model) saved(msg canvasSavedMsg) tea.Cmd {
	m.saving = false
	if msg.err != nil {
		m.status = fmt.Sprintf("saving canvas: %v", msg.err)
	}
	if m.saveAgain {
		m.saveAgain = false
		return m.saveCanvas()
	}
	return nil
}
