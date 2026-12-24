package httpserver_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

const token = "s3cret-token"

// monday are the options every query here is made with.
var monday = wire.Options{Zone: "America/New_York", WeekStart: "monday"}

// server is a handler over a real service, reached over HTTP.
type server struct {
	url    string
	client *http.Client
}

func newHandler(t *testing.T, svc todo.Service, log io.Writer) *httpserver.Handler {
	t.Helper()
	h, err := httpserver.New(svc, httpserver.Options{
		Token:   token,
		Version: "test",
		Log:     slog.New(slog.NewTextHandler(log, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func newServer(t *testing.T, opts ...local.Option) server {
	t.Helper()
	h := newHandler(t, localtest.New(t, opts...), t.Output())
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	t.Cleanup(h.CloseStreams) // Close waits for them
	return server{s.URL, s.Client()}
}

// send makes a request with the token and returns the reply's status and
// body.
func (s server) send(t *testing.T, method, path, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	wire.SetToken(req.Header, token)
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("%s %s: Content-Type = %q, want JSON", method, path, got)
	}
	return resp.StatusCode, b
}

// call calls m on s.
func call[Req, Resp any](t *testing.T, s server, m wire.Method[Req, Resp], req Req) (Resp, error) {
	t.Helper()
	var resp Resp
	body, err := wire.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	status, b := s.send(t, http.MethodPost, m.Path(), string(body))
	if status != http.StatusOK {
		return resp, wire.UnmarshalError(status, b)
	}
	if err := wire.Unmarshal(b, &resp); err != nil {
		t.Fatalf("%s: reading %s: %v", m.Path(), b, err)
	}
	return resp, nil
}

// must is call for one that has to succeed.
func must[Req, Resp any](t *testing.T, s server, m wire.Method[Req, Resp], req Req) Resp {
	t.Helper()
	resp, err := call(t, s, m, req)
	if err != nil {
		t.Fatalf("%s: %v", m.Path(), err)
	}
	return resp
}

// TestEveryMethodHasARoute fails when [todo.Service] gains a method that
// the API lacks.
func TestEveryMethodHasARoute(t *testing.T) {
	s := newServer(t)
	upper := regexp.MustCompile(`(.)([A-Z])`)
	for m := range reflect.TypeFor[todo.Service]().Methods() {
		if m.Name == "Subscribe" {
			continue // wire.EventsPath
		}
		path := "/api/" + strings.ToLower(upper.ReplaceAllString(m.Name, "$1-$2"))
		if status, body := s.send(t, http.MethodPost, path, `{}`); strings.Contains(string(body), string(wire.CodeUnknownRoute)) {
			t.Errorf("%s: POST %s = %d %s", m.Name, path, status, body)
		}
	}
}

func TestCollectionsAndColumns(t *testing.T) {
	s := newServer(t)
	if got := must(t, s, wire.ListCollections, wire.Empty{}); len(got) != 0 {
		t.Errorf("collections of a new service = %+v, want none", got)
	}
	c := must(t, s, wire.CreateCollection, wire.CollectionNameRequest{Name: " Work "})
	if c.ID == 0 || c.Name != "Work" {
		t.Fatalf("created %+v, want Work with an ID", c)
	}
	if c = must(t, s, wire.RenameCollection, wire.CollectionNameRequest{ID: c.ID, Name: "Job"}); c.Name != "Job" {
		t.Errorf("renamed to %q, want Job", c.Name)
	}
	if c = must(t, s, wire.RenameBuiltIn, wire.RenameBuiltInRequest{ID: c.ID, Column: todo.TitleColumnID, Name: "Name"}); c.TitleName != "Name" {
		t.Errorf("Title renamed to %q, want Name", c.TitleName)
	}
	if c = must(t, s, wire.SetBodyDefault, wire.SetBodyDefaultRequest{ID: c.ID, Body: "Steps:\n"}); c.BodyDefault != "Steps:\n" {
		t.Errorf("body default = %q", c.BodyDefault)
	}
	check := c.Check
	if c = must(t, s, wire.SetCheck, wire.SetCheckRequest{ID: c.ID}); !c.Check.IsZero() {
		t.Errorf("check = %+v, want none", c.Check)
	}
	if c = must(t, s, wire.SetCheck, wire.SetCheckRequest{ID: c.ID, Check: check}); c.Check != check || check.IsZero() {
		t.Errorf("check = %+v, want %+v", c.Check, check)
	}

	col := must(t, s, wire.AddColumn, wire.ColumnRequest{Column: todo.Column{CollectionID: c.ID, Name: "Size", Type: todo.TypeSelect,
		Options: []todo.Option{{Label: "Small"}, {Label: "Big"}}}})
	if col.ID == 0 || len(col.Options) != 2 || col.Options[1].ID == 0 {
		t.Fatalf("added %+v, want IDs assigned", col)
	}
	col.Options = col.Options[1:]
	if got := must(t, s, wire.UpdateColumn, wire.ColumnRequest{Column: col}); !reflect.DeepEqual(got, col) {
		t.Errorf("updated column = %+v, want %+v", got, col)
	}
	want := todo.Default{Value: todo.Select(col.Options[0].ID)}
	if c = must(t, s, wire.SetDefault, wire.SetDefaultRequest{Column: col.ID, Default: want}); !reflect.DeepEqual(c.Defaults[col.ID], want) {
		t.Errorf("defaults = %+v, want %+v for column %d", c.Defaults, want, col.ID)
	}
	if got := must(t, s, wire.ChangeColumnType, wire.ColumnRequest{Column: todo.Column{ID: col.ID, Type: todo.TypeText}}); got.Type != todo.TypeText {
		t.Errorf("retyped column = %+v, want text", got)
	}
	must(t, s, wire.DeleteColumn, wire.DeleteColumnRequest{ID: col.ID})
	cols := must(t, s, wire.ListColumns, wire.CollectionRequest{ID: c.ID})
	if len(cols) != 1 || cols[0].Name != todo.DoneColumn {
		t.Errorf("columns = %+v, want only Done", cols)
	}
	second := must(t, s, wire.CreateCollection, wire.CollectionNameRequest{Name: "Second"})
	must(t, s, wire.MoveCollection, wire.MoveCollectionRequest{ID: second.ID, Before: c.ID})
	if got := must(t, s, wire.ListCollections, wire.Empty{}); len(got) != 2 || got[0].ID != second.ID {
		t.Errorf("collections after moving the second = %+v", got)
	}
	must(t, s, wire.DeleteCollection, wire.CollectionRequest{ID: second.ID})
	must(t, s, wire.DeleteCollection, wire.CollectionRequest{ID: c.ID})
	if got := must(t, s, wire.ListCollections, wire.Empty{}); len(got) != 0 {
		t.Errorf("collections after deleting the only one = %+v", got)
	}
}

func TestTasksViewsAndCanvases(t *testing.T) {
	// Late on Sunday in New York, and already Monday for the service.
	now := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	s := newServer(t, local.WithClock(func() time.Time { return now }))
	c := must(t, s, wire.CreateCollection, wire.CollectionNameRequest{Name: "Work"})
	day := must(t, s, wire.AddColumn, wire.ColumnRequest{Column: todo.Column{CollectionID: c.ID, Name: "Day", Type: todo.TypeDate}})
	must(t, s, wire.SetDefault, wire.SetDefaultRequest{Column: day.ID, Default: todo.Default{Day: "today"}})

	task := must(t, s, wire.CreateTask, wire.CreateTaskRequest{Task: todo.Task{CollectionID: c.ID, Title: "Report", Body: "Draft"}, Options: monday})
	sunday := todo.NewDate(2026, 12, 13)
	if task.Values[day.ID] != sunday {
		t.Errorf("a task created on the client's Sunday has Day %v, want %v", task.Values[day.ID], sunday)
	}
	if got := task.Created.Format(time.RFC3339); got != "2026-12-13T22:00:00-05:00" {
		t.Errorf("created = %s, want it in the client's zone", got)
	}
	empty := must(t, s, wire.CreateTask, wire.CreateTaskRequest{
		Task: todo.Task{CollectionID: c.ID, Title: "Someday", Values: map[todo.ColumnID]todo.Value{day.ID: nil}}, Options: monday})
	if v, ok := empty.Values[day.ID]; ok {
		t.Errorf("a task created with a nil Day has %v, want it to start empty", v)
	}

	got := must(t, s, wire.UpdateTask, wire.UpdateTaskRequest{ID: task.ID, Patch: todo.TaskPatch{Body: new("")}, Options: monday})
	if got.Body != "" || got.Title != "Report" || got.Values[day.ID] != sunday {
		t.Errorf("after emptying the body, the task is %+v", got)
	}
	if again := must(t, s, wire.GetTask, wire.TaskQueryRequest{ID: task.ID, Options: monday}); !reflect.DeepEqual(again, got) {
		t.Errorf("GetTask = %+v, want %+v", again, got)
	}

	copies := must(t, s, wire.CopyTasks, wire.CopyTasksRequest{IDs: []todo.TaskID{task.ID}, Options: monday})
	if len(copies) != 1 || copies[0].ID == task.ID || copies[0].Title != "Report" || !reflect.DeepEqual(copies[0].Values, got.Values) {
		t.Errorf("CopyTasks = %+v, want a copy of %+v", copies, got)
	}
	must(t, s, wire.MoveTasks, wire.MoveTasksRequest{IDs: []todo.TaskID{copies[0].ID}, Before: task.ID})
	all := must(t, s, wire.QueryCollection, wire.QueryCollectionRequest{ID: c.ID, Options: monday}).Tasks
	if i := slices.IndexFunc(all, func(t todo.Task) bool { return t.ID == copies[0].ID }); i < 0 || i+1 >= len(all) || all[i+1].ID != task.ID {
		t.Errorf("after moving the copy before its original, the tasks are %+v", all)
	}
	must(t, s, wire.DeleteTask, wire.DeleteTaskRequest{ID: copies[0].ID})
	must(t, s, wire.DeleteForGood, wire.TrashRequest{Ref: todo.InTrash(copies[0].ID)})

	v := must(t, s, wire.SaveView, wire.SaveViewRequest{View: todo.View{Name: "Today", Type: todo.ViewTable, Collection: c.ID,
		Filter: todo.Filter{Conditions: []todo.Condition{{Column: day.ID, Op: todo.OpIs, Date: todo.DateOperand{Relative: todo.RelDay}}}}}})
	if got := must(t, s, wire.GetView, wire.ViewRequest{ID: v.ID}); !reflect.DeepEqual(got, v) {
		t.Errorf("GetView = %+v, want %+v", got, v)
	}
	r := must(t, s, wire.QueryView, wire.QueryViewRequest{ID: v.ID, Options: monday})
	if len(r.Tasks) != 1 || r.Tasks[0].Title != "Report" || r.Hidden != 1 {
		t.Errorf("the view shows %+v and hides %d, want only Report", r.Tasks, r.Hidden)
	}
	r = must(t, s, wire.QueryView, wire.QueryViewRequest{ID: v.ID, Options: wire.Options{Zone: "Asia/Tokyo", WeekStart: "monday"}})
	if len(r.Tasks) != 0 {
		t.Errorf("for a client in Tokyo, where it is Monday, the view shows %+v", r.Tasks)
	}
	r = must(t, s, wire.QueryCollection, wire.QueryCollectionRequest{ID: c.ID, Options: monday})
	if len(r.Tasks) != 2 {
		t.Errorf("the collection's tasks = %+v, want 2", r.Tasks)
	}
	if views := must(t, s, wire.MatchingViews, wire.TaskQueryRequest{ID: task.ID, Options: monday}); len(views) != 1 || views[0].ID != v.ID {
		t.Errorf("MatchingViews = %+v, want Today", views)
	}

	dup := must(t, s, wire.DuplicateView, wire.ViewRequest{ID: v.ID})
	if views := must(t, s, wire.ListViews, wire.Empty{}); len(views) != 2 || dup.Name != "Today copy" {
		t.Errorf("after duplicating, %d views, the copy named %q", len(views), dup.Name)
	}
	must(t, s, wire.MoveView, wire.MoveViewRequest{ID: dup.ID, Before: v.ID})
	if views := must(t, s, wire.ListViews, wire.Empty{}); len(views) != 2 || views[0].ID != dup.ID {
		t.Errorf("views after moving the copy first = %+v", views)
	}

	canvas := must(t, s, wire.SaveCanvas, wire.SaveCanvasRequest{Canvas: todo.Canvas{Name: "Main",
		Root: todo.Split{Dir: todo.LeftRight, Ratio: 0.3, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{ViewID: dup.ID}}}})
	must(t, s, wire.DeleteView, wire.ViewRequest{ID: dup.ID})
	canvas.Root = todo.Split{Dir: todo.LeftRight, Ratio: 0.3, A: todo.WidgetNode{ViewID: v.ID}, B: todo.WidgetNode{Trashed: dup.ID}}
	if got := must(t, s, wire.GetCanvas, wire.CanvasRequest{ID: canvas.ID}); !reflect.DeepEqual(got, canvas) {
		t.Errorf("GetCanvas = %+v, want %+v", got, canvas)
	}
	second := must(t, s, wire.SaveCanvas, wire.SaveCanvasRequest{Canvas: todo.Canvas{Name: "Second"}})
	must(t, s, wire.MoveCanvas, wire.MoveCanvasRequest{ID: second.ID, Before: canvas.ID})
	if got := must(t, s, wire.ListCanvases, wire.Empty{}); len(got) != 2 || got[0].ID != second.ID {
		t.Errorf("canvases after moving the second = %+v", got)
	}
	must(t, s, wire.LockCanvas, wire.LockCanvasRequest{ID: second.ID, Locked: true})
	must(t, s, wire.LockView, wire.LockViewRequest{ID: v.ID, Locked: true})
	if !must(t, s, wire.GetCanvas, wire.CanvasRequest{ID: second.ID}).Locked || !must(t, s, wire.GetView, wire.ViewRequest{ID: v.ID}).Locked {
		t.Error("the canvas and the view aren't locked")
	}
	must(t, s, wire.LockView, wire.LockViewRequest{ID: v.ID})
	must(t, s, wire.LockCanvas, wire.LockCanvasRequest{ID: second.ID})
	must(t, s, wire.DeleteCanvas, wire.CanvasRequest{ID: second.ID})
	must(t, s, wire.DeleteForGood, wire.TrashRequest{Ref: todo.InTrash(second.ID)})
	must(t, s, wire.DeleteCanvas, wire.CanvasRequest{ID: canvas.ID})
	if got := must(t, s, wire.ListCanvases, wire.Empty{}); len(got) != 0 {
		t.Errorf("canvases after deleting the only one = %+v", got)
	}

	must(t, s, wire.DeleteTask, wire.DeleteTaskRequest{ID: task.ID})
	trash := must(t, s, wire.ListTrash, wire.Empty{})
	if len(trash) != 3 || !slices.ContainsFunc(trash, func(e todo.TrashEntry) bool {
		return e.TrashRef == todo.InTrash(task.ID) && e.CollectionName != "" && e.DaysLeft == todo.TrashDays
	}) {
		t.Errorf("ListTrash = %+v, want the task, the canvas and the view", trash)
	}
	if e := must(t, s, wire.Restore, wire.TrashRequest{Ref: todo.InTrash(canvas.ID)}); e.Name != "Main" {
		t.Errorf("Restore = %+v, want the canvas", e)
	}
	must(t, s, wire.DeleteForGood, wire.TrashRequest{Ref: todo.InTrash(dup.ID)})
	if n := must(t, s, wire.EmptyTrash, wire.Empty{}); n != 1 {
		t.Errorf("EmptyTrash = %d, want the one task left", n)
	}
	if _, err := call(t, s, wire.GetTask, wire.TaskQueryRequest{ID: task.ID, Options: monday}); !errors.Is(err, todo.ErrNotFound) {
		t.Errorf("GetTask of a deleted task: %v, want ErrNotFound", err)
	}
}

func TestVersion(t *testing.T) {
	status, body := newServer(t).send(t, http.MethodGet, wire.VersionPath, "")
	if want := fmt.Sprintf(`{"api":%d,"app":"test"}`+"\n", wire.APIVersion); status != http.StatusOK || string(body) != want {
		t.Errorf("version = %d %s, want %s", status, body, want)
	}
}

func TestTokenIsRequired(t *testing.T) {
	var log bytes.Buffer
	h := newHandler(t, localtest.New(t), &log)
	for _, path := range []string{wire.VersionPath, wire.EventsPath, wire.ListCollections.Path(), wire.CreateCollection.Path(), "/", "/nothing"} {
		for _, auth := range []string{"", "Bearer", "Bearer ", "Bearer wrong", "Bearer " + token + "x", "Bearer " + token[1:], "Basic " + token, token} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path, strings.NewReader(`{"name":"Work"}`))
				if auth != "" {
					r.Header.Set("Authorization", auth)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if err := wire.UnmarshalError(w.Code, w.Body.Bytes()); w.Code != http.StatusUnauthorized || !errors.Is(err, wire.ErrUnauthorized) {
					t.Errorf("%s %s with %q = %d %s, want 401", method, path, auth, w.Code, w.Body)
				}
				if strings.Contains(w.Body.String(), token[1:]) {
					t.Errorf("the reply holds the token: %s", w.Body)
				}
			}
		}
	}
	if strings.Contains(log.String(), token[1:]) {
		t.Errorf("the log holds the token: %s", log.String())
	}

	if _, err := httpserver.New(localtest.New(t), httpserver.Options{}); err == nil {
		t.Error("New with no token succeeded, want an error")
	}
}

func TestErrors(t *testing.T) {
	s := newServer(t)
	must(t, s, wire.CreateCollection, wire.CollectionNameRequest{Name: "Work"})
	tests := []struct {
		name         string
		method, path string
		body         string
		status       int
		code         wire.Code
		message      string
	}{
		{"not found", "POST", "/api/delete-collection", `{"id":99}`, 404, wire.CodeNotFound, "there is no collection 99"},
		{"conflict", "POST", "/api/create-collection", `{"name":"work"}`, 409, wire.CodeConflict, `collection "Work" already exists`},
		{"invalid", "POST", "/api/create-collection", `{"name":" "}`, 400, wire.CodeInvalid, "collection name is empty"},
		{"no body", "POST", "/api/create-collection", ``, 400, wire.CodeInvalid, "collection name is empty"},
		{"not JSON", "POST", "/api/create-collection", `name=Work`, 400, wire.CodeInvalid, "reading the request: "},
		{"unknown member", "POST", "/api/create-collection", `{"nmae":"Work"}`, 400, wire.CodeInvalid, `"nmae"`},
		{"no options", "POST", "/api/get-task", `{"id":1}`, 400, wire.CodeInvalid, `week_start ""`},
		{"bad zone", "POST", "/api/query-view", `{"id":1,"options":{"zone":"Mars","week_start":"monday"}}`, 400, wire.CodeInvalid, `time zone "Mars"`},
		{"local zone", "POST", "/api/query-collection", `{"id":1,"options":{"zone":"Local","week_start":"monday"}}`, 400, wire.CodeInvalid, `time zone "Local"`},
		{"unknown path", "POST", "/api/nothing", `{}`, 404, wire.CodeUnknownRoute, "the server has no POST /api/nothing"},
		{"wrong HTTP method", "GET", "/api/list-views", ``, 404, wire.CodeUnknownRoute, "the server has no GET /api/list-views"},
		{"too large", "POST", "/api/create-collection", `{"name":"` + strings.Repeat("x", 17<<20) + `"}`, 413, wire.CodeTooLarge, "limit of 16 MB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := s.send(t, tt.method, tt.path, tt.body)
			err := wire.UnmarshalError(status, body)
			if status != tt.status || err.Code != tt.code || !strings.Contains(err.Message, tt.message) {
				t.Errorf("= %d %s, want %d with code %s and a message with %q", status, body, tt.status, tt.code, tt.message)
			}
		})
	}
}

// TestUnexpectedError shows that an error that isn't the client's doing is
// logged and not sent.
func TestUnexpectedError(t *testing.T) {
	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "todomux.db"))
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	h := newHandler(t, local.New(store), &log)
	store.Close()

	r := httptest.NewRequest(http.MethodPost, wire.ListViews.Path(), nil)
	wire.SetToken(r.Header, token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	e := wire.UnmarshalError(w.Code, w.Body.Bytes())
	if w.Code != http.StatusInternalServerError || e.Code != wire.CodeInternal || strings.Contains(e.Message, "database") {
		t.Errorf("with the database closed = %d %s, want a 500 that doesn't say why", w.Code, w.Body)
	}
	if got := log.String(); !strings.Contains(got, "database is closed") || !strings.Contains(got, "/api/list-views") {
		t.Errorf("log = %q, want the path and the cause", got)
	}
	if strings.Contains(log.String(), token) {
		t.Errorf("the log holds the token: %s", log.String())
	}
}

