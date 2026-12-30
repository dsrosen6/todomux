package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/mcpserver"
	"github.com/dsrosen6/todomux/internal/todo"
)

// A newTask is what `todomux add` is given for the task to add.
type newTask struct {
	title string
	// sets are the --set flags, each "Column=value".
	sets []string
	opts todo.QueryOptions
}

// addTo adds n to the collection named name, making Inbox first if there is
// none yet and n has no mistake in it.
func (n newTask) addTo(ctx context.Context, svc todo.Service, name string) error {
	d, err := destinationOf(ctx, svc, name)
	if err != nil {
		return err
	}
	if _, _, err := n.task(d.Collection, d.custom); err != nil {
		return err
	}
	if d, err = d.made(ctx, svc, name); err != nil {
		return err
	}
	t, noBody, err := n.task(d.Collection, d.custom)
	if err != nil {
		return err
	}
	added, err := n.create(ctx, svc, d.Collection, t, noBody)
	if added && err != nil {
		return fmt.Errorf("the task was added, but %w", err)
	}
	return err
}

// create adds t to c. noBody is as [newTask.task] returns it. added says that
// the task was added, even if there is an error, which then says what is
// wrong with it.
func (n newTask) create(ctx context.Context, svc todo.Service, c todo.Collection, t todo.Task, noBody bool) (added bool, err error) {
	made, err := svc.CreateTask(ctx, t, n.opts)
	if err != nil {
		return false, err
	}
	// CreateTask takes an empty body for one that wasn't given, and starts
	// it as the collection's default.
	if noBody && made.Body != "" {
		if _, err := svc.UpdateTask(ctx, made.ID, todo.TaskPatch{Body: new("")}, n.opts); err != nil {
			return true, fmt.Errorf("%q may still have the text new tasks start with: %w", oneLine(c.Body().Name), err)
		}
	}
	return true, nil
}

// checkTitle fails for a title with nothing in it to show.
func checkTitle(title string) error {
	if strings.TrimSpace(clean(title)) == "" {
		return errors.New("task title is empty")
	}
	return nil
}

// task returns n as a task of c, whose custom columns are custom. noBody says
// that its body is to be empty, whatever new tasks start with. Every mistake is
// reported in one error, on one line.
func (n newTask) task(c todo.Collection, custom []todo.Column) (t todo.Task, noBody bool, err error) {
	t = todo.Task{CollectionID: c.ID, Title: n.title, Values: map[todo.ColumnID]todo.Value{}}
	var mistakes []string
	wrong := func(err error) { mistakes = append(mistakes, clean(err.Error())) }
	if err := checkTitle(n.title); err != nil {
		wrong(err)
	}
	now := time.Now()
	if n.opts.Zone != nil {
		now = now.In(n.opts.Zone)
	}
	given := map[todo.ColumnID]int{}
	for _, set := range n.sets {
		col, text, ok := cutSet(set, allColumns(c, custom))
		if !ok {
			name, _, hasValue := strings.Cut(set, "=")
			err := fmt.Errorf(`--set takes a column's name, "=" and a value, not %q`, set)
			if hasValue {
				_, err = mcpserver.ColumnNamed(name, c, settable(c, custom))
			}
			wrong(err)
			continue
		}
		given[col.ID]++
		switch {
		case col.ID == todo.TitleColumnID:
			wrong(fmt.Errorf("column %q can't be set with --set: it is the title that the command is given", col.Name))
		case todo.IsStamp(col.ID):
			wrong(fmt.Errorf("column %q can't be set: todomux keeps it", col.Name))
		case col.Type != todo.TypeMultiSelect && given[col.ID] > 1:
			if given[col.ID] == 2 {
				wrong(fmt.Errorf("column %q is given twice", col.Name))
			}
		case col.ID == todo.BodyColumnID:
			t.Body, noBody = text, text == ""
		case col.Type == todo.TypeMultiSelect:
			chosen, errs := readLabels(col, text)
			for _, err := range errs {
				wrong(err)
			}
			before, _ := t.Values[col.ID].(todo.MultiSelect)
			t.Values[col.ID] = append(before, chosen...)
		default:
			v, err := readSet(col, text, now, n.opts.WeekStart)
			if err != nil {
				wrong(err)
			}
			t.Values[col.ID] = v
		}
	}
	if len(mistakes) > 0 {
		return todo.Task{}, false, errors.New(strings.Join(mistakes, "; "))
	}
	return t, noBody, nil
}

