package tui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/collsettings"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// palette is the command palette overlay (`:`): a search field over a
// list of everything that can be reached by name, which narrows as the
// user types. It lists the actions of the widget it was opened from, then
// each canvas, each collection's settings and browser, and each view,
// which goes into that widget. Canvases are the root's live list; collections and views
// are re-read after every change to them.
//
// An entry is run by the root once the palette has closed, so adding a
// kind of entry is a loop in [palette.entries] and a run function.
type palette struct {
	env widget.Env
	// actions are the entries for the widget's actions, built when the
	// palette opens, with the keys that trigger them there.
	actions []paletteEntry
	// canvases returns every canvas and the open one's index.
	canvases func() ([]canvasRef, int)
	// canAssign is set when the palette was opened from a widget, which
	// a view entry fills.
	canAssign bool

	views       []todo.View
	collections []todo.Collection

	field    textfield.Field
	cursor   int
	viewport widget.Viewport
}

// A paletteEntry is one thing the palette can do.
type paletteEntry struct {
	// label is what the entry is found by and shows, such as
	// "Split right" or "Canvas: Work".
	label string
	// detail is shown faint at the right: an action's key, or what a
	// view is.
	detail string
	// run does it, on the root, after the palette has closed. leaf is
	// the widget the palette was opened from, 0 for none.
	run func(m *Model, leaf layout.LeafID) tea.Cmd
}

// paletteRunMsg asks the root to close the palette and run an entry.
type paletteRunMsg struct {
	run func(m *Model, leaf layout.LeafID) tea.Cmd
}

// paletteLoadedMsg carries the collections and views the palette lists.
type paletteLoadedMsg struct {
	views       []todo.View
	collections []todo.Collection
}

// paletteSkips are actions the palette doesn't offer: moving through a
// list and cancelling mean nothing once it has closed, opening it
// again from itself is pointless, and some are other ways of doing what is
// listed already.
var paletteSkips = map[keymap.Action]bool{
	keymap.Cancel: true, keymap.Palette: true, keymap.Select: true,
	keymap.CursorUp: true, keymap.CursorDown: true, keymap.CursorTop: true, keymap.CursorBottom: true,
	keymap.CursorPageUp: true, keymap.CursorPageDown: true,
	keymap.CellLeft: true, keymap.CellRight: true,
	keymap.HalfPageUp: true, keymap.HalfPageDown: true, keymap.CursorRow: true,
	keymap.FirstColumn: true, keymap.LastColumn: true,
	keymap.NextMatch: true, keymap.PrevMatch: true,
	// Ways of doing what is listed already: deleting, copying, editing and
	// resizing.
	keymap.DeleteDown: true, keymap.DeleteUp: true, keymap.DeleteToTop: true, keymap.DeleteToBottom: true,
	keymap.CopyDown: true, keymap.CopyUp: true, keymap.CopyToTop: true, keymap.CopyToBottom: true,
	keymap.EditAtStart: true, keymap.EditAtEnd: true, keymap.ClearEdit: true,
	keymap.NarrowWidget: true, keymap.WidenWidget: true, keymap.ShortenWidget: true, keymap.HeightenWidget: true,
}

// openPalette opens the command palette over the focused widget, or the
// canvas when no widget is focused.
func (m *Model) openPalette() tea.Cmd {
	id, w := m.focused()
	stack := canvasStack
	if w != nil {
		stack = widget.Stack(w)
	}
	p := &palette{env: m.env, canvases: m.canvasList, canAssign: w != nil}
	offered := stack
	if !slices.Contains(stack, keymap.Base) {
		// Over a widget's menu no key quits, but the entry does.
		offered = append(slices.Clone(stack), keymap.Base)
	}
	for _, a := range m.env.Keymap.ActionsIn(offered) {
		selecting := slices.Contains(stack, keymap.Selecting)
		if paletteSkips[a] || selecting && (a.ForOneTask() || a == keymap.SelectTasks) || !selecting && a == keymap.EndSelection {
			continue
		}
		e := paletteEntry{
			label:  capitalize(a.Description()),
			detail: m.env.KeyFor(a, stack),
			run:    func(m *Model, _ layout.LeafID) tea.Cmd { return m.action(a, 0) },
		}
		if a == keymap.Server {
			m.nameConnection(&e)
		}
		if m.nameLock(&e, a, id) {
			p.actions = append(p.actions, e)
		}
	}
	return m.openOverlay(p, id)
}

