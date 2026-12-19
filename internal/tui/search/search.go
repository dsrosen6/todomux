// Package search is the search of a widget's tasks that `/` opens in a
// Checklist, a Table and the collection browser: what is typed, which of
// the tasks loaded it leaves, where the cursor goes as it narrows, and how
// the search line and the matches are drawn.
//
// It runs on the rows the widget already has, matching their text as
// displayed. It is the one narrow exception to the service computing what
// a view shows (docs/adr/0001-service-computes-view-results.md): it is
// never saved, and filters stay in the service.
//
// Its matching, [Query], is also how an option picker filters its options.
package search

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// NoMatches is the empty state of a search that leaves no tasks.
const NoMatches = "No tasks match your search"

// Search is one widget's search. It holds every task the widget loaded,
// and gives the widget those to show: with no search, all of them. The
// widget keeps the rows shown and its cursor, an index into them, and
// passes both to each method that changes the rows, which returns them as
// they become. So the cursor is never on a task the search hides.
//
// Build one with [New].
type Search struct {
	// texts returns what a search of a task reads: the text of each
	// column the widget shows, whole.
	texts func(todo.Task) []string

	field  textfield.Field
	typing bool
	query  Query

	all []todo.Task
	// matched is how many of all match, as last narrowed.
	matched int
	// held is a task shown although it doesn't match: one edited under
	// the cursor, until the cursor leaves it. 0 for none.
	held todo.TaskID
	// last is the task the cursor was last on, to go back to when a
	// search that matched nothing is cleared.
	last todo.TaskID

	// top is how many lines the search took above the body, as last
	// drawn.
	top int
}

// New returns a Search with nothing typed, over tasks whose searchable
// text is what texts returns.
func New(texts func(todo.Task) []string) Search { return Search{texts: texts} }

// State is what is typed into a search, which a widget built in place of
// another takes over. Its zero value is no search.
type State struct {
	field  textfield.Field
	typing bool
}

// Kept returns s with typing ended, as enter ends it.
func (s State) Kept() State {
	s.typing = false
	return s
}

// A Searcher is a widget that can be searched. The canvas carries its
// search over when it rebuilds the widget.
type Searcher interface {
	SearchState() State
	// RestoreSearch sets the search of a widget that hasn't loaded yet.
	RestoreSearch(State)
}

// State returns what is typed.
func (s *Search) State() State { return State{field: s.field, typing: s.typing} }

// Restore sets what is typed, before any tasks are loaded.
func (s *Search) Restore(st State) {
	s.field, s.typing = st.field, st.typing
	s.query = NewQuery(s.field.Value())
}

// Typing reports whether the search is being typed into.
func (s *Search) Typing() bool { return s.typing }

// Active reports whether there is a search, so its line shows.
func (s *Search) Active() bool { return s.typing || s.Narrows() }

// Narrows reports whether the search has any words, so only tasks that
// match show.
func (s *Search) Narrows() bool { return !s.query.Empty() }

// All returns every task loaded, shown or not.
func (s *Search) All() []todo.Task { return s.all }

// Index returns the position among all the tasks loaded of the one with
// the given ID, or -1.
func (s *Search) Index(id todo.TaskID) int { return index(s.all, id) }

func index(tasks []todo.Task, id todo.TaskID) int {
	return slices.IndexFunc(tasks, func(t todo.Task) bool { return t.ID == id })
}

// Action carries out an action on the search: `/` opens it, or reopens
// it with its text; while it is typed into, saving keeps it and cancelling
// clears it, both ending the typing; and once kept, cancel clears it. It
// reports whether it did; the widget then calls [Search.Narrow].
func (s *Search) Action(a keymap.Action) bool {
	switch {
	case s.typing && (a == keymap.SaveEdit || a == keymap.SaveEditNext):
		s.typing = false
		if !s.Narrows() {
			s.Clear()
		}
	case s.typing && a == keymap.DeleteWord:
		s.field.DeleteWord()
		s.typed()
	case s.typing && a == keymap.CancelEdit, s.Active() && a == keymap.Cancel:
		s.Clear()
	case !s.typing && a == keymap.FilterItems:
		s.field = textfield.New(s.field.Value())
		s.typing = true
	default:
		return false
	}
	return true
}

