package tui_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// secret is in every connection code here, and must never be on screen.
const secret = "hunter2"

// fakeConnections stands in for the command line's: servers are reached by
// their codes, and the config file is in memory.
type fakeConnections struct {
	t     *testing.T
	local todo.Service
	// servers are by name, whose code is codeOf(name).
	servers map[string]*fakeServer

	mu   sync.Mutex
	src  tui.Source
	code string // the config file's
	// open are the services not released yet, the one in use last, and
	// released counts how often each was.
	open     []todo.Service
	released map[todo.Service]int
	// fail is the error of the next attempt, and delay how long each
	// takes.
	fail  error
	delay time.Duration
}

type fakeServer struct {
	svc todo.Service
	// address is in its code, and at is where it answers.
	address, at string
}

// explained is an error as the command line words it.
type explained struct {
	problem, advice string
	atAddress       bool
}

func (e explained) Error() string   { return "in one line: " + e.problem }
func (e explained) Problem() string { return e.problem }
func (e explained) Advice() string  { return e.advice }
func (e explained) AtAddress() bool { return e.atAddress }

func codeOf(name string) string { return "todomux_" + name + "_" + secret + "_end" }

func newFakeConnections(t *testing.T, local todo.Service) *fakeConnections {
	return &fakeConnections{
		t: t, local: local, src: tui.Source{Service: local}, open: []todo.Service{local},
		servers: map[string]*fakeServer{}, released: map[todo.Service]int{},
	}
}

func (c *fakeConnections) serve(name, address string, svc todo.Service) {
	c.servers[name] = &fakeServer{svc: svc, address: address, at: address}
}

// connected makes the server called name the one in use.
func (c *fakeConnections) connected(name string) {
	s := c.servers[name]
	c.code, c.open = codeOf(name)+"@"+s.address, []todo.Service{s.svc}
	c.src = tui.Source{Service: s.svc, Server: name, Address: s.address}
}

func (c *fakeConnections) Current() tui.Source {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.src
}

func (c *fakeConnections) Read(code string) (string, error) {
	for name, s := range c.servers {
		if strings.TrimSpace(code) == codeOf(name) {
			return s.address, nil
		}
	}
	return "", explained{"That isn't a whole connection code.", "Copy all of it.", false}
}

func (c *fakeConnections) wait(ctx context.Context) error {
	c.mu.Lock()
	fail := c.fail
	c.fail = nil
	c.mu.Unlock()
	select {
	case <-time.After(c.delay):
		return fail
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *fakeConnections) use(src tui.Source, code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.src, c.code = src, code
	c.open = append(c.open, src.Service)
}

func (c *fakeConnections) Connect(ctx context.Context, code, address string) error {
	if err := c.wait(ctx); err != nil {
		return err
	}
	if code == "" {
		code, _, _ = strings.Cut(c.code, "@")
	}
	for name, s := range c.servers {
		if strings.TrimSpace(code) != codeOf(name) {
			continue
		}
		if address != s.at {
			return explained{"No answer from " + address + ".", "Is this machine on the same network or VPN as the server?", true}
		}
		c.use(tui.Source{Service: s.svc, Server: name, Address: address}, codeOf(name)+"@"+address)
		return nil
	}
	return errors.New("no such server")
}

func (c *fakeConnections) Retry(ctx context.Context) error {
	return c.Connect(ctx, "", c.Current().Address)
}

func (c *fakeConnections) Disconnect(ctx context.Context) error {
	if err := c.wait(ctx); err != nil {
		return err
	}
	c.use(tui.Source{Service: c.local}, "")
	return nil
}

func (c *fakeConnections) Release() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	last := len(c.open) - 1
	for _, svc := range c.open[:last] {
		if s, ok := svc.(interface{ busy() int }); ok && s.busy() > 0 {
			c.t.Error("a service was released while a change was being made")
		}
		c.released[svc]++
	}
	c.open = c.open[last:]
	return nil
}

// wantReleased fails the test unless svc was closed once, and nothing else.
func (c *fakeConnections) wantReleased(svcs ...todo.Service) {
	c.t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.released) != len(svcs) {
		c.t.Errorf("%d services were closed, want %d", len(c.released), len(svcs))
	}
	for _, svc := range svcs {
		if c.released[svc] != 1 {
			c.t.Errorf("a service was closed %d times, want once", c.released[svc])
		}
	}
}

