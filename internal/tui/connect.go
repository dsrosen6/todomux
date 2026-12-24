package tui

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// openConnection opens the Server connection dialog, if the app was given
// connections.
func (m *Model) openConnection() tea.Cmd {
	if m.opts.connections == nil {
		m.status = "No server connection to change"
		return nil
	}
	d := &connectDialog{
		env:     m.env,
		conns:   m.opts.connections,
		source:  m.opts.connections.Current(),
		problem: m.opts.problem,
		lost:    func() error { return m.lost },
		updates: m.opts.updater != nil,
	}
	d.menu = d.problem != nil || d.source.Server != "" || d.source.SetBy != ""
	return m.openOverlay(d, 0)
}

// nameConnection words the command palette's entry for the dialog by what
// it offers now.
func (m *Model) nameConnection(e *paletteEntry) {
	if m.opts.connections == nil {
		return
	}
	e.label = "Connect to a server"
	if src := m.opts.connections.Current(); src.Server != "" {
		e.label, e.detail = "Server connection", src.Server
	}
}

// connectDialog is the Server connection dialog. While a server is in use
// it is a menu: change its address, connect to another, or disconnect. With
// none, or once another is chosen, it is a form for a connection code and
// the address. At a launch whose server can't be used, the menu says why
// and is all there is, so it doesn't close.
//
// The connection code is a secret, and is never drawn.
type connectDialog struct {
	env    widget.Env
	conns  Connections
	source Source
	// problem is why the source can't be used, at launch; nil once the
	// app is open.
	problem error
	// lost returns why the server can't be reached now, if it can't.
	lost func() error
	// updates says that todomux can be updated here.
	updates bool

	// menu is set while the menu shows rather than the form, and fromMenu
	// when the form was opened from it.
	menu, fromMenu bool
	cursor         int
	// rows is where the menu's rows were last drawn. They always fit.
	rows widget.Viewport

	// code is what was pasted or typed, and saved is set instead while the
	// form is about the code in the config file. whole says that it is a
	// whole code, and there is an address to show.
	code         string
	saved, whole bool
	address      textfield.Field
	onAddress    bool

	// err is why the last attempt failed.
	err error
	// doing says what an attempt under way is doing; "" while there is
	// none. attempt numbers them, and cancel stops the one under way.
	doing   string
	attempt int
	cancel  context.CancelFunc
	frame   int
}

// Reconfigure implements [widget.Reconfigurer].
func (d *connectDialog) Reconfigure(env widget.Env) { d.env = env }

// attemptMsg is the end of an attempt to change the source. The root deals
// with one that succeeded.
type attemptMsg struct {
	attempt int
	err     error
}

// spinMsg turns the spinner of an attempt.
type spinMsg struct{ attempt int }

const spinEvery = 90 * time.Millisecond

var spinner = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

// atLaunch reports whether this is the menu of a launch whose server can't
// be used, with nothing under way.
func (d *connectDialog) atLaunch() bool { return d.menu && d.problem != nil && d.doing == "" }

// updateTodomuxMsg asks the root for Update todomux.
type updateTodomuxMsg struct{}

// connectChoice is a row of the menu.
type connectChoice struct {
	label string
	do    func(d *connectDialog) tea.Cmd
}

// choices are the menu's rows now.
func (d *connectDialog) choices() []connectChoice {
	var out []connectChoice
	atLaunch := d.problem != nil
	// A server that refused the app isn't tried again until the user asks.
	if (atLaunch || errors.Is(d.lost(), todo.ErrRefused)) && d.source.Server != "" {
		out = append(out, connectChoice{"Try again", func(d *connectDialog) tea.Cmd {
			return d.try("Connecting", d.conns.Retry)
		}})
	}
	// At a launch there is no command palette to update todomux from.
	if d.updates && errors.Is(cmp.Or(d.problem, d.lost()), todo.ErrOtherVersion) {
		out = append(out, connectChoice{"Update todomux on this machine", func(*connectDialog) tea.Cmd {
			return func() tea.Msg { return updateTodomuxMsg{} }
		}})
	}
	if d.source.SetBy != "" {
		return out
	}
	if d.source.Server != "" {
		out = append(out, connectChoice{"Change the " + strings.ToLower(addressLabel(d.source.Address)), func(d *connectDialog) tea.Cmd {
			d.openForm()
			d.saved, d.whole, d.onAddress = true, true, true
			d.address = textfield.New(d.source.Address)
			return nil
		}})
	}
	another, disconnect := "Connect to another server", "Disconnect, and use the tasks on this machine"
	if atLaunch {
		another, disconnect = "Connect with another code", "Use the tasks on this machine, and remove the code"
	}
	return append(out,
		connectChoice{another, func(d *connectDialog) tea.Cmd { d.openForm(); return nil }},
		connectChoice{disconnect, func(d *connectDialog) tea.Cmd {
			return d.try("Opening the tasks on this machine", d.conns.Disconnect)
		}})
}

