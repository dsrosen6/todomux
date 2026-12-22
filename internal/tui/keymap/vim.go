package keymap

import (
	"slices"
	"sync"
)

// vimChanges are what the vim keymap changes of the standard one: each entry
// replaces the standard keys of its action in its context, or adds the action
// there. Every other key is the standard one, so a new feature needs an entry
// here only when its standard key is taken or Vim has its own.
//
// Never bind ctrl+h/j/k/l or alt with an arrow by themselves: terminal
// multiplexers own them.
var vimChanges = []entry{
	// esc saves what a field holds, as leaving insert mode does. A prompt
	// still cancels on it. ctrl+c drops what was typed, or cancels, in every
	// text context, so that it never quits the app by surprise.
	{Editing, LeaveEdit, []string{"esc"}},
	{Editing, CancelEdit, []string{"ctrl+c"}},
	{Editing, Quit, nil},
	{Prompt, CancelEdit, []string{"esc", "ctrl+c"}},
	{Prompt, Quit, nil},
	{EditingLines, CancelEdit, []string{"ctrl+c"}},
	{EditingLines, Quit, nil},
	{CommandPalette, Cancel, []string{"esc", "ctrl+c"}},
	{CommandPalette, Quit, nil},
	{Searching, CancelEdit, []string{"esc", "ctrl+c"}},
	{Searching, Quit, nil},
	{OptionFilter, Cancel, []string{"esc", "ctrl+c"}},
	{OptionFilter, Quit, nil},
	{ServerForm, Cancel, []string{"esc", "ctrl+c"}},
	{ServerForm, Quit, nil},

	// A single d never deletes anything.
	{ManagerList, DeleteItem, []string{"d d"}},
	{CanvasList, DeleteItem, []string{"d d"}},
	{TrashList, DeleteItem, []string{"d d"}},
	{ViewForm, DeleteItem, []string{"d d"}},
	{CollectionForm, DeleteItem, []string{"d d"}},

	{TaskPage, EditField, []string{"enter", "a", "e"}},
	{TaskPage, EditAtStart, []string{"i"}},
	{TaskPage, ClearEdit, []string{"c c"}},
	{TaskPage, Copy, []string{"y y"}},

	{Checklist, EditTask, []string{"a", "e"}},
	{Checklist, EditAtStart, []string{"i"}},
	{Checklist, ClearEdit, []string{"c c"}},
	{Checklist, AddTask, []string{"o"}},
	{Checklist, DeleteTask, []string{"d d", "delete"}},
	{Checklist, OpenTask, []string{"enter"}},
	{Checklist, Copy, []string{"y y"}},
	{Checklist, NextMatch, []string{"n"}},
	{Checklist, PrevMatch, []string{"N"}},

	{Table, FirstColumn, []string{"0"}},
	{Table, LastColumn, []string{"$"}},
	{Table, EditCell, []string{"a", "e"}},
	{Table, EditAtStart, []string{"i"}},
	{Table, ClearEdit, []string{"c c"}},
	{Table, AddTask, []string{"o"}},
	{Table, DeleteTask, []string{"d d", "delete"}},
	{Table, OpenTask, []string{"enter"}},
	{Table, Copy, []string{"y y"}},
	{Table, NextMatch, []string{"n"}},
	{Table, PrevMatch, []string{"N"}},

	{List, CursorTop, []string{"g g", "home"}},
	{List, CursorBottom, []string{"G", "end"}},
	{List, CursorPageUp, []string{"ctrl+b", "pgup"}},
	{List, CursorPageDown, []string{"ctrl+f", "pgdown"}},
	{List, HalfPageUp, []string{"ctrl+u"}},
	{List, HalfPageDown, []string{"ctrl+d"}},

	{Canvas, FocusLeft, []string{"shift+left", "H", Prefix + " h"}},
	{Canvas, FocusDown, []string{"shift+down", "J", Prefix + " j"}},
	{Canvas, FocusUp, []string{"shift+up", "K", Prefix + " k"}},
	{Canvas, FocusRight, []string{"shift+right", "L", Prefix + " l"}},
	{Canvas, Zoom, []string{"z", Prefix + " o"}},
	{Canvas, PrevCanvas, []string{"[", "g T"}},
	{Canvas, NextCanvas, []string{"]", "g t"}},
	{Canvas, SplitRight, []string{Prefix + " v", Prefix + " |"}},
	{Canvas, SplitBelow, []string{Prefix + " s"}},
	{Canvas, CloseWidget, []string{Prefix + " c", Prefix + " q", Prefix + " x"}},
	{Canvas, NarrowWidget, []string{Prefix + " <"}},
	{Canvas, WidenWidget, []string{Prefix + " >"}},
	{Canvas, ShortenWidget, []string{Prefix + " -"}},
	{Canvas, HeightenWidget, []string{Prefix + " +"}},
	{Canvas, CanvasPicker, []string{Prefix + " t"}},
	{Canvas, NewCanvas, []string{Prefix + " T"}},

	// In a window these do nothing, but for the one that asks about closing a
	// widget. Without them the q alone would count there, and quit.
	{Global, CloseWidget, []string{Prefix + " c", Prefix + " q", Prefix + " x"}},
}

var vim = sync.OnceValue(func() Keymap {
	same := func(a, b entry) bool { return a.context == b.context && a.action == b.action }
	var entries []entry
	for _, e := range standardBindings {
		if !slices.ContainsFunc(vimChanges, func(c entry) bool { return same(c, e) }) {
			entries = append(entries, e)
		}
	}
	k := build("vim", append(entries, vimChanges...))
	k.likeVim = true
	return k
})

// Vim returns the vim keymap: the standard one with the keys of Vim's normal
// mode that have a meaning here, and [Keymap.LikeVim] set.
func Vim() Keymap { return vim() }