// pipeListener hands out in-memory connections, so that a whole server and
// its clients can run in a synctest bubble.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
}

func newPipeListener() *pipeListener {
	return &pipeListener{make(chan net.Conn), make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}

func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }

func (l *pipeListener) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	client, srv := net.Pipe()
	select {
	case l.conns <- pipeEnd{srv}:
		return pipeEnd{client}, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

// A pipeEnd makes closing a connection as quick as it is on a network. TLS
// says goodbye first, for up to 5 seconds, and a network takes that whether
// or not anyone still reads, but a pipe doesn't.
type pipeEnd struct{ net.Conn }

func (c pipeEnd) SetWriteDeadline(d time.Time) error {
	if time.Until(d) == 5*time.Second {
		d = time.Now().Add(time.Millisecond)
	}
	return c.Conn.SetWriteDeadline(d)
}

// bubble is a running server in a synctest bubble, which fails the test if
// any goroutine outlives the server.
type bubble struct {
	server
	svc *local.Service
	log *syncBuffer
	// dial makes a connection to the server, not yet encrypted.
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// stop tells the server to stop, and served gives what Serve returned,
	// then closes.
	stop   context.CancelFunc
	served chan error
}

// syncBuffer is a log that the server writes while a test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func inBubble(t *testing.T, fn func(t *testing.T, b bubble)) {
	synctest.Test(t, func(t *testing.T) {
		svc := localtest.New(t, local.WithPollInterval(1000*time.Hour))
		log := &syncBuffer{}
		cert, err := httpserver.EnsureCertificate(filepath.Join(t.TempDir(), "server.pem"))
		if err != nil {
			t.Fatal(err)
		}
		h, err := httpserver.New(svc, httpserver.Options{
			Token: token, Version: "test", Certificate: cert,
			Log: slog.New(slog.NewTextHandler(io.MultiWriter(log, t.Output()), nil)),
		})
		if err != nil {
			t.Fatal(err)
		}
		ln := newPipeListener()
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		transport := &http.Transport{DialContext: ln.dial, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
		defer transport.CloseIdleConnections()
		b := bubble{server{"https://todomux.test", &http.Client{Transport: transport}}, svc, log, ln.dial, stop, make(chan error, 1)}
		go func() {
			defer close(b.served)
			b.served <- h.Serve(ctx, ln)
		}()
		fn(t, b)
		stop()
		for range b.served { // wait for it to stop
		}
	})
}

// subscribe opens an event stream, returning its reply once its headers
// are here.
func (s server) subscribe(t *testing.T, ctx context.Context) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+wire.EventsPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	wire.SetToken(req.Header, token)
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("subscribing: %v", err)
	}
	if got := resp.Header.Get("Content-Type"); resp.StatusCode != http.StatusOK || got != "text/event-stream" {
		t.Fatalf("subscribing = %d with Content-Type %q", resp.StatusCode, got)
	}
	return resp
}

