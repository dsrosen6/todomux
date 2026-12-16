package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// placeholder stands in for a view whose type has no widget yet.
//
// yagni: removed once Table and Number widgets exist.
type placeholder struct {
	view todo.View
}

func newPlaceholder(v todo.View) *placeholder { return &placeholder{view: v} }

func (p *placeholder) Init() tea.Cmd                             { return nil }
func (p *placeholder) Contexts() []keymap.Context                { return []keymap.Context{keymap.Widget} }
func (p *placeholder) Action(keymap.Action, int) (tea.Cmd, bool) { return nil, false }
func (p *placeholder) Text(tea.KeyPressMsg) tea.Cmd              { return nil }
func (p *placeholder) Click(int, int) tea.Cmd                    { return nil }
func (p *placeholder) Update(tea.Msg) tea.Cmd                    { return nil }
func (p *placeholder) Hints() []keymap.Action                    { return nil }

func (p *placeholder) Title() widget.Title {
	return widget.Title{Name: p.view.Name, Detail: widget.TypeName(p.view.Type)}
}

func (p *placeholder) View(width, height int, _ bool) string {
	msg := widget.TypeName(p.view.Type) + " views aren't supported yet"
	return widget.Block([]string{" " + widget.Faint.Render(msg)}, width, height)
}
