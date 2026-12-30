package cli_test

import (
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// addLines runs `todomux add -` with text on standard input.
func (h *harness) addLines(text string, args ...string) result {
	h.t.Helper()
	h.stdin = strings.NewReader(text)
	return h.run(append([]string{"add", "-"}, args...)...)
}

// addedLines is addLines to Work, returning the tasks it added.
func (s *showing) addedLines(text string, args ...string) []todo.Task {
	s.t.Helper()
	before := len(s.tasks())
	wantSuccess(s.t, s.addLines(text, append([]string{"-c", "Work"}, args...)...))
	return s.tasks()[before:]
}

func titles(tasks []todo.Task) []string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.Title)
	}
	return out
}

func wantTitles(t *testing.T, got []todo.Task, want ...string) {
	t.Helper()
	if got := titles(got); !slices.Equal(got, want) {
		t.Fatalf("tasks = %q, want %q", got, want)
	}
}

func inCollection(t *testing.T, svc todo.Service, name string) []todo.Task {
	t.Helper()
	for _, c := range must[[]todo.Collection](t)(svc.ListCollections(t.Context())) {
		if c.Name == name {
			return must[todo.ViewResult](t)(svc.QueryCollection(t.Context(), c.ID, todo.QueryOptions{})).Tasks
		}
	}
	t.Fatalf("no collection %q", name)
	return nil
}

func TestAddLines(t *testing.T) {
	s := newShowing(t)
	wantTitles(t, s.addedLines("milk\nbread\neggs\n"), "milk", "bread", "eggs")
	wantTitles(t, s.addedLines("\ufeffmilk\r\n\r\n  * bread\r\n1. eggs\r\n- [ ] tea"), "milk", "bread", "eggs", "tea")

	got := s.addedLines("milk\nbread", "--set", "Due=today", "--set", "Tags=money", "--set", "Notes=Oat")
	wantTitles(t, got, "milk", "bread")
	for _, task := range got {
		s.wantValues(task, map[string]todo.Value{"Due": today(), "Tags": todo.MultiSelect{1}})
		if task.Body != "Oat" {
			t.Errorf("body = %q, want Oat", task.Body)
		}
	}

	s.setDefaults()
	for _, task := range s.addedLines("milk\nbread", "--set", "Notes=") {
		if task.Body != "" || len(task.Values) != 5 {
			t.Errorf("task = %+v, want no body and every other default", task)
		}
	}
}

func TestAddLinesOnAServer(t *testing.T) {
	far, db := served(t)
	h := newHarness(t)
	h.env["TODOMUX_SERVER"] = far.code()
	wantSuccess(t, h.addLines("milk\n- [x] bread\neggs", "-c", "Work"))
	tasks := inCollection(t, h.service(db), "Work")
	wantTitles(t, tasks, "milk", "bread", "eggs")
	if len(tasks[0].Values) != 0 || len(tasks[1].Values) != 1 || len(tasks[2].Values) != 0 {
		t.Errorf("tasks = %+v, want only bread done", tasks)
	}
	h.wantNoDatabase()
}

func TestAddLinesDone(t *testing.T) {
	s := newShowing(t)
	status, _ := s.cols["Status"].CategoryOf(todo.OptionID(s.status("Done").(todo.Status)))
	for _, tt := range []struct {
		name string
		when todo.Check
		sets []string
		// ticked and plain are the values of the two lines' tasks.
		ticked, plain map[string]todo.Value
	}{
		{"checkbox", todo.Check{Column: s.cols["Done"].ID}, nil, map[string]todo.Value{"Done": todo.Checkbox(true)}, nil},
		{"over --set", todo.Check{Column: s.cols["Done"].ID}, []string{"--set", "Done=false", "--set", "Hours=1"},
			map[string]todo.Value{"Done": todo.Checkbox(true), "Hours": todo.Number(1)}, map[string]todo.Value{"Hours": todo.Number(1)}},
		{"status", todo.Check{Column: s.cols["Status"].ID, Status: todo.OptionID(s.status("Cancelled").(todo.Status))}, []string{"--set", "Status=Doing"},
			map[string]todo.Value{"Status": s.status("Cancelled")}, map[string]todo.Value{"Status": s.status("Doing")}},
		{"category", todo.Check{Column: s.cols["Status"].ID, Category: status.ID}, nil,
			map[string]todo.Value{"Status": todo.Status(status.Statuses[0].ID)}, nil},
		{"no Done when", todo.Check{}, []string{"--set", "Hours=1"},
			map[string]todo.Value{"Hours": todo.Number(1)}, map[string]todo.Value{"Hours": todo.Number(1)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			must[todo.Collection](t)(s.svc.SetCheck(t.Context(), s.work.ID, tt.when))
			got := s.addedLines("- [x] milk\n- [ ] bread", tt.sets...)
			wantTitles(t, got, "milk", "bread")
			s.wantValues(got[0], tt.ticked)
			s.wantValues(got[1], tt.plain)
		})
	}
}

