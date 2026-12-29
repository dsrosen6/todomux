package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/link"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// linkOpenedMsg reports what became of opening address.
type linkOpenedMsg struct {
	address string
	err     error
}

func opening(address string) string { return "Opening " + address + "…" }

// openLink opens the first link in msg's texts in the browser, or copies it
// where there is none to open it with. Opening runs apart from the session, as
// an opener can take seconds and has nothing to do with the tasks.
func (m *Model) openLink(msg widget.OpenLinkMsg) tea.Cmd {
	address := ""
	for _, text := range msg.Texts {
		if address = link.First(text); address != "" {
			break
		}
	}
	switch {
	case address == "":
		m.status = "This task has no link"
		return nil
	case m.opts.openLink == nil:
		m.status = "No browser here, so copied " + address
		return func() tea.Msg { return clipboardMsg(address) }
	}
	m.good(opening(address))
	ctx, open := m.ctx, m.opts.openLink
	m.aside(func() tea.Msg { return linkOpenedMsg{address, open(ctx, address)} })
	return nil
}

// linkOpened says how opening a link went. That it did is only worth saying
// while the footer still says that it is being opened.
func (m *Model) linkOpened(msg linkOpenedMsg) {
	switch {
	case msg.err != nil:
		m.status = "Couldn't open the link: " + msg.err.Error()
	case m.status == opening(msg.address):
		m.good("Opened " + msg.address)
	}
}
