package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// This file is quitting, which waits for the changes still being saved: on a
// server they take a while, and one may wait for another, such as an edit made
// during a long paste. If one fails the app stays open, to say so. Every command
// that makes a change is marked with [widget.Env.Saving], which counts it.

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

// stay has the app stay open after all, if it was to quit, as something failed.
func (m *Model) stay() {
	if m.quitting && m.status == m.quitStatus() {
		m.status = ""
	}
	m.quitting = false
}

// quitStatus is what the footer says while quitting waits.
func (m *Model) quitStatus() string {
	s := "Quitting once everything is saved"
	if key := m.env.KeyFor(keymap.Quit, canvasStack); key != "" {
		s += " · " + key + " to quit now"
	}
	return s
}
