package tui_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// A listPlace is a list that keys move through.
type listPlace struct {
	name string
	// top is the context in front there.
	top  keymap.Context
	open func(h *harness)
	// short is set for a list too short to scroll on listScreen.
	short bool
	// scrolls is set where the page keys scroll the text, as there is no
	// cursor or it is on more than a line.
	scrolls bool
	// made are the kinds of things the user made that are listed there; see
	// [TestListsOfThingsTheUserMade].
	made []madeThings
	// search is set for a list whose length follows the user's data, which
	// can be searched; see [TestListsSearch].
	search *listSearch
}

// listScreen is the size of the screen the lists are opened on, small enough
// for most to scroll. At this height the Table's status picker ends with a
// whole category in sight: a heading just above would scroll into sight with
// its first status, which the test would take for the end of the page.
var listScreen = struct{ w, h int }{100, 16}

// listPlaces are every list, opened from the Table of arrangeLists in the vim
// keymap, which has all the keys that move through one.
var listPlaces = []listPlace{
	{name: "checklist", top: keymap.Checklist, open: func(h *harness) { h.runEntry("show view: checks") }, made: []madeThings{checklistTasks}},
	{name: "table", top: keymap.Table, open: func(h *harness) {}, made: []madeThings{tableTasks}},
	{name: "collections of an empty widget", top: keymap.Searchable, open: func(h *harness) { h.runEntry("split right") },
		search: &listSearch{text: "tion 07", finds: "› Collection 07", stays: "+ New collection…", hides: "Collection 01"}},
	{name: "views of an empty widget", top: keymap.Searchable, open: func(h *harness) { h.runEntry("split right"); h.press("enter") },
		search: &listSearch{text: "07 table", finds: "› View 07", stays: "+ New view…", hides: "View 01"}},
	{name: "view types of an empty widget", top: keymap.List, short: true, open: func(h *harness) {
		h.runEntry("split right")
		h.press("enter", "end", "enter")
	}},

	{name: "palette", top: keymap.CommandPalette, open: func(h *harness) { h.press(":") }},
	{name: "help", top: keymap.HelpPage, scrolls: true, open: func(h *harness) { h.press("?") }},
	{name: "settings", top: keymap.SettingsMenu, open: func(h *harness) { h.press(",") },
		search: &listSearch{text: "task size", finds: "› Task page size", hides: "Week starts on"}},
	{name: "themes", top: keymap.ThemeList, open: func(h *harness) {
		h.press(",")
		h.press(slices.Repeat([]string{"down"}, 6)...)
		h.press("enter")
	}},
	{name: "collections", top: keymap.ManagerList, open: func(h *harness) { h.press("M") }, made: []madeThings{madeCollections},
		search: &listSearch{text: "tion 07", finds: "› Collection 07", stays: "+ New collection…", hides: "Collection 01"}},
	{name: "canvases", top: keymap.CanvasList, open: func(h *harness) { h.runEntry("canvases") }, made: []madeThings{madeCanvases},
		search: &listSearch{text: "vas 07", finds: "Canvas 07", stays: "+ New canvas…", hides: "Canvas 01"}},
	{name: "trash", top: keymap.TrashList, open: func(h *harness) {
		for range 20 {
			h.delete()
		}
		h.runEntry("trash")
	}, made: []madeThings{deletedThings},
		search: &listSearch{text: "task 07", finds: "› Task 07", hides: "Task 12"}},
	{name: "assistant", top: keymap.AssistantSetup, scrolls: true, open: (*harness).openAssistant},
	{name: "config problems", top: keymap.ConfigProblems, scrolls: true},
	{name: "server connection", top: keymap.List, short: true, open: func(h *harness) { h.press("ctrl+w", "S") }},
	{name: "versions to update to", top: keymap.Choosing, short: true, open: (*harness).update},

	{name: "view settings", top: keymap.ViewForm, open: func(h *harness) { h.press("v") }, made: []madeThings{viewSorts, viewConditions}},
	{name: "view settings' collections", top: keymap.Choosing, open: func(h *harness) {
		h.press("v")
		h.toRow("Collection")
		h.press("enter")
	}, search: &listSearch{text: "tion 07", finds: "› Collection 07", hides: "Collection 02"}},
	{name: "view settings' check", top: keymap.Choosing, open: func(h *harness) { h.press("v"); h.toRow("Done when"); h.press("enter") },
		search: &listSearch{text: "group 03", finds: "› Stage is in Group 03", stays: "None", hides: "Group 01"}},
	{name: "view settings' sorts", top: keymap.Choosing, short: true, open: func(h *harness) { h.press("v"); h.toRow("Sort"); h.press("enter") },
		search: &listSearch{text: "siz", finds: "› Size", hides: "Created"}},
	{name: "view settings' columns to filter by", top: keymap.Choosing, short: true, open: func(h *harness) { h.press("v"); h.toRow("Filter"); h.press("enter") },
		search: &listSearch{text: "size sel", finds: "Size · Select", hides: "Created"}},
	{name: "view settings' operators", top: keymap.Choosing, short: true, open: func(h *harness) {
		h.press("v")
		h.toRow("Filter")
		h.press("enter", "enter")
	}},
	{name: "view settings' options to filter by", top: keymap.Picker, open: func(h *harness) { h.toLabels() },
		search: &listSearch{text: "07", finds: "[ ] Size 07", hides: "Size 01"}},
	{name: "view settings' wrapping", top: keymap.Choosing, short: true, open: func(h *harness) { h.press("v"); h.toRow("Columns"); h.press("w") }},

	{name: "collection settings", top: keymap.CollectionForm, open: func(h *harness) { h.press("C") }, made: []madeThings{collectionViews, collectionColumns},
		search: &listSearch{text: "w 07", finds: "› View 07", stays: "+ New view…", hides: "View 01"}},
	{name: "types of a new view", top: keymap.Choosing, short: true, open: func(h *harness) {
		h.press("C")
		h.toRow("+ New view…")
		h.press("enter")
	}},
	{name: "what marks tasks done", top: keymap.Choosing, open: func(h *harness) { h.press("C", "down", "down", "enter") },
		search: &listSearch{text: "group 03", finds: "› Stage is in Group 03", stays: "None", hides: "Group 01"}},
	{name: "a column's type", top: keymap.Choosing, short: true, open: func(h *harness) { h.press("C"); h.toColumn("Size"); h.press("t") }},
	{name: "a date column's time of day", top: keymap.Choosing, short: true, open: func(h *harness) {
		h.press("C")
		h.toColumn("Size")
		h.press("t", "home", "down", "down", "enter")
	}},
	{name: "how a date column's past dates look", top: keymap.Choosing, short: true, open: func(h *harness) {
		mustAddColumn(h.t, h.svc, h.column("Size").CollectionID, "Due", todo.TypeDate)
		h.later()
		h.openOptions("Due")
	}},
	{name: "options", top: keymap.OptionEditor, open: func(h *harness) { h.openOptions("Size") }, made: []madeThings{columnOptions},
		search: &listSearch{text: "ze 07", finds: "› Size 07", stays: "+ New option…", hides: "Size 01"}},
	{name: "option colors", top: keymap.Choosing, open: func(h *harness) { h.openOptions("Size"); h.press("c") }},
	{name: "statuses", top: keymap.OptionEditor, open: func(h *harness) { h.openOptions("Stage") }, made: []madeThings{columnStatuses},
		search: &listSearch{text: "age 07b", finds: "›   Stage 07b", stays: "+ New category…", hides: "Stage 07a"}},
	{name: "status colors", top: keymap.Choosing, open: func(h *harness) { h.openOptions("Stage"); h.press("down", "c") }},
	{name: "what becomes of a category's statuses", top: keymap.Choosing, open: func(h *harness) { h.openOptions("Stage"); h.press("d", "d") }},
	{name: "a default's options", top: keymap.Picker, open: func(h *harness) { h.press("C", "end", "up", "up", "enter") },
		search: &listSearch{text: "ze 07", finds: "›   Size 07", hides: "Size 01"}},
	{name: "a default's statuses", top: keymap.Picker, open: func(h *harness) { h.press("C", "end", "up", "enter") },
		search: &listSearch{text: "age 07b", finds: "›     Stage 07b", hides: "Stage 07a"}},

	{name: "browser", top: keymap.Browser, open: func(h *harness) { h.press("C", "down", "enter") }, made: []madeThings{tableTasks}},
	{name: "browser's column menu", top: keymap.Choosing, short: true, open: func(h *harness) { h.press("C", "down", "enter", "m") }},
	{name: "task page", top: keymap.TaskPage, open: func(h *harness) { h.runEntry("open task") }, made: []madeThings{pageTask}},
	{name: "task page's options", top: keymap.Picker, open: func(h *harness) { h.press("enter", "down", "down", "enter") }},
	{name: "task page's statuses", top: keymap.Picker, open: func(h *harness) { h.press("enter", "down", "down", "down", "enter") }},

	{name: "option picker", top: keymap.Picker, open: func(h *harness) { h.press("right", "right", "a") }},
	{name: "option picker, filtered", top: keymap.OptionFilter, open: func(h *harness) { h.press("right", "right", "a"); h.typeText("size") }},
	{name: "status picker", top: keymap.Picker, open: func(h *harness) { h.press("right", "right", "right", "a") }},
	{name: "column menu", top: keymap.Choosing, open: func(h *harness) { h.press("right", "right", "m") }},
	// The last column can't be pinned or moved right, which are entries among
	// those that can be chosen.
	{name: "column menu with entries that can't be chosen", top: keymap.Choosing, open: func(h *harness) { h.press("right", "right", "right", "m") }},
	{name: "column menu's types", top: keymap.Choosing, short: true, open: func(h *harness) {
		h.press("m", "enter")
		h.typeText("New")
		h.press("enter")
	}},
	{name: "column menu's wrapping", top: keymap.Choosing, short: true, open: func(h *harness) {
		h.press("m")
		h.press(slices.Repeat([]string{"down"}, 20)...) // to the last that Title can have
		h.press("enter")
	}},
	{name: "column menu's options", top: keymap.OptionEditor, open: func(h *harness) { h.press("right", "right", "m", "down", "down", "enter") }, made: []madeThings{columnOptions},
		search: &listSearch{text: "ze 07", finds: "Size 07", stays: "+ New option…", hides: "Size 01"}},
	{name: "column menu's option colors", top: keymap.Choosing, open: func(h *harness) {
		h.press("right", "right", "m", "down", "down", "enter", "c")
	}},
	{name: "column menu's statuses", top: keymap.OptionEditor, open: func(h *harness) { h.press("right", "right", "right", "m", "down", "down", "enter") }, made: []madeThings{columnStatuses},
		search: &listSearch{text: "age 07b", finds: "›   Stage 07b", stays: "+ New category…", hides: "Stage 07a"}},
}

