// Package widget is the contract between the canvas and what a widget
// shows: the [Widget] interface every view type (and the empty widget)
// implements, the [Env] they are built with, and the messages they send to
// the canvas.
//
// A widget never knows where it sits on the canvas. The canvas tags the
// messages produced by a widget's commands, so results come back to the
// widget that asked for them, and handles the requests in this package
// ([AssignViewMsg], [ConfirmMsg], [ErrorMsg]) on the widget's behalf.
//
// Overlays (View settings, and later the manager, pickers and help) send
// the same requests, plus [CloseMsg], [CloseAllMsg],
// [CollectionSettingsMsg] and [BrowseMsg]. Checklists and Tables ask for the task page with
// [OpenTaskMsg]. An
// overlay's AssignViewMsg is for the widget it was opened from.
package widget

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// Env is what every widget is built with.
type Env struct {
	// Ctx bounds the widget's service calls; it is cancelled when the app
	// exits, or has finished with the service.
	Ctx context.Context
	// Waits bounds commands that only wait for something, such as a timer
	// ([After]). It ends before Ctx when the app changes to another
	// service, which waits for every other command to finish.
	Waits   context.Context
	Service todo.Service
	// Remote is set when the service is on another machine, so that the
	// connection can be lost: see [LostText].
	Remote bool
	// Keymap is the active keymap, for empty-state and hint key names.
	Keymap keymap.Keymap
	// QueryOptions are sent with every service call that takes them.
	QueryOptions todo.QueryOptions
	// Dates is how dates are shown and typed.
	Dates datefmt.Format
	// NumberStyle is how Number widgets draw their number when their
	// view doesn't say. Empty is [todo.NumberSolid].
	NumberStyle todo.NumberStyle
	// ColumnMarkers shows ‹N and N› at the ends of a Table's header,
	// counting the columns scrolled out of view on each side.
	ColumnMarkers bool
	// Dividers is how a Table divides its cells.
	Dividers Dividers
	// Lines is what a Table draws its lines with.
	Lines Lines
	// DoneLinger is how long a task whose check was just toggled stays
	// on screen after the view's filter drops it (see [Linger]).
	DoneLinger time.Duration
	// Saves counts the changes being saved, which quitting waits for: see
	// [Env.Saving].
	Saves *connection.Saves
}

// Dividers is how a Table divides its cells. Every style draws a line
// under the header; the zero value is [DividersFull].
type Dividers string

const (
	// DividersFull draws vertical bars between columns the full height
	// of the rows, and no lines between rows.
	DividersFull Dividers = "full"
	// DividersHeader draws the bars in the header only.
	DividersHeader Dividers = "header"
	// DividersGrid draws full cell borders: the bars, and a line between
	// every two rows.
	DividersGrid Dividers = "grid"
	// DividersUnderline draws the bars and a dim underline along each
	// row, in the row's own cells, taking no extra lines.
	DividersUnderline Dividers = "underline"
	// DividersStripes draws the bars and shades every other row.
	DividersStripes Dividers = "stripes"
)

// Lines is what a Table draws its lines with; the zero value is
// [LinesFitted].
type Lines string

const (
	// LinesFitted has the lines at the edges of their cells, so that the
	// highlight of the cell under the cursor ends at them. Some terminals
	// can't draw where they cross.
	LinesFitted Lines = "fitted"
	// LinesPlain has ordinary box-drawing lines, which every terminal draws.
	// The highlight runs past them by half a cell.
	LinesPlain Lines = "plain"
)