// readSet reads text for col, a custom column other than a Multi-select.
func readSet(col todo.Column, text string, now time.Time, weekStart time.Weekday) (todo.Value, error) {
	var given any = text
	if col.Type == todo.TypeCheckbox {
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "true":
			given = true
		case "false":
			given = false
		}
	}
	v, err := mcpserver.ReadValue(col, given, now, weekStart)
	// The service refuses these too, but only once nothing else is wrong.
	if n, ok := v.(todo.Number); ok && (math.IsNaN(float64(n)) || math.IsInf(float64(n), 0)) {
		return nil, fmt.Errorf("column %q takes a number such as 2.5, not %q", col.Name, text)
	}
	return v, err
}

// readLabels reads text for col, a Multi-select: one label, which may have
// commas in it, or several with commas between them.
func readLabels(col todo.Column, text string) (todo.MultiSelect, []error) {
	labels := []string{text}
	if !slices.ContainsFunc(col.Options, func(o todo.Option) bool { return strings.EqualFold(o.Label, strings.TrimSpace(text)) }) {
		labels = strings.Split(text, ",")
	}
	var chosen todo.MultiSelect
	var errs []error
	for _, l := range labels {
		v, err := mcpserver.ReadValue(col, l, time.Time{}, 0)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		one, _ := v.(todo.MultiSelect) // nil for a blank label
		chosen = append(chosen, one...)
	}
	return chosen, errs
}

// cutSet cuts set, "Column=value", into the one of cols it names, ignoring
// case, and the value. A name may have a "=" in it: the longest that fits
// is meant.
func cutSet(set string, cols []todo.Column) (col todo.Column, value string, ok bool) {
	for i := len(set) - 1; i >= 0; i-- {
		if set[i] != '=' {
			continue
		}
		name := strings.TrimSpace(set[:i])
		if j := slices.IndexFunc(cols, func(c todo.Column) bool { return strings.EqualFold(c.Name, name) }); j >= 0 {
			return cols[j], set[i+1:], true
		}
	}
	return todo.Column{}, "", false
}

// allColumns are c's columns, whose custom ones are custom, with those that
// can't be set.
func allColumns(c todo.Collection, custom []todo.Column) []todo.Column {
	return slices.Concat(custom, c.BuiltIns())
}

// settable are the columns of c that --set takes.
func settable(c todo.Collection, custom []todo.Column) []todo.Column {
	return append(slices.Clone(custom), c.Body())
}

// completeSets has the shell complete the names of columns after --set, and
// after the "=" the labels of a Select, Multi-select or Status column, in
// the collection chosen with -c or the only one.
func completeSets(cmd *cobra.Command, env Environment) {
	err := cmd.RegisterFlagCompletionFunc("set", func(cmd *cobra.Command, _ []string, typed string) ([]string, cobra.ShellCompDirective) {
		collection, _ := cmd.Flags().GetString("collection")
		var names []string
		offers, directive := completionsInOrder(cmd, env, typed, func(ctx context.Context, svc todo.Service) ([]string, error) {
			cs, err := svc.ListCollections(ctx)
			if err != nil {
				return nil, err
			}
			c, err := pickCollection(ctx, svc, cs, collection)
			if err != nil {
				return nil, err
			}
			custom, err := svc.ListColumns(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			for _, col := range settable(c, custom) {
				if name := col.Name + "="; hasPrefixFold(name, typed) && len(name) > len(typed) {
					names = append(names, name)
				}
			}
			return append(slices.Clone(names), labelsAfter(typed, allColumns(c, custom))...), nil
		})
		if len(names) > 0 {
			directive |= cobra.ShellCompDirectiveNoSpace // the value comes next
		}
		return offers, directive
	})
	if err != nil {
		panic(err) // cmd has no such flag
	}
}

// labelsAfter completes typed, a column's name, "=" and the start of a
// label, with the labels of that column. What comes before the label stays
// as it was typed, as bash drops an offer that differs from it.
func labelsAfter(typed string, cols []todo.Column) []string {
	col, value, ok := cutSet(typed, cols)
	if !ok {
		return nil
	}
	options := col.Options
	if col.Type == todo.TypeStatus {
		options = col.Statuses()
	}
	before := strings.TrimSuffix(typed, value)
	var out []string
	for _, o := range options {
		if hasPrefixFold(o.Label, value) {
			out = append(out, before+o.Label)
		}
	}
	comma := strings.LastIndex(value, ",")
	if col.Type != todo.TypeMultiSelect || comma < 0 {
		return out
	}
	before, value = before+value[:comma+1], value[comma+1:]
	for _, o := range options {
		// In a list, a label with a comma in it would be read as two.
		if hasPrefixFold(o.Label, value) && !strings.Contains(o.Label, ",") {
			out = append(out, before+o.Label)
		}
	}
	return out
}

func hasPrefixFold(s, prefix string) bool {
	return strings.HasPrefix(strings.ToLower(s), strings.ToLower(prefix))
}
