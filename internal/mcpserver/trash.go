package mcpserver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/dsrosen6/todomux/internal/todo"
)

func (s *server) addTrashTools() {
	addTool(s, tool{
		name: "list_trash", title: "List the Trash", effect: reads,
		description: "Lists what was deleted in the last 30 days, newest first: tasks, collections, views, canvases and columns, each with its ID, the days it has left, and for a collection or column how many tasks go with it. Gives up to 50 a call; if next_offset is in the reply, call again with it when the request needs the rest.",
		refine:      refineOffset,
	}, s.listTrash)
	addTool(s, tool{
		name: "restore_from_trash", title: "Restore from the Trash", effect: adds,
		description: "Brings things back from the Trash as they were, a collection with its tasks and views. One whose name has been taken meanwhile gets another, given in the reply. " + severalNote,
		refine:      refineItems,
	}, s.restore)
	addTool(s, tool{
		name: "delete_for_good", title: "Delete for good", effect: replaces,
		description: "Deletes things that are in the Trash for good; nothing can bring them back. Only for when the user asks for exactly that: delete_tasks is the ordinary way to delete. " + twoStepNote,
		refine:      refineItems,
	}, s.deleteForGood)
	addTool(s, tool{
		name: "empty_trash", title: "Empty the Trash", effect: replaces,
		description: "Deletes everything in the Trash for good; nothing can bring it back. Only for when the user asks for exactly that. " + twoStepNote,
	}, s.emptyTrash)
}

// What a tool that works in two steps says of it (see [confirmations]).
const (
	twoStepNote = "Takes two calls: the first, without code, changes nothing and gives what would be lost and a code; tell the user, and if they agree, call again with the same arguments and that code."
	twoStepNext = "Nothing has been deleted or changed yet. Tell the user what would be lost. If they agree, call %s again with the same arguments and this code, which works once."
)

// refineItems limits the schema of a tool that takes trashItems.
func refineItems(sc *jsonschema.Schema) {
	items := several(sc.Properties["items"])
	items.Items.Properties["kind"].Enum = enum(todo.TrashKinds)
}

// A trashItem names a thing in the Trash, as list_trash does.
type trashItem struct {
	Kind todo.TrashKind `json:"kind" jsonschema:"what it is"`
	ID   int64          `json:"id" jsonschema:"its ID, as list_trash gives it, or a deleted task's"`
}

func (i trashItem) ref() todo.TrashRef { return todo.TrashRef{Kind: i.Kind, ID: i.ID} }

type trashResult struct {
	trashItem
	Name       string `json:"name"`
	Collection string `json:"collection,omitzero"`
	Deleted    string `json:"deleted,omitzero"`
	DaysLeft   int    `json:"days_left,omitzero"`
	// Tasks and Views count what it takes with it.
	Tasks int `json:"tasks,omitzero"`
	Views int `json:"views,omitzero"`
}

func trashed(e todo.TrashEntry, zone *time.Location) trashResult {
	return trashResult{trashItem{e.Kind, e.ID}, e.Name, e.CollectionName, stamp(e.Deleted.In(zone)), e.DaysLeft, e.Tasks, e.Views}
}

type listTrashArgs struct {
	Offset int `json:"offset,omitzero" jsonschema:"how many to skip: next_offset of the reply before, or left out for the first page"`
}

func (s *server) listTrash(ctx context.Context, in listTrashArgs) (any, error) {
	entries, err := s.svc.ListTrash(ctx)
	if err != nil {
		return nil, err
	}
	zone := s.now().Location()
	list, p, err := paged(entries, in.Offset, func(e todo.TrashEntry) trashResult { return trashed(e, zone) })
	if err != nil {
		return nil, err
	}
	return struct {
		page
		Trash []trashResult `json:"trash"`
	}{p, list}, nil
}

type restoreArgs struct {
	Items []trashItem `json:"items"`
}

func (s *server) restore(ctx context.Context, in restoreArgs) (any, error) {
	return each(ctx, "restored", in.Items, func(i trashItem) any { return i }, func(i trashItem) (any, error) {
		e, err := s.svc.Restore(ctx, i.ref())
		if err != nil {
			return nil, err
		}
		return trashResult{trashItem: i, Name: e.Name, Collection: e.CollectionName}, nil
	})
}

