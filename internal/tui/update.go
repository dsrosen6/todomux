package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/picker"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// An Updater updates todomux on this machine, as `todomux update` does: it
// never touches another, the server of a client included. Its methods are
// called from commands, off the update loop.
type Updater interface {
	// Check asks for the latest release, and whether installing it is a
	// choice. To tell, it may have to download the release, which it calls
	// downloading before.
	Check(ctx context.Context, downloading func(version string)) (UpdateCheck, error)
	// Install installs version, and restarts the service on this machine
	// if it runs the file replaced.
	Install(ctx context.Context, version string) (UpdateResult, error)
	// Look looks for a newer release by itself, as the app opens, and
	// Follow compares this todomux with its server, when the app has
	// connected to it or been refused. With auto they may install what they
	// find, and otherwise only tell of it. Either has often nothing to say.
	Look(ctx context.Context, auto bool) UpdateNews
	Follow(ctx context.Context, auto bool) UpdateNews
}

// Updates is what the app does about new releases by itself.
type Updates string

const (
	// UpdatesManual does nothing.
	UpdatesManual Updates = "manual"
	// UpdatesNotify says when there is a newer release, or the server runs
	// one.
	UpdatesNotify Updates = "notify"
	// UpdatesAuto installs it, where the [Updater] finds that it should, and
	// otherwise does what UpdatesNotify does.
	UpdatesAuto Updates = "auto"
)

// An UpdateCheck compares this todomux with the latest release.
type UpdateCheck struct {
	Current, Latest string
	// Due says that Latest is newer, or that Current is a development
	// build.
	Due bool
	// Reason is why installing Latest is a choice, in whole sentences, such
	// as that it can't talk to the server. Empty when it is none.
	Reason string
	// Instead is the version the server runs, when that is to be offered
	// too.
	Instead string
}

// UpdateNews is what an [Updater] did or found by itself. It is zero when
// there is nothing to say.
type UpdateNews struct {
	// Installed is the version put in place of this todomux.
	Installed string
	// Breaking says that it, or a release skipped on the way to it, has
	// breaking changes. Notes is where the release notes are, set when it
	// does or when that can't be told.
	Breaking bool
	Notes    string
	// Failed is why a version couldn't be installed.
	Failed error
	// Latest is a release newer than this todomux.
	Latest string
	// Server is the version the server runs: with Latest, when it is older
	// than that, and alone, when it is newer than this todomux.
	Server string
}

// An UpdateResult says what an install did.
type UpdateResult struct {
	Version, Path string
	// Notes say what became of the servers on this machine, in sentences.
	Notes []string
}

// WithUpdater gives the app a way to update todomux. Without it, Update
// todomux says that it can't.
func WithUpdater(u Updater) Option {
	return func(o *options) { o.updater = u }
}

// updateCheckedMsg and updatedMsg carry an Updater's results, and
// updateDownloadingMsg says that a check is downloading version: checked waits
// for its result.
type (
	updateDownloadingMsg struct {
		version string
		checked tea.Cmd
	}
	updateCheckedMsg struct {
		check UpdateCheck
		err   error
	}
	updatedMsg struct {
		result UpdateResult
		err    error
	}
)

// aside runs cmd apart from the [session], for what is about this todomux and
// not the tasks: changing to another service neither waits for it nor drops
// its result. cmd may be nil.
func (m *Model) aside(cmd tea.Cmd) {
	if cmd != nil {
		m.apart = append(m.apart, cmd)
	}
}

// updateTodomux starts Update todomux: it asks for the latest release, in the
// background as all of it runs, so that the app goes on meanwhile.
func (m *Model) updateTodomux() {
	u := m.opts.updater
	if u == nil {
		m.status = "todomux can't update itself here"
		return
	}
	m.releaseSettled = true // this says it
	m.status = "Checking for a newer todomux…"
	ctx := m.ctx
	m.aside(func() tea.Msg {
		downloading, result := make(chan string, 1), make(chan tea.Msg, 1)
		go func() {
			c, err := u.Check(ctx, func(version string) { downloading <- version })
			result <- updateCheckedMsg{c, err}
		}()
		select {
		case version := <-downloading:
			return updateDownloadingMsg{version, func() tea.Msg { return <-result }}
		case msg := <-result:
			return msg
		}
	})
}

