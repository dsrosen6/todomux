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
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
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
	// NumberStyle is how Number widgets draw their number.
	NumberStyle NumberStyle
	// ColumnMarkers shows ‹N and N› at the ends of a Table's header,
	// counting the columns scrolled out of view on each side.
	ColumnMarkers bool
	// Dividers is how a Table divides its cells.
	Dividers Dividers
	// DoneLinger is how long a task whose check was just toggled stays
	// on screen after the view's filter drops it (see [Linger]).
	DoneLinger time.Duration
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

// NumberStyle is how Number widgets draw their number. The zero value is
// [NumberBig].
type NumberStyle string

const (
	// NumberBig draws 3-row block digits when the widget has room, and
	// plain bold text otherwise.
	NumberBig NumberStyle = "big"
	// NumberPlain always draws plain bold text.
	NumberPlain NumberStyle = "plain"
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
	// text context (keymap.Editing) first, or after a context whose keys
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
	// body. The canvas has already focused the widget.
	Click(x, y int) tea.Cmd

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

// A Dragger is a widget with something in it to drag, such as a Table's
// header borders. After a left click in its body, the canvas sends it
// where the mouse moves, relative to the body as for Click, until the
// button is released. The widget decides from the click whether a drag
// began; it ignores moves otherwise.
type Dragger interface {
	// Drag reports that the mouse moved to (x, y) with the button held.
	Drag(x, y int) tea.Cmd
	// Release reports that the button was released.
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

// A Reconfigurer is a widget that can take new settings as it is. The
// canvas rebuilds widgets for a settings change, which reads their data
// again; with the server out of reach it gives them the new settings so
// instead, and they keep showing what they have.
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
	// after the detail in the accent colour; "" for none.
	Mode string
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

// DeleteMsg asks the canvas to move a thing to the Trash: every delete in
// the app goes through it, so that the footer can say what was deleted and
// Undo can bring it back. It is carried out even if what asked has closed.
type DeleteMsg struct {
	Ref todo.TrashRef
	// Name is the thing's name, or a task's title.
	Name string
	// Done makes the message that tells what asked how it went. The canvas
	// reports neither a success nor a failure to it otherwise.
	Done func(error) tea.Msg
}

// Delete returns a command asking the canvas to delete the thing ref names,
// called name. See [DeleteMsg].
func Delete(ref todo.TrashRef, name string, done func(error) tea.Msg) tea.Cmd {
	return func() tea.Msg { return DeleteMsg{Ref: ref, Name: name, Done: done} }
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
// once (a Text value of several lines the Table can't edit in its cell).
type OpenTaskMsg struct {
	Task todo.TaskID
	Edit todo.ColumnID
}

// OpenTask returns a command asking the canvas to open the task page of
// task id, editing column edit at once unless it is 0. See
// [OpenTaskMsg].
func OpenTask(id todo.TaskID, edit todo.ColumnID) tea.Cmd {
	return func() tea.Msg { return OpenTaskMsg{Task: id, Edit: edit} }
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
}

// Copy returns a command asking the canvas to copy text, the value of
// what, to the clipboard. See [CopyMsg].
func Copy(text, what string) tea.Cmd {
	return func() tea.Msg { return CopyMsg{Text: text, What: what} }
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
// while a new task is being typed: saving opens the next one, and
// cancelling stops adding. It returns "" for any other hint, or when not
// adding.
func AddingHint(a keymap.Action, adding bool) string {
	if !adding {
		return ""
	}
	switch a {
	case keymap.SaveEdit:
		return "save & next"
	case keymap.CancelEdit:
		return "stop adding"
	}
	return ""
}

// AlreadyAdded says that the task a draft titled title was lost with the
// connection did get created after all, while the draft is still open.
func AlreadyAdded(title string) error {
	return fmt.Errorf("%q was added after all: cancel to drop this copy", title)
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
// against it: the widget's own contexts, then Canvas and Global.
func Stack(w Widget) []keymap.Context {
	return slices.Concat(w.Contexts(), []keymap.Context{keymap.Canvas, keymap.Global})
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
