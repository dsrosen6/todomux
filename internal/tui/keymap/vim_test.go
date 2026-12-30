package keymap

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestVimMatchesSpec pins every key the vim keymap is meant to have.
func TestVimMatchesSpec(t *testing.T) {
	trash := []Context{TrashList, List, Global}
	tests := []struct {
		stack  []Context
		action Action
		want   []string
	}{
		{checklistStack, CursorTop, []string{"gg", "home"}},
		{checklistStack, CursorBottom, []string{"G", "end"}},
		{checklistStack, HalfPageDown, []string{"ctrl+d"}},
		{checklistStack, HalfPageUp, []string{"ctrl+u"}},
		{checklistStack, CursorPageDown, []string{"ctrl+f", "pgdown"}},
		{checklistStack, CursorPageUp, []string{"ctrl+b", "pgup"}},
		{checklistStack, CursorDown, []string{"down", "j"}},
		{checklistStack, EditAtStart, []string{"i"}},
		{checklistStack, EditTask, []string{"e"}},
		{checklistStack, EditAtEnd, []string{"a"}},
		{checklistStack, ClearEdit, []string{"cc"}},
		{checklistStack, AddTask, []string{"o"}},
		{checklistStack, OpenTask, []string{"enter"}},
		{checklistStack, OpenLink, []string{"gx"}},
		{tableStack, OpenLink, []string{"gx"}},
		{[]Context{TaskPage, List, Global}, OpenLink, []string{"gx"}},
		{checklistStack, DeleteTask, []string{"dd", "delete"}},
		{checklistStack, Copy, []string{"yy"}},
		{checklistStack, Undo, []string{"u"}},
		{checklistStack, ToggleCheck, []string{"space"}},
		{checklistStack, NextMatch, []string{"n"}},
		{checklistStack, PrevMatch, []string{"N"}},
		{checklistStack, DeleteDown, []string{"dj"}},
		{checklistStack, DeleteUp, []string{"dk"}},
		{checklistStack, DeleteToTop, []string{"dgg"}},
		{checklistStack, DeleteToBottom, []string{"dG"}},
		{checklistStack, CopyDown, []string{"yj"}},
		{checklistStack, CopyUp, []string{"yk"}},
		{checklistStack, CopyToTop, []string{"ygg"}},
		{checklistStack, CopyToBottom, []string{"yG"}},
		{checklistStack, Put, []string{"p"}},
		{checklistStack, PutAbove, []string{"P"}},
		{checklistStack, Redo, []string{"ctrl+r"}},
		{tableStack, DeleteDown, []string{"dj"}},
		{tableStack, DeleteUp, []string{"dk"}},
		{tableStack, DeleteToTop, []string{"dgg"}},
		{tableStack, DeleteToBottom, []string{"dG"}},
		{tableStack, CopyDown, []string{"yj"}},
		{tableStack, CopyUp, []string{"yk"}},
		{tableStack, CopyToTop, []string{"ygg"}},
		{tableStack, CopyToBottom, []string{"yG"}},
		{tableStack, Put, []string{"p"}},
		{tableStack, PutAbove, []string{"P"}},
		{checklistStack, FirstColumn, nil},
		{tableStack, FirstColumn, []string{"0"}},
		{tableStack, LastColumn, []string{"$"}},
		{tableStack, EditAtStart, []string{"i"}},
		{tableStack, EditCell, []string{"e"}},
		{tableStack, EditAtEnd, []string{"a"}},
		{tableStack, ClearEdit, []string{"cc"}},
		{tableStack, AddTask, []string{"o"}},
		{tableStack, OpenTask, []string{"enter"}},
		{tableStack, DeleteTask, []string{"dd", "delete"}},
		{tableStack, Copy, []string{"yy"}},
		{tableStack, ToggleCell, []string{"space"}},
		{tableStack, NextMatch, []string{"n"}},
		{tableStack, ColumnWiden, []string{">"}},
		{tableStack, ColumnResize, nil},

		{managerStack, DeleteItem, []string{"dd", "delete"}},
		{managerStack, CursorTop, []string{"gg", "home"}},
		{managerStack, RenameItem, []string{"r"}},
		{trash, DeleteItem, []string{"dd", "delete"}},
		{trash, RestoreItem, []string{"enter"}},
		{[]Context{ConfigProblems, List, Global}, RemoveLines, []string{"dd", "delete"}},
		{[]Context{CanvasList, List, Global}, DeleteItem, []string{"dd", "delete"}},
		{[]Context{ViewForm, List, Global}, DeleteItem, []string{"dd", "delete"}},
		{[]Context{OptionEditor, List, Global}, DeleteItem, []string{"dd", "delete"}},
		{managerStack, MoveItemDown, []string{"shift+down", "J"}},
		{managerStack, MoveItemUp, []string{"shift+up", "K"}},
		{[]Context{CanvasList, List, Global}, MoveItemDown, []string{"shift+down", "J"}},
		{[]Context{CanvasList, List, Global}, MoveItemUp, []string{"shift+up", "K"}},
		{[]Context{ViewForm, List, Global}, MoveItemDown, []string{"shift+down", "J"}},
		{[]Context{ViewForm, List, Global}, MoveItemUp, []string{"shift+up", "K"}},
		{[]Context{OptionEditor, List, Global}, MoveItemDown, []string{"shift+down", "J"}},
		{[]Context{OptionEditor, List, Global}, MoveItemUp, []string{"shift+up", "K"}},
		{[]Context{CollectionForm, List, Global}, MoveItemDown, []string{"shift+down", "J"}},
		{[]Context{CollectionForm, List, Global}, MoveItemUp, []string{"shift+up", "K"}},
		{managerStack, AddItem, []string{"o"}},
		{[]Context{CanvasList, List, Global}, AddItem, []string{"o"}},
		{[]Context{ViewForm, List, Global}, AddItem, []string{"o"}},
		{[]Context{OptionEditor, List, Global}, AddItem, []string{"o"}},
		{[]Context{CollectionForm, List, Global}, AddItem, []string{"o"}},
		{[]Context{CollectionForm, List, Global}, DeleteItem, []string{"dd", "delete"}},
		{[]Context{CollectionForm, List, Global}, EditOptions, []string{"go"}},
		{[]Context{TaskPage, List, Global}, DeleteTask, []string{"dd", "delete"}},
		{[]Context{TaskPage, List, Global}, EditField, []string{"enter", "e"}},
		{[]Context{TaskPage, List, Global}, EditAtEnd, []string{"a"}},
		{[]Context{AssistantSetup, List, Global}, Copy, []string{"y", "enter"}},

		{checklistStack, FocusLeft, []string{"shift+left", "H", "ctrl+w h"}},
		{checklistStack, FocusDown, []string{"shift+down", "J", "ctrl+w j"}},
		{checklistStack, FocusUp, []string{"shift+up", "K", "ctrl+w k"}},
		{checklistStack, FocusRight, []string{"shift+right", "L", "ctrl+w l"}},
		{checklistStack, SplitRight, []string{"ctrl+w v", "ctrl+w |"}},
		{checklistStack, SplitBelow, []string{"ctrl+w s"}},
		{checklistStack, CloseWidget, []string{"ctrl+w c", "ctrl+w q", "ctrl+w x"}},
		{checklistStack, Zoom, []string{"z", "ctrl+w o"}},
		{checklistStack, NarrowWidget, []string{"ctrl+w <"}},
		{checklistStack, WidenWidget, []string{"ctrl+w >"}},
		{checklistStack, ShortenWidget, []string{"ctrl+w -"}},
		{checklistStack, HeightenWidget, []string{"ctrl+w +"}},
		{checklistStack, ResizeLeft, []string{"ctrl+w shift+left"}},
		{checklistStack, EvenOut, []string{"ctrl+w ="}},
		{checklistStack, NextCanvas, []string{"]", "gt"}},
		{checklistStack, PrevCanvas, []string{"[", "gT"}},
		{numberStack, NextCanvas, []string{"]", "gt"}},
		{checklistStack, CanvasPicker, []string{"ctrl+w t"}},
		{checklistStack, NewCanvas, []string{"ctrl+w T"}},
		{checklistStack, RenameCanvas, []string{"ctrl+w r"}},

		{editingStack, SaveEdit, []string{"enter"}},
		{editingStack, LeaveEdit, []string{"esc"}},
		{editingStack, CancelEdit, []string{"ctrl+c"}},
		{editingStack, Quit, nil},
		{[]Context{Prompt, Global}, CancelEdit, []string{"esc", "ctrl+c"}},
		{[]Context{EditingLines, Global}, SaveEdit, []string{"ctrl+s", "esc"}},
		{[]Context{EditingLines, Global}, CancelEdit, []string{"ctrl+c"}},
		{[]Context{Searching, Global}, CancelEdit, []string{"esc", "ctrl+c"}},
		{[]Context{CommandPalette, Global}, Cancel, []string{"esc", "ctrl+c"}},
		{[]Context{Picker, OptionFilter, Global}, Cancel, []string{"esc", "ctrl+c"}},
		{[]Context{OptionFilter, Global}, Cancel, []string{"esc", "ctrl+c"}},
		{[]Context{ServerForm, Global}, Cancel, []string{"esc", "ctrl+c"}},
		{checklistStack, Quit, []string{"q", "ctrl+c"}},
	}
	for _, tt := range tests {
		if got := Vim().KeysFor(tt.action, tt.stack); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("KeysFor(%s, %v) = %q, want %q", tt.action, tt.stack, got, tt.want)
		}
	}
}