// openForm shows an empty form in place of the menu.
func (d *connectDialog) openForm() {
	d.menu, d.fromMenu, d.err = false, true, nil
	d.setCode("")
}

// setCode replaces the code, and with it the address.
func (d *connectDialog) setCode(code string) {
	d.code, d.saved, d.onAddress, d.err = code, false, false, nil
	address, err := d.conns.Read(code)
	d.whole = err == nil
	d.address = textfield.New(address)
}

// try starts an attempt to change the source: do, which what words.
func (d *connectDialog) try(what string, do func(context.Context) error) tea.Cmd {
	d.attempt++
	d.doing, d.err, d.frame = what, nil, 0
	ctx, cancel := context.WithCancel(d.env.Ctx)
	d.cancel = cancel
	n := d.attempt
	return tea.Batch(d.spin(), func() tea.Msg {
		defer cancel()
		return attemptMsg{attempt: n, err: do(ctx)}
	})
}

func (d *connectDialog) spin() tea.Cmd {
	return widget.After(d.env.Waits, spinEvery, spinMsg{d.attempt})
}

// connect tries the form as it is.
func (d *connectDialog) connect() tea.Cmd {
	switch {
	case d.code == "" && !d.saved:
		return nil
	case !d.whole:
		_, d.err = d.conns.Read(d.code)
		return nil
	}
	code, address := d.code, d.address.Value()
	return d.try("Connecting", func(ctx context.Context) error { return d.conns.Connect(ctx, code, address) })
}

func (d *connectDialog) Init() tea.Cmd { return nil }

// Contexts implements [overlay]. The menu at launch has no canvas under it to
// go back to, so there the keys that quit do, unless there is an attempt to
// stop.
func (d *connectDialog) Contexts() []keymap.Context {
	if d.atLaunch() {
		return []keymap.Context{keymap.List, keymap.Base}
	}
	if d.menu {
		return []keymap.Context{keymap.List}
	}
	return []keymap.Context{keymap.ServerForm}
}

// Action handles an action. Cancel stops an attempt and goes back a step:
// from the form to the menu it was opened from, and otherwise out of the
// dialog, but for the one at launch.
func (d *connectDialog) Action(a keymap.Action, count int) (tea.Cmd, bool) {
	if a == keymap.Cancel {
		return nil, d.back()
	}
	if d.doing != "" {
		return nil, a != keymap.Help
	}
	if !d.menu {
		switch a {
		case keymap.Select:
			return d.connect(), true
		case keymap.CursorUp:
			d.onAddress = false
		case keymap.CursorDown:
			d.onAddress = d.whole
		case keymap.DeleteWord, keymap.DeleteToStart:
			if d.onAddress {
				d.address.Delete(a)
			} else {
				d.setCode("")
			}
		default:
			return nil, false
		}
		return nil, true
	}
	choices := d.choices()
	switch a {
	case keymap.Select:
		if len(choices) > 0 {
			return choices[d.cursor].do(d), true
		}
	default:
		i, ok := widget.MoveCursor(a, count, d.cursor, len(choices), len(choices))
		d.cursor = i
		return nil, ok
	}
	return nil, true
}

// Click implements [clicker], for the menu: the form has only text fields.
func (d *connectDialog) Click(_, y int) (tea.Cmd, keymap.Action) {
	if !d.menu || d.doing != "" {
		return nil, ""
	}
	return nil, d.rows.Click(y, &d.cursor, keymap.Select)
}

// back goes back a step, reporting false when that is out of the dialog.
func (d *connectDialog) back() bool {
	if d.doing != "" {
		d.cancel()
		d.attempt++ // so that its failure is ignored
		d.doing = ""
		if d.menu {
			return true
		}
	}
	if d.fromMenu && !d.menu {
		d.menu, d.err = true, nil
		d.setCode("")
		return true
	}
	return d.problem != nil
}

