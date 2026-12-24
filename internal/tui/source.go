package tui

import (
	"context"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file is how the app changes from one service to another while it
// runs: from the local database to a server, say. There is one at a time,
// and nothing of the one before is left:
//
//  1. [Connections] has the new service ready, and the config file says so.
//  2. The app stops waiting for anything of the old one (its events, timers)
//     and takes no more input, and lets every other command finish, so that
//     no change still being saved is lost without a word (leave).
//  3. The model starts afresh over the new service, says what became of
//     those changes if they failed, and only then has the old service closed
//     (arrive).
//
// Every command's result is tagged with the session it was started in, so
// step 2 knows when all have finished, and one that came later all the same
// would be dropped. Only what is about updating todomux isn't: see
// [Model.aside].

// leaveLimit is how long the app waits for the old service to finish what
// it was asked, before it gives up and says that a change may not have been
// saved.
const leaveLimit = 5 * time.Second

// A session is the app's use of one service.
type session struct {
	// stopWaiting ends [widget.Env.Waits], and stop [widget.Env.Ctx].
	stopWaiting, stop context.CancelFunc
	// running counts the commands whose results haven't been handled.
	running atomic.Int64
}

func newSession(app context.Context) (s *session, ctx, waits context.Context) {
	ctx, stop := context.WithCancel(app)
	waits, stopWaiting := context.WithCancel(ctx)
	return &session{stopWaiting: stopWaiting, stop: stop}, ctx, waits
}

// sessionMsg is the result of a command started in a session. msg may be
// nil: the end of a command counts even when it has nothing to say.
type sessionMsg struct {
	session *session
	msg     tea.Msg
}

// clipboardMsg is text for the system clipboard. Only Bubble Tea's own
// message puts it there, and a session's results are wrapped.
type clipboardMsg string

// askBackgroundMsg asks the terminal for its background and text colors,
// which again only Bubble Tea's own messages do.
type askBackgroundMsg struct{}

// track counts cmd as running until its result has been handled.
func (s *session) track(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	s.running.Add(1)
	return s.wrap(cmd)
}

func (s *session) wrap(cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			var cmds tea.BatchMsg
			for _, c := range msg {
				if c != nil {
					cmds = append(cmds, s.wrap(c))
				}
			}
			if cmds == nil {
				return sessionMsg{s, nil}
			}
			s.running.Add(int64(len(cmds)) - 1) // this one becomes them
			return cmds
		case tea.QuitMsg:
			return msg
		case clipboardMsg:
			return s.direct(tea.SetClipboard(string(msg)))
		case askBackgroundMsg:
			return s.direct(tea.Batch(tea.RequestBackgroundColor, tea.RequestForegroundColor))
		default:
			return sessionMsg{s, msg}
		}
	}
}

// direct ends a command by running cmd, whose result is for Bubble Tea.
func (s *session) direct(cmd tea.Cmd) tea.Msg {
	return tea.BatchMsg{cmd, func() tea.Msg { return sessionMsg{s, nil} }}
}

// result unwraps a command's result, or reports false if it is another
// session's. Other messages are returned as they are.
func (s *session) result(msg tea.Msg) (tea.Msg, bool) {
	r, ok := msg.(sessionMsg)
	if !ok {
		return msg, true
	}
	if r.session != s {
		return nil, false
	}
	s.running.Add(-1)
	return r.msg, true
}

// idle reports whether every command has finished.
func (s *session) idle() bool { return s.running.Load() == 0 }

// A departure is the app leaving a service for the one [Connections] has
// now.
type departure struct {
	// limit stops what is still running when it takes too long.
	limit *time.Timer
}

// leave starts changing to the service that [Connections] has now. Update
// arrives there once every command about this one has finished.
func (m *Model) leave() {
	if m.leaving != nil {
		return
	}
	if m.opts.problem != nil {
		m.err = nil // it is settled
	}
	m.leaving = &departure{limit: time.AfterFunc(leaveLimit, m.session.stop)}
	m.session.stopWaiting()
}

// cutShort notes that something was stopped by the limit. A server's
// changes say so themselves, so there it was only a read.
func (m *Model) cutShort() {
	if m.source == nil {
		m.status = "A change may not have been saved"
	}
}

// arrive starts the app afresh over the service that [Connections] has now.
// The canvas with the open one's name opens, if there is one.
func (m *Model) arrive() tea.Cmd {
	m.leaving.limit.Stop()
	m.session.stop()
	lost := m.lostLeaving()

	if m.opts.settings != nil {
		m.reconfigure() // a change of them may have come meanwhile
	}
	conns := m.opts.connections
	src := conns.Current()
	o := m.opts
	o.problem = nil
	if m.canvas != nil {
		o.canvas = m.canvas.name
	}
	next := newModel(m.ctx, src.Service, o)
	next.width, next.height = m.width, m.height
	next.pageSize, next.browserSize = m.pageSize, m.browserSize
	next.settingsProblem, next.problemsShown = m.settingsProblem, m.problemsShown
	next.light, next.asked = m.light, m.asked
	next.news, next.releaseSettled = m.news, m.releaseSettled
	*m = *next

	now := "using the tasks on this machine"
	if src.Server != "" {
		now = "connected to " + src.Server
	}
	if lost != "" {
		m.status = lost + "; now " + now
	} else {
		m.notice = capitalize(now)
		m.status = m.notice
	}
	release := func() tea.Msg {
		if err := conns.Release(); err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return nil
	}
	return m.session.track(tea.Batch(m.subscribe(), m.watchSettings(), m.showProblems(), release))
}

// lostLeaving says what became of changes that were still being saved when
// the app left, if any failed: those since the key that chose to leave.
func (m *Model) lostLeaving() string {
	for len(m.failures) > 0 {
		m.report(<-m.failures)
	}
	switch {
	case m.failed != "":
		return m.failed
	case m.source == nil && m.status != "":
		return m.status
	case len(m.unsaved) > 0:
		return "What was typed last wasn't saved"
	}
	return ""
}
