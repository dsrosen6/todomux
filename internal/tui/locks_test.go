package tui_test

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// unlock is how the footer's refusals end.
const unlock = "unlock it in the command palette (:)"

// lockCanvas and lockView lock through the service, as another client does.
func (h *harness) lockCanvas(id todo.CanvasID, locked bool) {
	h.t.Helper()
	if err := h.svc.LockCanvas(h.t.Context(), id, locked); err != nil {
		h.t.Fatal(err)
	}
	h.settle()
}

func (h *harness) lockView(id todo.ViewID, locked bool) {
	h.t.Helper()
	if err := h.svc.LockView(h.t.Context(), id, locked); err != nil {
		h.t.Fatal(err)
	}
	h.settle()
}

// palette runs the command palette's best match for text.
func (h *harness) palette(text string) {
	h.t.Helper()
	h.press(":")
	h.typeText(text)
	h.press("enter")
}

// The palette's entries lock and unlock the canvas and the focused widget's
// view, worded by which they do, and a mark follows the names.
func TestLockFromPalette(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := startThree(t, 100, 30)
		h.press(":")
		h.typeText("lock canvas")
		h.wantModal("Command palette", "Lock canvas")
		h.press("enter")
		h.wantFooter(`Locked canvas "Main"`)
		h.wantTabs("◆ Main \uf023")
		if !mustListCanvases(t, h.svc)[0].Locked {
			t.Error("the canvas isn't locked")
		}
		h.noScreen("A \uf023")

		h.palette("lock view")
		h.wantFooter(`Locked view "A"`)
		h.wantScreen("─ A \uf023 ─", "─ B ─", "─ C ─")
		if !h.view(v.a.ID).Locked || h.view(v.b.ID).Locked {
			t.Error("the focused widget's view isn't locked, or another is")
		}

		h.press("tab", ":")
		h.typeText("lock")
		h.wantModal("Command palette", "Unlock canvas", "Lock view")
		h.press("esc", "shift+tab")
		h.palette("unlock view")
		h.wantFooter(`Unlocked view "A"`)
		h.palette("unlock canvas")
		h.wantFooter(`Unlocked canvas "Main"`)
		h.noScreen("\uf023")
		if h.view(v.a.ID).Locked || mustListCanvases(t, h.svc)[0].Locked {
			t.Error("the view or the canvas is still locked")
		}

		// An empty widget has no view to lock.
		h.press("ctrl+w", "|", ":")
		h.typeText("lock")
		if got := h.modal("Command palette"); strings.Contains(got, "Lock view") || !strings.Contains(got, "Lock canvas") {
			t.Errorf("the palette over an empty widget lists %s", got)
		}
	})
}

// Bound to a key, an action locks and unlocks in turn.
func TestLockKeys(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"canvas.lock": {"ctrl+k"}, "view.lock": {"ctrl+l"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		h := start(t, svc, 100, 30, tui.WithKeymap(k))
		for _, want := range []bool{true, false} {
			h.press("ctrl+k", "ctrl+l")
			if got := mustListCanvases(t, svc)[0].Locked; got != want {
				t.Errorf("canvas locked = %t, want %t", got, want)
			}
			if got := h.view(v.a.ID).Locked; got != want {
				t.Errorf("view locked = %t, want %t", got, want)
			}
		}
	})
}

