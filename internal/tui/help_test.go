package tui_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

func TestGoldenHelpChecklist(t *testing.T) {
	golden(t, "help-checklist", func(t *testing.T, svc todo.Service) {
		arrangeChecklist(t, svc, "Milk", "x Eggs", "Bread")
	}, func(h *harness) {
		h.press("?")
	})
}

func TestGoldenHelpTable(t *testing.T) {
	golden(t, "help-table", func(t *testing.T, svc todo.Service) {
		arrangeTable(t, svc, groceries...)
	}, func(h *harness) {
		h.press("?")
	})
}

func TestGoldenHelpCanvas(t *testing.T) {
	golden(t, "help-canvas", func(t *testing.T, svc todo.Service) {
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"})
	}, func(h *harness) {
		h.press("?")
	})
}

func TestGoldenPrefixPending(t *testing.T) {
	golden(t, "prefix-pending", func(t *testing.T, svc todo.Service) {
		arrangeChecklist(t, svc, "Milk")
	}, func(h *harness) {
		h.press("ctrl+w")
	})
}

// footer returns the footer: the screen's last line.
func (h *harness) footer() string {
	lines := strings.Split(strings.TrimSuffix(h.screen(), "\n"), "\n")
	return lines[len(lines)-1]
}

func (h *harness) wantFooter(want string) {
	h.t.Helper()
	if got := strings.TrimSpace(h.footer()); !strings.HasSuffix(got, want) {
		h.t.Errorf("footer = %q, want it to end with %q", got, want)
	}
}

func TestFooterHints(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, svc todo.Service)
		keys    []string
		want    string
	}{
		{
			name:    "empty canvas",
			arrange: func(t *testing.T, svc todo.Service) { mustSaveCanvas(t, svc, todo.Canvas{Name: "Main"}) },
			want:    " ctrl+w | split right · ? help",
		},
		{
			name:    "empty widget",
			arrange: arrangeEmptyWidget,
			want:    "enter new collection · / search · ? help",
		},
		{
			name:    "checklist",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, "Milk") },
			want:    "space toggle Done · a add task · / search · d delete task · ? help",
		},
		{
			name:    "empty checklist",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc) },
			want:    "◆ Main                                                     a add task · ? help",
		},
		{
			name:    "editing",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, "Milk") },
			keys:    []string{"e"},
			want:    "enter save · esc cancel edit",
		},
		{
			name:    "adding",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, "Milk") },
			keys:    []string{"a"},
			want:    "enter save & next · esc stop adding",
		},
		{
			name:    "adding in a table",
			arrange: func(t *testing.T, svc todo.Service) { arrangeTable(t, svc, groceries...) },
			keys:    []string{"a"},
			want:    "enter save & next · tab next cell · esc stop adding",
		},
		{
			name:    "table",
			arrange: func(t *testing.T, svc todo.Service) { arrangeTable(t, svc, groceries...) },
			want:    "enter edit cell · a add task · / search · m column menu · ? help",
		},
		{
			name:    "prefix pending",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, "Milk") },
			keys:    []string{"ctrl+w"},
			want:    "◆ Main ctrl+w …  | split right · - split below · x close widget · s canvases ·…",
		},
		{
			name:    "help open",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, "Milk") },
			keys:    []string{"?"},
			want:    "esc cancel · ? help",
		},
		{
			name:    "confirm",
			arrange: func(t *testing.T, svc todo.Service) { arrangeChecklist(t, svc, "Milk") },
			keys:    []string{"ctrl+w", "x"},
			want:    "y yes · n no",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				if tt.arrange != nil {
					tt.arrange(t, svc)
				}
				h := start(t, svc, 80, 24)
				h.press(tt.keys...)
				h.wantFooter(tt.want)
			})
		})
	}
}

func TestHelpOpensAndCloses(t *testing.T) {
	for _, closeKey := range []string{"esc", "?"} {
		t.Run(closeKey, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, v := checklistApp(t, "Milk")
				h.press("?")
				h.wantScreen("─ Help ", "Checklist", "toggle done", "Rows")
				h.noScreen("Table", "edit cell")

				// Keys don't reach the widget while help is open.
				h.press("space")
				h.wantTasks(v, "Milk")

				h.press(closeKey)
				h.noScreen("Help")
				h.press("space")
				h.wantTasks(v, "x Milk")
			})
		})
	}
}

func TestHelpScrolls(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		h := start(t, svc, 50, 16)
		h.press("?")
		// The position sits at the right of the top edge.
		h.wantScreen("─ Help ", " 1–12 of 61 ─╮", "Checklist")
		h.noScreen("quit")
		h.press("end")
		h.wantScreen("quit", " 50–61 of 61 ─╮")
		h.press("home")
		h.wantScreen(" 1–12 of 61 ─╮")
	})
}

