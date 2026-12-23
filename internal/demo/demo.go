// Package demo fills an empty todomux database with the demo data that
// `make demo` opens: collections of every column type, views of every type
// and canvases laid out with them, so features can be tried on the same
// data every time.
//
// It is a development tool, not part of the app. It seeds only through
// [todo.Service], so it keeps working whatever the storage does. A
// feature that adds something user-visible extends the seed in the same
// change, so that `make demo` shows it.
package demo

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Seed fills svc, which must hold no collections, with
// the demo data. Dates are relative to now, so filters such as "this
// week" always have matches; everything else is the same on every run.
func Seed(ctx context.Context, svc todo.Service, now time.Time) error {
	existing, err := svc.ListCollections(ctx)
	if err != nil {
		return fmt.Errorf("listing collections: %w", err)
	}
	if len(existing) > 0 {
		return errors.New("the database already has collections: demo data goes only into a new one")
	}
	s := &seeder{ctx: ctx, svc: svc, now: now, views: map[string]todo.View{}}
	s.inbox()
	s.work()
	s.home()
	s.reading()
	s.groceries()
	s.canvases()
	s.trash()
	return s.err
}

// seeder makes the demo data. Its first error sticks: once err is set,
// every call does nothing and returns zero values, so the seed reads as a
// plain list of steps.
type seeder struct {
	ctx context.Context
	svc todo.Service
	now time.Time
	// views are the views saved so far, by name, for the canvases.
	views map[string]todo.View
	err   error
}

// opts are the client's options for a new or changed task.
func (s *seeder) opts() todo.QueryOptions {
	return todo.QueryOptions{WeekStart: time.Monday, Zone: s.now.Location()}
}

func (s *seeder) fail(err error) {
	if s.err == nil {
		s.err = err
	}
}

// day is the date n days from today, with no time of day.
func (s *seeder) day(n int) todo.Date {
	return todo.DateOf(s.now.AddDate(0, 0, n), false)
}

// at is the date n days from today at hour:minute.
func (s *seeder) at(n, hour, minute int) todo.Date {
	y, m, d := s.now.AddDate(0, 0, n).Date()
	return todo.NewDateTime(y, m, d, hour, minute)
}

func (s *seeder) collection(name string) todo.Collection {
	if s.err != nil {
		return todo.Collection{}
	}
	c, err := s.svc.CreateCollection(s.ctx, name)
	if err != nil {
		s.fail(fmt.Errorf("creating collection %s: %w", name, err))
	}
	return c
}

// column adds c to the collection with the given ID.
func (s *seeder) column(coll todo.CollectionID, c todo.Column) todo.Column {
	if s.err != nil {
		return todo.Column{}
	}
	c.CollectionID = coll
	out, err := s.svc.AddColumn(s.ctx, c)
	if err != nil {
		s.fail(fmt.Errorf("adding column %s: %w", c.Name, err))
	}
	return out
}

// columns lists the collection's custom columns.
func (s *seeder) columns(coll todo.CollectionID) []todo.Column {
	if s.err != nil {
		return nil
	}
	cols, err := s.svc.ListColumns(s.ctx, coll)
	if err != nil {
		s.fail(fmt.Errorf("listing columns: %w", err))
	}
	return cols
}

// done returns the collection's Done column, the Checkbox every new
// collection starts with.
func (s *seeder) done(coll todo.CollectionID) todo.Column {
	for _, c := range s.columns(coll) {
		if c.Name == todo.DoneColumn {
			return c
		}
	}
	s.fail(fmt.Errorf("collection %d has no %s column", coll, todo.DoneColumn))
	return todo.Column{}
}

func (s *seeder) deleteColumn(id todo.ColumnID) {
	if s.err != nil {
		return
	}
	if err := s.svc.DeleteColumn(s.ctx, id); err != nil {
		s.fail(fmt.Errorf("deleting column %d: %w", id, err))
	}
}

func (s *seeder) renameBuiltIn(coll todo.CollectionID, id todo.ColumnID, name string) {
	if s.err != nil {
		return
	}
	if _, err := s.svc.RenameBuiltIn(s.ctx, coll, id, name); err != nil {
		s.fail(fmt.Errorf("renaming built-in column to %s: %w", name, err))
	}
}

func (s *seeder) setBodyDefault(coll todo.CollectionID, body string) {
	if s.err != nil {
		return
	}
	if _, err := s.svc.SetBodyDefault(s.ctx, coll, body); err != nil {
		s.fail(fmt.Errorf("setting the body default of collection %d: %w", coll, err))
	}
}

// setCheck sets what marks a collection's tasks done in its new views.
func (s *seeder) setCheck(coll todo.CollectionID, c todo.Check) {
	if s.err != nil {
		return
	}
	if _, err := s.svc.SetCheck(s.ctx, coll, c); err != nil {
		s.fail(fmt.Errorf("setting what marks tasks of collection %d done: %w", coll, err))
	}
}

func (s *seeder) setDefault(c todo.Column, d todo.Default) {
	if s.err != nil {
		return
	}
	if _, err := s.svc.SetDefault(s.ctx, c.ID, d); err != nil {
		s.fail(fmt.Errorf("setting the default of %s: %w", c.Name, err))
	}
}

// task creates a task. A column values leaves out starts with the
// collection's default; one it gives nil starts empty.
func (s *seeder) task(coll todo.CollectionID, title string, values map[todo.ColumnID]todo.Value) todo.Task {
	return s.taskWithBody(coll, title, "", values)
}

