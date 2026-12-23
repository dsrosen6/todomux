package tui_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

const (
	marker     = "disconnected, retrying"
	cantSave   = "can't save while disconnected"
	cantChange = "can't make changes while disconnected"
	cantOpen   = "can't open that while disconnected"
	notSaved   = "not saved: lost the connection"
	maybeSaved = "connection lost: may not have been saved"
	maybeAdded = "may not have been saved: check before retrying"
)

// online is an app on a server whose connection the test drops. The
// harness's svc is the server's own, which always answers.
type online struct {
	*harness
	r *remote
}

func startOnline(t *testing.T, svc todo.Service, w, h int, opts ...tui.Option) online {
	t.Helper()
	r := newRemote(svc)
	o := online{start(t, r, w, h, opts...), r}
	o.svc = svc
	return o
}

// drop loses the connection for err, and restore brings it back.
func (o online) drop(err error) {
	o.t.Helper()
	o.r.drop(err)
	o.settle()
}

func (o online) restore() {
	o.t.Helper()
	o.drop(nil)
	o.noScreen("disconnected")
}

// wantFooterHas fails the test unless the footer contains each of want.
func (o online) wantFooterHas(want ...string) {
	o.t.Helper()
	for _, w := range want {
		if !strings.Contains(o.footer(), w) {
			o.t.Errorf("footer = %q, want %q in it\n%s", o.footer(), w, o.screen())
		}
	}
}

func onlineChecklist(t *testing.T, titles ...string) (online, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeChecklist(t, svc, titles...)
	return startOnline(t, svc, 80, 24), v
}

func onlineTable(t *testing.T, rows ...tableRow) (online, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangeTable(t, svc, rows...)
	return startOnline(t, svc, 100, 24), v
}

func (o online) wantTasks(v todo.View, want ...string) {
	o.t.Helper()
	if got := strings.Join(tasks(o.t, o.svc, v), ", "); got != strings.Join(want, ", ") {
		o.t.Errorf("the server's tasks = %q, want %q", got, want)
	}
}

func TestGoldenDisconnected(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
	}{{"disconnected", errUnreachable}, {"refused", errToken}} {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s-%dx%d", c.name, size.w, size.h), func(t *testing.T) {
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					twoCanvases(t, svc)
					o := startOnline(t, svc, size.w, size.h)
					before := strings.Split(o.screen(), "\n")
					o.drop(c.err)
					after := strings.Split(o.screen(), "\n")
					for i := range size.h - 1 {
						if before[i] != after[i] {
							t.Errorf("line %d changed from %q to %q", i, before[i], after[i])
						}
					}
					tuitest.Golden(t, fmt.Sprintf("%s-%dx%d", c.name, size.w, size.h), o.m.View().Content)
				})
			})
		}
	}
}

// The footer says so for as long as it lasts, with or without something
// else to say, and no longer.
func TestDisconnectedShowsWhileItLasts(t *testing.T) {
	test(t, func(t *testing.T) {
		o, _ := onlineChecklist(t, "Milk", "Eggs")
		o.noScreen("disconnected")
		o.drop(errUnreachable)
		o.wantTabs("◆ Main")
		o.wantFooterHas(marker)
		o.press("down", "space")
		o.wantFooterHas(cantChange, marker)
		o.press("up")
		o.wantFooterHas(marker)
		o.press("space")
		o.restore()
		o.noScreen(cantChange)
		o.wantScreen("Milk", "Eggs")
	})
}

func TestRefusedSaysWhy(t *testing.T) {
	test(t, func(t *testing.T) {
		o, _ := onlineChecklist(t, "Milk")
		o.drop(errUnreachable)
		o.drop(errToken)
		o.noScreen(marker)
		o.wantFooterHas("the todomux server at http://nas.test refused the token")
		o.press("a")
		o.wantFooterHas("can't make changes until you connect again", "✕ disconnected")
		o.press("up")
		o.wantFooterHas("refused the token")
	})
}

func TestTitleTypedThroughOutage(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, "Milk", "Eggs")
		o.press("e")
		o.typeText(" and")
		o.drop(errUnreachable)
		o.typeText(" honey")
		o.press("enter")
		o.wantFooterHas(cantSave)
		o.wantScreen("Milk and honey")
		o.wantTasks(v, "Milk", "Eggs")
		o.restore()
		o.wantScreen("Milk and honey")
		o.press("enter")
		o.wantTasks(v, "Milk and honey", "Eggs")
	})
}