// Every way to change a locked canvas is refused before anything opens, and
// what doesn't change it works.
func TestLockedCanvasRefuses(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := startThree(t, 120, 30)
		other := mustSaveCanvas(t, h.svc, todo.Canvas{Name: "Other", Root: todo.WidgetNode{}})
		h.lockCanvas(mustListCanvases(t, h.svc)[0].ID, true)
		root, frame := h.root(), h.frame()
		says := `Canvas "Main" is locked: ` + unlock
		refused := func(what string, do func()) {
			t.Helper()
			do()
			if got := h.footer(); !strings.Contains(got, says) {
				t.Errorf("%s: footer = %q, want %q", what, got, says)
			}
			if got := h.frame(); got != frame {
				t.Errorf("%s changed the screen:\n%s", what, got)
			}
			if c := mustListCanvases(t, h.svc)[0]; c.Name != "Main" || !reflect.DeepEqual(c.Root, root) {
				t.Errorf("%s changed the canvas: %+v", what, c)
			}
		}
		for _, keys := range [][]string{
			{"ctrl+w", "|"}, {"ctrl+w", "-"}, {"ctrl+w", "x"}, {"ctrl+w", "r"},
			{"ctrl+w", "shift+left"}, {"ctrl+w", "shift+right"}, {"ctrl+w", "shift+up"}, {"ctrl+w", "shift+down"},
			{"ctrl+w", "="},
		} {
			refused(strings.Join(keys, " "), func() { h.press(keys...) })
		}
		for _, entry := range []string{"split right", "even out widgets", "close widget", "rename canvas", "show view: B"} {
			refused(entry, func() { h.palette(entry) })
		}
		refused("dragging the border of two widgets", func() {
			h.click(60, 5)
			h.drag(70, 5)
			h.release(70, 5)
		})

		// The picker offers neither, the field doesn't open, and the row stays.
		h.press("ctrl+w", "s")
		h.wantFooter("enter open · a add · / search · shift+up move · esc cancel · ? help")
		h.press("down")
		h.wantFooter("enter open · r rename · d delete · a add · / search · shift+up move · esc cancel · ? help")
		h.press("up", "r")
		h.wantFooter(says)
		h.typeText("x")
		h.press("d")
		h.wantFooter(says)
		h.wantModal("Canvases", "› ◆ Main \uf023", "Other")
		// It can be moved there.
		h.press("shift+down")
		h.wantTabs("Other  ◆ Main \uf023")
		h.press("shift+up", "esc")

		// Focus, zoom, tasks and the views' settings go on.
		h.press("tab", "z")
		h.wantScreen("zoomed")
		h.press("z", "shift+tab", "a")
		h.typeText("More")
		h.press("enter", "esc")
		h.wantScreen("More")
		h.press("v", "enter", "esc")
		if got := h.view(v.a.ID).Type; got != todo.ViewTable {
			t.Errorf("the view is a %s, want a table: its canvas's lock isn't its own", got)
		}

		// From another canvas, the picker says to open it first.
		h.press("]")
		h.press("ctrl+w", "s", "up", "d")
		h.wantFooter(`Canvas "Main" is locked: open it, then ` + unlock)
		h.press("r")
		h.wantFooter(`Canvas "Main" is locked: open it, then ` + unlock)
		if got := mustListCanvases(t, h.svc); len(got) != 2 || got[1].ID != other.ID {
			t.Errorf("canvases = %+v, want both", got)
		}
	})
}

// An empty widget on a locked canvas can't be filled, and nothing is made for
// it.
func TestLockedCanvasKeepsEmptyWidgets(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeEmptyWidget(t, svc)
		h := start(t, svc, 100, 24)
		h.lockCanvas(mustListCanvases(t, svc)[0].ID, true)
		says := `Canvas "Main" is locked: ` + unlock
		h.press("enter")
		h.wantFooter(says)
		h.wantScreen("+ New collection…")
		h.press("esc")
		h.doubleClick(5, 3)
		h.wantFooter(says)
		h.wantScreen("+ New collection…")
	})
}

// Duplicating a view works on a locked canvas too: the footer says why the
// widget doesn't show the copy, which the form goes on to.
func TestDuplicateOnLockedCanvas(t *testing.T) {
	test(t, func(t *testing.T) {
		h, s := startShared(t)
		h.lockCanvas(mustListCanvases(t, h.svc)[0].ID, true)
		h.lockView(s.view.ID, true)
		root := h.root()
		h.press("v", "end", "up", "enter")
		h.wantFooter(`Made "Groceries copy", but this canvas is locked: the widget shows the view it did`)
		h.wantModal("View settings", "Name Groceries copy")
		if got := h.modal("View settings"); strings.Contains(got, "Locked") {
			t.Errorf("the copy's settings read %s, want it unlocked", got)
		}
		if got := h.root(); !reflect.DeepEqual(got, root) {
			t.Errorf("root = %+v, want %+v", got, root)
		}
	})
}