func TestHelpSearches(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		h.press("?")
		h.wantFooter("/ search · esc cancel · ? help")
		h.press("/")
		h.wantFooter("enter close search · esc clear search")
		// Every word must match a binding's description, keys or heading,
		// ignoring case; q and ? are text here.
		h.typeText("CANVAS NE?q")
		h.wantScreen("/ CANVAS NE?q", "No keys match")
		h.press("backspace", "backspace")
		h.wantScreen("Canvas", "next canvas", "new canvas")
		h.noScreen("previous canvas", "Checklist", "toggle done", "Everywhere")
		h.press("ctrl+w", "ctrl+w")
		h.typeText("split")
		h.wantScreen("/ split", "Canvas · ctrl+w, then", "split right", "split below")
		h.noScreen("next canvas")
		// Letters match in order, not necessarily together, within one of
		// the description, keys or heading: "tedl" would need toggle
		// done's letters to run on into its heading.
		h.press("ctrl+w")
		h.typeText("splt blw")
		h.wantScreen("split below")
		h.noScreen("split right")
		h.press("ctrl+w", "ctrl+w")
		h.typeText("tedl")
		h.wantScreen("No keys match")
		h.press("ctrl+w")
		h.typeText(" zzz")
		h.wantScreen("No keys match")

		// enter keeps the search and closes the field, so keys scroll and
		// esc clears the search before closing help.
		h.press("ctrl+w", "ctrl+w", "ctrl+w", "ctrl+w")
		h.typeText("toggle")
		h.press("enter")
		h.wantScreen("/ toggle", "toggle done")
		h.noScreen("split right")
		h.press("esc")
		h.wantScreen("─ Help ", "split right")
		h.noScreen("/ toggle")
		h.press("esc")
		h.noScreen("Help")

		// esc while typing clears the search, and keys reach the widget
		// again only once help closes.
		h.press("?", "/")
		h.typeText("done")
		h.press("esc")
		h.wantScreen("split right")
		h.press("space")
		h.wantTasks(v, "Milk")
	})
}

func TestHelpIgnoresClicks(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk")
		h.press("?")
		h.click(2, 1) // Milk's checkbox, under the overlay's edge
		h.wantTasks(v, "Milk")
		h.wantScreen("Help")
	})
}

func TestRemapChangesBindingHintsAndHelp(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{
			"task.add":           {"n"},
			"help.open":          {"h"},
			"canvas.split-right": {"ctrl+b v"},
		})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		v := arrangeChecklist(t, svc)
		h := start(t, svc, 120, 40, tui.WithKeymap(k))

		// The empty state and footer name the new keys.
		h.wantScreen("press n to add your first task")
		h.wantFooter("h help")

		// The old key does nothing; the new one adds.
		h.press("a")
		h.noScreen("enter save")
		h.press("n")
		h.typeText("Milk")
		h.press("enter", "esc")
		h.wantTasks(v, "Milk")
		h.wantFooter("space toggle Done · n add task · / search · d delete task · o open task · h help")

		// Help opens with the new key and lists the new keys.
		h.press("?")
		h.noScreen("Help")
		h.press("h")
		h.wantScreen("Help", "Canvas · ctrl+w, then")
		h.wantHelpEntry("n", "add task")
		h.wantHelpEntry("ctrl+b v", "split right")
		h.wantHelpEntry("h", "help")
		h.noHelpEntry("a", "add task")
		h.noHelpEntry("?", "help")
		h.press("esc")

		// The canvas hint on an empty canvas names the new sequence too.
		h.press("ctrl+w", "x", "y")
		h.wantScreen("ctrl+b v to add a widget")
		h.wantFooter("ctrl+b v split right · h help")
	})
}

// helpEntry matches a help line listing keys (a regexp) for desc.
func helpEntry(keys, desc string) *regexp.Regexp {
	return regexp.MustCompile(`(^|\s)` + regexp.QuoteMeta(keys) + `\s{2,}` + regexp.QuoteMeta(desc) + `(\s|$)`)
}

func (h *harness) wantHelpEntry(keys, desc string) {
	h.t.Helper()
	if !helpEntry(keys, desc).MatchString(h.screen()) {
		h.t.Errorf("help has no entry %q for %q:\n%s", keys, desc, h.screen())
	}
}

func (h *harness) noHelpEntry(keys, desc string) {
	h.t.Helper()
	if helpEntry(keys, desc).MatchString(h.screen()) {
		h.t.Errorf("help has an entry %q for %q:\n%s", keys, desc, h.screen())
	}
}

func TestHelpOverOverlay(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := checklistApp(t, "Milk")
		h.press("v")
		h.wantScreen("View settings")
		h.wantFooter("? help")
		h.press("?")
		h.wantScreen("─ Help ", "View settings")
		h.wantHelpEntry("space", "toggle")
		h.noHelpEntry("a", "add task")
		h.press("esc")
		h.noScreen("─ Help ")
		h.wantScreen("View settings")
	})
}

// Descriptions start in one column across a help column's sections,
// however long each section's keys are.
func TestHelpAlignsDescriptions(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		h := start(t, svc, 80, 30)
		h.press("?")
		at := func(text string) int {
			for _, l := range strings.Split(h.screen(), "\n") {
				if i := strings.Index(l, text); i >= 0 {
					return len([]rune(l[:i]))
				}
			}
			t.Fatalf("help doesn't show %q:\n%s", text, h.screen())
			return -1
		}
		// Checklist, Rows, Every view and Canvas share the first column.
		want := at("add task")
		for _, desc := range []string{"page down", "view settings", "focus left"} {
			if got := at(desc); got != want {
				t.Errorf("%q starts at %d, want %d as add task does:\n%s", desc, got, want, h.screen())
			}
		}
	})
}
