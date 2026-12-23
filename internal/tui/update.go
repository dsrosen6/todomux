package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// An Updater updates todomux on this machine, as `todomux update` does: it
// never touches another, the server of a client included. Its methods are
// called from commands, off the update loop.
type Updater interface {
	// Check asks for the latest release.
	Check(ctx context.Context) (UpdateCheck, error)
	// Newer returns the latest release if it is newer than this todomux,
	// for the app to say so unasked. It is empty when there is nothing to
	// say, such as when it was last called too short a time ago to look
	// again.
	Newer(ctx context.Context) (string, error)
	// Install installs version, and restarts the service on this machine
	// if it runs the file replaced.
	Install(ctx context.Context, version string) (UpdateResult, error)
}

// An UpdateCheck compares this todomux with the latest release.
type UpdateCheck struct {
	Current, Latest string
	// Dev says that this todomux is a development build: replacing it is
	// a choice.
	Dev bool
	// Due says that Latest is newer, or that Current is a development
	// build.
	Due bool
	// ServerBehind is the version of the server this machine is a client
	// of, when it is older than Latest: once updated, this machine may not
	// reach it until it is updated too. Installing is a choice then.
	ServerBehind string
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

// updateCheckedMsg and updatedMsg carry an Updater's results.
type (
	updateCheckedMsg struct {
		check UpdateCheck
		err   error
	}
	updatedMsg struct {
		result UpdateResult
		err    error
	}
)

// updateTodomux starts Update todomux: it asks for the latest release, in the
// background as all of it runs, so that the app goes on meanwhile.
func (m *Model) updateTodomux() tea.Cmd {
	u := m.opts.updater
	if u == nil {
		m.status = "todomux can't update itself here"
		return nil
	}
	m.newRelease, m.releaseSettled = "", true // this says it
	m.status = "Checking for a newer todomux…"
	ctx := m.ctx
	return func() tea.Msg {
		c, err := u.Check(ctx)
		return updateCheckedMsg{c, err}
	}
}

// checked goes on with Update todomux once the latest release is known.
func (m *Model) checked(msg updateCheckedMsg) tea.Cmd {
	c := msg.check
	switch {
	case msg.err != nil:
		m.status = msg.err.Error()
		return nil
	case !c.Due && c.Current == c.Latest:
		m.good(fmt.Sprintf("todomux is up to date (%s)", c.Latest))
		return nil
	case !c.Due:
		m.status = fmt.Sprintf("This todomux, %s, is newer than the latest release, %s", c.Current, c.Latest)
		return nil
	case c.Dev || c.ServerBehind != "":
		// About this machine alone, so asked even without the server.
		m.status = ""
		m.confirm = &confirmation{
			prompt: updateQuestion(c),
			yes:    func() tea.Msg { return installMsg{c} },
			local:  true,
		}
		return nil
	}
	return m.install(c)
}

// updateQuestion asks whether to install c's latest release when that is a
// choice: over a development build, or ahead of the server.
func updateQuestion(c UpdateCheck) string {
	switch {
	case c.ServerBehind == "":
		return fmt.Sprintf("This replaces a development build of todomux with %s, the latest release. Go on?", c.Latest)
	case c.Dev:
		return fmt.Sprintf("This replaces a development build of todomux with %s, the latest release, and the server runs %s. Update the server first, or this machine may not be able to reach it until you do. Update anyway?", c.Latest, c.ServerBehind)
	}
	return fmt.Sprintf("The server runs %s, and this installs %s. Update the server first, or this machine may not be able to reach it until you do. Update anyway?", c.ServerBehind, c.Latest)
}

// installMsg is the answer yes to [updateQuestion].
type installMsg struct{ check UpdateCheck }

// install installs c's latest release in the background.
func (m *Model) install(c UpdateCheck) tea.Cmd {
	m.status = fmt.Sprintf("Updating todomux: %s → %s…", c.Current, c.Latest)
	u, ctx := m.opts.updater, m.ctx
	return func() tea.Msg {
		r, err := u.Install(ctx, c.Latest)
		return updatedMsg{r, err}
	}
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

// releaseMsg names a release newer than this todomux.
type releaseMsg string

// lookForRelease looks for a newer release in the background, with
// [WithReleaseNotice]. It is about this todomux and not the tasks, so it
// belongs to no [session]: changing to another service neither waits for it
// nor drops what it finds. Why it failed isn't said, as no one asked.
func (m *Model) lookForRelease() tea.Cmd {
	u, ctx := m.opts.updater, m.ctx
	if u == nil || !m.opts.notice {
		return nil
	}
	return func() tea.Msg {
		version, err := u.Newer(ctx)
		if err != nil || version == "" {
			return nil
		}
		return releaseMsg(version)
	}
}

// sayRelease says once that there is a newer release, when the footer has
// nothing better to do: no message to show, nor the keys of a window, a
// question, a text field or a key sequence.
func (m *Model) sayRelease() {
	if m.newRelease == "" || !m.opts.notice || m.status != "" || m.canvas == nil ||
		m.confirm != nil || m.help != nil || m.overlay != nil || m.busy() {
		return
	}
	how := "run `todomux update`"
	if key := m.env.KeyFor(keymap.Palette, canvasStack); key != "" {
		how = "choose Update todomux in the " + key + " palette"
	}
	m.good(fmt.Sprintf("todomux %s is out: %s", m.newRelease, how))
	m.newRelease = ""
}
