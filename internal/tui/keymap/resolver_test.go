package keymap

import (
	"testing"
	"time"
)

var (
	checklistStack = []Context{Checklist, List, Widget, Canvas, Base, Global}
	tableStack     = []Context{Table, List, Widget, Canvas, Base, Global}
	resizeStack    = []Context{ColumnResizing, Canvas, Base, Global}
	numberStack    = []Context{Number, Widget, Canvas, Base, Global}
	emptyStack     = []Context{List, Canvas, Base, Global}
	managerStack   = []Context{ManagerList, List, Global}
	confirmStack   = []Context{Confirm, Global}
	editingStack   = append([]Context{Editing}, checklistStack...)
	tableEditStack = append([]Context{Editing}, tableStack...)
)

// step is one key press, at an offset from the start of the test, and what
// it should resolve to.
type step struct {
	key  string
	at   time.Duration
	want Result
}

func resolved(a Action) Result       { return Result{Outcome: Resolved, Action: a} }
func counted(a Action, n int) Result { return Result{Outcome: Resolved, Action: a, Count: n} }
func pending() Result                { return Result{Outcome: Pending} }
func unbound() Result                { return Result{Outcome: Unbound} }
func discarded() Result              { return Result{Outcome: Discarded} }

func TestResolver(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		stack []Context
		steps []step
	}{
		// Single keys through the context stack.
		{"checklist space toggles done", checklistStack, []step{{key: "space", want: resolved(ToggleCheck)}}},
		{"checklist enter edits title, shadowing list select", checklistStack, []step{{key: "enter", want: resolved(EditTask)}}},
		{"checklist e edits title", checklistStack, []step{{key: "e", want: resolved(EditTask)}}},
		{"checklist j moves down", checklistStack, []step{{key: "j", want: resolved(CursorDown)}}},
		{"checklist delete key deletes", checklistStack, []step{{key: "delete", want: resolved(DeleteTask)}}},
		{"checklist v opens view settings", checklistStack, []step{{key: "v", want: resolved(ViewSettings)}}},
		{"checklist tab cycles focus", checklistStack, []step{{key: "tab", want: resolved(FocusNext)}}},
		{"checklist shift+tab cycles back", checklistStack, []step{{key: "shift+tab", want: resolved(FocusPrev)}}},
		{"checklist ? opens help", checklistStack, []step{{key: "?", want: resolved(Help)}}},
		{"checklist q quits", checklistStack, []step{{key: "q", want: resolved(Quit)}}},
		{"checklist unbound key", checklistStack, []step{{key: "x", want: unbound()}}},
		{"table left moves cell", tableStack, []step{{key: "left", want: resolved(CellLeft)}}},
		{"table up moves row", tableStack, []step{{key: "up", want: resolved(CursorUp)}}},
		{"table enter edits cell", tableStack, []step{{key: "enter", want: resolved(EditCell)}}},
		{"table space toggles checkbox", tableStack, []step{{key: "space", want: resolved(ToggleCell)}}},
		{"table m opens column menu", tableStack, []step{{key: "m", want: resolved(ColumnMenu)}}},
		{"number v opens view settings", numberStack, []step{{key: "v", want: resolved(ViewSettings)}}},
		{"number has no rows", numberStack, []step{{key: "j", want: unbound()}}},
		{"number has no toggle", numberStack, []step{{key: "space", want: unbound()}}},
		{"empty widget enter selects", emptyStack, []step{{key: "enter", want: resolved(Select)}}},
		{"empty widget has no view settings", emptyStack, []step{{key: "v", want: unbound()}}},
		{"manager d deletes", managerStack, []step{{key: "d", want: resolved(DeleteItem)}}},
		{"manager r renames", managerStack, []step{{key: "r", want: resolved(RenameItem)}}},
		{"manager enter assigns", managerStack, []step{{key: "enter", want: resolved(Select)}}},
		{"confirm y", confirmStack, []step{{key: "y", want: resolved(ConfirmYes)}}},
		{"confirm esc cancels", confirmStack, []step{{key: "esc", want: resolved(Cancel)}}},

		// The prefix.
		{"prefix then key", checklistStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "|", want: resolved(SplitRight)},
		}},
		{"prefix then shift+arrow resizes", tableStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "shift+left", want: resolved(ResizeLeft)},
		}},
		{"prefix then shift+arrow resizes, not the focus", tableStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "shift+right", want: resolved(ResizeRight)},
		}},
		{"shift+arrow focuses, the arrow moves the table cell", tableStack, []step{
			{key: "shift+right", want: resolved(FocusRight)},
			{key: "right", want: resolved(CellRight)},
		}},
		{"prefix waits indefinitely", checklistStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "s", at: time.Hour, want: resolved(CanvasPicker)},
		}},
		{"esc clears the prefix, then cancels", checklistStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "esc", want: discarded()},
			{key: "esc", want: resolved(Cancel)},
		}},
		{"unbound key after prefix is swallowed", checklistStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "space", want: discarded()},
			{key: "space", want: resolved(ToggleCheck)},
		}},
		{"prefix works from the empty widget", emptyStack, []step{
			{key: "ctrl+w", want: pending()},
			{key: "-", want: resolved(SplitBelow)},
		}},

		// Counts.
		{"count before motion", checklistStack, []step{
			{key: "5", want: pending()},
			{key: "j", want: counted(CursorDown, 5)},
		}},
		{"multi-digit count with zero", checklistStack, []step{
			{key: "1", want: pending()},
			{key: "0", want: pending()},
			{key: "k", want: counted(CursorUp, 10)},
		}},
		{"zero alone is not a count", checklistStack, []step{{key: "0", want: unbound()}}},
		{"count is dropped by an unbound key", checklistStack, []step{
			{key: "3", want: pending()},
			{key: "x", want: unbound()},
			{key: "j", want: resolved(CursorDown)},
		}},
		{"count before the prefix", checklistStack, []step{
			{key: "2", want: pending()},
			{key: "ctrl+w", want: pending()},
			{key: "c", want: counted(NewCanvas, 2)},
		}},
		{"count is consumed by the action", checklistStack, []step{
			{key: "4", want: pending()},
			{key: "j", want: counted(CursorDown, 4)},
			{key: "j", want: resolved(CursorDown)},
		}},

		// Text editing wins.
		{"ctrl+w deletes a word while editing", editingStack, []step{{key: "ctrl+w", want: resolved(DeleteWord)}}},
		{"printable keys are text while editing", editingStack, []step{{key: "q", want: unbound()}}},
		{"space is text while editing", editingStack, []step{{key: "space", want: unbound()}}},
		{"digits are text while editing", editingStack, []step{
			{key: "5", want: unbound()},
			{key: "enter", want: resolved(SaveEdit)},
		}},
		{"esc cancels the edit", editingStack, []step{{key: "esc", want: resolved(CancelEdit)}}},
		{"arrows go to the text field, not the table", tableEditStack, []step{{key: "left", want: unbound()}}},
		{"tab saves and moves right", tableEditStack, []step{{key: "tab", want: resolved(SaveEditNext)}}},
		{"ctrl+c cancels the edit", editingStack, []step{{key: "ctrl+c", want: resolved(CancelEdit)}}},
		{"q goes back in a window", managerStack, []step{{key: "q", want: resolved(Cancel)}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewResolver(Standard())
			for i, s := range tt.steps {
				if got := r.Feed(s.key, tt.stack, t0.Add(s.at)); got != s.want {
					t.Fatalf("step %d (%q): got %+v, want %+v", i, s.key, got, s.want)
				}
			}
		})
	}
}

