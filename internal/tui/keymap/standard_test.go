package keymap

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// presets returns every built-in keymap: what holds for one holds for all.
func presets(t *testing.T) []Keymap {
	t.Helper()
	var out []Keymap
	for _, name := range Presets() {
		k, err := Preset(name)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, k)
	}
	return out
}

func TestPresetBindingsNameDefinedActions(t *testing.T) {
	for _, k := range presets(t) {
		for _, b := range k.Bindings() {
			if !b.Action.Valid() {
				t.Errorf("%s: %s %q: undefined action %q", k.Name(), b.Context, b.Sequence(), b.Action)
			}
		}
	}
}

func TestPresetsBindEveryAction(t *testing.T) {
	for _, k := range presets(t) {
		bound := map[Action]bool{}
		for _, b := range k.Bindings() {
			bound[b.Action] = true
		}
		for _, a := range Actions() {
			switch _, unbound := unboundByDefault[a]; {
			case !bound[a] && !unbound:
				t.Errorf("%s: action %s has no binding", k.Name(), a)
			case bound[a] && unbound && k.Name() == "standard":
				t.Errorf("action %s is bound, but listed as unbound by default", a)
			}
		}
	}
}

func TestPresetsHaveNoConflicts(t *testing.T) {
	for _, k := range presets(t) {
		seen := map[Context]map[string]Action{}
		for _, b := range k.Bindings() {
			if seen[b.Context] == nil {
				seen[b.Context] = map[string]Action{}
			}
			for seq, other := range seen[b.Context] {
				s := b.Sequence()
				if seq == s || strings.HasPrefix(s, seq+" ") || strings.HasPrefix(seq, s+" ") {
					t.Errorf("%s: %s: %q (%s) conflicts with %q (%s)", k.Name(), b.Context, s, b.Action, seq, other)
				}
			}
			seen[b.Context][b.Sequence()] = b.Action
		}
		if _, err := New(k.Name(), k.Bindings()); err != nil {
			t.Errorf("rebuilding %s: %v", k.Name(), err)
		}
	}
}

func TestPresetsWorkInLegacyTerminals(t *testing.T) {
	for _, k := range presets(t) {
		for _, b := range k.Bindings() {
			for _, key := range b.Keys {
				if reason := legacyProblem(key); reason != "" {
					t.Errorf("%s: %s %s %q: %s", k.Name(), b.Context, b.Action, b.Sequence(), reason)
				}
			}
		}
	}
}

// notLists are the contexts with no list in them; every other one that isn't a
// text field's counts as a list, so that a new one is checked.
var notLists = []Context{Confirm, Number, ColumnResizing, Canvas, Base, Global}

// verbs are what actions do that do the same to different things. An action
// that isn't here is a verb of its own.
var verbs = map[string][]Action{
	"add": {AddItem, AddTask},
	// DeleteItem also clears a default in Collection settings, which its
	// footer calls "clear": that is deleting too, of what the row holds.
	"delete": {DeleteItem, DeleteTask, RemoveLines},
	"edit":   {EditTask, EditCell, EditField, EditAtEnd},
	// h and l are left and right wherever they are bound.
	"left":  {CellLeft, PrevChoice},
	"right": {CellRight, NextChoice},
	// The key that starts a selection ends it.
	"select": {SelectTasks, EndSelection},
}

// sharedKeys are the keys that may have two verbs, and why.
var sharedKeys = []struct {
	keymap, key string
	actions     []Action
	why         string
}{
	{"standard", "o", []Action{OpenTask, EditOptions}, "both open what the row leads to: a task's page, a column's options"},
	{"vim", "p", []Action{Put, ColumnPin}, "p puts tasks, as in Vim, and View settings lists columns, which can't be put"},
}

