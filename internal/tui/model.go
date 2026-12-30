package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/statusedit"
	"github.com/dsrosen6/todomux/internal/tui/taskpage"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Model is the root Bubble Tea model.
type Model struct {
	// ctx bounds the app, and session its use of one service: see
	// source.go. All the rest is about that service too, and is replaced
	// when the app changes to another.
	ctx     context.Context
	session *session
	// leaving is set once the app is changing to another service.
	leaving *departure
	// quitting is set while quitting waits for changes to be saved: see quit.go.
	quitting bool
	// stayed is why quitting was called off, until the next key, nil otherwise.
	stayed *reason

	env widget.Env
	// opts are the options the app was started with, as since changed in
	// the Settings menu or the config file.
	opts     options
	resolver *keymap.Resolver
	chrome   chrome

	width, height int

	canvas   *canvas // nil until loaded, and while one replaces it
	lastLeaf layout.LeafID
	// canvases lists every canvas, in their order, for the tabs and the
	// picker.
	canvases []canvasRef
	// searches are the searches of the widgets of canvases open before.
	searches map[todo.CanvasID][]place
	// start is the canvas to open at launch.
	start canvasTarget
	// canvasOpened records the open canvas for the next launch.
	canvasOpened func(name string) error

	// events is the service's event channel, nil until subscribed.
	events <-chan todo.Event

	// drag is the divider being dragged with the mouse, if any.
	drag *handle
	// held is what a left click went into while the button is held, if it
	// is a [widget.Dragger]; nil otherwise.
	held *held
	// thumb is the scrollbar thumb being dragged, if any.
	thumb *thumbGrab

	// saving is set while a canvas save or move runs. queued and
	// queuedMoves hold the saves, at most one per canvas, and the moves
	// waiting for it, and afterSaves what waits for them all to finish.
	saving      bool
	queued      []canvasSave
	queuedMoves []canvasMove
	afterSaves  []tea.Cmd
	// moves counts the moves of canvases made here, so that a list of them
	// read before the latest isn't taken for the order there is now.
	// unmoved is the list without the moves that aren't saved yet, nil when
	// all are.
	moves   int
	unmoved []canvasRef

	// confirm is the open yes/no question, if any. It sits in front of
	// an open overlay.
	confirm *confirmation
	// help is the open help overlay, if any. It sits in front of an open
	// overlay and behind a confirm.
	help *help

	// overlay is the open overlay, if any; overlayGen counts the overlays
	// opened, to drop results meant for closed ones.
	overlay    *openOverlay
	overlayGen int
	// pageSize and browserSize are the sizes the task page and the
	// collection browser show at: the settings' until `z` changes them,
	// for the session.
	pageSize    TaskPageSize
	browserSize BrowserSize

	// done are the changes made here that Undo takes back, the last one last,
	// and undone those it took back, for Redo, the last one last too, as
	// long as nothing else has been changed: changes counts what has been,
	// and is what it was at then. undoing is set while one is being taken
	// back, and queue has the undos, redos and puts asked for meanwhile
	// (see undo.go).
	done, undone []*change
	changes      *atomic.Int64
	at           int64
	undoing      bool
	queue        []func() tea.Cmd
	// several is closed once the last edit of several tasks has been saved, nil
	// when there has been none.
	several <-chan struct{}
	// quiet is the service whose changes aren't counted.
	quiet todo.Service
	// register is what Put puts.
	register register
	// typed is what text fields with Vim's modes remember (see modes.go).
	typed textfield.Memory

	// source says whether the server can be reached; nil with a local
	// service, and then nothing below is ever set (see offline.go).
	source connection.Source
	// lost is why the server can't be reached, nil while it can.
	lost error
	// failures are the changes that failed for want of the server.
	failures chan error
	// unsaved are closed overlays with typed text that couldn't be saved,
	// to open again.
	unsaved []overlay
	// waiting is the canvas to open once the server is back, when none
	// is open.
	waiting *canvasTarget

	// status is an error or notice for the footer, cleared by the next
	// key. lostStatus is the last one that was only about having no
	// connection, cleared by reconnecting too, notice the last that was
	// good news, and failed what the last change to fail for want of the
	// server said, cleared by the next key.
	status, lostStatus, notice, failed string
	// partly is how many of several tasks were added, when the rest couldn't be.
	partly partly
	// settingsDue is set while a change of the settings made outside the
	// app waits to be applied. settingsProblem is what is wrong with them,
	// until the footer can say so, and problemStatus the last it said.
	settingsDue                    bool
	settingsProblem, problemStatus string
	// news is what the footer is still to tell of updates, and
	// releaseSettled is set once Update todomux has been chosen, which
	// tells of a newer release itself. apart are commands to run apart from
	// the session (see [Model.aside]).
	news           []UpdateNews
	releaseSettled bool
	apart          []tea.Cmd
	// light is set when the terminal last said that its background is, and
	// asked while it has been asked as often as need be (see theme.go).
	// background and foreground are the colors it said it has, if it has,
	// and answered is set once it has said. painted is the background the
	// app last gave it, whose echo is no answer.
	light, asked, answered          bool
	background, foreground, painted color.Color
	// problemsShown is set once the Config problems window has had its
	// turn.
	problemsShown bool
	// err ends the app: Run returns it.
	err error
}

