package widget

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Linger keeps a task whose check was just toggled on screen after its
// view's filter drops it, so that ticking a task off a list of what is
// left to do shows it ticked before it goes. It stays, as the toggle left
// it, for [Env.DoneLinger] or until the cursor leaves it, whichever comes
// first; toggling it again while it lingers starts over, and unticking it
// keeps it, as the view includes it again. Checklists and Tables keep
// one each: the cursor is on the task toggled, so only one lingers.
//
// The widget calls [Linger.Start] when it toggles a task, [Linger.Keep]
// with each fresh result, and [Linger.Stop] when the cursor moves or a
// [LingerMsg] says the time is up, dropping the row Stop names.
type Linger struct {
	task todo.Task
	on   bool
	// kept is set while the task shows only because it lingers: the
	// last result left it out.
	kept bool
	gen  int
}

// LingerMsg says a linger's time is up. A widget passes it to
// [Linger.Expired].
type LingerMsg struct{ gen int }

// Start makes t, a task as its toggle left it, linger for d, and returns
// the command saying when the time is up, which gives up when ctx ends.
// With d of 0 or less nothing lingers. A task kept on screen by an earlier
// linger stays kept only if it is the same task: the widget stops another
// first.
func (l *Linger) Start(ctx context.Context, t todo.Task, d time.Duration) tea.Cmd {
	l.gen++
	if d <= 0 {
		l.on, l.kept = false, false
		return nil
	}
	l.kept = l.kept && l.on && l.task.ID == t.ID
	l.task, l.on = t, true
	gen := l.gen
	return After(ctx, d, LingerMsg{gen: gen})
}

// After returns a command giving msg once d has passed, or nothing once ctx
// ends. Give it [Env.Waits].
func After(ctx context.Context, d time.Duration, msg tea.Msg) tea.Cmd {
	return func() tea.Msg {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-timer.C:
			return msg
		case <-ctx.Done():
			return nil
		}
	}
}

// ID returns the lingering task's ID, or 0 when none lingers.
func (l *Linger) ID() todo.TaskID {
	if !l.on {
		return 0
	}
	return l.task.ID
}

// Kept reports whether the lingering task shows only because it lingers.
func (l *Linger) Kept() bool { return l.on && l.kept }

// Keep returns a fresh result's tasks with the lingering task put back at
// index at, where it was shown, when the result leaves it out; the
// result's slice is left as it was. at < 0 means it wasn't shown, and
// nothing is put back.
func (l *Linger) Keep(tasks []todo.Task, at int) []todo.Task {
	if !l.on {
		return tasks
	}
	l.kept = false
	if at < 0 || slices.ContainsFunc(tasks, func(t todo.Task) bool { return t.ID == l.task.ID }) {
		return tasks
	}
	l.kept = true
	return slices.Insert(slices.Clone(tasks), min(at, len(tasks)), l.task)
}

// Stop ends the linger, returning the ID of the task to drop from the
// rows when it showed only because it lingered, or 0.
func (l *Linger) Stop() todo.TaskID {
	id := todo.TaskID(0)
	if l.Kept() {
		id = l.task.ID
	}
	l.on, l.kept = false, false
	return id
}

// Expired reports whether msg ends the current linger, rather than one
// since stopped or started over.
func (l *Linger) Expired(msg LingerMsg) bool { return l.on && msg.gen == l.gen }
