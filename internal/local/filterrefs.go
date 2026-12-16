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
//   - deleting a column drops every reference to it;
//   - changing a column's type drops the references that depend on its
//     type (all but column entries and the pin), and the entries' wrap
//     when the new type doesn't wrap;
//   - renaming an option, status or category renames the label in
//     conditions on its column, and deleting one removes the label
//     (dropping a condition left with none); deleting a status or
//     category also clears a check of it.
//
// Renaming a column needs nothing: references are by ID.

// unref updates every view of c's collection that refers to column c,
// dropping its references with [todo.View.DropRefs]. With keepEntry, the
// column's entry and a pin on it stay. It returns the views it changed.
func unref(ctx context.Context, tx Store, c todo.Column, keepEntry bool) ([]todo.ViewID, error) {
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for _, v := range views {
		if v.Collection != c.CollectionID {
			continue
		}
		nv, n := v.DropRefs(func(id todo.ColumnID) bool { return id == c.ID })
		if keepEntry {
			if slices.ContainsFunc(v.Columns, func(e todo.ColumnEntry) bool { return e.Column == c.ID }) {
				n--
			}
			if v.Pin == c.ID {
				n--
			}
			nv.Columns, nv.Pin = v.Columns, v.Pin
		}
		if n == 0 {
			continue
		}
		if err := tx.UpdateView(ctx, nv); err != nil {
			return nil, err
		}
		changed = append(changed, v.ID)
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
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for _, v := range views {
		if v.Collection != c.CollectionID || v.Wrap(c.ID) == todo.WrapOff {
			continue
		}
		if err := tx.UpdateView(ctx, v.WithWrap(c.ID, todo.WrapOff)); err != nil {
			return nil, err
		}
		changed = append(changed, v.ID)
	}
	return changed, nil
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
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for _, v := range views {
		if v.Collection != c.CollectionID {
			continue
		}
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
		if v.Check.Column == c.ID && !v.Check.Fits(c) {
			v.Check, ch = todo.Check{}, true
		}
		if !ch {
			continue
		}
		v.Filter = f
		if err := tx.UpdateView(ctx, v); err != nil {
			return nil, err
		}
		changed = append(changed, v.ID)
	}
	return changed, nil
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
