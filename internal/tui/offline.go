package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/layout"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// This file is what the app does about losing its server. What is on
// screen stays, the footer says so for as long as it lasts, and nothing
// can be changed: actions that start a change or save what was typed are
// refused here (see [changes]), and the rest by [connection.Guard], which
// every change goes through. A save under way when the connection goes
// takes back what it showed and gives back what was typed. Reconnecting
// brings a Resync, as any service may send, which re-reads everything.
//
// With a local service there is no source, and none of this happens but that
// the guard counts the changes, for Redo.

// connectionMsg says whether the server can be reached: lost is why not.
// changed is closed when that changes.
type connectionMsg struct {
	changed <-chan struct{}
	lost    error
}

// watchConnection returns a command reading the connection's state, once
// changed is closed if it isn't nil.
func (m *Model) watchConnection(changed <-chan struct{}) tea.Cmd {
	if m.source == nil {
		return nil
	}
	ctx, src := m.env.Waits, m.source
	return func() tea.Msg {
		if changed != nil {
			select {
			case <-changed:
			case <-ctx.Done():
				return nil
			}
		}
		changed, lost := src.Connection()
		return connectionMsg{changed: changed, lost: lost}
	}
}

// connection takes a new state of the connection. Coming back clears what
// the footer said about its absence, but not what became of a save.
func (m *Model) connection(msg connectionMsg) tea.Cmd {
	m.lost = msg.lost
	if m.lost == nil && m.status == m.lostStatus {
		m.status = ""
	}
	if m.lost != nil && m.status == m.notice {
		m.status = "" // that it is connected is no longer so
	}
	if m.lost == nil || errors.Is(m.lost, todo.ErrRefused) {
		m.aside(m.followServer())
	}
	return m.watchConnection(msg.changed)
}

// saveFailedMsg reports a change that failed for want of the server.
type saveFailedMsg struct {
	err error
}

// nextFailure returns a command waiting for the next such change. They are
// reported here as well as to whatever made them, which may have closed.
func (m *Model) nextFailure() tea.Cmd {
	if m.source == nil {
		return nil
	}
	ctx, failures := m.env.Waits, m.failures
	return func() tea.Msg {
		select {
		case err := <-failures:
			return saveFailedMsg{err}
		case <-ctx.Done():
			return nil
		}
	}
}

// guard sets the services the app uses in place of svc: the one that every
// change goes through, and quiet, for undoing and redoing.
func (m *Model) guard(ctx context.Context, svc todo.Service) {
	failures := make(chan error, 16)
	m.failures = failures
	failed := func(err error) {
		select {
		case failures <- err:
		case <-ctx.Done():
		}
	}
	changes := new(atomic.Int64)
	m.changes = changes
	m.env.Service = connection.Guard(svc, m.source, m.env.Saves, failed, func(delta int64) { changes.Add(delta) })
	m.quiet = connection.Guard(svc, m.source, m.env.Saves, failed, nil)
}

// report shows err in the footer. A read that failed for want of the
// server is worth a word only if the footer has nothing else to say: what
// it would have shown is read again after reconnecting.
func (m *Model) report(err error) {
	m.stay()
	save, ok := errors.AsType[*connection.SaveError](err)
	if ok {
		m.failed = save.Error()
	}
	switch {
	case !ok && m.leaving != nil && errors.Is(err, context.Canceled):
		m.cutShort()
	case ok && m.partly.covers(m.status, save):
	case ok && save.Unsent:
		m.offlineStatus(save.Error())
	case ok && strings.HasPrefix(m.status, orphanStatus):
		// What was typed matters more.
	case ok:
		m.status = save.Error()
	case !connection.Lost(err):
		m.status = m.env.WithUnlock(err)
	case m.lost == nil && m.status == "":
		m.offlineStatus("lost the connection to the server")
	}
}

// offlineStatus shows s in the footer until the next key or the server is
// back.
func (m *Model) offlineStatus(s string) {
	m.status, m.lostStatus = s, s
}

// What can't be done without the server.
const (
	cantChange = "can't make changes"
	cantSave   = "can't save"
	cantOpen   = "can't open that"
)