// New returns the app's root model over svc. Service calls are bound to
// ctx. If svc is a [connection.Source] too, it is on another machine: the
// app shows when it is out of reach, and changes nothing until it is back.
//
// svc is nil when [WithProblem] says why there is none. The app then only
// asks what to do about that.
func New(ctx context.Context, svc todo.Service, opts ...Option) *Model {
	o := defaultOptions()
	for _, opt := range opts {
		opt(&o)
	}
	m := newModel(ctx, svc, o)
	if o.problem != nil {
		m.err = o.problem // what quitting returns, unless it is settled
	}
	return m
}

func newModel(ctx context.Context, svc todo.Service, o options) *Model {
	app := ctx
	s, ctx, waits := newSession(ctx)
	m := &Model{
		ctx:     app,
		session: s,
		opts:    o,
		env: widget.Env{
			Saves:         new(connection.Saves),
			Ctx:           ctx,
			Waits:         waits,
			Service:       svc,
			Keymap:        o.keymap,
			QueryOptions:  o.query,
			Dates:         o.dates,
			NumberStyle:   o.numberStyle,
			ColumnMarkers: o.markers,
			Dividers:      o.dividers,
			Lines:         o.lines,
			DoneLinger:    o.doneLinger,
		},
		pageSize:     o.pageSize,
		browserSize:  o.browserSize,
		resolver:     keymap.NewResolver(o.keymap),
		chrome:       newChrome(o),
		start:        canvasTarget{name: o.canvas},
		canvasOpened: o.canvasOpened,
	}
	if src, ok := svc.(connection.Source); ok {
		m.source, m.env.Remote = src, true
	}
	if svc != nil {
		m.guard(ctx, svc)
	}
	return m
}

// Err returns the error that ended the app, if any, and says so if it ended
// before everything was saved.
func (m *Model) Err() error {
	if m.unfinished() {
		return errors.Join(m.err, errUnsaved)
	}
	return m.err
}

// leafMsg is a message produced by a widget's command, tagged with the
// leaf of the widget that asked for it.
type leafMsg struct {
	leaf layout.LeafID
	msg  tea.Msg
}

// expireMsg asks the resolver to drop a pending key sequence that has
// timed out.
type expireMsg struct{}

// Init implements [tea.Model]. It subscribes to events before loading
// the canvas, so no change made after the load is missed.
func (m *Model) Init() tea.Cmd {
	if m.env.Service == nil {
		return tea.Batch(m.session.track(tea.Batch(m.openConnection(), m.watchSettings(), m.askBackground())), m.lookForRelease(), m.followServer())
	}
	return tea.Batch(m.session.track(tea.Batch(m.subscribe(), m.watchSettings(), m.showProblems(), m.askBackground())), m.lookForRelease())
}