// A canvas locked in one window refuses a change in the other, which follows;
// and a change the other made before it heard goes back.
func TestLockFollowsOtherClients(t *testing.T) {
	test(t, func(t *testing.T) {
		one, two, _ := startTwo(t)
		one.palette("lock canvas")
		one.palette("lock view")
		settleAll(one, two)
		two.wantTabs("◆ Main \uf023")
		two.wantScreen("─ A \uf023 ─")
		two.press("ctrl+w", "|")
		two.wantFooter(unlock)
		wantSameLayout(t, one, two)
		two.palette("unlock canvas")
		settleAll(one, two)
		one.wantTabs("◆ Main  ")
		one.press("ctrl+w", "|")
		settleAll(one, two)
		wantSameLayout(t, one, two)
	})
}

func TestLockedWhileChanging(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := startThree(t, 120, 24)
		id := mustListCanvases(t, h.svc)[0].ID
		root, frame := h.root(), h.frame()
		// Locked during a drag, which its end can't save.
		h.click(60, 5)
		h.drag(70, 5)
		h.lockCanvas(id, true)
		h.release(70, 5)
		h.wantFooter(`saving canvas: canvas "Main" is locked against changes: ` + unlock)
		h.wantTabs("◆ Main \uf023")
		if got := h.frame(); got != frame {
			t.Errorf("the layout isn't back as it was:\n%s", got)
		}
		if got := h.root(); !reflect.DeepEqual(got, root) {
			t.Errorf("root = %+v, want %+v", got, root)
		}
		// Unlocked, it can be changed again.
		h.palette("unlock canvas")
		h.press("ctrl+w", "|")
		if got := h.root(); reflect.DeepEqual(got, root) {
			t.Error("after unlocking, a split isn't saved")
		}

		// Locked while a border is held that isn't moved.
		h.click(30, 5)
		h.lockCanvas(id, true)
		h.release(30, 5)
		h.wantTabs("◆ Main \uf023")
		h.press("ctrl+w", "r")
		h.wantFooter(`Canvas "Main" is locked: ` + unlock)
		h.lockCanvas(id, false)

		// Locked while closing a widget is asked about, or its name typed.
		h.press("ctrl+w", "x")
		h.lockCanvas(id, true)
		root = h.root()
		h.press("y")
		h.wantFooter(`Canvas "Main" is locked: ` + unlock)
		h.lockCanvas(id, false)
		h.press("ctrl+w", "r")
		h.typeText("x")
		h.lockCanvas(id, true)
		h.press("enter")
		h.wantFooter(`Canvas "Main" is locked: ` + unlock)
		if c := mustListCanvases(t, h.svc)[0]; c.Name != "Main" || !reflect.DeepEqual(c.Root, root) {
			t.Errorf("the locked canvas is %+v", c)
		}
	})
}

