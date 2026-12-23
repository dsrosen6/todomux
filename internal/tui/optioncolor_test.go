package tui_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// apart is the default theme with an accent color that no option has, as
// its own is the same blue.
var apart = theme.Choice{Colors: map[string]string{"accent": "#00FFFF"}}

// paintOf describes the cells that text is drawn in on each line it is on,
// in theme th: "<red>Bug<text>, <gray>Docs" has Bug in red. A
// color's name is followed by ! for bold, _ for underlined and - for struck
// through, and the space between words counts as what is before it.
func (h *harness) paintOf(th theme.Theme, text string) []string {
	h.t.Helper()
	var out []string
	names := map[string]string{sgr(th.Text): "text", sgr(th.Muted): "muted", sgr(th.Faint): "faint", sgr(th.Accent): "accent"}
	for _, c := range todo.Colors() {
		names[sgr(th.Option(string(c)))] = string(c)
	}
	for y, l := range strings.Split(h.screen(), "\n") {
		before, _, ok := strings.Cut(l, text)
		if !ok {
			continue
		}
		var b strings.Builder
		was := ""
		at := len([]rune(before))
		for i, c := range cells(h.rawLine(y))[at : at+len([]rune(text))] {
			look := names[c.fg]
			if look == "" {
				look = c.fg
			}
			if c.bold {
				look += "!"
			}
			if c.underlined {
				look += "_"
			}
			if c.struck {
				look += "-"
			}
			if look != was && (c.text != " " || i == 0) {
				b.WriteString("<" + look + ">")
				was = look
			}
			b.WriteString(c.text)
		}
		out = append(out, b.String())
	}
	return out
}

// wantPaint fails the test unless text, which is want without its colors, is
// drawn somewhere as want says: see paintOf. What is behind a dialog is
// there too, faint.
func (h *harness) wantPaint(th theme.Theme, want ...string) {
	h.t.Helper()
	for _, w := range want {
		if got := h.paintOf(th, regexp.MustCompile(`<[^>]*>`).ReplaceAllString(w, "")); !slices.Contains(got, w) {
			h.t.Errorf("drawn as %q, want %q\n%s", got, w, h.screen())
		}
	}
}

// colorful is a collection with options and statuses of every color, on a
// Table.
type colorful struct {
	view               todo.View
	status, size, tags todo.Column
}

func opt(label string, c todo.Color) todo.Option { return todo.Option{Label: label, Color: c} }

// arrangeColorful creates Work, whose tasks are Report (Doing, Big, all tags
// but Loose), and Taxes (Done, which its view marks done, Small, Deep work
// and Loose).
func arrangeColorful(t *testing.T, svc todo.Service) colorful {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	for _, done := range mustColumns(t, svc, c.ID) {
		if err := svc.DeleteColumn(t.Context(), done.ID); err != nil {
			t.Fatal(err)
		}
	}
	var f colorful
	f.status = mustAddColumn(t, svc, c.ID, "Status", todo.TypeStatus)
	f.size = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect,
		Options: []todo.Option{opt("Big", todo.ColorPink), opt("Small", todo.ColorNone), opt("Huge", todo.ColorYellow)}})
	f.tags = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Tags", Type: todo.TypeMultiSelect,
		Options: []todo.Option{opt("Deep work", todo.ColorPurple), opt("Loose", todo.ColorNone), opt("Errand", todo.ColorOrange), opt("Wörk", todo.ColorBlue)}})
	st, tags := f.status.Statuses(), f.tags.Options
	for _, task := range []struct {
		title  string
		status todo.OptionID
		size   todo.OptionID
		tags   todo.MultiSelect
	}{
		{"Report", st[1].ID, f.size.Options[0].ID, todo.MultiSelect{tags[0].ID, tags[2].ID, tags[3].ID}},
		{"Taxes", st[2].ID, f.size.Options[1].ID, todo.MultiSelect{tags[0].ID, tags[1].ID}},
	} {
		if _, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: task.title, Values: map[todo.ColumnID]todo.Value{
			f.status.ID: todo.Status(task.status), f.size.ID: todo.Select(task.size), f.tags.ID: task.tags,
		}}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	f.view = mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID, Check: todo.Check{Column: f.status.ID, Status: st[2].ID}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: f.view.ID}})
	return f
}

