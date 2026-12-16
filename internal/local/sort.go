package local

import (
	"cmp"
	"slices"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// sortKey is one task's value for one sort key, reduced to something
// ordered: n compares first, then s. Each column type fills in what its
// order needs (see keyOf). ok is false for an empty value, which sorts
// last in both directions.
type sortKey struct {
	n  float64
	s  string
	ok bool
}

// sortTasks orders tasks by the view's sorts, in place. Each key breaks
// ties for the one before; tasks that tie on every key fall back to
// creation order (ID). A sort by a column the view doesn't have, or by a
// Multi-select column, ties every task.
func sortTasks(sorts []todo.Sort, columns []todo.ViewColumn, tasks []todo.Task) {
	type keyed struct {
		desc bool
		of   func(todo.Task) sortKey
	}
	var keys []keyed
	for _, s := range sorts {
		if of, ok := keyFunc(columns, s.Column); ok {
			keys = append(keys, keyed{desc: s.Desc, of: of})
		}
	}
	if len(keys) == 0 {
		return
	}

	// Work out each task's keys once, not once per comparison.
	values := make(map[todo.TaskID][]sortKey, len(tasks))
	for _, t := range tasks {
		ks := make([]sortKey, len(keys))
		for i, k := range keys {
			ks[i] = k.of(t)
		}
		values[t.ID] = ks
	}
	slices.SortFunc(tasks, func(a, b todo.Task) int {
		ka, kb := values[a.ID], values[b.ID]
		for i, k := range keys {
			if c := compareKeys(ka[i], kb[i], k.desc); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

// compareKeys orders two values of one sort key: empty last whatever the
// direction, otherwise ascending unless desc.
func compareKeys(a, b sortKey, desc bool) int {
	if !a.ok || !b.ok {
		// Of two empties neither goes first; otherwise the empty one is
		// last.
		return cmp.Compare(boolInt(!a.ok), boolInt(!b.ok))
	}
	c := cmp.Or(cmp.Compare(a.n, b.n), strings.Compare(a.s, b.s))
	if desc {
		return -c
	}
	return c
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// keyFunc returns how to read the sort key of the column id refers to
// (see [todo.FindColumn]) from a task. ok is false when the view has no
// such column, or it can't be sorted by.
func keyFunc(columns []todo.ViewColumn, id todo.ColumnID) (of func(todo.Task) sortKey, ok bool) {
	if id == todo.TitleColumnID {
		return func(t todo.Task) sortKey { return sortKey{s: fold(t.Title), ok: true} }, true
	}
	c, ok := todo.FindColumn(columns, id)
	if !ok || !c.Type.Sortable() {
		return nil, false
	}
	return func(t todo.Task) sortKey {
		v, _ := c.Value(t)
		return keyOf(c.Column, v)
	}, true
}

// keyOf reduces a value of column m to its sort key.
//
//   - Text: ignoring case.
//   - Number: numeric.
//   - Checkbox: unchecked first. An unchecked box is stored as no value,
//     but it isn't empty for sorting.
//   - Date: as text, so a date-only value comes before the timed values of
//     its day.
//   - Select: by the option's position in m's options. An option m no
//     longer has is empty.
//   - Status: by its category's position, then its position in the
//     category: its position in m's statuses in order.
func keyOf(m todo.Column, v todo.Value) sortKey {
	switch v := v.(type) {
	case todo.Text:
		return sortKey{s: fold(string(v)), ok: true}
	case todo.Number:
		return sortKey{n: float64(v), ok: true}
	case todo.Date:
		return sortKey{s: v.String(), ok: !v.IsZero()}
	case todo.Select:
		return position(m.Options, todo.OptionID(v))
	case todo.Status:
		return position(m.Statuses(), todo.OptionID(v))
	}
	if m.Type == todo.TypeCheckbox {
		checked, _ := v.(todo.Checkbox)
		return sortKey{n: float64(boolInt(bool(checked))), ok: true}
	}
	return sortKey{}
}

// position is the sort key of the option with the given ID among opts:
// its index, or empty when opts lack it.
func position(opts []todo.Option, id todo.OptionID) sortKey {
	i := slices.IndexFunc(opts, func(o todo.Option) bool { return o.ID == id })
	if i < 0 {
		return sortKey{}
	}
	return sortKey{n: float64(i), ok: true}
}

// fold returns s in a form where strings equal but for case compare
// equal, and others in a stable order. Upper then lower case folds more
// than lower case alone: final and medial sigma ("ς", "σ") both become
// "σ".
func fold(s string) string {
	return strings.ToLower(strings.ToUpper(s))
}
