package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// subscribedMsg carries the service's event channel once subscribed.
type subscribedMsg struct {
	events <-chan todo.Event
}

// eventMsg is one service event.
type eventMsg struct {
	event todo.Event
}

// subscribe returns a command subscribing to the service's events for as
// long as the app uses it.
func (m *Model) subscribe() tea.Cmd {
	env := m.env
	return func() tea.Msg {
		return subscribedMsg{events: env.Service.Subscribe(env.Waits)}
	}
}

// nextEvent returns a command waiting for the next event. It returns nil,
// ending the bridge, once the channel closes or ctx is cancelled.
func nextEvent(ctx context.Context, events <-chan todo.Event) tea.Cmd {
	return func() tea.Msg {
		select {
		case e, ok := <-events:
			if !ok {
				return nil
			}
			return eventMsg{event: e}
		case <-ctx.Done():
			return nil
		}
	}
}

// event keeps the open canvas in step with its saved layout and its
// widgets in step with their views, hands a service event to every widget
// (and the open overlay), each of which decides whether it needs to
// re-read, and waits for the next one. A change to canvases also re-reads
// the list of canvases behind the tabs. A Resync, which follows
// reconnecting to a server, also opens the canvas that was waiting for it.
func (m *Model) event(msg eventMsg) tea.Cmd {
	var list tea.Cmd
	if canvasChanged(msg.event) {
		list = m.listCanvases()
	}
	if msg.event.Kind == todo.Resync {
		list = tea.Batch(list, m.openWaiting())
	}
	return tea.Batch(m.followCanvas(msg.event), m.followViews(msg.event), m.broadcast(msg.event), list, nextEvent(m.env.Waits, m.events))
}