// TestVimKeepsTheRest pins which standard keys the vim keymap takes away, so
// that none goes unnoticed.
func TestVimKeepsTheRest(t *testing.T) {
	id := func(b Binding) string { return string(b.Context) + " " + string(b.Action) + " " + b.Label() }
	var has, gone []string
	for _, b := range Vim().Bindings() {
		has = append(has, id(b))
	}
	for _, b := range Standard().Bindings() {
		if s := id(b); !slices.Contains(has, s) {
			gone = append(gone, s)
		}
	}
	want := []string{
		"editing edit.cancel esc",
		"config-problems config.remove-lines d",
		"manager item.add a", "manager item.delete d", "canvas-picker item.add a", "canvas-picker item.delete d", "trash item.delete d",
		"view-settings item.add a", "view-settings item.delete d", "option-editor item.add a", "option-editor item.delete d",
		"collection-settings column.options o", "collection-settings item.add a", "collection-settings item.delete d",
		"task-page task.delete d", "task-page clipboard.copy y", "task-page task.open-link x",
		"selecting selection.end s",
		"checklist task.edit enter", "checklist task.add a", "checklist task.delete d", "checklist task.open o", "checklist task.open-link x", "checklist clipboard.copy y", "checklist task.select s",
		"table cell.edit enter", "table task.add a", "table task.delete d", "table task.open o", "table task.open-link x", "table clipboard.copy y", "table task.select s",
		"canvas canvas.split-below ctrl+w -", "canvas canvas.new ctrl+w c", "canvas canvas.picker ctrl+w s",
	}
	if !reflect.DeepEqual(gone, want) {
		t.Errorf("standard keys gone:\n%s\nwant:\n%s", strings.Join(gone, "\n"), strings.Join(want, "\n"))
	}
}