// Update implements [tea.Model].
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	msg, ok := m.session.result(msg)
	if !ok {
		return m, nil // it is about a service the app has left
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseClickMsg, tea.PasteMsg:
		m.stayed = nil
	}
	for saved, ok := msg.(widget.SavedMsg); ok; saved, ok = msg.(widget.SavedMsg) {
		m.env.Saves.Add(-1)
		if saved.Err != nil {
			m.stay(saved.Err)
		}
		msg = saved.Msg
	}
	var cmd tea.Cmd
	if msg != nil {
		_, cmd = m.update(msg)
	}
	if again := m.reopenUnsaved(); again != nil {
		cmd = tea.Batch(cmd, again)
	}
	if saved := m.dropCovered(); saved != nil {
		cmd = tea.Batch(cmd, saved)
	}
	if again := m.followSettings(); again != nil {
		cmd = tea.Batch(cmd, again)
	}
	m.keepReason()
	m.endSelections()
	m.setModes()
	m.sayNews()
	if ask := m.askBackground(); ask != nil {
		cmd = tea.Batch(cmd, ask)
	}
	cmd = m.session.track(cmd)
	apart := m.apart
	m.apart = nil
	switch {
	case m.quitting && !m.unfinished():
		cmd = tea.Quit
	case m.quitting:
		m.status = m.quitStatus()
	}
	if m.leaving != nil && !m.quitting && m.session.idle() {
		cmd = m.arrive()
	}
	if len(apart) > 0 {
		cmd = tea.Batch(append(apart, cmd)...)
	}
	return m, cmd
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case updateDownloadingMsg:
		m.downloading(msg)
	case updateCheckedMsg:
		return m, m.checked(msg)
	case updateNewsMsg:
		m.news = append(m.news, UpdateNews(msg))
	case installMsg:
		m.install(msg)
	case linkOpenedMsg:
		m.linkOpened(msg)
	case updatedMsg:
		m.updated(msg)
		return m, nil
	case backedUpMsg:
		m.backedUp(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ColorProfileMsg:
		widget.SetColorProfile(msg.Profile)
	case tea.BackgroundColorMsg:
		if m.painted == nil || !sameColor(msg.Color, m.painted) {
			m.light, m.background, m.answered = !msg.IsDark(), msg.Color, true
		}
	case tea.ForegroundColorMsg:
		m.foreground = msg.Color
	case tea.FocusMsg:
		m.asked = false // it may have changed meanwhile
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.MouseMsg:
		if m.opts.mouse && m.leaving == nil && !m.quitting {
			return m, m.mouse(msg)
		}
	case tea.PasteMsg:
		if m.leaving != nil || m.quitting || m.confirm != nil {
			return m, nil
		}
		if m.help != nil {
			m.help.paste(msg.Content)
			return m, nil
		}
		if m.overlay != nil {
			return m, m.toOverlay(m.overlay.Update(msg))
		}
		if id, w := m.focused(); w != nil {
			return m, m.toLeaf(id, w.Update(msg))
		}
	case expireMsg:
		m.resolver.Expire(time.Now())
	case subscribedMsg:
		m.events = msg.events
		return m, tea.Batch(m.loadCanvas(m.start), nextEvent(m.env.Waits, m.events), m.watchConnection(nil), m.nextFailure())
	case eventMsg:
		return m, m.event(msg)
	case connectionMsg:
		return m, m.connection(msg)
	case saveFailedMsg:
		m.report(msg.err)
		return m, m.nextFailure()
	case canvasLoadedMsg:
		return m, m.open(msg)
	case canvasLoadFailedMsg:
		return m, m.canvasLoadFailed(msg)
	case settingsOfflineMsg:
		m.reconfigureWidgets()
	case settingsChangedMsg:
		return m, tea.Batch(m.settingsChanged(msg), m.broadcast(msg))
	case canvasSavedMsg:
		return m, m.saved(msg)
	case canvasRefreshedMsg:
		return m, m.canvasRefreshed(msg)
	case canvasGoneMsg:
		if m.canvas == msg.canvas {
			return m, m.canvasGone()
		}
	case fatalMsg:
		m.err = msg.err
		return m, tea.Quit
	case widget.ErrorMsg:
		m.report(msg.Err)
	case leafMsg:
		return m, m.leafMsg(msg)
	case overlayMsg:
		return m, m.overlayMsg(msg)
	case viewsCheckedMsg:
		return m, m.viewsChecked(msg)
	case closeWidgetMsg:
		return m, m.closeWidget(msg.leaf)
	case canvasListMsg:
		m.listed(msg)
	case lockedMsg:
		m.lockDone(msg)
	case canvasMovedMsg:
		return m, m.moved(msg)
	case canvasCreatedMsg:
		return m, m.created(msg)
	case canvasRenamedMsg:
		m.renamed(msg)
	case canvasDeletedMsg:
		return m, m.deleted(msg)
	case deletedMsg:
		return m, m.deleteDone(msg)
	case restoredMsg:
		return m, m.restored(msg)
	case editedMsg:
		return m, m.editDone(msg)
	case revertedMsg:
		return m, m.reverted(msg)
	case editsRevertedMsg:
		return m, m.editsReverted(msg)
	case putDoneMsg:
		return m, m.putDone(msg)
	case putUndoneMsg:
		return m, m.putUndone(msg)
	default:
		return m, m.broadcast(msg)
	}
	return m, nil
}