// noList are the contexts without a list that has pages: text fields (a
// search's only takes the cursor up and down, and typed digits), questions,
// and the widgets and modes without rows. What a window is over isn't in
// front in it, nor is the key for colors in an editor of options.
var noList = []keymap.Context{
	keymap.Editing, keymap.Prompt, keymap.EditingLines, keymap.Searching, keymap.ServerForm, keymap.Confirm,
	keymap.Number, keymap.ColumnResizing, keymap.Widget, keymap.Canvas, keymap.Base, keymap.Global,
	keymap.OptionColor,
	keymap.Selecting, // the rows of a Checklist or Table, which are listed
}

// arrangeLists saves enough of everything for every list to be long, and a
// Table of 40 tasks on the first canvas.
func arrangeLists(t *testing.T, svc todo.Service) {
	t.Helper()
	labels := make([]string, 20)
	for i := range labels {
		labels[i] = fmt.Sprintf("Size %02d", i)
	}
	var cats []todo.Category
	for i := range 14 {
		cats = append(cats, todo.Category{
			Name:     fmt.Sprintf("Group %02d", i),
			Statuses: options(fmt.Sprintf("Stage %02da", i), fmt.Sprintf("Stage %02db", i)),
		})
	}
	c := mustCreateCollection(t, svc, "Work")
	mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect, Options: options(labels...)})
	mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Stage", Type: todo.TypeStatus, Categories: cats})
	for i := range 40 {
		mustCreateTask(t, svc, c.ID, fmt.Sprintf("Task %02d", i))
	}
	v := mustSaveView(t, svc, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
	mustSaveView(t, svc, todo.View{Name: "Checks", Type: todo.ViewChecklist, Collection: c.ID})
	for i := range 15 {
		mustCreateCollection(t, svc, fmt.Sprintf("Collection %02d", i))
		mustSaveView(t, svc, todo.View{Name: fmt.Sprintf("View %02d", i), Type: todo.ViewTable, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: fmt.Sprintf("Canvas %02d", i), Root: todo.WidgetNode{ViewID: v.ID}})
	}
}