func mustColumns(t *testing.T, svc todo.Service, id todo.CollectionID) []todo.Column {
	t.Helper()
	cols, err := svc.ListColumns(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return cols
}

func startColorful(t *testing.T, opts ...tui.Option) (*harness, colorful) {
	t.Helper()
	svc := localtest.New(t)
	f := arrangeColorful(t, svc)
	return start(t, svc, 120, 40, append([]tui.Option{tui.WithTheme(apart)}, opts...)...), f
}

// openOptions opens the options or statuses of the column named name in
// Collection settings.
func (h *harness) openOptions(name string) {
	h.t.Helper()
	h.press("C")
	h.toColumn(name)
	if h.vim {
		h.press("g")
	}
	h.press("o")
}

// toColumn moves the cursor to the column named name in Collection settings.
func (h *harness) toColumn(name string) {
	h.t.Helper()
	on := regexp.MustCompile(`› \S+\s+` + name + ` `)
	for range 60 {
		if on.MatchString(h.screen()) {
			return
		}
		h.press("down")
	}
	h.t.Fatalf("no column %q:\n%s", name, h.screen())
}

func TestTableOptionColors(t *testing.T) {
	th := apart.Theme(false)
	for _, d := range []widget.Dividers{widget.DividersFull, widget.DividersUnderline} {
		test(t, func(t *testing.T) {
			h, f := startColorful(t, tui.WithTableDividers(d))
			underlined := ""
			if d == widget.DividersUnderline {
				underlined = "_" // the row's
			}
			in := func(s string) string { return strings.ReplaceAll(s, ">", underlined+">") }
			h.wantPaint(th, in("<blue>Doing"), in("<pink>Big"), in("<purple>Deep work<text>, <orange>Errand<text>, <blue>Wörk"))
			// A done task's row is faint throughout.
			h.wantPaint(th, "<muted>Done", "<muted>Small", "<muted>Deep work, Loose")

			// The cell under the cursor has the cursor's look, and only it.
			h.press("right")
			h.wantPaint(th, in("<accent!>Doing"), in("<pink>Big"))
			h.press("right", "right")
			h.wantPaint(th, in("<blue>Doing"), in("<accent!>Deep work, Errand, Wörk"))
			h.press("down")
			h.wantPaint(th, "<accent!>Deep work, Loose", in("<purple>Deep work<text>, <orange>Errand"))

			// The same when Taxes isn't done.
			f.view.Check = todo.Check{}
			mustSaveView(t, h.svc, f.view)
			h.later()
			h.press("left")
			h.wantPaint(th, "<green>Done", "<purple>Deep work<text>, Loose")
		})
	}
}

// The colors follow a value that is wrapped, over lines and in the middle of
// a label, or cut short.
func TestTableOptionColorsWrapped(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		h, f := startColorful(t)
		f.view.Columns = []todo.ColumnEntry{{Column: f.tags.ID, Width: 12}}
		mustSaveView(t, h.svc, f.view)
		h.later()
		h.wantPaint(th, "<purple>Deep work<text>, <orange>…")
		mustSaveView(t, h.svc, f.view.WithWrap(f.tags.ID, todo.WrapFull))
		h.later()
		h.wantPaint(th, "<purple>Deep work<text>,", "<orange>Errand<text>,", "<blue>Wörk")
		f.view.Columns[0].Width = 8
		mustSaveView(t, h.svc, f.view.WithWrap(f.tags.ID, todo.WrapFull))
		h.later()
		h.wantPaint(th, "<purple>Deep", "<purple>work<text>,", "<orange>Errand<text>,", "<blue>Wörk")
		mustSaveView(t, h.svc, f.view.WithWrap(f.tags.ID, todo.Wrap(2)))
		h.later()
		h.wantPaint(th, "<purple>work<text>,<orange>…")
	})
}

