package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/todo"
)

var (
	errNoCollections = errors.New("no collections yet: run `todomux` or `todomux add` to create one")
	// errOnlyInbox is for an add that names another collection.
	errOnlyInbox = errors.New("no collections yet: `todomux add` without -c creates one called " + todo.FirstCollection)
)

func newAddCmd(env Environment) *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:   "add <title>",
		Short: "Add a task to a collection",
		Long: `Add a task to a collection without opening the app.

-c is optional when at most one collection exists. Collection names are
matched ignoring case.

When there are no collections yet, the first task makes one called Inbox,
with the view and canvas that opening the app for the first time makes. A
database chosen with --db or the "db" setting must exist already.`,
		Args: func(_ *cobra.Command, args []string) error {
			switch len(args) {
			case 1:
				return nil
			case 0:
				return errors.New("give the task's title, as in `todomux add \"Buy milk\"`")
			}
			return fmt.Errorf("give the task's title as one argument, in quotes, as in `todomux add \"Buy milk\"`: got %d", len(args))
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return withService(cmd, env, createMissing, func(svc todo.Service, l *loaded) error {
				c, err := collectionToAddTo(cmd.Context(), svc, collection, args[0])
				if err != nil {
					return err
				}
				_, err = svc.CreateTask(cmd.Context(), todo.Task{CollectionID: c.ID, Title: args[0]}, l.cfg.QueryOptions())
				return err
			})
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "collection to add the task to")
	completeCollections(cmd, env)
	return cmd
}

// collectionToAddTo finds the collection named name for a task titled title
// (see [pickCollection]). When there are no collections, and name is empty
// or Inbox, it first makes what the app's first launch does.
func collectionToAddTo(ctx context.Context, svc todo.Service, name, title string) (todo.Collection, error) {
	cs, err := svc.ListCollections(ctx)
	if err != nil {
		return todo.Collection{}, err
	}
	if len(cs) == 0 {
		if n := strings.TrimSpace(name); n != "" && !strings.EqualFold(n, todo.FirstCollection) {
			if err := inTrash(ctx, svc, todo.TrashCollection, n); err != nil {
				return todo.Collection{}, err
			}
			return todo.Collection{}, errOnlyInbox
		}
		// The service refuses such a title too, but only after all this
		// has been made.
		if strings.TrimSpace(clean(title)) == "" {
			return todo.Collection{}, errors.New("task title is empty")
		}
		if err := firstStart(ctx, svc); err != nil {
			return todo.Collection{}, err
		}
		if cs, err = svc.ListCollections(ctx); err != nil {
			return todo.Collection{}, err
		}
	}
	return pickCollection(ctx, svc, cs, name)
}

// firstStart makes what the app's first launch does where there are no
// collections. Canvases can be left from collections now in the Trash:
// they stay as they are, their widgets waiting for their views' return,
// and only Inbox and its view are made.
func firstStart(ctx context.Context, svc todo.Service) error {
	canvases, err := svc.ListCanvases(ctx)
	if err != nil {
		return err
	}
	if len(canvases) > 0 {
		_, err = todo.CreateInbox(ctx, svc)
	} else {
		_, err = todo.CreateFirstCanvas(ctx, svc)
	}
	return err
}

// pickCollection finds the collection named name, ignoring case. An empty
// name picks the only collection.
func pickCollection(ctx context.Context, svc todo.Service, cs []todo.Collection, name string) (todo.Collection, error) {
	if len(cs) == 0 {
		return todo.Collection{}, errNoCollections
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if len(cs) == 1 {
			return cs[0], nil
		}
		return todo.Collection{}, fmt.Errorf("several collections exist, choose one with -c: %s", names(cs))
	}
	return findCollection(ctx, svc, cs, name)
}

// findCollection returns the collection named name, ignoring case. An
// unknown name is an error listing the collections there are, or saying
// that it is in the Trash.
func findCollection(ctx context.Context, svc todo.Service, cs []todo.Collection, name string) (todo.Collection, error) {
	name = strings.TrimSpace(name)
	for _, c := range cs {
		if strings.EqualFold(c.Name, name) {
			return c, nil
		}
	}
	if err := inTrash(ctx, svc, todo.TrashCollection, name); err != nil {
		return todo.Collection{}, err
	}
	if len(cs) == 0 {
		return todo.Collection{}, errNoCollections
	}
	return todo.Collection{}, fmt.Errorf("no collection named %q; collections: %s", name, names(cs))
}

func names(cs []todo.Collection) string {
	ns := make([]string, len(cs))
	for i, c := range cs {
		ns[i] = oneLine(c.Name)
	}
	return strings.Join(ns, ", ")
}
