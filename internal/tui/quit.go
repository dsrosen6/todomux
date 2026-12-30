package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// This file is quitting, which waits for the changes still being saved: on a
// server they take a while, and one may wait for another, such as an edit made
// during a long paste. If one fails the app stays open, to say so, as it does
// to ask a question that was still being prepared (see [Model.ask]). Every
// change is made through [widget.Env.Saving], which counts it.

// errUnsaved is the error the app ends with when it didn't wait.
var errUnsaved = errors.New("todomux quit before everything was saved: check your last changes")

// quit quits, once every change has been saved. Quitting again meanwhile quits
// at once: see [Model.Err].
func (m *Model) quit() tea.Cmd {
	if m.quitting || !m.unfinished() {
		return tea.Quit
	}
	m.quitting = true
	return nil
}

// unfinished reports whether any change is still to be saved, those waiting for
// another included.
func (m *Model) unfinished() bool { return m.env.Saves.Running() || len(m.queue) > 0 }

// stay has the app stay open after all, if it was to quit, as a change couldn't
// be made. The footer says why, in err's words unless what handles the change has
// better ones.
func (m *Model) stay(err error) {
	switch {
	case m.quitting:
		m.quitting, m.status = false, m.env.WithUnlock(err)
		m.stayed = &reason{err: err}
	case m.stayed != nil && errors.Is(err, m.stayed.err):
		m.stayed.said = "" // it is the same change, which may be handled only now
	}
}

// A reason is why the app stays open although it was to quit.
type reason struct {
	err error
	// said is what the footer says of it, "" while that is being worded.
	said string
}

// keepReason keeps the reason the app stayed open in the footer, whatever has
// finished since. Only typed text that would be lost with the connection matters
// more.
func (m *Model) keepReason() {
	switch {
	case m.stayed == nil:
	case m.stayed.said == "", strings.HasPrefix(m.status, orphanStatus):
		m.stayed.said = m.status
	default:
		m.status = m.stayed.said
	}
}

// quitStatus is what the footer says while quitting waits.
func (m *Model) quitStatus() string {
	s := "Quitting once everything is saved"
	if key := m.env.KeyFor(keymap.Quit, canvasStack); key != "" {
		s += " · " + key + " to quit now"
	}
	return s
}