// TestAddLinesMistakes shows that what is wrong with the command is told
// before anything is read, and that nothing is added.
func TestAddLinesMistakes(t *testing.T) {
	s := newShowing(t)
	s.stdinTerminal = true // the hint would be a second line
	before := len(s.tasks())
	wantFailure(t, s.addLines("milk", "-c", "Work", "--set", "Dew=friday", "--set", "Done=yes"), `there is no column in Work called "Dew"`)
	wantFailure(t, s.addLines("milk", "-c", "Wrok"), `no collection named "Wrok"`)
	wantFailure(t, s.addLines("milk"), "choose one with -c: Work, Home")
	if n := len(s.tasks()); n != before {
		t.Errorf("%d tasks were added, want none", n-before)
	}
}

func TestAddNoLines(t *testing.T) {
	h := newHarness(t)
	const none = "there are no titles on standard input: give one task per line"
	for _, text := range []string{"", "\n \r\n", "- [ ]\n-\n", "\x1b[0m\n"} {
		wantFailure(t, h.addLines(text), none)
	}
	wantFailure(t, h.run("add", "-", "--set", "Due=today"), `there is no column in Inbox called "Due"`)
	svc := h.service(h.defaultDB())
	if cs, cv := must[[]todo.Collection](t)(svc.ListCollections(t.Context())), must[[]todo.Canvas](t)(svc.ListCanvases(t.Context())); len(cs)+len(cv) != 0 {
		t.Fatalf("no titles left %v and %v", cs, cv)
	}

	wantSuccess(t, h.addLines("- [x] milk\nbread"))
	wantFirstStart(t, svc, "milk", "bread")
	if got := inCollection(t, svc, "Inbox"); len(got[0].Values) != 1 || len(got[1].Values) != 0 {
		t.Errorf("tasks = %+v, want only milk done", got)
	}
}

func TestAddLinesWithABadOne(t *testing.T) {
	h, svc := creatingOn(t, func(n int, _ *httptest.Server, h http.Handler, w http.ResponseWriter, r *http.Request) {
		if n == 2 { // the service refuses it, as one without a title
			body := strings.Replace(string(must[[]byte](t)(io.ReadAll(r.Body))), `"eggs"`, `""`, 1)
			r.Body, r.ContentLength = io.NopCloser(strings.NewReader(body)), int64(len(body))
		}
		h.ServeHTTP(w, r)
	})
	r := h.addLines("milk\n\n\x1b[0m\neggs\nbread\n", "-c", "Work")
	if want := (result{1, "", "added 2 of 3 tasks:\nline 4 (\"eggs\") wasn't added: task title is empty\n"}); r != want {
		t.Errorf("got %+v, want %+v", r, want)
	}
	wantTitles(t, inCollection(t, svc, "Work"), "milk", "bread")
}

