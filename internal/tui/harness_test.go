package tui_test

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// harness drives the root model the way Bubble Tea does, without a
// terminal: it sends messages to Update, renders, and runs the returned
// commands, feeding their results back until the model is idle.
//
// It must be used inside a synctest bubble (see [test]). Commands run in
// goroutines; settle waits with synctest.Wait until every one has either
// finished or is durably blocked (a timer, an event subscription), so
// service calls complete while waiting commands are left alone.
type harness struct {
	t       *testing.T
	svc     todo.Service
	m       *tui.Model
	results chan tea.Msg
	quit    bool
}

// test runs fn in a synctest bubble.
func test(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, fn)
}

// start starts the app over svc in a width × height terminal and waits for
// it to load.
func start(t *testing.T, svc todo.Service, width, height int, opts ...tui.Option) *harness {
	t.Helper()
	h := &harness{t: t, svc: svc, m: tui.New(t.Context(), svc, opts...), results: make(chan tea.Msg)}
	h.run(h.m.Init())
	h.send(tea.WindowSizeMsg{Width: width, Height: height})
	return h
}

// send delivers msg and waits until the model is idle.
func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	h.handle(msg)
	h.settle()
}

// press presses keys in order, each written as the keymap writes it
// ("enter", "ctrl+w", "|").
func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.send(tuitest.Key(h.t, k))
	}
}

// typeText types s key by key.
func (h *harness) typeText(s string) {
	h.t.Helper()
	for _, k := range tuitest.Text(h.t, s) {
		h.send(k)
	}
}

// click clicks the left mouse button on the cell (x, y) of the screen.
func (h *harness) click(x, y int) {
	h.t.Helper()
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) handle(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, cmd := range msg {
			h.run(cmd)
		}
	case tea.QuitMsg:
		h.quit = true
	default:
		_, cmd := h.m.Update(msg)
		// Bubble Tea renders after every update, and widgets size
		// themselves (page length, scrolling) as they draw.
		h.m.View()
		h.run(cmd)
	}
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	ctx := h.t.Context()
	go func() {
		msg := cmd()
		select {
		case h.results <- msg:
		case <-ctx.Done():
		}
	}()
}

// settle feeds command results back until no command can make progress.
func (h *harness) settle() {
	for {
		synctest.Wait()
		select {
		case msg := <-h.results:
			h.handle(msg)
		default:
			return
		}
	}
}

// screen returns the rendered screen as plain text.
func (h *harness) screen() string {
	return tuitest.Plain(h.m.View().Content)
}

// wantScreen fails the test unless the screen contains each of want.
func (h *harness) wantScreen(want ...string) {
	h.t.Helper()
	s := h.screen()
	for _, w := range want {
		if !strings.Contains(s, w) {
			h.t.Errorf("screen does not contain %q:\n%s", w, s)
		}
	}
}

// noScreen fails the test if the screen contains any of unwanted.
func (h *harness) noScreen(unwanted ...string) {
	h.t.Helper()
	s := h.screen()
	for _, u := range unwanted {
		if strings.Contains(s, u) {
			h.t.Errorf("screen contains %q:\n%s", u, s)
		}
	}
}