// Every way a table changes its view is refused, and what the column menu does
// to the collection isn't.
func TestLockedTableRefuses(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"column.resize": {"R"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 120, 30, tui.WithKeymap(k))
		h.lockView(v.ID, true)
		saved, frame := h.view(v.ID), h.frame()
		says := `is locked: ` + unlock
		refused := func(what string) {
			t.Helper()
			h.wantFooter(says)
			if got := h.view(v.ID); !reflect.DeepEqual(got, saved) {
				t.Errorf("%s changed the view: %+v", what, got)
			}
		}
		h.press("right", "right")
		frame = h.frame()
		for _, key := range []string{"<", ">", "=", "R"} {
			h.press(key)
			refused(key)
			if got := h.frame(); got != frame {
				t.Errorf("%s changed the table:\n%s", key, got)
			}
		}
		border := h.dividerX("Qty")
		h.click(border, 4)
		h.drag(border-4, 4)
		h.release(border-4, 4)
		refused("dragging a column's border")
		if got := h.dividerX("Qty"); got != border {
			t.Errorf("the border is at %d, want %d", got, border)
		}
		h.send(tea.MouseMotionMsg{X: border, Y: 4})
		if got := h.thumbRows(border, "┃"); len(got) != 0 {
			t.Errorf("the border lights up on rows %v though it can't be dragged", got)
		}

		for _, item := range []string{"Sort ascending", "Sort descending", "Pin up to here", "Wrap: off", "Move left", "Move right", "Hide column"} {
			h.press("m")
			h.menuTo(item)
			h.press("enter")
			refused(item)
			if lines, _, _ := h.menuBox(); lines[0] != "Store" {
				t.Errorf("%s opened %q", item, lines[0])
			}
			h.press("esc")
		}

		h.press("m")
		h.menuTo("Rename column")
		h.press("enter", "ctrl+w")
		h.typeText("Shop")
		h.press("enter")
		h.wantScreen("Shop")
		h.press("space")
		h.wantScreen("\uf023")
	})
}

// menuTo puts the open column menu's cursor on item.
func (h *harness) menuTo(item string) {
	h.t.Helper()
	h.press("home")
	for range 20 {
		if strings.Contains(h.screen(), "› "+item) || strings.Contains(h.screen(), "│ "+item) {
			lines, x, y := h.menuBox()
			for i, l := range lines {
				if strings.HasPrefix(l, item) {
					h.click(x+1, y+i)
					return
				}
			}
		}
		h.press("down")
	}
	h.t.Fatalf("no %q in the menu:\n%s", item, h.screen())
}

// Resizing columns by mode ends when the view is locked elsewhere.
func TestLockedWhileResizingColumns(t *testing.T) {
	test(t, func(t *testing.T) {
		k, err := keymap.Standard().WithOverrides(map[string][]string{"column.resize": {"R"}})
		if err != nil {
			t.Fatal(err)
		}
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 120, 30, tui.WithKeymap(k))
		h.press("right", "right", "R")
		h.wantScreen("resizing Store")
		h.lockView(v.ID, true)
		h.noScreen("resizing Store")

		h.lockView(v.ID, false)
		border := h.dividerX("Qty")
		h.click(border, 4)
		h.drag(border-6, 4)
		h.lockView(v.ID, true)
		h.release(border-6, 4)
		if got := h.dividerX("Qty"); got != border {
			t.Errorf("the border is at %d, want %d, where the view has it", got, border)
		}
		if got := h.width(v, "Store"); got != 0 {
			t.Errorf("Store's width = %d, want 0", got)
		}
	})
}

// The settings of a locked view open to be read: they say how to unlock it,
// and only Duplicate view does anything.
func TestLockedViewSettings(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeTable(t, svc, groceries...)
		h := start(t, svc, 120, 40)
		h.press("v")
		unlocked := h.modal("View settings")
		if strings.Contains(unlocked, "Locked") {
			t.Errorf("an unlocked view's settings read %s", unlocked)
		}
		h.press("esc")
		h.lockView(v.ID, true)
		saved := h.view(v.ID)
		says := "is locked: " + unlock
		h.press("v")
		h.wantModal("View settings", "Locked "+unlock)
		h.wantFooter("esc cancel · ? help")
		page := h.modalAll("View settings")
		h.press("home")
		seen := map[string]bool{}
		for range 60 {
			row := h.cursorRow()
			if seen[row] {
				break
			}
			seen[row] = true
			if strings.Contains(row, "Duplicate view") {
				h.wantFooter("enter select · esc cancel · ? help")
				h.press("down")
				continue
			}
			for _, key := range []string{"enter", "space", "left", "right", "a", "d", "shift+up", "shift+down", "p", "w"} {
				h.press(key)
				if got := h.footer(); strings.TrimSpace(got) != "" && !strings.Contains(got, says) && !strings.Contains(got, "esc cancel · ? help") {
					t.Errorf("%s on %q: footer = %q", key, row, got)
				}
			}
			h.press("enter")
			h.wantFooter(says)
			if got := h.cursorRow(); got != row {
				t.Errorf("enter on %q leaves the cursor on %q", row, got)
			}
			h.press("down")
		}
		if len(seen) < 10 {
			t.Errorf("only %d rows were tried: %v", len(seen), seen)
		}
		if got := h.modalAll("View settings"); strings.ReplaceAll(got, "› ", "") != strings.ReplaceAll(page, "› ", "") {
			t.Errorf("the form changed from\n%s\nto\n%s", page, got)
		}
		if got := h.view(v.ID); !reflect.DeepEqual(got, saved) {
			t.Errorf("the view = %+v, want %+v", got, saved)
		}

		// Unlocked elsewhere, the open form follows.
		h.lockView(v.ID, false)
		if got := h.modal("View settings"); strings.Contains(got, "Locked") {
			t.Errorf("the unlocked view's settings read %s", got)
		}
	})
}