// slow holds changes to tasks until they are let go.
type slow struct {
	todo.Service
	gate chan struct{}

	mu      sync.Mutex
	changes int
}

func (s *slow) busy() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changes
}

func (s *slow) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	add := func(n int) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.changes += n
	}
	add(1)
	defer add(-1)
	select {
	case <-s.gate:
		return s.Service.UpdateTask(ctx, id, p, opts)
	case <-ctx.Done():
		return todo.Task{}, fmt.Errorf("updating task: %w", ctx.Err())
	}
}

// machine is an app that can connect to servers, with Milk and Eggs of its
// own. The server nas has Report and Invoice.
type machine struct {
	*harness
	c          *fakeConnections
	local, nas todo.Service
	mine       todo.View
	theirs     todo.View
	r          *remote
}

// newMachine arranges the services without starting the app. wrap, if not
// nil, is what the app gets in place of the local service.
func newMachine(t *testing.T, wrap func(todo.Service) todo.Service) *machine {
	t.Helper()
	m := &machine{local: localtest.New(t), nas: localtest.New(t)}
	m.mine = arrangeChecklist(t, m.local, "Milk", "Eggs")
	m.theirs = arrangeChecklist(t, m.nas, "Report", "Invoice")
	m.r = newRemote(m.nas)
	var local todo.Service = m.local
	if wrap != nil {
		local = wrap(local)
	}
	m.c = newFakeConnections(t, local)
	m.c.serve("nas", "192.168.1.20:8636", m.r)
	return m
}

func (m *machine) start(t *testing.T, opts ...tui.Option) *machine {
	t.Helper()
	m.harness = start(t, m.c.Current().Service, 80, 24, append(opts, tui.WithConnections(m.c))...)
	return m
}

func startMachine(t *testing.T, opts ...tui.Option) *machine {
	t.Helper()
	return newMachine(t, nil).start(t, opts...)
}

// startConnected starts one that uses nas.
func startConnected(t *testing.T, opts ...tui.Option) *machine {
	t.Helper()
	m := newMachine(t, nil)
	m.c.connected("nas")
	return m.start(t, opts...)
}

// startBroken starts one whose configured server can't be used, for err.
func startBroken(t *testing.T, err error) *machine {
	t.Helper()
	m := newMachine(t, nil)
	m.c.connected("nas")
	m.c.src.Service, m.c.open = nil, nil
	return m.start(t, tui.WithProblem(err))
}

func (h *harness) paste(s string) {
	h.t.Helper()
	h.send(tea.PasteMsg{Content: s})
}

// open opens the dialog from the command palette.
func (m *machine) open() {
	m.t.Helper()
	m.press(":")
	m.typeText("server")
	m.press("enter")
}

func (m *machine) wantNoSecret() {
	m.t.Helper()
	m.noScreen(secret, "_end")
}

func (m *machine) wantCode(want string) {
	m.t.Helper()
	m.c.mu.Lock()
	defer m.c.mu.Unlock()
	if m.c.code != want {
		m.t.Errorf("the config file's code = %q, want %q", m.c.code, want)
	}
}

const (
	connectTitle = "Connect to a server"
	serverTitle  = "Server connection"
	nasCode      = "todomux_nas_hunter2_end"
	nasAddress   = "192.168.1.20:8636"
)