// leafMsg handles a widget command's result: requests to the canvas are
// carried out here, and anything else goes back to the widget.
func (m *Model) leafMsg(msg leafMsg) tea.Cmd {
	if cmd, ok := m.tasksRequest(msg.msg, func(cmd tea.Cmd) tea.Cmd { return m.toLeaf(msg.leaf, cmd) }); ok {
		return cmd
	}
	var l *leaf
	if m.canvas != nil {
		l = m.canvas.leaves[msg.leaf]
	}
	if l == nil { // the widget has gone
		if text := lostText(msg.msg); text != "" {
			m.orphaned(text)
		}
		wrap := func(cmd tea.Cmd) tea.Cmd { return m.toLeaf(msg.leaf, cmd) }
		if q, ok := msg.msg.(widget.ConfirmMsg); ok && m.quitting {
			m.ask(q.Prompt, wrap(q.Yes))
		} else if cmd, ok := statusedit.Update(msg.msg); ok {
			return wrap(cmd)
		}
		return nil
	}
	switch inner := msg.msg.(type) {
	case nil:
		return nil
	case widget.AssignViewMsg:
		return m.assign(msg.leaf, inner.View)
	case widget.ErrorMsg:
		m.report(inner.Err)
		return nil
	case widget.ConfirmMsg:
		m.ask(inner.Prompt, m.toLeaf(msg.leaf, inner.Yes))
		return nil
	case widget.OpenTaskMsg:
		return m.openOverlay(taskpage.New(m.env, inner), msg.leaf)
	case widget.CopyMsg:
		return m.copy(inner)
	case widget.OpenLinkMsg:
		return m.openLink(inner)
	}
	return m.toLeaf(msg.leaf, l.widget.Update(msg.msg))
}

// tasksRequest carries out msg if it is a widget's or overlay's request for a
// change that Undo takes back, which it is even if what asked has closed. wrap
// sends the request's own result back to what asked.
func (m *Model) tasksRequest(msg tea.Msg, wrap func(tea.Cmd) tea.Cmd) (cmd tea.Cmd, ok bool) {
	switch msg := msg.(type) {
	case widget.EditMsg:
		return m.edit(msg, wrap), true
	case widget.AddMsg:
		return m.add(msg, wrap), true
	case widget.FoundMsg:
		m.found(msg)
		return nil, true
	case widget.DeleteMsg:
		return m.delete(msg, wrap), true
	case widget.PutMsg:
		return m.put(msg, wrap), true
	}
	return nil, false
}

// copy puts msg's text on the system clipboard with OSC 52, which the
// terminal (and tmux or Rex, when they pass it through) carries out, and
// says so in the footer. The tasks it is of are remembered for Put.
func (m *Model) copy(msg widget.CopyMsg) tea.Cmd {
	if len(msg.Tasks) > 0 {
		m.register = register{things: widget.ThingsOf(msg.Tasks), collection: msg.Tasks[0].CollectionID}
	}
	if msg.Text == "" {
		m.status = msg.What + " is empty: nothing copied"
		if key := m.env.KeyFor(keymap.Put, m.stack()); key != "" && len(msg.Tasks) > 0 {
			m.status = msg.What + " is empty: only the task was copied, for " + key
		}
		return nil
	}
	m.status = "Copied " + msg.What
	return func() tea.Msg { return clipboardMsg(msg.Text) }
}

// broadcast offers a message that isn't for one widget to all of them,
// and to the open overlay.
func (m *Model) broadcast(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	if m.overlay != nil {
		cmds = append(cmds, m.toOverlay(m.overlay.Update(msg)))
	}
	if m.canvas == nil {
		return tea.Batch(cmds...)
	}
	for _, id := range layout.Leaves(m.canvas.root) {
		cmds = append(cmds, m.toLeaf(id, m.canvas.leaves[id].widget.Update(msg)))
	}
	return tea.Batch(cmds...)
}