// Text types into the field the cursor is in. The code is one thing, and
// hidden, so backspace clears it.
func (d *connectDialog) Text(msg tea.KeyPressMsg) tea.Cmd {
	if d.doing != "" || d.menu {
		return nil
	}
	if d.onAddress {
		d.err = nil
		d.address.Key(msg)
		return nil
	}
	k := msg.Key()
	switch {
	case k.Code == tea.KeyBackspace || k.Code == tea.KeyDelete:
		d.setCode("")
	case k.Text != "" && k.Mod&^tea.ModShift == 0:
		d.setCode(d.code + k.Text)
	}
	return nil
}

func (d *connectDialog) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		switch {
		case d.doing != "" || d.menu:
		case d.onAddress:
			d.err = nil
			d.address.Paste(strings.TrimSpace(msg.Content))
		default:
			d.setCode(msg.Content)
		}
	case spinMsg:
		if d.doing != "" && msg.attempt == d.attempt {
			d.frame++
			return d.spin()
		}
	case attemptMsg: // it failed
		if msg.attempt != d.attempt {
			return nil
		}
		d.doing, d.err = "", msg.err
		if e, ok := errors.AsType[Explained](msg.err); ok && !d.menu {
			d.onAddress = e.AtAddress()
		}
		if d.menu && d.problem != nil {
			d.problem = msg.err
		}
	}
	return nil
}

func (d *connectDialog) Title() string {
	if d.menu && (d.source.Server != "" || d.problem != nil) {
		return "Server connection"
	}
	return "Connect to a server"
}

func (d *connectDialog) Hints() []keymap.Action {
	switch {
	case d.doing != "":
		return []keymap.Action{keymap.Cancel}
	case !d.menu && d.onAddress:
		return []keymap.Action{keymap.Select, keymap.CursorUp, keymap.Cancel}
	case !d.menu && d.whole:
		return []keymap.Action{keymap.Select, keymap.CursorDown, keymap.Cancel}
	case !d.menu:
		return []keymap.Action{keymap.Select, keymap.Cancel}
	case d.problem != nil:
		return []keymap.Action{keymap.Select, keymap.Quit}
	case len(d.choices()) == 0:
		return []keymap.Action{keymap.Cancel}
	}
	return []keymap.Action{keymap.Select, keymap.Cancel}
}

// HintLabel implements [widget.HintLabeler].
func (d *connectDialog) HintLabel(a keymap.Action) string {
	switch {
	case a == keymap.Cancel && d.menu && d.doing == "":
		return "close"
	case a == keymap.Cancel && d.fromMenu && !d.menu:
		return "back"
	case d.menu:
		return ""
	}
	switch a {
	case keymap.Select:
		return "connect"
	case keymap.CursorUp:
		return "code"
	case keymap.CursorDown:
		return strings.ToLower(addressLabel(d.address.Value()))
	}
	return ""
}

// short implements [shortOverlay]: the box is always connectHeight tall.
func (d *connectDialog) short() {}

// connectHeight fits the menu at launch with a reason and advice of
// several lines. What is longer is cut short.
const connectHeight = 14

func (d *connectDialog) View(width, maxHeight int) string {
	lines := d.formLines(width)
	if d.menu {
		lines = d.menuLines(width)
	}
	return widget.Block(lines, width, min(connectHeight, maxHeight))
}

// formLines draws the fields, and below them what is going on, what went
// wrong or what to do.
func (d *connectDialog) formLines(width int) []string {
	typing := d.doing == ""
	addresses := addressLabel(d.address.Value())
	label := func(s string) string { return widget.Faint.Render(widget.Fit(s, len(addresses)+2)) }
	var shown string
	switch {
	case d.whole:
		shown = "todomux_" + strings.Repeat("•", 16) + "  " + widget.Good.Render("✓")
	case d.code != "":
		shown = strings.Repeat("•", min(ansi.StringWidth(d.code), 24))
	}
	if typing && !d.onAddress {
		shown += widget.Cursor.Render(" ")
	}
	lines := []string{label("Code") + shown}
	if d.whole {
		value := d.address.Value()
		if typing && d.onAddress {
			value = d.address.View(width - len(addresses) - 2)
		}
		lines = append(lines, label(addresses)+value)
	}
	lines = append(lines, "")
	switch {
	case d.doing != "":
		return append(lines, d.doingLine())
	case d.err != nil:
		return append(lines, explain(d.err, width, connectHeight-len(lines))...)
	case !d.whole:
		return append(lines, faintLines("Paste the connection code from your server. To see it there, run `todomux serve code`.", width)...)
	case strings.Contains(d.address.Value(), ","):
		return append(lines, faintLines("The addresses came with the code, and todomux uses whichever answers. Change them only if this machine reaches the server at another one.", width)...)
	}
	return append(lines, faintLines("The address came with the code. Change it only if this machine reaches the server at another one.", width)...)
}

