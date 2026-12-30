package tui

import (
	"cmp"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// ConfigProblems are what the app was given as settings but can't use, and
// warnings about what it does use.
type ConfigProblems struct {
	// File is the config file's name, and Path where it is.
	File, Path string
	List       []ConfigProblem
}

// A ConfigProblem is a line of the config file, or an environment variable,
// that is ignored, or a warning about something that is in use.
type ConfigProblem struct {
	// Name is the setting's or the environment variable's, and empty for a
	// warning about the config file as a whole.
	Name string
	// Wrong says what is wrong, Allowed what would be right, and Using
	// what is used instead. The last two may be empty.
	Wrong, Allowed, Using string
	// Line is what [Settings.RemoveLines] knows the line by, empty for an
	// environment variable and for a warning.
	Line string
	// Variable is set for an environment variable, and Warning for a
	// warning.
	Variable, Warning bool
}

// lines are those of p that can be removed from the config file.
func (p ConfigProblems) lines() []string {
	var out []string
	for _, c := range p.List {
		if c.Line != "" {
			out = append(out, c.Line)
		}
	}
	return out
}

// showProblems opens the Config problems window if there is something to
// show in it. It does so once, over the first service the app has: a server
// that can't be used at launch comes first.
func (m *Model) showProblems() tea.Cmd {
	if m.env.Service == nil || m.problemsShown || m.opts.settings == nil {
		return nil
	}
	m.problemsShown = true
	p := m.opts.settings.Problems()
	if len(p.List) == 0 {
		return nil
	}
	return m.openOverlay(&problemsDialog{env: m.env, settings: m.opts.settings, problems: p}, 0)
}

// linesRemovedMsg is the end of removing lines from the config file: how
// many, or why not.
type linesRemovedMsg struct {
	n   int
	err error
}

// linesRemoved says what became of the lines, and has the app take the
// settings as they are now, which others may have changed as well.
func (m *Model) linesRemoved(msg linesRemovedMsg) {
	if msg.err != nil {
		m.status = msg.err.Error()
		return
	}
	m.settingsDue = true
	m.notice = fmt.Sprintf("Removed %d lines from %s", msg.n, m.opts.settings.Problems().File)
	if msg.n == 1 {
		m.notice = strings.Replace(m.notice, "lines", "line", 1)
	}
	m.status = m.notice
}

// problemsDialog is the Config problems window: what is ignored of the
// config file and the environment, what is used instead, and a way to remove
// the lines from the file; and the warnings, which have no line to remove.
type problemsDialog struct {
	env      widget.Env
	settings Settings
	problems ConfigProblems
	rows     widget.Viewport
	// removing is set while the lines are being removed.
	removing bool
}

func (d *problemsDialog) Init() tea.Cmd                { return nil }
func (d *problemsDialog) Text(tea.KeyPressMsg) tea.Cmd { return nil }
func (d *problemsDialog) Title() string                { return "Config problems" }

// short implements [shortOverlay].
func (d *problemsDialog) short() {}

func (d *problemsDialog) Contexts() []keymap.Context {
	return []keymap.Context{keymap.ConfigProblems, keymap.List}
}

// Scroll and ScrollTo implement [widget.Scroller].
func (d *problemsDialog) Scroll() widget.Scroll { return d.rows.Scroll() }
func (d *problemsDialog) ScrollTo(first int)    { d.rows.ScrollTo(first) }

func (d *problemsDialog) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	switch a {
	case keymap.Select:
		return widget.Close, true
	case keymap.RemoveLines:
		lines := d.problems.lines()
		if d.removing || len(lines) == 0 {
			return nil, true
		}
		d.removing = true
		s := d.settings
		return d.env.Saving(func() (tea.Msg, error) {
			err := s.RemoveLines(lines)
			return linesRemovedMsg{n: len(lines), err: err}, err
		}), true
	}
	return nil, scrollRows(&d.rows, a, count)
}

// Update follows the config file. Once nothing in it is ignored any more,
// because the lines were removed here or put right elsewhere, or there is
// nothing at all to show, there is nothing left to do in the window, and it
// closes.
func (d *problemsDialog) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case linesRemovedMsg:
		d.removing = false
		if msg.err != nil {
			return nil
		}
	case settingsChangedMsg:
	default:
		return nil
	}
	had := len(d.problems.lines()) > 0
	d.problems = d.settings.Problems()
	if had && len(d.problems.lines()) == 0 || len(d.problems.List) == 0 {
		return widget.Close
	}
	return nil
}

