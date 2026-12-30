package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// confirmation is a yes/no question shown in a modal. While one is
// open it sits in front of everything else: keys resolve against
// confirmStack only, clicks are ignored, and an answer closes it.
type confirmation struct {
	prompt string
	// yes runs when the answer is yes. A widget's confirm is already
	// tagged with its leaf.
	yes tea.Cmd
	// again, if set, is the action that asked: asking again is a yes.
	again keymap.Action
	// local says that it is about this machine alone, such as updating
	// todomux, so that it is answered while the server is out of reach.
	local bool
}

// confirmStack is the keymap context stack while a confirm is open.
var confirmStack = []keymap.Context{keymap.Confirm, keymap.Global}

// ask opens a confirm: yes runs if the user answers yes. It replaces any
// confirm already open. Every question is about a change, so none is asked
// while the server is out of reach. Quitting is called off for it.
func (m *Model) ask(prompt string, yes tea.Cmd) {
	if m.quitting {
		m.quitting, m.status = false, ""
	}
	if m.refuse(cantChange) {
		return
	}
	m.confirm = &confirmation{prompt: prompt, yes: yes}
}

// answer handles an action while a confirm is open. Yes runs the confirmed
// command, as does the action that asked if it counts as one, but while the
// server is out of reach the question stays open instead; no and cancel close
// the confirm. Other actions are ignored, leaving the question open.
func (m *Model) answer(a keymap.Action) tea.Cmd {
	if a == m.confirm.again {
		a = keymap.ConfirmYes
	}
	switch a {
	case keymap.ConfirmYes:
		if !m.confirm.local && m.refuse(cantChange) {
			return nil
		}
		yes := m.confirm.yes
		m.confirm = nil
		return m.env.Asking(yes)
	case keymap.ConfirmNo, keymap.Cancel:
		m.confirm = nil
	}
	return nil
}

// confirmTitle is the confirm modal's title.
const confirmTitle = "Confirm"

// confirmWidth is the widest a confirm modal gets.
const confirmWidth = 56

// confirmLayer draws the open confirm as a modal centred on the canvas:
// the prompt, wrapped. The keys that answer it are in the footer, as
// every modal's are.
func (m *Model) confirmLayer() *lipgloss.Layer {
	area := m.canvasArea()
	w := min(confirmWidth, area.W-2*overlayMargin)
	if w < 8 {
		w = area.W
	}
	body := strings.Join(widget.MessageLines(nil, m.confirm.prompt, max(1, w-4)), "\n")
	box := m.chrome.modal(confirmTitle, body, w, widget.Scroll{})
	x := area.X + (area.W-w)/2
	y := area.Y + max(0, (area.H-lipgloss.Height(box))/2)
	return lipgloss.NewLayer(box).X(x).Y(y)
}
