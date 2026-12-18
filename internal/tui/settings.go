package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// openSettings opens the Settings menu, if the app was given settings.
func (m *Model) openSettings() tea.Cmd {
	if m.opts.settings == nil {
		m.status = "No settings to change"
		return nil
	}
	return m.openOverlay(newSettingsMenu(m.opts.settings), 0)
}

// settingSavedMsg reports a Settings menu change: the options applying
// the new configuration and the settings as they are now, or the error
// that kept the old value.
type settingSavedMsg struct {
	opts []Option
	list []Setting
	err  error
}

// settingSaved applies a saved setting to the app. It is applied even if
// the menu has closed since, because the file already holds it.
func (m *Model) settingSaved(msg settingSavedMsg) tea.Cmd {
	if msg.err != nil {
		m.status = msg.err.Error()
		return nil
	}
	return m.reconfigure(msg.opts)
}

// reconfigure applies opts to the running app. Widgets copy the display
// settings when they are built, so when one of those changes, every
// widget on the canvas is rebuilt; widgets built later (on other
// canvases, or in View settings) use the new settings.
func (m *Model) reconfigure(opts []Option) tea.Cmd {
	was := m.opts
	for _, opt := range opts {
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
	m.env.QueryOptions = m.opts.query
	m.env.Dates = m.opts.dates
	m.env.NumberStyle = m.opts.numberStyle
	m.env.ColumnMarkers = m.opts.markers
	m.env.Dividers = m.opts.dividers
	m.env.DoneLinger = m.opts.doneLinger
	if m.canvas == nil || (m.env.QueryOptions == before.QueryOptions &&
		m.env.Dates == before.Dates && m.env.NumberStyle == before.NumberStyle &&
		m.env.ColumnMarkers == before.ColumnMarkers && m.env.Dividers == before.Dividers &&
		m.env.DoneLinger == before.DoneLinger) {
		return nil
	}
	return m.checkViews(viewIDs(m.canvas.toTodo(m.canvas.root)), true)
}

// dim redraws s in style, for an unfocused widget's body with the
// dim_unfocused setting and for the canvas behind a modal. Its own styles
// are dropped: a style inside another breaks it.
func dim(s string, style lipgloss.Style) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = style.Render(l)
	}
	return strings.Join(lines, "\n")
}

// settingsMenu is the Settings overlay: each client setting with its
// value. enter or space cycles the value under the cursor, and ← and →
// step it back and forth, saving it at once; a value forced from outside the config file is read-only and says
// what sets it.
type settingsMenu struct {
	settings Settings
	list     []Setting
	cursor   int
	viewport widget.Viewport
	// saving is set while a change is being saved; further changes wait
	// for it, so each cycles from the saved value.
	saving bool
}

func newSettingsMenu(s Settings) *settingsMenu {
	return &settingsMenu{settings: s, list: s.List()}
}

func (s *settingsMenu) Init() tea.Cmd { return nil }

func (s *settingsMenu) Contexts() []keymap.Context {
	return []keymap.Context{keymap.SettingsMenu, keymap.List}
}

// Action handles an action, showing the cursor row again if the list was
// scrolled away from it.
func (s *settingsMenu) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	cmd, ok := s.action(a, count)
	if ok {
		s.viewport.Follow()
	}
	return cmd, ok
}

// Scroll and ScrollTo implement [widget.Scroller].
func (s *settingsMenu) Scroll() widget.Scroll { return s.viewport.Scroll() }
func (s *settingsMenu) ScrollTo(first int)    { s.viewport.ScrollTo(first) }

func (s *settingsMenu) action(a keymap.Action, _ int) (tea.Cmd, bool) {
	last := len(s.list) - 1
	switch a {
	case keymap.CursorUp:
		s.cursor = max(0, s.cursor-1)
	case keymap.CursorDown:
		s.cursor = max(0, min(last, s.cursor+1))
	case keymap.CursorTop, keymap.CursorPageUp:
		s.cursor = 0
	case keymap.CursorBottom, keymap.CursorPageDown:
		s.cursor = max(0, last)
	case keymap.CycleSetting, keymap.NextChoice:
		return s.step(1), true
	case keymap.PrevChoice:
		return s.step(-1), true
	default:
		return nil, false
	}
	return nil, true
}

// step saves the value by values away from the setting under the
// cursor's, going round at either end: 1 for the next, -1 for the one
// before.
func (s *settingsMenu) step(by int) tea.Cmd {
	if s.saving || s.cursor >= len(s.list) {
		return nil
	}
	st := s.list[s.cursor]
	if st.SetBy != "" {
		return widget.ErrorCmd(fmt.Errorf("%s is set by %s", st.label(), st.SetBy))
	}
	if len(st.Values) == 0 {
		return widget.ErrorCmd(errors.New(st.label() + " has no values to choose from"))
	}
	n, i := len(st.Values), slices.Index(st.Values, st.Value)
	if i < 0 && by < 0 {
		i = 0 // an unknown value steps back to the last
	}
	next := st.Values[((i+by)%n+n)%n]
	s.saving = true
	settings := s.settings
	return func() tea.Msg {
		opts, err := settings.Set(st.Key, next)
		return settingSavedMsg{opts: opts, list: settings.List(), err: err}
	}
}

func (s *settingsMenu) Text(tea.KeyPressMsg) tea.Cmd { return nil }

func (s *settingsMenu) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(settingSavedMsg); ok {
		s.saving = false
		s.list = msg.list
	}
	return nil
}

func (s *settingsMenu) Title() string { return "Settings" }

func (s *settingsMenu) Hints() []keymap.Action {
	return []keymap.Action{keymap.CycleSetting, keymap.Cancel}
}

// View lists the settings, each name on the left and its value beside
// it, with what sets a read-only value after it, scrolled to keep the
// cursor in view. The cursor row also names the setting's config key,
// faint, in a column after the widest value (after the note on a
// read-only row), when there is room.
func (s *settingsMenu) View(width, maxHeight int) string {
	labelWidth, valueWidth := 0, 0
	for _, st := range s.list {
		labelWidth = max(labelWidth, ansi.StringWidth(st.label()))
		for _, v := range append([]string{st.Value}, st.Values...) {
			valueWidth = max(valueWidth, ansi.StringWidth(v))
		}
	}
	top := s.viewport.Place(s.cursor, len(s.list), maxHeight, 0)
	var lines []string
	for i := top; i < top+s.viewport.Scroll().Shown; i++ {
		st := s.list[i]
		text := widget.Fit(st.label(), labelWidth+2) + st.Value
		if st.SetBy != "" {
			text += widget.Faint.Render("  set by " + st.SetBy)
		}
		if i != s.cursor {
			lines = append(lines, widget.Fit(text, width))
			continue
		}
		if st.Label != "" {
			pad := max(2, labelWidth+2+valueWidth+3-ansi.StringWidth(text))
			if key := strings.Repeat(" ", pad) + st.Key; ansi.StringWidth(text+key) <= width {
				text += widget.Faint.Render(key)
			}
		}
		lines = append(lines, widget.Highlight(text, width))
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
