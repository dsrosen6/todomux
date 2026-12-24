package widget

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Linger keeps tasks just toggled on screen after their view's filter drops
// them, so that ticking a task off a list of what is left to do shows it
// ticked before it goes. They stay, as the toggle left them, for
// [Env.DoneLinger] or until the cursor leaves them, whichever comes first;
// toggling one again while it lingers starts over, and unticking it keeps it,
// as the view includes it again. Several linger only when they were selected
// and toggled together, and go together.
//
// The widget calls [Linger.Start] when it toggles tasks, [Linger.Keep]
// with each fresh result, and [Linger.Stop] when the cursor moves off them or
// a [LingerMsg] says the time is up, dropping the rows Stop names.
type Linger struct {
	tasks []lingering
	gen   int
}

// lingering is one task that lingers.
type lingering struct {
	task todo.Task
	// kept is set while the task shows only because it lingers: the
	// last result left it out.
	kept bool
}

// LingerMsg says a linger's time is up. A widget passes it to
// [Linger.Expired].
type LingerMsg struct{ gen int }

// Start makes toggled, tasks as their toggle left them, linger for d, along
// with those that linger already, and returns the command saying when the
// time is up, which gives up when ctx ends. With d of 0 or less nothing
// lingers.
func (l *Linger) Start(ctx context.Context, d time.Duration, toggled ...todo.Task) tea.Cmd {
	l.gen++
	if d <= 0 {
		l.tasks = nil
		return nil
	}
	for _, t := range toggled {
		if i := l.index(t.ID); i >= 0 {
			l.tasks[i].task = t
		} else {
			l.tasks = append(l.tasks, lingering{task: t})
		}
	}
	return After(ctx, d, LingerMsg{gen: l.gen})
}

func (l *Linger) index(id todo.TaskID) int {
	return slices.IndexFunc(l.tasks, func(o lingering) bool { return o.task.ID == id })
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

// On reports whether any task lingers.
func (l *Linger) On() bool { return len(l.tasks) > 0 }

// Has reports whether the task with the given ID lingers.
func (l *Linger) Has(id todo.TaskID) bool { return l.index(id) >= 0 }

// Kept returns the tasks that show only because they linger.
func (l *Linger) Kept() []todo.TaskID {
	var ids []todo.TaskID
	for _, o := range l.tasks {
		if o.kept {
			ids = append(ids, o.task.ID)
		}
	}
	return ids
}

// Keep returns a fresh result's tasks with the lingering tasks that the result
// leaves out put back where they were shown, which at says, by their index; the
// result's slice is left as it was. A negative index means that one wasn't
// shown, and it isn't put back.
func (l *Linger) Keep(tasks []todo.Task, at func(todo.TaskID) int) []todo.Task {
	type place struct{ lingers, at int }
	var out []place
	for i, o := range l.tasks {
		n := at(o.task.ID)
		l.tasks[i].kept = n >= 0 && !slices.ContainsFunc(tasks, func(t todo.Task) bool { return t.ID == o.task.ID })
		if l.tasks[i].kept {
			out = append(out, place{i, n})
		}
	}
	if len(out) == 0 {
		return tasks
	}
	slices.SortFunc(out, func(a, b place) int { return a.at - b.at }) // each goes after those before it
	tasks = slices.Clone(tasks)
	for _, p := range out {
		tasks = slices.Insert(tasks, min(p.at, len(tasks)), l.tasks[p.lingers].task)
	}
	return tasks
}

// Stop ends the linger, returning the tasks to drop from the rows, which
// showed only because they lingered.
func (l *Linger) Stop() []todo.TaskID {
	ids := l.Kept()
	l.tasks = nil
	return ids
}

// Forget ends the linger of one task, which is being deleted.
func (l *Linger) Forget(id todo.TaskID) {
	l.tasks = slices.DeleteFunc(l.tasks, func(o lingering) bool { return o.task.ID == id })
}

// Expired reports whether msg ends the current linger, rather than one
// since stopped or started over.
func (l *Linger) Expired(msg LingerMsg) bool { return l.On() && msg.gen == l.gen }
