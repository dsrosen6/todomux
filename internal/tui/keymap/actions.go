package keymap

import "slices"

// An Action is a named operation the user can trigger. Its string form is
// stable: it appears in the user's `keys` config, so renaming one breaks
// configs.
type Action string

// Global actions, available everywhere.
const (
	Quit      Action = "app.quit"
	Cancel    Action = "app.cancel"
	Help      Action = "help.open"
	FocusNext Action = "widget.focus-next"
	FocusPrev Action = "widget.focus-prev"
	// Undo takes back the last change to tasks, delete or put ([Put]) of this
	// app window, and Redo does again what Undo last took back.
	Undo Action = "app.undo"
	Redo Action = "app.redo"
)

// Canvas actions. The standard keymap gives focus moves, zoom, canvas
// switching, the manager and Settings single keys, and puts the rest
// behind the prefix.
const (
	SplitRight  Action = "canvas.split-right"
	SplitBelow  Action = "canvas.split-below"
	FocusLeft   Action = "widget.focus-left"
	FocusRight  Action = "widget.focus-right"
	FocusUp     Action = "widget.focus-up"
	FocusDown   Action = "widget.focus-down"
	ResizeLeft  Action = "widget.resize-left"
	ResizeRight Action = "widget.resize-right"
	ResizeUp    Action = "widget.resize-up"
	ResizeDown  Action = "widget.resize-down"
	// NarrowWidget, WidenWidget, ShortenWidget and HeightenWidget change the
	// focused widget's own size, whichever of its sides can move, where the
	// Resize actions move a divider in their direction. The standard keymap
	// leaves them unbound.
	NarrowWidget   Action = "widget.narrower"
	WidenWidget    Action = "widget.wider"
	ShortenWidget  Action = "widget.shorter"
	HeightenWidget Action = "widget.taller"
	// EvenOut divides every split of the canvas evenly between its sides.
	EvenOut      Action = "canvas.even-out"
	CloseWidget  Action = "widget.close"
	Zoom         Action = "widget.zoom"
	NewCanvas    Action = "canvas.new"
	NextCanvas   Action = "canvas.next"
	PrevCanvas   Action = "canvas.prev"
	CanvasPicker Action = "canvas.picker"
	RenameCanvas Action = "canvas.rename"
	// MoveCanvasLeft and MoveCanvasRight move the open canvas one place among
	// the tabs. In the canvas picker MoveItemUp and MoveItemDown move any.
	MoveCanvasLeft  Action = "canvas.move-left"
	MoveCanvasRight Action = "canvas.move-right"
	Manager         Action = "manager.open"
	Settings        Action = "settings.open"
	// Server opens the Server connection dialog, to connect to a server or
	// change that.
	Server Action = "server.open"
	// Assistant opens the dialog that says how to connect an AI assistant.
	// The standard keymap leaves it unbound: it is in the command palette,
	// and needed once.
	Assistant Action = "assistant.open"
	// Update installs the latest release of todomux on this machine, as
	// `todomux update` does. The standard keymap leaves it unbound: it is
	// in the command palette.
	Update Action = "app.update"
	// Backup copies the local database to a dated file beside it, as
	// `todomux backup` does. The standard keymap leaves it unbound: it is in
	// the command palette.
	Backup Action = "app.backup"
	// About opens the window that says which todomux this is, and where its
	// config file and the tasks are. The standard keymap leaves it unbound:
	// it is in the command palette.
	About Action = "app.about"
	// LockCanvas locks the open canvas, so that it can't be changed by
	// accident, or unlocks it. The standard keymap leaves it unbound: it is
	// in the command palette, worded by which of the two it does.
	LockCanvas Action = "canvas.lock"
	// Palette opens the command palette: every action, canvas,
	// collection and view, found by name.
	Palette Action = "palette.open"
	// Trash opens the Trash. The standard keymap leaves it unbound: it is
	// in the command palette and at the bottom of the manager.
	Trash Action = "trash.open"
)

