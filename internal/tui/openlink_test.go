package tui_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// opener stands in for the browser: it keeps what it was asked to open.
type opener struct {
	opened []string
	err    error
}

func (o *opener) option() tui.Option {
	return tui.WithLinkOpener(func(_ context.Context, address string) error {
		o.opened = append(o.opened, address)
		return o.err
	})
}

// wantOpened fails the test unless want is all that was opened since it last
// asked.
func (o *opener) wantOpened(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(o.opened, want) {
		t.Errorf("opened %q, want %q", o.opened, want)
	}
	o.opened = nil
}

// linked is a task with a link in each place there is to look in. Site and
// Docs are Text columns made in that order, which the views show the other way
// around, with Site hidden. Kind is a Select column.
type linked struct {
	view             todo.View
	task             todo.Task
	site, docs, kind todo.Column
}

func arrangeLinked(t *testing.T, svc todo.Service, typ todo.ViewType) linked {
	t.Helper()
	c := mustCreateCollection(t, svc, "Work")
	l := linked{site: mustAddColumn(t, svc, c.ID, "Site", todo.TypeText), docs: mustAddColumn(t, svc, c.ID, "Docs", todo.TypeText)}
	l.kind = mustAddColumnWith(t, svc, todo.Column{CollectionID: c.ID, Name: "Kind", Type: todo.TypeSelect, Options: []todo.Option{{Label: "https://kind.example"}}})
	task, err := svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Read https://title.example.", Body: "Or https://body.example", Values: map[todo.ColumnID]todo.Value{
		l.site.ID: todo.Text("Home\nhttps://site.example"),
		l.docs.ID: todo.Text("(https://docs.example)"),
		l.kind.ID: todo.Select(l.kind.Options[0].ID),
	}}, todo.QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	l.task = task
	l.view = mustSaveView(t, svc, todo.View{Name: "Work", Type: typ, Collection: c.ID, Columns: []todo.ColumnEntry{
		{Column: l.docs.ID}, {Column: l.kind.ID}, {Column: l.site.ID, Hidden: true},
	}})
	mustSaveCanvas(t, svc, todo.Canvas{Name: "Main", Root: todo.WidgetNode{ViewID: l.view.ID}})
	return l
}

// linkPlaces are where a link can be opened, by the keys that go there.
var linkPlaces = []struct {
	name string
	view todo.ViewType
	open func(h *harness)
}{
	{"checklist", todo.ViewChecklist, func(*harness) {}},
	{"table", todo.ViewTable, func(*harness) {}},
	{"browser", todo.ViewChecklist, func(h *harness) { h.runEntry("browse tasks: work") }},
	{"task page", todo.ViewTable, func(h *harness) { h.runEntry("open task") }},
}

// The key opens the first link there is, looking in the title, the Text columns
// in the collection's order, hidden or not, and the body.
func TestOpenLinkLooksInOrder(t *testing.T) {
	for _, p := range linkPlaces {
		for _, k := range []keymap.Keymap{keymap.Standard(), keymap.Vim()} {
			t.Run(p.name+"/"+k.Name(), func(t *testing.T) {
				t.Parallel()
				test(t, func(t *testing.T) {
					svc := localtest.New(t)
					l := arrangeLinked(t, svc, p.view)
					var o opener
					h := start(t, svc, 120, 40, tui.WithKeymap(k), o.option())
					p.open(h)
					keys := []string{"x"}
					if k.LikeVim() {
						keys = []string{"g", "x"}
					}
					for _, step := range []struct {
						want  string
						after todo.TaskPatch // takes that link away
					}{
						{"https://title.example", todo.TaskPatch{Title: new("Read")}},
						{"https://site.example", todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{l.site.ID: todo.Text("")}}},
						{"https://docs.example", todo.TaskPatch{Set: map[todo.ColumnID]todo.Value{l.docs.ID: todo.Text("file:///etc/passwd")}}},
						{"https://body.example", todo.TaskPatch{Body: new("javascript:alert(1)")}},
					} {
						h.press(keys...)
						o.wantOpened(t, step.want)
						h.wantFooter("Opened " + step.want)
						if _, err := svc.UpdateTask(t.Context(), l.task.ID, step.after, todo.QueryOptions{}); err != nil {
							t.Fatal(err)
						}
						h.settle()
					}
					h.press(keys...)
					o.wantOpened(t)
					h.wantFooter("This task has no link")
					if h.clipboard != "" {
						t.Errorf("clipboard = %q", h.clipboard)
					}
				})
			})
		}
	}
}

// What the cursor is on comes first, whatever type its column is.
func TestOpenLinkUnderTheCursor(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLinked(t, svc, todo.ViewTable)
		var o opener
		h := start(t, svc, 120, 40, o.option())
		h.press("right", "x")
		o.wantOpened(t, "https://docs.example")
		h.press("right", "x")
		o.wantOpened(t, "https://kind.example")
		h.press("right", "x") // Done, a checkbox
		o.wantOpened(t, "https://title.example")

		h.press("o", "end", "x")
		o.wantOpened(t, "https://body.example")
		h.press("up", "x")
		o.wantOpened(t, "https://kind.example")
		h.press("esc")

		h.runEntry("open link")
		o.wantOpened(t, "https://title.example")
	})
}

// Without a browser, as over SSH, the address is copied instead.
func TestOpenLinkCopiesWithoutABrowser(t *testing.T) {
	for _, p := range linkPlaces {
		t.Run(p.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				svc := localtest.New(t)
				arrangeLinked(t, svc, p.view)
				h := start(t, svc, 120, 40)
				p.open(h)
				h.press("x")
				h.wantCopied("https://title.example", "No browser here, so copied https://title.example")
			})
		})
	}
}

func TestOpenLinkFails(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLinked(t, svc, todo.ViewChecklist)
		o := opener{err: errors.New("xdg-open: exit status 3")}
		h := start(t, svc, 120, 40, o.option())
		h.press("x")
		h.wantFooter("Couldn't open the link: xdg-open: exit status 3")
	})
}

// The app goes on while the opener runs, and a late success says nothing over
// what the footer says by then.
func TestOpenLinkDoesntWait(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLinked(t, svc, todo.ViewTable)
		done := make(chan struct{})
		h := start(t, svc, 120, 40, tui.WithLinkOpener(func(context.Context, string) error { <-done; return nil }))
		h.press("x")
		h.wantFooter("Opening https://title.example…")
		h.press("y")
		h.wantCopied("Read https://title.example.", "Copied Title")
		close(done)
		h.settle()
		h.wantFooter("Copied Title")
	})
}

// A link opens on this machine, so it does while the server can't be reached.
func TestOpenLinkWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		svc := localtest.New(t)
		arrangeLinked(t, svc, todo.ViewChecklist)
		var l opener
		o := startOnline(t, svc, 120, 40, l.option())
		o.drop(errUnreachable)
		o.press("x")
		l.wantOpened(t, "https://title.example")
		if !strings.Contains(o.footer(), "Opened https://title.example") {
			t.Errorf("footer = %q", o.footer())
		}
		o.restore()
	})
}