// TestKeysMeanOneVerbInLists pins that what a key does in one list it does in
// every other. enter and space are left out: they do the row's main thing,
// whatever that is, and the footer names it.
func TestKeysMeanOneVerbInLists(t *testing.T) {
	verb := func(a Action) string {
		for v, actions := range verbs {
			if slices.Contains(actions, a) {
				return v
			}
		}
		return string(a)
	}
	used := make([]bool, len(sharedKeys))
	for _, k := range presets(t) {
		first := map[string]Binding{}
		for _, b := range k.Bindings() {
			key := b.Sequence()
			if b.Context.IsText() || slices.Contains(notLists, b.Context) || key == "enter" || key == "space" {
				continue
			}
			f, ok := first[key]
			if !ok {
				first[key] = b
				continue
			}
			if verb(f.Action) == verb(b.Action) {
				continue
			}
			shared := false
			for i, s := range sharedKeys {
				if s.keymap == k.Name() && s.key == key && slices.Contains(s.actions, f.Action) && slices.Contains(s.actions, b.Action) {
					shared, used[i] = true, true
				}
			}
			if !shared {
				t.Errorf("%s: %q is %s in %s and %s in %s: a key means one verb in every list",
					k.Name(), b.Label(), f.Action, f.Context, b.Action, b.Context)
			}
		}
	}
	for i, s := range sharedKeys {
		if !used[i] {
			t.Errorf("%s: %q doesn't have two verbs any more: take it out of sharedKeys", s.keymap, s.key)
		}
	}
}

// TestPresetsLeaveMultiplexerKeys pins the keys that terminal multiplexers
// own: no keymap may bind one, alone or in a sequence.
func TestPresetsLeaveMultiplexerKeys(t *testing.T) {
	owned := []string{"ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l", "alt+left", "alt+down", "alt+up", "alt+right"}
	for _, k := range presets(t) {
		for _, b := range k.Bindings() {
			for _, key := range b.Keys {
				if slices.Contains(owned, key) {
					t.Errorf("%s: %s %s binds %q", k.Name(), b.Context, b.Action, b.Sequence())
				}
			}
		}
	}
}

// legacyProblem says why k doesn't work in a plain terminal or inside tmux
// without the Kitty keyboard protocol, or returns "".
func legacyProblem(k string) string {
	mods, base := splitKey(k)
	if isFunctionKey(base) {
		return "function key (macOS takes F1 to F12)"
	}
	for _, m := range []string{"meta", "hyper", "super"} {
		if slices.Contains(strings.Split(mods, "+"), m) {
			return m + " needs the Kitty protocol"
		}
	}
	switch k {
	case "shift+enter", "ctrl+enter", "ctrl+i", "ctrl+m", "ctrl+[", "ctrl+tab",
		"ctrl+backspace", "shift+backspace", "shift+space", "shift+esc", "ctrl+esc":
		return "indistinguishable without the Kitty protocol"
	}
	if mods == "ctrl+shift" && len(base) == 1 {
		return "ctrl+shift+letter is indistinguishable from ctrl+letter"
	}
	if mods == "shift" && len(base) == 1 {
		return "shifted printable keys arrive as their text (\"A\", not \"shift+a\")"
	}
	return ""
}

func TestLegacyProblem(t *testing.T) {
	tests := map[string]bool{
		"f1": true, "ctrl+f5": true, "shift+enter": true, "ctrl+i": true, "super+a": true,
		"ctrl+shift+a": true, "shift+a": true,
		"a": false, "|": false, "ctrl+w": false, "shift+up": false, "shift+tab": false, "f": false,
		"+": false, "ctrl++": false,
	}
	for k, want := range tests {
		if got := legacyProblem(k) != ""; got != want {
			t.Errorf("legacyProblem(%q) flagged = %v, want %v", k, got, want)
		}
	}
}

