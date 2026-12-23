package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// About is what the About todomux window shows. It holds no secret.
type About struct {
	// Version is this todomux's, as `todomux --version` prints it.
	Version string
	// Config is the path of the config file, whether or not there is one.
	Config string
	// Database is the path of the local database the tasks are in, empty
	// when they come from a server.
	Database string
	// Server is what to call the server the tasks come from, and Address
	// its addresses, separated by ", ". Both are empty without one.
	Server, Address string
	// ServerVersion is the server's version, empty when it isn't known.
	ServerVersion string
	// Lost is why the server can't be reached now, nil while it can.
	Lost error
}

// WithAbout gives the app what to show in the About todomux window. It is
// asked each time the window opens, as where the tasks come from may change.
// Without it, the window doesn't open.
func WithAbout(about func() About) Option {
	return func(o *options) { o.about = about }
}

// openAbout opens the About todomux window, if the app was told what goes in
// it.
func (m *Model) openAbout() tea.Cmd {
	if m.opts.about == nil {
		m.status = "Nothing is known about this todomux"
		return nil
	}
	return m.openOverlay(&aboutWindow{about: m.opts.about()}, 0)
}

// aboutWindow shows an [About], as it was when the window opened.
type aboutWindow struct {
	about About
	rows  widget.Viewport
}

func (w *aboutWindow) Init() tea.Cmd                { return nil }
func (w *aboutWindow) Update(tea.Msg) tea.Cmd       { return nil }
func (w *aboutWindow) Text(tea.KeyPressMsg) tea.Cmd { return nil }
func (w *aboutWindow) Title() string                { return "About todomux" }
func (w *aboutWindow) Contexts() []keymap.Context   { return []keymap.Context{keymap.List} }

// short implements [shortOverlay].
func (w *aboutWindow) short() {}

// Scroll and ScrollTo implement [widget.Scroller].
func (w *aboutWindow) Scroll() widget.Scroll { return w.rows.Scroll() }
func (w *aboutWindow) ScrollTo(first int)    { w.rows.ScrollTo(first) }

func (w *aboutWindow) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	if a == keymap.Select {
		return widget.Close, true
	}
	return nil, scrollRows(&w.rows, a, count)
}

func (w *aboutWindow) Hints() []keymap.Action { return []keymap.Action{keymap.Cancel} }

// HintLabel implements [widget.HintLabeler].
func (w *aboutWindow) HintLabel(a keymap.Action) string {
	if a == keymap.Cancel {
		return "close"
	}
	return ""
}

// BodyWidth implements [wideOverlay]: as wide as other overlays, or as much
// wider as the paths need to stay on one line, if there is room.
func (w *aboutWindow) BodyWidth(maxWidth, _ int) int {
	path := max(ansi.StringWidth(w.about.Config), ansi.StringWidth(w.about.Database))
	return max(0, min(maxWidth-2*overlayMargin, max(overlayWidth-4, w.labelWidth()+path)))
}

func (w *aboutWindow) View(width, maxHeight int) string {
	lines := w.lines(width)
	first := w.rows.Place(-1, len(lines), maxHeight, 0)
	return widget.Block(lines[first:], width, min(len(lines), maxHeight))
}

// lines draws all of the window: each value beside its label, or below it
// where that would leave little room for a path.
func (w *aboutWindow) lines(width int) []string {
	const leastRoom = 30
	facts := w.facts()
	in := w.labelWidth()
	below := width-in < leastRoom
	if below {
		in = min(2, max(0, width-1))
	}

	var lines []string
	for _, f := range facts {
		label := widget.Faint.Render(f.label)
		if below {
			lines = append(lines, label)
			label = ""
		}
		for _, l := range f.wrap(max(1, width-in)) {
			lines = append(lines, widget.Fit(label, in)+l)
			label = ""
		}
	}
	return lines
}

// labelWidth is the width of the widest label and the gap after it.
func (w *aboutWindow) labelWidth() int {
	const gap = 3
	labels := 0
	for _, f := range w.facts() {
		labels = max(labels, ansi.StringWidth(f.label))
	}
	return labels + gap
}

// A fact is a line of the window. wrap draws its value, width cells wide.
type fact struct {
	label string
	wrap  func(width int) []string
}

func (w *aboutWindow) facts() []fact {
	a := w.about
	// whole breaks wherever it must and keeps every character, for what may
	// have spaces of its own.
	whole := func(s string) func(int) []string {
		return func(width int) []string { return strings.Split(ansi.Hardwrap(s, width, true), "\n") }
	}
	words := func(look widget.Look, s string) func(int) []string {
		return func(width int) []string { return widget.WholeWordLines(look, s, width) }
	}
	facts := []fact{{"Version", whole(a.Version)}, {"Config file", whole(a.Config)}}
	if a.Server == "" {
		return append(facts, fact{"Database", whole(a.Database)})
	}
	version := whole(a.ServerVersion)
	switch {
	case errors.Is(a.Lost, todo.ErrRefused):
		version = words(widget.Warning, capitalize(a.Lost.Error()))
	case a.Lost != nil:
		version = words(widget.Warning, "The server can't be reached")
	case a.ServerVersion == "":
		version = words(widget.Faint, "not known")
	}
	return slices.Concat(facts, []fact{{"Server", whole(a.Server)}, {"Address", words(nil, a.Address)}, {"Server version", version}})
}
