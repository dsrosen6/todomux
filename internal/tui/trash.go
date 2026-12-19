package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// trash is the Trash overlay: everything deleted in the last
// [todo.TrashDays] days, newest first, each with its kind, where it came
// from and the days it has left. It restores things, or deletes one or all
// of them for good, which it asks about first; nothing can be opened or
// edited there. `/` searches it by name, kind and collection, as a task
// search matches.
type trash struct {
	env widget.Env

	entries []todo.TrashEntry
	loaded  bool
	// going are the things being restored or deleted for good, which have
	// left the list.
	going []todo.TrashRef

	// typing is set while field, the search, is typed into.
	typing   bool
	field    textfield.Field
	cursor   int
	viewport widget.Viewport
}

func newTrash(env widget.Env) *trash { return &trash{env: env} }

// Reconfigure implements [widget.Reconfigurer].
func (t *trash) Reconfigure(env widget.Env) { t.env = env }

// Keymap stacks of the Trash, without Global: browsing it, and typing a
// search.
var (
	trashContexts          = []keymap.Context{keymap.TrashList, keymap.List}
	trashSearchingContexts = []keymap.Context{keymap.Searching, keymap.TrashList, keymap.List}
)

// trashLoadedMsg carries what is in the Trash.
type trashLoadedMsg struct {
	entries []todo.TrashEntry
}

// trashDoneMsg reports the end of a change made in the Trash: refs have
// left it, restored or for good, unless err says why not.
type trashDoneMsg struct {
	refs []todo.TrashRef
	err  error
	// said is what the footer says then, such as `Restored "Milk"`.
	said string
}

// trashDone notes what a change in the Trash overlay did: Undo has nothing
// to do for what it restored or deleted for good.
func (m *Model) trashDone(msg trashDoneMsg) {
	if msg.err == nil {
		m.forget(msg.refs)
		m.good(msg.said)
	}
}

// Init loads what is in the Trash.
func (t *trash) Init() tea.Cmd {
	env := t.env
	return func() tea.Msg {
		entries, err := env.Service.ListTrash(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return trashLoadedMsg{entries: entries}
	}
}

func (t *trash) Contexts() []keymap.Context {
	if t.typing {
		return trashSearchingContexts
	}
	return trashContexts
}

func (t *trash) Title() string { return "Trash" }

// Scroll and ScrollTo implement [widget.Scroller].
func (t *trash) Scroll() widget.Scroll { return t.viewport.Scroll() }
func (t *trash) ScrollTo(first int)    { t.viewport.ScrollTo(first) }

// shown returns the entries the search leaves, in order.
func (t *trash) shown() []todo.TrashEntry {
	q := search.NewQuery(t.field.Value())
	var out []todo.TrashEntry
	for _, e := range t.entries {
		if q.Empty() || q.Matches([]string{e.Name, string(e.Kind), e.CollectionName}) {
			out = append(out, e)
		}
	}
	return out
}

// current returns the entry under the cursor.
func (t *trash) current() (todo.TrashEntry, bool) {
	shown := t.shown()
	t.cursor = max(0, min(t.cursor, len(shown)-1))
	if len(shown) == 0 {
		return todo.TrashEntry{}, false
	}
	return shown[t.cursor], true
}

// Action handles an action, showing the cursor row again if the list was
// scrolled away from it.
func (t *trash) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := t.action(a, count)
	if ok {
		t.viewport.Follow()
	}
	return cmd, ok
}

func (t *trash) action(a keymap.Action, count int) (tea.Cmd, bool) {
	e, ok := t.current()
	last := max(0, len(t.shown())-1)
	steps := max(1, count)
	page := max(1, t.viewport.Scroll().Shown-1)
	switch a {
	case keymap.CursorUp:
		t.cursor = max(0, t.cursor-steps)
	case keymap.CursorDown:
		t.cursor = min(last, t.cursor+steps)
	case keymap.CursorTop:
		t.cursor = 0
	case keymap.CursorBottom:
		t.cursor = last
	case keymap.CursorPageUp:
		t.cursor = max(0, t.cursor-steps*page)
	case keymap.CursorPageDown:
		t.cursor = min(last, t.cursor+steps*page)
	case keymap.FilterItems:
		t.typing = true
	case keymap.SaveEdit:
		t.typing = false
	case keymap.CancelEdit:
		t.typing = false
		t.search("")
	case keymap.DeleteWord:
		t.field.DeleteWord()
		t.cursor = 0
	case keymap.Cancel:
		if t.field.Value() == "" {
			return nil, false // the root closes the Trash
		}
		t.search("")
	case keymap.RestoreItem, keymap.Select:
		if ok {
			return t.restore(e), true
		}
	case keymap.DeleteItem:
		if ok {
			return widget.Confirm(deleteForGoodPrompt(e), t.deleteForGood(e)), true
		}
	case keymap.EmptyTrash:
		if len(t.entries) > 0 {
			return widget.Confirm(emptyTrashPrompt(t.entries), t.empty()), true
		}
	default:
		i, ok := widget.Jump(a, count, t.cursor, last+1, t.viewport.Scroll().Shown)
		t.cursor = i
		return nil, ok
	}
	return nil, true
}

