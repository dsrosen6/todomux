package tui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/taskpage"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// openSettings opens the Settings menu, if the app was given settings.
func (m *Model) openSettings() tea.Cmd {
	if m.opts.settings == nil {
		m.status = "No settings to change"
		return nil
	}
	return m.openOverlay(newSettingsMenu(m.env, m.opts.settings), 0)
}

// settingSavedMsg reports a Settings menu change, or the error that kept
// the old value.
type settingSavedMsg struct {
	err error
}

// settingSaved applies a saved setting to the app. It is applied even if
// the menu has closed since, because the file already holds it.
func (m *Model) settingSaved(msg settingSavedMsg) tea.Cmd {
	if msg.err != nil {
		m.status = msg.err.Error()
		return nil
	}
	if !m.reconfigure() || m.canvas == nil {
		return nil
	}
	return m.checkViews(viewIDs(m.canvas.toTodo(m.canvas.root)), true)
}

// settingsChangedMsg reports that the settings were changed outside the app,
// and what is newly wrong with them if problem isn't nil.
type settingsChangedMsg struct {
	problem error
}

// watchSettings returns a command waiting for the settings to be changed
// outside the app: the config file edited, or written by an assistant or
// another window.
func (m *Model) watchSettings() tea.Cmd {
	s, ctx := m.opts.settings, m.env.Waits
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		err := s.Changed(ctx)
		if ctx.Err() != nil {
			return nil // whatever it was, the next session starts with it
		}
		return settingsChangedMsg{problem: err}
	}
}

// settingsChanged takes note of a change of the settings outside the app,
// which [Model.followSettings] applies, and waits for the next.
func (m *Model) settingsChanged(msg settingsChangedMsg) tea.Cmd {
	m.settingsDue = true
	if msg.problem == nil && len(m.opts.settings.Problems().lines()) > 0 {
		return m.watchSettings() // what was said of those lines is still so
	}
	if m.problemStatus != "" && m.status == m.problemStatus {
		m.status = "" // it is no longer so
	}
	m.settingsProblem = ""
	if msg.problem != nil {
		m.settingsProblem = msg.problem.Error()
	}
	return m.watchSettings()
}

// followSettings applies a change of the settings made outside the app, once
// nothing is in the way (see [Model.busy]), and says what is wrong with them
// once the footer has nothing else to say. Unlike after a change in the
// Settings menu, the user may be in the middle of anything, so what is on
// screen takes the settings as it is: cursors, pickers and menus stay.
func (m *Model) followSettings() tea.Cmd {
	if m.settingsProblem != "" && m.status == "" {
		m.status, m.problemStatus, m.settingsProblem = m.settingsProblem, m.settingsProblem, ""
	}
	if !m.settingsDue || m.busy() {
		return nil
	}
	query := m.env.QueryOptions
	if !m.reconfigure() {
		return nil
	}
	m.reconfigureWidgets()
	for o := m.overlay; o != nil; o = o.under {
		if r, ok := o.overlay.(widget.Reconfigurer); ok {
			r.Reconfigure(m.env)
		}
	}
	if m.env.QueryOptions == query {
		return nil // what the service gave is as it was
	}
	var cmds []tea.Cmd
	if m.canvas != nil {
		for id, l := range m.canvas.leaves {
			cmds = append(cmds, m.toLeaf(id, l.widget.Init()))
		}
	}
	if m.overlay != nil {
		switch o := m.overlay.overlay.(type) { // any under it load when they come back
		case *browser, *taskpage.Model:
			cmds = append(cmds, m.toOverlay(o.Init()))
		}
	}
	return tea.Batch(cmds...)
}