func TestConnect(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startMachine(t)
		m.press(":")
		m.typeText("connect")
		m.wantScreen("› Connect to a server")
		m.press("enter")
		m.wantModal(connectTitle, "Paste the connection code from your server.")
		m.noScreen("Address")
		m.wantFooter("enter connect · esc cancel")

		m.paste("\n" + nasCode + "\n")
		m.wantModal(connectTitle, "todomux_•••••••••••••••• ✓", "Address "+nasAddress)
		m.wantFooter("enter connect · down address · esc cancel")
		m.wantNoSecret()

		m.c.delay = time.Second
		m.press("enter")
		m.wantScreen(connectTitle, "⠋ Connecting")
		m.wait(100 * time.Millisecond)
		m.wantScreen(connectTitle, "⠙ Connecting")
		m.wait(time.Second)
		m.noScreen(connectTitle, "Milk", "Eggs")
		m.wantScreen("Report", "Invoice")
		m.wantFooter("Connected to nas")
		m.wantCode(nasCode + "@" + nasAddress)
		m.c.wantReleased(m.c.local)

		// It is live, and its own.
		if _, err := m.nas.CreateTask(t.Context(), todo.Task{CollectionID: m.theirs.Collection, Title: "Call"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		m.settle()
		m.wantScreen("Call")
		m.press("space")
		if got := tasks(t, m.nas, m.theirs); got[0] != "x Report" {
			t.Errorf("the server's tasks = %v, want Report ticked", got)
		}
		m.noScreen("Connected to nas")
		if got := tasks(t, m.local, m.mine); !slices.Equal(got, []string{"Milk", "Eggs"}) {
			t.Errorf("this machine's tasks = %v, want them left alone", got)
		}
		// A lost connection shows, and takes back the good news.
		m.r.drop(errUnreachable)
		m.settle()
		m.wantScreen(marker)
	})
}

// A code typed by hand, or pasted in part, is as secret as a whole one.
func TestConnectHidesTheCode(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startMachine(t)
		m.open()
		m.press("enter") // nothing to connect with
		m.wantModal(connectTitle, "Paste the connection code")
		m.paste(nasCode[:20])
		m.wantModal(connectTitle, strings.Repeat("•", 20))
		m.noScreen("Address", "✓", "todomux_")
		m.press("down") // there is no address to go to
		m.press("enter")
		m.wantModal(connectTitle, "That isn't a whole connection code. Copy all of it.")
		m.typeText("end") // the rest of it
		m.wantModal(connectTitle, "todomux_•••••••••••••••• ✓", nasAddress)
		m.wantNoSecret()
		m.press("backspace")
		m.wantModal(connectTitle, "Paste the connection code")
		m.noScreen("•", "Address")
		m.press("esc")
		m.noScreen(connectTitle)
		m.wantScreen("Milk")
		m.wantCode("")
	})
}

// Whatever goes wrong, the dialog stays as it was filled in, and so do the
// tasks and the config file.
func TestConnectFails(t *testing.T) {
	for _, err := range []error{
		explained{"A different server answered at 192.168.1.20:8636, so nothing was sent to it.", "Get a new code from it.", true},
		explained{"nas refused the token in the code.", "Get a new code with todomux serve code.", false},
		explained{"Update todomux on the server.", "", false},
		explained{"The change can't be saved: read-only file system.", "Nothing was changed.", false},
		errors.New("something else"),
	} {
		t.Run(err.Error(), func(t *testing.T) {
			test(t, func(t *testing.T) {
				m := startMachine(t)
				m.open()
				m.paste(nasCode)
				m.c.fail = err
				m.press("enter")
				if e, ok := err.(explained); ok {
					m.wantModal(connectTitle, e.problem, e.advice)
				} else {
					m.wantModal(connectTitle, "Something else")
				}
				m.wantModal(connectTitle, "✓ Address "+nasAddress)
				m.wantCode("")
				m.c.wantReleased()
				m.wantNoSecret()
				m.press("enter") // again, and it works
				m.wantScreen("Report", "Connected to nas")
			})
		})
	}
}

// When nothing answers, the cursor goes to the address, to put it right.
func TestConnectAtAnotherAddress(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startMachine(t)
		m.c.servers["nas"].at = "10.0.0.9:8636"
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantModal(connectTitle, "No answer from "+nasAddress+".", "Is this machine on the same network")
		m.wantFooter("enter connect · up code · esc cancel")
		m.press("ctrl+w")
		m.paste("10.0.0.9:8636")
		m.noScreen("No answer")
		m.press("enter")
		m.wantScreen("Report", "Connected to nas")
		m.wantCode(nasCode + "@10.0.0.9:8636")
	})
}

