package mcpserver

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addTaskTools() {
	addTool(s, tool{
		name: "add_tasks", title: "Add tasks", effect: adds,
		description: `Adds one or more tasks to a collection. Example: {"collection":"Work","tasks":[{"title":"Send invoice","values":{"Due":"next friday","Status":"To do"}}]}. ` +
			`Columns left out start as list_collections says new tasks do; null starts one empty instead. ` + severalNote,
		refine: refineTasks,
	}, s.addTasks)
	addTool(s, tool{
		name: "edit_tasks", title: "Edit tasks", effect: replaces,
		description: `Changes one or more tasks, of any collection. Only what is named changes. Example: {"tasks":[{"id":12,"values":{"Due":"2026-12-20","Client":null}}]} sets one column and empties another. ` +
			`A new body replaces the whole old one: to add to it, read it with read_task first and send all of it. To mark tasks done, use complete_tasks. ` +
			`before puts a task elsewhere in its collection's own order, which views without a sort show; to set the whole order, name every task in it with before null. ` + severalNote,
		refine: refineTasks,
	}, s.editTasks)
	addTool(s, tool{
		name: "copy_tasks", title: "Copy tasks", effect: adds,
		description: "Adds a copy of each task to its collection, with its title, body and all its values, and gives the copies with their new IDs. " + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["ids"]) },
	}, s.copyTasks)
	addTool(s, tool{
		name: "complete_tasks", title: "Mark tasks done", effect: replaces,
		description: `Marks tasks done, or not done with done: false, as ticking them in the app does. Without view or done_when, the collection's own done_when decides, which list_collections gives and edit_collection sets. ` +
			`Give view to go by what marks tasks done in that view, as when the user is looking at it, or done_when to name a column yourself. ` + severalNote,
		refine: func(sc *jsonschema.Schema) { several(sc.Properties["ids"]) },
	}, s.completeTasks)
	addTool(s, tool{
		name: "delete_tasks", title: "Delete tasks", effect: replaces,
		description: "Moves tasks to the Trash, from where restore_from_trash brings them back for 30 days. A finished task is marked done with complete_tasks, not deleted, unless the user says delete. " + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["ids"]) },
	}, s.deleteTasks)
}

const severalNote = "Takes up to 100 in one call. Each is handled by itself: the reply says which failed and why, and the others stay done."

func refineTasks(sc *jsonschema.Schema) { several(sc.Properties["tasks"]) }

// A batch is what became of each item of a call that changes several.
type batch struct {
	// verb names those that were done in the reply, such as "added".
	verb     string
	done     []any
	failures []failure
	// unsure are those whose reply was lost.
	unsure []any
	// notTried are those after the server was lost.
	notTried []any
	note     string
	// also comes last in the reply.
	also fields
}

type failure struct {
	Item  any    `json:"item"`
	Error string `json:"error"`
}

// failed reports whether nothing at all was done, which marks the reply as
// an error.
func (b *batch) failed() bool { return len(b.done) == 0 }

// MarshalJSONTo implements [json.MarshalerTo], leaving out what is empty.
func (b *batch) MarshalJSONTo(enc *jsontext.Encoder) error {
	fs := fields{}
	if len(b.done) > 0 {
		fs = append(fs, field{b.verb, b.done})
	}
	if len(b.failures) > 0 {
		fs = append(fs, field{"failed", b.failures})
	}
	if len(b.unsure) > 0 {
		fs = append(fs, field{"may_have_been_saved", b.unsure})
	}
	if len(b.notTried) > 0 {
		fs = append(fs, field{"not_tried", b.notTried})
	}
	if b.note != "" {
		fs = append(fs, field{"note", b.note})
	}
	return append(fs, b.also...).MarshalJSONTo(enc)
}

// warn adds text to what the reply notes.
func (b *batch) warn(text string) {
	b.note = strings.TrimSpace(b.note + " " + text)
}