// busy reports whether the user is in the middle of something that other
// settings would spoil: a date half typed would be read in another format,
// a key sequence half typed in another keymap, and a drag would never end
// if the mouse were turned off.
func (m *Model) busy() bool {
	if m.leaving != nil || m.resolver.Pending() != "" || m.drag != nil || m.held != nil || m.thumb != nil {
		return true
	}
	typing := func(stack []keymap.Context) bool { return slices.ContainsFunc(stack, keymap.Context.IsText) }
	for o := m.overlay; o != nil; o = o.under {
		if typing(o.Contexts()) {
			return true
		}
	}
	if m.canvas != nil {
		for _, l := range m.canvas.leaves {
			if typing(l.widget.Contexts()) {
				return true
			}
		}
	}
	return false
}

// reconfigure applies the settings as they are now to the app. Widgets and
// overlays copy some of them when they are built, and it reports whether
// any of those changed; ones built later use the new settings.
func (m *Model) reconfigure() bool {
	m.settingsDue = false
	was := m.opts
	for _, opt := range m.opts.settings.Options() {
		opt(&m.opts)
	}
	if m.opts.pageSize != was.pageSize {
		m.pageSize = m.opts.pageSize
	}
	if m.opts.browserSize != was.browserSize {
		m.browserSize = m.opts.browserSize
	}
	m.chrome = newChrome(m.opts)
	before := m.env
	rebound := !reflect.DeepEqual(m.opts.keymap, was.keymap)
	if rebound {
		m.env.Keymap = m.opts.keymap
		m.resolver = keymap.NewResolver(m.opts.keymap)
	}
	if m.help != nil && (rebound || m.opts.vimModes != was.vimModes) {
		m.help.sections = m.helpSections(m.help.of)
		m.help.searchKey = m.env.KeyFor(keymap.FilterItems, helpStack)
	}
	m.env.QueryOptions = m.opts.query
	m.env.Dates = m.opts.dates
	m.env.NumberStyle = m.opts.numberStyle
	m.env.ColumnMarkers = m.opts.markers
	m.env.Dividers = m.opts.dividers
	m.env.Lines = m.opts.lines
	m.env.DoneLinger = m.opts.doneLinger
	return rebound || m.env.QueryOptions != before.QueryOptions ||
		m.env.Dates != before.Dates || m.env.NumberStyle != before.NumberStyle ||
		m.env.ColumnMarkers != before.ColumnMarkers || m.env.Dividers != before.Dividers || m.env.Lines != before.Lines ||
		m.env.DoneLinger != before.DoneLinger
}

// dim redraws s in style, for an unfocused widget's body with the
// dim_unfocused setting and for the canvas behind a modal. Its own styles
// are dropped: a style inside another breaks it.
func dim(s string, style widget.Look) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = style.Render(l)
	}
	return strings.Join(lines, "\n")
}

// settingsMenu is the Settings overlay: each client setting with its
// value. enter or space cycles the value under the cursor, or opens the list
// of themes of one that is a theme, and ← and → step it back and forth,
// saving it at once; a value forced from outside the config file is
// read-only and says what sets it. The settings are searched by name.
type settingsMenu struct {
	env      widget.Env
	settings Settings
	list     []Setting
	cursor   int
	viewport widget.Viewport
	search   search.List
	// themes is the open list of themes, for the setting under the cursor,
	// shown in place of the settings.
	themes *picker.Picker
	// saving is set while a change is being saved; further changes wait
	// for it, so each cycles from the saved value.
	saving bool
}

// Keymap stacks of the Settings menu, without Global: browsing it, and typing
// a search.
var (
	settingsContexts          = []keymap.Context{keymap.SettingsMenu, keymap.List}
	settingsSearchingContexts = []keymap.Context{keymap.Searching, keymap.SettingsMenu, keymap.List}
)

func newSettingsMenu(env widget.Env, s Settings) *settingsMenu {
	return &settingsMenu{env: env, settings: s, list: s.List()}
}

// Reconfigure implements [widget.Reconfigurer].
func (s *settingsMenu) Reconfigure(env widget.Env) { s.env = env }

