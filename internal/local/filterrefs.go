package local

import (
	"context"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Keeping views in step with column changes. Filter conditions, sorts,
// column entries, Number columns and checks refer to columns by ID, and
// Select and Status operands are labels, so:
//   - deleting a column leaves every reference to it in place, out of
//     sight, to work again when it is restored (see trash.go);
//   - changing a column's type drops the references that depend on its
//     type (all but column entries and the pin), and the entries' wrap
//     when the new type doesn't wrap;
//   - renaming an option, status or category renames the label in
//     conditions on its column, and deleting one removes the label
//     (dropping a condition left with none); deleting a status or
//     category also clears a check of it.
//
// Renaming a column needs nothing: references are by ID.

// retyped updates every view of c's collection that refers to column c,
// whose type is changing, dropping its references with
// [todo.View.DropRefs], all but the column's entry and a pin on it. It
// returns the views it changed, as the others here do: leaving out those
// in the Trash, which it changes too.
func retyped(ctx context.Context, tx Store, c todo.Column) ([]todo.ViewID, error) {
	return eachView(ctx, tx, c.CollectionID, func(v todo.View) (todo.View, bool) {
		nv, n := v.DropRefs(func(id todo.ColumnID) bool { return id == c.ID })
		if slices.ContainsFunc(v.Columns, func(e todo.ColumnEntry) bool { return e.Column == c.ID }) {
			n--
		}
		if v.Pin == c.ID {
			n--
		}
		nv.Columns, nv.Pin = v.Columns, v.Pin
		return nv, n > 0
	})
}

// eachView saves what fn makes of each view of a collection, those in the
// Trash included, unless fn reports that it changed nothing. It returns
// the views changed, leaving out those in the Trash.
func eachView(ctx context.Context, tx Store, id todo.CollectionID, fn func(todo.View) (todo.View, bool)) ([]todo.ViewID, error) {
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	trashed, err := tx.ListTrashedViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for i, v := range slices.Concat(views, trashed) {
		if v.Collection != id {
			continue
		}
		nv, ch := fn(v)
		if !ch {
			continue
		}
		if err := tx.UpdateView(ctx, nv); err != nil {
			return nil, err
		}
		if i < len(views) {
			changed = append(changed, v.ID)
		}
	}
	return changed, nil
}

// unwrap turns wrapping off for column c in every view of c's
// collection, when c's type (as now saved) doesn't wrap. It returns the
// views it changed.
func unwrap(ctx context.Context, tx Store, c todo.Column) ([]todo.ViewID, error) {
	if c.Type.Wraps() {
		return nil, nil
	}
	return eachView(ctx, tx, c.CollectionID, func(v todo.View) (todo.View, bool) {
		return v.WithWrap(c.ID, todo.WrapOff), v.Wrap(c.ID) != todo.WrapOff
	})
}

// relabel updates every view of c's collection whose column was old and
// is now c (c is already saved). Conditions on c follow renamed options,
// statuses and categories, and lose deleted ones; a condition left with
// no labels is dropped. A check of a status or category c no longer has
// becomes none. It returns the views it changed.
func relabel(ctx context.Context, tx Store, old, c todo.Column) ([]todo.ViewID, error) {
	// Option and status renames: old label → new label, "" when deleted.
	renamed := map[string]string{}
	for _, o := range slices.Concat(old.Options, old.Statuses()) {
		n, ok := c.Option(o.ID)
		switch {
		case !ok:
			renamed[o.Label] = ""
		case n.Label != o.Label:
			renamed[o.Label] = n.Label
		}
	}
	// Category renames, likewise.
	recategorised := map[string]string{}
	for _, k := range old.Categories {
		n, ok := c.Category(k.ID)
		switch {
		case !ok:
			recategorised[k.Name] = ""
		case n.Name != k.Name:
			recategorised[k.Name] = n.Name
		}
	}
	if len(renamed) == 0 && len(recategorised) == 0 {
		return nil, nil
	}
	return eachView(ctx, tx, c.CollectionID, func(v todo.View) (todo.View, bool) {
		f, ch := v.Filter.Rewrite(func(cond todo.Condition) (todo.Condition, bool) {
			if len(cond.Labels) == 0 || cond.Column != c.ID {
				return cond, true
			}
			names := renamed
			if cond.Op.Categorical() {
				names = recategorised
			}
			var labels []string
			for _, l := range cond.Labels {
				l = relabelOne(names, l)
				if l != "" && !slices.ContainsFunc(labels, func(k string) bool { return strings.EqualFold(k, l) }) {
					labels = append(labels, l)
				}
			}
			cond.Labels = labels
			return cond, len(labels) > 0
		})
		v.Filter = f
		if v.Check.Column == c.ID && !v.Check.Fits(c) {
			v.Check, ch = todo.Check{}, true
		}
		return v, ch
	})
}

// relabelOne returns label as renamed: its new label, "" when deleted, or
// itself when unchanged. Labels match ignoring case.
func relabelOne(renamed map[string]string, label string) string {
	for from, to := range renamed {
		if strings.EqualFold(from, label) {
			return to
		}
	}
	return label
}
