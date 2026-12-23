package mcpserver

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addCollectionTools() {
	addTool(s, tool{
		name: "create_collection", title: "Create a collection", effect: adds,
		description: `Creates a collection with all its columns, after those there are. Example, a reading list: {"name":"Reading","columns":[{"name":"Author","type":"text"},` +
			`{"name":"Status","type":"status","categories":[{"name":"Not started","statuses":["To read"]},{"name":"In progress","statuses":["Reading"]},{"name":"Complete","statuses":["Read"]}],"default":"To read"},` +
			`{"name":"Rating","type":"select","options":["★","★★","★★★"]}],"done_when":{"column":"Status","category":"Complete"}}. ` + builtInNote + ` ` +
			`It starts with a "Done" checkbox column too, unless a status column is among its columns, since one of them is enough to say what is done: done_checkbox decides otherwise. ` +
			`done_when is what marks its tasks done: left out, it is that checkbox, or the category Complete of a status column given no categories. With categories of your own, say which means done, as in "done_when":{"column":"Status","category":"Complete"}. ` +
			`The reply gives the collection as it is, and which parts failed, if any: add those with add_columns, don't create it again.`,
		refine: func(sc *jsonschema.Schema) { sc.Properties["columns"].MaxItems = new(maxItems) },
	}, s.createCollection)
	addTool(s, tool{
		name: "edit_collection", title: "Edit a collection", effect: replaces,
		description: `Renames a collection, renames its built-in columns, sets the body its new tasks start with, or sets what marks its tasks done (done_when: a checkbox column, or a status or category of a status column), which complete_tasks goes by and new views start with; views there are keep their own. It also moves it among the collections: before puts it in front of another. Only what is named changes. ` +
			`Example: {"collection":"Reading","name":"Books","built_in_columns":{"title":"Book","body":"Review"}}. For its other columns, use add_columns and edit_columns. ` +
			`To set the whole order of the collections, call this for every one of them in that order, one call after the other, each with before null, as each is moved to the end.`,
	}, s.editCollection)
	addTool(s, tool{
		name: "delete_collections", title: "Delete collections", effect: replaces,
		description: "Moves collections to the Trash, each with all its tasks, columns and views, from where restore_from_trash brings it back whole for 30 days. The reply says what went with each. Takes their names, as list_collections gives them. " + severalNote,
		refine:      func(sc *jsonschema.Schema) { several(sc.Properties["collections"]) },
	}, s.deleteCollections)
}

const builtInNote = `Every collection has four built-in columns, so leave them out: Title, Notes (the body), Created and Updated.`

// builtInArgs names the built-in columns by what they are, as
// list_collections does.
type builtInArgs struct {
	Title   string `json:"title,omitzero" jsonschema:"a name for the column of tasks' titles"`
	Body    string `json:"body,omitzero" jsonschema:"a name for the column of tasks' bodies"`
	Created string `json:"created,omitzero" jsonschema:"a name for the column of when tasks were created"`
	Updated string `json:"updated,omitzero" jsonschema:"a name for the column of when tasks last changed"`
}

// A step is one of the changes a call makes to one thing, and what to call
// it in the reply.
type step struct {
	what string
	do   func() error
}

// take makes steps in order, as [each] does.
func take(ctx context.Context, verb string, steps []step) (*batch, error) {
	return each(ctx, verb, steps, func(st step) any { return st.what }, func(st step) (any, error) { return st.what, st.do() })
}

// renames are the steps that give c's built-in columns the names in a.
func (s *server) renames(ctx context.Context, c todo.Collection, a builtInArgs) []step {
	var out []step
	for _, b := range []struct {
		what, name string
		id         todo.ColumnID
	}{
		{"title", a.Title, todo.TitleColumnID}, {"body", a.Body, todo.BodyColumnID},
		{"created", a.Created, todo.CreatedColumnID}, {"updated", a.Updated, todo.UpdatedColumnID},
	} {
		if b.name == "" {
			continue
		}
		out = append(out, step{"the name of built-in column " + b.what, func() error {
			_, err := s.svc.RenameBuiltIn(ctx, c.ID, b.id, b.name)
			return err
		}})
	}
	return out
}

