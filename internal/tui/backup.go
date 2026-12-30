package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// WithBackup gives the app a way to copy the local database to a dated file
// beside it, which returns that file's path. It is called from a command, off
// the update loop. Without it, Back up database says that it can't.
func WithBackup(backup func(ctx context.Context) (path string, err error)) Option {
	return func(o *options) { o.backup = backup }
}

// backedUpMsg says where the copy of the database is, or why there is none.
type backedUpMsg struct {
	path string
	err  error
}

// backUp starts Back up database. On a client there is no database to copy,
// whether or not the server can be reached.
func (m *Model) backUp() tea.Cmd {
	backup, ctx := m.opts.backup, m.env.Ctx
	switch {
	case m.source != nil:
		m.status = "Your tasks are on the server: run `todomux backup` there"
		return nil
	case backup == nil:
		m.status = "todomux can't back up the database here"
		return nil
	}
	m.status = "Backing up the database…"
	return func() tea.Msg {
		path, err := backup(ctx)
		return backedUpMsg{path, err}
	}
}

// backedUp says how Back up database went.
func (m *Model) backedUp(msg backedUpMsg) {
	if msg.err != nil {
		m.status = msg.err.Error()
		return
	}
	m.good("Backed up to " + msg.path)
}