// Clear ends the search. The widget then calls [Search.Narrow].
func (s *Search) Clear() { s.Restore(State{}); s.held = 0 }

// Key types a key into the search. The widget then calls
// [Search.Narrow].
func (s *Search) Key(msg tea.KeyPressMsg) {
	s.field.Key(msg)
	s.typed()
}

// Paste types pasted text into the search. The widget then calls
// [Search.Narrow].
func (s *Search) Paste(text string) {
	s.field.Paste(text)
	s.typed()
}

// typed takes the field's text as the search. Keys that leave its words
// as they were, such as left, change nothing.
func (s *Search) typed() {
	q := NewQuery(s.field.Value())
	if !slices.EqualFunc(q.words, s.query.words, func(a, b word) bool { return slices.Equal(a.runes, b.runes) }) {
		s.query, s.held = q, 0
	}
}

// matches reports whether t matches the search.
func (s *Search) matches(t todo.Task) bool { return s.query.Matches(s.texts(t)) }

// rows returns the tasks to show, in the view's order, counting those
// that match.
func (s *Search) rows() []todo.Task {
	if !s.Narrows() {
		s.matched = len(s.all)
		return s.all
	}
	s.matched = 0
	var rows []todo.Task
	for _, t := range s.all {
		ok := s.matches(t)
		if ok {
			s.matched++
		}
		if ok || (s.held != 0 && t.ID == s.held) {
			rows = append(rows, t)
		}
	}
	return rows
}

// on notes the task under the cursor and returns it.
func (s *Search) on(shown []todo.Task, cursor int) (todo.Task, bool) {
	if cursor < 0 || cursor >= len(shown) {
		return todo.Task{}, false
	}
	s.last = shown[cursor].ID
	return shown[cursor], true
}

// Narrow returns the rows and cursor after the search changed: the
// cursor stays on its task while that shows, and otherwise goes to the
// first row.
func (s *Search) Narrow(shown []todo.Task, cursor int) ([]todo.Task, int) {
	s.on(shown, cursor)
	rows := s.rows()
	if cursor < len(rows) && rows[cursor].ID == s.last {
		return rows, cursor // even among several tasks still being created, with no ID
	}
	return rows, max(0, index(rows, s.last))
}

// Load takes a fresh result's tasks. The cursor goes to the task follow,
// if it is set and shows, or else stays on its task; if that has gone, it
// keeps its row, and if the search no longer finds it, it goes to the
// first. But a task edited (here or anywhere) so that it no longer
// matches stays until the cursor leaves it, as does the task with ID open,
// which is being edited in place. A change of columns holds nothing.
func (s *Search) Load(tasks, shown []todo.Task, cursor int, follow, open todo.TaskID) ([]todo.Task, int) {
	was, ok := s.on(shown, cursor)
	s.all = tasks
	if i := s.Index(was.ID); ok && was.ID != 0 && i >= 0 {
		// was is matched with the columns as they are now.
		s.hold(tasks[i], was.ID == open || s.matches(was))
	}
	rows := s.rows()
	for _, id := range []todo.TaskID{follow, s.last} {
		if i := index(rows, id); id != 0 && i >= 0 {
			return rows, i
		}
	}
	if s.last != 0 && s.Index(s.last) >= 0 && s.Narrows() {
		return rows, 0
	}
	return rows, max(0, min(cursor, len(rows)-1))
}

// Keep returns a fresh result's tasks with the one with the given ID put
// back where it was, as it was, if they leave it out.
func (s *Search) Keep(id todo.TaskID, tasks []todo.Task) []todo.Task {
	i := s.Index(id)
	if i < 0 || index(tasks, id) >= 0 {
		return tasks
	}
	return slices.Insert(tasks, min(i, len(tasks)), s.all[i])
}

// hold holds t, the task under the cursor as it is now, if it no longer
// matches and edited says that it was an edit that did it.
func (s *Search) hold(t todo.Task, edited bool) {
	switch {
	case !s.Narrows() || s.matches(t):
		s.held = 0
	case edited:
		s.held = t.ID
	}
}

// Replace takes t as an edit on its way to the service left it: under
// the cursor it stays even if it no longer matches.
func (s *Search) Replace(t todo.Task, shown []todo.Task, cursor int) ([]todo.Task, int) {
	i := s.Index(t.ID)
	if i < 0 {
		return shown, cursor
	}
	if was, ok := s.on(shown, cursor); ok && was.ID == t.ID {
		s.hold(t, true)
	}
	s.all[i] = t
	return s.Narrow(shown, cursor)
}

