package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/todo"
)

// fromStdin, as the title, has `todomux add` read titles from standard input.
const fromStdin = "-"

// addLines adds a task for each line of standard input to the collection
// named name, each with n's values. A mistake in those or in the name is
// reported before anything is read.
func addLines(cmd *cobra.Command, env Environment, svc todo.Service, name string, n newTask) error {
	ctx := cmd.Context()
	d, err := destinationOf(ctx, svc, name)
	if err != nil {
		return err
	}
	if _, _, err := n.task(d.Collection, d.custom); err != nil {
		return err
	}
	if env.StdinTerminal {
		fmt.Fprintln(cmd.ErrOrStderr(), "Reading one task per line until ctrl+d.")
	}
	text, err := readAll(ctx, env.Stdin)
	if err != nil {
		return err
	}
	lines := todo.TaskLines(text)
	if len(lines) == 0 {
		return errors.New("there are no titles on standard input: give one task per line")
	}
	if slices.ContainsFunc(lines, func(l todo.TaskLine) bool { return checkTitle(l.Title) == nil }) {
		if d, err = d.made(ctx, svc, name); err != nil {
			return err
		}
	}
	t, noBody, err := n.task(d.Collection, d.custom)
	if err != nil {
		return err
	}

	var added int
	var unsure, stopped bool
	var problems []string
	for _, l := range lines {
		problem := func(format string, args ...any) {
			problems = append(problems, fmt.Sprintf("line %d (%q) ", l.Number, clean(l.Title))+fmt.Sprintf(format, args...))
		}
		if stopped || ctx.Err() != nil {
			problem("wasn't added: todomux stopped before it")
			continue
		}
		if err := checkTitle(l.Title); err != nil {
			problem("wasn't added: %v", err)
			continue
		}
		task := t
		task.Title = l.Title
		if l.Done {
			task.Values = d.ticked(t.Values)
		}
		ok, err := n.create(ctx, svc, d.Collection, task, noBody)
		if ok {
			added++
		}
		if err == nil {
			continue
		}
		switch {
		case ok:
			problem("was added, but %v", err)
		case errors.Is(err, todo.ErrMaybeSaved) || ctx.Err() != nil:
			unsure = true
			problem("may have been added, so check before you add it again: %v", err)
		default:
			problem("wasn't added: %v", err)
		}
		// Without the server, the next would only wait to fail too.
		stopped = errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrRefused)
	}
	if len(problems) == 0 {
		return nil
	}
	summary := fmt.Sprintf("added %d of %d tasks", added, len(lines))
	if unsure {
		summary += ", and maybe one more"
	}
	return errors.New(summary + ":\n" + strings.Join(problems, "\n"))
}

// ticked returns values with those that make a task of d done, as ticking it
// does: none where d has no Done when.
func (d destination) ticked(values map[todo.ColumnID]todo.Value) map[todo.ColumnID]todo.Value {
	r := todo.ViewResult{View: todo.View{Collection: d.ID, Check: d.Check}, Collection: d.Collection}
	for _, c := range d.custom {
		r.Columns = append(r.Columns, todo.ViewColumn{Column: c})
	}
	// Of a task without values: the mark wins over any that were given.
	p, _ := r.ToggleCheck(todo.Task{})
	values = maps.Clone(values)
	maps.Copy(values, p.Set)
	return values
}

// readAll reads r to its end, or until ctx is done: nothing else interrupts
// waiting for someone to type.
func readAll(ctx context.Context, r io.Reader) (string, error) {
	if r == nil {
		return "", nil
	}
	type read struct {
		text []byte
		err  error
	}
	done := make(chan read, 1)
	go func() {
		b, err := io.ReadAll(r)
		done <- read{b, err}
	}()
	select {
	case <-ctx.Done():
		return "", errors.New("stopped: no task was added")
	case got := <-done:
		if got.err != nil {
			return "", fmt.Errorf("reading standard input: %w", got.err)
		}
		// Some Windows programs start a file with a byte order mark.
		return strings.TrimPrefix(string(got.text), "\ufeff"), nil
	}
}
