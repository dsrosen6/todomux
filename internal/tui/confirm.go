package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// confirmation is a yes/no question shown in the status bar. While one is
// open it sits in front of everything else: keys resolve against
// confirmStack only, clicks are ignored, and an answer closes it.
type confirmation struct {
	prompt string
	// yes runs when the answer is yes. A widget's confirm is already
	// tagged with its leaf.
	yes tea.Cmd
}

// confirmStack is the keymap context stack while a confirm is open.
var confirmStack = []keymap.Context{keymap.Confirm, keymap.Global}

// ask opens a confirm: yes runs if the user answers yes. It replaces any
// confirm already open.
func (m *Model) ask(prompt string, yes tea.Cmd) {
	m.confirm = &confirmation{prompt: prompt, yes: yes}
}

// answer handles an action while a confirm is open. Yes runs the confirmed
// command; no and cancel close the confirm; quit still quits. Other
// actions are ignored, leaving the question open.
func (m *Model) answer(a keymap.Action) tea.Cmd {
	switch a {
	case keymap.ConfirmYes:
		yes := m.confirm.yes
		m.confirm = nil
		return yes
	case keymap.ConfirmNo, keymap.Cancel:
		m.confirm = nil
	case keymap.Quit:
		return tea.Quit
	}
	return nil
}

// question is the prompt followed by the keys that answer it, such as
// `Delete task "Milk"? y/n`.
func (c *confirmation) question(env widget.Env) string {
	yes, no := env.KeyFor(keymap.ConfirmYes, confirmStack), env.KeyFor(keymap.ConfirmNo, confirmStack)
	if yes == "" || no == "" {
		return c.prompt
	}
	return c.prompt + " " + yes + "/" + no
}