// Widget actions, available in every view type.
const (
	ViewSettings       Action = "view.settings"
	CollectionSettings Action = "collection.settings"
	// LockView is LockCanvas for the view the widget shows.
	LockView Action = "view.lock"
)

// Cursor movement through rows of a Checklist, Table or any list.
const (
	CursorUp       Action = "cursor.up"
	CursorDown     Action = "cursor.down"
	CursorTop      Action = "cursor.top"
	CursorBottom   Action = "cursor.bottom"
	CursorPageUp   Action = "cursor.page-up"
	CursorPageDown Action = "cursor.page-down"
	// HalfPageUp and HalfPageDown move half the rows shown, and CursorRow
	// to the row whose number is the count, or to the last without one. The
	// standard keymap leaves them unbound.
	HalfPageUp   Action = "cursor.half-page-up"
	HalfPageDown Action = "cursor.half-page-down"
	CursorRow    Action = "cursor.row"
	Select       Action = "list.select"
)

// Task actions in Checklist and Table views. DeleteTask is the task page's too.
const (
	AddTask     Action = "task.add"
	DeleteTask  Action = "task.delete"
	ToggleCheck Action = "task.toggle-check"
	EditTask    Action = "task.edit"
	// EditAtStart and EditAtEnd edit as EditTask, EditCell and EditField do,
	// typing at the start of the text or its end, and ClearEdit with the text
	// cleared. Where text fields have Vim's modes the other three open what
	// text there is in normal mode instead. What isn't typed, such as a
	// checkbox, all of them toggle or pick likewise. The standard keymap
	// leaves these unbound.
	EditAtStart Action = "edit.start"
	EditAtEnd   Action = "edit.end"
	ClearEdit   Action = "edit.clear"
	// OpenTask opens the task page of the task under the cursor.
	OpenTask Action = "task.open"
	// OpenLink opens the first link in the task under the cursor, or the task
	// page's, in the browser.
	OpenLink Action = "task.open-link"
	// Copy puts what the cursor is on on the system clipboard: a
	// Checklist task's title, a Table cell, a task page field or an
	// assistant's settings. Of a task it is remembered for Put too.
	Copy Action = "clipboard.copy"

	// Put puts the tasks last copied or deleted below the task under the
	// cursor, and PutAbove above it: copies of those copied, and those
	// deleted themselves, out of the Trash. The standard keymap leaves them
	// unbound.
	Put      Action = "task.put"
	PutAbove Action = "task.put-above"

	// SelectTasks starts a selection at the task under the cursor: the run of
	// rows from there to wherever the cursor goes, which DeleteTask, Copy,
	// ToggleCheck and ToggleCell then act on. EndSelection ends it, as
	// Cancel does.
	SelectTasks  Action = "task.select"
	EndSelection Action = "selection.end"
)

// forOneTask are the actions that are for the task under the cursor alone, or
// for a new one.
var forOneTask = []Action{AddTask, EditTask, EditCell, EditAtStart, EditAtEnd, ClearEdit, OpenTask, OpenLink, Put, PutAbove}

// ForOneTask reports whether a does nothing while several tasks are selected.
func (a Action) ForOneTask() bool { return slices.Contains(forOneTask, a) }

// DeleteTask and Copy with a motion, as in Vim: the tasks from the one under
// the cursor to where the motion goes. The standard keymap leaves them
// unbound. [Action.Operated] tells the two apart.
const (
	DeleteDown     Action = "task.delete-down"
	DeleteUp       Action = "task.delete-up"
	DeleteToTop    Action = "task.delete-to-top"
	DeleteToBottom Action = "task.delete-to-bottom"
	CopyDown       Action = "task.copy-down"
	CopyUp         Action = "task.copy-up"
	CopyToTop      Action = "task.copy-to-top"
	CopyToBottom   Action = "task.copy-to-bottom"
)

// operated has each action that is another one with a motion.
var operated = map[Action]struct{ op, motion Action }{
	DeleteDown: {DeleteTask, CursorDown}, DeleteUp: {DeleteTask, CursorUp},
	DeleteToTop: {DeleteTask, CursorTop}, DeleteToBottom: {DeleteTask, CursorBottom},
	CopyDown: {Copy, CursorDown}, CopyUp: {Copy, CursorUp},
	CopyToTop: {Copy, CursorTop}, CopyToBottom: {Copy, CursorBottom},
}