// toLeaf tags cmd's result (each result, for a batch) with the leaf whose
// widget returned it, so it comes back to that widget.
func (m *Model) toLeaf(id layout.LeafID, cmd tea.Cmd) tea.Cmd {
	return widget.Tag(cmd, func(msg tea.Msg) tea.Msg { return leafMsg{leaf: id, msg: msg} })
}

// endSelections ends the selections of widgets that don't have the focus.
func (m *Model) endSelections() {
	if m.canvas == nil {
		return
	}
	for id, l := range m.canvas.leaves {
		if s, ok := l.widget.(widget.Selecter); ok && id != m.canvas.focus {
			s.EndSelection()
		}
	}
}

// selected is how many tasks are selected in the open overlay, if tasks can be
// there, or else in the focused widget.
func (m *Model) selected() int {
	if m.overlay != nil {
		if s, ok := m.overlay.overlay.(widget.Selecter); ok {
			return s.Selected()
		}
	}
	_, w := m.focused()
	if s, ok := w.(widget.Selecter); ok {
		return s.Selected()
	}
	return 0
}

// focused returns the focused widget, or nil when there is none.
func (m *Model) focused() (layout.LeafID, widget.Widget) {
	if m.canvas == nil || m.canvas.focus == 0 {
		return 0, nil
	}
	return m.canvas.focus, m.canvas.leaves[m.canvas.focus].widget
}

// stack is the keymap context stack: an open confirm's, open help's, an
// open overlay's, or the focused widget's.
func (m *Model) stack() []keymap.Context {
	switch {
	case m.confirm != nil:
		return confirmStack
	case m.help != nil:
		return m.help.stack()
	case m.overlay != nil:
		return slices.Concat(m.overlay.Contexts(), []keymap.Context{keymap.Global})
	}
	if _, w := m.focused(); w != nil {
		return widget.Stack(w)
	}
	return canvasStack
}

// canvasStack is the keymap context stack of a canvas with no widget focused.
var canvasStack = []keymap.Context{keymap.Canvas, keymap.Base, keymap.Global}

// key resolves a key press through the keymap.
func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	stack := m.stack()
	// From a launch there is nothing to go back to, and a field that opens
	// while quitting takes no keys.
	if m.leaving != nil && m.canvas == nil || m.quitting {
		stack = canvasStack
	}
	if m.leaving == nil && !m.quitting && m.fieldTakes(msg) {
		m.status, m.failed = "", ""
		return tea.Batch(m.text(msg), m.copyTyped(), m.leaveUpOrDown(stack))
	}
	res := m.resolver.Feed(msg.String(), stack, time.Now())
	if m.leaving != nil || m.quitting { // which takes a moment, and starts nothing new
		if res.Outcome == keymap.Resolved && res.Action == keymap.Quit {
			return m.quit()
		}
		return nil
	}
	m.status, m.failed = "", ""
	switch res.Outcome {
	case keymap.Resolved:
		return m.action(res.Action, res.Count)
	case keymap.Pending:
		if deadline, ok := m.resolver.Deadline(); ok {
			return widget.After(m.env.Waits, time.Until(deadline), expireMsg{})
		}
	case keymap.Unbound:
		if slices.ContainsFunc(stack, keymap.Context.IsText) {
			return tea.Batch(m.text(msg), m.leaveUpOrDown(stack))
		}
	}
	return nil
}

// text gives a key to the open text field.
func (m *Model) text(msg tea.KeyPressMsg) tea.Cmd {
	if m.help != nil {
		m.help.text(msg)
		return nil
	}
	if m.overlay != nil {
		return m.toOverlay(m.overlay.Text(msg))
	}
	id, w := m.focused()
	return m.toLeaf(id, w.Text(msg))
}

