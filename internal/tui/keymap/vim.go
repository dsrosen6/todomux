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
	// esc saves what a field holds, and only ctrl+c drops what was typed. A
	// prompt still cancels on both. While a field has modes, esc comes here
	// from normal mode only: the field takes it in the others.
	{Editing, LeaveEdit, []string{"esc"}},
	{Editing, CancelEdit, []string{"ctrl+c"}},

	// o adds in every list, as it does a task, and a, which edits a task,
	// does nothing in the others.
	{ManagerList, AddItem, []string{"o"}},
	{CanvasList, AddItem, []string{"o"}},
	{ViewForm, AddItem, []string{"o"}},
	{OptionEditor, AddItem, []string{"o"}},
	{CollectionForm, AddItem, []string{"o"}},
	{CollectionForm, EditOptions, []string{"g o"}},

	// J and K are shift+down and shift+up in a list as on the canvas, where
	// both move the focus.
	{ManagerList, MoveItemDown, []string{"shift+down", "J"}},
	{ManagerList, MoveItemUp, []string{"shift+up", "K"}},
	{CanvasList, MoveItemDown, []string{"shift+down", "J"}},
	{CanvasList, MoveItemUp, []string{"shift+up", "K"}},
	{ViewForm, MoveItemDown, []string{"shift+down", "J"}},
	{ViewForm, MoveItemUp, []string{"shift+up", "K"}},
	{OptionEditor, MoveItemDown, []string{"shift+down", "J"}},
	{OptionEditor, MoveItemUp, []string{"shift+up", "K"}},
	{CollectionForm, MoveItemDown, []string{"shift+down", "J"}},
	{CollectionForm, MoveItemUp, []string{"shift+up", "K"}},

	// A single d never deletes anything, unless tasks are selected.
	{ConfigProblems, RemoveLines, []string{"d d", "delete"}},
	{ManagerList, DeleteItem, []string{"d d", "delete"}},
	{CanvasList, DeleteItem, []string{"d d", "delete"}},
	{TrashList, DeleteItem, []string{"d d", "delete"}},
	{ViewForm, DeleteItem, []string{"d d", "delete"}},
	{OptionEditor, DeleteItem, []string{"d d", "delete"}},
	{CollectionForm, DeleteItem, []string{"d d", "delete"}},

	{TaskPage, EditAtStart, []string{"i"}},
	{TaskPage, EditAtEnd, []string{"a"}},
	{TaskPage, ClearEdit, []string{"c c"}},
	{TaskPage, DeleteTask, []string{"d d", "delete"}},
	{TaskPage, Copy, []string{"y y"}},
	{TaskPage, OpenLink, []string{"g x"}},

	{Selecting, EndSelection, []string{"esc", "V"}},

	{Checklist, EditTask, []string{"e"}},
	{Checklist, EditAtStart, []string{"i"}},
	{Checklist, EditAtEnd, []string{"a"}},
	{Checklist, ClearEdit, []string{"c c"}},
	{Checklist, AddTask, []string{"o"}},
	{Checklist, DeleteTask, []string{"d d", "delete"}},
	{Checklist, OpenTask, []string{"enter"}},
	{Checklist, OpenLink, []string{"g x"}},
	{Checklist, Copy, []string{"y y"}},
	{Checklist, NextMatch, []string{"n"}},
	{Checklist, PrevMatch, []string{"N"}},
	{Checklist, DeleteDown, []string{"d j"}},
	{Checklist, DeleteUp, []string{"d k"}},
	{Checklist, DeleteToTop, []string{"d g g"}},
	{Checklist, DeleteToBottom, []string{"d G"}},
	{Checklist, CopyDown, []string{"y j"}},
	{Checklist, CopyUp, []string{"y k"}},
	{Checklist, CopyToTop, []string{"y g g"}},
	{Checklist, CopyToBottom, []string{"y G"}},
	{Checklist, Put, []string{"p"}},
	{Checklist, PutAbove, []string{"P"}},
	{Checklist, SelectTasks, []string{"V"}},

	{Table, FirstColumn, []string{"0"}},
	{Table, LastColumn, []string{"$"}},
	{Table, EditCell, []string{"e"}},
	{Table, EditAtStart, []string{"i"}},
	{Table, EditAtEnd, []string{"a"}},
	{Table, ClearEdit, []string{"c c"}},
	{Table, AddTask, []string{"o"}},
	{Table, DeleteTask, []string{"d d", "delete"}},
	{Table, OpenTask, []string{"enter"}},
	{Table, OpenLink, []string{"g x"}},
	{Table, Copy, []string{"y y"}},
	{Table, NextMatch, []string{"n"}},
	{Table, PrevMatch, []string{"N"}},
	{Table, DeleteDown, []string{"d j"}},
	{Table, DeleteUp, []string{"d k"}},
	{Table, DeleteToTop, []string{"d g g"}},
	{Table, DeleteToBottom, []string{"d G"}},
	{Table, CopyDown, []string{"y j"}},
	{Table, CopyUp, []string{"y k"}},
	{Table, CopyToTop, []string{"y g g"}},
	{Table, CopyToBottom, []string{"y G"}},
	{Table, Put, []string{"p"}},
	{Table, PutAbove, []string{"P"}},
	{Table, SelectTasks, []string{"V"}},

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
	// widget. Without them the q alone would count there, and close it.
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