// each does do for every item, in order, and reports on each. item is how
// one is named in a failure. One that fails leaves the others be, except
// that losing the server ends the batch: the next would only wait to fail
// too, and the assistant is told what was never sent. Nothing is tried
// twice.
func each[T any](ctx context.Context, verb string, items []T, item func(T) any, do func(T) (any, error)) (*batch, error) {
	b := &batch{verb: verb}
	rest := func(i int) {
		for _, it := range items[i:] {
			b.notTried = append(b.notTried, item(it))
		}
	}
	for i, it := range items {
		if ctx.Err() != nil {
			rest(i)
			b.note = "The call was cancelled."
			break
		}
		r, err := do(it)
		switch {
		case err == nil:
			b.done = append(b.done, r)
			continue
		case errors.Is(err, todo.ErrMaybeSaved) || ctx.Err() != nil:
			b.unsure = append(b.unsure, item(it))
			rest(i + 1)
			b.note = fmt.Sprintf("The reply was lost (%v). What is under may_have_been_saved was either saved or not: look (list_collections, list_views, list_canvases, find_tasks, read_task or list_trash) before doing it again.", err)
		case errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrRefused):
			rest(i)
			b.note = fmt.Sprintf("%v. What is under not_tried was not saved.", err)
		default:
			b.failures = append(b.failures, failure{item(it), advised(err).Error()})
			continue
		}
		break
	}
	return b, nil
}

type newTask struct {
	Title  string  `json:"title" jsonschema:"the task in a few words, on one line"`
	Body   *string `json:"body,omitzero" jsonschema:"longer text for the task's page, of any length; lines are kept"`
	Values values  `json:"values,omitzero" jsonschema:"values for the collection's other columns, by column name: text, a number, true or false, a date, the name of an option or status, or a list of option names"`
}

type addTasksArgs struct {
	Collection string    `json:"collection" jsonschema:"the collection's name, as list_collections gives it"`
	Tasks      []newTask `json:"tasks"`
}