// TestStandardMatchesSpec pins every binding the spec lists.
func TestStandardMatchesSpec(t *testing.T) {
	editing := append([]Context{Editing}, tableStack...)
	searching := append([]Context{Searching}, tableStack...)
	tests := []struct {
		stack  []Context
		action Action
		want   []string
	}{
		{checklistStack, SplitRight, []string{"ctrl+w |"}},
		{checklistStack, SplitBelow, []string{"ctrl+w -"}},
		{checklistStack, FocusLeft, []string{"shift+left", "H"}},
		{checklistStack, FocusRight, []string{"shift+right", "L"}},
		{checklistStack, FocusUp, []string{"shift+up", "K"}},
		{checklistStack, FocusDown, []string{"shift+down", "J"}},
		{checklistStack, ResizeLeft, []string{"ctrl+w shift+left"}},
		{checklistStack, ResizeRight, []string{"ctrl+w shift+right"}},
		{checklistStack, ResizeUp, []string{"ctrl+w shift+up"}},
		{checklistStack, ResizeDown, []string{"ctrl+w shift+down"}},
		{checklistStack, EvenOut, []string{"ctrl+w ="}},
		{tableStack, EvenOut, []string{"ctrl+w ="}},
		{checklistStack, CloseWidget, []string{"ctrl+w x"}},
		{checklistStack, Zoom, []string{"z"}},
		{checklistStack, NewCanvas, []string{"ctrl+w c"}},
		{checklistStack, NextCanvas, []string{"]"}},
		{checklistStack, PrevCanvas, []string{"["}},
		{checklistStack, CanvasPicker, []string{"ctrl+w s"}},
		{checklistStack, Undo, []string{"u"}},
		{checklistStack, Redo, []string{"ctrl+r"}},
		{[]Context{TrashList, List, Global}, RestoreItem, []string{"enter"}},
		{[]Context{TrashList, List, Global}, DeleteItem, []string{"d", "delete"}},
		{[]Context{ConfigProblems, List, Global}, RemoveLines, []string{"d", "delete"}},
		{[]Context{TrashList, List, Global}, EmptyTrash, []string{"E"}},
		{[]Context{TrashList, List, Global}, FilterItems, []string{"/"}},
		{[]Context{TrashList, List, Global}, Undo, []string{"u"}},
		{checklistStack, RenameCanvas, []string{"ctrl+w r"}},
		{checklistStack, Manager, []string{"M"}},
		{checklistStack, Settings, []string{","}},
		{checklistStack, Palette, []string{":"}},
		{[]Context{CommandPalette, Global}, Select, []string{"enter"}},
		{[]Context{CommandPalette, Global}, CursorUp, []string{"up", "ctrl+p"}},
		{[]Context{CommandPalette, Global}, CursorDown, []string{"down", "ctrl+n"}},
		{[]Context{CommandPalette, Global}, Cancel, []string{"esc", "ctrl+c"}},
		{[]Context{CommandPalette, Global}, DeleteWord, []string{"ctrl+w"}},
		{[]Context{CommandPalette, Global}, Help, nil}, // ? is typed
		{checklistStack, FocusNext, []string{"tab"}},
		{checklistStack, FocusPrev, []string{"shift+tab"}},
		{checklistStack, Help, []string{"?"}},
		{checklistStack, Quit, []string{"q", "ctrl+c"}},
		{checklistStack, Cancel, []string{"esc"}},
		{checklistStack, CursorUp, []string{"up", "k"}},
		{checklistStack, CursorDown, []string{"down", "j"}},
		{checklistStack, CursorTop, []string{"home"}},
		{checklistStack, CursorBottom, []string{"end"}},
		{checklistStack, CursorPageUp, []string{"pgup"}},
		{checklistStack, CursorPageDown, []string{"pgdown"}},
		{checklistStack, ToggleCheck, []string{"space"}},
		{checklistStack, EditTask, []string{"enter", "e"}},
		{checklistStack, AddTask, []string{"a"}},
		{checklistStack, DeleteTask, []string{"d", "delete"}},
		{checklistStack, ViewSettings, []string{"v"}},
		{checklistStack, Select, nil}, // enter edits the title instead
		{checklistStack, OpenTask, []string{"o"}},
		{tableStack, OpenTask, []string{"o"}},
		{checklistStack, OpenLink, []string{"x"}},
		{tableStack, OpenLink, []string{"x"}},
		{[]Context{TaskPage, List, Global}, OpenLink, []string{"x"}},
		{tableStack, CellLeft, []string{"left", "h"}},
		{tableStack, CellRight, []string{"right", "l"}},
		{tableStack, EditCell, []string{"enter", "e"}},
		{tableStack, ToggleCell, []string{"space"}},
		{tableStack, AddTask, []string{"a"}},
		{tableStack, DeleteTask, []string{"d", "delete"}},
		{tableStack, ColumnMenu, []string{"m"}},
		{tableStack, ColumnNarrow, []string{"<"}},
		{tableStack, ColumnWiden, []string{">"}},
		{tableStack, ColumnAutoWidth, []string{"="}},
		{tableStack, ColumnResize, nil}, // unbound: for keymaps to bind
		{resizeStack, ColumnNarrow, []string{"left", "h"}},
		{resizeStack, ColumnWiden, []string{"right", "l"}},
		{resizeStack, ColumnNarrowMore, []string{"shift+left"}},
		{resizeStack, ColumnWidenMore, []string{"shift+right"}},
		{resizeStack, CellRight, []string{"tab"}},
		{resizeStack, CellLeft, []string{"shift+tab"}},
		{resizeStack, ColumnAutoWidth, []string{"="}},
		{resizeStack, ColumnResizeDone, []string{"enter", "esc"}},
		{resizeStack, FocusNext, nil},           // tab moves to the next column instead
		{resizeStack, FocusLeft, []string{"H"}}, // shift+left narrows by 5 instead
		{resizeStack, FocusUp, []string{"shift+up", "K"}},
		{[]Context{ViewForm, List, Global}, MoveItemUp, []string{"shift+up"}},
		{[]Context{ViewForm, List, Global}, FocusUp, nil},
		{[]Context{OptionEditor, List, Global}, Select, []string{"enter", "space"}},
		{[]Context{OptionEditor, List, Global}, AddItem, []string{"a"}},
		{[]Context{OptionEditor, List, Global}, DeleteItem, []string{"d", "delete"}},
		{[]Context{OptionEditor, List, Global}, MoveItemUp, []string{"shift+up"}},
		{[]Context{OptionEditor, List, Global}, MoveItemDown, []string{"shift+down"}},
		{[]Context{OptionEditor, OptionColor, List, Global}, SetColor, []string{"c"}},
		{[]Context{OptionEditor, List, Global}, SetColor, nil}, // on a category
		{[]Context{OptionEditor, List, Global}, ColumnPin, nil},
		{[]Context{OptionEditor, List, Global}, ToggleItem, nil}, // space renames, as enter does
		{[]Context{Choosing, List, Global}, Select, []string{"enter", "space"}},
		{[]Context{Choosing, List, Global}, ToggleItem, nil},
		{numberStack, ViewSettings, []string{"v"}},
		{editing, SaveEdit, []string{"enter"}},
		{editing, SaveEditNext, []string{"tab"}},
		{editing, CancelEdit, []string{"esc", "ctrl+c"}},
		{editing, DeleteWord, []string{"ctrl+w"}},
		{editing, SplitRight, nil}, // ctrl+w deletes a word instead
		{editing, CursorUp, nil},   // only a search's field moves through the rows
		{checklistStack, FilterItems, []string{"/"}},
		{tableStack, FilterItems, []string{"/"}},
		{numberStack, FilterItems, nil},
		{searching, SaveEdit, []string{"enter"}},
		{searching, CancelEdit, []string{"esc", "ctrl+c"}},
		{searching, DeleteWord, []string{"ctrl+w"}},
		{searching, Quit, nil},
		{searching, CursorUp, []string{"up"}}, // k is typed
		{searching, CursorDown, []string{"down"}},
		{searching, FilterItems, nil}, // / is typed
		{[]Context{Picker, OptionFilter, Global}, ToggleItem, []string{"space"}},
		{[]Context{OptionFilter, Global}, ToggleItem, nil}, // space is typed
		{[]Context{OptionFilter, Global}, Select, []string{"enter"}},
		{[]Context{OptionFilter, Global}, CursorUp, []string{"up"}}, // k is typed
		{[]Context{OptionFilter, Global}, CursorDown, []string{"down"}},
		{[]Context{OptionFilter, Global}, CursorTop, []string{"home"}},
		{[]Context{OptionFilter, Global}, CursorBottom, []string{"end"}},
		{[]Context{OptionFilter, Global}, Cancel, []string{"esc", "ctrl+c"}},
		{[]Context{OptionFilter, Global}, DeleteWord, []string{"ctrl+w"}},
		{[]Context{OptionFilter, Global}, Quit, nil},
		{[]Context{Picker, OptionFilter, Global}, Help, nil}, // ? is typed
		{[]Context{TaskPage, List, Global}, EditField, []string{"enter", "e"}},
		{[]Context{TaskPage, List, Global}, ToggleCell, []string{"space"}},
		{[]Context{TaskPage, List, Global}, Cancel, []string{"esc", "q", "ctrl+c"}},
		{[]Context{TaskPage, List, Global}, Quit, nil},
		{[]Context{EditingLines, TaskPage, List, Global}, CancelEdit, []string{"ctrl+c"}},
		{[]Context{EditingLines, TaskPage, List, Global}, SaveEdit, []string{"ctrl+s", "esc"}},
		{[]Context{EditingLines, TaskPage, List, Global}, DeleteWord, []string{"ctrl+w"}},
		{[]Context{EditingLines, TaskPage, List, Global}, CursorDown, nil}, // down moves in the text
		{managerStack, RenameItem, []string{"r"}},
		{managerStack, DeleteItem, []string{"d", "delete"}},
		{managerStack, AddItem, []string{"a"}},
		{managerStack, Select, []string{"enter"}},
		{[]Context{CollectionForm, List, Global}, AddItem, []string{"a"}},
		{[]Context{CollectionForm, List, Global}, EditOptions, []string{"o"}},
		{[]Context{CanvasList, List, Global}, AddItem, []string{"a"}},
		{[]Context{CanvasList, List, Global}, RenameItem, []string{"r"}},
		{[]Context{OptionEditor, List, Global}, RenameItem, []string{"r"}},
		{[]Context{ViewForm, List, Global}, DeleteItem, []string{"d", "delete"}},
		{[]Context{CollectionForm, List, Global}, DeleteItem, []string{"d", "delete"}},
		{[]Context{TaskPage, List, Global}, DeleteTask, []string{"d", "delete"}},
		{[]Context{CanvasList, List, Global}, DeleteItem, []string{"d", "delete"}},
		{[]Context{SettingsMenu, List, Global}, CycleSetting, []string{"enter", "space"}},
		{[]Context{SettingsMenu, List, Global}, PrevChoice, []string{"left", "h"}},
		{[]Context{SettingsMenu, List, Global}, NextChoice, []string{"right", "l"}},
		{[]Context{ViewForm, List, Global}, PrevChoice, []string{"left", "h"}},
		{[]Context{ViewForm, List, Global}, NextChoice, []string{"right", "l"}},
		{[]Context{Editing, ViewForm, List, Global}, NextChoice, nil}, // right moves in the text
	}
	k := Standard()
	for _, tt := range tests {
		if got := k.KeysFor(tt.action, tt.stack); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("KeysFor(%s, %v) = %q, want %q", tt.action, tt.stack, got, tt.want)
		}
	}
}