// A task that went during the outage keeps its row while its title is
// being typed.
func TestTitleTypedWhileTaskGoes(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, "Milk", "Eggs")
		o.press("e")
		o.typeText("shake")
		o.drop(errUnreachable)
		if err := o.svc.DeleteTask(t.Context(), taskTitled(t, o.svc, v, "Milk").ID); err != nil {
			t.Fatal(err)
		}
		o.restore()
		o.wantScreen("Milkshake")
		o.press("esc")
		o.noScreen("Milk")
		o.wantScreen("Eggs")
	})
}

func TestSaveLostUnderATitle(t *testing.T) {
	for _, c := range []struct {
		name string
		cut  cut
		says string
	}{{"not sent", cutBefore, notSaved}, {"unknown, not made", cutUnsaved, maybeSaved}, {"unknown, made", cutSaved, maybeSaved}} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				o, v := onlineChecklist(t, "Milk", "Eggs")
				o.press("e")
				o.typeText("shake")
				o.r.cutNext(c.cut)
				o.press("enter")
				o.wantFooterHas(c.says, marker)
				o.wantScreen("Milkshake")
				o.typeText("s") // still open
				o.restore()
				o.wantScreen("Milkshakes")
				if c.cut != cutSaved {
					o.wantTasks(v, "Milk", "Eggs") // not tried again by itself
				}
				o.press("enter")
				o.wantTasks(v, "Milkshakes", "Eggs")
			})
		})
	}
}

func TestSaveLostUnderANewTask(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, "Milk")
		o.press("a")
		o.typeText("Eggs")
		o.r.cutNext(cutUnsaved)
		o.press("enter")
		o.wantFooterHas(maybeAdded)
		if n := strings.Count(o.screen(), "Eggs"); n != 1 {
			t.Errorf("Eggs shows %d times, want only the draft:\n%s", n, o.screen())
		}
		o.restore()
		o.press("enter", "esc")
		o.wantTasks(v, "Milk", "Eggs")
	})
}

// A task that was added after all shows above the draft, and the footer
// says which is which.
func TestNewTaskAddedAfterAll(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineChecklist(t, "Milk")
		o.press("a")
		o.typeText("Eggs")
		o.r.cutNext(cutSaved)
		o.press("enter")
		o.restore()
		o.wantFooterHas(`"Eggs" was added after all: cancel to drop this copy`)
		if n := strings.Count(o.screen(), "Eggs"); n < 2 {
			t.Errorf("want the task and the draft:\n%s", o.screen())
		}
		o.press("esc")
		o.wantTasks(v, "Milk", "Eggs")
	})
}

func TestTableCellThroughOutage(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineTable(t, tableRow{title: "Milk", store: "Aldi"})
		o.press("right", "right", "enter")
		o.typeText(" Nord")
		o.drop(errUnreachable)
		o.press("enter")
		o.wantFooterHas(cantSave)
		o.restore()
		o.wantScreen("Nord")
		o.wantRows(v, "Milk|[ ]|Aldi||[ ]")
		o.r.cutNext(cutUnsaved)
		o.press("enter")
		o.wantFooterHas(maybeSaved)
		o.wantScreen("Nord")
		o.restore()
		o.press("enter")
		o.wantRows(v, "Milk|[ ]|Aldi Nord||[ ]")
	})
}

func TestTableNewRowThroughOutage(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineTable(t, tableRow{title: "Milk"})
		o.press("a")
		o.typeText("Eggs")
		o.press("tab")
		o.typeText("Lidl")
		o.drop(errUnreachable)
		o.press("enter")
		o.wantFooterHas(cantSave)
		o.wantScreen("Eggs", "Lidl")
		o.restore()
		o.wantScreen("Eggs", "Lidl")
		o.r.cutNext(cutSaved)
		o.press("enter")
		o.wantFooterHas(maybeAdded)
		o.wantScreen("Eggs", "Lidl")
		o.restore()
		o.wantFooterHas("was added after all")
		o.press("esc")
		o.wantRows(v, "Milk|[ ]|||[ ]", "Eggs|[ ]|Lidl||[ ]")
	})
}

func onlinePage(t *testing.T) (online, todo.View) {
	t.Helper()
	svc := localtest.New(t)
	v := arrangePage(t, svc)
	o := startOnline(t, svc, 120, 40)
	o.press("o")
	return o, v
}

func (o online) body(v todo.View, title string) string {
	o.t.Helper()
	return taskTitled(o.t, o.svc, v, title).Body
}

