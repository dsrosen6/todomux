package search

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// NoneMatch is the empty state of a list of things, such as "columns", whose
// search leaves no rows.
func NoneMatch(things string) string { return "No " + things + " match" }

// A List is the search of a list of anything but tasks, such as the
// collections in the manager or what is in the Trash: only the rows that
// match show, in every keymap, by the rule tasks are searched by ([Query]).
// `/` opens it, enter keeps it and esc clears it. Its zero value is ready to
// use, with nothing searched for.
//
// The list keeps all its rows and its cursor, an index into all of them, and
// gives both to the methods that need them. After anything that can change
// which rows show it calls [List.Settle], and it draws the rows of
// [List.Shown] under [List.Line].
type List struct {
	field  textfield.Field
	typing bool
	query  Query

	// fresh is set from when the search changes until the next Settle.
	fresh bool
	// last is the key of the last row of data the cursor was on, and lost is
	// set while the cursor is off it only because nothing matches.
	last any
	lost bool
	// held are the keys of rows that show whether or not they match: see
	// [List.Hold].
	held []any
}

// A Row is a row of a list, as its search sees it.
type Row struct {
	// Key tells the row from the others, also once they are read again. It
	// is comparable.
	Key any
	// Texts are what a search reads of the row. It is nil for a row that
	// isn't data, such as "+ New view…", which every search leaves.
	Texts []string
	// Under is the key of the row this one belongs to, such as a status's
	// category, or nil. A row that matches shows with all those under it, and
	// one under it that matches shows it too.
	Under any
}

func (r Row) data() bool { return r.Texts != nil }

// OptionRows are a column's options, or statuses, as a search reads them.
func OptionRows(opts []todo.Option) []Row {
	out := make([]Row, len(opts))
	for i, o := range opts {
		out[i] = Row{Key: o.ID, Texts: []string{o.Label}}
	}
	return out
}

// Typing reports whether the search is being typed into.
func (l *List) Typing() bool { return l.typing }

// Active reports whether there is a search, or one being typed.
func (l *List) Active() bool { return l.typing || !l.query.Empty() }

// Value is the text typed.
func (l *List) Value() string { return l.field.Value() }

// Action carries out an action on the search, reporting whether it was one:
// `/` opens it, with the text it has; while it is typed into, saving keeps
// it and cancelling clears it; and once kept, cancelling clears it.
func (l *List) Action(a keymap.Action) bool {
	switch {
	case !l.typing && a == keymap.FilterItems:
		l.field, l.typing = textfield.New(l.field.Value()), true
	case l.typing && (a == keymap.SaveEdit || a == keymap.SaveEditNext):
		l.typing = false
		if l.query.Empty() {
			l.Clear()
		}
	case l.typing && (a == keymap.DeleteWord || a == keymap.DeleteToStart):
		l.field.Delete(a)
		l.changed()
	case l.typing && a == keymap.CancelEdit, l.Active() && a == keymap.Cancel:
		l.Clear()
	default:
		return false
	}
	return true
}

// Clear ends the search.
func (l *List) Clear() {
	l.field, l.typing = textfield.Field{}, false
	l.changed()
}

// Stop ends the search as something is added to the list, which it might hide.
// The cursor then stays wherever the list puts it.
func (l *List) Stop() {
	l.Clear()
	l.lost = false
}

// Key types a key into the search, if it is being typed.
func (l *List) Key(msg tea.KeyPressMsg) {
	if l.typing {
		l.field.Key(msg)
		l.changed()
	}
}

// Paste types pasted text into the search, if it is being typed.
func (l *List) Paste(text string) {
	if l.typing {
		l.field.Paste(text)
		l.changed()
	}
}

// changed takes the field's text as the search. Keys that leave its words as
// they were, such as left, change nothing.
func (l *List) changed() {
	if q := NewQuery(l.field.Value()); !q.same(l.query) {
		l.query, l.fresh, l.held = q, true, nil
	}
}

// Hold keeps the rows with the given keys in the list until the cursor moves
// or the search changes: a row being edited doesn't go because what it
// becomes no longer matches.
func (l *List) Hold(keys ...any) { l.held = keys }

// Shown returns the indexes of the rows that the search leaves.
func (l *List) Shown(rows []Row) []int {
	found := l.found(rows)
	over := map[any]bool{} // the rows that one of those under them shows
	for i, r := range rows {
		if r.Under != nil && found[i] {
			over[r.Under] = true
		}
	}
	shown := make([]int, 0, len(rows))
	for i, r := range rows {
		if found[i] || r.Key != nil && over[r.Key] {
			shown = append(shown, i)
		}
	}
	return shown
}

// found reports which rows show for their own sake: those that match, are
// held, aren't data or are under one that matches, and not those that only one
// under them shows.
func (l *List) found(rows []Row) []bool {
	found := make([]bool, len(rows))
	matching := map[any]bool{}
	for i, r := range rows {
		if !r.data() || l.query.Empty() || l.query.Matches(r.Texts) {
			found[i] = true
			if r.Key != nil {
				matching[r.Key] = true
			}
		}
	}
	for i, r := range rows {
		found[i] = found[i] || r.Under != nil && matching[r.Under] || slices.Contains(l.held, r.Key)
	}
	return found
}