// creatingOn returns a harness whose server has a collection Work, and that
// server's service. create handles the nth request to create a task.
func creatingOn(t *testing.T, create func(n int, srv *httptest.Server, h http.Handler, w http.ResponseWriter, r *http.Request)) (*harness, todo.Service) {
	t.Helper()
	far := newHarness(t)
	svc := far.service(far.defaultDB())
	createCollections(t, svc, "Work")
	cert := must[tls.Certificate](t)(httpserver.EnsureCertificate(certFile(far.home)))
	handler := must[*httpserver.Handler](t)(httpserver.New(svc, httpserver.Options{
		Token: token, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Certificate: cert}))
	n := 0 // the client sends one request at a time
	var srv *httptest.Server
	srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wire.CreateTask.Path() {
			handler.ServeHTTP(w, r)
			return
		}
		n++
		create(n, srv, handler, w, r)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	h := newHarness(t)
	h.env["TODOMUX_SERVER"] = codeFor(t, far.home, srv.Listener.Addr().String(), token)
	return h, svc
}

// TestAddLinesLosesServer loses a server at the second of four tasks.
func TestAddLinesLosesServer(t *testing.T) {
	const rest = "line 3 (\"eggs\") wasn't added: todomux stopped before it\nline 5 (\"tea\") wasn't added: todomux stopped before it\n"
	for _, tt := range []struct {
		name string
		// lose handles the nth request to create a task.
		lose  func(n int, srv *httptest.Server, h http.Handler, w http.ResponseWriter, r *http.Request)
		want  []string // of stderr's first two lines
		added []string
	}{
		{"gone", func(_ int, srv *httptest.Server, h http.Handler, w http.ResponseWriter, r *http.Request) {
			srv.Listener.Close()
			w.Header().Set("Connection", "close")
			h.ServeHTTP(w, r)
		}, []string{"added 1 of 4 tasks:\n", `line 2 ("bread") wasn't added: can't reach the todomux server on nas: `}, []string{"milk"}},
		{"reply lost", func(n int, _ *httptest.Server, h http.Handler, w http.ResponseWriter, r *http.Request) {
			if n == 2 {
				h.ServeHTTP(httptest.NewRecorder(), r)
				panic(http.ErrAbortHandler)
			}
			h.ServeHTTP(w, r)
		}, []string{"added 1 of 4 tasks, and maybe one more:\n", `line 2 ("bread") may have been added, so check before you add it again: can't reach`}, []string{"milk", "bread"}},
		{"refused", func(n int, _ *httptest.Server, h http.Handler, w http.ResponseWriter, r *http.Request) {
			if n == 2 {
				wire.SetToken(r.Header, "another")
			}
			h.ServeHTTP(w, r)
		}, []string{"added 1 of 4 tasks:\n", `line 2 ("bread") wasn't added: the todomux server on nas refused the token`}, []string{"milk"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, svc := creatingOn(t, tt.lose)
			r := h.addLines("milk\nbread\neggs\n\ntea")
			if r.code != 1 || !strings.HasPrefix(r.stderr, strings.Join(tt.want, "")) || !strings.HasSuffix(r.stderr, "\n"+rest) || strings.Count(r.stderr, "\n") != 4 {
				t.Errorf("exit %d, stderr %q; want it to start with %q and end with %q", r.code, r.stderr, tt.want, rest)
			}
			wantTitles(t, inCollection(t, svc, "Work"), tt.added...)
		})
	}
}

func TestAddLinesFromATerminal(t *testing.T) {
	s := newShowing(t)
	s.stdinTerminal = true
	before := len(s.tasks())
	if r, want := s.addLines("milk\nbread\n", "-c", "Work"), (result{0, "", "Reading one task per line until ctrl+d.\n"}); r != want {
		t.Errorf("got %+v, want %+v", r, want)
	}
	wantTitles(t, s.tasks()[before:], "milk", "bread")
}

// interrupting is standard input on which ctrl+c is pressed in place of a
// line.
type interrupting struct{ interrupt, done func() }

func (i interrupting) Read([]byte) (int, error) {
	i.interrupt()
	i.done() // as a terminal, it goes on waiting
	return 0, io.EOF
}

func TestAddLinesInterrupted(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(t.Context())
	h.ctx = ctx
	over := make(chan struct{})
	defer close(over)
	h.stdin = interrupting{cancel, func() { <-over }}
	wantFailure(t, h.run("add", "-"), "stopped: no task was added")
	if got := taskCounts(t, h.service(h.defaultDB())); len(got) != 0 {
		t.Errorf("collections = %v, want none", got)
	}
}