func TestBodyThroughOutage(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlinePage(t)
		was := o.body(v, "Report")
		o.press("end", "enter")
		o.typeText(" More")
		o.drop(errUnreachable)
		o.press("ctrl+s")
		o.wantFooterHas(cantSave)
		o.press("esc")
		o.wantFooterHas(cantSave)
		o.typeText(" still")
		o.wantPageText("More still")
		o.restore()
		o.wantPageText("More still")
		o.press("ctrl+s")
		if got := o.body(v, "Report"); got != was+" More still" {
			t.Errorf("body = %q", got)
		}
		// One nothing was typed in closes.
		o.drop(errUnreachable)
		o.press("esc")
		o.noScreen("Work · task")
	})
}

// A page closed before its save failed opens again with the text.
func TestBodyLostAfterThePageCloses(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlinePage(t)
		was := o.body(v, "Report")
		o.press("end", "enter")
		o.typeText(" More")
		o.r.cutNext(cutUnsaved)
		o.handle(tuitest.Key(t, "esc"))
		o.handle(tuitest.Key(t, "esc"))
		o.settle()
		o.wantFooterHas(maybeSaved)
		o.wantPageText("More")
		o.restore()
		o.press("ctrl+s", "esc")
		if got := o.body(v, "Report"); got != was+" More" {
			t.Errorf("body = %q", got)
		}
	})
}

func TestPageOfATaskThatWentDuringAnOutage(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlinePage(t)
		o.press("end", "enter")
		o.typeText(" More")
		o.drop(errUnreachable)
		if err := o.svc.DeleteTask(t.Context(), taskTitled(t, o.svc, v, "Report").ID); err != nil {
			t.Fatal(err)
		}
		o.restore()
		o.wantPageText("More")
		o.wantFooterHas("this task was deleted elsewhere")
		o.press("esc")
		o.noScreen("Work · task")
	})
}

// Every way to start a change is refused with the reason, nothing opens,
// and the server's data stays as it was.
func TestChangesRefusedWhileDisconnected(t *testing.T) {
	for _, c := range []struct {
		name string
		open []string // pressed before the connection goes
		keys []string
		says string
	}{
		{"check", nil, []string{"space"}, cantChange},
		{"add", nil, []string{"a"}, cantChange},
		{"edit", nil, []string{"e"}, cantChange},
		{"delete", nil, []string{"d"}, cantChange},
		{"confirm", []string{"ctrl+w", "x"}, []string{"y"}, cantChange},
		{"undo", []string{"d"}, []string{"u"}, cantChange},
		{"trash", []string{"M", "end"}, []string{"enter"}, cantOpen},
		{"restore", []string{"d", "M", "end", "enter"}, []string{"enter"}, cantChange},
		{"delete for good", []string{"d", "M", "end", "enter"}, []string{"d"}, cantChange},
		{"empty trash", []string{"d", "M", "end", "enter", "E"}, []string{"y"}, cantChange},
		{"split", nil, []string{"ctrl+w", "|"}, cantChange},
		{"close widget", nil, []string{"ctrl+w", "x"}, cantChange},
		{"new canvas", nil, []string{"ctrl+w", "c"}, cantChange},
		{"task page", nil, []string{"o"}, cantOpen},
		{"view settings", nil, []string{"v"}, cantOpen},
		{"collection settings", nil, []string{"C"}, cantOpen},
		{"manager", nil, []string{"M"}, cantOpen},
		{"view type", []string{"v"}, []string{"space"}, cantChange},
		{"view name", []string{"v", "down", "enter", "x"}, []string{"enter"}, cantSave},
		{"collection name", []string{"C", "enter", "x"}, []string{"enter"}, cantSave},
		{"task page field", []string{"o"}, []string{"enter"}, cantChange},
		{"task page title", []string{"o", "enter", "x"}, []string{"enter"}, cantSave},
		{"new collection", []string{"M", "end", "up", "enter", "x"}, []string{"enter"}, cantSave},
		{"manager rename", []string{"M"}, []string{"r"}, cantChange},
		{"task page delete", []string{"o"}, []string{"d"}, cantChange},
		{"manager add", []string{"M"}, []string{"a"}, cantChange},
		{"picker add", []string{"ctrl+w", "s"}, []string{"a"}, cantChange},
		{"picker new canvas", []string{"ctrl+w", "s", "end"}, []string{"enter"}, cantOpen},
		{"picker rename", []string{"ctrl+w", "s"}, []string{"r"}, cantChange},
		{"picker new name", []string{"ctrl+w", "s", "a", "x"}, []string{"enter"}, cantSave},
		{"picker move", []string{"ctrl+w", "s"}, []string{"shift+down"}, cantChange},
		{"move canvas", nil, []string{"ctrl+w", "]"}, cantChange},
		{"canvas name", []string{"ctrl+w", "c", "x"}, []string{"enter"}, cantSave},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeManaged(t, svc)
				o := startOnline(t, svc, 120, 40)
				o.press(c.open...)
				server := dump(t, svc)
				o.drop(errUnreachable)
				before := strings.Split(o.screen(), "\n")
				o.press(c.keys...)
				o.wantFooterHas(c.says, marker)
				for i, l := range strings.Split(o.screen(), "\n")[:39] {
					if l != before[i] {
						t.Errorf("line %d changed from %q to %q", i, before[i], l)
					}
				}
				if got := dump(t, svc); got != server {
					t.Errorf("the server's data changed from\n%s\nto\n%s", server, got)
				}
				o.restore()
			})
		})
	}
}

func TestTableChangesRefusedWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		o, v := onlineTable(t, tableRow{title: "Milk", store: "Aldi"})
		o.drop(errUnreachable)
		before := strings.Split(o.screen(), "\n")
		for _, key := range []string{"a", "enter", "space", ">", "<", "m", "d"} {
			o.press(key)
			o.wantFooterHas("while disconnected")
			if got := strings.Split(o.screen(), "\n"); strings.Join(got[:23], "\n") != strings.Join(before[:23], "\n") {
				t.Errorf("%s changed the screen:\n%s", key, o.screen())
			}
		}
		o.wantRows(v, "Milk|[ ]|Aldi||[ ]")
	})
}

// What was shown before its save was lost goes back.
func TestShownChangesGoBack(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		o := startOnline(t, svc, 80, 24)
		// Focus stays where closing the widget moved it: it isn't saved.
		body := func() string {
			return strings.ReplaceAll(strings.Join(strings.Split(o.screen(), "\n")[:23], "\n"), "›", " ")
		}
		before := body()
		o.r.cutNext(cutBefore)
		o.press("ctrl+w", "x", "y")
		o.wantFooterHas(notSaved)
		if got := body(); got != before {
			t.Errorf("the closed widget isn't back:\n%s", got)
		}
		o.restore()
		if got := body(); got != before {
			t.Errorf("after reconnecting:\n%s", got)
		}
		// Moving the focus and zooming save nothing.
		o.drop(errUnreachable)
		o.press("tab", "z")
		o.noScreen("Task A")
		o.press("z")
		o.wantScreen("Task A")
	})
}

func TestDividerDragRefusedWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		v := arrangeThreeViews(t, svc)
		mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: v.threeWidgets()})
		o := startOnline(t, svc, 80, 24)
		o.drop(errUnreachable)
		before := strings.Split(o.screen(), "\n")[:23]
		o.click(40, 5)
		o.wantFooterHas(cantChange)
		o.drag(50, 5)
		o.release(50, 5)
		if got := strings.Split(o.screen(), "\n")[:23]; strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Errorf("the divider moved:\n%s", o.screen())
		}
	})
}

func TestViewSettingsChangeLost(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		s := arrangeShared(t, svc)
		o := startOnline(t, svc, 120, 40)
		o.press("v")
		o.r.cutNext(cutBefore)
		o.press("space")
		o.wantFooterHas(notSaved)
		o.wantScreen("● Checklist")
		o.restore()
		o.press("down", "enter")
		o.typeText(" list")
		o.r.cutNext(cutBefore)
		o.press("enter")
		o.wantFooterHas(notSaved)
		o.typeText("s")
		o.restore()
		o.press("enter")
		if got := o.view(s.view.ID).Name; got != "Groceries lists" {
			t.Errorf("view name = %q", got)
		}
	})
}

func TestBodyDefaultLost(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeStocked(t, svc)
		o := startOnline(t, svc, 120, 40)
		o.press("C", "end", "enter")
		o.typeText("Why")
		o.r.cutNext(cutBefore)
		o.press("ctrl+s")
		o.wantFooterHas(notSaved)
		o.typeText("?")
		o.restore()
		o.press("ctrl+s")
		cs, err := svc.ListCollections(t.Context())
		if err != nil || cs[0].BodyDefault != "Why?" {
			t.Errorf("collections = %+v, %v", cs, err)
		}
	})
}