// rows are the settings as a search reads them.
func (s *settingsMenu) rows() []search.Row {
	out := make([]search.Row, len(s.list))
	for i, st := range s.list {
		out[i] = search.Row{Key: st.Key, Texts: []string{st.label()}}
	}
	return out
}

// settle puts the cursor on a setting that shows.
func (s *settingsMenu) settle() { s.cursor = s.search.Settle(s.rows(), s.cursor) }

func (s *settingsMenu) Init() tea.Cmd { return nil }

func (s *settingsMenu) Contexts() []keymap.Context {
	if s.themes != nil {
		return []keymap.Context{keymap.ThemeList, keymap.List}
	}
	if s.search.Typing() {
		return settingsSearchingContexts
	}
	return settingsContexts
}

// Action handles an action, showing the cursor row again if the list was
// scrolled away from it.
func (s *settingsMenu) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	if s.themes != nil {
		return s.themesAction(a, count)
	}
	cmd, ok := s.action(a, count)
	if ok {
		s.viewport.Follow()
	}
	return cmd, ok
}

// Scroll and ScrollTo implement [widget.Scroller].
func (s *settingsMenu) Scroll() widget.Scroll {
	if s.themes != nil {
		return s.themes.Scroll()
	}
	return s.viewport.Scroll()
}

func (s *settingsMenu) ScrollTo(first int) {
	if s.themes != nil {
		s.themes.ScrollTo(first)
		return
	}
	s.viewport.ScrollTo(first)
}

// Click implements [clicker]: on the settings, or the open list of themes.
func (s *settingsMenu) Click(_, y int) (tea.Cmd, keymap.Action) {
	if s.themes != nil {
		return nil, s.themes.Click(y)
	}
	return nil, s.search.Click(&s.viewport, y, s.rows(), &s.cursor, keymap.CycleSetting)
}

func (s *settingsMenu) action(a keymap.Action, count int) (tea.Cmd, bool) {
	if s.search.Action(a) {
		s.settle()
		return nil, true
	}
	switch a {
	case keymap.CycleSetting:
		if s.search.Shows(s.rows(), s.cursor) && s.list[s.cursor].Themes != NoThemes {
			return s.openThemes(), true
		}
		return s.step(1), true
	case keymap.NextChoice:
		return s.step(1), true
	case keymap.PrevChoice:
		return s.step(-1), true
	}
	i, ok := s.search.Move(a, count, s.rows(), s.cursor, s.viewport.RowsShown())
	s.cursor = i
	return nil, ok
}

// step saves the value by values away from the setting under the
// cursor's, going round at either end: 1 for the next, -1 for the one
// before.
func (s *settingsMenu) step(by int) tea.Cmd {
	st, cmd, ok := s.changeable()
	if !ok {
		return cmd
	}
	n, i := len(st.Values), slices.Index(st.Values, st.Value)
	if i < 0 && by < 0 {
		i = 0 // an unknown value steps back to the last
	}
	return s.save(st.Key, st.Values[((i+by)%n+n)%n])
}

// changeable returns the setting under the cursor if it can be changed now,
// and otherwise what says why not.
func (s *settingsMenu) changeable() (Setting, tea.Cmd, bool) {
	if s.saving || !s.search.Shows(s.rows(), s.cursor) {
		return Setting{}, nil, false
	}
	st := s.list[s.cursor]
	if st.SetBy != "" {
		return st, widget.ErrorCmd(fmt.Errorf("%s is set by %s", st.label(), st.SetBy)), false
	}
	if len(st.Values) == 0 {
		return st, widget.ErrorCmd(errors.New(st.label() + " has no values to choose from")), false
	}
	return st, nil, true
}

// save saves the setting key as value.
func (s *settingsMenu) save(key, value string) tea.Cmd {
	s.saving = true
	settings := s.settings
	return s.env.Saving(func() (tea.Msg, error) {
		err := settings.Set(key, value)
		return settingSavedMsg{err: err}, err
	})
}