// Operated returns what a does, op, to the tasks that motion goes over, when
// it is an action with a motion, such as [DeleteDown].
func (a Action) Operated() (op, motion Action, ok bool) {
	o, ok := operated[a]
	return o.op, o.motion, ok
}

// Task page actions.
const (
	// EditField edits the field under the cursor: typing, toggling or
	// picking, as a Table cell is edited.
	EditField Action = "field.edit"
	// CycleSize changes the size of the overlay it is pressed in: the
	// task page's (centered, side panel, full screen) or the
	// collection browser's (large, full screen).
	CycleSize Action = "overlay.size"
)

// Table actions.
const (
	CellLeft  Action = "cell.left"
	CellRight Action = "cell.right"
	// FirstColumn and LastColumn are unbound in the standard keymap.
	FirstColumn Action = "cell.first"
	LastColumn  Action = "cell.last"
	EditCell    Action = "cell.edit"
	ToggleCell  Action = "cell.toggle"
	ColumnMenu  Action = "column.menu"
	// ColumnNarrow and ColumnWiden change the cursor's column's width by
	// one cell; ColumnAutoWidth makes it automatic again.
	ColumnNarrow    Action = "column.narrow"
	ColumnWiden     Action = "column.widen"
	ColumnAutoWidth Action = "column.auto-width"
	// ColumnResize enters resize mode on the cursor's column, where
	// ColumnNarrow and ColumnWiden move its right border, the More ones
	// by five cells, CellLeft and CellRight move to another column and
	// ColumnResizeDone leaves. The standard keymap leaves it unbound.
	ColumnResize     Action = "column.resize"
	ColumnNarrowMore Action = "column.narrow-more"
	ColumnWidenMore  Action = "column.widen-more"
	ColumnResizeDone Action = "column.resize-done"
	// ColumnPin pins the run of columns up to the one under the cursor
	// in View settings, or unpins them when it is already pinned.
	ColumnPin Action = "column.pin"
	// ColumnWrap chooses how the column under the cursor in View settings
	// wraps its values: off, full or up to a number of lines.
	ColumnWrap Action = "column.wrap"
)

// Collection settings actions, on a column.
const (
	ChangeType Action = "column.change-type"
	// EditOptions opens a column's options or statuses, or for a Date column
	// how its past dates look.
	EditOptions Action = "column.options"
)

// Overlay item actions: the manager, canvas picker, View settings, option
// pickers and the Settings menu. A list of things the user made offers
// AddItem, RenameItem and DeleteItem on the row under the cursor, and
// MoveItemUp and MoveItemDown where the order is the user's; one that leaves
// any out says why in its doc comment.
const (
	RenameItem   Action = "item.rename"
	DeleteItem   Action = "item.delete"
	AddItem      Action = "item.add"
	ToggleItem   Action = "item.toggle"
	MoveItemUp   Action = "item.move-up"
	MoveItemDown Action = "item.move-down"
	// SetColor chooses the color of an option or status.
	SetColor     Action = "option.color"
	CycleSetting Action = "setting.cycle"
	// PrevChoice and NextChoice step a row that picks one of several
	// choices, such as View settings' Show as or a Settings value, to the
	// choice before or after its own, going round at the ends.
	PrevChoice Action = "choice.prev"
	NextChoice Action = "choice.next"
	ConfirmYes Action = "confirm.yes"
	ConfirmNo  Action = "confirm.no"
	// FilterItems searches what is listed, narrowing it to what matches as
	// it is typed: help's bindings, a Checklist's or Table's tasks, or the
	// rows of a list of things the user made, such as the manager's.
	// In a keymap that is [Keymap.LikeVim], searching tasks highlights what
	// matches instead.
	FilterItems Action = "item.filter"
	// NextMatch and PrevMatch go to the next and previous task the search
	// matches. The standard keymap, whose search leaves only those, leaves
	// them unbound.
	NextMatch Action = "search.next"
	PrevMatch Action = "search.previous"
	// RestoreItem restores what is under the cursor in the Trash, and
	// EmptyTrash deletes everything in it for good.
	RestoreItem Action = "item.restore"
	EmptyTrash  Action = "trash.empty"
	// RemoveLines removes what the Config problems window lists from the
	// config file.
	RemoveLines Action = "config.remove-lines"
)