// A Widget is the content of one widget on a canvas. Widgets are used
// through pointers and update themselves in place; their commands run
// asynchronously and their results come back through Update.
//
// Commands must not use tea.Sequence: the canvas wraps each result to
// route it back, and only plain messages and tea.BatchMsg survive that.
type Widget interface {
	// Init returns the widget's first command, such as loading its data.
	Init() tea.Cmd

	// Contexts returns the keymap contexts the widget adds to the stack,
	// most specific first, without the Canvas and Global contexts the
	// canvas adds below them. A widget with a text field open puts a
	// text context (such as keymap.Editing) first, or after a context whose keys
	// aren't text for now (an option picker's toggle).
	Contexts() []keymap.Context

	// Action handles a resolved action with its count (0 when none
	// typed). It reports whether the widget handled it; if not, the
	// canvas does.
	Action(a keymap.Action, count int) (cmd tea.Cmd, handled bool)

	// Text receives a key that a text context (keymap.Editing) left
	// unbound: it is text for the widget's open text field.
	Text(msg tea.KeyPressMsg) tea.Cmd

	// Click handles a left click at (x, y), relative to the widget's
	// body. The canvas has already focused the widget. act is an action for
	// the canvas to carry out then as if its key had been pressed, what enter
	// does on a row clicked twice, or "" for none.
	Click(x, y int) (cmd tea.Cmd, act keymap.Action)

	// Update receives every other message for the widget: the results of
	// its own commands, and every [todo.Event] from the service. A widget
	// re-reads what it shows when an event affects it ([todo.Event.Affects]
	// for a view).
	Update(msg tea.Msg) tea.Cmd

	// Title describes what the widget's top border says.
	Title() Title

	// Hints lists the actions worth showing in the footer now, most
	// useful first. The canvas looks their keys up in the keymap.
	Hints() []keymap.Action

	// View renders the widget's body to fill width × height cells.
	View(width, height int, focused bool) string
}

// A Dragger is a widget or overlay with something in it to drag, such as a
// Table's header borders, or its rows to select them. After a left click in its
// body, the canvas sends it where the mouse moves, relative to the body as for
// Click, until the button is released or something opens over it. The widget
// decides from the click whether a drag began; it ignores moves otherwise.
type Dragger interface {
	// Drag reports that the mouse moved to (x, y) with the button held.
	Drag(x, y int) tea.Cmd
	// Release reports that the button was released, or that the drag is over
	// because something opened over the widget.
	Release() tea.Cmd
}

// A Hoverer is a widget that shows what is under the mouse, such as the
// Table's column divider about to be dragged. Whenever the mouse moves
// with no button held, the canvas tells every Hoverer on it where the
// mouse is, relative to its body as for Click: outside the body when the
// mouse is elsewhere, so it lets go.
type Hoverer interface {
	Hover(x, y int)
}

// A Reconfigurer is a widget or overlay that can take new settings as it
// is. The canvas rebuilds widgets for a change in the Settings menu, which
// reads their data again. With the server out of reach, or when the config
// file was changed outside the app, which can be at any moment, it gives
// them the new settings so instead, and they keep showing what they have.
type Reconfigurer interface {
	Reconfigure(env Env)
}

// LostText is a message reporting the end of a save that may carry typed
// text which couldn't be saved because the connection was lost. A widget
// or overlay getting one back opens the field again with the text as it
// was typed, or, while something else is open in it, once that closes.
// When the overlay that sent it has closed, the canvas gives it the
// message all the same and opens it again.
type LostText interface {
	// LostText returns the text, or "" when none was lost.
	LostText() string
}

// A HintLabeler is a widget that describes some of its hints in its own
// words for the moment, such as "stop adding" for the action that
// cancels an edit while the user adds task after task. The canvas asks it
// for each hint.
type HintLabeler interface {
	// HintLabel returns how the footer describes a, or "" for the
	// action's own description.
	HintLabel(a keymap.Action) string
}

// Title is what a widget's border says in its top edge.
type Title struct {
	// Name is the view's name (or a title override), shown first.
	Name string
	// Detail is shown at the right of the top edge, such as "3 tasks". It
	// is dropped first when the widget is narrow.
	Detail string
	// Mode is a mode the widget is in, such as "resizing Store", shown
	// after the detail in the accent color; "" for none.
	Mode string
	// Locked marks the name: the view is locked (see
	// [todo.Service.LockView]).
	Locked bool
}

// AssignViewMsg asks the canvas to show View in the widget that sent it,
// saving the canvas.
type AssignViewMsg struct {
	View todo.View
}

// ConfirmMsg asks the canvas to put a yes/no question to the user in a
// modal. If the answer is yes, the canvas runs Yes for the widget that
// asked, and Yes's result comes back to that widget; otherwise nothing
// happens.
type ConfirmMsg struct {
	// Prompt is the question, such as `Close the empty widget?`. The canvas
	// adds the keys that answer it.
	Prompt string
	Yes    tea.Cmd
}

