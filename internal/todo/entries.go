package todo

import (
	"fmt"
	"slices"
)

// A ColumnEntry is one column's place in a view: the order of a view's
// entries is the order of its columns, Hidden hides one from a Table,
// Width sizes it and Wrap wraps its values. Entries are keyed by column
// ID, so renaming a column keeps its place. Custom columns and the body,
// Created and Updated have entries. A custom column with no entry is
// shown; the body, Created or Updated with no entry is hidden. Title is
// always shown, first: its entry, if any, carries only a Width and a
// Wrap, and its place in the list means nothing.
type ColumnEntry struct {
	Column ColumnID `json:"column"`
	Hidden bool     `json:"hidden,omitzero"`
	// Width is the column's width in a Table, in cells: zero means
	// automatic, otherwise at least [MinColumnWidth]. Title's is the
	// least it takes; it also takes any spare space.
	Width int `json:"width,omitzero"`
	// Wrap is how the column's long values wrap in a Table, for a column
	// whose type wraps (see [ColumnType.Wraps]); the zero value cuts them
	// short. Title's also wraps a Checklist's titles.
	Wrap Wrap `json:"wrap,omitzero"`
}

// Wrap is how a column's long values show: [WrapOff], the zero value,
// cuts them short with …; [WrapFull] wraps them onto as many lines as
// they take; and a number of lines from [MinWrapLines] to [MaxWrapLines]
// wraps them onto at most that many, cut short with … past the last.
type Wrap int

const (
	WrapOff  Wrap = 0
	WrapFull Wrap = -1
	// MinWrapLines and MaxWrapLines bound a Wrap of a number of lines.
	MinWrapLines = 2
	MaxWrapLines = 20
)

// Valid reports whether w is off, full, or a number of lines within
// [MinWrapLines] and [MaxWrapLines].
func (w Wrap) Valid() bool {
	return w == WrapOff || w == WrapFull || (w >= MinWrapLines && w <= MaxWrapLines)
}

// Lines is the most lines a value wrapped by w takes: 1 when w is off, 0
// for no limit.
func (w Wrap) Lines() int {
	switch {
	case w == WrapFull:
		return 0
	case w <= WrapOff:
		return 1
	}
	return int(w)
}

// String returns how w is shown to the user: "Off", "Full" or "Up to 3
// lines".
func (w Wrap) String() string {
	switch w {
	case WrapOff:
		return "Off"
	case WrapFull:
		return "Full"
	}
	return fmt.Sprintf("Up to %d lines", int(w))
}

// Wraps reports whether a column of type t can wrap its values: Text and
// Multi-select (and Title, which is Text).
func (t ColumnType) Wraps() bool {
	return t == TypeText || t == TypeMultiSelect
}

// MinColumnWidth is the narrowest a column can be set to, in cells: a
// checkbox.
const MinColumnWidth = 3

// Width returns the width v's column entries set for the column with the
// given ID: zero for automatic.
func (v View) Width(id ColumnID) int {
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		return 0
	}
	return v.Columns[i].Width
}

// WithWidth returns v with the column with the given ID set to width w
// (zero for automatic). An unlisted column gets an entry at the end,
// which may move it after other unlisted columns: [View.Arrange] first
// keeps the order. Title's entry goes when it no longer sets anything.
func (v View) WithWidth(id ColumnID, w int) View {
	return v.withEntry(id, w != 0, func(e *ColumnEntry) { e.Width = w })
}

// Wrap returns how v's column entries wrap the column with the given ID.
func (v View) Wrap(id ColumnID) Wrap {
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		return WrapOff
	}
	return v.Columns[i].Wrap
}

// WithWrap returns v with the column with the given ID wrapped as w. An
// unlisted column gets an entry at the end, as with [View.WithWidth];
// Title's entry goes when it no longer sets anything.
func (v View) WithWrap(id ColumnID, w Wrap) View {
	return v.withEntry(id, w != WrapOff, func(e *ColumnEntry) { e.Wrap = w })
}

// withEntry returns v with set applied to the entry of the column with
// the given ID. An unlisted column gets one only when set sets something
// (some); Title's goes when it is left setting nothing.
func (v View) withEntry(id ColumnID, some bool, set func(*ColumnEntry)) View {
	v.Columns = slices.Clone(v.Columns)
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	switch {
	case i < 0 && some:
		e := ColumnEntry{Column: id, Hidden: HiddenByDefault(id)}
		set(&e)
		v.Columns = append(v.Columns, e)
	case i >= 0:
		set(&v.Columns[i])
		if e := v.Columns[i]; id == TitleColumnID && e.Width == 0 && e.Wrap == WrapOff {
			v.Columns = slices.Delete(v.Columns, i, i+1)
		}
	}
	return v
}