// action carries out a resolved action: an open confirm or overlay takes
// it alone; otherwise the focused widget gets it first, then the canvas.
// While the server is out of reach, one that would change something is
// refused before any of them gets it.
func (m *Model) action(a keymap.Action, count int) tea.Cmd {
	switch {
	case m.confirm != nil:
		return m.answer(a)
	}
	a, count = m.counted(a, count)
	if (a == keymap.Undo || a == keymap.Redo) && slices.ContainsFunc(m.stack(), keymap.Context.IsText) {
		return nil // it is the text that is being changed, not the tasks
	}
	switch {
	case m.help != nil:
		return m.helpAction(a, count)
	case m.refuseAction(a, m.stack()):
		return nil
	case m.overlay != nil:
		return m.overlayAction(a, count)
	}
	if id, w := m.focused(); w != nil {
		if a == keymap.Select && m.canvas.leaves[id].node.ViewID == 0 && m.refuseLayout() {
			return nil // choosing what an empty widget shows changes the canvas
		}
		if cmd, ok := w.Action(a, count); ok {
			return m.toLeaf(id, cmd)
		}
	}
	switch a {
	case keymap.Quit:
		return m.quit()
	case keymap.Help:
		m.openHelp()
		return nil
	case keymap.Undo:
		return m.undo()
	case keymap.Redo:
		return m.redo()
	case keymap.Cancel:
		// esc never quits. The status message is already cleared by
		// the key.
		return nil
	case keymap.ViewSettings:
		return m.openViewSettings()
	case keymap.CollectionSettings:
		return m.openCollectionSettings()
	case keymap.Settings:
		return m.openSettings()
	case keymap.Server:
		return m.openConnection()
	case keymap.Assistant:
		return m.openAssistant()
	case keymap.Update:
		m.updateTodomux()
		return nil
	case keymap.Backup:
		return m.backUp()
	case keymap.About:
		return m.openAbout()
	}
	switch a {
	case keymap.NewCanvas:
		return m.askNewCanvas()
	case keymap.NextCanvas:
		// As vim's gt and gT take a count: to that canvas, and that many
		// back.
		if vim := m.env.Keymap.LikeVim(); vim && count > len(m.canvases) {
			return nil
		} else if vim && count > 0 {
			return m.switchTo(m.canvases[count-1].id)
		}
		return m.cycleCanvas(1)
	case keymap.PrevCanvas:
		if m.env.Keymap.LikeVim() && count > 1 {
			return m.cycleCanvas(-(count % max(1, len(m.canvases))))
		}
		return m.cycleCanvas(-1)
	case keymap.CanvasPicker:
		return m.openOverlay(newCanvasPicker(m.env, m.canvasList), 0)
	case keymap.RenameCanvas:
		return m.askRenameCanvas()
	case keymap.LockCanvas:
		return m.lockCanvas(m.canvas != nil && !m.canvas.locked)
	case keymap.LockView:
		id, _ := m.focused()
		return m.lockView(id, !m.viewIsLocked(id))
	case keymap.MoveCanvasLeft, keymap.MoveCanvasRight:
		if m.canvas == nil {
			return nil
		}
		step := 1
		if a == keymap.MoveCanvasLeft {
			step = -1
		}
		return m.moveCanvas(moveCanvasMsg{id: m.canvas.id, step: step})
	case keymap.Manager:
		return m.openManager()
	case keymap.Trash:
		return m.openOverlay(newTrash(m.env), 0)
	case keymap.Palette:
		return m.openPalette()
	}
	if m.canvas != nil {
		return m.canvasAction(a, count)
	}
	return nil
}

// counted is an action and its count as the keymap has counts work: where
// it is [keymap.Keymap.LikeVim], top and bottom with a count go to that row,
// and elsewhere deleting or copying a task and resizing a widget take none.
func (m *Model) counted(a keymap.Action, count int) (keymap.Action, int) {
	vim := m.env.Keymap.LikeVim()
	switch a {
	case keymap.CursorTop, keymap.CursorBottom:
		if vim && count > 0 {
			return keymap.CursorRow, count
		}
	case keymap.DeleteTask, keymap.Copy, keymap.ResizeLeft, keymap.ResizeRight, keymap.ResizeUp, keymap.ResizeDown:
		if !vim {
			return a, 0
		}
	}
	return a, count
}

// View implements [tea.Model].
func (m *Model) View() tea.View {
	widget.SetTheme(m.theme())
	screen, cursor := m.render()
	v := tea.NewView(screen)
	v.Cursor = cursor
	v.AltScreen = true
	if m.opts.mouse {
		v.MouseMode = tea.MouseModeAllMotion
	}
	v.ReportFocus = m.opts.theme.FollowsTerminal()
	m.painted = m.paint()
	v.BackgroundColor = m.painted
	v.WindowTitle = "todomux"
	return v
}