// taskWithBody creates a task, as task does, with the given body ("" for
// the collection's default).
func (s *seeder) taskWithBody(coll todo.CollectionID, title, body string, values map[todo.ColumnID]todo.Value) todo.Task {
	if s.err != nil {
		return todo.Task{}
	}
	for id, v := range values {
		if todo.IsEmpty(v) {
			values[id] = nil
		}
	}
	t, err := s.svc.CreateTask(s.ctx, todo.Task{CollectionID: coll, Title: title, Body: body, Values: values}, s.opts())
	if err != nil {
		s.fail(fmt.Errorf("creating task %q: %w", title, err))
	}
	return t
}

func (s *seeder) update(t todo.Task, p todo.TaskPatch) {
	if s.err != nil {
		return
	}
	if _, err := s.svc.UpdateTask(s.ctx, t.ID, p, s.opts()); err != nil {
		s.fail(fmt.Errorf("updating task %q: %w", t.Title, err))
	}
}

func (s *seeder) view(v todo.View) todo.View {
	if s.err != nil {
		return todo.View{}
	}
	out, err := s.svc.SaveView(s.ctx, v)
	if err != nil {
		s.fail(fmt.Errorf("saving view %s: %w", v.Name, err))
	}
	s.views[v.Name] = out
	return out
}

// widget is a widget showing the view saved with the given name.
func (s *seeder) widget(name string) todo.WidgetNode {
	v, ok := s.views[name]
	if !ok {
		s.fail(fmt.Errorf("no view named %s", name))
	}
	return todo.WidgetNode{ViewID: v.ID}
}

func (s *seeder) canvas(name string, root todo.Node) todo.Canvas {
	if s.err != nil {
		return todo.Canvas{}
	}
	c, err := s.svc.SaveCanvas(s.ctx, todo.Canvas{Name: name, Root: root})
	if err != nil {
		s.fail(fmt.Errorf("creating canvas %s: %w", name, err))
	}
	return c
}

// lock locks a canvas and a view, which nothing after it changes.
func (s *seeder) lock(c todo.Canvas, v todo.View) {
	if s.err != nil {
		return
	}
	if err := s.svc.LockCanvas(s.ctx, c.ID, true); err != nil {
		s.fail(fmt.Errorf("locking canvas %s: %w", c.Name, err))
	}
	if err := s.svc.LockView(s.ctx, v.ID, true); err != nil {
		s.fail(fmt.Errorf("locking view %s: %w", v.Name, err))
	}
}

// opt returns the ID of c's option or status with the given label.
func (s *seeder) opt(c todo.Column, label string) todo.OptionID {
	for _, o := range slices.Concat(c.Options, c.Statuses()) {
		if o.Label == label {
			return o.ID
		}
	}
	s.fail(fmt.Errorf("column %s has no option %q", c.Name, label))
	return 0
}

// category returns the ID of Status column c's category with the given
// name.
func (s *seeder) category(c todo.Column, name string) todo.CategoryID {
	for _, k := range c.Categories {
		if k.Name == name {
			return k.ID
		}
	}
	s.fail(fmt.Errorf("column %s has no category %q", c.Name, name))
	return 0
}

// sel is the Select value of c's option with the given label, or an
// empty value for "".
func (s *seeder) sel(c todo.Column, label string) todo.Value {
	if label == "" {
		return nil
	}
	return todo.Select(s.opt(c, label))
}

// multi is the Multi-select value of c's options with the given labels.
func (s *seeder) multi(c todo.Column, labels ...string) todo.Value {
	var ids todo.MultiSelect
	for _, l := range labels {
		ids = append(ids, s.opt(c, l))
	}
	return ids
}

// status is the Status value of c's status with the given label, or an
// empty value for "".
func (s *seeder) status(c todo.Column, label string) todo.Value {
	if label == "" {
		return nil
	}
	return todo.Status(s.opt(c, label))
}

// options are options with the given labels, in the colors todomux gives new
// ones.
func options(labels ...string) []todo.Option {
	out := make([]todo.Option, len(labels))
	for i, l := range labels {
		out[i] = todo.Option{Label: l}
	}
	return out
}

// colored is an option in a color of its own.
func colored(label string, c todo.Color) todo.Option { return todo.Option{Label: label, Color: c} }

// hide lists column entries that hide each of the given columns.
func hide(cols ...todo.Column) []todo.ColumnEntry {
	out := make([]todo.ColumnEntry, len(cols))
	for i, c := range cols {
		out[i] = todo.ColumnEntry{Column: c.ID, Hidden: true}
	}
	return out
}

// body is a column entry that shows the body.
var body = todo.ColumnEntry{Column: todo.BodyColumnID}

// show lists column entries that show each of the given columns, in
// order.
func show(cols ...todo.Column) []todo.ColumnEntry {
	out := make([]todo.ColumnEntry, len(cols))
	for i, c := range cols {
		out[i] = todo.ColumnEntry{Column: c.ID}
	}
	return out
}

// Layout helpers for canvases.

func beside(ratio float64, a, b todo.Node) todo.Split {
	return todo.Split{Dir: todo.LeftRight, Ratio: ratio, A: a, B: b}
}

func stacked(ratio float64, a, b todo.Node) todo.Split {
	return todo.Split{Dir: todo.TopBottom, Ratio: ratio, A: a, B: b}
}