// Confirm returns a command asking the canvas to confirm prompt before
// running yes. See [ConfirmMsg].
func Confirm(prompt string, yes tea.Cmd) tea.Cmd {
	return func() tea.Msg { return ConfirmMsg{Prompt: prompt, Yes: yes} }
}

// EditMsg asks the canvas to give a task, or several at once, a new value in
// one column: every edit of a task in the app goes through it, a toggle
// included, so that one Undo can take all of it back. It is carried out even
// if what asked has closed.
type EditMsg struct {
	// Edits are the tasks to change, all of one collection.
	Edits []TaskEdit
	// Column is the column edited, which may be Title or the body.
	Column todo.Column
	// Done makes the message that tells what asked how it went, with the
	// tasks saved, even if then one couldn't be. Of several, one that has been
	// deleted meanwhile is left out. The canvas doesn't report a failure
	// otherwise.
	Done func([]todo.Task, error) tea.Msg
}

// A TaskEdit is a change to one task.
type TaskEdit struct {
	// Task is the task as it was shown before the edit.
	Task  todo.Task
	Patch todo.TaskPatch
}

// Edit returns a command asking the canvas to change column c of t with p.
// See [EditMsg].
func (e Env) Edit(t todo.Task, c todo.Column, p todo.TaskPatch, done func(todo.Task, error) tea.Msg) tea.Cmd {
	return e.EditAll([]TaskEdit{{Task: t, Patch: p}}, c, func(saved []todo.Task, err error) tea.Msg {
		if len(saved) == 0 {
			return done(todo.Task{}, err)
		}
		return done(saved[0], err)
	})
}

// EditAll returns a command asking the canvas to make edits, all to column c,
// as one. See [EditMsg].
func (e Env) EditAll(edits []TaskEdit, c todo.Column, done func([]todo.Task, error) tea.Msg) tea.Cmd {
	return e.Asking(func() tea.Msg { return EditMsg{Edits: edits, Column: c, Done: done} })
}

// AddMsg asks the canvas to add a task, or several at once, as [EditMsg] does
// for edits: every task typed or pasted in the app is added through it.
type AddMsg struct {
	// Tasks are the tasks to add, in order, all of one collection.
	Tasks []todo.Task
	// Done makes the message that tells what asked how it went, with the tasks
	// added: all of them, or those before the first that couldn't be. Of
	// several, the canvas says how many that was; it doesn't report the failure
	// of one otherwise.
	Done func([]todo.Task, error) tea.Msg
}

// Add returns a command asking the canvas to add t. See [AddMsg].
func (e Env) Add(t todo.Task, done func(todo.Task, error) tea.Msg) tea.Cmd {
	return e.AddAll([]todo.Task{t}, func(added []todo.Task, err error) tea.Msg {
		if len(added) == 0 {
			return done(todo.Task{}, err)
		}
		return done(added[0], err)
	})
}

// AddAll returns a command asking the canvas to add tasks as one. See [AddMsg].
func (e Env) AddAll(tasks []todo.Task, done func([]todo.Task, error) tea.Msg) tea.Cmd {
	return e.Asking(func() tea.Msg { return AddMsg{Tasks: tasks, Done: done} })
}

// FoundMsg tells the canvas that Task, whose adding the connection was lost
// under, was added after all, so that Undo takes it back too: with the task
// With, the last one added before it as one, or on its own if that is 0.
type FoundMsg struct {
	Task todo.Task
	With todo.TaskID
}

// Found returns a command telling the canvas that t was added after all. See
// [FoundMsg].
func Found(t todo.Task, with todo.TaskID) tea.Cmd {
	return func() tea.Msg { return FoundMsg{Task: t, With: with} }
}

// DeleteMsg asks the canvas to move Things to the Trash: every delete in
// the app goes through it, so that the footer can say what was deleted and
// one Undo can bring all of it back. It is carried out even if what asked has
// closed.
type DeleteMsg struct {
	Things []Thing
	// Collection is the one that Things are tasks of, 0 when they are
	// anything else. Such tasks are remembered for [PutMsg].
	Collection todo.CollectionID
	// Done makes the message that tells what asked how it went. The canvas
	// reports neither a success nor a failure to it otherwise.
	Done func(error) tea.Msg
}