// menuLines draws the state of the connection and what can be done about
// it.
func (d *connectDialog) menuLines(width int) []string {
	choices := d.choices()
	// What is above the rows gets the room they leave.
	room := connectHeight - len(choices) - 1
	var lines []string
	if d.problem != nil {
		lines = []string{widget.Warning.Render("✕") + " Not connected" + d.serverName()}
	} else {
		lines = d.stateLines(width)
	}
	if d.source.SetBy != "" {
		note := "The server is set by " + d.source.SetBy + ", so it can't be changed here."
		if d.source.Server == "" {
			note = d.source.SetBy + " chooses them. To connect to a server, start todomux without it."
		}
		lines = append(lines, faintLines(note, width)...)
	}
	lines = append(lines, "")
	if err := cmp.Or(d.err, d.problem); err != nil {
		lines = append(lines, explain(err, width, room-len(lines))...)
		lines = append(lines, "")
	}
	d.rows.Place(d.cursor, len(choices), len(choices), len(lines))
	for i, c := range choices {
		lines = append(lines, widget.ListRow(c.label, i == d.cursor, width))
	}
	if d.doing != "" {
		lines = append(lines, "", d.doingLine())
	}
	return lines
}

// serverName is " to " and the server's name, if it is known.
func (d *connectDialog) serverName() string {
	if d.source.Server == "" {
		return ""
	}
	return " to " + d.source.Server
}

// stateLines says what the app uses now, once it is open.
func (d *connectDialog) stateLines(width int) []string {
	if d.source.Server == "" {
		return []string{"Using the tasks on this machine."}
	}
	state := widget.Good.Render("●") + " Connected" + d.serverName()
	switch lost := d.lost(); {
	case errors.Is(lost, todo.ErrRefused):
		state = widget.Warning.Render("✕") + " Disconnected from " + d.source.Server
	case lost != nil:
		state = widget.Warning.Render("●") + " Disconnected from " + d.source.Server + ", retrying"
	}
	var why []string // nothing else says it once the footer has moved on
	if lost := d.lost(); errors.Is(lost, todo.ErrRefused) {
		why = explain(lost, width, 4)
	}
	address := "  " + d.source.Address
	if d.source.Server == d.source.Address {
		return append([]string{state}, why...)
	}
	if ansi.StringWidth(state+address) <= width {
		return append([]string{state + widget.Faint.Render(address)}, why...)
	}
	return append([]string{state, widget.Faint.Render(widget.Fit(address, width))}, why...)
}

func (d *connectDialog) doingLine() string {
	return widget.Accent.Render(string(spinner[d.frame%len(spinner)])) + " " + d.doing
}

// explain words err in at most height lines: the problem, cut short if it
// must be, and then the advice.
func explain(err error, width, height int) []string {
	return explainIn(widget.MessageLines, err, width, height)
}

// explainIn is explain with the text wrapped by wrap.
func explainIn(wrap func(widget.Look, string, int) []string, err error, width, height int) []string {
	problem, advice := capitalize(err.Error()), ""
	if e, ok := errors.AsType[Explained](err); ok {
		problem, advice = e.Problem(), e.Advice()
	}
	var after []string
	if advice != "" {
		after = wrap(nil, advice, width)
	}
	lines := wrap(widget.Warning, problem, width)
	if room := max(1, height-len(after)); len(lines) > room {
		lines = lines[:room]
		lines[room-1] = ansi.Truncate(lines[room-1], width-1, "") + widget.Warning.Render("…")
	}
	return append(lines, after...)
}

// faintLines wraps s to width, faint but for the commands it names, which
// are in the accent color.
func faintLines(s string, width int) []string {
	return widget.MessageLines(widget.Faint, s, width)
}

// addressLabel names a field or row holding address.
func addressLabel(address string) string {
	if strings.Contains(address, ",") {
		return "Addresses"
	}
	return "Address"
}