// setBody returns the step that makes body what c's new tasks' bodies
// start as.
func (s *server) setBody(ctx context.Context, c todo.Collection, body string) step {
	return step{"default_body", func() error {
		_, err := s.svc.SetBodyDefault(ctx, c.ID, body)
		return err
	}}
}

// setDone returns the step that makes a what marks c's tasks done, the zero
// doneArg for nothing.
func (s *server) setDone(ctx context.Context, c todo.Collection, a doneArg) step {
	return step{"done_when", func() error {
		var check todo.Check
		if a != (doneArg{}) {
			// As its columns are by now.
			t, err := s.tables().of(ctx, c.ID)
			if err != nil {
				return err
			}
			if check, err = t.check(a); err != nil {
				return err
			}
		}
		_, err := s.svc.SetCheck(ctx, c.ID, check)
		return err
	}}
}

// nowIs adds collection id as it is now to b's reply, and returns it. With
// the server lost it doesn't ask: that would only wait to fail too.
func (s *server) nowIs(ctx context.Context, b *batch, id todo.CollectionID) table {
	if len(b.unsure) > 0 || len(b.notTried) > 0 {
		return table{}
	}
	t, err := s.tables().of(ctx, id)
	if err == nil {
		b.also = append(b.also, field{"collection", t.describe()})
	}
	return t
}

type createCollectionArgs struct {
	Name     string        `json:"name" jsonschema:"the new collection's name, which no other has"`
	Columns  []columnArg   `json:"columns,omitzero" jsonschema:"its columns besides the built-in ones, in order"`
	Done     *bool         `json:"done_checkbox,omitzero" jsonschema:"whether to keep the Done checkbox column a new collection starts with; left out, it is kept unless a status column is among columns"`
	DoneWhen part[doneArg] `json:"done_when,omitzero" jsonschema:"what marks its tasks done, for complete_tasks and new views; null for nothing"`
	BuiltIn  builtInArgs   `json:"built_in_columns,omitzero" jsonschema:"names for the built-in columns in place of the usual ones"`
	Body     string        `json:"default_body,omitzero" jsonschema:"the body every new task starts with, as a template"`
}

func (s *server) createCollection(ctx context.Context, in createCollectionArgs) (any, error) {
	// What can be found wrong before there is a collection, all at once.
	var errs []error
	named := todo.Collection{Name: strings.TrimSpace(in.Name), TitleName: in.BuiltIn.Title, BodyName: in.BuiltIn.Body, CreatedName: in.BuiltIn.Created, UpdatedName: in.BuiltIn.Updated}
	seen := map[string]bool{}
	keep, keepGiven, status := true, false, false
	planned := table{Collection: named}
	for _, a := range in.Columns {
		c, err := s.newColumn(named, a)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		name := strings.ToLower(strings.TrimSpace(a.Name))
		if seen[name] {
			errs = append(errs, fmt.Errorf("column %q is given twice", a.Name))
		}
		seen[name] = true
		status = status || c.Type == todo.TypeStatus
		planned.custom = append(planned.custom, numbered(c))
		if strings.EqualFold(name, todo.DoneColumn) {
			keep, keepGiven = c.Type == todo.TypeCheckbox, c.Type == todo.TypeCheckbox
		}
	}
	if err := joined(errs); err != nil {
		return nil, fmt.Errorf("%w. Nothing was created", err)
	}
	switch {
	case keepGiven: // it is one of the columns
	case in.Done != nil && *in.Done && !keep:
		return nil, fmt.Errorf("the columns have another called %q than the checkbox: rename it, or leave done_checkbox out. Nothing was created", todo.DoneColumn)
	case in.Done != nil:
		keep = *in.Done
	case status:
		keep = false
	}
	if a := in.DoneWhen.value; a != (doneArg{}) {
		if keep && !keepGiven {
			planned.custom = append(planned.custom, todo.Column{Name: todo.DoneColumn, Type: todo.TypeCheckbox})
		}
		if _, err := planned.check(a); err != nil {
			return nil, fmt.Errorf("done_when: %w. Nothing was created", err)
		}
	}

	var c todo.Collection
	b, err := take(ctx, "succeeded", []step{{fmt.Sprintf("collection %q", strings.TrimSpace(in.Name)), func() (err error) {
		c, err = s.svc.CreateCollection(ctx, in.Name)
		return err
	}}})
	if err != nil || b.failed() {
		return b, err
	}
	steps := s.renames(ctx, c, in.BuiltIn)
	if !keep {
		steps = append(steps, step{"no Done checkbox", func() error { return s.dropDone(ctx, c.ID) }})
	}
	for _, a := range in.Columns {
		steps = append(steps, step{fmt.Sprintf("column %q", strings.TrimSpace(a.Name)), func() error {
			if keepGiven && strings.EqualFold(strings.TrimSpace(a.Name), todo.DoneColumn) {
				return s.adoptDone(ctx, c.ID, a)
			}
			_, err := s.addColumn(ctx, c, a)
			return err
		}})
	}
	if in.Body != "" {
		steps = append(steps, s.setBody(ctx, c, in.Body))
	}
	if in.DoneWhen.set {
		steps = append(steps, s.setDone(ctx, c, in.DoneWhen.value))
	}
	rest, err := take(ctx, "succeeded", steps)
	if err != nil {
		return nil, err
	}
	rest.done = append(b.done, rest.done...)
	t := s.nowIs(ctx, rest, c.ID)
	if len(rest.failures) > 0 {
		rest.warn("The collection is there without what failed: add that to it, don't create it again.")
	}
	if note := t.doneNote(); note != "" && t.Check.IsZero() && !in.DoneWhen.set {
		rest.warn(note)
	}
	rest.warn("No view shows it yet: create_views can make one and edit_canvases put it on the user's screen, and in the app the collection is in the manager.")
	return rest, nil
}