// render draws the screen: the canvas above, the footer on the last line.
// While a modal (an overlay, help or a confirm) is open, the canvas behind
// it is dimmed, unless a theme is being chosen, to show the theme on it. The
// cursor is a bar in a text field, for the terminal to draw, or nil when there
// is none: every other cursor is part of the screen.
func (m *Model) render() (string, *tea.Cursor) {
	if m.width <= 0 || m.height <= 0 {
		return "", nil
	}
	blank := strings.Repeat(" ", m.width)
	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(strings.TrimSuffix(strings.Repeat(blank+"\n", m.height), "\n")),
	}
	modal := m.overlay != nil || m.help != nil || m.confirm != nil
	layers = append(layers, m.canvasLayers(m.canvasArea(), modal && !m.choosingTheme())...)
	if m.overlay != nil {
		layers = append(layers, m.overlayLayers()...)
	}
	if m.help != nil {
		s, box := m.overlayBox(m.help)
		m.help.box = box
		layers = append(layers, lipgloss.NewLayer(s).X(box.X).Y(box.Y))
	}
	if m.confirm != nil {
		layers = append(layers, m.confirmLayer())
	}
	layers = append(layers, lipgloss.NewLayer(m.chrome.footer(m.width, m.statusLine())).Y(m.height-1))
	screen := lipgloss.NewCanvas(m.width, m.height).Compose(lipgloss.NewCompositor(layers...))
	var cursor *tea.Cursor
	if x, y, ok := widget.TakeBar(screen); ok {
		cursor = tea.NewCursor(x, y)
		cursor.Shape, cursor.Blink, cursor.Color = tea.CursorBar, false, widget.TextColor()
	}
	widget.PaintText(screen)
	return screen.Render(), cursor
}

// canvasArea is the screen area the canvas fills: all but the footer.
func (m *Model) canvasArea() layout.Rect {
	return layout.Rect{W: m.width, H: max(0, m.height-1)}
}

// tiling lays the open canvas out in its area: the whole tree, or only
// the focused widget while it is zoomed. Drawing and mouse hit-testing
// both use it.
func (m *Model) tiling() layout.Tiling {
	c := m.canvas
	if c.zoomed && c.focus != 0 {
		return layout.Tiling{Leaves: map[layout.LeafID]layout.Rect{c.focus: m.canvasArea()}}
	}
	return layout.Tile(c.root, m.canvasArea(), m.chrome.gutter())
}

// canvasLayers draws the open canvas in area, all dimmed when dimmed is
// set.
func (m *Model) canvasLayers(area layout.Rect, dimmed bool) []*lipgloss.Layer {
	c := m.canvas
	if c == nil || area.H <= 0 {
		return nil
	}
	if c.root == nil {
		l := m.emptyCanvas(area)
		if dimmed {
			l = lipgloss.NewLayer(dim(l.GetContent(), widget.Fainter)).X(area.X).Y(area.Y)
		}
		return []*lipgloss.Layer{l}
	}
	var layers []*lipgloss.Layer
	tiling := m.tiling()
	for _, id := range layout.Leaves(c.root) {
		r, shown := tiling.Leaves[id]
		if !shown {
			continue
		}
		l := c.leaves[id]
		w := l.widget
		focused := id == c.focus
		b := m.chrome.body(r)
		body := m.withPopup(w, w.View(b.W, b.H, focused))
		if m.opts.dimUnfocused && !focused {
			body = dim(body, widget.Faint)
		}
		s := m.chrome.widget(r, l.title(), body, frame{focused: focused, zoomed: c.zoomed, scroll: scrollOf(w), side: sideScrollOf(w)})
		if dimmed {
			s = dim(s, widget.Fainter)
		}
		layers = append(layers, lipgloss.NewLayer(s).X(r.X).Y(r.Y))
	}
	return layers
}

// emptyCanvas draws the hint shown on a canvas with no widgets.
func (m *Model) emptyCanvas(area layout.Rect) *lipgloss.Layer {
	stack := canvasStack
	lines := make([]string, area.H/2)
	lines = append(lines, widget.Center("Empty canvas", area.W))
	if key := m.env.KeyFor(keymap.SplitRight, stack); key != "" {
		lines = append(lines, widget.Center(widget.Faint.Render(key+" to add a widget"), area.W))
	}
	return lipgloss.NewLayer(widget.Block(lines, area.W, area.H)).X(area.X).Y(area.Y)
}