func (s *server) addTasks(ctx context.Context, in addTasksArgs) (any, error) {
	c, err := s.collection(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	t, err := s.table(ctx, c)
	if err != nil {
		return nil, err
	}
	check := t.Check
	return each(ctx, "added", in.Tasks, func(n newTask) any { return n.Title }, func(n newTask) (any, error) {
		given, err := s.taskArg(t, &n.Title, n.Body, n.Values)
		if err != nil {
			return nil, err
		}
		nt := todo.Task{CollectionID: c.ID, Title: *given.title, Values: given.custom}
		if given.body != nil {
			nt.Body = *given.body
		}
		task, err := s.svc.CreateTask(ctx, nt, s.query())
		if err != nil {
			return nil, err
		}
		r := t.brief(task)
		r.Done = t.done(check, task)
		return r, nil
	})
}

type taskEdit struct {
	ID     todo.TaskID       `json:"id" jsonschema:"the task's ID"`
	Title  *string           `json:"title,omitzero" jsonschema:"a new title"`
	Body   *string           `json:"body,omitzero" jsonschema:"a new body, in place of all of the old one; an empty string empties it"`
	Values values            `json:"values,omitzero" jsonschema:"new values by column name, as add_tasks takes them; null empties a column, and columns left out stay as they are"`
	Before part[todo.TaskID] `json:"before,omitzero" jsonschema:"the ID of another task of its collection to put it right before, in the collection's own order; null puts it last"`
}

type editTasksArgs struct {
	Tasks []taskEdit `json:"tasks"`
}

func (s *server) editTasks(ctx context.Context, in editTasksArgs) (any, error) {
	ts := s.tables()
	return each(ctx, "edited", in.Tasks, func(e taskEdit) any { return e.ID }, func(e taskEdit) (any, error) {
		task, err := s.svc.GetTask(ctx, e.ID, s.query())
		if err != nil {
			return nil, err
		}
		t, err := ts.of(ctx, task.CollectionID)
		if err != nil {
			return nil, err
		}
		given, err := s.taskArg(t, e.Title, e.Body, e.Values)
		if err != nil {
			return nil, err
		}
		p := todo.TaskPatch{Title: given.title, Body: given.body, Set: map[todo.ColumnID]todo.Value{}}
		for id, v := range given.custom {
			if v == nil {
				p.Clear = append(p.Clear, id)
			} else {
				p.Set[id] = v
			}
		}
		edits := p.Title != nil || p.Body != nil || len(given.custom) > 0
		if !edits && !e.Before.set {
			return nil, errors.New("nothing to change was given: name a title, body, values or before")
		}
		if edits {
			if task, err = s.svc.UpdateTask(ctx, e.ID, p, s.query()); err != nil {
				return nil, err
			}
		}
		if e.Before.set {
			if err := s.moveTask(ctx, e.ID, e.Before.value); err != nil {
				if edits {
					err = fmt.Errorf("the rest was changed, but the task wasn't moved: %w", err)
				}
				return nil, err
			}
		}
		r := t.brief(task)
		r.Done = t.done(t.Check, task)
		return r, nil
	})
}

// moveTask puts a task right before another, or last if before is 0. The
// service would put it before one in the Trash too, whose place nobody sees.
func (s *server) moveTask(ctx context.Context, id, before todo.TaskID) error {
	if before != 0 {
		if _, err := s.svc.GetTask(ctx, before, s.query()); err != nil {
			return err
		}
	}
	_, err := s.svc.MoveTasks(ctx, []todo.TaskID{id}, before)
	return err
}

type copyTasksArgs struct {
	IDs    []todo.TaskID `json:"ids" jsonschema:"the tasks' IDs"`
	Before todo.TaskID   `json:"before,omitzero" jsonschema:"the ID of a task of the same collection to put the copies right before, in the collection's own order; last if left out"`
}

func (s *server) copyTasks(ctx context.Context, in copyTasksArgs) (any, error) {
	ts := s.tables()
	return each(ctx, "copied", in.IDs, func(id todo.TaskID) any { return id }, func(id todo.TaskID) (any, error) {
		copies, err := s.svc.CopyTasks(ctx, []todo.TaskID{id}, in.Before, s.query())
		if err != nil {
			return nil, err
		}
		task := copies[0]
		t, err := ts.of(ctx, task.CollectionID)
		if err != nil {
			return nil, err
		}
		r := t.brief(task)
		r.Done = t.done(t.Check, task)
		return r, nil
	})
}

type doneArg struct {
	Column   string `json:"column" jsonschema:"the name of a checkbox or status column"`
	Status   string `json:"status,omitzero" jsonschema:"for a status column: the status that means done"`
	Category string `json:"category,omitzero" jsonschema:"for a status column, in place of status: the category of statuses that mean done"`
}

type completeTasksArgs struct {
	IDs      []todo.TaskID `json:"ids" jsonschema:"the tasks' IDs"`
	Done     *bool         `json:"done,omitzero" jsonschema:"false marks them not done; true if left out"`
	View     string        `json:"view,omitzero" jsonschema:"the name of a view whose idea of done to use"`
	DoneWhen *doneArg      `json:"done_when,omitzero" jsonschema:"what marks a task done, in place of view"`
}

func (s *server) completeTasks(ctx context.Context, in completeTasksArgs) (any, error) {
	want := in.Done == nil || *in.Done
	var view todo.View
	if in.View != "" {
		if in.DoneWhen != nil {
			return nil, errors.New("give view or done_when, not both")
		}
		var err error
		if view, err = s.view(ctx, in.View); err != nil {
			return nil, err
		}
	}
	ts := s.tables()
	return each(ctx, "changed", in.IDs, func(id todo.TaskID) any { return id }, func(id todo.TaskID) (any, error) {
		task, err := s.svc.GetTask(ctx, id, s.query())
		if err != nil {
			return nil, err
		}
		t, err := ts.of(ctx, task.CollectionID)
		if err != nil {
			return nil, err
		}
		var check todo.Check
		switch {
		case in.View != "":
			if view.Collection != task.CollectionID {
				return nil, fmt.Errorf("it is in %s, which isn't the collection that view %q shows", t.Name, view.Name)
			}
			if check = view.Check; t.doneWhen(check) == nil {
				return nil, fmt.Errorf("nothing marks tasks done in view %q. %s", view.Name, t.canMark())
			}
		case in.DoneWhen != nil:
			if check, err = t.check(*in.DoneWhen); err != nil {
				return nil, err
			}
		default:
			if check = t.Check; check.IsZero() {
				return nil, fmt.Errorf("nothing marks tasks done in %s: it has no done_when of its own, which edit_collection can set if the user wants one. %s", t.Name, t.canMark())
			}
		}
		r := t.checking(check)
		unchanged := r.Checked(task) == want
		if !unchanged {
			p, _ := r.ToggleCheck(task)
			if len(p.Set) == 0 && len(p.Clear) == 0 {
				return nil, fmt.Errorf("category %q has no status to give it", t.doneWhen(check).Category)
			}
			if task, err = s.svc.UpdateTask(ctx, id, p, s.query()); err != nil {
				return nil, err
			}
		}
		out := t.brief(task)
		out.Done, out.Unchanged = new(r.Checked(task)), unchanged
		return out, nil
	})
}

// checking returns a view of t that checks tasks off with c.
func (t table) checking(c todo.Check) todo.ViewResult {
	return todo.ViewResult{View: todo.View{Collection: t.ID, Check: c}, Collection: t.Collection, Columns: shown(t.custom)}
}

// done returns whether c checks task, or nil when c is none.
func (t table) done(c todo.Check, task todo.Task) *bool {
	if c.IsZero() {
		return nil
	}
	return new(t.checking(c).Checked(task))
}

// canMark says what could mark t's tasks done.
func (t table) canMark() string {
	var names []string
	for _, c := range t.custom {
		if c.Type == todo.TypeCheckbox || c.Type == todo.TypeStatus {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return t.Name + " has no checkbox or status column at all, so its tasks can't be marked done"
	}
	return "Say what does with done_when, naming one of its checkbox and status columns: " + quoted(names)
}

// check reads a, what marks a task of t done.
func (t table) check(a doneArg) (todo.Check, error) {
	none := todo.Check{}
	c, err := t.column(a.Column)
	if err != nil {
		return none, err
	}
	switch {
	case c.Type == todo.TypeCheckbox && a.Status == "" && a.Category == "":
		return todo.Check{Column: c.ID}, nil
	case c.Type == todo.TypeCheckbox:
		return none, fmt.Errorf("column %q is a checkbox: leave out status and category", c.Name)
	case c.Type != todo.TypeStatus:
		return none, fmt.Errorf("column %q can't mark tasks done. %s", c.Name, t.canMark())
	case (a.Status == "") == (a.Category == ""):
		var categories []string
		for _, k := range c.Categories {
			categories = append(categories, k.Name)
		}
		wrong := "nothing says what in %q means done"
		if a.Status != "" {
			wrong = "%q is given both a status and a category"
		}
		return none, fmt.Errorf(wrong+": give either a status or a category, not both. Its statuses: %s. Its categories: %s",
			c.Name, cmp.Or(quoted(labelsOf(c.Statuses())), "none"), cmp.Or(quoted(categories), "none"))
	case a.Status != "":
		o, err := option(c, a.Status)
		return todo.Check{Column: c.ID, Status: o.ID}, err
	}
	k, err := category(c, a.Category)
	return todo.Check{Column: c.ID, Category: k.ID}, err
}

type deleteTasksArgs struct {
	IDs []todo.TaskID `json:"ids" jsonschema:"the tasks' IDs"`
}

func (s *server) deleteTasks(ctx context.Context, in deleteTasksArgs) (any, error) {
	return each(ctx, "moved_to_trash", in.IDs, func(id todo.TaskID) any { return id }, func(id todo.TaskID) (any, error) {
		return id, s.svc.DeleteTask(ctx, id)
	})
}
