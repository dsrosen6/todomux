package keymap

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNewRejectsBadBindings(t *testing.T) {
	tests := []struct {
		name     string
		bindings []Binding
		wantErr  string
	}{
		{"unknown action", []Binding{{Context: List, Keys: []string{"x"}, Action: "nope"}}, `unknown action "nope"`},
		{"unknown context", []Binding{{Context: "nope", Keys: []string{"x"}, Action: Quit}}, `unknown context "nope"`},
		{"no keys", []Binding{{Context: List, Action: Quit}}, "no keys"},
		{"bad key", []Binding{{Context: List, Keys: []string{"ctlr+x"}, Action: Quit}}, `unknown key "ctlr+x"`},
		{"bad key name", []Binding{{Context: List, Keys: []string{"escape"}, Action: Quit}}, `unknown key "escape"`},
		{"duplicate in a context", []Binding{
			{Context: List, Keys: []string{"x"}, Action: Quit},
			{Context: List, Keys: []string{"x"}, Action: Help},
		}, "already bound to app.quit"},
		{"duplicate after normalizing", []Binding{
			{Context: List, Keys: []string{"ctrl+shift+up"}, Action: Quit},
			{Context: List, Keys: []string{"shift+ctrl+up"}, Action: Help},
		}, "already bound"},
		{"key starts a sequence", []Binding{
			{Context: Canvas, Keys: []string{"ctrl+w", "x"}, Action: CloseWidget},
			{Context: Canvas, Keys: []string{"ctrl+w"}, Action: Quit},
		}, "starts a longer binding"},
		{"sequence starts with a key", []Binding{
			{Context: Canvas, Keys: []string{"ctrl+w"}, Action: Quit},
			{Context: Canvas, Keys: []string{"ctrl+w", "x"}, Action: CloseWidget},
		}, `starts with "ctrl+w"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New("test", tt.bindings)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("New() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestNewAllowsSameKeyInDifferentContexts(t *testing.T) {
	_, err := New("test", []Binding{
		{Context: Editing, Keys: []string{"ctrl+w"}, Action: DeleteWord},
		{Context: Canvas, Keys: []string{"ctrl+w", "x"}, Action: CloseWidget},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeKey(t *testing.T) {
	tests := map[string]string{
		"a":             "a",
		"|":             "|",
		"space":         "space",
		"shift+ctrl+up": "ctrl+shift+up",
		"alt+ctrl+x":    "ctrl+alt+x",
		"+":             "+",
		"ctrl++":        "ctrl++",
		"f12":           "f12",
	}
	for in, want := range tests {
		got, err := normalizeKey(in)
		if err != nil || got != want {
			t.Errorf("normalizeKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ctrl+", "ctrl+ctrl+a", "hold+a", "f0", "f64", "f01", "ab", " "} {
		if got, err := normalizeKey(bad); err == nil {
			t.Errorf("normalizeKey(%q) = %q, want an error", bad, got)
		}
	}
}

func TestWithOverrides(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string][]string
		check     func(t *testing.T, k Keymap)
	}{
		{"an override replaces the preset keys", map[string][]string{"canvas.split-right": {"ctrl+w v"}},
			func(t *testing.T, k Keymap) {
				wantKeys(t, k, SplitRight, checklistStack, "ctrl+w v")
				wantResolves(t, k, checklistStack, []string{"ctrl+w", "v"}, SplitRight)
				wantResolves(t, k, checklistStack, []string{"ctrl+w", "|"}, "")
			}},
		{"an override applies in every context the action was bound in", map[string][]string{"task.delete": {"x"}},
			func(t *testing.T, k Keymap) {
				wantKeys(t, k, DeleteTask, checklistStack, "x")
				wantKeys(t, k, DeleteTask, tableStack, "x")
			}},
		{"several keys", map[string][]string{"app.quit": {"ctrl+q", "Q"}},
			func(t *testing.T, k Keymap) {
				wantKeys(t, k, Quit, checklistStack, "ctrl+q", "Q")
				wantKeys(t, k, Quit, editingStack)
				wantKeys(t, k, Quit, managerStack)
				wantResolves(t, k, checklistStack, []string{"q"}, Cancel)
			}},
		{"q for something else", map[string][]string{"app.quit": {"Q"}, "app.cancel": {"esc", "ctrl+c"}, "help.open": {"q"}},
			func(t *testing.T, k Keymap) {
				wantResolves(t, k, checklistStack, []string{"q"}, Help)
				wantResolves(t, k, managerStack, []string{"q"}, Help)
				wantResolves(t, k, editingStack, []string{"ctrl+c"}, CancelEdit)
			}},
		{"an empty list unbinds", map[string][]string{"widget.zoom": {}},
			func(t *testing.T, k Keymap) { wantKeys(t, k, Zoom, checklistStack) }},
		{"swapping two keys", map[string][]string{"cursor.up": {"j"}, "cursor.down": {"k"}},
			func(t *testing.T, k Keymap) {
				wantResolves(t, k, checklistStack, []string{"j"}, CursorUp)
				wantResolves(t, k, checklistStack, []string{"k"}, CursorDown)
			}},
		{"modifiers are normalized", map[string][]string{"widget.zoom": {"shift+ctrl+z"}},
			func(t *testing.T, k Keymap) { wantKeys(t, k, Zoom, checklistStack, "ctrl+shift+z") }},
		{"enhanced keys are allowed", map[string][]string{"help.open": {"f1"}},
			func(t *testing.T, k Keymap) { wantKeys(t, k, Help, checklistStack, "f1") }},
		{"an action unbound by default binds in its own context", map[string][]string{"column.resize": {"R"}},
			func(t *testing.T, k Keymap) {
				wantKeys(t, k, ColumnResize, tableStack, "R")
				wantKeys(t, k, ColumnResize, checklistStack)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, err := Standard().WithOverrides(tt.overrides)
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, k)
		})
	}
}

func TestWithOverridesLeavesTheOriginal(t *testing.T) {
	if _, err := Standard().WithOverrides(map[string][]string{"canvas.split-right": {"ctrl+w v"}}); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, Standard(), SplitRight, checklistStack, "ctrl+w |")
}

func TestWithOverridesErrors(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string][]string
		wantErr   string
	}{
		{"unknown action", map[string][]string{"canvas.splitt": {"x"}}, `unknown action "canvas.splitt"`},
		{"bad key", map[string][]string{"app.quit": {"ctlr+q"}}, `app.quit: unknown key "ctlr+q"`},
		{"empty sequence", map[string][]string{"app.quit": {" "}}, "empty key sequence"},
		{"conflict with another action", map[string][]string{"task.add": {"d"}}, "already bound"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Standard().WithOverrides(tt.overrides)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("WithOverrides() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
	_, err := Standard().WithOverrides(map[string][]string{"nope": {"x"}})
	if !errors.Is(err, ErrUnknownAction) {
		t.Errorf("unknown action error = %v, want ErrUnknownAction", err)
	}
}

// TestWithGoodOverrides shows that a bad override costs only itself.
func TestWithGoodOverrides(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string][]string
		bad       map[string]string // by action, what its error says
		keys      map[Action][]string
	}{
		{"all good", map[string][]string{"task.add": {"n"}}, nil, map[Action][]string{AddTask: {"n"}}},
		{"unknown action", map[string][]string{"task.ad": {"x"}, "task.add": {"n"}},
			map[string]string{"task.ad": `unknown action "task.ad"`}, map[Action][]string{AddTask: {"n"}}},
		{"unknown key beside a good one", map[string][]string{"task.add": {"n", "ctlr+n"}, "task.open": {"O"}},
			map[string]string{"task.add": `unknown key "ctlr+n"`}, map[Action][]string{AddTask: {"a"}, OpenTask: {"O"}}},
		{"a key the keymap uses", map[string][]string{"task.add": {"n", "d"}, "task.open": {"O"}},
			map[string]string{"task.add": `"d" in checklist is already bound to task.delete`},
			map[Action][]string{AddTask: {"a"}, DeleteTask: {"d", "delete"}, OpenTask: {"O"}}},
		{"the same key twice", map[string][]string{"task.add": {"n"}, "task.open": {"n"}},
			map[string]string{"task.open": `"n" in checklist is already bound to task.add`},
			map[Action][]string{AddTask: {"n"}, OpenTask: {"o"}}},
		{"part of a longer one", map[string][]string{"task.add": {"ctrl+n"}, "task.open": {"ctrl+n o"}},
			map[string]string{"task.open": `starts with "ctrl+n"`},
			map[Action][]string{AddTask: {"ctrl+n"}, OpenTask: {"o"}}},
		{"a good one that took a bad one's key", map[string][]string{"task.add": {"d"}, "task.delete": {"ctlr+x"}},
			map[string]string{"task.delete": `unknown key "ctlr+x"`},
			map[Action][]string{AddTask: {"d"}, DeleteTask: {"delete"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, bad := Standard().WithGoodOverrides(tt.overrides)
			if len(bad) != len(tt.bad) {
				t.Errorf("bad = %v, want %v", bad, tt.bad)
			}
			for name, want := range tt.bad {
				if err := bad[name]; err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("bad[%s] = %v, want %q", name, err, want)
				}
			}
			for a, want := range tt.keys {
				wantKeys(t, k, a, checklistStack, want...)
			}
			if _, err := New("again", k.Bindings()); err != nil {
				t.Errorf("the result conflicts: %v", err)
			}
		})
	}
}

func TestEffective(t *testing.T) {
	k := Standard()
	has := func(stack []Context, ctx Context, seq string) bool {
		for _, b := range k.Effective(stack) {
			if b.Context == ctx && b.Sequence() == seq {
				return true
			}
		}
		return false
	}
	tests := []struct {
		name  string
		stack []Context
		ctx   Context
		seq   string
		want  bool
	}{
		{"own binding", checklistStack, Checklist, "space", true},
		{"lower context", checklistStack, Global, "esc", true},
		{"quitting shadows going back", checklistStack, Global, "q", false},
		{"quitting", checklistStack, Base, "q", true},
		{"shadowed by a more specific context", checklistStack, List, "enter", false},
		{"canvas under the editing context", editingStack, Canvas, "ctrl+w |", false},
		{"global under the editing context", editingStack, Global, "q", false},
		{"editing binding", editingStack, Editing, "ctrl+w", true},
		{"context not in the stack", numberStack, List, "j", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := has(tt.stack, tt.ctx, tt.seq); got != tt.want {
				t.Errorf("Effective has %s %q = %v, want %v", tt.ctx, tt.seq, got, tt.want)
			}
		})
	}
	// Most specific context first.
	eff := k.Effective(checklistStack)
	if eff[0].Context != Checklist || eff[len(eff)-1].Context != Global {
		t.Errorf("Effective order: first %s, last %s", eff[0].Context, eff[len(eff)-1].Context)
	}
}

func TestPreset(t *testing.T) {
	for _, name := range []string{"standard", "vim"} {
		k, err := Preset(name)
		if err != nil || k.Name() != name || k.LikeVim() != (name == "vim") {
			t.Errorf("Preset(%s) = %q like vim %v, %v", name, k.Name(), k.LikeVim(), err)
		}
	}
	if _, err := Preset("emacs"); err == nil || !strings.Contains(err.Error(), "standard, vim") {
		t.Errorf("Preset(emacs) error = %v, want one listing the presets", err)
	}
}

func TestLabel(t *testing.T) {
	for want, keys := range map[string][]string{
		"dd": {"d", "d"}, "gT": {"g", "T"}, "ctrl+w |": {"ctrl+w", "|"}, "z": {"z"}, "g up x": {"g", "up", "x"},
	} {
		if got := Label(keys); got != want {
			t.Errorf("Label(%q) = %q, want %q", keys, got, want)
		}
	}
}

func TestActionDescriptions(t *testing.T) {
	seen := map[Action]bool{}
	for _, a := range Actions() {
		if seen[a] {
			t.Errorf("action %s defined twice", a)
		}
		seen[a] = true
		if a.Description() == "" {
			t.Errorf("action %s has no description", a)
		}
		group, name, ok := strings.Cut(string(a), ".")
		if !ok || group == "" || name == "" || strings.ToLower(string(a)) != string(a) {
			t.Errorf("action %q is not a lower-case group.name", a)
		}
	}
	if Action("nope").Valid() {
		t.Error(`Action("nope").Valid() = true`)
	}
}

func wantKeys(t *testing.T, k Keymap, a Action, stack []Context, want ...string) {
	t.Helper()
	if got := k.KeysFor(a, stack); !reflect.DeepEqual(got, want) && (len(got) != 0 || len(want) != 0) {
		t.Errorf("KeysFor(%s) = %q, want %q", a, got, want)
	}
}

// wantResolves feeds keys and checks the last one resolves to want, or to
// no action when want is "".
func wantResolves(t *testing.T, k Keymap, stack []Context, keys []string, want Action) {
	t.Helper()
	r := NewResolver(k)
	var res Result
	for _, key := range keys {
		res = r.Feed(key, stack, time.Time{})
	}
	if res.Action != want {
		t.Errorf("keys %q resolved to %+v, want action %q", keys, res, want)
	}
}

func TestActionsIn(t *testing.T) {
	k := Standard()
	table := k.ActionsIn(tableStack)
	for _, a := range []Action{AddTask, ColumnMenu, ColumnResize, ViewSettings, SplitRight, Palette, Quit} {
		if !slices.Contains(table, a) {
			t.Errorf("ActionsIn(table) lacks %s", a)
		}
	}
	for _, a := range []Action{ToggleCheck, ColumnResizeDone, RenameItem, SaveEdit} {
		if slices.Contains(table, a) {
			t.Errorf("ActionsIn(table) has %s", a)
		}
	}
	// An action whose keys were taken away is still in its context.
	unbound, err := k.WithOverrides(map[string][]string{string(Zoom): {}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(unbound.ActionsIn(tableStack), Zoom) {
		t.Error("ActionsIn lost unbound Zoom")
	}
	// Nothing below a text context.
	if got := k.ActionsIn(append([]Context{Editing}, tableStack...)); slices.Contains(got, AddTask) {
		t.Errorf("ActionsIn(editing) = %v, reaches below the text context", got)
	}
}