// search makes s the search, with the cursor on its first match.
func (t *trash) search(s string) {
	t.field = textfield.New(s)
	t.cursor = 0
}

// leaving takes the entries of refs off the list while they are restored
// or deleted for good, so that a key pressed meanwhile is for the next.
func (t *trash) leaving(refs []todo.TrashRef) {
	t.going = append(t.going, refs...)
	t.load(t.entries)
}

// restore restores e.
func (t *trash) restore(e todo.TrashEntry) tea.Cmd {
	refs := []todo.TrashRef{e.TrashRef}
	t.leaving(refs)
	env := t.env
	return func() tea.Msg {
		now, err := env.Service.Restore(env.Ctx, e.TrashRef)
		err = notInTrash(e.Name, err)
		return trashDoneMsg{refs: refs, err: err, said: restoredStatus(e.Name, now.Name)}
	}
}

// notInTrash words err when it is that the thing called name has left the
// Trash meanwhile, restored or deleted for good elsewhere.
func notInTrash(name string, err error) error {
	if errors.Is(err, todo.ErrNotFound) {
		return fmt.Errorf("%s isn't in the Trash anymore", shortName(name))
	}
	return err
}

// trashForGoodMsg is the answer to a confirm: delete refs for good with
// run.
type trashForGoodMsg struct {
	refs []todo.TrashRef
	said string
	run  func() error
}

// deleteForGood returns the command deleting e for good.
func (t *trash) deleteForGood(e todo.TrashEntry) tea.Cmd {
	env := t.env
	return func() tea.Msg {
		return trashForGoodMsg{
			refs: []todo.TrashRef{e.TrashRef},
			said: "Deleted " + shortName(e.Name) + " for good",
			run:  func() error { return notInTrash(e.Name, env.Service.DeleteForGood(env.Ctx, e.TrashRef)) },
		}
	}
}

// empty returns the command deleting everything in the Trash for good.
func (t *trash) empty() tea.Cmd {
	env, refs := t.env, make([]todo.TrashRef, len(t.entries))
	for i, e := range t.entries {
		refs[i] = e.TrashRef
	}
	return func() tea.Msg {
		return trashForGoodMsg{
			refs: refs,
			said: "Emptied the Trash",
			run: func() error {
				_, err := env.Service.EmptyTrash(env.Ctx)
				return err
			},
		}
	}
}

// Text types into the search.
func (t *trash) Text(msg tea.KeyPressMsg) tea.Cmd {
	before := t.field.Value()
	t.field.Key(msg)
	if t.field.Value() != before {
		t.cursor = 0
		t.viewport.Follow()
	}
	return nil
}

// Update handles the Trash's own results and service events.
func (t *trash) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case trashLoadedMsg:
		t.loaded = true
		t.load(msg.entries)
	case trashForGoodMsg:
		t.leaving(msg.refs)
		return func() tea.Msg { return trashDoneMsg{refs: msg.refs, err: msg.run(), said: msg.said} }
	case trashDoneMsg:
		t.going = slices.DeleteFunc(t.going, func(r todo.TrashRef) bool { return slices.Contains(msg.refs, r) })
		return tea.Batch(widget.ErrorCmd(msg.err), t.Init())
	case todo.Event:
		switch msg.Kind {
		case todo.TaskCreated, todo.TaskDeleted, todo.TrashPurged, todo.Resync,
			todo.CollectionCreated, todo.CollectionUpdated, todo.CollectionDeleted,
			todo.ColumnCreated, todo.ColumnDeleted, todo.ViewCreated, todo.ViewDeleted,
			todo.CanvasCreated, todo.CanvasDeleted:
			return t.Init()
		}
	case tea.PasteMsg:
		if t.typing {
			t.field.Paste(msg.Content)
			t.cursor = 0
		}
	}
	return nil
}

// load shows entries, less those on their way out. The cursor stays on the
// entry it was on, or in its place if that has gone.
func (t *trash) load(entries []todo.TrashEntry) {
	on, _ := t.current()
	t.entries = slices.DeleteFunc(slices.Clone(entries), func(e todo.TrashEntry) bool {
		return slices.Contains(t.going, e.TrashRef)
	})
	if i := slices.IndexFunc(t.shown(), func(e todo.TrashEntry) bool { return e.TrashRef == on.TrashRef }); i >= 0 {
		t.cursor = i
	}
	t.current() // clamps the cursor
}

// Hints lists what the keys do on the entry under the cursor.
func (t *trash) Hints() []keymap.Action {
	if t.typing {
		return []keymap.Action{keymap.SaveEdit, keymap.CancelEdit}
	}
	var hints []keymap.Action
	if _, ok := t.current(); ok {
		hints = append(hints, keymap.RestoreItem, keymap.DeleteItem)
	}
	if len(t.entries) > 0 {
		hints = append(hints, keymap.EmptyTrash)
	}
	return append(hints, keymap.Cancel)
}