func TestResolverPending(t *testing.T) {
	now := time.Now()
	r := NewResolver(Standard())
	check := func(want string) {
		t.Helper()
		if got := r.Pending(); got != want {
			t.Fatalf("Pending() = %q, want %q", got, want)
		}
	}
	check("")
	r.Feed("3", checklistStack, now)
	check("3")
	r.Feed("ctrl+w", checklistStack, now)
	check("3 ctrl+w")
	r.Feed("z", checklistStack, now)
	check("")
	r.Feed("ctrl+w", checklistStack, now)
	check("ctrl+w")
	r.Reset()
	check("")
}

// timeoutKeymap has a non-prefix sequence, as a vim keymap would.
func timeoutKeymap(t *testing.T) Keymap {
	t.Helper()
	k, err := New("test", []Binding{
		{Context: List, Keys: []string{"g", "g"}, Action: CursorTop},
		{Context: List, Keys: []string{"j"}, Action: CursorDown},
		{Context: Canvas, Keys: []string{"ctrl+w", "x"}, Action: CloseWidget},
	})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestResolverTimeout(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	stack := []Context{List, Canvas, Base, Global}
	tests := []struct {
		name  string
		steps []step
	}{
		{"within the timeout", []step{
			{key: "g", want: pending()},
			{key: "g", at: 999 * time.Millisecond, want: resolved(CursorTop)},
		}},
		{"after the timeout the sequence restarts", []step{
			{key: "g", want: pending()},
			{key: "g", at: time.Second, want: pending()},
			{key: "g", at: 1500 * time.Millisecond, want: resolved(CursorTop)},
		}},
		{"after the timeout the next key stands alone", []step{
			{key: "g", want: pending()},
			{key: "j", at: 2 * time.Second, want: resolved(CursorDown)},
		}},
		{"timeout drops the count too", []step{
			{key: "3", want: pending()},
			{key: "g", want: pending()},
			{key: "j", at: 2 * time.Second, want: resolved(CursorDown)},
		}},
		{"a pending count alone never times out", []step{
			{key: "3", want: pending()},
			{key: "j", at: time.Hour, want: counted(CursorDown, 3)},
		}},
		{"the prefix never times out", []step{
			{key: "ctrl+w", want: pending()},
			{key: "x", at: time.Hour, want: resolved(CloseWidget)},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewResolver(timeoutKeymap(t))
			for i, s := range tt.steps {
				if got := r.Feed(s.key, stack, t0.Add(s.at)); got != s.want {
					t.Fatalf("step %d (%q): got %+v, want %+v", i, s.key, got, s.want)
				}
			}
		})
	}
}

func TestResolverDeadlineAndExpire(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	stack := []Context{List, Canvas, Base, Global}
	r := NewResolver(timeoutKeymap(t))

	if _, ok := r.Deadline(); ok {
		t.Fatal("Deadline() ok with nothing pending")
	}
	r.Feed("g", stack, t0)
	d, ok := r.Deadline()
	if !ok || !d.Equal(t0.Add(SequenceTimeout)) {
		t.Fatalf("Deadline() = %v, %v; want %v, true", d, ok, t0.Add(SequenceTimeout))
	}
	if r.Expire(t0.Add(999 * time.Millisecond)) {
		t.Fatal("Expire before the deadline returned true")
	}
	if got := r.Pending(); got != "g" {
		t.Fatalf("Pending() = %q, want %q", got, "g")
	}
	if !r.Expire(t0.Add(time.Second)) {
		t.Fatal("Expire at the deadline returned false")
	}
	if got := r.Pending(); got != "" {
		t.Fatalf("Pending() after Expire = %q, want empty", got)
	}

	r.Feed("ctrl+w", stack, t0)
	if _, ok := r.Deadline(); ok {
		t.Fatal("Deadline() ok for the prefix, which waits indefinitely")
	}
	if r.Expire(t0.Add(time.Hour)) {
		t.Fatal("Expire dropped the prefix")
	}
}