func (d *problemsDialog) Hints() []keymap.Action {
	if len(d.problems.lines()) == 0 {
		return []keymap.Action{keymap.Cancel}
	}
	return []keymap.Action{keymap.RemoveLines, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler].
func (d *problemsDialog) HintLabel(a keymap.Action) string {
	switch a {
	case keymap.RemoveLines:
		if len(d.problems.lines()) == 1 {
			return "remove this line"
		}
		return "remove these lines"
	case keymap.Cancel:
		return "close"
	}
	return ""
}

func (d *problemsDialog) View(width, maxHeight int) string {
	lines := d.lines(width)
	first := d.rows.Place(-1, len(lines), maxHeight, 0)
	return widget.Block(lines[first:], width, min(len(lines), maxHeight))
}

// lines draws all of the window: the file's lines and where the file is, the
// variables, and the warnings.
func (d *problemsDialog) lines(width int) []string {
	var file, variables, warnings []ConfigProblem
	names := 0
	warnsOfFile := false
	for _, p := range d.problems.List {
		p.Name = cmp.Or(p.Name, d.problems.File)
		names = max(names, ansi.StringWidth(p.Name))
		switch {
		case p.Warning:
			warnings = append(warnings, p)
			warnsOfFile = warnsOfFile || !p.Variable
		case p.Variable:
			variables = append(variables, p)
		default:
			file = append(file, p)
		}
	}
	names = min(names, width*2/5)

	var lines []string
	section := func(one, many string, list []ConfigProblem) {
		if len(list) == 0 {
			return
		}
		if lines != nil {
			lines = append(lines, "")
		}
		head := one
		if len(list) > 1 {
			head = many
		}
		lines = append(append(lines, wrapLines(head, width)...), "")
		lines = append(lines, problemLines(list, names, width)...)
	}
	path := func() {
		lines = append(lines, "")
		for _, l := range strings.Split(ansi.Hardwrap(d.problems.Path, width, true), "\n") {
			lines = append(lines, widget.Faint.Render(l))
		}
	}
	section("This line in "+d.problems.File+" was ignored:", "These lines in "+d.problems.File+" were ignored:", file)
	if len(file) > 0 {
		path()
	}
	section("This environment variable was ignored:", "These environment variables were ignored:", variables)
	section("This works, but should be put right:", "These work, but should be put right:", warnings)
	if len(file) == 0 && warnsOfFile {
		path()
	}
	return lines
}

// problemLines draws list, each name in a column names wide and beside it
// what is wrong, with what is allowed below. What is used instead goes in a
// column of its own at the right if all of it fits there, and else below too.
func problemLines(list []ConfigProblem, names, width int) []string {
	const gap = 3
	room := max(1, width-names-gap)
	wrong, using := 0, 0
	for _, p := range list {
		if p.Using != "" {
			wrong = max(wrong, ansi.StringWidth(widget.Unmarked(p.Wrong)), ansi.StringWidth(widget.Unmarked(p.Allowed))+2)
			using = max(using, ansi.StringWidth(widget.Unmarked(usingText(p))))
		}
	}
	beside := wrong+gap+using <= room

	var out []string
	for _, p := range list {
		says := wrapLines(p.Wrong, room)
		if beside && p.Using != "" {
			says[0] = widget.Fit(says[0], wrong+gap) + usingText(p)
		}
		if p.Allowed != "" {
			says = append(says, wrapLines("("+p.Allowed+")", room)...)
		}
		if !beside && p.Using != "" {
			says = append(says, wrapLines(usingText(p), room)...)
		}
		called := strings.Split(ansi.Wrap(p.Name, max(1, names), "_"), "\n")
		for i := range max(len(called), len(says)) {
			name, say := "", ""
			if i < len(called) {
				name = called[i]
			}
			if i < len(says) {
				say = says[i]
			}
			out = append(out, widget.Fit(name, names+gap)+say)
		}
	}
	return out
}

func usingText(p ConfigProblem) string { return "using " + p.Using }

// wrapLines wraps s to width at its spaces, any commands it names in the
// accent color.
func wrapLines(s string, width int) []string {
	return widget.WholeWordLines(nil, s, width)
}
