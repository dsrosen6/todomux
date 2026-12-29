package todo

import "context"

// Service is everything a client (the TUI, the CLI, the server) can do
// with todomux data. Implementations are safe for concurrent use, and their
// errors wrap [ErrNotFound], [ErrInvalid], [ErrConflict] or [ErrLocked] where
// one applies, with a message for the user that says by itself what is wrong.
// Those of a service on another machine may instead wrap [ErrUnreachable]
// (with [ErrMaybeSaved] if a change may have been made) or [ErrRefused]. It
// never makes a call twice.
//
// What a Delete method deletes goes to the Trash for [TrashDays] days, from
// where [Service.Restore] brings it back; then it is removed for good.
// While it is there no other method finds it: lists and counts leave it
// out, and its ID is [ErrNotFound], in an error that says that it is in the
// Trash and can be restored, or, for a task or view deleted with its
// collection, that the collection is. Its name is free for something else.
// Deleting and restoring change no task's Created or Updated.
//
// Nothing a terminal would obey is stored: escape sequences are taken out of
// all text before anything else, so a title of escapes alone is empty. In
// what shows on one line (a name, a title, a label, a Number view's title,
// prefix and suffix, a filter's text and a widget's title) each run of other
// control characters, line breaks and tabs included, becomes a space. A Text
// value, a body and their defaults keep their line breaks, each as "\n", and
// tabs, and lose the rest.
type Service interface {
	// CreateCollection creates a collection with no tasks. The name is
	// trimmed, must not be empty, and must be unique ignoring case. Its
	// built-in columns are named [TitleColumn], [BodyColumn],
	// [CreatedColumn] and [UpdatedColumn], and it starts with one custom
	// column: a Checkbox
	// named [DoneColumn], an ordinary column the user may rename or
	// delete, which is also its first check (see [Service.SetCheck]).
	//
	// It goes last. Nothing changes its place among the others but
	// [Service.MoveCollection].
	CreateCollection(ctx context.Context, name string) (Collection, error)
	// ListCollections returns every collection, with its task count, in
	// the order the user gave them with [Service.MoveCollection].
	ListCollections(ctx context.Context) ([]Collection, error)
	// MoveCollection moves the collection with the given ID to just before
	// another one, or to the end if before is 0. The others keep their order.
	// Moving it to where it is, or before itself, changes nothing. If either
	// collection is missing it is [ErrNotFound].
	//
	// A collection in the Trash keeps its place among the others, to which it
	// goes back when it is restored.
	MoveCollection(ctx context.Context, id, before CollectionID) error
	// RenameCollection renames the collection with the given ID and
	// returns it as it now is. The name rules are CreateCollection's; a
	// collection may change the case of its own name. Views keep their
	// names. A missing collection is [ErrNotFound].
	RenameCollection(ctx context.Context, id CollectionID, name string) (Collection, error)
	// RenameBuiltIn renames one of the collection's built-in columns
	// (column is [TitleColumnID], [BodyColumnID], [CreatedColumnID] or
	// [UpdatedColumnID], else [ErrInvalid]) and returns the collection as it now is. The
	// name is trimmed, must not be empty, and must not be the name of
	// another of the collection's columns, built-in or custom, ignoring
	// case ([ErrConflict]). A missing collection is [ErrNotFound].
	RenameBuiltIn(ctx context.Context, id CollectionID, column ColumnID, name string) (Collection, error)
	// DeleteCollection moves the collection with the given ID to the
	// Trash and, in one transaction, everything that depends on it: its
	// tasks and columns, and its views, with every widget showing them on
	// every canvas emptied (as [Service.DeleteView] does). Together they
	// are one thing in the Trash. A missing collection is [ErrNotFound].
	DeleteCollection(ctx context.Context, id CollectionID) error

	// SetDefault sets what the custom column with the given ID starts as
	// in new tasks of its collection, and returns the collection as it
	// now is. d.Value follows CreateTask's rules for the column, and an
	// empty value, like the zero Default, removes the default. d.Day,
	// instead of a Value, is only for a Date column and must be words
	// [RelativeDay] reads; it is stored in their normal form. Anything
	// else is [ErrInvalid]. A missing column is [ErrNotFound].
	//
	// A default goes with its column: deleting the column takes it to the
	// Trash too, changing its type removes it, renaming it keeps it, and deleting an option (or
	// turning a Date column's time off) changes it as it changes task
	// values.
	SetDefault(ctx context.Context, column ColumnID, d Default) (Collection, error)
	// SetBodyDefault sets the text each new task's body starts as in the
	// collection with the given ID ("" for none), stored exactly as
	// given, and returns the collection as it now is. A missing
	// collection is [ErrNotFound].
	SetBodyDefault(ctx context.Context, id CollectionID, body string) (Collection, error)
	// SetCheck sets the check new views of the collection with the given
	// ID start with, its "Done when", and returns the collection as it now
	// is. The zero Check is none. c must fit a custom column of the
	// collection (see [Check.Fits]), else it is [ErrInvalid]. Existing
	// views stay as they are. A missing collection is [ErrNotFound].
	//
	// The check follows its column by ID, so renaming changes nothing. It
	// becomes none when the column's type changes or the status or
	// category it names is deleted, and when the column is deleted; then
	// restoring the column brings it back, unless the check has been set
	// since, to none included.
	//
	// It sets itself in these cases only, each naming what the service has
	// just made, and the last two only while it is none (a check whose
	// column is in the Trash is none, and is replaced):
	//   - CreateCollection sets it to the Done column;
	//   - AddColumn, given a Status column with no categories, sets it to
	//     the [CategoryComplete] of the [DefaultCategories] it fills in;
	//   - ChangeColumnType, changing a column to Status with no categories
	//     given, does the same, even for the column that was the check.
	SetCheck(ctx context.Context, id CollectionID, c Check) (Collection, error)

	// ListColumns returns the custom columns of the collection with the
	// given ID, in creation order. A missing collection is [ErrNotFound].
	ListColumns(ctx context.Context, id CollectionID) ([]Column, error)
	// AddColumn adds a custom column to c.CollectionID, after its other
	// columns, and returns it with its assigned ID. c.ID is ignored. The
	// name is trimmed, must not be empty, and must be unique in the
	// collection, its built-in columns' names included, ignoring case
	// ([ErrConflict]). HasTime and Overdue are only for Date columns and
	// Options only for Select and Multi-select ([ErrInvalid] otherwise).
	// Option labels are trimmed, must not be empty and must be unique in the column ignoring
	// case ([ErrInvalid]); the given option IDs are ignored and new ones
	// assigned, starting at 1. Categories are only for Status columns
	// ([ErrInvalid] otherwise); a Status column given none gets
	// [DefaultCategories]. Category names, and status labels across all
	// the column's categories, follow the option label rules; category
	// and status IDs are assigned like option IDs. A Status column given
	// no categories may become the collection's check (see
	// [Service.SetCheck]). A missing collection is [ErrNotFound].
	//
	// An option or status keeps the [Color] it is given, [ColorNone]
	// included; another that isn't [Color.Valid] is [ErrInvalid]. One given
	// none, the zero Color, gets its color here, so that every client's
	// new options have the same. An option gets the [LeastUsedColor] of its
	// column: of the options that have a color, then of those before it
	// too. A status gets the color of its category's first status,
	// ColorNone included, or in an empty category the column's
	// LeastUsedColor; several new ones count as added one after the other.
	AddColumn(ctx context.Context, c Column) (Column, error)
	// UpdateColumn changes the column with c.ID to match c and returns it
	// as it now is: renaming it touches no values. The name and option
	// label rules are AddColumn's. A changed type is [ErrInvalid] (delete
	// the column and add it again); c.CollectionID is ignored. A missing
	// column is [ErrNotFound].
	//
	// c.Options is the whole new option list, in order: an option with ID
	// 0 is new and gets an ID; one with the ID of an existing option
	// renames or moves it; any other ID is [ErrInvalid]. An existing
	// option left out is deleted, and in the same transaction removed from
	// every task's value. Turning HasTime off cuts the time from every
	// task's date in the column; turning it on leaves dates date-only.
	// Overdue changes no value.
	//
	// c.Categories is likewise a Status column's whole category list, each
	// with its whole status list: IDs of 0 are new, known IDs rename or
	// move (a status may move to another category), and a category or
	// status left out is deleted. A Status column must keep at least one
	// category ([ErrInvalid]). A deleted status is removed from every
	// task. Filter conditions follow renamed options, statuses and
	// categories and lose deleted ones (a condition left with none goes),
	// and a view, or the collection itself, checking with a deleted status
	// or category checks with none.
	//
	// A new option or status gets its color by AddColumn's rules. One there
	// is takes the color given with it, and keeps its own when that is the
	// zero Color. So a client that has no say in colors never changes one,
	// and only ColorNone takes a color away. A color is no part of any
	// task's value.
	UpdateColumn(ctx context.Context, c Column) (Column, error)
	// DeleteColumn moves the column with the given ID to the Trash, with
	// its value in every task, its default and the collection's check if it
	// names the column (see [Service.SetCheck]). Views lose every filter
	// condition, sort, column entry, Number column and check that refers
	// to it (the Number column becomes 0, the check none), and a pin on
	// it moves back to the column before it (see [View.DropRefs]). All of
	// it returns with the column, except to a view that has been edited
	// since (see [Service.SaveView]). A missing column is [ErrNotFound].
	DeleteColumn(ctx context.Context, id ColumnID) error
	// ChangeColumnType gives the column with c.ID the type c.Type, with
	// c's type-specific settings (HasTime, Overdue, Options, Categories) under
	// AddColumn's rules, colors included: the given IDs are ignored and new
	// ones assigned. It
	// returns the column as it now is. The column keeps its ID, name and
	// collection; c.Name and c.CollectionID are ignored. Values are not
	// converted: in the same transaction the column's value is cleared
	// from every task, and every view's filter conditions, sorts, Number
	// column and check that refer to it go for good, as does the
	// collection's check (see [Service.SetCheck], also for when it is set
	// anew).
	// Column entries keep it where it was in each view, and a pin on it
	// stays; their wrap turns off when the new type doesn't wrap (see
	// [ColumnType.Wraps]). The column's own
	// type is [ErrInvalid] (UpdateColumn changes its settings). A missing
	// column is [ErrNotFound].
	ChangeColumnType(ctx context.Context, c Column) (Column, error)

	// CreateTask stores a new task in t.CollectionID and returns it with its
	// assigned ID. t.ID is ignored. The title is trimmed and must not be
	// empty. Each custom value must belong to a column of the collection
	// and match its type ([ErrInvalid]); empty values (an empty Text, an
	// unchecked Checkbox, a zero Date, Select or Status, an empty MultiSelect) are
	// dropped, and a Number must be finite, -0 being stored as 0. A time on
	// 0001-01-01, the day the zero Date holds, is [ErrInvalid]. A Text is stored as given, spaces,
	// line breaks and tabs included, without other control characters. A Date has no time unless its
	// column has HasTime, and is stored to the minute. A Select or
	// MultiSelect must name options of its column, and a Status one of
	// its column's statuses; a MultiSelect is stored
	// without duplicates, in the column's option order.
	//
	// A column t.Values leaves out starts with the collection's
	// [Default], resolved at the time of creation; a column t.Values
	// gives an empty value (nil included) starts empty instead.
	//
	// The task goes last in its collection's order, which is that of the
	// tasks in a view without sorts. Nothing changes its place there but
	// [Service.MoveTasks].
	//
	// The body is stored as a Text is. An empty body
	// starts as the collection's [Collection.BodyDefault]. A value for a
	// built-in column in t.Values is [ErrInvalid]: Title and the body
	// have fields of their own.
	//
	// The task's Created and Updated are both the time of creation;
	// those given are ignored.
	//
	// opts say where and how the client reads dates: relative defaults
	// are resolved on its date (opts.Zone) with its weeks
	// (opts.WeekStart), and the returned task's times read in its zone.
	CreateTask(ctx context.Context, t Task, opts QueryOptions) (Task, error)
	// UpdateTask applies p to the task with the given ID and returns the
	// task as it now is. Fields p leaves nil are unchanged. A new title is
	// trimmed and must not be empty; a new body is stored exactly as
	// given, and "" empties it. Values in p.Set follow CreateTask's
	// rules, and setting an empty value clears it. p.Clear must name
	// columns of the task's collection. A missing task is [ErrNotFound].
	//
	// With p.If, the task is changed only if every value it names is the
	// same now (see [SameValue]). If one isn't, it is [ErrConflict] and
	// nothing is changed. The check and the change are one step: nothing
	// another client does comes in between. p.If must name Title, the body
	// or columns of the task's collection, or it is [ErrInvalid].
	//
	// The task's Updated becomes the time of the update. Nothing else
	// changes Updated: changes to columns (renaming, retyping, deleting,
	// editing options) leave it alone, even where they change values. The
	// returned task's times read in opts.Zone.
	UpdateTask(ctx context.Context, id TaskID, p TaskPatch, opts QueryOptions) (Task, error)
	// GetTask returns the task with the given ID, whichever views show
	// it, its times reading in opts.Zone. A missing task is
	// [ErrNotFound].
	GetTask(ctx context.Context, id TaskID, opts QueryOptions) (Task, error)
	// DeleteTask moves the task with the given ID to the Trash. A missing
	// task is [ErrNotFound].
	DeleteTask(ctx context.Context, id TaskID) error

	// MoveTasks moves the tasks with the given IDs, all of one collection, to
	// just before another one of it, or to the end if before is 0, in the
	// order they are given. The others keep their order. Moving one before
	// itself changes nothing, but several can't go before one of themselves
	// ([ErrInvalid]). If any of them is missing it is [ErrNotFound], if they
	// are of several collections [ErrInvalid], and then none is moved. It
	// changes no task's Updated.
	//
	// A task in the Trash keeps its place among the others, to which it goes
	// back when it is restored. So before may be one that is there, though
	// ids can't.
	//
	// It returns where the tasks were, nothing if they were there already.
	// Moving each [TaskRun] back to before its Next undoes the move.
	MoveTasks(ctx context.Context, ids []TaskID, before TaskID) ([]TaskRun, error)
	// CopyTasks makes a copy of each of the tasks with the given IDs, all of
	// one collection, and returns the copies in the same order. They go just
	// before the task with the ID before, or to the end if it is 0. A copy
	// has the title, the body and every value of its original, those in
	// columns in the Trash included, and none of the collection's defaults;
	// its Created and Updated are the time of copying, reading in opts.Zone.
	// If any of the tasks is missing it is [ErrNotFound], if they are of
	// several collections [ErrInvalid], and then nothing is copied.
	CopyTasks(ctx context.Context, ids []TaskID, before TaskID, opts QueryOptions) ([]Task, error)

	// SaveView stores v as a whole: a new view when v.ID is 0, otherwise
	// it replaces the view with that ID. The name is trimmed, must not be
	// empty, and must be unique ignoring case. The type must be valid and
	// the Number aggregate and style valid or empty. A filter's number of -0
	// is stored as 0. Filter conditions, sorts,
	// column entries, the Number column and the check that refer to a
	// column not in the view's collection are dropped (see
	// [View.DropRefs]), so a view may change its collection; a check that
	// doesn't fit its column (see [Check.Fits]), such as a check with
	// Created or Updated, is [ErrInvalid]. A column entry for an unknown
	// built-in ID, a hidden Title entry, a width that is negative or
	// between 0 and [MinColumnWidth], a [Wrap] that isn't valid, or a
	// wrap of a column whose type doesn't wrap (Title wraps; see
	// [ColumnType.Wraps]) is [ErrInvalid]; repeated entries
	// keep the first. A pin (see [View.Pin]) on an unknown built-in ID is
	// [ErrInvalid]; one on a column not in the collection moves back as
	// [View.DropRefs] says. A new view (ID 0) with no check gets its
	// collection's (see [Service.SetCheck]). A missing view or collection is
	// [ErrNotFound].
	//
	// A view that loses references to a column in the Trash gets them
	// back with it as long as nothing but its name has been changed since:
	// saving it otherwise is an edit, which stands as it is.
	//
	// Saving never locks or unlocks a view, whatever v.Locked says, and a
	// new one isn't locked. Saving a locked view is [ErrLocked], unless v
	// is no different from it: then it succeeds, and changes nothing.
	//
	// A new view goes last in its collection, and so does one saved with
	// another collection, in that one. Otherwise saving never changes a view's
	// place among the others: only [Service.MoveView] does.
	SaveView(ctx context.Context, v View) (View, error)
	// GetView returns the view with the given ID.
	GetView(ctx context.Context, id ViewID) (View, error)
	// ListViews returns every view. Those of one collection come in the order
	// the user gave them with [Service.MoveView]; how those of several
	// collections are mixed isn't promised.
	ListViews(ctx context.Context) ([]View, error)
	// MoveView moves the view with the given ID to just before another one of
	// its collection, or to the end of its collection's if before is 0. The
	// others keep their order. Moving it to where it is, or before itself,
	// changes nothing. If either view is missing it is [ErrNotFound], and a
	// view of another collection to go before is [ErrInvalid].
	//
	// A view in the Trash keeps its place among the others, to which it goes
	// back when it is restored. A locked view moves like any other.
	MoveView(ctx context.Context, id, before ViewID) error
	// DuplicateView saves an independent copy of the view with the given
	// ID and returns it. The copy is named "<name> copy", or "<name> copy
	// 2", "<name> copy 3" and so on when that name is taken. The copy of
	// a locked view isn't locked. It goes right after the view it copies. A
	// missing view is [ErrNotFound].
	DuplicateView(ctx context.Context, id ViewID) (View, error)
	// DeleteView moves the view with the given ID to the Trash and, in the
	// same change, empties every widget showing it on every canvas. Such a
	// widget keeps a link to the view (see [WidgetNode.Trashed]), to show
	// it again when it is restored; a locked canvas's are emptied too. A
	// missing view is [ErrNotFound], a locked one [ErrLocked].
	DeleteView(ctx context.Context, id ViewID) error
	// LockView locks the view with the given ID, or unlocks it if locked
	// is false. While it is locked, SaveView and DeleteView refuse to
	// change it ([ErrLocked]). The lock is against changes made to the
	// view itself: what follows for it from a change elsewhere, as when a
	// column or its collection is deleted, still happens, and a view that
	// goes to the Trash with its collection comes back locked. Locking a
	// view that is locked, or unlocking one that isn't, changes nothing. A
	// missing view is [ErrNotFound].
	LockView(ctx context.Context, id ViewID, locked bool) error
	// QueryView computes what the view shows: its collection's columns,
	// its tasks and, for a Number view, its aggregate. Relative dates
	// in its filter are worked out from the service's clock read in
	// opts.Zone, with weeks starting on opts.WeekStart, and the tasks'
	// Created and Updated are filtered and returned as they read in that
	// zone.
	QueryView(ctx context.Context, id ViewID, opts QueryOptions) (ViewResult, error)
	// QueryCollection computes every task of the collection with the
	// given ID as a fixed Table view that is never saved: no filter, no
	// sorts (the tasks' own order), every custom column shown in creation order,
	// even those every view hides, then Created and Updated shown and the
	// body hidden. The result's View has ID 0, the collection's name, type
	// [ViewTable], no pin, widths or wraps, and no check. The tasks'
	// times read in opts.Zone, as [Service.QueryView]'s do. A missing
	// collection is [ErrNotFound].
	QueryCollection(ctx context.Context, id CollectionID, opts QueryOptions) (ViewResult, error)
	// FindTasks is [Service.QueryCollection] narrowed and ordered by q, a
	// one-off question of which nothing is saved: the tasks that meet its
	// filter and match its search, in the order of its sorts. The
	// result's View has q's filter and sorts, and its Hidden counts the
	// tasks that either the filter or the search left out. Relative dates
	// in the filter are worked out as [Service.QueryView] does. A filter
	// or sort a view couldn't have, and one by a column the collection
	// doesn't have, is [ErrInvalid]; a missing collection is
	// [ErrNotFound].
	FindTasks(ctx context.Context, id CollectionID, q TaskQuery, opts QueryOptions) (ViewResult, error)
	// MatchingViews returns the saved views of the task's collection whose
	// filter includes the task with the given ID now, in the views' order,
	// whatever their type (a Number view counts the tasks it includes). It
	// tests the one task against each view's filter, as
	// [Service.QueryView] would with the same opts. A missing task is
	// [ErrNotFound].
	MatchingViews(ctx context.Context, id TaskID, opts QueryOptions) ([]View, error)

	// SaveCanvas stores c as a whole: a new canvas when c.ID is 0,
	// otherwise it replaces the canvas with that ID. The name is trimmed,
	// must not be empty, and must be unique ignoring case. Every split
	// needs a valid direction, a ratio strictly between 0 and 1 and two
	// children; every widget's view must exist ([ErrNotFound]).
	//
	// Links to views in the Trash are kept, so a client sends them back as
	// it read them (see [WidgetNode.Trashed]). One that hasn't heard yet
	// of a view's deletion or return may save the widget as it was before:
	// the widget is stored, and returned, as it should be now. A link to a
	// view that has been removed for good is dropped.
	//
	// A new canvas goes last. Saving one never changes its place among the
	// others: only [Service.MoveCanvas] does.
	//
	// Nor does it lock or unlock one, whatever c.Locked says, and a new
	// canvas isn't locked. Saving a locked canvas is [ErrLocked], unless c
	// is no different from it: then it succeeds, and changes nothing.
	SaveCanvas(ctx context.Context, c Canvas) (Canvas, error)
	// GetCanvas returns the canvas with the given ID.
	GetCanvas(ctx context.Context, id CanvasID) (Canvas, error)
	// ListCanvases returns every canvas, in the order the user gave them with
	// [Service.MoveCanvas].
	ListCanvases(ctx context.Context) ([]Canvas, error)
	// MoveCanvas moves the canvas with the given ID to just before another
	// one, or to the end if before is 0. The others keep their order. Moving
	// it to where it is, or before itself, changes nothing. If either canvas
	// is missing it is [ErrNotFound].
	//
	// A canvas in the Trash keeps its place among the others, to which it
	// goes back when it is restored. A locked canvas moves like any other.
	MoveCanvas(ctx context.Context, id, before CanvasID) error
	// DeleteCanvas moves the canvas with the given ID to the Trash, keeping
	// the views its widgets show. It may delete the last canvas: keeping one
	// is the client's job. A missing canvas is [ErrNotFound], a locked one
	// [ErrLocked].
	DeleteCanvas(ctx context.Context, id CanvasID) error
	// LockCanvas is [Service.LockView] for the canvas with the given ID.
	// It doesn't lock the views the canvas shows.
	LockCanvas(ctx context.Context, id CanvasID, locked bool) error

	// ListTrash returns what is in the Trash, newest first. What was
	// deleted from a collection that has since been deleted itself isn't
	// listed until the collection is restored, and no method here finds
	// it: it is removed for good with the collection, if not before.
	ListTrash(ctx context.Context) ([]TrashEntry, error)
	// Restore brings a thing back from the Trash, with its ID, and returns
	// its entry, Name being the name it has now: one that has been taken
	// gets a number, as in "Groceries 2" (tasks keep their titles). It
	// returns to everywhere it was that hasn't been changed since: a view
	// to the widgets that showed it, a column to its place, its tasks'
	// values, its default, the collection's check and the views that
	// referred to it, and a collection with all it had. A thing that isn't
	// in the Trash is [ErrNotFound].
	Restore(ctx context.Context, ref TrashRef) (TrashEntry, error)
	// DeleteForGood removes a thing in the Trash for good, with
	// everything that depends on it. A thing that isn't in the Trash is
	// [ErrNotFound].
	DeleteForGood(ctx context.Context, ref TrashRef) error
	// EmptyTrash removes everything in the Trash for good and returns how
	// many things [Service.ListTrash] would have listed.
	EmptyTrash(ctx context.Context) (int, error)

	// Subscribe returns a channel of [Event]s reporting every change made
	// after it returns, by any client. Each subscriber has its own buffer:
	// one that falls behind never blocks writers, and instead receives a
	// single [Resync] in place of the events it missed. The channel is
	// closed once ctx is cancelled. A service that loses touch with its
	// server sends a Resync once it is back, for whatever it missed.
	//
	// [DayChanged] comes at midnight in the client's zone. A service in
	// the client's own process has that zone on its clock; a client of a
	// service elsewhere works the midnight out itself, and doesn't pass
	// on the service's.
	Subscribe(ctx context.Context) <-chan Event
}

// A TaskRun is some tasks that follow each other in their collection's order.
type TaskRun struct {
	IDs []TaskID `json:"ids"`
	// Next is the task right after them, which may be in the Trash, or 0 if
	// they are last.
	Next TaskID `json:"next,omitzero"`
}
