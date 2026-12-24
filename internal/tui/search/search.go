// Package search is the search of a widget's tasks that `/` opens in a
// Checklist, a Table and the collection browser: what is typed, which of
// the tasks loaded it leaves, where the cursor goes as it narrows, and how
// the search line and the matches are drawn.
//
// With a keymap that is [keymap.Keymap.LikeVim] it works in place instead,
// as Vim's does: every task stays, the cursor goes to the first match while
// the search is typed and back if that is cancelled, and [Search.Next] goes
// on to the others.
//
// It runs on the rows the widget already has, matching their text as
// displayed. It is the one narrow exception to the service computing what
// a view shows (docs/adr/0001-service-computes-view-results.md): it is
// never saved, and filters stay in the service.
//
// Every other list that is searched, such as the manager's, has a [List].
//
// The matching of both, [Query], is also how an option picker filters its
// options.
package search

import (
	"errors"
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
	// inPlace leaves every task in place, rather than only those that match.
	inPlace bool

	field  textfield.Field
	typing bool
	query  Query

	// In place, before is the search that typing a new one puts aside, and
	// origin where the cursor was then: cancelling goes back to both. moving
	// is where the cursor goes the next time the widget calls Narrow, and
	// moved where it went the last time.
	before        textfield.Field
	origin        place
	moving, moved Move

	all []todo.Task
	// matched is how many of all match, as last narrowed.
	matched int
	// held are tasks shown although they don't match: one edited under
	// the cursor, or several edited at once, until the cursor leaves them.
	held []todo.TaskID
	// last is the task the cursor was last on, to go back to when a
	// search that matched nothing is cleared.
	last todo.TaskID

	// top is how many lines the search took above the body, as last
	// drawn.
	top int
}

// A place is a row: the task on it, and its index for when that has gone.
type place struct {
	task todo.TaskID
	row  int
}

// Move is where a search in place moved the cursor.
type Move int

const (
	// Stayed leaves it where it was.
	Stayed Move = iota
	// Began leaves it too, as a search begins: where it is now is where
	// Returned goes back to.
	Began
	// ToMatch goes to a task that matches.
	ToMatch
	// ToNext goes to the match after the one the cursor is on.
	ToNext
	// Returned goes back to where the search began.
	Returned
)

// New returns a Search with nothing typed, over tasks whose searchable
// text is what texts returns, behaving as keys has it.
func New(keys keymap.Keymap, texts func(todo.Task) []string) Search {
	return Search{texts: texts, inPlace: keys.LikeVim()}
}

// Follow makes the search behave as keys has it, and reports whether that
// changed; the widget then calls [Search.Narrow]. What was typed stays.
func (s *Search) Follow(keys keymap.Keymap) bool {
	if s.inPlace == keys.LikeVim() {
		return false
	}
	s.inPlace = !s.inPlace
	s.held, s.moving = nil, Stayed
	return true
}