// downloading says that the check is downloading the release, and goes on
// waiting for its result.
func (m *Model) downloading(msg updateDownloadingMsg) {
	m.status = fmt.Sprintf("Downloading todomux %s…", msg.version)
	m.aside(msg.checked)
}

// checked goes on with Update todomux once the latest release is known.
func (m *Model) checked(msg updateCheckedMsg) tea.Cmd {
	c := msg.check
	switch {
	case msg.err != nil:
		m.status = msg.err.Error()
	case !c.Due && c.Current == c.Latest:
		m.good(fmt.Sprintf("todomux is up to date (%s)", c.Latest))
	case !c.Due:
		m.status = fmt.Sprintf("This todomux, %s, is newer than the latest release, %s", c.Current, c.Latest)
	case c.Instead != "":
		m.status = ""
		o := &updateChoice{check: c}
		if m.overlay != nil {
			return m.openOver(o)
		}
		return m.openOverlay(o, 0)
	case c.Reason != "":
		// About this machine alone, so asked even without the server.
		m.status = ""
		m.confirm = &confirmation{
			prompt: c.Reason + " Update anyway?",
			yes:    func() tea.Msg { return installMsg{c.Current, c.Latest} },
			local:  true,
		}
	default:
		m.install(installMsg{c.Current, c.Latest})
	}
	return nil
}

// installMsg asks for version to be installed over current.
type installMsg struct{ current, version string }

// install installs a version in the background.
func (m *Model) install(msg installMsg) {
	m.status = fmt.Sprintf("Updating todomux: %s → %s…", msg.current, msg.version)
	u, ctx := m.opts.updater, m.ctx
	m.aside(func() tea.Msg {
		r, err := u.Install(ctx, msg.version)
		return updatedMsg{r, err}
	})
}

// updated says how Update todomux went.
func (m *Model) updated(msg updatedMsg) {
	if msg.err != nil {
		m.status = msg.err.Error()
		return
	}
	where := ""
	if m.source != nil {
		where = " on this machine, not the server"
	}
	m.good(strings.Join(append([]string{fmt.Sprintf("Updated to %s%s: quit and reopen todomux to use it.", msg.result.Version, where)}, msg.result.Notes...), " "))
}

// updateNewsMsg carries what an [Updater] did or found by itself.
type updateNewsMsg UpdateNews

// byItself is what the app does about new releases by itself: do, which is a
// method of its [Updater], unless [WithUpdates] says to do nothing.
func (m *Model) byItself(do func(Updater, context.Context, bool) UpdateNews) tea.Cmd {
	u, ctx, auto := m.opts.updater, m.ctx, m.opts.updates == UpdatesAuto
	if u == nil || !auto && m.opts.updates != UpdatesNotify {
		return nil
	}
	return func() tea.Msg {
		if news := do(u, ctx, auto); news != (UpdateNews{}) {
			return updateNewsMsg(news)
		}
		return nil
	}
}

// lookForRelease looks for a newer release, as the app opens.
func (m *Model) lookForRelease() tea.Cmd { return m.byItself(Updater.Look) }

// followServer compares this todomux with its server.
func (m *Model) followServer() tea.Cmd { return m.byItself(Updater.Follow) }

