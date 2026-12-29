package keymap

import (
	"fmt"
	"strings"
	"sync"
)

// Prefix is the prefix key for canvas actions, in every keymap.
const Prefix = "ctrl+w"

// An entry binds one action in one context to one or more key sequences. The
// built-in keymaps are lists of them.
type entry struct {
	context Context
	action  Action
	keys    []string
}

// standardBindings is the standard keymap as data.
var standardBindings = []entry{
	// Text editing. Unbound keys go to the text field. ctrl+c drops what was
	// typed, or cancels, in every text context, so that it never quits the app
	// by surprise.
	{Editing, SaveEdit, []string{"enter"}},
	{Editing, SaveEditNext, []string{"tab"}},
	{Editing, CancelEdit, []string{"esc", "ctrl+c"}},
	{Editing, DeleteWord, []string{"ctrl+w"}},
	{Editing, DeleteToStart, []string{"ctrl+u"}},

	{Prompt, SaveEdit, []string{"enter"}},
	{Prompt, SaveEditNext, []string{"tab"}},
	{Prompt, CancelEdit, []string{"esc", "ctrl+c"}},
	{Prompt, DeleteWord, []string{"ctrl+w"}},
	{Prompt, DeleteToStart, []string{"ctrl+u"}},

	// Text of several lines: enter breaks the line, and esc saves too.
	{EditingLines, SaveEdit, []string{"ctrl+s", "esc"}},
	{EditingLines, CancelEdit, []string{"ctrl+c"}},
	{EditingLines, DeleteWord, []string{"ctrl+w"}},
	{EditingLines, DeleteToStart, []string{"ctrl+u"}},

	// The command palette: typing searches, and these move through
	// and run the list.
	{CommandPalette, Select, []string{"enter"}},
	{CommandPalette, CursorUp, []string{"up", "ctrl+p"}},
	{CommandPalette, CursorDown, []string{"down", "ctrl+n"}},
	{CommandPalette, CursorPageUp, []string{"pgup"}},
	{CommandPalette, CursorPageDown, []string{"pgdown"}},
	{CommandPalette, Cancel, []string{"esc", "ctrl+c"}},
	{CommandPalette, DeleteWord, []string{"ctrl+w"}},
	{CommandPalette, DeleteToStart, []string{"ctrl+u"}},

	// Searching a list: typing searches, and up and down move through the
	// rows meanwhile.
	{Searching, SaveEdit, []string{"enter"}},
	{Searching, CancelEdit, []string{"esc", "ctrl+c"}},
	{Searching, CursorUp, []string{"up"}},
	{Searching, CursorDown, []string{"down"}},
	{Searching, DeleteWord, []string{"ctrl+w"}},
	{Searching, DeleteToStart, []string{"ctrl+u"}},

	// An option picker: typing filters, and these move through and choose
	// the options. home and end are the list's, as the text is short.
	{OptionFilter, Select, []string{"enter"}},
	{OptionFilter, CursorUp, []string{"up"}},
	{OptionFilter, CursorDown, []string{"down"}},
	{OptionFilter, CursorTop, []string{"home"}},
	{OptionFilter, CursorBottom, []string{"end"}},
	{OptionFilter, CursorPageUp, []string{"pgup"}},
	{OptionFilter, CursorPageDown, []string{"pgdown"}},
	{OptionFilter, Cancel, []string{"esc", "ctrl+c"}},
	{OptionFilter, DeleteWord, []string{"ctrl+w"}},
	{OptionFilter, DeleteToStart, []string{"ctrl+u"}},

	// The Server connection dialog's fields.
	{ServerForm, Select, []string{"enter"}},
	{ServerForm, CursorUp, []string{"up", "shift+tab"}},
	{ServerForm, CursorDown, []string{"down", "tab"}},
	{ServerForm, Cancel, []string{"esc", "ctrl+c"}},
	{ServerForm, DeleteWord, []string{"ctrl+w"}},
	{ServerForm, DeleteToStart, []string{"ctrl+u"}},

	// Connecting an assistant.
	{AssistantSetup, Copy, []string{"y", "enter"}},

	// What is ignored of the config file.
	{ConfigProblems, RemoveLines, []string{"d", "delete"}},

	// Overlays.
	{Confirm, ConfirmYes, []string{"y"}},
	{Confirm, ConfirmNo, []string{"n"}},
	{SettingsMenu, CycleSetting, []string{"enter", "space"}},
	{SettingsMenu, PrevChoice, []string{"left", "h"}},
	{SettingsMenu, NextChoice, []string{"right", "l"}},
	{SettingsMenu, FilterItems, []string{"/"}},
	{ThemeList, Select, []string{"enter", "space"}},
	{ManagerList, AddItem, []string{"a"}},
	{ManagerList, RenameItem, []string{"r"}},
	{ManagerList, DeleteItem, []string{"d", "delete"}},
	{ManagerList, MoveItemUp, []string{"shift+up"}},
	{ManagerList, MoveItemDown, []string{"shift+down"}},
	{ManagerList, FilterItems, []string{"/"}},
	{HelpPage, FilterItems, []string{"/"}},
	{CanvasList, AddItem, []string{"a"}},
	{CanvasList, RenameItem, []string{"r"}},
	{CanvasList, DeleteItem, []string{"d", "delete"}},
	{CanvasList, MoveItemUp, []string{"shift+up"}},
	{CanvasList, MoveItemDown, []string{"shift+down"}},
	{CanvasList, FilterItems, []string{"/"}},
	{TrashList, RestoreItem, []string{"enter"}},
	{TrashList, DeleteItem, []string{"d", "delete"}},
	{TrashList, EmptyTrash, []string{"E"}},
	{TrashList, FilterItems, []string{"/"}},
	{ViewForm, ToggleItem, []string{"space"}},
	{ViewForm, AddItem, []string{"a"}},
	{ViewForm, DeleteItem, []string{"d", "delete"}},
	{ViewForm, MoveItemUp, []string{"shift+up"}},
	{ViewForm, MoveItemDown, []string{"shift+down"}},
	{ViewForm, ColumnPin, []string{"p"}},
	{ViewForm, ColumnWrap, []string{"w"}},
	{ViewForm, PrevChoice, []string{"left", "h"}},
	{ViewForm, NextChoice, []string{"right", "l"}},
	{OptionEditor, Select, []string{"enter", "space"}},
	{OptionEditor, AddItem, []string{"a"}},
	{OptionEditor, RenameItem, []string{"r"}},
	{OptionEditor, DeleteItem, []string{"d", "delete"}},
	{OptionEditor, MoveItemUp, []string{"shift+up"}},
	{OptionEditor, MoveItemDown, []string{"shift+down"}},
	{OptionEditor, FilterItems, []string{"/"}},
	{OptionColor, SetColor, []string{"c"}},
	{Choosing, Select, []string{"enter", "space"}},
	{Searchable, FilterItems, []string{"/"}},
	{Picker, ToggleItem, []string{"space"}},
	{CollectionForm, ChangeType, []string{"t"}},
	{CollectionForm, EditOptions, []string{"o"}},
	{CollectionForm, AddItem, []string{"a"}},
	{CollectionForm, DeleteItem, []string{"d", "delete"}},
	{CollectionForm, RenameItem, []string{"r"}},
	{CollectionForm, MoveItemUp, []string{"shift+up"}},
	{CollectionForm, MoveItemDown, []string{"shift+down"}},
	{CollectionForm, FilterItems, []string{"/"}},
	{TaskPage, EditField, []string{"enter", "e"}},
	{TaskPage, ToggleCell, []string{"space"}},
	{TaskPage, DeleteTask, []string{"d", "delete"}},
	{TaskPage, CycleSize, []string{"z"}},
	{TaskPage, Copy, []string{"y"}},
	{TaskPage, OpenLink, []string{"x"}},
	{Browser, CycleSize, []string{"z"}},

	// Tasks selected in a Checklist or Table. One key is enough here, in the vim
	// keymap too, where d and y otherwise wait for how far they go.
	{Selecting, DeleteTask, []string{"d", "delete"}},
	{Selecting, Copy, []string{"y"}},
	{Selecting, EndSelection, []string{"esc", "s"}},

	// Checklist.
	{Checklist, ToggleCheck, []string{"space"}},
	{Checklist, EditTask, []string{"enter", "e"}},
	{Checklist, AddTask, []string{"a"}},
	{Checklist, DeleteTask, []string{"d", "delete"}},
	{Checklist, OpenTask, []string{"o"}},
	{Checklist, OpenLink, []string{"x"}},
	{Checklist, Copy, []string{"y"}},
	{Checklist, FilterItems, []string{"/"}},
	{Checklist, SelectTasks, []string{"s"}},

	// Table.
	{Table, CellLeft, []string{"left", "h"}},
	{Table, CellRight, []string{"right", "l"}},
	{Table, EditCell, []string{"enter", "e"}},
	{Table, ToggleCell, []string{"space"}},
	{Table, AddTask, []string{"a"}},
	{Table, DeleteTask, []string{"d", "delete"}},
	{Table, OpenTask, []string{"o"}},
	{Table, OpenLink, []string{"x"}},
	{Table, Copy, []string{"y"}},
	{Table, FilterItems, []string{"/"}},
	{Table, SelectTasks, []string{"s"}},
	{Table, ColumnMenu, []string{"m"}},
	{Table, ColumnNarrow, []string{"<"}},
	{Table, ColumnWiden, []string{">"}},
	{Table, ColumnAutoWidth, []string{"="}},

	// A Table's resize mode, entered by ColumnResize (unbound).
	{ColumnResizing, ColumnNarrow, []string{"left", "h"}},
	{ColumnResizing, ColumnWiden, []string{"right", "l"}},
	{ColumnResizing, ColumnNarrowMore, []string{"shift+left"}},
	{ColumnResizing, ColumnWidenMore, []string{"shift+right"}},
	{ColumnResizing, CellRight, []string{"tab"}},
	{ColumnResizing, CellLeft, []string{"shift+tab"}},
	{ColumnResizing, ColumnAutoWidth, []string{"="}},
	{ColumnResizing, ColumnResizeDone, []string{"enter", "esc"}},

	// Rows and lists.
	{List, CursorUp, []string{"up", "k"}},
	{List, CursorDown, []string{"down", "j"}},
	{List, CursorTop, []string{"home"}},
	{List, CursorBottom, []string{"end"}},
	{List, CursorPageUp, []string{"pgup"}},
	{List, CursorPageDown, []string{"pgdown"}},
	{List, Select, []string{"enter"}},

	// Every view type.
	{Widget, ViewSettings, []string{"v"}},
	{Widget, CollectionSettings, []string{"C"}},

	// Canvas: what is done all the time takes one key, rarer layout
	// changes go behind the prefix. Text fields above stop the walk, so
	// letters typed into a field stay letters.
	{Canvas, FocusLeft, []string{"shift+left", "H"}},
	{Canvas, FocusDown, []string{"shift+down", "J"}},
	{Canvas, FocusUp, []string{"shift+up", "K"}},
	{Canvas, FocusRight, []string{"shift+right", "L"}},
	{Canvas, Zoom, []string{"z"}},
	{Canvas, PrevCanvas, []string{"["}},
	{Canvas, NextCanvas, []string{"]"}},
	{Canvas, Manager, []string{"M"}},
	{Canvas, Settings, []string{","}},
	{Canvas, Palette, []string{":"}},
	{Canvas, SplitRight, []string{Prefix + " |"}},
	{Canvas, SplitBelow, []string{Prefix + " -"}},
	{Canvas, ResizeLeft, []string{Prefix + " shift+left"}},
	{Canvas, ResizeRight, []string{Prefix + " shift+right"}},
	{Canvas, ResizeUp, []string{Prefix + " shift+up"}},
	{Canvas, ResizeDown, []string{Prefix + " shift+down"}},
	{Canvas, EvenOut, []string{Prefix + " ="}},
	{Canvas, CloseWidget, []string{Prefix + " x"}},
	{Canvas, NewCanvas, []string{Prefix + " c"}},
	{Canvas, CanvasPicker, []string{Prefix + " s"}},
	{Canvas, RenameCanvas, []string{Prefix + " r"}},
	{Canvas, MoveCanvasLeft, []string{Prefix + " ["}},
	{Canvas, MoveCanvasRight, []string{Prefix + " ]"}},
	{Canvas, Server, []string{Prefix + " S"}},

	// With nothing open.
	{Base, Quit, []string{"q", "ctrl+c"}},

	// Global.
	{Global, FocusNext, []string{"tab"}},
	{Global, FocusPrev, []string{"shift+tab"}},
	{Global, Undo, []string{"u"}},
	{Global, Redo, []string{"ctrl+r"}},
	{Global, Help, []string{"?"}},
	// The keys that quit go back in a window, where Base isn't.
	{Global, Cancel, []string{"esc", "q", "ctrl+c"}},
}

var standard = sync.OnceValue(func() Keymap { return build("standard", standardBindings) })

// build returns the built-in keymap of entries.
func build(name string, entries []entry) Keymap {
	var bindings []Binding
	for _, e := range entries {
		for _, seq := range e.keys {
			bindings = append(bindings, Binding{Context: e.context, Keys: strings.Fields(seq), Action: e.action})
		}
	}
	k, err := New(name, bindings)
	if err != nil {
		panic(err) // a bug in the entries; the tests catch it
	}
	return k
}

// Standard returns the standard keymap.
func Standard() Keymap { return standard() }

// Presets lists the names of the built-in keymaps, the default first.
func Presets() []string { return []string{Standard().Name(), Vim().Name()} }

// Preset returns the built-in keymap with the given name.
func Preset(name string) (Keymap, error) {
	for _, k := range []Keymap{Standard(), Vim()} {
		if k.Name() == name {
			return k, nil
		}
	}
	return Keymap{}, fmt.Errorf("unknown keymap %q (want one of: %s)", name, strings.Join(Presets(), ", "))
}