// State is what is typed into a search, which a widget built in place of
// another takes over. Its zero value is no search.
type State struct {
	field  textfield.Field
	typing bool
	before textfield.Field
	origin place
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
func (s *Search) State() State {
	return State{field: s.field, typing: s.typing, before: s.before, origin: s.origin}
}

// Restore sets what is typed, before any tasks are loaded.
func (s *Search) Restore(st State) {
	s.field, s.typing, s.before, s.origin = st.field, st.typing, st.before, st.origin
	s.query = NewQuery(s.field.Value())
}

// Typing reports whether the search is being typed into.
func (s *Search) Typing() bool { return s.typing }

// Active reports whether there is a search, so its line shows.
func (s *Search) Active() bool { return s.typing || s.searches() }

// searches reports whether the search has any words.
func (s *Search) searches() bool { return !s.query.Empty() }

// Narrows reports whether only tasks that match show.
func (s *Search) Narrows() bool { return s.searches() && !s.inPlace }

// Reveal clears a search that may hide tasks, and reports whether it did;
// the widget then calls [Search.Narrow].
func (s *Search) Reveal() bool {
	if s.inPlace || !s.Active() {
		return false
	}
	s.Clear()
	return true
}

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
// clears it, both ending the typing; and once kept, cancel clears it. In
// place, `/` opens an empty one: saving that goes on with the search before
// it, and cancelling goes back to it. It reports whether it did; the widget
// then calls [Search.Narrow].
func (s *Search) Action(a keymap.Action) bool {
	switch {
	case s.typing && (a == keymap.SaveEdit || a == keymap.SaveEditNext):
		s.typing = false
		switch {
		case s.searches():
		case s.inPlace && s.before.Value() != "":
			s.Restore(State{field: s.before, origin: s.origin})
			s.moving = ToNext
		default:
			s.Clear()
		}
	case s.typing && (a == keymap.DeleteWord || a == keymap.DeleteToStart):
		s.field.Delete(a)
		s.typed()
	case s.inPlace && s.typing && a == keymap.CancelEdit:
		s.Restore(State{field: s.before, origin: s.origin})
		s.moving = Returned
	case s.typing && a == keymap.CancelEdit, s.Active() && a == keymap.Cancel:
		s.Clear()
	case s.inPlace && !s.typing && a == keymap.FilterItems:
		s.Restore(State{typing: true, before: s.field})
		s.moving = Began
	case !s.typing && a == keymap.FilterItems:
		s.field = textfield.New(s.field.Value())
		s.typing = true
	default:
		return false
	}
	return true
}

// Clear ends the search. The widget then calls [Search.Narrow].
func (s *Search) Clear() { s.Restore(State{}); s.held = nil }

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
	if !q.same(s.query) {
		s.query, s.held = q, nil
		if s.inPlace {
			s.moving = ToMatch
		}
	}
}

// matches reports whether t matches the search.
func (s *Search) matches(t todo.Task) bool { return s.query.Matches(s.texts(t)) }