// Text types a key into the search.
func (s *settingsMenu) Text(msg tea.KeyPressMsg) tea.Cmd {
	s.search.Key(msg)
	s.settle()
	s.viewport.Follow()
	return nil
}

func (s *settingsMenu) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case settingSavedMsg:
		s.saving = false
		if msg.err == nil {
			s.themes = nil // it stayed open for the app to keep its colors
		}
		s.list = s.settings.List()
	case settingsChangedMsg:
		s.list = s.settings.List()
	case tea.PasteMsg:
		if s.themes == nil {
			s.search.Paste(msg.Content)
			s.settle()
			s.viewport.Follow()
		}
	}
	return nil
}

func (s *settingsMenu) Title() string { return "Settings" }

func (s *settingsMenu) Hints() []keymap.Action {
	if s.themes != nil {
		return []keymap.Action{keymap.Select, keymap.Cancel}
	}
	return s.search.Hints([]keymap.Action{keymap.CycleSetting, keymap.Cancel})
}

// minSettingLabel is the least of a setting's label that is shown.
const minSettingLabel = 8

// View lists the settings under the search line, each name on the left and its value beside
// it, with what sets a read-only value after it, which takes room from the
// name's column where it needs it, scrolled to keep the cursor in view. The
// cursor row also names the setting's config key, faint, in a column after
// the widest value (after the note on a read-only row), when there is room.
func (s *settingsMenu) View(width, maxHeight int) string {
	if s.themes != nil {
		return s.themes.View(s.env, width, maxHeight)
	}
	labelWidth, valueWidth := 0, 0
	for _, st := range s.list {
		labelWidth = max(labelWidth, ansi.StringWidth(st.label()))
		if st.Themes != NoThemes {
			continue // their names are long, and would leave the keys no room
		}
		for _, v := range append([]string{st.Value}, st.Values...) {
			valueWidth = max(valueWidth, ansi.StringWidth(v))
		}
	}
	// Where the labels would leave the values no room, they are cut.
	labelWidth = max(minSettingLabel, min(labelWidth, width-4-valueWidth))
	shown := s.search.Shown(s.rows())
	top := s.viewport.Place(max(0, slices.Index(shown, s.cursor)), len(shown), maxHeight-1, 1)
	lines := []string{s.search.Line(s.env.KeyFor(keymap.FilterItems, settingsContexts), width)}
	if len(shown) == 0 {
		lines = append(lines, "  "+widget.Faint.Render(search.NoneMatch("settings")))
	}
	for _, i := range shown[top : top+s.viewport.Scroll().Shown] {
		st := s.list[i]
		note := ""
		if st.SetBy != "" {
			note = "  set by " + st.SetBy
		}
		// A note is shown whole: the label's column gives it the room.
		room := width - 2 - ansi.StringWidth(st.Value+note)
		if note == "" {
			room = labelWidth + 2
		}
		labels := max(minSettingLabel, min(labelWidth, room-2))
		text := widget.Fit(st.label(), labels) + "  " + st.Value
		switch {
		case st.SetBy == "" && st.Themes != NoThemes:
			text += " ▾"
		case note != "":
			text += widget.Faint.Render(note)
		}
		if i == s.cursor && st.Label != "" {
			pad := max(2, labelWidth+2+valueWidth+3-ansi.StringWidth(text))
			if key := strings.Repeat(" ", pad) + st.Key; ansi.StringWidth(text+key) <= width-2 {
				text += widget.Faint.Render(key)
			}
		}
		lines = append(lines, widget.ListRow(text, i == s.cursor, width))
	}
	return strings.Join(lines, "\n")
}

// label is the setting's name in the menu: its label, or its key when it
// has none.
func (st Setting) label() string {
	if st.Label != "" {
		return st.Label
	}
	return st.Key
}
