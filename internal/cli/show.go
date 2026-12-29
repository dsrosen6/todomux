package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/theme"
)

// A Terminal is one that the command line prints to.
type Terminal struct {
	// Width is how many cells a line has, or 0 when the terminal doesn't
	// say.
	Width int
	// Colors are those it can show.
	Colors colorprofile.Profile
	// Light asks whether its background is light. It is false when the
	// terminal doesn't say, which takes [answerTime] to find out, and nil
	// when it can't be asked.
	Light func() bool
}

// TerminalOf describes the terminal f is, given the process's environment,
// or returns nil when f isn't one.
func TerminalOf(f *os.File, environ []string) *Terminal {
	if !term.IsTerminal(f.Fd()) {
		return nil
	}
	width, _, err := term.GetSize(f.Fd())
	if err != nil {
		width = 0
	}
	return &Terminal{Width: width, Colors: colorprofile.Detect(f, environ), Light: lightBackground}
}

func newShowCmd(env Environment) *cobra.Command {
	var collection string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show [view]",
		Short: "Print a view, or a whole collection",
		Long: `Print what a view shows now, or every task of a collection with -c. With
neither, list the views there are. Nothing is changed, and no database is made
where there is none.

Names are matched in full, ignoring case. In a terminal, long values are cut
short and the last columns left out where they don't fit. Piped or redirected,
every column is printed. Every task always is, on one line, and --json gives
all of its text and values.`,
		Example: `  todomux show
  todomux show "Due this week"
  todomux show -c Work
  todomux show Today --json | jq '.tasks | length'`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			whole := cmd.Flags().Changed("collection")
			if whole && len(args) > 0 {
				return errors.New("show prints one thing at a time: name a view or a collection (-c), not both")
			}
			return withService(cmd, env, emptyMissing, func(svc todo.Service, l *loaded) error {
				if !whole && len(args) == 0 {
					return showList(cmd, env, svc, l.cfg.Theme(), asJSON)
				}
				var r todo.ViewResult
				var err error
				if whole {
					r, err = queryCollection(cmd.Context(), svc, collection, l.cfg.QueryOptions())
				} else {
					r, err = queryView(cmd.Context(), svc, args[0], l.cfg.QueryOptions())
				}
				switch {
				case err != nil:
					return err
				case asJSON:
					return writeJSON(cmd.OutOrStdout(), jsonResult(r, l.cfg.QueryOptions().Zone))
				case r.View.Type != todo.ViewNumber && len(r.Tasks) == 0:
					_, err := fmt.Fprintln(cmd.ErrOrStderr(), noTasks(r.Hidden))
					return err
				}
				p := newPrinter(env, l.cfg.Theme())
				p.result(r, l.cfg.Dates(), l.cfg.QueryOptions().Today(time.Now()))
				return p.writeTo(cmd.OutOrStdout())
			})
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 || cmd.Flags().Changed("collection") {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completionsInOrder(cmd, env, typed, viewNames)
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "print every task of this collection, rather than a view")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON, for scripts")
	completeCollections(cmd, env)
	return cmd
}

// queryView asks for what the view named name shows, ignoring case. An
// unknown name is an error listing the views there are, or saying that it
// is in the Trash.
func queryView(ctx context.Context, svc todo.Service, name string, opts todo.QueryOptions) (todo.ViewResult, error) {
	views, err := svc.ListViews(ctx)
	if err != nil {
		return todo.ViewResult{}, err
	}
	name = strings.TrimSpace(name)
	names := make([]string, len(views))
	for i, v := range views {
		if strings.EqualFold(v.Name, name) {
			return svc.QueryView(ctx, v.ID, opts)
		}
		names[i] = oneLine(v.Name)
	}
	if err := inTrash(ctx, svc, todo.TrashView, name); err != nil {
		return todo.ViewResult{}, err
	}
	if len(names) == 0 {
		return todo.ViewResult{}, fmt.Errorf("no view named %q: there are no views yet (run `todomux` to create one)", name)
	}
	return todo.ViewResult{}, fmt.Errorf("no view named %q; views: %s", name, strings.Join(names, ", "))
}

// inTrash returns an error saying so if a thing of the given kind named
// name, ignoring case, is in the Trash, by itself or with its collection. It
// is for a name that nothing else has.
func inTrash(ctx context.Context, svc todo.Service, kind todo.TrashKind, name string) error {
	trash, err := svc.ListTrash(ctx)
	if err != nil {
		return err
	}
	name, e, ok := todo.FindTrashed(trash, kind, name)
	switch {
	case !ok:
		return nil
	case e.Kind != kind:
		return fmt.Errorf("%s %q is in collection %q, which is in the Trash and can be restored from there", kind, name, e.Name)
	}
	return fmt.Errorf("%s %q is in the Trash and can be restored from there", kind, name)
}