// entries lists every entry, in order: actions, canvases, collections'
// settings and browsers, then views.
func (p *palette) entries() []paletteEntry {
	out := append([]paletteEntry(nil), p.actions...)
	canvases, current := p.canvases()
	for i, c := range canvases {
		e := paletteEntry{label: "Canvas: " + c.name, run: func(m *Model, _ layout.LeafID) tea.Cmd { return m.switchTo(c.id) }}
		if i == current {
			e.detail = "open"
		}
		out = append(out, e)
	}
	names := map[todo.CollectionID]string{}
	for _, c := range p.collections {
		names[c.ID] = c.Name
		out = append(out, paletteEntry{
			label: "Collection settings: " + c.Name,
			run: func(m *Model, leaf layout.LeafID) tea.Cmd {
				return m.openOverlay(collsettings.New(m.env, c.ID), leaf)
			},
		})
		// Opened from here, the browser closes straight to the canvas.
		out = append(out, paletteEntry{
			label: "Browse tasks: " + c.Name,
			run: func(m *Model, leaf layout.LeafID) tea.Cmd {
				return m.openOverlay(newBrowser(m.env, c.ID, false), leaf)
			},
		})
	}
	if p.canAssign {
		for _, v := range p.views {
			out = append(out, paletteEntry{
				label:  "Show view: " + v.Name,
				detail: widget.TypeName(v.Type) + " · " + names[v.Collection],
				run:    func(m *Model, leaf layout.LeafID) tea.Cmd { return m.showView(leaf, v) },
			})
		}
	}
	return out
}

// showView puts v in the widget leaf, if it is still on the canvas.
func (m *Model) showView(leaf layout.LeafID, v todo.View) tea.Cmd {
	if m.canvas == nil {
		return nil
	}
	if _, ok := m.canvas.leaves[leaf]; !ok {
		return nil
	}
	return m.assign(leaf, v)
}

// matches returns the entries whose label holds every word typed,
// ignoring case, in any order: a word matches when its letters appear in
// the label in order, not necessarily together ("wrk" finds "Work").
// Better matches come first (see [fuzzyScore]); ties keep the entries'
// order. A Vim command typed in full comes before them all, where the
// keymap has those (see [vimCommand]).
func (p *palette) matches() []paletteEntry {
	if p.env.Keymap.LikeVim() {
		if e, ok := vimCommand(strings.TrimSpace(p.field.Value())); ok {
			return append([]paletteEntry{e}, p.search()...)
		}
	}
	return p.search()
}

