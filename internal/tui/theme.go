package tui

import (
	"image/color"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file is which colors the app is drawn in: those its settings ask for,
// which may depend on the terminal's background, or while a list of themes is
// open, those of the one under its cursor. View works it out each time, so a
// change of any of these shows at once, and nothing has to be put back.

// theme returns the colors to draw the app in now.
func (m *Model) theme() theme.Theme {
	if s := m.openThemes(); s != nil {
		if name, light, ok := s.previewed(); ok {
			return m.opts.theme.Named(light, name)
		}
	}
	if m.opts.theme.Mode == theme.Terminal {
		return m.opts.theme.OnTerminal(m.background, m.foreground)
	}
	return m.opts.theme.Theme(m.light)
}

// paint returns the background to give the terminal, or nil to leave it its
// own: the theme's while a list of themes is open, so that each shows as it
// is meant to, and with the paint_background setting always. Where the
// theme depends on the terminal's background, that waits for the terminal
// to say what it is, as once painted it would only say the painted one.
func (m *Model) paint() color.Color {
	switch {
	case m.choosingTheme():
		return m.theme().Background
	case m.opts.theme.Paint && (m.answered || !m.opts.theme.FollowsBackground()):
		return m.theme().Background
	}
	return nil
}

// sameColor reports whether a and b are the same color.
func sameColor(a, b color.Color) bool {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	return ar>>8 == br>>8 && ag>>8 == bg>>8 && ab>>8 == bb>>8
}

// choosingTheme reports whether a list of themes is open.
func (m *Model) choosingTheme() bool { return m.openThemes() != nil }

// openThemes returns the Settings menu if a list of themes is open in it.
func (m *Model) openThemes() *settingsMenu {
	if m.overlay == nil {
		return nil
	}
	if s, ok := m.overlay.overlay.(*settingsMenu); ok && s.themes != nil {
		return s
	}
	return nil
}

// askBackground returns a command asking the terminal for its background
// and text colors, if the theme depends on them: once, and again each time
// the terminal gets the focus. The answer comes as a [tea.BackgroundColorMsg]
// and a [tea.ForegroundColorMsg], if at all;
// nothing waits for it. Bubble Tea sees to it that one still on its way when
// the app quits doesn't end up in the shell.
func (m *Model) askBackground() tea.Cmd {
	if !m.opts.theme.FollowsTerminal() {
		m.asked = false // it may be out of date when the theme does again
		return nil
	}
	if m.asked {
		return nil
	}
	m.asked = true
	return func() tea.Msg { return askBackgroundMsg{} }
}

// openThemes opens the list of themes for the setting under the cursor, on
// the one it has.
func (s *settingsMenu) openThemes() tea.Cmd {
	st, cmd, ok := s.changeable()
	if !ok {
		return cmd
	}
	s.themes = &picker.Picker{
		Title: st.label(), Choices: st.Values, Cursor: max(0, slices.Index(st.Values, st.Value)),
		Chosen: func(i int) tea.Cmd { return s.save(st.Key, st.Values[i]) },
	}
	return nil
}

// previewed returns the theme under the cursor of the open list, and whether
// it is a light one.
func (s *settingsMenu) previewed() (name string, light, ok bool) {
	if s.themes == nil || s.cursor >= len(s.list) {
		return "", false, false
	}
	return s.themes.Choices[s.themes.Cursor], s.list[s.cursor].Themes == LightThemes, true
}

// themesAction handles an action while a list of themes is open. The one
// chosen is saved before the list closes, so that its colors stay, and if it
// can't be, the list is still there.
func (s *settingsMenu) themesAction(a keymap.Action, count int) (tea.Cmd, bool) {
	if s.saving {
		return nil, true
	}
	cmd, open, ok := s.themes.Action(a, count)
	if !open && !s.saving {
		s.themes = nil
	}
	return cmd, ok
}

// HintLabel implements [widget.HintLabeler].
func (s *settingsMenu) HintLabel(a keymap.Action) string {
	switch {
	case s.themes != nil && a == keymap.Select:
		return "save"
	case a == keymap.CycleSetting && s.cursor < len(s.list) && s.list[s.cursor].Themes != NoThemes:
		return "choose"
	case s.themes == nil:
		return s.search.HintLabel(a)
	}
	return ""
}

var _ widget.HintLabeler = (*settingsMenu)(nil)
