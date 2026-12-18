package tui_test

import (
	"reflect"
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
	// clipboard is what the app last put on the system clipboard.
	clipboard string
}

// clipboardMsg is the type of the message [tea.SetClipboard] sends,
// which Bubble Tea turns into OSC 52 rather than passing on.
var clipboardMsg = reflect.TypeOf(tea.SetClipboard("")())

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
		if reflect.TypeOf(msg) == clipboardMsg {
			h.clipboard = reflect.ValueOf(msg).String()
			return
		}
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

// content returns the screen with one widget border peeled off each line:
// a leading "│ " and a trailing " │" (or scrollbar thumb). With one
// widget filling the canvas, that leaves its body as it was drawn, so
// patterns can span body lines.
func (h *harness) content() string {
	lines := strings.Split(h.screen(), "\n")
	for i, l := range lines {
		l = strings.TrimPrefix(l, "│ ")
		for _, edge := range rightEdges {
			if trimmed, ok := strings.CutSuffix(l, " "+string(edge)); ok {
				l = strings.TrimRight(trimmed, " ")
				break
			}
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}

// rightEdges are what a frame's right edge is drawn with: the border, and
// the scrollbar thumbs of each scrollbar_size.
const rightEdges = "│┃▌"

// wantScreen fails the test unless the screen contains each of want, as
// drawn or with a full-width widget's border peeled off (see content).
func (h *harness) wantScreen(want ...string) {
	h.t.Helper()
	s, c := h.screen(), h.content()
	for _, w := range want {
		if !strings.Contains(s, w) && !strings.Contains(c, w) {
			h.t.Errorf("screen does not contain %q:\n%s", w, s)
		}
	}
}

// noScreen fails the test if the screen contains any of unwanted, as
// drawn or with a full-width widget's border peeled off.
func (h *harness) noScreen(unwanted ...string) {
	h.t.Helper()
	s, c := h.screen(), h.content()
	for _, u := range unwanted {
		if strings.Contains(s, u) || strings.Contains(c, u) {
			h.t.Errorf("screen contains %q:\n%s", u, s)
		}
	}
}

// modal returns the text inside the modal titled title, its lines joined
// with spaces and runs of spaces collapsed, or "" when none is open.
func (h *harness) modal(title string) string {
	lines := strings.Split(h.screen(), "\n")
	for y, l := range lines {
		before, _, found := strings.Cut(l, "╭─ "+title+" ")
		if !found {
			continue
		}
		x := len([]rune(before))
		var text []string
		for _, body := range lines[y+1:] {
			r := []rune(body)
			if x >= len(r) || r[x] != '│' {
				break
			}
			end := x + 1
			for end < len(r) && !strings.ContainsRune(rightEdges, r[end]) {
				end++
			}
			text = append(text, string(r[x+1:end]))
		}
		return strings.Join(strings.Fields(strings.Join(text, " ")), " ")
	}
	return ""
}

// rect is a box's place on screen: its top-left corner and size, borders
// included.
type rect struct{ x, y, w, h int }

// box returns where the box titled title is drawn, borders included.
func (h *harness) box(title string) rect {
	h.t.Helper()
	lines := strings.Split(h.screen(), "\n")
	for y, l := range lines {
		before, after, found := strings.Cut(l, "╭─ "+title+" ")
		if !found {
			continue
		}
		x := len([]rune(before))
		w := len([]rune("╭─ "+title+" ")) + len([]rune(after[:strings.IndexRune(after, '╮')])) + 1
		for end := y + 1; end < len(lines); end++ {
			if r := []rune(lines[end]); x < len(r) && r[x] == '╰' {
				return rect{x, y, w, end - y + 1}
			}
		}
	}
	h.t.Fatalf("no box titled %q:\n%s", title, h.screen())
	return rect{}
}

// wantConfirm fails the test unless a confirm modal asks prompt.
func (h *harness) wantConfirm(prompt string) {
	h.t.Helper()
	if got := h.modal("Confirm"); !strings.Contains(got, prompt) {
		h.t.Errorf("confirm modal reads %q, want %q:\n%s", got, prompt, h.screen())
	}
}