func TestServerConnectionChangesAddress(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.serve("nas", "192.168.1.20:8636, 100.64.0.2:8636", m.r)
		m.c.connected("nas")
		m.start(t)
		was := m.c.Current().Service
		next := newRemote(m.nas)
		m.c.servers["nas"].svc, m.c.servers["nas"].at = next, "10.0.0.9:8636"

		m.press(":")
		m.typeText("server")
		m.wantScreen("› Server connection", "nas")
		m.press("enter")
		m.wantModal(serverTitle, "● Connected to nas 192.168.1.20:8636, 100.64.0.2:8636", "› Change the addresses", "Connect to another server", "Disconnect, and use the tasks on this machine")
		m.wantFooter("enter select · esc close · ? help")
		m.press("enter")
		m.wantModal(connectTitle, "todomux_•••••••••••••••• ✓", "Addresses 192.168.1.20:8636, 100.64.0.2:8636", "todomux uses whichever answers")
		m.press("esc") // back to the menu
		m.wantScreen("› Change the addresses")
		m.press("enter", "ctrl+w", "ctrl+w")
		m.typeText("10.0.0.9:8636")
		m.press("enter")
		m.wantScreen("Report", "Connected to nas")
		m.wantCode(nasCode + "@10.0.0.9:8636")
		m.c.wantReleased(was)

		// The connection before can do what it likes.
		m.r.drop(errUnreachable)
		m.settle()
		m.noScreen("disconnected")
		m.wantScreen("Connected to nas")
		next.drop(errUnreachable)
		m.settle()
		m.wantScreen(marker)
		m.noScreen("Connected to nas")
	})
}

func TestSwitchServers(t *testing.T) {
	test(t, func(t *testing.T) {
		var r remembered
		m := newMachine(t, nil)
		other := localtest.New(t)
		v := arrangeChecklist(t, other, "Paint")
		mustSaveCanvas(t, other, todo.Canvas{Name: "House", Root: todo.WidgetNode{ViewID: v.ID}})
		mustSaveCanvas(t, m.nas, todo.Canvas{Name: "house", Root: todo.WidgetNode{ViewID: m.theirs.ID}})
		mustSaveCanvas(t, m.nas, todo.Canvas{Name: "Office", Root: todo.WidgetNode{ViewID: m.theirs.ID}})
		m.c.serve("attic", "10.0.0.2:8636", newRemote(other))
		m.c.connected("nas")
		m.start(t, r.option(), tui.WithCanvas("house"))
		m.wantTabs("Main  ◆ house  Office")

		m.open()
		m.press("down", "enter")
		m.wantModal(connectTitle, "Paste the connection code")
		m.paste(codeOf("attic"))
		m.press("enter")
		m.wantScreen("Paint", "Connected to attic")
		m.noScreen("Report", "Office")
		m.c.wantReleased(m.r)
		// The canvas with the same name opens, and else the first.
		m.press("x") // clears the footer
		m.wantTabs("Main  ◆ House")
		if r.last() != "House" {
			t.Errorf("remembered canvas %q, want House", r.last())
		}
		m.open()
		m.press("up", "up", "down", "down", "enter")
		m.wantFooter("Using the tasks on this machine")
		m.wantTabs("◆ Main")
		m.wantScreen("Milk")
		if r.last() != "Main" {
			t.Errorf("remembered canvas %q, want Main", r.last())
		}
	})
}

func TestDisconnect(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startConnected(t)
		m.open()
		m.press("end")
		m.c.fail = explained{"The tasks on this machine can't be opened: it is locked.", "Nothing was changed.", false}
		m.press("enter")
		m.wantModal(serverTitle, "can't be opened: it is locked.", "● Connected to nas", "› Disconnect, and")
		m.wantCode(nasCode + "@" + nasAddress)
		m.c.wantReleased()
		m.press("enter")
		m.wantScreen("Milk", "Eggs")
		m.noScreen("Report", serverTitle)
		m.wantFooter("Using the tasks on this machine")
		m.wantCode("")
		m.c.wantReleased(m.r)
		m.press(":")
		m.typeText("connect")
		m.wantScreen("› Connect to a server")
	})
}