// search returns the entries that match what is typed.
func (p *palette) search() []paletteEntry {
	words := strings.Fields(strings.ToLower(p.field.Value()))
	type scored struct {
		e     paletteEntry
		score int
	}
	var found []scored
	for _, e := range p.entries() {
		label := []rune(strings.ToLower(e.label))
		total, ok := 0, true
		for _, w := range words {
			s, hit := fuzzyScore([]rune(w), label)
			if !hit {
				ok = false
				break
			}
			total += s
		}
		if ok {
			found = append(found, scored{e, total})
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int { return b.score - a.score })
	out := make([]paletteEntry, len(found))
	for i, f := range found {
		out[i] = f.e
	}
	return out
}

// vimCommand returns the entry for the Vim command that typed is exactly,
// if it is one.
func vimCommand(typed string) (paletteEntry, bool) {
	does := func(a keymap.Action) func(*Model, layout.LeafID) tea.Cmd {
		return func(m *Model, _ layout.LeafID) tea.Cmd { return m.action(a, 0) }
	}
	e := paletteEntry{detail: ":" + typed}
	switch typed {
	case "q", "wq", "x", "q!", "wq!", "x!":
		e.label = "Close widget, or quit if it's the last"
		e.run = func(m *Model, _ layout.LeafID) tea.Cmd { return m.closeOrQuit(strings.HasSuffix(typed, "!")) }
	case "qa", "wqa", "xa", "qa!", "wqa!", "xa!":
		e.label, e.run = "Quit", does(keymap.Quit)
	case "w":
		e.label = "Everything is already saved"
		e.run = func(m *Model, _ layout.LeafID) tea.Cmd {
			m.good("Everything is already saved")
			return nil
		}
	case "sp":
		e.label, e.run = "Split below", does(keymap.SplitBelow)
	case "vs":
		e.label, e.run = "Split right", does(keymap.SplitRight)
	case "h":
		e.label, e.run = "Help", does(keymap.Help)
	case "noh":
		e.label = "Clear search"
		e.run = func(m *Model, _ layout.LeafID) tea.Cmd {
			if _, w := m.focused(); w != nil {
				if _, ok := w.(search.Searcher); ok {
					if s, ok := w.(widget.Selecter); ok {
						s.EndSelection() // which Cancel would end instead
					}
					return m.action(keymap.Cancel, 0)
				}
			}
			return nil
		}
	default:
		if typed == "" || strings.Trim(typed, "0123456789") != "" {
			return e, false
		}
		n, err := strconv.Atoi(typed)
		if err != nil {
			n = math.MaxInt32 // past any last row
		}
		n = max(1, n)
		e.label = fmt.Sprintf("Go to row %d", n)
		e.run = func(m *Model, _ layout.LeafID) tea.Cmd {
			if !slices.Contains(m.stack(), keymap.List) {
				m.status = "There are no rows here to go to"
				return nil
			}
			return m.action(keymap.CursorRow, n)
		}
	}
	return e, true
}

// Weights of [fuzzyScore]: a letter that follows the previous one
// matched, one at the start of a word of the label, and how far into the
// label the first letter may sit before it costs a point.
const (
	fuzzyLetter      = 1
	fuzzyConsecutive = 4
	fuzzyWordStart   = 6
	fuzzyLateEvery   = 4
)

// fuzzyScore reports whether word's letters appear in label in order,
// and how well: each letter scores, more when it follows the previous
// one directly or starts a word of the label, and the later the first
// letter sits the less it scores. It takes the best-scoring way through
// the label. Both are already lower-case.
func fuzzyScore(word, label []rune) (int, bool) {
	if len(word) == 0 {
		return 0, true
	}
	const none = math.MinInt / 2
	// prev[j] is the best score of word[:i] with word[i-1] at label[j].
	prev := make([]int, len(label))
	cur := make([]int, len(label))
	for i, r := range word {
		// best is the best prev[k] for k < j-1, carried along j.
		best := none
		for j, l := range label {
			if j >= 2 {
				best = max(best, prev[j-2])
			}
			cur[j] = none
			if l != r {
				continue
			}
			gain := fuzzyLetter
			if j == 0 || !isWordRune(label[j-1]) {
				gain += fuzzyWordStart
			}
			if i == 0 {
				cur[j] = gain - j/fuzzyLateEvery
				continue
			}
			from := best
			if j >= 1 && prev[j-1] > none {
				from = max(from, prev[j-1]+fuzzyConsecutive)
			}
			if from > none {
				cur[j] = from + gain
			}
		}
		prev, cur = cur, prev
	}
	score := none
	for _, s := range prev {
		score = max(score, s)
	}
	return score, score > none
}

// isWordRune reports whether r is part of a word: a letter or digit.
func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// capitalize upper-cases s's first letter: "split right" is listed as
// "Split right".
func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// Init loads the collections and views.
func (p *palette) Init() tea.Cmd {
	env := p.env
	return func() tea.Msg {
		views, err := env.Service.ListViews(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		collections, err := env.Service.ListCollections(env.Ctx)
		if err != nil {
			return widget.ErrorMsg{Err: err}
		}
		return paletteLoadedMsg{views: views, collections: collections}
	}
}

func (p *palette) Contexts() []keymap.Context {
	return []keymap.Context{keymap.CommandPalette}
}

// Action moves through the list and runs the entry under the cursor.
// Cancel is left to the root, which closes the palette.
func (p *palette) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	list := p.matches()
	last := len(list) - 1
	p.cursor = max(0, min(p.cursor, last))
	switch a {
	case keymap.Select:
		if last < 0 {
			return nil, true
		}
		run := list[p.cursor].run
		return func() tea.Msg { return paletteRunMsg{run: run} }, true
	case keymap.DeleteWord, keymap.DeleteToStart:
		p.field.Delete(a)
		p.cursor = 0
	default:
		i, ok := widget.MoveCursor(a, count, p.cursor, len(list), p.viewport.RowsShown())
		if !ok {
			return nil, false
		}
		p.cursor = i
	}
	p.viewport.Follow()
	return nil, true
}

// Scroll and ScrollTo implement [widget.Scroller].
func (p *palette) Scroll() widget.Scroll { return p.viewport.Scroll() }
func (p *palette) ScrollTo(first int)    { p.viewport.ScrollTo(first) }

// Click implements [clicker]: what is typed only searches the list.
func (p *palette) Click(_, y int) (tea.Cmd, keymap.Action) {
	return nil, p.viewport.Click(y, &p.cursor, keymap.Select)
}

// Text types into the search field. The list narrows, and the cursor
// goes back to its best match, the first.
func (p *palette) Text(msg tea.KeyPressMsg) tea.Cmd {
	before := p.field.Value()
	p.field.Key(msg)
	if p.field.Value() != before {
		p.cursor = 0
		p.viewport.Follow()
	}
	return nil
}

// Update takes the loaded lists, re-reads them after a change to
// collections or views, and pastes into the field.
func (p *palette) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case paletteLoadedMsg:
		p.views, p.collections = msg.views, msg.collections
	case todo.Event:
		if msg.Kind != todo.TaskUpdated {
			return p.Init()
		}
	case tea.PasteMsg:
		p.field.Paste(msg.Content)
		p.cursor = 0
	}
	return nil
}