// Neither switching canvas nor deleting one ends the app or leaves it
// without a canvas.
func TestCanvasesThroughOutage(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		o := startOnline(t, svc, 80, 24)
		o.r.cutNext(cutBefore)
		o.press("ctrl+w", "s", "d")
		o.wantFooterHas(notSaved)
		o.wantScreen("Task A", "Task B")
		o.press("esc", "]")
		o.wantFooterHas(cantOpen)
		o.wantScreen("Task B")
		o.restore()
		o.press("]")
		o.noScreen("Task B")
		if o.quit {
			t.Error("the app ended")
		}
		if got := len(canvasNames(t, svc)); got != 2 {
			t.Errorf("%d canvases, want 2", got)
		}
	})
}

func TestRenamedCanvasLost(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		twoCanvases(t, svc)
		o := startOnline(t, svc, 80, 24)
		o.press("ctrl+w", "r")
		o.typeText(" two")
		o.r.cutNext(cutBefore)
		o.press("enter")
		o.wantFooterHas(notSaved)
		o.wantTabs("◆ Main  Work")
		o.wantScreen("Main two")
		o.restore()
		o.press("enter")
		o.wantTabs("◆ Main two  Work")
	})
}

// A canvas whose move couldn't be saved goes back to its place.
func TestMovedCanvasLost(t *testing.T) {
	for _, c := range []cut{cutBefore, cutUnsaved, cutSaved} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			twoCanvases(t, svc)
			o := startOnline(t, svc, 80, 24)
			o.r.cutNext(c)
			o.press("ctrl+w", "]")
			o.wantTabs("◆ Main  Work")
			o.restore()
			want := "◆ Main  Work"
			if c == cutSaved {
				want = "Work  ◆ Main"
			}
			o.wantTabs(want)
		})
	}
}

// A name typed in the canvas picker stays open when it couldn't be saved for
// want of the server.
func TestPickerNamesLost(t *testing.T) {
	for _, keys := range [][]string{{"down", "r"}, {"a"}} {
		test(t, func(t *testing.T) {
			svc := localtest.New(t)
			twoCanvases(t, svc)
			o := startOnline(t, svc, 80, 24)
			o.press("ctrl+w", "s")
			o.press(keys...)
			o.press("ctrl+w")
			o.typeText("Home")
			o.r.cutNext(cutBefore)
			o.press("enter")
			o.wantFooterHas(notSaved)
			o.wantScreen("─ Canvases ", "Home")
			o.restore()
			o.press("enter")
			if got := canvasNames(t, svc); !slices.Contains(got, "Home") {
				t.Errorf("%v: canvases = %v, want Home", keys, got)
			}
		})
	}
}

func TestLaunchWhileItDrops(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeChecklist(t, svc, "Milk")
		r := newRemote(svc)
		r.err = errUnreachable
		o := online{start(t, r, 80, 24), r}
		o.wantFooterHas(marker)
		o.press("a", "down")
		o.restore()
		o.wantScreen("Milk")
		if o.quit {
			t.Error("the app ended")
		}
	})
}

func TestSettingsWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeHours(t, svc, hoursLeft, nil)
		f := newFakeSettings()
		o := startOnline(t, svc, 80, 24, tui.WithSettings(f))
		o.drop(errUnreachable)
		o.noScreen("7.5 h")
		o.openSettings(f, "number_style")
		o.press("enter", "esc")
		o.wantScreen("7.5 h")
		o.wantFooterHas(marker)
		o.restore()
		o.wantScreen("7.5 h")
	})
}

func TestSearchAndPasteWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		o, _ := onlineChecklist(t, "Milk", "Eggs")
		o.press("e")
		o.drop(errUnreachable)
		o.send(tea.PasteMsg{Content: "shake"})
		o.wantScreen("Milkshake")
		o.press("esc", "/")
		o.typeText("egg")
		o.press("enter")
		o.wantScreen("Eggs")
		o.noScreen("Milk")
	})
}

// dump describes everything the service stores.
func dump(t *testing.T, svc todo.Service) string {
	t.Helper()
	var b strings.Builder
	canvases := mustListCanvases(t, svc)
	views, err := svc.ListViews(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	cs, err := svc.ListCollections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	write := func(v any) { b.WriteString(strings.TrimSpace(fmt.Sprint(v)) + "\n") }
	write(canvases)
	write(views)
	for _, c := range cs {
		write(c)
		r, err := svc.QueryCollection(t.Context(), c.ID, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		write(r.Tasks)
		write(r.Columns)
	}
	return b.String()
}
