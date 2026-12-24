package keymap

// A Context is a place in the UI where a binding applies. The TUI passes a
// stack of contexts, most specific first, to each lookup: for a focused
// Checklist that is
//
//	[Checklist, List, Widget, Canvas, Base, Global]
//
// and while editing a title in it, [Editing] goes in front. A keymap with
// modes adds them as more contexts; the engine needs no change.
type Context string

// The contexts.
const (
	// Editing is a text field holding the value of something, such as a
	// title or a Table cell, or a new task's. It is a text context: keys it
	// doesn't bind go to the text field rather than to the contexts below
	// it, so printable keys are text and ctrl+w deletes a word.
	Editing Context = "editing"
	// Prompt is a text field that asks for something: the name of a new
	// column or canvas. It is a text context too.
	// Leaving one never keeps what was typed, so it is apart from Editing,
	// where a keymap may save.
	Prompt Context = "prompt"
	// EditingLines is a text field of several lines, where enter breaks
	// the line. It is a text context too.
	EditingLines Context = "editing-lines"
	// CommandPalette is the command palette's search field over its
	// list. It is a text context too, binding the keys that move
	// through and run the list itself.
	CommandPalette Context = "palette"
	// Searching is the search field over the rows of a Checklist or Table,
	// help's, or those of a list that is searched. It is a text context too,
	// binding the keys that move through the rows meanwhile.
	Searching Context = "searching"
	// OptionFilter is the filter line of a Select, Multi-select or Status
	// value's picker. It is a text context too, binding the keys that move
	// through and choose the options. While nothing is typed, Picker goes
	// in front of it for the key that toggles an option.
	OptionFilter Context = "option-filter"

	// ServerForm is the Server connection dialog's fields, for a
	// connection code and an address. It is a text context too, binding
	// the keys that move between them.
	ServerForm Context = "server"

	// AssistantSetup is the dialog that says how to connect an assistant.
	AssistantSetup Context = "assistant"

	// ConfigProblems is the window that lists what is ignored of the
	// config file.
	ConfigProblems Context = "config-problems"

	// Overlays.
	Confirm      Context = "confirm"
	SettingsMenu Context = "settings"
	// ThemeList is the list of color themes the Settings menu opens.
	ThemeList   Context = "themes"
	ManagerList Context = "manager"
	CanvasList  Context = "canvas-picker"
	// TrashList is the Trash.
	TrashList Context = "trash"
	ViewForm  Context = "view-settings"
	// OptionEditor is the list of a column's options, or of its categories
	// and statuses, being edited.
	OptionEditor Context = "option-editor"
	// OptionColor goes behind OptionEditor where the entry under the cursor
	// can have a color: anywhere but on a category.
	OptionColor Context = "option-color"
	// CollectionForm is the collection settings page.
	CollectionForm Context = "collection-settings"
	// Choosing is a list to choose one entry from, where space chooses as
	// enter does: a Table's column menu, or the types of a column.
	Choosing Context = "choosing"
	// Searchable goes behind the context of a list to choose from, or stands
	// alone for one without any, where the list is of things the user made,
	// and so can be searched: the columns or collections View settings asks
	// for, a default's options, or an empty widget's lists.
	Searchable Context = "searchable"
	// Picker is a list of options to choose for a value, in front of
	// OptionFilter while nothing is typed there, or of a default's.
	Picker Context = "picker"
	// TaskPage is the task page, browsing its fields.
	TaskPage Context = "task-page"
	// Browser is the collection browser, over its Table's contexts while
	// no menu, picker or field is open in it.
	Browser Context = "collection-browser"
	// HelpPage is the help overlay, above the keys that scroll it.
	HelpPage Context = "help"

	// View types.
	Checklist Context = "checklist"
	Table     Context = "table"
	Number    Context = "number"
	// Selecting goes in front of Checklist or Table while tasks are selected,
	// for the keys that do something else then.
	Selecting Context = "selecting"
	// ColumnResizing is a Table's resize mode. It stands alone, above
	// Canvas and Global: keys it doesn't bind do nothing on the Table.
	ColumnResizing Context = "column-resize"

	// List is cursor movement through rows: Checklist and Table rows, the
	// empty widget's view list and overlay lists.
	List Context = "list"

	// Widget holds bindings shared by every view type.
	Widget Context = "widget"

	// Canvas is a prefix context: a sequence started here waits for its
	// next key indefinitely, tmux style, rather than timing out.
	Canvas Context = "canvas"

	// Base is the bottom level, where there is nothing to go back to: the
	// canvas with no window, no widget's menu and no text field open, and the
	// Server connection dialog of a launch that has no canvas yet. It is just
	// above Global, for what may only be done there: quitting.
	Base Context = "base"

	Global Context = "global"
)

var contexts = []Context{
	Editing, Prompt, EditingLines, CommandPalette, Searching, OptionFilter, ServerForm, AssistantSetup, ConfigProblems, Confirm, SettingsMenu, ThemeList, ManagerList, CanvasList, TrashList, ViewForm, OptionEditor, OptionColor, CollectionForm, Choosing, Searchable, Picker, TaskPage, Browser, HelpPage,
	Selecting, Checklist, Table, Number, ColumnResizing, List, Widget, Canvas, Base, Global,
}

// IsText reports whether keys c doesn't bind belong to a text field.
func (c Context) IsText() bool {
	return c == Editing || c == Prompt || c == EditingLines || c == CommandPalette || c == Searching || c == OptionFilter || c == ServerForm
}

// isPrefix reports whether sequences started in c never time out.
func (c Context) isPrefix() bool { return c == Canvas }