// A server that refused the app isn't tried again by itself, so the dialog
// says why and offers to, once whatever was wrong is put right.
func TestServerConnectionWhenRefused(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startConnected(t)
		m.r.drop(errToken)
		m.settle()
		m.press("a")
		m.wantScreen("can't make changes until you connect again")
		m.press("ctrl+w", "S")
		m.wantModal(serverTitle, "✕ Disconnected from nas", "The todomux server at http://nas.test refused the token",
			"› Try again", "Change the address", "Connect to another server")
		m.r.drop(nil)
		m.press("enter")
		m.wantScreen("Report")
		m.noScreen(serverTitle, "disconnected")
	})
}

// The connection can be changed while it is down, which is when an address
// may need it.
func TestServerConnectionWhileDisconnected(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startConnected(t)
		m.r.drop(errUnreachable)
		m.settle()
		m.press("ctrl+w", "S")
		m.wantModal(serverTitle, "● Disconnected from nas, retrying")
		m.press("end", "enter")
		m.wantScreen("Milk")
		m.noScreen("disconnected")
		m.press("space")
		if got := tasks(t, m.local, m.mine); got[0] != "x Milk" {
			t.Errorf("this machine's tasks = %v, want Milk ticked", got)
		}
	})
}

// A change still being saved is waited for, and only then does the old
// service close.
func TestConnectWaitsForChanges(t *testing.T) {
	test(t, func(t *testing.T) {
		var s *slow
		m := newMachine(t, func(svc todo.Service) todo.Service {
			s = &slow{Service: svc, gate: make(chan struct{})}
			return s
		}).start(t)
		m.press("space")
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen(connectTitle, "Connecting")
		m.c.wantReleased()
		m.press("esc", "a", "x") // nothing new starts meanwhile
		m.paste("x")
		m.wait(time.Second)
		m.wantScreen(connectTitle, "Connecting")
		close(s.gate)
		m.settle()
		m.wantScreen("Report")
		m.wantFooter("Connected to nas")
		if got := tasks(t, m.local, m.mine); got[0] != "x Milk" {
			t.Errorf("this machine's tasks = %v, want Milk ticked", got)
		}
		m.c.wantReleased(m.c.local)
	})
}

// One that takes too long is given up, and the footer says what that means.
func TestConnectGivesUpOnAChange(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, func(svc todo.Service) todo.Service {
			return &slow{Service: svc, gate: make(chan struct{})}
		}).start(t)
		m.press("space")
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wait(4 * time.Second)
		m.c.wantReleased()
		m.wait(2 * time.Second)
		m.wantScreen("Report", "A change may not have been saved; now connected to nas")
		m.c.wantReleased(m.c.local)
	})
}

// The same from a server, where a read that was given up is no news.
func TestLeavingAServerThatHangs(t *testing.T) {
	for _, change := range []bool{true, false} {
		t.Run(fmt.Sprint("changing ", change), func(t *testing.T) {
			test(t, func(t *testing.T) {
				m := newMachine(t, nil)
				h := &hanging{Service: m.nas}
				r := newRemote(h)
				m.c.serve("nas", nasAddress, r)
				m.c.connected("nas")
				m.start(t)
				h.hang = true
				if change {
					m.press("space")
				} else if _, err := m.nas.CreateTask(t.Context(), todo.Task{CollectionID: m.theirs.Collection, Title: "Call"}, todo.QueryOptions{}); err != nil {
					t.Fatal(err)
				}
				m.settle()
				m.open()
				m.press("end", "enter")
				m.wantScreen(serverTitle, "Opening the tasks on this machine")
				m.wait(6 * time.Second)
				m.wantScreen("Milk")
				if change {
					m.wantFooter("may not have been saved; now using the tasks on this machine")
				} else {
					m.wantFooter("Using the tasks on this machine")
				}
				m.c.wantReleased(r)
			})
		})
	}
}

// hanging is a server that takes requests, and once hang is set never
// answers those about tasks.
type hanging struct {
	todo.Service
	hang bool
}

func (h *hanging) UpdateTask(ctx context.Context, id todo.TaskID, p todo.TaskPatch, opts todo.QueryOptions) (todo.Task, error) {
	if h.hang {
		<-ctx.Done()
		return todo.Task{}, ctx.Err()
	}
	return h.Service.UpdateTask(ctx, id, p, opts)
}

