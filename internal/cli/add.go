package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/todo"
)

var errNoCollections = errors.New("no collections yet: run `todomux` to create one")

func newAddCmd(env Environment) *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:   "add <title>",
		Short: "Add a task to a collection",
		Long: `Add a task to a collection without opening the app.

-c is optional when exactly one collection exists. Collection names are
matched ignoring case.`,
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
			return withService(cmd, env, func(svc todo.Service, l *loaded) error {
				cs, err := svc.ListCollections(cmd.Context())
				if err != nil {
					return err
				}
				c, err := pickCollection(cs, collection)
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

// pickCollection finds the collection named name, ignoring case. An empty
// name picks the only collection.
func pickCollection(cs []todo.Collection, name string) (todo.Collection, error) {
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
	return findCollection(cs, name)
}

// findCollection returns the collection named name, ignoring case. An
// unknown name is an error listing the collections there are.
func findCollection(cs []todo.Collection, name string) (todo.Collection, error) {
	if len(cs) == 0 {
		return todo.Collection{}, errNoCollections
	}
	name = strings.TrimSpace(name)
	for _, c := range cs {
		if strings.EqualFold(c.Name, name) {
			return c, nil
		}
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