// queryCollection asks for every task of the collection named name.
func queryCollection(ctx context.Context, svc todo.Service, name string, opts todo.QueryOptions) (todo.ViewResult, error) {
	cs, err := svc.ListCollections(ctx)
	if err != nil {
		return todo.ViewResult{}, err
	}
	c, err := findCollection(ctx, svc, cs, name)
	if err != nil {
		return todo.ViewResult{}, err
	}
	return svc.QueryCollection(ctx, c.ID, opts)
}

// noTasks says that there is nothing to print, given how many tasks the
// view's filter hid.
func noTasks(hidden int) string {
	if hidden == 0 {
		return "No tasks"
	}
	return fmt.Sprintf("No tasks (%d hidden by the filter)", hidden)
}

// A listed is a collection with its views, as `todomux show` lists them.
type listed struct {
	todo.Collection
	views []todo.View
}

// showList prints every collection with its views, both in the user's order.
func showList(cmd *cobra.Command, env Environment, svc todo.Service, colors theme.Choice, asJSON bool) error {
	cs, err := svc.ListCollections(cmd.Context())
	if err != nil {
		return err
	}
	views, err := svc.ListViews(cmd.Context())
	if err != nil {
		return err
	}
	list := make([]listed, len(cs))
	for i, c := range cs {
		list[i].Collection = c
		for _, v := range views {
			if v.Collection == c.ID {
				list[i].views = append(list[i].views, v)
			}
		}
	}
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), jsonList(list))
	}
	if len(list) == 0 {
		_, err := fmt.Fprintln(cmd.ErrOrStderr(), quoted("No collections yet: run `todomux` or `todomux add` to create one"))
		return err
	}
	p := newPrinter(env, colors)
	p.list(list)
	return p.writeTo(cmd.OutOrStdout())
}

// clean makes text of the user's safe to print: terminal control sequences
// and characters are taken out, line breaks and tabs becoming spaces.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n', r == '\r', r == '\t':
			return ' '
		case isControl(r):
			return -1
		}
		return r
	}, ansi.Strip(strings.ToValidUTF8(s, "\uFFFD")))
}

// isControl reports whether r is a control character, one of the C1 set
// included, which some terminals obey as they do an escape sequence.
func isControl(r rune) bool {
	return r < 0x20 || r >= 0x7f && r <= 0x9f
}

// completionTime is how long completing a name may take. A shell waits for
// it, so an unreachable server mustn't hold it up.
const completionTime = 2 * time.Second

// completeCollections has the shell complete the names of collections after
// cmd's -c.
func completeCollections(cmd *cobra.Command, env Environment) {
	err := cmd.RegisterFlagCompletionFunc("collection", func(cmd *cobra.Command, _ []string, typed string) ([]string, cobra.ShellCompDirective) {
		return completionsInOrder(cmd, env, typed, collectionNames)
	})
	if err != nil {
		panic(err) // cmd has no such flag
	}
}

func viewNames(ctx context.Context, svc todo.Service) ([]string, error) {
	views, err := svc.ListViews(ctx)
	names := make([]string, len(views))
	for i, v := range views {
		names[i] = v.Name
	}
	return names, err
}

func canvasNames(ctx context.Context, svc todo.Service) ([]string, error) {
	cs, err := svc.ListCanvases(ctx)
	names := make([]string, len(cs))
	for i, c := range cs {
		names[i] = c.Name
	}
	return names, err
}

func collectionNames(ctx context.Context, svc todo.Service) ([]string, error) {
	cs, err := svc.ListCollections(ctx)
	names := make([]string, len(cs))
	for i, c := range cs {
		names[i] = c.Name
	}
	return names, err
}

// completionsInOrder is completions for names in an order of the user's own:
// shells sort them otherwise.
func completionsInOrder(cmd *cobra.Command, env Environment, typed string, list func(context.Context, todo.Service) ([]string, error)) ([]string, cobra.ShellCompDirective) {
	names, directive := completions(cmd, env, typed, list)
	return names, directive | cobra.ShellCompDirectiveKeepOrder
}

// completions offers the names list gives that start with what is typed,
// ignoring case. It offers nothing when they can't be had, and makes no
// database just to look in it.
func completions(cmd *cobra.Command, env Environment, typed string, list func(context.Context, todo.Service) ([]string, error)) ([]string, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTime)
	defer cancel()
	l, err := load(env, cmd)
	if err != nil {
		return nil, directive
	}
	var names []string
	err = l.withService(ctx, refuseMissing, func(svc todo.Service, _ *loaded) error {
		names, err = list(ctx, svc)
		return err
	})
	if err != nil {
		return nil, directive
	}
	return slices.DeleteFunc(names, func(name string) bool {
		// Shells read a name a line, up to a tab.
		return clean(name) != name || !strings.HasPrefix(strings.ToLower(name), strings.ToLower(typed))
	}), directive
}