// Hidden reports whether v's column entries hide the column with the
// given ID.
func (v View) Hidden(id ColumnID) bool {
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		return HiddenByDefault(id)
	}
	return v.Columns[i].Hidden
}

// WithHidden returns v with the column with the given ID hidden or shown.
// An unlisted column gets an entry at the end.
func (v View) WithHidden(id ColumnID, hidden bool) View {
	v.Columns = slices.Clone(v.Columns)
	i := slices.IndexFunc(v.Columns, func(e ColumnEntry) bool { return e.Column == id })
	if i < 0 {
		v.Columns = append(v.Columns, ColumnEntry{Column: id, Hidden: hidden})
	} else {
		v.Columns[i].Hidden = hidden
	}
	return v
}

// Arrange returns v with its column entries rewritten so that its custom
// columns come in the order of cols, hidden as each one's Hidden flag
// says. cols is typically a [ViewResult]'s Columns, reordered or with
// flags changed. Entries naming none of cols are kept, after the others.
// Widths and wraps are kept.
func (v View) Arrange(cols []ViewColumn) View {
	old := v.Columns
	var entries []ColumnEntry
	for _, c := range cols {
		e := ColumnEntry{Column: c.ID}
		if i := slices.IndexFunc(old, func(e ColumnEntry) bool { return e.Column == c.ID }); i >= 0 {
			e = old[i]
		}
		e.Hidden = c.Hidden
		entries = append(entries, e)
	}
	for _, e := range old {
		if !slices.ContainsFunc(entries, func(n ColumnEntry) bool { return n.Column == e.Column }) {
			entries = append(entries, e)
		}
	}
	v.Columns = entries
	return v
}

// Pinned reports whether v pins the column with the given ID, given the
// view's columns in order (a [ViewResult]'s Columns): with a pin, Title
// and every column up to and including v.Pin, hidden ones too.
func (v View) Pinned(cols []ViewColumn, id ColumnID) bool {
	if v.Pin == 0 {
		return false
	}
	if id == TitleColumnID {
		return true
	}
	at := func(id ColumnID) int { return slices.IndexFunc(cols, func(c ViewColumn) bool { return c.ID == id }) }
	i, pin := at(id), at(v.Pin)
	return i >= 0 && i <= pin
}

// DropRefs returns v without the filter conditions, sorts, column
// entries, Number column and check that refer to a column for which drop
// reports true (the Number column becomes 0 and the check none), and how
// many references went. Filter groups stay, even when emptied. A pin on
// such a column moves back to the nearest column entry before it that
// stays, or to Title, so the run keeps the rest of its columns.
func (v View) DropRefs(drop func(ColumnID) bool) (View, int) {
	n := 0
	if v.Pin != 0 && v.Pin != TitleColumnID && drop(v.Pin) {
		n++
		v.Pin = pinBefore(v.Columns, v.Pin, drop)
	}
	v.Filter, _ = v.Filter.Rewrite(func(c Condition) (Condition, bool) {
		if drop(c.Column) {
			n++
			return c, false
		}
		return c, true
	})
	keep := func(id ColumnID) bool {
		if drop(id) {
			n++
			return false
		}
		return true
	}
	var sorts []Sort
	for _, s := range v.Sorts {
		if keep(s.Column) {
			sorts = append(sorts, s)
		}
	}
	v.Sorts = sorts
	var entries []ColumnEntry
	for _, e := range v.Columns {
		if keep(e.Column) {
			entries = append(entries, e)
		}
	}
	v.Columns = entries
	if v.Number.Column != 0 && !keep(v.Number.Column) {
		v.Number.Column = 0
	}
	if v.Check.Column != 0 && !keep(v.Check.Column) {
		v.Check = Check{}
	}
	return v, n
}

// pinBefore returns the column of the nearest entry before pin's that
// drop keeps, or Title. An unlisted pin comes after every entry.
func pinBefore(entries []ColumnEntry, pin ColumnID, drop func(ColumnID) bool) ColumnID {
	i := slices.IndexFunc(entries, func(e ColumnEntry) bool { return e.Column == pin })
	if i < 0 {
		i = len(entries)
	}
	for j := i - 1; j >= 0; j-- {
		if id := entries[j].Column; id != TitleColumnID && !drop(id) {
			return id
		}
	}
	return TitleColumnID
}

// Strays returns a predicate for [View.DropRefs] that is true for any
// column but the built-in ones and the given ones: the references a view
// of the collection with these columns can't have.
func Strays(cols []Column) func(ColumnID) bool {
	return func(id ColumnID) bool {
		if IsBuiltIn(id) {
			return false
		}
		return !slices.ContainsFunc(cols, func(c Column) bool { return c.ID == id })
	}
}
