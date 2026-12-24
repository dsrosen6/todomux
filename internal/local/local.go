// Package local implements [todo.Service] in-process, on top of a [Store].
// It owns the rules (names, validation) so that every Store adapter behaves
// the same.
package local

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Store is the persistence the service needs. It does plain CRUD; the
// service enforces the rules before calling it. Errors wrap todo sentinels
// where one applies (a missing collection is [todo.ErrNotFound], a
// duplicate name is [todo.ErrConflict]).
type Store interface {
	CreateCollection(ctx context.Context, name string) (todo.Collection, error)
	// ListCollections returns the collections that aren't in the Trash, in the
	// order of CollectionOrder. A new collection is the last of all.
	ListCollections(ctx context.Context) ([]todo.Collection, error)
	// CollectionOrder returns every collection, those in the Trash too, in
	// their order, and SetCollectionOrder changes it, given all of them.
	CollectionOrder(ctx context.Context) ([]todo.CollectionID, error)
	SetCollectionOrder(ctx context.Context, ids []todo.CollectionID) error
	RenameCollection(ctx context.Context, id todo.CollectionID, name string) error
	// RenameBuiltIns writes the names c gives its built-in columns.
	RenameBuiltIns(ctx context.Context, c todo.Collection) error
	// SetDefaults replaces a collection's defaults.
	SetDefaults(ctx context.Context, id todo.CollectionID, defaults map[todo.ColumnID]todo.Default) error
	// SetBodyDefault replaces the text a collection's new tasks' bodies
	// start as.
	SetBodyDefault(ctx context.Context, id todo.CollectionID, body string) error
	// SetCheck replaces a collection's check, even one that isn't returned
	// because its column is in the Trash.
	SetCheck(ctx context.Context, id todo.CollectionID, c todo.Check) error
	// DeleteCollection deletes a collection for good with its columns and
	// tasks.
	DeleteCollection(ctx context.Context, id todo.CollectionID) error
	// CreateColumn adds c after its collection's other columns.
	CreateColumn(ctx context.Context, c todo.Column) (todo.Column, error)
	GetColumn(ctx context.Context, id todo.ColumnID) (todo.Column, error)
	// ListColumns returns the columns of the given collection, ordered
	// by position.
	ListColumns(ctx context.Context, collection todo.CollectionID) ([]todo.Column, error)
	// UpdateColumn writes c's name, type and type-specific settings over
	// the column with c.ID.
	UpdateColumn(ctx context.Context, c todo.Column) error
	// DeleteColumn deletes a column for good with its tasks' values, its
	// default and its collection's check if it names the column.
	DeleteColumn(ctx context.Context, id todo.ColumnID) error
	// ClearValues removes c's value from every task in its collection.
	ClearValues(ctx context.Context, c todo.Column) error

	// CreateTask stores t, created and updated at now, as the last of its
	// collection, and returns it with its ID and times.
	CreateTask(ctx context.Context, t todo.Task, now time.Time) (todo.Task, error)
	GetTask(ctx context.Context, id todo.TaskID) (todo.Task, error)
	// UpdateTask writes t's title, body and values over the task with
	// t.ID, updated at now.
	UpdateTask(ctx context.Context, t todo.Task, now time.Time) error
	// SetValues writes t's values over the task with t.ID without
	// changing its updated time: for a column change's cascade.
	SetValues(ctx context.Context, t todo.Task) error
	DeleteTask(ctx context.Context, id todo.TaskID) error
	// CopyTask adds a copy of a task, created and updated at now, as the last
	// of its collection, and returns its ID. Values in columns in the Trash
	// are copied too.
	CopyTask(ctx context.Context, id todo.TaskID, now time.Time) (todo.TaskID, error)
	// PlaceTasks puts tasks of a collection just before another of its tasks,
	// or last if before is 0, in the order they are given. No other changes
	// places with those in the Trash.
	PlaceTasks(ctx context.Context, collection todo.CollectionID, ids []todo.TaskID, before todo.TaskID) error
	// TaskOrder returns every task in the given collection, those in the
	// Trash too, in the order of PlaceTasks.
	TaskOrder(ctx context.Context, collection todo.CollectionID) ([]todo.TaskID, error)
	// ListTasks returns every task in the given collection, in the order of
	// PlaceTasks.
	ListTasks(ctx context.Context, collection todo.CollectionID) ([]todo.Task, error)

	// CreateView adds v as the last of all views.
	CreateView(ctx context.Context, v todo.View) (todo.View, error)
	// UpdateView and UpdateCanvas leave alone the place of what they replace,
	// and whether it is locked, which LockView and LockCanvas set.
	UpdateView(ctx context.Context, v todo.View) error
	LockView(ctx context.Context, id todo.ViewID, locked bool) error
	GetView(ctx context.Context, id todo.ViewID) (todo.View, error)
	// ListViews returns the views that aren't in the Trash, in the order of
	// ViewOrder.
	ListViews(ctx context.Context) ([]todo.View, error)
	// ViewOrder returns every view of every collection, those in the Trash
	// too, in their order, and SetViewOrder changes it, given all of them.
	ViewOrder(ctx context.Context) ([]todo.ViewID, error)
	SetViewOrder(ctx context.Context, ids []todo.ViewID) error
	DeleteView(ctx context.Context, id todo.ViewID) error

	// Trash puts a thing in the Trash, deleted at the given time, with
	// saying that it is a view that goes with its collection. What is in
	// the Trash, and what is in a collection that is there, the methods
	// above that read don't return; a name in it may be taken. Those that
	// write by ID, the Delete methods above included, work on it too.
	//
	// Values and defaults of a column in the Trash, and a collection's check
	// that names one, are kept but never returned, and what is written
	// leaves them alone, except a check by another. The references to
	// it in views, and to views in the Trash in canvases, are returned:
	// see trash.go.
	Trash(ctx context.Context, ref todo.TrashRef, at time.Time, with bool) error
	// Restore takes a thing out of the Trash, called name.
	Restore(ctx context.Context, ref todo.TrashRef, name string) error
	// ListTrash returns everything in the Trash of the given kinds (every
	// kind if none is given), in no promised order.
	ListTrash(ctx context.Context, kinds ...todo.TrashKind) ([]todo.Trashed, error)
	// ListTrashedTasks returns the tasks of a collection that are in the
	// Trash themselves, and ListTrashedViews and ListTrashedCanvases every
	// view and canvas there.
	ListTrashedTasks(ctx context.Context, collection todo.CollectionID) ([]todo.Task, error)
	ListTrashedViews(ctx context.Context) ([]todo.View, error)
	ListTrashedCanvases(ctx context.Context) ([]todo.Canvas, error)
	// TaskCollection returns the collection of a task, whether or not either
	// is in the Trash.
	TaskCollection(ctx context.Context, id todo.TaskID) (todo.CollectionID, error)

	CreateCanvas(ctx context.Context, c todo.Canvas) (todo.Canvas, error)
	UpdateCanvas(ctx context.Context, c todo.Canvas) error
	LockCanvas(ctx context.Context, id todo.CanvasID, locked bool) error
	DeleteCanvas(ctx context.Context, id todo.CanvasID) error
	GetCanvas(ctx context.Context, id todo.CanvasID) (todo.Canvas, error)
	// ListCanvases returns the canvases that aren't in the Trash, in the
	// order of CanvasOrder. A new canvas is the last of all.
	ListCanvases(ctx context.Context) ([]todo.Canvas, error)
	// CanvasOrder returns every canvas, those in the Trash too, in their
	// order, and SetCanvasOrder changes it, given all of them.
	CanvasOrder(ctx context.Context) ([]todo.CanvasID, error)
	SetCanvasOrder(ctx context.Context, ids []todo.CanvasID) error

	// DataVersion returns a number that changes when another connection
	// or process writes to the store, and stays the same for the store's
	// own writes. The service polls it to notice other processes' changes.
	DataVersion(ctx context.Context) (int64, error)

	// InTx runs fn in a transaction: every call fn makes through the
	// Store it is given commits together if fn returns nil, or not at all.
	// fn must not use the outer Store.
	InTx(ctx context.Context, fn func(Store) error) error
}

