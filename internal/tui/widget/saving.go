package widget

import (
	tea "charm.land/bubbletea/v2"
)

// Saving marks cmd as one that makes a change, or asks the canvas for one, so
// that quitting waits for it: every change goes through it, but for one that is
// asked about first, which counts once the answer is yes. It counts from now on,
// so the command must be run. nil stays nil.
func (e Env) Saving(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	e.Saves.Add(1)
	return e.saving(cmd, false)
}

// saving is cmd, which has been counted, with each of its results as a
// [SavedMsg]. failed is set when a change that led to it failed.
func (e Env) saving(cmd tea.Cmd, failed bool) tea.Cmd {
	return func() tea.Msg {
		before := e.Saves.Failed()
		msg := cmd()
		failed := failed || e.Saves.Failed() != before
		batch, ok := msg.(tea.BatchMsg)
		if !ok {
			return SavedMsg{Msg: msg, Failed: failed}
		}
		cmds := make(tea.BatchMsg, 0, len(batch)+1)
		for _, c := range append(batch, func() tea.Msg { return nil }) { // one at least
			if c != nil {
				cmds = append(cmds, e.saving(c, failed))
			}
		}
		e.Saves.Add(len(cmds) - 1) // this one becomes them
		return cmds
	}
}

// SavedMsg is the result of a command marked with [Env.Saving]. The root takes
// it off the count and handles Msg, which may be nil.
type SavedMsg struct {
	Msg tea.Msg
	// Failed is set if the change wasn't made, or may not have been.
	Failed bool
}

// Tag returns cmd with its result, or each result of a batch, given to wrap.
func Tag(cmd tea.Cmd, wrap func(tea.Msg) tea.Msg) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg { return tagged(cmd(), wrap) }
}

func tagged(msg tea.Msg, wrap func(tea.Msg) tea.Msg) tea.Msg {
	switch msg := msg.(type) {
	case tea.BatchMsg:
		cmds := make(tea.BatchMsg, len(msg))
		for i, c := range msg {
			cmds[i] = Tag(c, wrap)
		}
		return cmds
	case SavedMsg: // which is for the root, whoever Msg is for
		msg.Msg = tagged(msg.Msg, wrap)
		return msg
	}
	return wrap(msg)
}