// TestCtrlCInTextFields pins that ctrl+c never quits from a text field,
// whichever context the field has and whatever is under it: it cancels.
func TestCtrlCInTextFields(t *testing.T) {
	for _, k := range presets(t) {
		for _, c := range contexts {
			if !c.IsText() {
				continue
			}
			got := NewResolver(k).Feed("ctrl+c", append([]Context{c}, checklistStack...), time.Time{})
			if got != resolved(CancelEdit) && got != resolved(Cancel) {
				t.Errorf("%s: ctrl+c in %s = %+v, want it to cancel: give the context an entry in standardBindings", k.Name(), c, got)
			}
		}
	}
}

func TestVimResolves(t *testing.T) {
	t0 := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	collection := []Context{CollectionForm, List, Global}
	tests := []struct {
		name  string
		stack []Context
		steps []step
	}{
		{"0 goes on with a count", tableStack, []step{
			{key: "1", want: pending()}, {key: "0", want: pending()}, {key: "j", want: counted(CursorDown, 10)},
		}},
		{"0 alone is the first column", tableStack, []step{{key: "0", want: resolved(FirstColumn)}}},
		{"0 after a counted move is the first column", tableStack, []step{
			{key: "2", want: pending()}, {key: "j", want: counted(CursorDown, 2)}, {key: "0", want: resolved(FirstColumn)},
		}},
		{"a count before 0 in a sequence stays", tableStack, []step{
			{key: "3", want: pending()}, {key: "d", want: pending()}, {key: "0", want: discarded()}, {key: "0", want: resolved(FirstColumn)},
		}},
		{"0 is text in a field", tableEditStack, []step{{key: "0", want: unbound()}}},
		{"a single d does nothing", checklistStack, []step{
			{key: "d", want: pending()}, {key: "l", want: discarded()}, {key: "j", want: resolved(CursorDown)},
		}},
		{"d waits for its motion", checklistStack, []step{
			{key: "d", want: pending()}, {key: "j", at: time.Hour, want: resolved(DeleteDown)},
		}},
		{"esc drops a d", checklistStack, []step{
			{key: "d", want: pending()}, {key: "esc", want: discarded()}, {key: "j", want: resolved(CursorDown)},
		}},
		{"d3j", checklistStack, []step{
			{key: "d", want: pending()}, {key: "3", want: pending()}, {key: "j", want: counted(DeleteDown, 3)}, {key: "j", want: resolved(CursorDown)},
		}},
		{"3dj", tableStack, []step{
			{key: "3", want: pending()}, {key: "d", want: pending()}, {key: "j", want: counted(DeleteDown, 3)},
		}},
		{"2y10k", tableStack, []step{
			{key: "2", want: pending()}, {key: "y", want: pending()}, {key: "1", want: pending()}, {key: "0", want: pending()},
			{key: "k", want: counted(CopyUp, 20)},
		}},
		{"d3d", checklistStack, []step{
			{key: "d", want: pending()}, {key: "3", want: pending()}, {key: "d", want: counted(DeleteTask, 3)},
		}},
		{"d3gg", checklistStack, []step{
			{key: "d", want: pending()}, {key: "3", want: pending()}, {key: "g", want: pending()}, {key: "g", want: counted(DeleteToTop, 3)},
		}},
		{"no count goes inside a motion", checklistStack, []step{
			{key: "d", want: pending()}, {key: "g", want: pending()}, {key: "3", want: discarded()},
		}},
		{"esc drops a motion's count", checklistStack, []step{
			{key: "d", want: pending()}, {key: "3", want: pending()}, {key: "esc", want: discarded()}, {key: "j", want: resolved(CursorDown)},
		}},
		{"no motions on what isn't a task", managerStack, []step{
			{key: "d", want: pending()}, {key: "3", want: discarded()}, {key: "d", want: pending()}, {key: "j", want: discarded()},
		}},
		{"a d left alone is forgotten", managerStack, []step{
			{key: "d", want: pending()}, {key: "d", at: time.Second, want: pending()}, {key: "d", at: time.Second, want: resolved(DeleteItem)},
		}},
		{"3dd", checklistStack, []step{
			{key: "3", want: pending()}, {key: "d", want: pending()}, {key: "d", want: counted(DeleteTask, 3)},
		}},
		{"gt over a list", checklistStack, []step{{key: "g", want: pending()}, {key: "t", want: resolved(NextCanvas)}}},
		{"gT on a Number", numberStack, []step{{key: "g", want: pending()}, {key: "T", want: resolved(PrevCanvas)}}},
		{"gg", checklistStack, []step{{key: "g", want: pending()}, {key: "g", want: resolved(CursorTop)}}},
		{"go in Collection settings", collection, []step{{key: "g", want: pending()}, {key: "o", want: resolved(EditOptions)}}},
		{"gg in Collection settings", collection, []step{{key: "g", want: pending()}, {key: "g", want: resolved(CursorTop)}}},
		{"o in Collection settings", collection, []step{{key: "o", want: resolved(AddItem)}}},
		{"5 ctrl+w >", tableStack, []step{
			{key: "5", want: pending()}, {key: "ctrl+w", want: pending()}, {key: ">", want: counted(WidenWidget, 5)},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewResolver(Vim())
			for i, s := range tt.steps {
				if got := r.Feed(s.key, tt.stack, t0.Add(s.at)); got != s.want {
					t.Fatalf("step %d (%q): got %+v, want %+v", i, s.key, got, s.want)
				}
			}
		})
	}
}