// openList starts the app in the vim keymap and opens p.
func openList(t *testing.T, p listPlace) *harness {
	t.Helper()
	return openListIn(t, p, keymap.Vim())
}

// openListIn starts the app in keymap k and opens p.
func openListIn(t *testing.T, p listPlace, k keymap.Keymap) *harness {
	t.Helper()
	svc := localtest.New(t)
	arrangeLists(t, svc)
	f := newFakeSettings()
	if p.open == nil {
		f = withProblems(badStyle, badColour, badBinding, badEnv)
	}
	c := newFakeConnections(t, svc)
	if p.name == "server connection" {
		c.serve("nas", nasAddress, newRemote(svc))
		c.connected("nas")
	}
	opts := append(withAssistant(assistantSetup, nil), tui.WithKeymap(k), tui.WithSettings(f), tui.WithConnections(c))
	if p.name == "versions to update to" {
		opts = append(opts, tui.WithUpdater(newChoice()))
	}
	h := start(t, svc, listScreen.w, listScreen.h, opts...)
	h.vim = k.LikeVim()
	if p.open != nil {
		p.open(h)
	}
	if got := h.m.Stack()[0]; got != p.top {
		t.Fatalf("%s is in the context %s, want %s:\n%s", p.name, got, p.top, h.screen())
	}
	return h
}