// sayNews says the next piece of news about updates, once, when the footer
// has nothing better to do: no message to show, nor the keys of a window, a
// question, a text field or a key sequence. At a launch whose server can't be
// used, the menu of the Server connection dialog is all there is: that gives
// way to what was installed or couldn't be, and says itself that the server
// runs another version.
func (m *Model) sayNews() {
	m.news = slices.DeleteFunc(m.news, func(n UpdateNews) bool {
		done := n.Installed != "" || n.Failed != nil
		return !done && (m.releaseSettled || m.opts.updates == UpdatesManual)
	})
	if m.status != "" || m.confirm != nil || m.help != nil || m.busy() {
		return
	}
	next := 0
	if d, ok := m.topOverlay().(*connectDialog); ok && d.atLaunch() {
		next = slices.IndexFunc(m.news, func(n UpdateNews) bool { return n.Installed != "" || n.Failed != nil })
	} else if m.canvas == nil || m.overlay != nil {
		return
	}
	if next < 0 || next >= len(m.news) {
		return
	}
	n := m.news[next]
	m.news = slices.Delete(m.news, next, next+1)
	how := "run `todomux update`"
	if key := m.env.KeyFor(keymap.Palette, canvasStack); key != "" {
		how = "choose Update todomux in the " + key + " palette"
	}
	switch {
	case n.Failed != nil:
		m.status = capitalize(n.Failed.Error())
	case n.Installed != "":
		m.good(installedNews(n))
	case n.Latest == "":
		m.good(fmt.Sprintf("The server runs the newer %s: %s", n.Server, how))
	case n.Server != "":
		m.good(fmt.Sprintf("todomux %s is out, and the server runs %s: %s", n.Latest, n.Server, how))
	default:
		m.good(fmt.Sprintf("todomux %s is out: %s", n.Latest, how))
	}
}

// installedNews says that the app has updated todomux by itself. Where to
// read about it comes last: a narrow footer cuts that off first.
func installedNews(n UpdateNews) string {
	const then = "quit and reopen todomux to use it"
	switch {
	case n.Breaking:
		return fmt.Sprintf("Updated to %s, with breaking changes (see the release notes): %s. %s", n.Installed, then, n.Notes)
	case n.Notes != "":
		return fmt.Sprintf("Updated to %s: %s. It may have breaking changes: see %s", n.Installed, then, n.Notes)
	}
	return fmt.Sprintf("Updated to %s: %s", n.Installed, then)
}

// updateChoice asks which version to install, when the latest release can't
// talk to the server and the server's own version is newer than this one.
type updateChoice struct {
	check  UpdateCheck
	cursor int
	rows   widget.Viewport
}

func (c *updateChoice) Init() tea.Cmd                { return nil }
func (c *updateChoice) Update(tea.Msg) tea.Cmd       { return nil }
func (c *updateChoice) Text(tea.KeyPressMsg) tea.Cmd { return nil }
func (c *updateChoice) Title() string                { return "Update todomux" }
func (c *updateChoice) Contexts() []keymap.Context   { return picker.Contexts }

// short implements [shortOverlay].
func (c *updateChoice) short() {}

// versions are the rows: the server's comes first, as the one that goes on
// working.
func (c *updateChoice) versions() [2]string { return [2]string{c.check.Instead, c.check.Latest} }

func (c *updateChoice) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	rows := c.versions()
	if a == keymap.Select {
		msg := installMsg{c.check.Current, rows[c.cursor]}
		return func() tea.Msg { return msg }, true
	}
	i, ok := widget.MoveCursor(a, count, c.cursor, len(rows), len(rows))
	c.cursor = i
	return nil, ok
}

// Click implements [clicker].
func (c *updateChoice) Click(_, y int) (tea.Cmd, keymap.Action) {
	return nil, c.rows.Click(y, &c.cursor, keymap.Select)
}

func (c *updateChoice) Hints() []keymap.Action {
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler].
func (c *updateChoice) HintLabel(a keymap.Action) string {
	if a == keymap.Select {
		return "install"
	}
	return ""
}

func (c *updateChoice) View(width, maxHeight int) string {
	labels := [2]string{"Install %s, which the server runs", "Install %s, the latest release"}
	rows := c.versions()
	lines := widget.MessageLines(nil, c.check.Reason, width)
	lines = lines[:max(0, min(len(lines), maxHeight-len(rows)-1))]
	lines = append(lines, "")
	c.rows.Place(c.cursor, len(rows), len(rows), len(lines))
	for i, v := range rows {
		lines = append(lines, widget.ListRow(fmt.Sprintf(labels[i], v), i == c.cursor, width))
	}
	return widget.Block(lines, width, min(len(lines), maxHeight))
}