// HintLabel implements [widget.HintLabeler].
func (t *trash) HintLabel(a keymap.Action) string {
	switch {
	case a == keymap.DeleteItem:
		return "delete for good"
	case a == keymap.EmptyTrash:
		return "empty"
	case a == keymap.SaveEdit:
		return "keep search"
	case a == keymap.CancelEdit, a == keymap.Cancel && t.field.Value() != "":
		return "clear search"
	}
	return ""
}

// View lists the entries under the search line: each one's name, its kind
// and the collection it came from, and at the right the days it has left.
func (t *trash) View(width, maxHeight int) string {
	if !t.loaded {
		return widget.Block([]string{widget.Faint.Render("Loading…")}, width, 1)
	}
	var head string
	switch {
	case t.typing:
		head = widget.Accent.Render("/ ") + t.field.View(width-2)
	case t.field.Value() != "":
		head = widget.Accent.Render("/ ") + widget.Fit(t.field.Value(), width-2)
	case len(t.entries) > 0:
		head = widget.Faint.Render("/ search")
	}
	shown := t.shown()
	t.current() // clamps the cursor
	room := max(1, maxHeight-1)
	first := t.viewport.Place(t.cursor, len(shown), room, 1)
	lines := []string{head}
	if len(shown) == 0 {
		empty := "The Trash is empty"
		if len(t.entries) > 0 {
			empty = "Nothing in the Trash matches"
		}
		return widget.Block(append(lines, "  "+widget.Faint.Render(empty)), width, 2)
	}

	details := make([]string, len(shown))
	detailW, daysW := 0, 0
	for i, e := range shown {
		details[i] = trashDetail(e)
		detailW = max(detailW, ansi.StringWidth(details[i]))
		daysW = max(daysW, len(daysLeft(e.DaysLeft)))
	}
	detailW = min(detailW, width/3)
	nameW := max(8, width-2-detailW-daysW-4)
	for i := first; i < first+t.viewport.Scroll().Shown; i++ {
		marker, on := "  ", i == t.cursor
		if on {
			marker = "› "
		}
		days := daysLeft(shown[i].DaysLeft)
		row := marker + widget.Fit(shown[i].Name, nameW) + "  " + widget.Faint.Render(widget.Fit(details[i], detailW)) +
			"  " + strings.Repeat(" ", daysW-len(days)) + widget.Faint.Render(days)
		if on {
			row = widget.Highlight(row, width)
		}
		lines = append(lines, row)
	}
	return widget.Block(lines, width, len(lines))
}

// trashDetail says what e is and which collection it came from: "task ·
// Groceries".
func trashDetail(e todo.TrashEntry) string {
	if e.CollectionName == "" {
		return string(e.Kind)
	}
	return string(e.Kind) + " · " + e.CollectionName
}

// daysLeft is n days, as the Trash lists it: "12 days left".
func daysLeft(n int) string { return widget.Count(n, "day") + " left" }

// deleteForGoodPrompt asks whether to delete e for good, with what is lost
// with it: `Delete collection "Work" for good, with its 42 tasks and 2
// views? This can't be undone.`
func deleteForGoodPrompt(e todo.TrashEntry) string {
	prompt := fmt.Sprintf("Delete %s %q for good", e.Kind, e.Name)
	switch {
	case e.Kind == todo.TrashColumn && e.Tasks > 0:
		prompt += fmt.Sprintf(", with %s in %s", widget.ItsValues(e.Tasks), widget.Tasks(e.Tasks))
	case e.Tasks > 0 || e.Views > 0:
		prompt += ", with its " + contents(e.Tasks, e.Views)
	}
	return prompt + "? This can't be undone."
}

// contents names tasks and views by their counts: "42 tasks and 1 view".
func contents(tasks, views int) string {
	var parts []string
	if tasks > 0 {
		parts = append(parts, widget.Tasks(tasks))
	}
	if views > 0 {
		parts = append(parts, widget.Count(views, "view"))
	}
	return strings.Join(parts, " and ")
}

// emptyTrashPrompt asks whether to delete all of entries for good, counting
// them by kind: `Empty the Trash? This deletes 3 tasks, 1 view and 1
// collection (with 42 tasks and 2 views) for good.`
func emptyTrashPrompt(entries []todo.TrashEntry) string {
	counts := map[todo.TrashKind]int{}
	tasks, views := 0, 0
	for _, e := range entries {
		counts[e.Kind]++
		if e.Kind == todo.TrashCollection {
			tasks, views = tasks+e.Tasks, views+e.Views
		}
	}
	var parts []string
	for _, k := range todo.TrashKinds {
		if counts[k] == 0 {
			continue
		}
		part := widget.Count(counts[k], string(k))
		if with := contents(tasks, views); k == todo.TrashCollection && with != "" {
			part += " (with " + with + ")"
		}
		parts = append(parts, part)
	}
	list := parts[len(parts)-1]
	if n := len(parts) - 1; n > 0 {
		list = strings.Join(parts[:n], ", ") + " and " + list
	}
	return fmt.Sprintf("Empty the Trash? This deletes %s for good, and can't be undone.", list)
}