func (h *hanging) QueryView(ctx context.Context, id todo.ViewID, opts todo.QueryOptions) (todo.ViewResult, error) {
	if h.hang {
		<-ctx.Done()
		return todo.ViewResult{}, ctx.Err()
	}
	return h.Service.QueryView(ctx, id, opts)
}

// esc stops an attempt. If it had succeeded by then, that stands, as the
// config file says so.
func TestConnectCancelled(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startMachine(t)
		m.c.delay = time.Second
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantFooter("esc cancel")
		m.press("esc")
		m.noScreen(connectTitle)
		m.wait(2 * time.Second)
		m.wantScreen("Milk")
		m.wantCode("")
		m.c.wantReleased()
		m.press("space")
		m.wantScreen("[x] Milk")
	})
}

// Results and events of the old source that are still on their way mean
// nothing to the new one.
func TestLateResultsAreIgnored(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startMachine(t)
		// What a command started now gives, kept back until later.
		_, cmd := m.m.Update(tuitest.Key(t, "space"))
		late := cmd()
		// The app waits for it, until it gives up and it comes no more.
		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen(connectTitle, "Connecting")
		m.send(late)
		m.wantScreen("Report")
		before := m.screen()
		m.send(late)
		if _, err := m.local.CreateTask(t.Context(), todo.Task{CollectionID: m.mine.Collection, Title: "Bread"}, todo.QueryOptions{}); err != nil {
			t.Fatal(err)
		}
		m.wait(2 * time.Second)
		if m.screen() != before {
			t.Errorf("the screen changed to\n%s\nfrom\n%s", m.screen(), before)
		}
	})
}

func TestSourceSetFromOutside(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.connected("nas")
		m.c.src.SetBy = "TODOMUX_SERVER"
		m.start(t)
		m.open()
		m.wantModal(serverTitle, "● Connected to nas", "The server is set by TODOMUX_SERVER, so it can't be changed here.")
		m.noScreen("Change the address", "Disconnect")
		m.press("enter", "down")
		m.wantFooter("esc close · ? help")
		m.press("esc")
		m.noScreen(serverTitle)
	})
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.src.SetBy = "--db"
		m.start(t)
		m.open()
		m.wantModal(connectTitle, "Using the tasks on this machine. --db chooses them.")
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen("--db chooses them")
		m.wantCode("")
	})
}

var errNoAnswer = explained{"No answer from " + nasAddress + ".", "Is this machine on the same network or VPN as the server?", true}

func TestLaunchWithoutItsServer(t *testing.T) {
	ways := []struct {
		name string
		do   func(m *machine)
		want string
		code string
	}{
		{"try again", func(m *machine) {
			m.c.fail = errNoAnswer
			m.press("enter")
			m.wantModal(serverTitle, "✕ Not connected to nas No answer from", "› Try again")
			m.press("enter")
		}, "Report", nasCode + "@" + nasAddress},
		{"another address", func(m *machine) {
			m.c.servers["nas"].at = "10.0.0.9:8636"
			m.press("down", "enter", "ctrl+w")
			m.typeText("10.0.0.9:8636")
			m.press("enter")
		}, "Report", nasCode + "@10.0.0.9:8636"},
		{"another code", func(m *machine) {
			m.press("down", "down", "enter")
			m.wantFooter("enter connect · esc back")
			m.paste(nasCode)
			m.press("enter")
		}, "Report", nasCode + "@" + nasAddress},
		{"this machine's tasks", func(m *machine) {
			m.press("end", "enter")
		}, "Milk", ""},
	}
	for _, w := range ways {
		t.Run(w.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				m := startBroken(t, errNoAnswer)
				m.wantModal(serverTitle, "✕ Not connected to nas", errNoAnswer.problem, errNoAnswer.advice,
					"› Try again", "Change the address", "Connect with another code", "Use the tasks on this machine, and remove the code")
				m.wantFooter("enter select · q quit · ? help")
				m.press("esc") // there is nothing to go back to
				m.wantScreen(serverTitle)
				w.do(m)
				m.wantScreen(w.want)
				m.noScreen(serverTitle, connectTitle)
				m.wantCode(w.code)
				m.press("esc", "q")
				if !m.quit || m.m.Err() != nil {
					t.Errorf("quit = %v with error %v, want a plain quit", m.quit, m.m.Err())
				}
			})
		})
	}
}