// A Thing is something to delete.
type Thing struct {
	Ref todo.TrashRef
	// Name is the thing's name, or a task's title.
	Name string
}

// Delete returns a command asking the canvas to delete the thing ref names,
// called name. See [DeleteMsg].
func Delete(ref todo.TrashRef, name string, done func(error) tea.Msg) tea.Cmd {
	return DeleteAll([]Thing{{Ref: ref, Name: name}}, done)
}

// DeleteTasks returns a command deleting tasks, which are of one collection,
// as one. See [DeleteMsg].
func (e Env) DeleteTasks(tasks []todo.Task, done func(error) tea.Msg) tea.Cmd {
	msg := DeleteMsg{Things: ThingsOf(tasks), Done: done}
	if len(tasks) > 0 {
		msg.Collection = tasks[0].CollectionID
	}
	return e.Asking(func() tea.Msg { return msg })
}

// ThingsOf returns tasks as things.
func ThingsOf(tasks []todo.Task) []Thing {
	things := make([]Thing, len(tasks))
	for i, t := range tasks {
		things[i] = Thing{Ref: todo.InTrash(t.ID), Name: t.Title}
	}
	return things
}

// DeleteAll returns a command asking the canvas to delete all of things as
// one. See [DeleteMsg].
func DeleteAll(things []Thing, done func(error) tea.Msg) tea.Cmd {
	return func() tea.Msg { return DeleteMsg{Things: things, Done: done} }
}

// TrashMsg asks the canvas to open the Trash over the overlay that sent
// it, which comes back when the Trash closes.
type TrashMsg struct{}

// CloseMsg asks the canvas to close the overlay that sent it.
type CloseMsg struct{}

// Close is a command asking the canvas to close the overlay that runs it.
// See [CloseMsg].
func Close() tea.Msg { return CloseMsg{} }

// CloseAllMsg asks the canvas to close the overlay that sent it and
// every overlay it was opened over, back to the canvas, as once a view
// chosen in Collection settings opened from the manager is in its widget.
type CloseAllMsg struct{}

// CloseAll is a command asking the canvas to close every open overlay.
// See [CloseAllMsg].
func CloseAll() tea.Msg { return CloseAllMsg{} }

// CollectionSettingsMsg asks the canvas to open the settings page of
// the collection with the given ID, in place of the overlay that sent it.
type CollectionSettingsMsg struct {
	Collection todo.CollectionID
}

// BrowseMsg asks the canvas to open the collection browser of the
// collection with the given ID: every task of the collection in a fixed
// table. Sent by an overlay, it opens over it, which comes back when the
// browser closes.
type BrowseMsg struct {
	Collection todo.CollectionID
}

// OpenTaskMsg asks the canvas to open the task page of Task over the
// canvas. Edit, when not 0, is a column whose field opens for editing at
// once (a Text value of several lines the Table can't edit in its cell), as
// At says. View is the view the task was opened from, whose check says there
// too whether the task is done, or 0.
type OpenTaskMsg struct {
	Task todo.TaskID
	View todo.ViewID
	Edit todo.ColumnID
	At   EditAt
}

// OpenTask returns a command asking the canvas to open the task page of
// task id, opened from view. See [OpenTaskMsg].
func OpenTask(id todo.TaskID, view todo.ViewID) tea.Cmd {
	return func() tea.Msg { return OpenTaskMsg{Task: id, View: view} }
}

// OpenLinkMsg asks the canvas to open the first link in Texts, tried in
// order, in the browser, or to say that the task has none.
type OpenLinkMsg struct {
	Texts []string
}

// OpenLink returns a command asking the canvas to open the first link of t:
// in at, the text of the cell or field under the cursor, the title, the Text
// columns in the collection's order, hidden ones too, or the body. columns are
// the collection's, in any order. See [OpenLinkMsg].
func OpenLink(at string, t todo.Task, columns []todo.Column) tea.Cmd {
	columns = slices.DeleteFunc(slices.Clone(columns), func(c todo.Column) bool {
		return !todo.IsCustom(c.ID) || c.Type != todo.TypeText
	})
	// A view has an order of its own; the collection's is the one they were
	// created in, as their IDs are.
	slices.SortFunc(columns, func(a, b todo.Column) int { return cmp.Compare(a.ID, b.ID) })
	texts := []string{at, t.Title}
	for _, c := range columns {
		text, _ := t.Values[c.ID].(todo.Text)
		texts = append(texts, string(text))
	}
	msg := OpenLinkMsg{Texts: append(texts, t.Body)}
	return func() tea.Msg { return msg }
}