// doneNote says that t has nothing that marks its tasks done, and how to
// set it to a column that could. It is "" if none can.
func (t table) doneNote() string {
	var could *doneResult
	for _, c := range t.custom {
		if c.Type == todo.TypeCheckbox {
			could = cmp.Or(could, &doneResult{Column: c.Name})
		}
		for i := len(c.Categories) - 1; i >= 0; i-- {
			if k := c.Categories[i]; len(k.Statuses) > 0 {
				could = &doneResult{Column: c.Name, Category: k.Name}
				break
			}
		}
		if could != nil && could.Category != "" {
			break // a status says more than a checkbox
		}
	}
	if could == nil {
		return ""
	}
	b, err := json.Marshal(could)
	if err != nil {
		return "" // unreachable: they are strings
	}
	return fmt.Sprintf(`Nothing marks tasks of %s done yet: set done_when with edit_collection, such as "done_when":%s, to what means done.`, t.Name, b)
}

// doneOf returns the Done checkbox new collection id came with.
func (s *server) doneOf(ctx context.Context, id todo.CollectionID) (todo.Column, error) {
	cols, err := s.svc.ListColumns(ctx, id)
	if err != nil {
		return todo.Column{}, err
	}
	return byName("column", "", todo.DoneColumn, cols, func(c todo.Column) string { return c.Name })
}

// dropDone takes the Done checkbox out of a collection this call has made.
// It never held a value, so it doesn't stay in the Trash either.
func (s *server) dropDone(ctx context.Context, id todo.CollectionID) error {
	c, err := s.doneOf(ctx, id)
	if err != nil {
		return err
	}
	if err := s.svc.DeleteColumn(ctx, c.ID); err != nil {
		return err
	}
	return s.svc.DeleteForGood(ctx, todo.InTrash(c.ID))
}

// adoptDone makes the Done checkbox a collection came with the column a.
func (s *server) adoptDone(ctx context.Context, id todo.CollectionID, a columnArg) error {
	c, err := s.doneOf(ctx, id)
	if err != nil || !a.Default.set {
		return err
	}
	d, err := s.defaultValue(c, a.Default.value)
	if err != nil {
		return err
	}
	_, err = s.svc.SetDefault(ctx, c.ID, d)
	return err
}