// cursorRow is the row of the open window that the cursor is on.
func (h *harness) cursorRow() string {
	h.t.Helper()
	for _, l := range h.modalLines("View settings") {
		if strings.Contains(l, "› ") {
			return strings.TrimSpace(l)
		}
	}
	h.t.Fatalf("no cursor:\n%s", h.screen())
	return ""
}

// Collection settings marks a locked view, and neither renames nor deletes it,
// but shows it in the widget and changes the collection.
func TestLockedViewInCollectionSettings(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeStocked(t, svc)
		h := start(t, svc, 120, 40)
		shopping := mustViewNamed(t, svc, "Shopping")
		h.lockView(shopping.ID, true)
		h.press("C")
		h.wantModal("Groceries · collection settings", "Shopping \uf023")
		h.press("/")
		h.typeText("shopping")
		h.press("enter")
		h.wantFooter("enter show · a new view · / search · shift+up move · esc clear search · ? help")
		says := `View "Shopping" is locked: show it in a widget, then ` + unlock
		h.press("r")
		h.wantFooter(says)
		h.press("d")
		h.wantFooter(says)
		h.wantModal("Groceries · collection settings", "Shopping \uf023")
		h.view(shopping.ID)
		h.press("enter")
		h.noScreen("collection settings")
		h.wantScreen("─ Shopping \uf023 ─")
	})
}

// The marks stay when names are cut short to fit.
func TestLockMarkFits(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		c := mustCreateCollection(t, svc, "Home")
		long := strings.Repeat("Long name ", 12)
		v := mustSaveView(t, svc, todo.View{Name: long, Type: todo.ViewChecklist, Collection: c.ID})
		mustSaveCanvas(t, svc, todo.Canvas{Name: long, Root: todo.WidgetNode{ViewID: v.ID}})
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Other"})
		h := start(t, svc, 60, 20)
		h.lockCanvas(mustListCanvases(t, svc)[0].ID, true)
		h.lockView(v.ID, true)
		h.wantScreen("… \uf023  0 tasks ─")
		if got := h.footer(); !strings.Contains(got, "… \uf023") {
			t.Errorf("footer = %q, want the mark after the cut name", got)
		}
		h.press("ctrl+w", "s")
		h.wantModal("Canvases", "… \uf023")
	})
}

func TestGoldenLocked(t *testing.T) {
	golden(t, "locked", func(t *testing.T, svc todo.Service) {
		s := arrangeShared(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Work", Root: todo.WidgetNode{ViewID: s.workView.ID}})
		for _, c := range mustListCanvases(t, svc) {
			if err := svc.LockCanvas(t.Context(), c.ID, true); err != nil {
				t.Fatal(err)
			}
		}
		if err := svc.LockView(t.Context(), s.view.ID, true); err != nil {
			t.Fatal(err)
		}
	}, func(h *harness) { h.press("v") })
}