type deleteForGoodArgs struct {
	Items []trashItem `json:"items"`
	Code  string      `json:"code,omitzero" jsonschema:"the code the first call gave; leave it out of the first call"`
}

func (s *server) deleteForGood(ctx context.Context, in deleteForGoodArgs) (any, error) {
	entries, err := s.svc.ListTrash(ctx)
	if err != nil {
		return nil, err
	}
	var picked []todo.TrashEntry
	var missing []error
	for _, item := range in.Items {
		i := slices.IndexFunc(entries, func(e todo.TrashEntry) bool { return e.TrashRef == item.ref() })
		switch {
		case i < 0:
			missing = append(missing, fmt.Errorf("%s %d isn't in the Trash", item.Kind, item.ID))
		case !slices.ContainsFunc(picked, func(e todo.TrashEntry) bool { return e.TrashRef == item.ref() }):
			picked = append(picked, entries[i])
		}
	}
	if err := joined(missing); err != nil {
		return nil, fmt.Errorf("%w. Nothing was deleted", err)
	}
	return s.twoStep(ctx, "delete_for_good", in.Code, picked)
}

type emptyTrashArgs struct {
	Code string `json:"code,omitzero" jsonschema:"the code the first call gave; leave it out of the first call"`
}

func (s *server) emptyTrash(ctx context.Context, in emptyTrashArgs) (any, error) {
	entries, err := s.svc.ListTrash(ctx)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, errors.New("the Trash is empty already")
	}
	return s.twoStep(ctx, "empty_trash", in.Code, entries)
}

// A lossResult is the first step's reply: what would be lost.
type lossResult struct {
	WouldDelete map[todo.TrashKind]int `json:"would_delete_for_good"`
	// Tasks and Views count what goes with the collections, and Values
	// the tasks with a value in the columns.
	Tasks   int           `json:"tasks_in_collections,omitzero"`
	Views   int           `json:"views_in_collections,omitzero"`
	Values  int           `json:"column_values_in_tasks,omitzero"`
	Items   []trashResult `json:"items"`
	Unnamed int           `json:"items_not_listed,omitzero"`
	Code    string        `json:"code"`
	Next    string        `json:"next"`
}

// twoStep describes deleting entries for good, or does it when code is the
// one given for exactly these.
func (s *server) twoStep(ctx context.Context, tool, code string, entries []todo.TrashEntry) (any, error) {
	// What is lost, however often it is listed: not the days it has left,
	// which pass by themselves, nor the order it was named in.
	what := slices.Clone(entries)
	for i := range what {
		what[i].DaysLeft = 0
	}
	slices.SortFunc(what, func(a, b todo.TrashEntry) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
	})
	if code == "" {
		return s.loss(tool, entries, s.codes.ask(tool, what)), nil
	}
	if err := s.codes.take(code, tool, what); err != nil {
		return nil, err
	}
	// One by one, for emptying the Trash too: what was deleted since it
	// was described, even a moment ago, stays.
	item := func(e todo.TrashEntry) trashItem { return trashItem{e.Kind, e.ID} }
	return each(ctx, "deleted_for_good", entries, func(e todo.TrashEntry) any { return item(e) }, func(e todo.TrashEntry) (any, error) {
		return item(e), s.svc.DeleteForGood(ctx, e.TrashRef)
	})
}

func (s *server) loss(tool string, entries []todo.TrashEntry, code string) lossResult {
	r := lossResult{WouldDelete: map[todo.TrashKind]int{}, Code: code, Next: fmt.Sprintf(twoStepNext, tool)}
	zone := s.now().Location()
	for _, e := range entries {
		r.WouldDelete[e.Kind]++
		switch e.Kind {
		case todo.TrashCollection:
			r.Tasks += e.Tasks
			r.Views += e.Views
		case todo.TrashColumn:
			r.Values += e.Tasks
		}
		if len(r.Items) < maxItems {
			r.Items = append(r.Items, trashed(e, zone))
		} else {
			r.Unnamed++
		}
	}
	return r
}