func wantNext(t *testing.T, r *wire.EventReader, want todo.Event) {
	t.Helper()
	if got, err := r.Next(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("next event = %+v, %v; want %+v", got, err, want)
	}
}

func TestEvents(t *testing.T) {
	inBubble(t, func(t *testing.T, b bubble) {
		streams := make([]*wire.EventReader, 2)
		for i := range streams {
			resp := b.subscribe(t, t.Context())
			defer resp.Body.Close()
			streams[i] = wire.NewEventReader(resp.Body)
		}
		// One change over the API and one made beside it, with no wait in
		// between: the headers mean the subscription is in place.
		c := must(t, b.server, wire.CreateCollection, wire.CollectionNameRequest{Name: "Work"})
		task, err := b.svc.CreateTask(t.Context(), todo.Task{CollectionID: c.ID, Title: "Report"}, todo.QueryOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range streams {
			wantNext(t, s, todo.Event{Kind: todo.CollectionCreated, CollectionID: c.ID})
			wantNext(t, s, todo.Event{Kind: todo.TaskCreated, CollectionID: c.ID, TaskIDs: []todo.TaskID{task.ID}})
		}
	})
}

// TestStreamStaysOpen shows that a quiet stream outlives the timeouts other
// requests have, with a keep-alive at every interval.
func TestStreamStaysOpen(t *testing.T) {
	inBubble(t, func(t *testing.T, b bubble) {
		resp := b.subscribe(t, t.Context())
		defer resp.Body.Close()
		buf := make([]byte, 100)
		for start := time.Now(); time.Since(start) < 10*time.Minute; {
			last := time.Now()
			n, err := resp.Body.Read(buf)
			if err != nil || !strings.HasPrefix(string(buf[:n]), ":") {
				t.Fatalf("after %s read %q, %v; want a comment", time.Since(start), buf[:n], err)
			}
			if d := time.Since(last); d != wire.KeepAlive {
				t.Fatalf("a keep-alive came after %s, want %s", d, wire.KeepAlive)
			}
		}
		c, err := b.svc.CreateCollection(t.Context(), "Work")
		if err != nil {
			t.Fatal(err)
		}
		wantNext(t, wire.NewEventReader(resp.Body), todo.Event{Kind: todo.CollectionCreated, CollectionID: c.ID})
	})
}

// TestSlowStreamResyncs shows that a client that falls behind doesn't hold
// up writers, and is told to re-read everything.
func TestSlowStreamResyncs(t *testing.T) {
	inBubble(t, func(t *testing.T, b bubble) {
		resp := b.subscribe(t, t.Context())
		defer resp.Body.Close()
		for i := range 200 {
			if _, err := b.svc.CreateCollection(t.Context(), strings.Repeat("x", i+1)); err != nil {
				t.Fatal(err)
			}
		}
		r := wire.NewEventReader(resp.Body)
		for range 200 {
			e, err := r.Next()
			if err != nil {
				t.Fatal(err)
			}
			if e.Kind == todo.Resync {
				return
			}
		}
		t.Error("no Resync after falling 200 events behind")
	})
}

// TestStreamsEnd shows what ends a stream. The bubble checks that the
// server's goroutines end with it.
func TestStreamsEnd(t *testing.T) {
	t.Run("ClientGone", func(t *testing.T) {
		inBubble(t, func(t *testing.T, b bubble) {
			ctx, cancel := context.WithCancel(t.Context())
			resp := b.subscribe(t, ctx)
			cancel()
			resp.Body.Close()
			synctest.Wait()
			// Only the stream's own connection would hold this up.
			start := time.Now()
			b.stop()
			if err := <-b.served; err != nil || time.Since(start) > time.Second {
				t.Errorf("Serve = %v after %s, want nil at once", err, time.Since(start))
			}
		})
	})
	t.Run("ClientStopsReading", func(t *testing.T) {
		inBubble(t, func(t *testing.T, b bubble) {
			resp := b.subscribe(t, t.Context())
			defer resp.Body.Close()
			// Nothing reads the first keep-alive, so the server gives up.
			time.Sleep(wire.KeepAlive + time.Minute)
			if _, err := io.ReadAll(resp.Body); err == nil {
				t.Error("the stream of a client that stopped reading ended cleanly, want it cut off")
			}
		})
	})
	t.Run("ServerStops", func(t *testing.T) {
		inBubble(t, func(t *testing.T, b bubble) {
			resp := b.subscribe(t, t.Context())
			defer resp.Body.Close()
			start := time.Now()
			b.stop()
			if e, err := wire.NewEventReader(resp.Body).Next(); err != io.EOF {
				t.Errorf("Next = %+v, %v; want io.EOF", e, err)
			}
			if err := <-b.served; err != nil || time.Since(start) > time.Second {
				t.Errorf("Serve = %v after %s, want nil at once", err, time.Since(start))
			}
		})
	})
}

// TestReplyIsJSONForCurl pins the form of a whole exchange, as someone
// trying the API by hand sees it.
func TestReplyIsJSONForCurl(t *testing.T) {
	s := newServer(t)
	_, body := s.send(t, http.MethodPost, "/api/create-collection", `{"name":"Work"}`)
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"id": 1.0, "name": "Work", "title_name": "Title", "created_name": "Created",
		"updated_name": "Updated", "body_name": "Notes", "task_count": 0.0, "check": map[string]any{"column": 1.0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply = %s, want %v", body, want)
	}
	status, body := s.send(t, http.MethodPost, "/api/create-collection", `{"name":"Work"}`)
	if want := `{"error":{"code":"conflict","message":"collection \"Work\" already exists"}}` + "\n"; status != 409 || string(body) != want {
		t.Errorf("reply = %d %s, want 409 %s", status, body, want)
	}
}