// Service is the local [todo.Service].
type Service struct {
	store Store
	now   func() time.Time

	// mu serialises writes, so that a check-then-write such as the
	// unique-name rule can't race within one process. Events are published
	// under it too, so they arrive in the order the writes happened.
	mu sync.Mutex

	events broker
	poller poller
}

var _ todo.Service = (*Service)(nil)

// An Option configures a [Service].
type Option func(*Service)

// WithClock makes the service read the time from now instead of
// [time.Now]. Its location is the zone used for a client that gives none
// (see [todo.QueryOptions]), and the one whose midnight is a DayChanged.
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// New returns a service backed by store. While it has subscribers, it
// polls the store for other processes' writes; call [Service.Close] when
// done with it.
func New(store Store, opts ...Option) *Service {
	s := &Service{store: store, now: time.Now}
	s.poller.interval = defaultPollInterval
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// CreateCollection implements [todo.Service].
func (s *Service) CreateCollection(ctx context.Context, name string) (todo.Collection, error) {
	name, err := cleanName("collection", name)
	if err != nil {
		return todo.Collection{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, err := s.store.ListCollections(ctx)
	if err != nil {
		return todo.Collection{}, err
	}
	for _, c := range existing {
		if strings.EqualFold(c.Name, name) {
			return todo.Collection{}, todo.Conflictf("collection %q already exists", c.Name)
		}
	}
	var c todo.Collection
	err = s.store.InTx(ctx, func(tx Store) error {
		if c, err = tx.CreateCollection(ctx, name); err != nil {
			return err
		}
		done, err := tx.CreateColumn(ctx, todo.Column{CollectionID: c.ID, Name: todo.DoneColumn, Type: todo.TypeCheckbox})
		if err != nil {
			return err
		}
		c.Check = todo.Check{Column: done.ID}
		return tx.SetCheck(ctx, c.ID, c.Check)
	})
	if err != nil {
		return todo.Collection{}, err
	}
	s.events.publish(todo.Event{Kind: todo.CollectionCreated, CollectionID: c.ID})
	return c, nil
}

// ListCollections implements [todo.Service].
func (s *Service) ListCollections(ctx context.Context) ([]todo.Collection, error) {
	return s.store.ListCollections(ctx)
}

// CreateTask implements [todo.Service].
func (s *Service) CreateTask(ctx context.Context, t todo.Task, opts todo.QueryOptions) (todo.Task, error) {
	t.Title = strings.TrimSpace(oneLine(t.Title))
	t.Body = lines(t.Body)
	if t.Title == "" {
		return todo.Task{}, todo.Invalidf("task title is empty")
	}
	t.ID = 0

	s.mu.Lock()
	defer s.mu.Unlock()

	coll, err := s.collection(ctx, s.store, t.CollectionID)
	if err != nil {
		return todo.Task{}, err
	}
	if t.Body == "" {
		t.Body = coll.BodyDefault
	}
	now := s.nowFor(opts)
	given := applyDefaults(coll, t.Values, now, opts.WeekStart)
	t.Values = nil
	if len(given) > 0 {
		cols, err := columnsOf(ctx, s.store, t.CollectionID)
		if err != nil {
			return todo.Task{}, err
		}
		values := map[todo.ColumnID]todo.Value{}
		given = maps.Clone(given)
		maps.DeleteFunc(given, func(id todo.ColumnID, v todo.Value) bool {
			_, ok := cols[id]
			return ok && v == nil // nil: no default, and nothing to store
		})
		if err := setValues(values, cols, given); err != nil {
			return todo.Task{}, err
		}
		t.Values = nilIfEmpty(values)
	}
	t, err = s.store.CreateTask(ctx, t, now)
	if err != nil {
		return todo.Task{}, err
	}
	t = inLocation(t, now.Location())
	s.events.publish(taskEvent(todo.TaskCreated, t))
	return t, nil
}

// UpdateTask implements [todo.Service].
func (s *Service) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	if p.Title != nil {
		title := strings.TrimSpace(oneLine(*p.Title))
		if title == "" {
			return todo.Task{}, todo.Invalidf("task title is empty")
		}
		p.Title = &title
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFor(opts)
	var t todo.Task
	update := func(store Store) error {
		var err error
		if t, err = s.patched(ctx, store, id, p); err != nil {
			return err
		}
		return store.UpdateTask(ctx, t, now)
	}
	var err error
	if len(p.If) > 0 {
		// In a transaction, so that no other process writes after the check.
		err = s.store.InTx(ctx, update)
	} else {
		err = update(s.store)
	}
	if err != nil {
		return todo.Task{}, err
	}
	t.Updated = now
	t = inLocation(t, now.Location())
	s.events.publish(taskEvent(todo.TaskUpdated, t))
	return t, nil
}

// patched returns the task with the given ID with p, whose title is clean,
// applied, after checking p.If against the task.
func (s *Service) patched(ctx context.Context, store Store, id todo.TaskID, p todo.TaskPatch) (todo.Task, error) {
	t, err := store.GetTask(ctx, id)
	if err != nil {
		return todo.Task{}, s.missing(ctx, store, todo.InTrash(id), err)
	}
	if len(p.Set) > 0 || len(p.Clear) > 0 || len(p.If) > 0 {
		cols, err := columnsOf(ctx, store, t.CollectionID)
		if err != nil {
			return todo.Task{}, err
		}
		if err := checkIf(t, cols, p.If); err != nil {
			return todo.Task{}, err
		}
		values := maps.Clone(t.Values)
		if values == nil {
			values = map[todo.ColumnID]todo.Value{}
		}
		for _, id := range p.Clear {
			if _, ok := cols[id]; !ok {
				return todo.Task{}, todo.Invalidf("column %d is not in collection %d", id, t.CollectionID)
			}
			delete(values, id)
		}
		if err := setValues(values, cols, p.Set); err != nil {
			return todo.Task{}, err
		}
		t.Values = nilIfEmpty(values)
	}
	if p.Title != nil {
		t.Title = *p.Title
	}
	if p.Body != nil {
		t.Body = lines(*p.Body)
	}
	return t, nil
}

// checkIf checks that t, whose collection's columns are cols, has the values
// in want (see [todo.TaskPatch.If]).
func checkIf(t todo.Task, cols map[todo.ColumnID]todo.Column, want map[todo.ColumnID]todo.Value) error {
	changed := false
	for id, v := range want {
		if _, ok := cols[id]; !ok && id != todo.TitleColumnID && id != todo.BodyColumnID {
			return todo.Invalidf("column %d is not in collection %d", id, t.CollectionID)
		}
		now, _ := todo.ViewColumn{Column: todo.Column{ID: id}}.Value(t)
		changed = changed || !todo.SameValue(now, v)
	}
	if changed {
		return todo.Conflictf("task %d has been changed since", t.ID)
	}
	return nil
}

// nowFor returns the service's time in the zone opts gives, or in its
// clock's own when opts gives none.
func (s *Service) nowFor(opts todo.QueryOptions) time.Time {
	now := s.now()
	if opts.Zone != nil {
		now = now.In(opts.Zone)
	}
	return now
}

// inLocation returns t with its Created and Updated times in loc, the
// location of [Service.nowFor]'s time, so that they read as the user's
// wall clock. Stores return them in UTC.
func inLocation(t todo.Task, loc *time.Location) todo.Task {
	t.Created, t.Updated = t.Created.In(loc), t.Updated.In(loc)
	return t
}

// GetTask implements [todo.Service].
func (s *Service) GetTask(ctx context.Context, id todo.TaskID, opts todo.QueryOptions) (todo.Task, error) {
	t, err := s.task(ctx, id)
	if err != nil {
		return todo.Task{}, err
	}
	return inLocation(t, s.nowFor(opts).Location()), nil
}

// DeleteTask implements [todo.Service].
func (s *Service) DeleteTask(ctx context.Context, id todo.TaskID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.task(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.Trash(ctx, todo.InTrash(id), s.now(), false); err != nil {
		return err
	}
	s.events.publish(taskEvent(todo.TaskDeleted, t))
	return nil
}

// MoveTasks implements [todo.Service].
func (s *Service) MoveTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID) ([]todo.TaskRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, err := s.together(ctx, ids, 0)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	if before != 0 {
		// Unlike ids it may be in the Trash.
		if c, err := s.store.TaskCollection(ctx, before); err != nil || c != coll {
			_, err := s.together(ctx, ids, before) // which says what is wrong
			return nil, err
		}
	}
	if slices.Contains(ids, before) {
		if len(ids) > 1 {
			return nil, todo.Invalidf("tasks can't go before one of themselves")
		}
		return nil, nil
	}
	var were []todo.TaskRun
	err = s.store.InTx(ctx, func(tx Store) error {
		tasks, err := tx.ListTasks(ctx, coll)
		if err != nil || placed(tasks, ids, before) {
			return err
		}
		order, err := tx.TaskOrder(ctx, coll)
		if err != nil {
			return err
		}
		were = runs(order, ids)
		return tx.PlaceTasks(ctx, coll, ids, before)
	})
	if err != nil || len(were) == 0 {
		return nil, err
	}
	s.events.publish(todo.Event{Kind: todo.TaskUpdated, CollectionID: coll, TaskIDs: slices.Clone(ids)})
	return were, nil
}

// runs returns where the tasks with the given IDs are in order.
func runs(order, ids []todo.TaskID) []todo.TaskRun {
	var out []todo.TaskRun
	var run todo.TaskRun
	for _, id := range order {
		switch {
		case slices.Contains(ids, id):
			run.IDs = append(run.IDs, id)
		case len(run.IDs) > 0:
			run.Next = id
			out, run = append(out, run), todo.TaskRun{}
		}
	}
	if len(run.IDs) > 0 {
		out = append(out, run)
	}
	return out
}

// placed reports whether the tasks with the given IDs are already just before
// the task before, or last if that is 0, in that order. tasks has none of
// those in the Trash, before which nothing is placed.
func placed(tasks []todo.Task, ids []todo.TaskID, before todo.TaskID) bool {
	end := len(tasks)
	if before != 0 {
		end = slices.IndexFunc(tasks, func(t todo.Task) bool { return t.ID == before })
	}
	return end >= len(ids) && slices.EqualFunc(tasks[end-len(ids):end], ids, func(t todo.Task, id todo.TaskID) bool { return t.ID == id })
}

// CopyTasks implements [todo.Service].
func (s *Service) CopyTasks(ctx context.Context, ids []todo.TaskID, before todo.TaskID, opts todo.QueryOptions) ([]todo.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, err := s.together(ctx, ids, before)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	now := s.nowFor(opts)
	e := todo.Event{Kind: todo.TaskCreated, CollectionID: coll}
	var copies []todo.Task
	err = s.store.InTx(ctx, func(tx Store) error {
		for _, id := range ids {
			copied, err := tx.CopyTask(ctx, id, now)
			if err != nil {
				return err
			}
			t, err := tx.GetTask(ctx, copied)
			if err != nil {
				return err
			}
			copies = append(copies, inLocation(t, now.Location()))
			e.TaskIDs = append(e.TaskIDs, copied)
		}
		if before == 0 {
			return nil // they are last already
		}
		return tx.PlaceTasks(ctx, coll, e.TaskIDs, before)
	})
	if err != nil {
		return nil, err
	}
	s.events.publish(e)
	return copies, nil
}

// together returns the one collection that the tasks with the given IDs are
// in, with the task before unless that is 0.
func (s *Service) together(ctx context.Context, ids []todo.TaskID, before todo.TaskID) (todo.CollectionID, error) {
	all := slices.Clone(ids)
	if before != 0 {
		all = append(all, before)
	}
	var coll todo.CollectionID
	for i, id := range all {
		t, err := s.task(ctx, id)
		if err != nil {
			return 0, err
		}
		if i > 0 && t.CollectionID != coll {
			return 0, todo.Invalidf("task %d is in another collection than task %d", id, all[0])
		}
		coll = t.CollectionID
	}
	return coll, nil
}

// taskEvent returns an event of the given kind about t.
func taskEvent(kind todo.EventKind, t todo.Task) todo.Event {
	return todo.Event{Kind: kind, CollectionID: t.CollectionID, TaskIDs: []todo.TaskID{t.ID}}
}

// cleanName trims a user-supplied name and rejects an empty one. what names
// the kind of thing being named, for the error.
func cleanName(what, name string) (string, error) {
	name = strings.TrimSpace(oneLine(name))
	if name == "" {
		return "", todo.Invalidf("%s name is empty", what)
	}
	return name, nil
}