// toRow moves the cursor to the row of a form that starts with label.
func (h *harness) toRow(label string) {
	h.t.Helper()
	for range 60 {
		if strings.Contains(h.screen(), "› "+label) {
			return
		}
		h.press("down")
	}
	h.t.Fatalf("no row %q:\n%s", label, h.screen())
}

// toLabels opens the options a condition on Size asks for in View settings.
func (h *harness) toLabels() {
	h.t.Helper()
	h.press("v")
	h.toRow("Filter")
	h.press("enter")
	h.toRow("            Size")
	h.press("enter", "enter")
}

// drawn is the screen with its styles, which show where a cursor is.
func (h *harness) drawn() string { return h.m.View().Content }

var position = regexp.MustCompile(`(\d+)–(\d+) of \d+`)

// positions are what the frames say of how far their lists are scrolled.
func (h *harness) positions() []string { return position.FindAllString(h.screen(), -1) }

// toEnd presses key until nothing changes.
func (h *harness) toEnd(key string) {
	h.t.Helper()
	for range 200 {
		was := h.drawn()
		h.press(key)
		if h.drawn() == was {
			return
		}
	}
	h.t.Fatalf("%s never stops:\n%s", key, h.screen())
}

// inSight counts the presses of key that move the cursor without scrolling
// the list, and reports whether the next one scrolls it, rather than there
// being no more rows. From either end of the list, that is one less than the
// rows shown.
func (h *harness) inSight(key string) (n int, scrolls bool) {
	h.t.Helper()
	for range 200 {
		was, at := h.drawn(), h.positions()
		h.press(key)
		switch {
		case !slices.Equal(h.positions(), at):
			return n, true
		case h.drawn() == was:
			return n, false
		}
		n++
	}
	h.t.Fatalf("%s never stops:\n%s", key, h.screen())
	return 0, false
}