// refuse reports whether the server is out of reach, and then says in the
// footer that what can't be done.
func (m *Model) refuse(what string) bool {
	if m.lost == nil {
		return false
	}
	m.offlineStatus(what + connection.Suffix(m.lost))
	return true
}

// refuseAction refuses a, resolved from stack, if it changes something that
// needs the server, as choosing which todomux to install doesn't.
func (m *Model) refuseAction(a keymap.Action, stack []keymap.Context) bool {
	if m.lost == nil {
		return false
	}
	if _, ok := m.topOverlay().(*updateChoice); ok && a == keymap.Select {
		return false
	}
	what := changes(a, stack)
	return what != "" && m.refuse(what)
}

// changing are the actions that always make or begin a change.
var changing = []keymap.Action{
	keymap.DeleteDown, keymap.DeleteUp, keymap.DeleteToTop, keymap.DeleteToBottom, keymap.Put, keymap.PutAbove,
	keymap.AddTask, keymap.DeleteTask, keymap.ToggleCheck, keymap.EditTask, keymap.EditField,
	keymap.EditAtStart, keymap.EditAtEnd, keymap.ClearEdit,
	keymap.EditCell, keymap.ToggleCell, keymap.ColumnMenu,
	keymap.ColumnNarrow, keymap.ColumnWiden, keymap.ColumnNarrowMore, keymap.ColumnWidenMore,
	keymap.ColumnAutoWidth, keymap.ColumnResize, keymap.ColumnPin, keymap.ColumnWrap,
	keymap.ChangeType, keymap.EditOptions,
	keymap.RenameItem, keymap.DeleteItem, keymap.AddItem, keymap.MoveItemUp, keymap.MoveItemDown, keymap.SetColor,
	keymap.SplitRight, keymap.SplitBelow, keymap.CloseWidget,
	keymap.ResizeLeft, keymap.ResizeRight, keymap.ResizeUp, keymap.ResizeDown,
	keymap.NarrowWidget, keymap.WidenWidget, keymap.ShortenWidget, keymap.HeightenWidget,
	keymap.EvenOut,
	keymap.LockCanvas, keymap.LockView,
	keymap.NewCanvas, keymap.RenameCanvas, keymap.MoveCanvasLeft, keymap.MoveCanvasRight,
	keymap.Undo, keymap.Redo, keymap.RestoreItem, keymap.EmptyTrash,
}

// forms are the contexts of lists in which choosing a row changes
// something, or opens what has to be read.
var forms = []keymap.Context{
	keymap.ViewForm, keymap.OptionEditor, keymap.CollectionForm, keymap.ManagerList, keymap.Choosing, keymap.Picker, keymap.OptionFilter,
}

// changes returns what a does that needs the server, "" when that is
// nothing. An open field stays open when saving it is refused, with what
// was typed. Saving a text area is left to the area, which closes if nothing
// was typed. Cancelling drops what was typed, so it needs no server.
//
// An action missing here is still harmless: [connection.Guard] refuses the
// change itself.
func changes(a keymap.Action, stack []keymap.Context) string {
	if slices.Contains(changing, a) {
		return cantChange
	}
	if len(stack) == 0 {
		return ""
	}
	switch a {
	case keymap.Select, keymap.ToggleItem, keymap.PrevChoice, keymap.NextChoice:
		if a == keymap.Select && (stack[0] == keymap.ManagerList || stack[0] == keymap.CanvasList) {
			return cantOpen
		}
		if slices.Contains(forms, stack[0]) {
			return cantChange
		}
	case keymap.SaveEdit, keymap.SaveEditNext, keymap.LeaveEdit:
		if slices.Contains([]keymap.Context{keymap.Editing, keymap.Prompt, keymap.EditingLines}, stack[0]) {
			return cantSave
		}
	}
	return ""
}

// readsAhead reports whether o has nothing to show until it has read it
// from the service.
func readsAhead(o overlay) bool {
	switch o.(type) {
	case *palette, *settingsMenu, *canvasPicker, *namePrompt, *connectDialog, *problemsDialog, *aboutWindow, *updateChoice:
		return false
	}
	return true
}

// layoutState is a canvas's name and layout as at some moment, to go back
// to when a change to them can't be saved.
type layoutState struct {
	name   string
	root   layout.Node
	leaves map[layout.LeafID]leaf
	focus  layout.LeafID
}