// What a search matched stands out in a label of any color: it is in the
// accent color, and as that can be the label's own, always underlined in it.
func TestMatchesShowInLabels(t *testing.T) {
	for _, mode := range []theme.Mode{theme.Dark, theme.Terminal} {
		choice := theme.Choice{Mode: mode, Dark: "todomux"}
		th := choice.Theme(false)
		for _, c := range append(todo.Colors(), todo.ColorNone) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				f := arrangeColorful(t, svc)
				f.size.Options[0].Color = c
				if _, err := svc.UpdateColumn(t.Context(), f.size); err != nil {
					t.Fatal(err)
				}
				h := start(t, svc, 120, 40, tui.WithTheme(choice))
				h.search("ig")
				row := cells(h.rawLine(4))
				var text []string
				for _, c := range row {
					text = append(text, c.text)
				}
				at := strings.Index(strings.Join(text, ""), "Big")
				at = len([]rune(strings.Join(text, "")[:at]))
				label, match := sgr(th.Option(string(c))), row[at+1]
				if c == todo.ColorNone || th.Selection == nil {
					label = sgr(th.Text) // a reversed row has no colors but the accent
				}
				if got := row[at]; got.fg != label || got.underlined {
					t.Errorf("%s, %s: B is %+v, want it in %s", mode, c, got, label)
				}
				if want := c != todo.ColorNone; match.fg != sgr(th.Accent) || match.underlined != want || want && match.ul != sgr(th.Accent) || row[at+2] != (cell{text: "g", bg: match.bg, fg: match.fg, reversed: match.reversed, underlined: match.underlined, ul: match.ul}) {
					t.Errorf("%s, %s: the match is %+v and %+v, want the accent color, underlined: %v", mode, c, match, row[at+2], want)
				}
			})
		}
	}
}

func TestOptionPickerColors(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		h, f := startColorful(t)
		h.press("right", "enter")
		h.wantPaint(th, "<gray>To do", "<blue>Doing", "<green>Done", "<red>Cancelled", "<muted>In progress")
		h.press("esc", "right", "enter")
		h.wantPaint(th, "<pink>Big", "<yellow>Huge", "<text>+ New option…")

		// One added there takes the color used least, shown at once.
		h.typeText("Tiny")
		h.press("enter")
		h.press("enter")
		h.wantPaint(th, "<text>(•) <blue>Tiny")
		h.press("esc")
		if got := h.columns(f.view.Collection)[1].Options[3]; got.Label != "Tiny" || got.Color != todo.ColorBlue {
			t.Errorf("added %+v, want Tiny in blue", got)
		}

		// It doesn't change colors: c is text there.
		h.press("right", "enter", "c")
		h.noScreen("Color of")
	})
}

func TestTaskPageOptionColors(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		h, _ := startColorful(t)
		h.press("o")
		h.wantPaint(th, "<blue>Doing", "<pink>Big", "<purple>Deep work<text>, <orange>Errand<text>, <blue>Wörk")
		h.press("down", "enter")
		h.wantPaint(th, "<gray>To do", "<red>Cancelled", "<accent>✓ <blue>Doing")
	})
}

func TestBrowserOptionColors(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		h, _ := startColorful(t)
		h.press("C", "down", "enter")
		h.wantScreen("Work · ")
		h.wantPaint(th, "<blue>Doing", "<purple>Deep work<text>, <orange>Errand<text>, <blue>Wörk")
	})
}

func TestDefaultsOptionColors(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		f := arrangeColorful(t, svc)
		for id, v := range map[todo.ColumnID]todo.Value{
			f.status.ID: todo.Status(f.status.Statuses()[0].ID),
			f.tags.ID:   todo.MultiSelect{f.tags.Options[1].ID, f.tags.Options[2].ID},
		} {
			if _, err := svc.SetDefault(t.Context(), id, todo.Default{Value: v}); err != nil {
				t.Fatal(err)
			}
		}
		h := start(t, svc, 120, 40, tui.WithTheme(apart))
		h.press("C", "end")
		h.wantPaint(th, "<gray>To do", "<text>Loose, <orange>Errand")
		h.press("end", "up", "enter")
		h.wantPaint(th, "<purple>Deep work", "<accent>✓ <text>Loose")
		h.press("end")
		h.wantPaint(th, "<accent>✓ <orange>Errand")
	})
}