// Text-editing actions. Keys not bound to one of these go to the text field.
const (
	SaveEdit     Action = "edit.save"
	SaveEditNext Action = "edit.save-next"
	// LeaveEdit saves as SaveEdit does and always leaves the field: no next
	// task's opens, and text that can't be saved for being blank is dropped.
	// The standard keymap, where esc cancels, leaves it unbound.
	LeaveEdit  Action = "edit.leave"
	CancelEdit Action = "edit.cancel"
	DeleteWord Action = "edit.delete-word"
	// DeleteToStart deletes from the text cursor back to the start of the
	// line.
	DeleteToStart Action = "edit.delete-to-start"
)

// actions lists every action in help order, with its description.
var actions = []struct {
	action Action
	desc   string
}{
	{Quit, "quit"},
	{Cancel, "cancel"},
	{Help, "help"},
	{FocusNext, "focus next widget"},
	{FocusPrev, "focus previous widget"},
	{Undo, "undo"},
	{Redo, "redo"},

	{SplitRight, "split right"},
	{SplitBelow, "split below"},
	{FocusLeft, "focus left"},
	{FocusRight, "focus right"},
	{FocusUp, "focus up"},
	{FocusDown, "focus down"},
	{ResizeLeft, "resize left"},
	{ResizeRight, "resize right"},
	{ResizeUp, "resize up"},
	{ResizeDown, "resize down"},
	{NarrowWidget, "narrower"},
	{WidenWidget, "wider"},
	{ShortenWidget, "shorter"},
	{HeightenWidget, "taller"},
	{EvenOut, "even out widgets"},
	{CloseWidget, "close widget"},
	{Zoom, "zoom widget"},
	{NewCanvas, "new canvas"},
	{NextCanvas, "next canvas"},
	{PrevCanvas, "previous canvas"},
	{CanvasPicker, "canvases"},
	{RenameCanvas, "rename canvas"},
	{MoveCanvasLeft, "move canvas left"},
	{MoveCanvasRight, "move canvas right"},
	{LockCanvas, "lock or unlock canvas"},
	{Manager, "collections"},
	{Settings, "settings"},
	{Server, "server connection"},
	{Assistant, "connect an assistant"},
	{Update, "update todomux"},
	{Backup, "back up database"},
	{About, "about todomux"},
	{Palette, "command palette"},
	{Trash, "trash"},

	{ViewSettings, "view settings"},
	{CollectionSettings, "collection settings"},
	{LockView, "lock or unlock view"},

	{CursorUp, "up"},
	{CursorDown, "down"},
	{CursorTop, "top"},
	{CursorBottom, "bottom"},
	{CursorPageUp, "page up"},
	{CursorPageDown, "page down"},
	{HalfPageUp, "half a page up"},
	{HalfPageDown, "half a page down"},
	{CursorRow, "go to row"},
	{Select, "select"},

	{AddTask, "add task"},
	{DeleteTask, "delete task"},
	{DeleteDown, "delete down"},
	{DeleteUp, "delete up"},
	{DeleteToTop, "delete to the top"},
	{DeleteToBottom, "delete to the bottom"},
	{ToggleCheck, "toggle done"},
	{EditTask, "edit title"},
	{EditAtStart, "edit at the start"},
	{EditAtEnd, "edit at the end"},
	{ClearEdit, "clear and edit"},
	{OpenTask, "open task"},
	{OpenLink, "open link"},
	{Copy, "copy to clipboard"},
	{CopyDown, "copy tasks down"},
	{CopyUp, "copy tasks up"},
	{CopyToTop, "copy tasks to the top"},
	{CopyToBottom, "copy tasks to the bottom"},
	{Put, "put tasks below"},
	{PutAbove, "put tasks above"},
	{SelectTasks, "select tasks"},
	{EndSelection, "end selection"},
	{EditField, "edit field"},
	{CycleSize, "change size"},

	{CellLeft, "left"},
	{CellRight, "right"},
	{FirstColumn, "first column"},
	{LastColumn, "last column"},
	{EditCell, "edit cell"},
	{ToggleCell, "toggle checkbox"},
	{ColumnMenu, "column menu"},
	{ColumnNarrow, "narrow column"},
	{ColumnWiden, "widen column"},
	{ColumnAutoWidth, "automatic width"},
	{ColumnResize, "resize columns"},
	{ColumnNarrowMore, "narrow by 5"},
	{ColumnWidenMore, "widen by 5"},
	{ColumnResizeDone, "done resizing"},
	{ColumnPin, "pin or unpin"},
	{ColumnWrap, "wrap"},
	{ChangeType, "change type"},
	{EditOptions, "options, or past dates as overdue"},

	{RenameItem, "rename"},
	{DeleteItem, "delete"},
	{RestoreItem, "restore"},
	{EmptyTrash, "empty trash"},
	{AddItem, "add"},
	{ToggleItem, "toggle"},
	{FilterItems, "search"},
	{NextMatch, "next match"},
	{PrevMatch, "previous match"},
	{MoveItemUp, "move up"},
	{MoveItemDown, "move down"},
	{SetColor, "color"},
	{CycleSetting, "change value"},
	{PrevChoice, "previous choice"},
	{NextChoice, "next choice"},
	{RemoveLines, "remove bad lines"},
	{ConfirmYes, "yes"},
	{ConfirmNo, "no"},

	{SaveEdit, "save"},
	{SaveEditNext, "save and next"},
	{LeaveEdit, "save and stop"},
	{CancelEdit, "cancel edit"},
	{DeleteWord, "delete word"},
	{DeleteToStart, "delete to line start"},
}