// statusLine gathers what the footer shows.
func (m *Model) statusLine() status {
	s := status{message: m.status, good: m.status == m.notice, pending: m.resolver.Pending(), active: -1}
	for i, c := range m.canvases {
		if m.canvas != nil && c.id == m.canvas.id {
			c.name, c.locked, s.active = m.canvas.name, m.canvas.locked, i
		}
		s.tabs = append(s.tabs, tab{c.name, c.locked})
	}
	s.hints, s.must = m.hints(), 1
	if m.confirm != nil {
		s.must = len(s.hints)
	}
	if n := m.selected(); n > 0 {
		s.mode = fmt.Sprintf("%d selected", n)
	}
	if f := m.field(); f != nil && m.vimModes() {
		s.mode = f.Mode().String()
		if keys := f.Pending(); keys != "" && s.pending == "" {
			s.pending, s.hints = keys, nil
		}
	}
	s.disconnected = m.lost != nil
	if errors.Is(m.lost, todo.ErrRefused) {
		s.refusal = m.lost.Error()
	}
	return s
}

// hints lists what the keys can do now, with key names from the keymap:
// what the pending sequence's next key can do; or an open confirm's
// answers; or help's, the open overlay's or the focused widget's hints (on
// an empty canvas, how to add a widget), then help.
func (m *Model) hints() []hint {
	stack := m.stack()
	if pending := m.resolver.PendingKeys(); len(pending) > 0 {
		return m.pendingHints(pending, stack)
	}
	var actions []keymap.Action
	_, w := m.focused()
	switch {
	case m.confirm != nil:
		actions = []keymap.Action{keymap.ConfirmYes, keymap.ConfirmNo}
	case m.help != nil:
		actions = m.help.Hints()
	case m.overlay != nil:
		actions = m.overlay.Hints()
	case w != nil:
		actions = w.Hints()
	case m.canvas != nil:
		actions = []keymap.Action{keymap.SplitRight}
	}
	if m.confirm == nil {
		actions = append(actions, keymap.Help)
	}
	// A focused widget or open overlay may word its own hints.
	labeler, _ := w.(widget.HintLabeler)
	switch {
	case m.confirm != nil:
		labeler = nil
	case m.help != nil:
		labeler = m.help
	case m.overlay != nil:
		labeler, _ = m.overlay.overlay.(widget.HintLabeler)
	}
	var hints []hint
	for _, a := range actions {
		key := m.env.KeyFor(a, stack)
		if key == "" {
			continue
		}
		desc := a.Description()
		if a == keymap.CancelEdit && stack[0] == keymap.Prompt {
			desc = "cancel" // nothing there is being edited
		}
		if labeler != nil {
			desc = cmp.Or(labeler.HintLabel(a), desc)
		}
		hints = append(hints, hint{key, desc})
	}
	return m.modeHints(hints, stack)
}

// pendingFirst are the continuations of a pending sequence worth showing
// first; the rest follow in keymap order.
var pendingFirst = []keymap.Action{
	keymap.SplitRight, keymap.SplitBelow, keymap.CloseWidget, keymap.CanvasPicker,
	keymap.NewCanvas, keymap.RenameCanvas, keymap.MoveCanvasLeft, keymap.MoveCanvasRight,
}

// pendingHints lists the keys that complete the pending sequence from
// stack, e.g. "| split right · - split below".
func (m *Model) pendingHints(pending []string, stack []keymap.Context) []hint {
	type next struct {
		rank int
		hint hint
	}
	var nexts []next
	seen := map[keymap.Action]bool{}
	for i, b := range m.env.Keymap.Effective(stack) {
		if len(b.Keys) <= len(pending) || !slices.Equal(b.Keys[:len(pending)], pending) || seen[b.Action] {
			continue
		}
		seen[b.Action] = true
		rank := len(pendingFirst) + i
		if j := slices.Index(pendingFirst, b.Action); j >= 0 {
			rank = j
		}
		nexts = append(nexts, next{rank, hint{keymap.Label(b.Keys[len(pending):]), b.Action.Description()}})
	}
	slices.SortStableFunc(nexts, func(a, b next) int { return a.rank - b.rank })
	hints := make([]hint, len(nexts))
	for i, n := range nexts {
		hints[i] = n.hint
	}
	return hints
}