// ColumnsOf returns columns without what a view says of them.
func ColumnsOf(columns []todo.ViewColumn) []todo.Column {
	out := make([]todo.Column, len(columns))
	for i, c := range columns {
		out[i] = c.Column
	}
	return out
}

// EditAt is how a text field opens on the value it edits.
type EditAt int

const (
	// AtEnd has the text cursor after the text.
	AtEnd EditAt = iota
	// AtStart has it before the text.
	AtStart
	// Cleared has no text.
	Cleared
	// AtText is to go to a place in the text first: in normal mode at its
	// start, where fields have Vim's modes and there is any text. Else it is
	// AtEnd.
	AtText
)

// EditAtOf is how the field that a opens, one of the actions that edit what
// the cursor is on, opens.
func EditAtOf(a keymap.Action) EditAt {
	switch a {
	case keymap.EditAtStart:
		return AtStart
	case keymap.ClearEdit:
		return Cleared
	case keymap.EditTask, keymap.EditCell, keymap.EditField:
		return AtText
	}
	return AtEnd
}

// LeaveNamed is the action to carry out for a in a field whose text can't be
// blank: leaving one saves it, or when it is blank cancels, which keeps what
// there was.
func LeaveNamed(a keymap.Action, text string) keymap.Action {
	switch {
	case a != keymap.LeaveEdit:
		return a
	case strings.TrimSpace(text) == "":
		return keymap.CancelEdit
	}
	return keymap.SaveEdit
}

// MoveCursor applies a cursor movement to the cursor of a list, on row cursor
// of n, reporting whether a is one: up, down, top, bottom, a page, half a page
// or the row a count names. shown is how many rows show ([Viewport.RowsShown]).
// A page is one less, so that a row stays in sight, and a count multiplies
// every step. Every list moves through it, so that they all move alike.
func MoveCursor(a keymap.Action, count, cursor, n, shown int) (int, bool) {
	steps := max(1, count)
	switch a {
	case keymap.CursorUp:
		cursor -= steps
	case keymap.CursorDown:
		cursor += steps
	case keymap.CursorPageUp:
		cursor -= steps * max(1, shown-1)
	case keymap.CursorPageDown:
		cursor += steps * max(1, shown-1)
	case keymap.HalfPageUp:
		cursor -= steps * max(1, shown/2)
	case keymap.HalfPageDown:
		cursor += steps * max(1, shown/2)
	case keymap.CursorTop:
		cursor = 0
	case keymap.CursorBottom:
		cursor = n - 1
	case keymap.CursorRow:
		cursor = n - 1
		if count > 0 {
			cursor = count - 1
		}
	default:
		return cursor, false
	}
	return max(0, min(cursor, n-1)), true
}

// CopyMsg asks the canvas to put Text on the system clipboard, through
// the terminal (OSC 52), and to say in the footer that What was copied:
// the name of the column it came from, such as "Title". Empty Text puts
// nothing there, and the footer says What is empty. A widget can't
// return [tea.SetClipboard] itself: its commands' results are wrapped to
// route back to it, so Bubble Tea would never see the request.
type CopyMsg struct {
	Text string
	What string
	// Tasks are the tasks it was copied from, all of one collection, which
	// are remembered for [PutMsg]; none for anything else.
	Tasks []todo.Task
}

// Copy returns a command asking the canvas to copy text, the value of
// what, to the clipboard. See [CopyMsg].
func Copy(text, what string) tea.Cmd {
	return func() tea.Msg { return CopyMsg{Text: text, What: what} }
}

// CopyTasks returns a command asking the canvas to copy the titles of tasks,
// one a line, and to remember the tasks for [PutMsg].
func CopyTasks(tasks []todo.Task) tea.Cmd {
	titles := make([]string, len(tasks))
	for i, t := range tasks {
		titles[i] = t.Title
	}
	msg := CopyMsg{Text: strings.Join(titles, "\n"), What: Tasks(len(tasks)), Tasks: tasks}
	return func() tea.Msg { return msg }
}