func (c *canvas) state() layoutState {
	s := layoutState{name: c.name, root: c.root, leaves: make(map[layout.LeafID]leaf, len(c.leaves)), focus: c.focus}
	for id, l := range c.leaves {
		s.leaves[id] = *l
	}
	return s
}

// restore goes back to s. A widget still showing what it did then stays
// as it is now.
func (c *canvas) restore(s layoutState) {
	leaves := make(map[layout.LeafID]*leaf, len(s.leaves))
	for id, was := range s.leaves {
		if now, ok := c.leaves[id]; ok && now.node == was.node {
			leaves[id] = now
		} else {
			leaves[id] = &was
		}
	}
	c.name, c.root, c.leaves = s.name, s.root, leaves
	if _, ok := leaves[c.focus]; !ok {
		c.focus, c.zoomed = s.focus, false
	}
}

// layoutLost goes back to the open canvas as last saved, after saving it
// as s failed for want of the server. A name typed for it is asked for
// again.
func (m *Model) layoutLost(s layoutState) tea.Cmd {
	c := m.canvas
	c.restore(c.saved)
	if s.name == c.name {
		return nil
	}
	if i := m.canvasIndex(); i >= 0 {
		m.canvases[i].name = c.name
	}
	m.unsaved = append(m.unsaved, newRenamePrompt(c.id, s.name))
	return m.remember(c.name)
}

// canvasLoadFailedMsg reports that a canvas couldn't be read.
type canvasLoadFailedMsg struct {
	target canvasTarget
	err    error
}

// canvasLoadFailed ends the app, unless it was for want of the server.
// Then the open canvas stays, or, when there is none, target opens once
// the server is back. A server that refuses todomux before it has shown
// anything ends the app too.
func (m *Model) canvasLoadFailed(msg canvasLoadFailedMsg) tea.Cmd {
	m.queue = nil
	waits := connection.Lost(msg.err) && (len(m.canvases) > 0 || !errors.Is(msg.err, todo.ErrRefused))
	switch {
	case !waits:
		m.err = msg.err
		return tea.Quit
	case m.canvas == nil:
		m.waiting = &msg.target
	}
	if !m.refuse(cantOpen) {
		m.report(msg.err)
	}
	return nil
}

// openWaiting opens the canvas that couldn't be read while the server was
// out of reach, if any.
func (m *Model) openWaiting() tea.Cmd {
	if m.canvas != nil || m.waiting == nil {
		return nil
	}
	target := *m.waiting
	m.waiting = nil
	return m.loadCanvas(target)
}

// lostText returns the typed text msg reports lost, or "".
func lostText(msg tea.Msg) string {
	if l, ok := msg.(widget.LostText); ok {
		return l.LostText()
	}
	return ""
}

// orphanStatus begins what [Model.orphaned] says.
const orphanStatus = "lost the connection: "

// orphaned says in the footer what was typed, when the widget it was
// typed in has gone before it could be saved.
func (m *Model) orphaned(text string) {
	if m.partly.said != "" && m.status == m.partly.said {
		return // how many were added is there
	}
	text, _, more := strings.Cut(text, "\n")
	if more {
		text += " …"
	}
	m.status = orphanStatus + fmt.Sprintf("%q may not have been saved", text)
}

// keepUnsaved gives an overlay that isn't in front any more back the text
// in msg, its own: one that has closed opens again as soon as the user is
// done with what is open now.
func (m *Model) keepUnsaved(from overlay, msg tea.Msg) {
	from.Update(msg)
	for o := m.overlay; o != nil; o = o.under {
		if o.overlay == from {
			return
		}
	}
	if !slices.Contains(m.unsaved, from) {
		m.unsaved = append(m.unsaved, from)
	}
}

// reopenUnsaved opens the next overlay holding text that couldn't be
// saved, unless the user is in the middle of something.
func (m *Model) reopenUnsaved() tea.Cmd {
	if len(m.unsaved) == 0 || m.leaving != nil || m.overlay != nil || m.help != nil || m.confirm != nil ||
		slices.ContainsFunc(m.stack(), keymap.Context.IsText) {
		return nil
	}
	o := m.unsaved[0]
	m.unsaved = m.unsaved[1:]
	return m.showOverlay(o, 0)
}