func TestLaunchWithoutItsServerQuits(t *testing.T) {
	for _, keys := range [][]string{{"q"}, {"ctrl+c"}, {"down", "enter", "ctrl+c", "ctrl+c"}} {
		test(t, func(t *testing.T) {
			m := startBroken(t, errNoAnswer)
			m.press(keys...)
			if !m.quit || !errors.Is(m.m.Err(), errNoAnswer) {
				t.Errorf("after %v, quit = %v with error %v, want %v", keys, m.quit, m.m.Err(), errNoAnswer)
			}
			m.wantCode(nasCode + "@" + nasAddress)
		})
	}
}

// With a server chosen from outside there is only trying again, and with a
// bad code not even that.
func TestLaunchChoices(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.connected("nas")
		m.c.src.Service, m.c.open, m.c.src.SetBy = nil, nil, "TODOMUX_SERVER"
		m.start(t, tui.WithProblem(errNoAnswer))
		m.wantModal(serverTitle, "Not connected to nas The server is set by TODOMUX_SERVER", errNoAnswer.problem, "› Try again")
		m.noScreen("Change the address", "this machine, and remove")
		m.press("enter")
		m.wantScreen("Report")
	})
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.src, m.c.open = tui.Source{}, nil
		m.start(t, tui.WithProblem(explained{"The \"server\" in the config file isn't a whole connection code.", "Get one.", false}))
		m.wantModal(serverTitle, "✕ Not connected", "isn't a whole connection code. Get one.", "› Connect with another code", "Use the tasks on this machine")
		m.noScreen("Try again", "Change the address")
		m.press("enter")
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen("Report")
	})
}

func TestGoldenConnect(t *testing.T) {
	for _, c := range []struct {
		name string
		act  func(m *machine)
	}{
		{"empty", func(*machine) {}},
		{"whole", func(m *machine) { m.paste(nasCode) }},
		{"connecting", func(m *machine) {
			m.c.delay = time.Hour
			m.paste(nasCode)
			m.press("enter")
		}},
		{"failed", func(m *machine) {
			m.c.fail = explained{"No answer from 192.168.1.20:8636 (connection refused).", "Connection refused means that a machine answered there, but no todomux server is running on it. Check with `todomux serve status` on the server.", true}
			m.paste(nasCode)
			m.press("enter")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				m := startMachine(t)
				m.open()
				c.act(m)
				tuitest.Golden(t, "connect-"+c.name+"-80x24", m.m.View().Content)
			})
		})
	}
	t.Run("menu", func(t *testing.T) {
		test(t, func(t *testing.T) {
			m := startConnected(t)
			m.open()
			tuitest.Golden(t, "connect-menu-80x24", m.m.View().Content)
		})
	})
	t.Run("launch", func(t *testing.T) {
		test(t, func(t *testing.T) {
			m := startBroken(t, explained{"No answer from 192.168.1.20:8636 (it didn't answer in time) or 100.101.102.103:8636 (connection refused) or 10.9.0.1:8636 (no route to host) or 172.17.0.1:8636 (connection refused).", "Connection refused means that a machine answered there, but no todomux server is running on it. Check with `todomux serve status` on the server.", true})
			tuitest.Golden(t, "connect-launch-80x24", m.m.View().Content)
		})
	})
}

func TestConnectDialogColorsCommands(t *testing.T) {
	test(t, func(t *testing.T) {
		m := startMachine(t)
		m.open()
		wantCommand(t, m.m.View().Content, "todomux serve code")
	})
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.c.src, m.c.open = tui.Source{}, nil
		m.start(t, tui.WithProblem(explained{"The server runs an older todomux: run `todomux serve restart` there.", "Or get a new code with `todomux serve code`.", false}))
		m.wantModal(serverTitle, "run todomux serve restart there.", "Or get a new code with todomux serve code.")
		wantCommand(t, m.m.View().Content, "todomux serve restart")
		wantCommand(t, m.m.View().Content, "todomux serve code")
	})
}