// Covered returns the rows that a goes over in a list of n with the cursor on
// row cursor, from from up to but not including to, and what it does to them,
// [keymap.DeleteTask] or [keymap.Copy]. ok is false for any other action.
// Without a motion a count is how many rows; with one ([keymap.Action.Operated])
// they are those from the cursor's to where the motion goes, and none when
// up or down has nowhere to go, as in Vim.
func Covered(a keymap.Action, count, cursor, n int) (op keymap.Action, from, to int, ok bool) {
	op, motion, ok := a.Operated()
	switch {
	case !ok && a != keymap.DeleteTask && a != keymap.Copy:
		return "", 0, 0, false
	case n == 0:
		return cmp.Or(op, a), 0, 0, true
	case !ok:
		return a, cursor, min(cursor+max(1, count), n), true
	}
	if count > 0 && (motion == keymap.CursorTop || motion == keymap.CursorBottom) {
		motion = keymap.CursorRow
	}
	end, _ := MoveCursor(motion, count, cursor, n, 0)
	if end == cursor && (motion == keymap.CursorUp || motion == keymap.CursorDown) {
		return op, cursor, cursor, true
	}
	return op, min(cursor, end), max(cursor, end) + 1, true
}

// Saved returns those of tasks that aren't still being created.
func Saved(tasks []todo.Task) []todo.Task {
	return slices.DeleteFunc(slices.Clone(tasks), func(t todo.Task) bool { return t.ID == 0 })
}

// PutMsg asks the canvas to put the tasks last copied or deleted in
// Collection: copies of those copied, or those deleted themselves, out of the
// Trash. The canvas reports how it went.
type PutMsg struct {
	Collection todo.CollectionID
	// Placed is set when they go right before the task Before, or last if
	// that is 0, in the collection's own order. Otherwise they go wherever
	// what asked sorts them.
	Placed bool
	Before todo.TaskID
	// Done makes the message that tells what asked which tasks were put. A
	// failure has none.
	Done func(put []Thing) tea.Msg
}

// Put returns a command asking for the tasks last copied or deleted below row
// cursor of rows, what view shows, or above it. Once they are there, query
// reads the view again, and its result comes as a [PutShownMsg].
func (e Env) Put(view todo.View, rows []todo.Task, cursor int, above bool, query tea.Cmd) tea.Cmd {
	msg := PutMsg{Collection: view.Collection, Placed: len(view.Sorts) == 0}
	msg.Done = func(put []Thing) tea.Msg { return PutShownMsg{Put: put, Result: query()} }
	if !above {
		cursor++
	}
	if cursor < len(rows) {
		if below := Saved(rows[cursor:]); len(below) > 0 {
			msg.Before = below[0].ID
		}
	}
	return e.Asking(func() tea.Msg { return msg })
}

// PutShownMsg is what reading a view after tasks were put in it gave.
type PutShownMsg struct {
	Put    []Thing
	Result tea.Msg
}

// First returns the first of the tasks put among tasks, or 0.
func (m PutShownMsg) First(tasks []todo.Task) todo.TaskID {
	for _, t := range tasks {
		if slices.ContainsFunc(m.Put, func(p Thing) bool { return p.Ref == todo.InTrash(t.ID) }) {
			return t.ID
		}
	}
	return 0
}

// SayIfLeftOut returns a command for when the filter of the view r is of
// leaves out some of the tasks put: the footer says so, as they would look
// lost.
func (m PutShownMsg) SayIfLeftOut(r todo.ViewResult) tea.Cmd {
	return ErrorCmd(leftOut("Put", m.Put, r))
}

// leftOut says which of tasks the filter of the view r is of leaves out, or
// returns nil when it shows them all. did is what was done with them.
func leftOut(did string, tasks []Thing, r todo.ViewResult) error {
	if r.View.Filter.IsZero() {
		return nil
	}
	out := slices.DeleteFunc(slices.Clone(tasks), func(p Thing) bool {
		return slices.ContainsFunc(r.Tasks, func(t todo.Task) bool { return p.Ref == todo.InTrash(t.ID) })
	})
	switch {
	case len(out) == 0:
		return nil
	case len(tasks) == 1:
		title := ansi.Truncate(out[0].Name, 20, "…") // it all fits in 80 cells
		return fmt.Errorf(`%s "%s" · not shown: this view's filter leaves it out`, did, title)
	case len(out) == 1:
		return fmt.Errorf("%s %s · 1 not shown: this view's filter leaves it out", did, Tasks(len(tasks)))
	}
	return fmt.Errorf("%s %s · %d not shown: this view's filter leaves them out", did, Tasks(len(tasks)), len(out))
}