// Shows reports whether row i is one the search leaves.
func (l *List) Shows(rows []Row, i int) bool { return slices.Contains(l.Shown(rows), i) }

// Finds is Shows, but not for a row that shows only for one under it.
func (l *List) Finds(rows []Row, i int) bool { return l.found(rows)[i] }

// Settle returns the cursor on a row that shows. It stays on its row while
// that does, but as a search is typed not on one that shows only for one under
// it. As a search is typed it goes to the first match otherwise, or,
// when nothing matches, to the first row left; and back from there once
// something does. If its row has gone for another reason, it goes to the next
// one. With no row left at all it stays, for when the search is cleared.
func (l *List) Settle(rows []Row, cursor int) int {
	cursor = max(0, min(cursor, len(rows)-1))
	fresh := l.fresh
	l.fresh = false
	shown := l.Shown(rows)
	if len(shown) == 0 {
		return cursor
	}
	astray := !rows[cursor].data() && (l.lost || fresh && !l.query.Empty())
	if astray || !slices.Contains(shown, cursor) || fresh && !l.found(rows)[cursor] {
		cursor = l.goal(rows, shown, cursor, fresh)
	}
	if rows[cursor].data() {
		l.last, l.lost = rows[cursor].Key, false
	}
	return cursor
}

// goal is where the cursor goes from a row it can't stay on.
func (l *List) goal(rows []Row, shown []int, cursor int, fresh bool) int {
	first := -1
	found := l.found(rows)
	for _, i := range shown {
		if fresh && !found[i] {
			continue
		}
		if rows[i].data() && l.last != nil && rows[i].Key == l.last {
			return i
		}
		if rows[i].data() && first < 0 {
			first = i
		}
	}
	switch {
	case fresh && first >= 0:
		return first
	case fresh:
		l.lost = true
		return shown[0]
	}
	if i := slices.IndexFunc(shown, func(i int) bool { return i >= cursor }); i >= 0 {
		return shown[i]
	}
	return shown[len(shown)-1]
}

// Move is [widget.MoveCursor] through the rows that show.
func (l *List) Move(a keymap.Action, count int, rows []Row, cursor, page int) (int, bool) {
	shown := l.Shown(rows)
	i, ok := widget.MoveCursor(a, count, max(0, slices.Index(shown, cursor)), len(shown), page)
	if !ok || len(shown) == 0 {
		return cursor, ok
	}
	if shown[i] != cursor {
		l.held = nil
	}
	l.lost = false
	return shown[i], true
}

// Shift moves the thing at the cursor past the next one that shows, up or down
// as a says, in things, whose rows come first in rows. It returns the things as
// they then are and where the cursor goes, or false when there is none to go
// past.
func Shift[T any](l *List, a keymap.Action, things []T, rows []Row, cursor int) (moved []T, to int, ok bool) {
	step := 1
	if a == keymap.MoveItemUp {
		step = -1
	}
	shown := l.Shown(rows)
	at := slices.Index(shown, cursor)
	if at < 0 || cursor >= len(things) || at+step < 0 || at+step >= len(shown) || shown[at+step] >= len(things) {
		return things, cursor, false
	}
	to = shown[at+step]
	moved = slices.Delete(slices.Clone(things), cursor, cursor+1)
	return slices.Insert(moved, to, things[cursor]), to, true
}

// Click is [widget.Viewport.Click] on the rows that show, of a list drawn
// with v.
func (l *List) Click(v *widget.Viewport, y int, rows []Row, cursor *int, enter keymap.Action) keymap.Action {
	shown := l.Shown(rows)
	i := slices.Index(shown, *cursor)
	a := v.Click(y, &i, enter)
	if i >= 0 && i < len(shown) {
		if shown[i] != *cursor {
			l.held = nil
		}
		*cursor, l.lost = shown[i], false
	}
	return a
}

// Line draws the search line: what is searched for, or faint what key opens a
// search, blank if none does. A window always draws it, above its rows, so
// that they never move; a widget only while there is a search.
func (l *List) Line(key string, width int) string {
	switch {
	case l.typing:
		return widget.Accent.Render("/ ") + l.field.View(width-2)
	case !l.query.Empty():
		return widget.Accent.Render("/ ") + widget.Fit(l.field.Value(), width-2)
	case key == "":
		return ""
	}
	return widget.Faint.Render(widget.Fit(key+" search", width))
}

// Hints returns a list's hints on its rows with searching added, before
// cancelling, or those of the search while it is typed.
func (l *List) Hints(hints []keymap.Action) []keymap.Action {
	if l.typing {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	add := []keymap.Action{keymap.FilterItems}
	i := slices.Index(hints, keymap.Cancel)
	if i < 0 {
		i = len(hints)
		if l.Active() {
			add = append(add, keymap.Cancel)
		}
	}
	return slices.Insert(slices.Clone(hints), i, add...)
}

// HintLabel words the search's hints, or returns "" for any other.
func (l *List) HintLabel(a keymap.Action) string {
	switch {
	case l.typing && a == keymap.SaveEdit && l.query.Empty():
		return "close search"
	case l.typing && a == keymap.SaveEdit:
		return "keep search"
	case l.typing && a == keymap.CancelEdit, l.Active() && a == keymap.Cancel:
		return "clear search"
	}
	return ""
}