func (p *palette) Title() string { return "Command palette" }

func (p *palette) Hints() []keymap.Action {
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// View draws the search field, a rule, and the matching entries, each
// label with its detail faint at the right, the cursor row highlighted.
// The list fills the box, which keeps its height as the list narrows.
func (p *palette) View(width, maxHeight int) string {
	lines := []string{
		widget.Accent.Render(":") + " " + p.field.View(width-2),
		widget.Faint.Render(strings.Repeat("─", width)),
	}
	room := max(0, maxHeight-len(lines))
	list := p.matches()
	p.cursor = max(0, min(p.cursor, len(list)-1))
	first := p.viewport.Place(p.cursor, len(list), room, len(lines))
	if len(list) == 0 && room > 0 {
		lines = append(lines, widget.Faint.Render("No commands match"))
	}
	for i := first; i < first+p.viewport.Scroll().Shown; i++ {
		lines = append(lines, paletteLine(list[i], width, i == p.cursor))
	}
	return widget.Block(lines, width, min(maxHeight, 2+room))
}

// minPaletteDetail is the least of an entry's detail worth drawing.
const minPaletteDetail = 4

// paletteLine draws one entry width cells wide, the cursor's marked and
// highlighted as the manager's is.
func paletteLine(e paletteEntry, width int, cursor bool) string {
	room := max(1, width-2) // beside the cursor's mark
	// The label comes first: a detail too long for what the label leaves
	// is cut, and left out where hardly any of it would show.
	detailW := ansi.StringWidth(e.detail)
	labelW := room
	if detailW > 0 {
		labelW = max(min(ansi.StringWidth(e.label), room), room-detailW-2)
		if room-labelW-2 < min(detailW, minPaletteDetail) {
			labelW, detailW = room, 0
		}
	}
	text := widget.Fit(e.label, labelW)
	if detailW > 0 {
		text += widget.Faint.Render("  " + widget.Fit(e.detail, room-labelW-2))
	}
	return widget.ListRow(text, cursor, width)
}