// DoubleClick is how soon a second click must follow the first to make a
// double click.
const DoubleClick = 400 * time.Millisecond

// Clicks tells a double click from a single one. Its zero value is
// ready to use.
type Clicks struct {
	on any
	at time.Time
}

// Double records a click on on, something comparable such as a row's
// task, and reports whether it completes a double click: the click before
// it was on the same thing, at most [DoubleClick] ago. A double click
// is used up, so a third click starts again.
func (c *Clicks) Double(on any) bool {
	now := time.Now()
	if c.on == on && !c.at.IsZero() && now.Sub(c.at) <= DoubleClick {
		*c = Clicks{}
		return true
	}
	c.on, c.at = on, now
	return false
}

// ErrorMsg reports a failed command to the user in the footer.
type ErrorMsg struct {
	Err error
}

// EmptyCmd reports that what, such as "the name", was left empty in a field
// that needs text, which stays open.
func EmptyCmd(what string) tea.Cmd {
	return ErrorCmd(fmt.Errorf("%s can't be empty", what))
}

// ErrorCmd returns a command reporting err, or nil when err is nil.
func ErrorCmd(err error) tea.Cmd {
	if err == nil {
		return nil
	}
	return func() tea.Msg { return ErrorMsg{Err: err} }
}

// ResultMsg carries a fresh result for a view. Every widget showing the
// view may use it.
type ResultMsg struct {
	Result todo.ViewResult
}

// Query returns a command that runs the view's query, reporting a
// [ResultMsg] or an [ErrorMsg].
func (e Env) Query(id todo.ViewID) tea.Cmd {
	return func() tea.Msg {
		r, err := e.Service.QueryView(e.Ctx, id, e.QueryOptions)
		if err != nil {
			return ErrorMsg{Err: err}
		}
		return ResultMsg{Result: r}
	}
}

// SayIfLeftOut returns a command for when added have just been added in view v:
// if v's filter leaves any out, the footer says so, as they would look lost. A
// search has no part in it. If that can't be found out, nothing is said.
func (e Env) SayIfLeftOut(v todo.View, added []todo.Task) tea.Cmd {
	if v.Filter.IsZero() {
		return nil
	}
	return func() tea.Msg {
		r, err := e.Service.QueryView(e.Ctx, v.ID, e.QueryOptions)
		if err == nil {
			err = leftOut("Added", ThingsOf(added), r)
			if err != nil {
				return ErrorMsg{Err: err}
			}
		}
		return nil
	}
}

// NoTasks is the empty state of a view with no tasks to show, given how
// many tasks its filter hid: either its collection has none (with the key
// that adds one, if any), or the filter hides them all.
func NoTasks(hidden int, addKey string) string {
	if hidden > 0 {
		return "No tasks match this view's filter"
	}
	if addKey == "" {
		return "No tasks yet"
	}
	return "No tasks yet · " + addKey + " to add"
}

// Nothing is the body of a view whose collection has no tasks yet, width ×
// height cells: "Nothing here yet" and, given the key that adds a task (if
// any), "press a to add your first task", centred.
func Nothing(addKey string, width, height int) string {
	lines := []string{Center(Primary.Render("Nothing here yet"), width)}
	if addKey != "" {
		lines = append(lines, Center(Faint.Render("press ")+Accent.Render(addKey)+Faint.Render(" to add your first task"), width))
	}
	top := max(0, (height-len(lines))/2)
	return Block(append(make([]string, top), lines...), width, height)
}