// In every list a page is the rows shown less one, half a page half of them,
// and a count multiplies each movement, from both ends of the list.
func TestListsMoveAlike(t *testing.T) {
	for _, p := range listPlaces {
		t.Run(p.name, func(t *testing.T) {
			if p.top != keymap.ThemeList { // it draws in other themes, which all apps of a process share
				t.Parallel()
			}
			test(t, func(t *testing.T) {
				h := openList(t, p)
				for _, d := range []struct{ step, back, start, page, half string }{
					{"down", "up", "home", "pgdown", "ctrl+d"},
					{"up", "down", "end", "pgup", "ctrl+u"},
				} {
					// Both ends first, as a form opens on lines above its first row
					// that it doesn't go back to.
					h.toEnd(d.step)
					h.toEnd(d.back)
					from := func() { h.t.Helper(); h.toEnd(d.back) }
					if !p.scrolls && p.top != keymap.CommandPalette { // home and end move the cursor
						start := h.drawn()
						from = func() {
							h.t.Helper()
							h.press(d.start)
							if h.drawn() != start {
								t.Errorf("%s isn't as far as %s goes:\n%s", d.start, d.back, h.screen())
							}
						}
					}
					same := func(steps int, keys ...string) {
						h.t.Helper()
						from()
						h.press(slices.Repeat([]string{d.step}, steps)...)
						want, screen := h.drawn(), h.screen()
						from()
						h.press(keys...)
						if h.drawn() != want {
							t.Errorf("%s shows\n%s\nwant what %d × %s does\n%s", strings.Join(keys, " "), h.screen(), steps, d.step, screen)
						}
					}
					// Digits typed into a text field are text.
					counts := !slices.ContainsFunc(h.m.Stack(), keymap.Context.IsText)
					if counts {
						same(3, "3", d.step)
					}
					if p.scrolls {
						if d.step == "down" {
							h.wantScrolls(counts)
						}
						continue
					}
					from()
					shown, scrolls := h.inSight(d.step)
					shown++
					if scrolls == p.short {
						t.Fatalf("the list scrolls = %v, want %v:\n%s", scrolls, !p.short, h.screen())
					}
					page, half := max(1, shown-1), max(1, shown/2)
					same(page, d.page)
					if counts {
						same(2*page, "2", d.page)
						same(half, d.half)
						same(2*half, "2", d.half)
					}
				}
			})
		})
	}
}

// wantScrolls fails the test unless the page keys scroll the open window by a
// page.
func (h *harness) wantScrolls(counts bool) {
	h.t.Helper()
	// lines are the first and last line shown.
	lines := func() (first, last int) {
		h.t.Helper()
		all := h.positions()
		if len(all) == 0 {
			h.t.Fatalf("nothing scrolls:\n%s", h.screen())
		}
		// The window's frame is drawn below the top edge of what it is over.
		if _, err := fmt.Sscanf(all[len(all)-1], "%d–%d", &first, &last); err != nil {
			h.t.Fatal(err)
		}
		return first, last
	}
	h.press("home")
	_, last := lines()
	h.press("pgdown")
	if first, _ := lines(); first != last {
		h.t.Errorf("pgdown goes to line %d, want %d, the last one shown:\n%s", first, last, h.screen())
	}
	if !counts {
		return
	}
	h.press("pgdown", "pgdown")
	want := h.positions()
	h.press("home", "3", "pgdown")
	if got := h.positions(); !slices.Equal(got, want) {
		h.t.Errorf("3 pgdown goes to %q, want %q", got, want)
	}
}

// TestListPlacesAreAll shows that listPlaces has a list of every context that
// has any, so that a new list is tried too.
func TestListPlacesAreAll(t *testing.T) {
	for c := range tui.ContextTitles {
		if !slices.Contains(noList, c) && !slices.ContainsFunc(listPlaces, func(p listPlace) bool { return p.top == c }) {
			t.Errorf("listPlaces has nothing in the context %s", c)
		}
	}
}