// Every text field deletes a word and back to the start of its line with the
// same keys, in every keymap.
func TestDeletingInTextFields(t *testing.T) {
	for _, k := range presets(t) {
		for _, c := range contexts {
			if !c.IsText() {
				continue
			}
			stack := []Context{c, List, Global}
			if got := k.KeysFor(DeleteWord, stack); !reflect.DeepEqual(got, []string{"ctrl+w"}) {
				t.Errorf("%s: %s deletes a word with %q", k.Name(), c, got)
			}
			if got := k.KeysFor(DeleteToStart, stack); !reflect.DeepEqual(got, []string{"ctrl+u"}) {
				t.Errorf("%s: %s deletes to the start with %q", k.Name(), c, got)
			}
		}
	}
	if got := Vim().KeysFor(HalfPageUp, []Context{List, Global}); !reflect.DeepEqual(got, []string{"ctrl+u"}) {
		t.Errorf("vim moves half a page up with %q", got)
	}
}

// TestSingleCanvasKeys pins the single keys for the canvas actions done
// all the time: they reach every view type and the empty widget, and
// never a text field, where they are text.
func TestSingleCanvasKeys(t *testing.T) {
	keys := map[string]Action{
		"[": PrevCanvas, "]": NextCanvas, "M": Manager, "z": Zoom, ",": Settings, ":": Palette,
		"shift+left": FocusLeft, "shift+down": FocusDown, "shift+up": FocusUp, "shift+right": FocusRight,
		"H": FocusLeft, "J": FocusDown, "K": FocusUp, "L": FocusRight,
	}
	emptyStack := []Context{List, Canvas, Base, Global}
	stacks := map[string][]Context{
		"checklist": checklistStack, "table": tableStack, "number": numberStack,
		"empty widget": emptyStack, "empty canvas": {Canvas, Base, Global},
	}
	for _, k := range presets(t) {
		for name, stack := range stacks {
			for key, want := range keys {
				r := NewResolver(k)
				if got := r.Feed(key, stack, time.Time{}); got.Outcome != Resolved || got.Action != want {
					t.Errorf("%s: %s: %q = %+v, want %s", k.Name(), name, key, got, want)
				}
				for _, text := range []Context{Editing, Prompt, EditingLines, CommandPalette, Searching} {
					r := NewResolver(k)
					if got := r.Feed(key, append([]Context{text}, stack...), time.Time{}); got.Outcome != Unbound {
						t.Errorf("%s: %s, %s: %q = %+v, want text", k.Name(), name, text, key, got)
					}
				}
			}
		}
	}
	k := Standard()
	for _, a := range []Action{PrevCanvas, NextCanvas, Manager, Zoom, Settings, Palette, FocusLeft, FocusDown, FocusUp, FocusRight} {
		for _, seq := range k.KeysFor(a, checklistStack) {
			if strings.HasPrefix(seq, Prefix+" ") {
				t.Errorf("%s keeps a prefixed binding %q", a, seq)
			}
		}
	}
}
