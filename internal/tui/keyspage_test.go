package tui_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// The lines of docs/keys.md between which the keymap writes it.
const (
	keysPage      = "../../docs/keys.md"
	keysPageStart = "<!-- Written by go test ./internal/tui -run TestKeysPage -update -->\n"
	keysPageEnd   = "<!-- End of what the test writes -->\n"
)

// TestKeysPage shows that docs/keys.md lists every action with its keys in
// the standard keymap, and nothing else.
func TestKeysPage(t *testing.T) {
	b, err := os.ReadFile(keysPage)
	if err != nil {
		t.Fatal(err)
	}
	before, rest, started := strings.Cut(string(b), keysPageStart)
	_, after, ended := strings.Cut(rest, keysPageEnd)
	if !started || !ended {
		t.Fatalf("%s has no lines %q and %q", keysPage, keysPageStart, keysPageEnd)
	}
	tuitest.File(t, keysPage, before+keysPageStart+"\n"+actionsTable(t)+"\n"+keysPageEnd+after)
}

// actionsTable is the page's table of actions, in help's order and words. An
// action has a row for each set of keys it has somewhere.
func actionsTable(t *testing.T) string {
	t.Helper()
	type row struct {
		keys   string
		places []string
	}
	var typed []string // where what is typed is text
	var table strings.Builder
	table.WriteString("| Action | Does | Where | Standard keys |\n|---|---|---|---|\n")
	for _, a := range keymap.Actions() {
		var rows []row
		for _, c := range contextsOf(t, a) {
			title := tui.ContextTitles[c]
			if title == "" {
				t.Fatalf("help has no title for the context %s", c)
			}
			if c.IsText() && !slices.Contains(typed, title) {
				typed = append(typed, title)
			}
			keys := standardKeys(a, c)
			i := slices.IndexFunc(rows, func(r row) bool { return r.keys == keys })
			if i < 0 {
				i = len(rows)
				rows = append(rows, row{keys: keys})
			}
			if !slices.Contains(rows[i].places, title) {
				rows[i].places = append(rows[i].places, title)
			}
		}
		if len(rows) == 0 {
			t.Fatalf("%s applies nowhere", a)
		}
		for _, r := range rows {
			fmt.Fprintf(&table, "| `%s` | %s | %s | %s |\n", a, a.Description(), strings.Join(r.places, ", "), r.keys)
		}
	}
	return "Places where you type: " + strings.Join(typed, ", ") + ".\n\n" + table.String()
}

// contextsOf returns the contexts in which an entry of the keys setting
// binds a, on top of the standard keymap.
func contextsOf(t *testing.T, a keymap.Action) []keymap.Context {
	t.Helper()
	const free = "f63" // no keymap binds it, and it is no text
	k, err := keymap.Standard().WithOverrides(map[string][]string{string(a): {free}})
	if err != nil {
		t.Fatal(err)
	}
	var out []keymap.Context
	for _, b := range k.Bindings() {
		if b.Action == a {
			out = append(out, b.Context)
		}
	}
	return out
}

// standardKeys are a's keys in c in the standard keymap, as Markdown.
func standardKeys(a keymap.Action, c keymap.Context) string {
	var keys []string
	for _, b := range keymap.Standard().Bindings() {
		if b.Action == a && b.Context == c {
			keys = append(keys, "`"+strings.ReplaceAll(b.Label(), "|", `\|`)+"`")
		}
	}
	if len(keys) == 0 {
		return "no key"
	}
	return strings.Join(keys, ", ")
}