// unboundByDefault are the actions the standard keymap leaves for users
// and other keymaps to bind, each with the contexts a user's binding of it
// goes in.
var unboundByDefault = map[Action][]Context{
	ColumnResize: {Table}, Trash: {Canvas}, Assistant: {Canvas}, Update: {Canvas}, Backup: {Canvas}, About: {Canvas},
	LockCanvas: {Canvas}, LockView: {Widget},

	HalfPageUp: {List}, HalfPageDown: {List}, CursorRow: {List},
	EditAtStart: {Checklist, Table, TaskPage}, EditAtEnd: {Checklist, Table, TaskPage}, ClearEdit: {Checklist, Table, TaskPage},
	FirstColumn: {Table}, LastColumn: {Table},
	NextMatch: {Checklist, Table}, PrevMatch: {Checklist, Table},
	DeleteDown: {Checklist, Table}, DeleteUp: {Checklist, Table}, DeleteToTop: {Checklist, Table}, DeleteToBottom: {Checklist, Table},
	CopyDown: {Checklist, Table}, CopyUp: {Checklist, Table}, CopyToTop: {Checklist, Table}, CopyToBottom: {Checklist, Table},
	Put: {Checklist, Table}, PutAbove: {Checklist, Table},
	LeaveEdit:    {Editing},
	NarrowWidget: {Canvas}, WidenWidget: {Canvas}, ShortenWidget: {Canvas}, HeightenWidget: {Canvas},
}

// Actions returns every defined action, in help order.
func Actions() []Action {
	out := make([]Action, len(actions))
	for i, a := range actions {
		out[i] = a.action
	}
	return out
}

// Valid reports whether a is a defined action.
func (a Action) Valid() bool {
	return a.Description() != ""
}

// Description returns a short, lower-case description of a for help and
// hints, or "" if a is not defined.
func (a Action) Description() string {
	for _, d := range actions {
		if d.action == a {
			return d.desc
		}
	}
	return ""
}