// AddingHint is how a view that adds task after task describes a hint
// while a new task is being typed: saving opens the next one, unless it
// leaves the field too, and cancelling stops adding. It returns "" for any
// other hint, or when not adding.
func AddingHint(a keymap.Action, adding bool) string {
	if !adding {
		return ""
	}
	switch a {
	case keymap.SaveEdit:
		return "save & next"
	case keymap.LeaveEdit:
		return "save & stop"
	case keymap.CancelEdit:
		return "stop adding"
	}
	return ""
}

// PasteLimit is how many tasks a paste adds without asking first.
const PasteLimit = 20

// ConfirmPaste returns a command asking whether to add the n tasks of a paste.
// If the answer is yes the widget that asked gets msg.
func ConfirmPaste(n int, msg tea.Msg) tea.Cmd {
	return Confirm(fmt.Sprintf("Add %d tasks?", n), func() tea.Msg { return msg })
}

// PendingHint is how a view describes a hint while the field of a new task
// holds the first of n pasted lines that couldn't be added: saving adds them
// all. It returns "" for any other hint.
func PendingHint(a keymap.Action, n int) string {
	switch a {
	case keymap.SaveEdit, keymap.SaveEditNext, keymap.LeaveEdit:
		return "add " + Tasks(n)
	}
	return ""
}

// AlreadyAdded says that the task a draft titled title was lost with the
// connection did get created after all, while the draft is still open.
func AlreadyAdded(title string) error {
	return fmt.Errorf("%q was added after all: cancel to drop this copy", title)
}

// OnlyAdded says that the task titled title, the first of several that weren't
// all added, did get created after all, while the others wait in the field.
func OnlyAdded(title string) error {
	return fmt.Errorf("%q was added after all, but nothing after it", ansi.Truncate(title, 24, "…"))
}

// KeyFor returns the first key sequence that triggers action from stack in
// the active keymap, or "" when none does. Hints and empty states use it so
// that key names always match the keymap.
func (e Env) KeyFor(action keymap.Action, stack []keymap.Context) string {
	keys := e.Keymap.KeysFor(action, stack)
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

// Stack returns a widget's full context stack as the canvas resolves keys
// against it: the widget's own contexts, then Canvas, Base and Global. While
// a menu of the widget's is open, such as a Table's column menu, Base is left
// out, as it is in a window.
func Stack(w Widget) []keymap.Context {
	own := w.Contexts()
	if len(own) > 0 && !slices.Contains(browsing, own[0]) {
		return slices.Concat(own, []keymap.Context{keymap.Canvas, keymap.Global})
	}
	return slices.Concat(own, []keymap.Context{keymap.Canvas, keymap.Base, keymap.Global})
}

// browsing are the first contexts of a widget with no menu and no text field
// open. A new view type's goes here.
var browsing = []keymap.Context{
	keymap.Selecting, keymap.Checklist, keymap.Table, keymap.Number, keymap.ColumnResizing, keymap.Searchable, keymap.List,
}

// TypeTag is a view type in lower case, as a list of views shows it
// after a name, e.g. "checklist".
func TypeTag(t todo.ViewType) string {
	return strings.ToLower(TypeName(t))
}

// ViewTypes are the types offered for a new view, in order.
var ViewTypes = []todo.ViewType{todo.ViewChecklist, todo.ViewTable, todo.ViewNumber}

// NewView saves a new view of type typ of collection c, with no filter or
// sorts, as the empty widget and Collection settings make one. It is
// named after c, plus its type unless it is a Checklist ("Work Table");
// if a view already has that name, it tries "<name> 2", "<name> 3" and so
// on.
func NewView(env Env, c todo.Collection, typ todo.ViewType) (todo.View, error) {
	name := c.Name
	if typ != todo.ViewChecklist {
		name += " " + TypeName(typ)
	}
	v := todo.View{Name: name, Type: typ, Collection: c.ID}
	for n := 2; ; n++ {
		saved, err := env.Service.SaveView(env.Ctx, v)
		if !errors.Is(err, todo.ErrConflict) || n > 100 {
			return saved, err
		}
		v.Name = fmt.Sprintf("%s %d", name, n)
	}
}

// TypeName is how a view type is shown to the user, e.g. "Checklist".
func TypeName(t todo.ViewType) string {
	switch t {
	case todo.ViewChecklist:
		return "Checklist"
	case todo.ViewTable:
		return "Table"
	case todo.ViewNumber:
		return "Number"
	}
	return string(t)
}
