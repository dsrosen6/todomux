package tui_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/mcpserver"
	"github.com/dsrosen6/todomux/internal/todo"
)

// assistant returns a function that calls a tool of an assistant's own
// server over svc, which must work, and waits for every app to show it.
func assistant(t *testing.T, svc todo.Service, hs ...*harness) func(tool string, args map[string]any) {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	ctx, stop := context.WithCancel(t.Context())
	open := func(context.Context) (mcpserver.Tasks, error) { return mcpserver.Tasks{Service: svc}, nil }
	go func() { _ = mcpserver.New(ctx, open, mcpserver.Options{}).Run(ctx, st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "assistant", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		stop()
		synctest.Wait()
	})
	return func(tool string, args map[string]any) {
		t.Helper()
		r, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || r.IsError {
			t.Fatalf("%s(%v) = %+v, %v", tool, args, r, err)
		}
		synctest.Sleep(time.Second) // when another process's changes are looked for
		settleAll(hs...)
	}
}

// TestAssistantChangesCanvases has an assistant, a process of its own,
// arrange the canvas two apps show: one on the same database, and one on
// another machine, through the server there.
func TestAssistantChangesCanvases(t *testing.T) {
	test(t, func(t *testing.T) {
		path := t.TempDir() + "/todomux.db"
		svc, assistants := localtest.Open(t, path), localtest.Open(t, path)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.5, A: todo.WidgetNode{ViewID: v.a.ID}, B: todo.WidgetNode{ViewID: v.b.ID}}})
		one, two := start(t, svc, 80, 24), start(t, newRemote(svc), 80, 24)
		both := func(check func(h *harness)) {
			t.Helper()
			check(one)
			check(two)
			wantSameLayout(t, one, two)
		}
		type object = map[string]any
		ask := assistant(t, assistants, one, two)
		edit := func(e object) {
			t.Helper()
			e["canvas"] = "Main"
			ask("edit_canvases", object{"canvases": []object{e}})
		}
		one.press("tab") // B
		two.press("tab")

		edit(object{"widgets": []object{{"widget": "A", "add": object{"side": "below", "view": "C"}}}})
		both(func(h *harness) { h.wantScreen("Task A", "Task B", "Task C"); h.wantFocus("Task B") })
		edit(object{"widgets": []object{{"widget": "B", "swap_with": "C"}, {"widget": "A", "width": 0.7}}})
		both(func(h *harness) {
			h.wantScreen("Task A", "Task B", "Task C")
			h.wantFocus("Task B")
			if line := []rune(screenLine(h.screen(), 5)); string(line[55:57]) != "││" {
				t.Errorf("the divider isn't at seven tenths:\n%s", h.screen())
			}
		})
		edit(object{"widgets": []object{{"widget": "A", "close": true}, {"widget": "C", "view": nil}}})
		both(func(h *harness) { h.noScreen("Task A", "Task C"); h.wantScreen("Task B", "Empty widget") })
		edit(object{"layout": object{"top_to_bottom": []object{{"view": "C"}, {"view": "A", "title": "Mine"}}}})
		both(func(h *harness) { h.noScreen("Task B", "Empty widget"); h.wantScreen("Task A", "Task C", "Mine") })

		one.press("tab", "ctrl+w", "x")
		one.wantScreen(`Close widget "Mine"`)
		one.press("n")
		one.press(":")
		one.typeText("Show view: B")
		one.press("enter") // another view under its own name
		settleAll(one, two)
		both(func(h *harness) { h.noScreen("Mine"); h.wantScreen("Task B", "Task C") })

		ask("create_canvases", object{"canvases": []object{{"name": "Later", "layout": object{"view": "A"}}}})
		both(func(h *harness) { h.wantTabs("◆ Main  Later"); h.wantScreen("Task C") })
		edit(object{"name": "Home"})
		both(func(h *harness) { h.wantTabs("◆ Home  Later") })
		ask("delete_canvases", object{"canvases": []string{"Home"}})
		both(func(h *harness) {
			h.wantTabs("◆ Later")
			h.wantScreen("Task A", `Canvas "Home" was deleted elsewhere`)
		})
		ask("delete_canvases", object{"canvases": []string{"Later"}})
		both(func(h *harness) { h.wantTabs("◆ Main"); h.wantScreen("Empty widget") })
	})
}

// TestAssistantEditsDuringDrag has the user hold a divider while an
// assistant edits the canvas: what the user does stands, and an assistant
// that looks again finds it.
func TestAssistantEditsDuringDrag(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		h := start(t, svc, 80, 24)
		ask := assistant(t, svc, h)
		ask("list_canvases", nil)
		h.click(40, 5)
		h.send(tea.MouseMotionMsg{X: 50, Y: 5, Button: tea.MouseLeft})
		ask("edit_canvases", map[string]any{"canvases": []map[string]any{{"canvas": "Main", "widgets": []map[string]any{{"widget": "C", "close": true}}}}})
		h.wantScreen("Task C")
		h.send(tea.MouseReleaseMsg{X: 50, Y: 5, Button: tea.MouseLeft})
		h.wantScreen("Task C")
		ask("edit_canvases", map[string]any{"canvases": []map[string]any{{"canvas": "Main", "widgets": []map[string]any{{"widget": "C", "close": true}}}}})
		h.noScreen("Task C")
		if got := h.root().(todo.Split); got.Ratio < 0.6 || got.B != (todo.WidgetNode{ViewID: v.b.ID}) {
			t.Errorf("root = %+v, want the dragged divider kept", got)
		}
	})
}