// TestPendingMotion pins what the footer shows of a motion being typed.
func TestPendingMotion(t *testing.T) {
	r := NewResolver(Vim())
	for i, want := range []string{"2", "2 d", "2 d 3", "2 d 3 g", ""} {
		r.Feed([]string{"2", "d", "3", "g", "g"}[i], checklistStack, time.Time{})
		if got := r.Pending(); got != want {
			t.Errorf("Pending() = %q, want %q", got, want)
		}
	}
	if _, ok := r.Deadline(); ok {
		t.Error("a deadline with nothing pending")
	}
}

// TestVimDeletesWithTwoKeys pins that a single d never deletes anything but the
// tasks selected.
func TestVimDeletesWithTwoKeys(t *testing.T) {
	for _, b := range Vim().Bindings() {
		if b.Sequence() == "d" && b.Context != Selecting {
			t.Errorf("%s: d does %s", b.Context, b.Action)
		}
	}
}

func TestVimWithOverrides(t *testing.T) {
	k, err := Vim().WithOverrides(map[string][]string{"task.add": {"A"}, "cursor.row": {"t"}, "edit.start": {"I"}})
	if err != nil {
		t.Fatal(err)
	}
	if !k.LikeVim() {
		t.Error("the user's keys take LikeVim away")
	}
	wantKeys(t, k, AddTask, checklistStack, "A")
	wantKeys(t, k, CursorRow, checklistStack, "t")
	wantKeys(t, k, EditAtStart, tableStack, "I")

	// The standard keymap can have what only vim binds, in every context.
	k, err = Standard().WithOverrides(map[string][]string{"edit.start": {"I"}})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, k, EditAtStart, checklistStack, "I")
	wantKeys(t, k, EditAtStart, tableStack, "I")
}

// A bad override, whether on its own or for a key that is taken, leaves the
// rest of the vim keymap as it is, and what follows from it.
func TestVimWithBadOverrides(t *testing.T) {
	k, bad := Vim().WithGoodOverrides(map[string][]string{"task.add": {"i"}, "edit.start": {"ctlr+x"}, "search.next": {"f"}})
	if len(bad) != 1 || bad["edit.start"] == nil {
		t.Errorf("bad = %v, want edit.start alone", bad)
	}
	k, bad = k.WithGoodOverrides(map[string][]string{"task.add": {"d"}})
	if len(bad) != 1 {
		t.Errorf("bad = %v, want task.add, whose d starts dd", bad)
	}
	if !k.LikeVim() {
		t.Error("the keymap isn't like Vim anymore")
	}
	wantKeys(t, k, NextMatch, checklistStack, "f")
	wantKeys(t, k, DeleteTask, checklistStack, "dd", "delete")
}