// What has words rather than values is plain: filters, what marks tasks done,
// and questions.
func TestMessagesHaveNoOptionColors(t *testing.T) {
	th := apart.Theme(false)
	test(t, func(t *testing.T) {
		h, _ := startColorful(t)
		h.press("v")
		h.wantPaint(th, "<text>Status is Done")
		h.press("esc")
		h.openOptions("Size")
		h.press("d")
		h.wantPaint(th, `<text>Delete option "Big"?`)
	})
}

// colorList is what the list of colors reads, every color in itself.
var colorList = []string{"<gray>Gray", "<red>Red", "<orange>Orange", "<yellow>Yellow", "<green>Green", "<blue>Blue", "<purple>Purple", "<pink>Pink", "<text>None"}

// TestSetColor chooses colors in both editors, from Collection settings and
// the Table's column menu, with either keymap.
func TestSetColor(t *testing.T) {
	th := apart.Theme(false)
	menu := func(right int) func(h *harness) {
		return func(h *harness) {
			for range right {
				h.press("right")
			}
			h.press("m", "down", "down", "enter")
		}
	}
	for _, vim := range []bool{false, true} {
		for _, tt := range []struct {
			name   string
			open   func(h *harness)
			status bool
		}{
			{"options in settings", func(h *harness) { h.openOptions("Size") }, false},
			{"options in the menu", menu(2), false},
			{"statuses in settings", func(h *harness) { h.openOptions("Status"); h.press("down") }, true},
			{"statuses in the menu", func(h *harness) { menu(1)(h); h.press("down") }, true},
		} {
			name := tt.name
			var opts []tui.Option
			if vim {
				name += ", vim"
				opts = append(opts, withVim())
			}
			t.Run(name, func(t *testing.T) {
				test(t, func(t *testing.T) {
					h, f := startColorful(t, opts...)
					h.vim = vim
					// first is the first option: Big, in pink, or To do, in gray.
					label, was, at := "Big", "<pink>", 1
					if tt.status {
						label, was, at = "To do", "<gray>", 0
					}
					first := func() todo.Option {
						return slices.Concat(h.columns(f.view.Collection)[at].Options, h.columns(f.view.Collection)[at].Statuses())[0]
					}
					before := h.columns(f.view.Collection)
					tt.open(h)
					h.wantPaint(th, was+label)
					h.wantScreen("c color")

					h.press("c")
					h.wantScreen(`Color of "` + label + `"`)
					h.noScreen("c color")
					list := h.screen()
					last := 0
					for _, want := range colorList {
						h.wantPaint(th, want)
						i := strings.Index(list, want[strings.Index(want, ">")+1:])
						if i < last {
							t.Errorf("%s isn't after the one before:\n%s", want, list)
						}
						last = i
					}
					current := was[1:2]
					if !regexp.MustCompile(`› ` + strings.ToUpper(current)).MatchString(list) {
						t.Errorf("the cursor isn't on %s:\n%s", was, list)
					}

					// esc changes nothing, nor does choosing the color it has.
					h.press("home", "down", "esc")
					h.noScreen("Color of")
					h.wantPaint(th, was+label)
					h.press("c", "enter")
					if got := h.columns(f.view.Collection); !slices.EqualFunc(got, before, sameOptions) {
						t.Errorf("columns = %+v, want %+v", got, before)
					}

					h.press("c", "home", "down", "enter")
					h.noScreen("Color of")
					h.wantPaint(th, "<red>"+label)
					if got := first(); got.Color != todo.ColorRed || got.Label != label {
						t.Errorf("after choosing red, the first is %+v", got)
					}
					// The cursor is still on it.
					h.press("c", "end", "enter")
					if got := first(); got.Color != todo.ColorNone {
						t.Errorf("after choosing none, the first is %+v", got)
					}
					h.wantPaint(th, "<text>"+label)
				})
			})
		}
	}
}

// sameOptions reports whether a and b have the same options and statuses.
func sameOptions(a, b todo.Column) bool {
	return slices.Equal(a.Options, b.Options) && slices.Equal(a.Statuses(), b.Statuses())
}

