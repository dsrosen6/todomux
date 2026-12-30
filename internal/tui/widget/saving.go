package widget

import (
	tea "charm.land/bubbletea/v2"
)

// A Save makes a change, in a command. It returns the message that tells what
// became of it, or a batch of them, and why the change couldn't be made in the
// end, if it couldn't: not what the service refused on the way, if Save dealt
// with that.
type Save func() (tea.Msg, error)

// Saving returns the command running save, which quitting waits for: every
// change is made through it. It counts from now on, so the command must be run:
// see [Env.SavingLater] for one that may not be. With a nil save it is nil.
func (e Env) Saving(save Save) tea.Cmd {
	if save == nil {
		return nil
	}
	e.Saves.Add(1)
	return func() tea.Msg {
		msg, err := save()
		batch, ok := msg.(tea.BatchMsg)
		if !ok {
			return SavedMsg{Msg: msg, Err: err}
		}
		// Each has the error, as any of them may be handled first.
		cmds := tea.BatchMsg{func() tea.Msg { return SavedMsg{Err: err} }} // this one ends
		for _, c := range batch {
			if c != nil {
				cmds = append(cmds, e.Saving(func() (tea.Msg, error) { return c(), err }))
			}
		}
		return cmds
	}
}

// SavingLater is [Env.Saving] for the answer to a question, which may be no: it
// counts from when it is run.
func (e Env) SavingLater(save Save) tea.Cmd {
	return func() tea.Msg { return e.Saving(save)() }
}

// Asking returns cmd, which asks the canvas for a change or passes on what
// became of one, so that quitting waits for it as for the change itself: see
// [Env.Saving]. nil stays nil.
func (e Env) Asking(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return e.Saving(func() (tea.Msg, error) { return cmd(), nil })
}

// SavedMsg is the result of a command of [Env.Saving]. The root takes it off the
// count and handles Msg, which may be nil.
type SavedMsg struct {
	Msg tea.Msg
	// Err is why the change wasn't made, or may not have been.
	Err error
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
