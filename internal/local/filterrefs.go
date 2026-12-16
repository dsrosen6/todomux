package local

import (
	"context"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Keeping views in step with column changes. A filter condition, sort,
// column entry or Number column refers to one member of an aligned column
// and stands for all of it, and Select operands are option labels, so:
//   - deleting a column points its references at another member of the
//     same aligned column, and drops them when it was the last member;
//   - renaming an option renames the label in conditions on its aligned
//     column, and deleting one removes the label (dropping a condition
//     left with none), unless another member still has the old label.
//
// Renaming a column needs nothing: references are by ID.

// rewriteFilter applies fn to every condition of f, nested groups
// included. fn returns the condition to keep, or false to drop it.
// changed reports whether anything changed.
func rewriteFilter(f todo.Filter, fn func(todo.Condition) (todo.Condition, bool)) (out todo.Filter, changed bool) {
	out = todo.Filter{Join: f.Join}
	for _, c := range f.Conditions {
		if c.Group != nil {
			g, ch := rewriteFilter(*c.Group, fn)
			changed = changed || ch
			c.Group = &g
			out.Conditions = append(out.Conditions, c)
			continue
		}
		nc, keep := fn(c)
		if !keep {
			changed = true
			continue
		}
		changed = changed || !conditionEqual(nc, c)
		out.Conditions = append(out.Conditions, nc)
	}
	return out, changed
}

func conditionEqual(a, b todo.Condition) bool {
	return a.Column == b.Column && a.Op == b.Op && a.Text == b.Text && a.Number == b.Number &&
		a.Date == b.Date && slices.Equal(a.Labels, b.Labels) && a.Group == b.Group
}

// alignedWith returns, among the aligned columns of v's sources, the one
// that has the column with the given ID as a member.
func alignedWith(ctx context.Context, tx Store, v todo.View, id todo.ColumnID) (todo.ViewColumn, bool, error) {
	columns, err := tx.ListColumns(ctx, v.Sources)
	if err != nil {
		return todo.ViewColumn{}, false, err
	}
	for _, vc := range align(v.Sources, columns) {
		if slices.ContainsFunc(vc.Members, func(m todo.Column) bool { return m.ID == id }) {
			return vc, true, nil
		}
	}
	return todo.ViewColumn{}, false, nil
}

// unrefColumn updates every view that refers to column c, which is about
// to be deleted: in its filter, sorts, column entries and Number column.
// Each reference moves to another member of c's aligned column in that
// view, or goes when c is the last member (a Number column becomes 0). It
// must run before the delete, and returns the views it changed.
func unrefColumn(ctx context.Context, tx Store, c todo.Column) ([]todo.ViewID, error) {
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for _, v := range views {
		if !refersTo(v, c.ID) {
			continue
		}
		vc, _, err := alignedWith(ctx, tx, v, c.ID)
		if err != nil {
			return nil, err
		}
		var other todo.ColumnID
		if i := slices.IndexFunc(vc.Members, func(m todo.Column) bool { return m.ID != c.ID }); i >= 0 {
			other = vc.Members[i].ID
		}
		v = repoint(v, c.ID, other)
		if err := tx.UpdateView(ctx, v); err != nil {
			return nil, err
		}
		changed = append(changed, v.ID)
	}
	return changed, nil
}

// retypeRefs updates every view drawing on column c, whose type is about
// to change, leaving the aligned column it was a member of: its filter
// conditions, sorts and Number column move to another member of that
// aligned column, or go when c was the only one, as [unrefColumn] does.
// Column entries keep both where they were: when the aligned column had
// an entry, c gets one right after it, and an entry that was c's own
// stays for the members that remain. It must run before the change, and
// returns the views it changed.
func retypeRefs(ctx context.Context, tx Store, c todo.Column) ([]todo.ViewID, error) {
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for _, v := range views {
		if !slices.Contains(v.Sources, c.CollectionID) {
			continue
		}
		vc, _, err := alignedWith(ctx, tx, v, c.ID)
		if err != nil {
			return nil, err
		}
		var other todo.ColumnID
		if i := slices.IndexFunc(vc.Members, func(m todo.Column) bool { return m.ID != c.ID }); i >= 0 {
			other = vc.Members[i].ID
		}
		entries, moved := splitEntry(v.Columns, vc, c.ID, other)
		if !moved && !refersTo(todo.View{Filter: v.Filter, Sorts: v.Sorts, Number: v.Number}, c.ID) {
			continue
		}
		v = repoint(v, c.ID, other)
		v.Columns = entries
		if err := tx.UpdateView(ctx, v); err != nil {
			return nil, err
		}
		changed = append(changed, v.ID)
	}
	return changed, nil
}

// splitEntry returns entries with column id taken out of aligned column
// vc, keeping its place: where vc's first entry was, there is now one for
// the remaining member other and then one for id, both hidden if it was.
// Later entries for either go. With no other member, or no entry for vc,
// entries are returned as they are. changed reports whether they changed.
func splitEntry(entries []todo.ColumnEntry, vc todo.ViewColumn, id, other todo.ColumnID) (out []todo.ColumnEntry, changed bool) {
	p := slices.IndexFunc(entries, func(e todo.ColumnEntry) bool {
		return slices.ContainsFunc(vc.Members, func(m todo.Column) bool { return m.ID == e.Column })
	})
	if other == 0 || p < 0 {
		return entries, false
	}
	first := entries[p]
	if first.Column == id {
		first.Column = other
	}
	out = append(slices.Clone(entries[:p]), first, todo.ColumnEntry{Column: id, Hidden: first.Hidden})
	for _, e := range entries[p+1:] {
		if e.Column != id && e.Column != first.Column {
			out = append(out, e)
		}
	}
	return out, !slices.Equal(out, entries)
}

// refersTo reports whether v's filter, sorts, column entries or Number
// column refer to the column with the given ID.
func refersTo(v todo.View, id todo.ColumnID) bool {
	_, inFilter := rewriteFilter(v.Filter, func(c todo.Condition) (todo.Condition, bool) {
		return c, c.Column != id
	})
	return inFilter || v.Number.Column == id ||
		slices.ContainsFunc(v.Sorts, func(s todo.Sort) bool { return s.Column == id }) ||
		slices.ContainsFunc(v.Columns, func(e todo.ColumnEntry) bool { return e.Column == id })
}

// repoint returns v with every reference to column from moved to column
// to, or dropped when to is 0. A sort or column entry that then repeats an
// earlier one for the same column goes, as the earlier one already
// decides.
func repoint(v todo.View, from, to todo.ColumnID) todo.View {
	v.Filter, _ = rewriteFilter(v.Filter, func(c todo.Condition) (todo.Condition, bool) {
		if c.Column != from {
			return c, true
		}
		c.Column = to
		return c, to != 0
	})
	if v.Number.Column == from {
		v.Number.Column = to
	}
	var sorts []todo.Sort
	for _, s := range v.Sorts {
		if s.Column == from {
			s.Column = to
		}
		if s.Column != 0 && !slices.ContainsFunc(sorts, func(o todo.Sort) bool { return o.Column == s.Column }) {
			sorts = append(sorts, s)
		}
	}
	v.Sorts = sorts
	var entries []todo.ColumnEntry
	for _, e := range v.Columns {
		if e.Column == from {
			e.Column = to
		}
		if e.Column != 0 && !slices.ContainsFunc(entries, func(o todo.ColumnEntry) bool { return o.Column == e.Column }) {
			entries = append(entries, e)
		}
	}
	v.Columns = entries
	return v
}

// relabel updates the filters of every view drawing on column c, whose
// options were old and are now c.Options (c is already saved): conditions
// on c's aligned column follow renamed labels and lose deleted ones,
// unless another member of the aligned column still has the old label.
// A condition left with no labels is dropped. It returns the views it
// changed.
func relabel(ctx context.Context, tx Store, old []todo.Option, c todo.Column) ([]todo.ViewID, error) {
	renamed := map[string]string{} // old label → new label, "" when deleted
	for _, o := range old {
		n, ok := c.Option(o.ID)
		switch {
		case !ok:
			renamed[o.Label] = ""
		case n.Label != o.Label:
			renamed[o.Label] = n.Label
		}
	}
	if len(renamed) == 0 {
		return nil, nil
	}
	views, err := tx.ListViews(ctx)
	if err != nil {
		return nil, err
	}
	var changed []todo.ViewID
	for _, v := range views {
		if v.Filter.IsZero() || !slices.Contains(v.Sources, c.CollectionID) {
			continue
		}
		vc, ok, err := alignedWith(ctx, tx, v, c.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		// Labels another member still has stay as they are.
		live := map[string]string{}
		for from, to := range renamed {
			if !otherHasLabel(vc, c.ID, from) {
				live[from] = to
			}
		}
		f, ch := rewriteFilter(v.Filter, func(cond todo.Condition) (todo.Condition, bool) {
			if len(cond.Labels) == 0 || !slices.ContainsFunc(vc.Members, func(m todo.Column) bool { return m.ID == cond.Column }) {
				return cond, true
			}
			var labels []string
			for _, l := range cond.Labels {
				l = relabelOne(live, l)
				if l != "" && !slices.ContainsFunc(labels, func(k string) bool { return strings.EqualFold(k, l) }) {
					labels = append(labels, l)
				}
			}
			cond.Labels = labels
			return cond, len(labels) > 0
		})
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

// otherHasLabel reports whether a member of vc other than the column with
// the given ID has an option labelled label, ignoring case.
func otherHasLabel(vc todo.ViewColumn, id todo.ColumnID, label string) bool {
	return slices.ContainsFunc(vc.Members, func(m todo.Column) bool {
		return m.ID != id && slices.ContainsFunc(m.Options, func(o todo.Option) bool { return strings.EqualFold(o.Label, label) })
	})
}