// Only options and statuses have a color: c does nothing on a category, or
// on what adds one.
func TestSetColorOnlyOnOptions(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startColorful(t)
		h.openOptions("Status")
		for _, key := range []string{"home", "end"} {
			h.press(key)
			h.noScreen("c color")
			h.press("c")
			h.noScreen("Color of")
			h.press("?")
			h.wantScreen("Options and statuses")
			if colorHelp.MatchString(h.screen()) {
				t.Errorf("after %s, help lists the color key:\n%s", key, h.screen())
			}
			h.press("esc")
		}
		h.press("esc", "esc")
		h.openOptions("Size")
		h.press("end")
		h.noScreen("c color")
		h.press("c")
		h.noScreen("Color of")
	})
}

// A list of colors closes when its option goes, and otherwise stays with it.
func TestSetColorWhileTheColumnChanges(t *testing.T) {
	for _, tt := range []struct {
		name   string
		open   func(h *harness)
		status bool
	}{
		{"settings", func(h *harness) { h.openOptions("Size") }, false},
		{"menu", func(h *harness) { h.press("right", "right", "m", "down", "down", "enter") }, false},
		{"statuses", func(h *harness) { h.openOptions("Status"); h.press("down") }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, f := startColorful(t)
				tt.open(h)
				h.press("c")
				label, col := "Big", f.size
				add := func() { col.Options = append([]todo.Option{{Label: "First"}}, col.Options...) }
				remove := func() { col.Options = col.Options[:1] }
				if tt.status {
					label, col = "To do", f.status
					add = func() {
						k := &col.Categories[0]
						k.Statuses = append([]todo.Option{{Label: "First"}}, k.Statuses...)
					}
					remove = func() { col.Categories[0].Statuses = col.Categories[0].Statuses[:1] }
				}
				save := func() {
					t.Helper()
					c, err := h.svc.UpdateColumn(t.Context(), col)
					if err != nil {
						t.Fatal(err)
					}
					col = c
					h.later()
				}
				add()
				save()
				h.wantScreen(`Color of "` + label + `"`)
				h.press("home", "enter")
				for _, c := range h.columns(f.view.Collection) {
					if c.ID == col.ID {
						col = c
					}
				}
				got := slices.Concat(col.Options, col.Statuses())
				if got[0].Color == todo.ColorGray && !tt.status || got[1].Label != label || got[1].Color != todo.ColorGray {
					t.Errorf("options = %+v, want only %s gray", got, label)
				}
				h.press("c")
				h.wantScreen(`Color of "` + label + `"`)
				remove()
				save()
				h.noScreen("Color of")
				h.wantScreen("First")
			})
		})
	}
}

// The list of colors scrolls in a Table too low for it.
func TestSetColorInASmallTable(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeColorful(t, svc)
		h := start(t, svc, 80, 14)
		h.press("right", "right", "m", "down", "down", "enter", "c", "end")
		h.wantScreen("› None", `Color of "Big"`)
		h.press("home")
		h.wantScreen("› Gray")
		h.noScreen("None")
		h.wantScreen("┃", "1–6 of 9")
		for range 9 {
			h.wheel(30, 6, tea.MouseWheelDown)
		}
		h.wantScreen("None")
		h.noScreen("Gray")
	})
}

// colorHelp is the color key as help lists it.
var colorHelp = regexp.MustCompile(`c\s+color`)

func TestHelpHasSetColor(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startColorful(t)
		h.openOptions("Size")
		h.press("?")
		if s := h.screen(); !colorHelp.MatchString(s) || strings.Count(s, "Options and statuses") != 1 {
			t.Errorf("help doesn't list the color key under one heading:\n%s", s)
		}
	})
}

// The theme's shades change with it, with the list of colors open.
func TestOwnOptionColors(t *testing.T) {
	test(t, func(t *testing.T) {
		choice := theme.Choice{Colors: map[string]string{"pink": "#123456", "red": "9"}}
		h, _ := startColorful(t, tui.WithTheme(choice))
		if got := h.fgOf("Big"); got != sgr(lipgloss.Color("#123456")) {
			t.Errorf("a pink label is in %s, want the user's own", got)
		}
	})
}