type editCollectionArgs struct {
	Collection string        `json:"collection" jsonschema:"the collection's name now, as list_collections gives it"`
	Name       string        `json:"name,omitzero" jsonschema:"a new name for it"`
	Before     part[string]  `json:"before,omitzero" jsonschema:"moves it to just before this collection, by name, in the order the app lists them; null moves it to the end"`
	BuiltIn    builtInArgs   `json:"built_in_columns,omitzero" jsonschema:"new names for built-in columns, which can't be changed otherwise"`
	Body       part[string]  `json:"default_body,omitzero" jsonschema:"the body every new task starts with, as a template, in place of all of the old one; null for none"`
	DoneWhen   part[doneArg] `json:"done_when,omitzero" jsonschema:"what marks its tasks done; null for nothing"`
}

func (s *server) editCollection(ctx context.Context, in editCollectionArgs) (any, error) {
	c, err := s.collection(ctx, in.Collection)
	if err != nil {
		return nil, err
	}
	steps := s.renames(ctx, c, in.BuiltIn)
	if in.Body.set {
		steps = append(steps, s.setBody(ctx, c, in.Body.value))
	}
	if in.DoneWhen.set {
		if a := in.DoneWhen.value; a != (doneArg{}) {
			t, err := s.table(ctx, c)
			if err != nil {
				return nil, err
			}
			if _, err := t.check(a); err != nil {
				return nil, fmt.Errorf("done_when: %w. Nothing was changed", err)
			}
		}
		steps = append(steps, s.setDone(ctx, c, in.DoneWhen.value))
	}
	if in.Before.set {
		var before todo.CollectionID // 0 for the end
		if in.Before.value != "" {
			other, err := s.collection(ctx, in.Before.value)
			if err != nil {
				return nil, fmt.Errorf("before: %w. Nothing was changed", err)
			}
			before = other.ID
		}
		steps = append(steps, step{"before", func() error { return s.svc.MoveCollection(ctx, c.ID, before) }})
	}
	if in.Name != "" {
		steps = append(steps, step{"name", func() error {
			_, err := s.svc.RenameCollection(ctx, c.ID, in.Name)
			return err
		}})
	}
	if len(steps) == 0 {
		return nil, errors.New("nothing to change was given: name a name, before, built_in_columns, default_body or done_when")
	}
	b, err := take(ctx, "changed", steps)
	if err != nil {
		return nil, err
	}
	s.nowIs(ctx, b, c.ID)
	return b, nil
}

type deleteCollectionsArgs struct {
	Collections []string `json:"collections" jsonschema:"the collections' names"`
}

// A deletedResult is a thing as the Trash has it, with what else its going
// changed.
type deletedResult struct {
	trashResult
	// Widgets counts those that showed a deleted collection's views.
	Widgets int `json:"widgets_emptied,omitzero"`
	// UsedBy names the views that lost something to a deleted column.
	UsedBy []string `json:"views_losing_a_filter_sort_or_done_when,omitzero"`
	// DoneWhen is the collection's own, when a deleted column takes it.
	DoneWhen *doneResult `json:"collection_done_when_lost,omitzero"`
}

// deleted returns the entry in the Trash of what has just been deleted,
// which counts what went with it. The deletion is done whether or not it
// can be read.
func (s *server) deleted(ctx context.Context, ref todo.TrashRef, name string) deletedResult {
	entries, err := s.svc.ListTrash(ctx)
	if err == nil {
		for _, e := range entries {
			if e.TrashRef == ref {
				return deletedResult{trashResult: trashed(e, s.now().Location())}
			}
		}
	}
	return deletedResult{trashResult: trashResult{trashItem: trashItem{ref.Kind, ref.ID}, Name: name}}
}

func (s *server) deleteCollections(ctx context.Context, in deleteCollectionsArgs) (any, error) {
	return each(ctx, "moved_to_trash", in.Collections, func(name string) any { return name }, func(name string) (any, error) {
		c, err := s.collection(ctx, name)
		if err != nil {
			return nil, err
		}
		views, err := s.svc.ListViews(ctx)
		if err != nil {
			return nil, err
		}
		canvases, err := s.svc.ListCanvases(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteCollection(ctx, c.ID); err != nil {
			return nil, err
		}
		r := s.deleted(ctx, todo.InTrash(c.ID), c.Name)
		for _, v := range views {
			if v.Collection == c.ID {
				n, _ := todo.Usage(canvases, v.ID)
				r.Widgets += n
			}
		}
		return r, nil
	})
}
