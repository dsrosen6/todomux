package tui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/search"
)

// This file keeps the open canvas in step with its saved form, which
// another todomux process, or another window of this one, may change:
// its layout (splits, ratios, which view each widget shows), its name, its
// lock, and whether it still exists. Zoom and focus stay local.
//
// Changes from this process are not reloaded: a saved layout that matches
// what is shown is left alone, and one read before a later local change is
// dropped (that change is saved over it). Nothing reloads while a divider
// is being dragged; the drag's save, when it ends, wins.

// canvasRefreshedMsg carries the saved form of a canvas that differs from
// what was shown when it was read.
type canvasRefreshedMsg struct {
	// canvas is the open canvas it was read for, and edits its edit
	// count then.
	canvas *canvas
	edits  int
	saved  todo.Canvas
	views  map[todo.ViewID]todo.View
}

// canvasGoneMsg reports that the open canvas was found deleted.
type canvasGoneMsg struct {
	canvas *canvas
}

// followCanvas reacts to an event that may change the open canvas: one
// deleted elsewhere gives way to another, and one updated elsewhere (or
// after a Resync, which is how other processes' changes arrive) is
// re-read.
func (m *Model) followCanvas(e todo.Event) tea.Cmd {
	c := m.canvas
	if c == nil {
		return nil
	}
	switch e.Kind {
	case todo.CanvasDeleted:
		if e.CanvasID == c.id {
			return m.canvasGone()
		}
	case todo.CanvasUpdated:
		if e.CanvasID == c.id {
			return m.refreshCanvas()
		}
	case todo.Resync:
		return m.refreshCanvas()
	}
	return nil
}

// refreshCanvas returns a command reading the open canvas once pending
// saves have finished. It reports the saved form only when it differs from
// what is shown now, which it doesn't after this process's own saves.
func (m *Model) refreshCanvas() tea.Cmd {
	c := m.canvas
	shown := todo.Canvas{ID: c.id, Name: c.name, Root: c.toTodo(c.root), Locked: c.locked}
	edits := c.edits
	env := m.env
	return m.whenSaved(func() tea.Msg {
		saved, err := env.Service.GetCanvas(env.Ctx, shown.ID)
		switch {
		case errors.Is(err, todo.ErrNotFound):
			return canvasGoneMsg{canvas: c}
		case err != nil:
			return nil // the next event tries again
		}
		if reflect.DeepEqual(saved, shown) {
			return nil
		}
		views, err := loadViews(env, saved.Root)
		if err != nil {
			return nil
		}
		return canvasRefreshedMsg{canvas: c, edits: edits, saved: saved, views: views}
	})
}

// canvasRefreshed applies a canvas's saved form, unless the canvas has
// been replaced or changed here since it was read. While a divider is being
// dragged, only its lock is. A new name is remembered for the next launch.
func (m *Model) canvasRefreshed(msg canvasRefreshedMsg) tea.Cmd {
	c := m.canvas
	if c != msg.canvas || c.edits != msg.edits {
		return nil
	}
	m.setLocked(c.id, msg.saved.Locked)
	if m.drag != nil {
		return nil
	}
	var cmds []tea.Cmd
	if msg.saved.Name != c.name {
		c.name = msg.saved.Name
		if i := m.canvasIndex(); i >= 0 {
			m.canvases[i].name = c.name
		}
		cmds = append(cmds, m.remember(c.name))
	}
	if !reflect.DeepEqual(c.toTodo(c.root), msg.saved.Root) {
		cmds = append(cmds, m.relayout(msg.saved.Root, msg.views))
	}
	c.saved = c.state()
	return tea.Batch(cmds...)
}

// place is a widget's place in a layout tree: its path from the root and
// what it shows. id is its leaf, for a place in the shown tree, and search
// its search, for one on a canvas no longer open.
type place struct {
	path   layout.Path
	node   todo.WidgetNode
	id     layout.LeafID
	search search.State
}

// places lists the widgets of c, in order.
func (c *canvas) places() []place {
	var out []place
	shownPlaces(c.root, "", func(p layout.Path, id layout.LeafID) {
		out = append(out, place{path: p, node: c.leaves[id].node, id: id})
	})
	return out
}

// keepSearches remembers the open canvas's searches, for when it opens
// again.
func (m *Model) keepSearches() {
	if m.canvas == nil {
		return
	}
	places := m.canvas.places()
	for i, p := range places {
		places[i].search = m.canvas.leaves[p.id].searching().Kept()
	}
	if m.searches == nil {
		m.searches = map[todo.CanvasID][]place{}
	}
	m.searches[m.canvas.id] = places
}

// restoreSearches gives the widgets of the canvas just opened the
// searches they had when it was last open: each widget that still shows
// the same view.
func (m *Model) restoreSearches() {
	before, after := m.searches[m.canvas.id], m.canvas.places()
	for i, j := range matchPlaces(before, after) {
		if j >= 0 {
			m.canvas.leaves[after[i].id].restore(before[j].search)
		}
	}
}