// Insert adds t, a task on its way to the service, at row at, with the
// cursor on it. Adding a task clears the search first, so the rows are all
// the tasks.
func (s *Search) Insert(at int, t todo.Task) ([]todo.Task, int) {
	at = max(0, min(at, len(s.all)))
	s.all = slices.Insert(s.all, at, t)
	return s.rows(), at
}

// Remove drops the task with the given ID; the cursor stays on its task,
// or on its row if that was it.
func (s *Search) Remove(id todo.TaskID, shown []todo.Task, cursor int) ([]todo.Task, int) {
	if i := s.Index(id); i >= 0 {
		s.all = slices.Delete(slices.Clone(s.all), i, i+1)
	}
	rows := s.rows()
	if i := index(shown, id); i >= 0 && i < cursor {
		cursor--
	}
	return rows, max(0, min(cursor, len(rows)-1))
}

// Leave drops the task held for its edit once the cursor is off it.
func (s *Search) Leave(shown []todo.Task, cursor int) ([]todo.Task, int) {
	if s.held == 0 {
		return shown, cursor
	}
	if t, ok := s.on(shown, cursor); ok && t.ID == s.held {
		return shown, cursor
	}
	s.held = 0
	return s.Narrow(shown, cursor)
}

// Count is the task count in the widget's border: "14 tasks", or "2 of 14
// tasks" while the search narrows them. Like kept, a task only lingering
// after its toggle (0 for none), a task held for its edit isn't counted as
// matching.
func (s *Search) Count(kept todo.TaskID) string {
	n, total := s.matched, len(s.all)
	if i := s.Index(kept); kept != 0 && i >= 0 {
		total-- // the view no longer has it
		if s.matches(s.all[i]) {
			n--
		}
	}
	noun := "tasks"
	if total == 1 {
		noun = "task"
	}
	if s.Narrows() {
		return fmt.Sprintf("%d of %d %s", n, total, noun)
	}
	return fmt.Sprintf("%d %s", total, noun)
}

// Hints returns a widget's hints on its rows with the search's added
// right after adding a task: searching, and clearing the search when
// there is one. With no tasks at all there is nothing to search.
func (s *Search) Hints(hints []keymap.Action) []keymap.Action {
	if len(s.all) == 0 && !s.Active() {
		return hints
	}
	add := []keymap.Action{keymap.FilterItems}
	if s.Active() {
		add = append(add, keymap.Cancel)
	}
	return slices.Insert(slices.Clone(hints), slices.Index(hints, keymap.AddTask)+1, add...)
}

// TypingHints are the hints while the search is typed into.
func (s *Search) TypingHints() []keymap.Action {
	return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
}

// HintLabel words the search's hints, or returns "" for any other. Ask it
// only while the widget's rows or its search have the keys.
func (s *Search) HintLabel(a keymap.Action) string {
	switch {
	case s.typing && a == keymap.SaveEdit && s.Narrows():
		return "keep search"
	case s.typing && a == keymap.SaveEdit:
		return "close search"
	case s.typing && a == keymap.CancelEdit, s.Active() && a == keymap.Cancel:
		return "clear search"
	}
	return ""
}

// View draws a widget's body, height lines tall, with the search line
// above it while there is a search: body draws the rest in the height it
// is given.
func (s *Search) View(width, height int, body func(height int) string) string {
	s.top = 0
	if !s.Active() {
		return body(height)
	}
	s.top = 1
	rest := body(max(0, height-1))
	if height <= 0 {
		return ""
	}
	text := s.field.Value()
	if s.typing {
		text = s.field.View(width - 3)
	}
	line := widget.Fit(" "+widget.Accent.Render("/")+" "+text, width)
	if height == 1 {
		return line
	}
	return line + "\n" + rest
}

// Top is how many lines the search took above the body, as last drawn:
// clicks and the scrollbar are that much further down.
func (s *Search) Top() int { return s.top }

// Scroll is sc, what of the body's list shows, as the whole widget shows
// it.
func (s *Search) Scroll(sc widget.Scroll) widget.Scroll {
	sc.Top += s.top
	return sc
}
