// Package checklist is the Checklist view type: a view's tasks as rows
// with a Done box and a title.
package checklist

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// contexts is the Checklist's keymap stack above Canvas and Global.
var contexts = []keymap.Context{keymap.Checklist, keymap.List, keymap.Widget}

// Model is a Checklist widget. It implements [widget.Widget].
type Model struct {
	env    widget.Env
	view   todo.View
	tasks  []todo.Task
	loaded bool
	cursor int
}

var _ widget.Widget = (*Model)(nil)

// New returns a Checklist showing v. Its data loads in Init.
func New(env widget.Env, v todo.View) *Model {
	return &Model{env: env, view: v}
}

// Init implements [widget.Widget].
func (m *Model) Init() tea.Cmd { return m.env.Query(m.view.ID) }

// Contexts implements [widget.Widget].
func (m *Model) Contexts() []keymap.Context { return contexts }

// Action implements [widget.Widget].
//
// yagni: tasks are read-only until Checklist editing lands.
func (m *Model) Action(keymap.Action, int) (tea.Cmd, bool) { return nil, false }

// Text implements [widget.Widget]. A Checklist has no text field yet.
func (m *Model) Text(tea.KeyPressMsg) tea.Cmd { return nil }

// Update implements [widget.Widget].
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(widget.ResultMsg); ok && msg.Result.View.ID == m.view.ID {
		m.view = msg.Result.View
		m.tasks = msg.Result.Tasks
		m.loaded = true
		m.cursor = min(m.cursor, max(0, len(m.tasks)-1))
	}
	return nil
}

// Title implements [widget.Widget].
func (m *Model) Title() widget.Title {
	t := widget.Title{Name: m.view.Name, Detail: widget.TypeName(todo.ViewChecklist)}
	if m.loaded {
		t.Detail += " · " + taskCount(len(m.tasks))
	}
	return t
}

func taskCount(n int) string {
	if n == 1 {
		return "1 task"
	}
	return fmt.Sprintf("%d tasks", n)
}

// Hints implements [widget.Widget].
func (m *Model) Hints() []keymap.Action { return nil }

// View implements [widget.Widget].
func (m *Model) View(width, height int, focused bool) string {
	if !m.loaded {
		return widget.Block(nil, width, height)
	}
	if len(m.tasks) == 0 {
		msg := "No tasks yet"
		if key := m.env.KeyFor(keymap.AddTask, widget.Stack(m)); key != "" {
			msg += " · " + key + " to add"
		}
		return widget.Block([]string{" " + widget.Faint.Render(msg)}, width, height)
	}
	// yagni: scrolling arrives with cursor movement.
	lines := make([]string, 0, min(len(m.tasks), height))
	for i, t := range m.tasks[:min(len(m.tasks), height)] {
		lines = append(lines, m.row(t, i == m.cursor, focused, width))
	}
	return widget.Block(lines, width, height)
}

// row renders one task. The cursor row is reversed in a focused widget and
// marked with a faint › otherwise.
func (m *Model) row(t todo.Task, cursor, focused bool, width int) string {
	box, title := "[ ]", t.Title
	if t.Done {
		box, title = "[x]", widget.Done.Render(t.Title)
	}
	switch {
	case cursor && focused:
		return widget.Cursor.Render(widget.Fit(" "+box+" "+t.Title, width))
	case cursor:
		return widget.Faint.Render("›") + box + " " + title
	}
	return " " + box + " " + title
}