// matchPlaces finds each widget of after in before, returning its index
// there or -1: the one that showed the same view, where that view is shown
// once before and after (a split moves the widget it splits), or else the
// one in the same place, showing the same view or both empty.
func matchPlaces(before, after []place) []int {
	found := make([]int, len(after))
	used := map[int]bool{}
	for i, a := range after {
		found[i] = -1
		if a.node.ViewID == 0 || count(after, a.node.ViewID) != 1 || count(before, a.node.ViewID) != 1 {
			continue
		}
		found[i] = slices.IndexFunc(before, func(b place) bool { return b.node.ViewID == a.node.ViewID })
		used[found[i]] = true
	}
	for i, a := range after {
		if found[i] >= 0 {
			continue
		}
		for j, b := range before {
			if !used[j] && b.path == a.path && b.node.ViewID == a.node.ViewID {
				found[i], used[j] = j, true
				break
			}
		}
	}
	return found
}

// relayout replaces the open canvas's tree with root. A widget that still
// shows the same view keeps its leaf, and so its state (cursor, scroll,
// a title being edited) and focus (see [matchPlaces]). Other widgets are
// built anew. When the focused widget has gone, focus goes to the widget
// in its place, or the first; zoom ends.
func (m *Model) relayout(root todo.Node, views map[todo.ViewID]todo.View) tea.Cmd {
	c := m.canvas
	before := c.places()
	var after []place
	savedPlaces(root, "", func(p layout.Path, n todo.WidgetNode) {
		after = append(after, place{path: p, node: n})
	})

	for i, j := range matchPlaces(before, after) {
		if j >= 0 {
			after[i].id = before[j].id
		}
	}

	var cmds []tea.Cmd
	leaves := make(map[layout.LeafID]*leaf, len(after))
	ids := make(map[layout.Path]layout.LeafID, len(after))
	for i, a := range after {
		if a.id != 0 {
			l := c.leaves[a.id]
			l.node = a.node
			leaves[a.id] = l
		} else {
			m.lastLeaf++
			after[i].id = m.lastLeaf
			l := &leaf{node: a.node}
			if v, ok := views[a.node.ViewID]; ok {
				m.show(l, v)
			} else {
				m.empty(l)
			}
			leaves[m.lastLeaf] = l
			cmds = append(cmds, m.toLeaf(m.lastLeaf, l.widget.Init()))
		}
		ids[a.path] = after[i].id
	}
	c.root = buildLayout(root, "", ids)
	c.leaves = leaves

	if _, ok := leaves[c.focus]; !ok {
		was := c.focus
		c.focus, c.zoomed = 0, false
		if i := slices.IndexFunc(before, func(b place) bool { return b.id == was }); i >= 0 {
			c.focus = ids[before[i].path]
		}
		if c.focus == 0 && len(after) > 0 {
			c.focus = after[0].id
		}
	}
	return tea.Batch(cmds...)
}

// count returns how many places show the view.
func count(places []place, view todo.ViewID) int {
	n := 0
	for _, p := range places {
		if p.node.ViewID == view {
			n++
		}
	}
	return n
}

// shownPlaces calls fn for each leaf of a shown tree, in order.
func shownPlaces(n layout.Node, p layout.Path, fn func(layout.Path, layout.LeafID)) {
	switch n := n.(type) {
	case layout.Split:
		shownPlaces(n.A, p+"a", fn)
		shownPlaces(n.B, p+"b", fn)
	case layout.Leaf:
		fn(p, n.ID)
	}
}

// savedPlaces calls fn for each widget of a saved tree, in order.
func savedPlaces(n todo.Node, p layout.Path, fn func(layout.Path, todo.WidgetNode)) {
	switch n := n.(type) {
	case todo.Split:
		savedPlaces(n.A, p+"a", fn)
		savedPlaces(n.B, p+"b", fn)
	case todo.WidgetNode:
		fn(p, n)
	}
}

// buildLayout returns the shown tree for a saved one, with the leaf at
// each path taken from ids.
func buildLayout(n todo.Node, p layout.Path, ids map[layout.Path]layout.LeafID) layout.Node {
	switch n := n.(type) {
	case todo.Split:
		return layout.Split{Dir: n.Dir, Ratio: n.Ratio, A: buildLayout(n.A, p+"a", ids), B: buildLayout(n.B, p+"b", ids)}
	case todo.WidgetNode:
		return layout.Leaf{ID: ids[p]}
	}
	return nil
}

// canvasGone gives way to the canvas that takes the open one's place in
// the list, as a delete here does, after it was deleted elsewhere. The
// footer says so.
func (m *Model) canvasGone() tea.Cmd {
	c := m.canvas
	index := max(0, m.canvasIndex())
	m.canvas, m.drag = nil, nil
	m.queued = slices.DeleteFunc(m.queued, func(q canvasSave) bool { return q.canvas.ID == c.id })
	m.status = fmt.Sprintf("Canvas %q was deleted elsewhere", c.name)
	env, moves := m.env, m.moves
	return m.whenSaved(m.env.Saving(func() (tea.Msg, error) {
		list, _, err := canvasesLeft(env)
		if err != nil && !connection.Lost(err) {
			return fatalMsg{err}, err
		}
		return canvasDeletedMsg{id: c.id, index: index, list: list, moves: moves}, nil
	}))
}
