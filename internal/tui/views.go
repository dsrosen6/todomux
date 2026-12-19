package tui

import (
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/collsettings"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/manager"
	"github.com/dsrosen6/todomux/internal/tui/viewsettings"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// openViewSettings opens View settings for the focused widget's view. An
// empty widget has none.
func (m *Model) openViewSettings() tea.Cmd {
	id, w := m.focused()
	if w == nil {
		return nil
	}
	view := m.canvas.leaves[id].node.ViewID
	if view == 0 {
		return nil
	}
	return m.openOverlay(viewsettings.New(m.env, view), id)
}

// openCollectionSettings opens the settings page of the focused widget's
// collection. An empty widget has none.
func (m *Model) openCollectionSettings() tea.Cmd {
	id, w := m.focused()
	if w == nil {
		return nil
	}
	view := m.canvas.leaves[id].node.ViewID
	if view == 0 {
		return nil
	}
	return m.openOverlay(collsettings.ForView(m.env, view), id)
}

// openManager opens the manager. The Collection settings opened from it
// fill the focused widget, if there is one.
func (m *Model) openManager() tea.Cmd {
	id, _ := m.focused()
	return m.openOverlay(manager.New(m.env), id)
}

// viewsCheckedMsg carries the current state of views shown on the canvas:
// views holds those that exist, and the rest have been deleted.
type viewsCheckedMsg struct {
	checked []todo.ViewID
	views   map[todo.ViewID]todo.View
	// rebuild rebuilds every checked view's widgets, as after a settings
	// change that widgets copy when they are built.
	rebuild bool
}

// followViews keeps the canvas's widgets in step with their views, which
// any client may change: a widget whose view is deleted becomes an empty
// widget, and one whose view changes type is rebuilt for the new type.
// The widgets themselves re-read their data.
//
// A deleted view's widgets are empty in the saved canvas too, with a link
// to the view, so nothing is saved here. When the view is restored, the
// canvas's own event fills them again (see [Model.followCanvas]).
func (m *Model) followViews(e todo.Event) tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	switch e.Kind {
	case todo.ViewDeleted:
		var cmds []tea.Cmd
		for _, id := range layout.Leaves(m.canvas.root) {
			if l := m.canvas.leaves[id]; l.node.ViewID == e.ViewID {
				m.empty(l)
				cmds = append(cmds, m.toLeaf(id, l.widget.Init()))
			}
		}
		return tea.Batch(cmds...)
	case todo.ViewUpdated:
		if m.shows(e.ViewID) {
			return m.checkViews([]todo.ViewID{e.ViewID}, false)
		}
	case todo.Resync:
		return m.checkViews(viewIDs(m.canvas.toTodo(m.canvas.root)), false)
	}
	return nil
}

// shows reports whether a widget on the canvas shows the view.
func (m *Model) shows(view todo.ViewID) bool {
	for _, l := range m.canvas.leaves {
		if l.node.ViewID == view {
			return true
		}
	}
	return false
}

// settingsOfflineMsg reports that widgets couldn't be rebuilt for a
// settings change for want of the server.
type settingsOfflineMsg struct{}

// reconfigureWidgets gives every widget on the canvas the settings as
// they are now, keeping what it shows. What reads differently with them,
// such as a filter on this week, follows once the server is back.
func (m *Model) reconfigureWidgets() {
	if m.canvas == nil {
		return
	}
	for _, l := range m.canvas.leaves {
		if r, ok := l.widget.(widget.Reconfigurer); ok {
			r.Reconfigure(m.env)
		}
	}
}

// checkViews returns a command reading the given views, to rebuild their
// widgets if rebuild is set.
func (m *Model) checkViews(ids []todo.ViewID, rebuild bool) tea.Cmd {
	if len(ids) == 0 {
		return nil
	}
	env := m.env
	return func() tea.Msg {
		views := map[todo.ViewID]todo.View{}
		for _, id := range ids {
			v, err := env.Service.GetView(env.Ctx, id)
			switch {
			case errors.Is(err, todo.ErrNotFound):
				continue
			case rebuild && connection.Lost(err):
				return settingsOfflineMsg{}
			case err != nil:
				return nil // the next event or restart tries again
			}
			views[id] = v
		}
		return viewsCheckedMsg{checked: ids, views: views, rebuild: rebuild}
	}
}

// viewsChecked brings the widgets showing checked views up to date.
func (m *Model) viewsChecked(msg viewsCheckedMsg) tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, id := range layout.Leaves(m.canvas.root) {
		l := m.canvas.leaves[id]
		if l.node.ViewID == 0 || !slices.Contains(msg.checked, l.node.ViewID) {
			continue
		}
		v, ok := msg.views[l.node.ViewID]
		switch {
		case !ok:
			m.empty(l)
		case msg.rebuild || v.Type != l.viewType:
			m.show(l, v)
		default:
			continue
		}
		cmds = append(cmds, m.toLeaf(id, l.widget.Init()))
	}
	return tea.Batch(cmds...)
}