// rows returns the tasks to show, in the view's order, counting those
// that match.
func (s *Search) rows() []todo.Task {
	if !s.searches() {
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
		if ok || s.inPlace || slices.Contains(s.held, t.ID) {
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
// first row. In place, it goes to the first match from where the search
// began, round the end, or back to there: see [Search.Moved].
func (s *Search) Narrow(shown []todo.Task, cursor int) ([]todo.Task, int) {
	s.on(shown, cursor)
	rows := s.rows()
	if s.moved, s.moving = s.moving, Stayed; s.moved != Stayed {
		return rows, s.move(rows, cursor)
	}
	if cursor < len(rows) && rows[cursor].ID == s.last {
		return rows, cursor // even among several tasks still being created, with no ID
	}
	return rows, max(0, index(rows, s.last))
}

// move makes the move in s.moved and returns the cursor's row among rows.
func (s *Search) move(rows []todo.Task, cursor int) int {
	if s.moved == Began {
		s.origin = place{task: s.last, row: cursor}
		return cursor
	}
	from := max(0, min(s.origin.row, len(rows)-1))
	if i := index(rows, s.origin.task); s.origin.task != 0 && i >= 0 {
		from = i
	}
	switch s.moved {
	case ToMatch:
		if from < len(rows) && s.searches() && s.matches(rows[from]) {
			return from
		}
		if i, ok := s.Next(rows, from, 1); ok {
			return i
		}
		s.moved = Returned
	case ToNext:
		i, _ := s.Next(rows, from, 1)
		return i
	}
	return from
}

// Moved is where the last [Search.Narrow] moved the cursor, for a widget
// whose cursor is on a column too.
func (s *Search) Moved() Move { return s.moved }

// Next returns the row of the steps-th task after the cursor that matches,
// or before it when steps is negative, going on round the ends. It reports
// false, with the cursor, when no task does or nothing is searched for.
func (s *Search) Next(shown []todo.Task, cursor, steps int) (int, bool) {
	if !s.searches() {
		return cursor, false
	}
	var matching []int
	for i, t := range shown {
		if s.matches(t) {
			matching = append(matching, i)
		}
	}
	n := len(matching)
	if n == 0 {
		return cursor, false
	}
	at, on := slices.BinarySearch(matching, cursor)
	if steps > 0 && !on {
		at-- // the next is the first step
	}
	return matching[((at+steps)%n+n)%n], true
}

// NoMatch says why [Search.Next] found nothing. searchKey opens a search.
func (s *Search) NoMatch(searchKey string) error {
	switch {
	case s.searches():
		return errors.New(NoMatches)
	case searchKey == "":
		return errors.New("There is no search to go on with")
	}
	return fmt.Errorf("There is no search to go on with: %s starts one", searchKey)
}

// Finds reports whether a word of the search matches in text.
func (s *Search) Finds(text string) bool { return s.query.marks(text) != nil }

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

// hold holds t, a task as it is now, if it no longer
// matches and edited says that it was an edit that did it.
func (s *Search) hold(t todo.Task, edited bool) {
	switch {
	case !s.Narrows():
		s.held = nil
	case s.matches(t):
		s.held = slices.DeleteFunc(s.held, func(id todo.TaskID) bool { return id == t.ID })
	case edited && !slices.Contains(s.held, t.ID):
		s.held = append(s.held, t.ID)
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

// ReplaceAll is [Search.Replace] for tasks edited at once, all of which stay
// even if they no longer match.
func (s *Search) ReplaceAll(tasks, shown []todo.Task, cursor int) ([]todo.Task, int) {
	s.on(shown, cursor)
	for _, t := range tasks {
		if i := s.Index(t.ID); i >= 0 {
			s.hold(t, true)
			s.all[i] = t
		}
	}
	return s.Narrow(shown, cursor)
}

// Insert adds t, a task on its way to the service, at row at, with the
// cursor on it. Adding a task clears a search that hides any first (see
// [Search.Reveal]), so the rows are all the tasks.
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

// Leave drops the tasks held for their edit once the cursor is off them.
func (s *Search) Leave(shown []todo.Task, cursor int) ([]todo.Task, int) {
	if len(s.held) == 0 {
		return shown, cursor
	}
	if t, ok := s.on(shown, cursor); ok && slices.Contains(s.held, t.ID) {
		return shown, cursor
	}
	s.held = nil
	return s.Narrow(shown, cursor)
}

// Count is the task count in the widget's border: "14 tasks", or "2 of 14
// tasks" while the search narrows them, or "2 matches in 14 tasks" in place.
// Like kept, the tasks only lingering
// after their toggle, a task held for its edit isn't counted as
// matching.
func (s *Search) Count(kept []todo.TaskID) string {
	n, total := s.matched, len(s.all)
	for _, id := range kept {
		if i := s.Index(id); i >= 0 {
			total-- // the view no longer has it
			if s.matches(s.all[i]) {
				n--
			}
		}
	}
	noun := "tasks"
	if total == 1 {
		noun = "task"
	}
	switch {
	case s.searches() && s.inPlace && n == 1:
		return fmt.Sprintf("1 match in %d %s", total, noun)
	case s.searches() && s.inPlace:
		return fmt.Sprintf("%d matches in %d %s", n, total, noun)
	case s.searches():
		return fmt.Sprintf("%d of %d %s", n, total, noun)
	}
	return fmt.Sprintf("%d %s", total, noun)
}

// Hints returns a widget's hints on its rows with the search's added
// right after adding a task: searching, and clearing the search when
// there is one. In place, going on to the next match takes searching's place
// then. With no tasks at all there is nothing to search.
func (s *Search) Hints(hints []keymap.Action) []keymap.Action {
	if len(s.all) == 0 && !s.Active() {
		return hints
	}
	add := []keymap.Action{keymap.FilterItems}
	switch {
	case s.Active() && s.inPlace:
		add = []keymap.Action{keymap.NextMatch, keymap.Cancel}
	case s.Active():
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
	case s.typing && a == keymap.SaveEdit && s.searches():
		return "keep search"
	case s.typing && a == keymap.SaveEdit:
		return "close search"
	case s.inPlace && s.typing && a == keymap.CancelEdit:
		return "cancel search"
	case s.inPlace && !s.typing && a == keymap.NextMatch:
		return "next"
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
