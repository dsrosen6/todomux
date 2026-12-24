package mcpserver_test

import (
	"context"
	"encoding/json/v2"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/mcpserver"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// now is a Tuesday.
var now = time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)

// object is a JSON object, as arguments are given and replies read.
type object = map[string]any

// assistant is an MCP client with a server of its own over svc.
type assistant struct {
	t       *testing.T
	svc     todo.Service
	session *mcp.ClientSession
}

// connect starts an assistant over svc that speaks the given version of
// the protocol, or the newest if it is empty.
func connect(t *testing.T, svc todo.Service, version string) *assistant {
	t.Helper()
	return connectWith(t, svc, version, nil)
}

// connectWith is connect on a machine with settings.
func connectWith(t *testing.T, svc todo.Service, version string, settings mcpserver.Settings) *assistant {
	t.Helper()
	return connectTo(t, version, func(context.Context) (mcpserver.Tasks, error) {
		return mcpserver.Tasks{
			Service:  svc,
			Query:    func() todo.QueryOptions { return todo.QueryOptions{Zone: time.UTC, WeekStart: time.Monday} },
			Settings: settings,
		}, nil
	}, svc)
}

// connectTo is connect with the tasks that open gives, those of svc.
func connectTo(t *testing.T, version string, open mcpserver.Open, svc todo.Service) *assistant {
	t.Helper()
	server := mcpserver.New(t.Context(), open, mcpserver.Options{Version: "test", Now: func() time.Time { return now }})
	ct, st := mcp.NewInMemoryTransports()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Run(ctx, st)
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "assistant", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), ct, &mcp.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		stop()
		<-done
	})
	return &assistant{t: t, svc: svc, session: session}
}

func localService(t *testing.T) todo.Service {
	return localtest.New(t, local.WithClock(func() time.Time { return now }))
}

// remoteService is a service on another machine, as far as its client
// can tell.
func remoteService(t *testing.T) todo.Service {
	t.Helper()
	h, err := httpserver.New(localService(t), httpserver.Options{Token: "s3cret", Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	t.Cleanup(h.CloseStreams)
	c, err := httpclient.Connect(t.Context(), wire.ConnectionCode{
		Addresses: []string{s.Listener.Addr().String()}, Fingerprint: wire.FingerprintOf(s.Certificate()), Token: "s3cret",
	}, httpclient.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// everywhere runs fn with an assistant over a local service, speaking the
// newest protocol, and over a server's, speaking the one before it.
func everywhere(t *testing.T, fn func(t *testing.T, a *assistant)) {
	t.Run("local", func(t *testing.T) { fn(t, connect(t, localService(t), "")) })
	t.Run("server", func(t *testing.T) { fn(t, connect(t, remoteService(t), "2025-11-25")) })
}

// call calls a tool and returns its reply's text and whether it is marked
// as an error.
func (a *assistant) call(tool string, args object) (text string, isError bool) {
	a.t.Helper()
	r, err := a.session.CallTool(a.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		a.t.Fatalf("%s: %v", tool, err)
	}
	if len(r.Content) != 1 || r.StructuredContent != nil {
		a.t.Fatalf("%s: reply = %+v, want one text", tool, r)
	}
	return r.Content[0].(*mcp.TextContent).Text, r.IsError
}

// ask calls a tool that must work, and returns its reply.
func (a *assistant) ask(tool string, args object) object {
	a.t.Helper()
	text, isError := a.call(tool, args)
	if isError {
		a.t.Fatalf("%s(%v) failed: %s", tool, args, text)
	}
	return a.read(text)
}

func (a *assistant) read(text string) object {
	a.t.Helper()
	var out object
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		a.t.Fatalf("reply %q: %v", text, err)
	}
	return out
}

// fails calls a tool that must fail, saying each of want.
func (a *assistant) fails(tool string, args object, want ...string) {
	a.t.Helper()
	text, isError := a.call(tool, args)
	if !isError {
		a.t.Errorf("%s(%v) = %s, want an error", tool, args, text)
	}
	for _, w := range want {
		if !strings.Contains(strings.ReplaceAll(text, `\"`, `"`), w) {
			a.t.Errorf("%s(%v) failed with %s, want it to say %q", tool, args, text, w)
		}
	}
}

// list returns an array of reply as objects.
func list(reply object, key string) []object {
	var out []object
	items, _ := reply[key].([]any)
	for _, i := range items {
		out = append(out, i.(object))
	}
	return out
}

// titles returns the titles of reply's tasks.
func titles(reply object) []string {
	out := []string{}
	for _, t := range list(reply, "tasks") {
		out = append(out, t["title"].(string))
	}
	return out
}

func wantJSON(t *testing.T, what string, got, want any) {
	t.Helper()
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var w any
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, w) {
		g, _ := json.Marshal(got, json.Deterministic(true))
		b, _ := json.Marshal(w, json.Deterministic(true))
		t.Errorf("%s =\n%s\nwant\n%s", what, g, b)
	}
}

func must[T any](v T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// work is a collection with a column of every type, and three tasks.
type work struct {
	todo.Collection
	done, client, est, due, meeting, size, tags, status todo.Column
	proposal, invoice, call                             todo.Task
}

func option(labels ...string) []todo.Option {
	var out []todo.Option
	for _, l := range labels {
		out = append(out, todo.Option{Label: l})
	}
	return out
}

func newWork(t *testing.T, svc todo.Service) work {
	t.Helper()
	ctx := t.Context()
	w := work{Collection: must(svc.CreateCollection(ctx, "Work"))(t)}
	w.done = must(svc.ListColumns(ctx, w.ID))(t)[0]
	add := func(c todo.Column) todo.Column {
		t.Helper()
		c.CollectionID = w.ID
		return must(svc.AddColumn(ctx, c))(t)
	}
	w.client = add(todo.Column{Name: "Client", Type: todo.TypeText})
	w.est = add(todo.Column{Name: "Est", Type: todo.TypeNumber})
	w.due = add(todo.Column{Name: "Due", Type: todo.TypeDate})
	w.meeting = add(todo.Column{Name: "Meeting", Type: todo.TypeDate, HasTime: true})
	w.size = add(todo.Column{Name: "Size", Type: todo.TypeSelect, Options: option("Small", "Large")})
	w.tags = add(todo.Column{Name: "Tags", Type: todo.TypeMultiSelect, Options: option("Deep work", "Errand")})
	w.status = add(todo.Column{Name: "Status", Type: todo.TypeStatus})
	create := func(title, body string, v map[todo.ColumnID]todo.Value) todo.Task {
		t.Helper()
		return must(svc.CreateTask(ctx, todo.Task{CollectionID: w.ID, Title: title, Body: body, Values: v}, todo.QueryOptions{}))(t)
	}
	w.proposal = create("Write proposal", "Ask Émile\nabout the budget", map[todo.ColumnID]todo.Value{
		w.client.ID: todo.Text("Acme"), w.est.ID: todo.Number(2.5), w.due.ID: todo.NewDate(2026, 12, 18),
		w.meeting.ID: todo.NewDateTime(2026, 12, 16, 14, 30), w.size.ID: todo.Select(w.size.Options[1].ID),
		w.tags.ID:   todo.MultiSelect{w.tags.Options[0].ID, w.tags.Options[1].ID},
		w.status.ID: todo.Status(w.status.Categories[1].Statuses[0].ID),
	})
	w.invoice = create("Invoice", "", map[todo.ColumnID]todo.Value{w.done.ID: todo.Checkbox(true), w.due.ID: todo.NewDate(2026, 12, 25)})
	w.call = create("Call back", "", nil)
	return w
}

// proposalValues are the proposal's as tools give and take them.
var proposalValues = object{"Client": "Acme", "Est": 2.5, "Due": "2026-12-18", "Meeting": "2026-12-16T14:30",
	"Size": "Large", "Tags": []string{"Deep work", "Errand"}, "Status": "Doing"}

func TestHandshakes(t *testing.T) {
	for _, version := range []string{"2024-11-05", "2025-06-18", "2025-11-25", "2026-07-28"} {
		a := connect(t, localService(t), version)
		if got := a.session.InitializeResult(); got.ProtocolVersion != version || !strings.HasPrefix(got.Instructions, "todomux holds") || got.ServerInfo.Name != "todomux" {
			t.Errorf("speaking %s: %+v", version, got)
		}
		if got := a.ask("list_collections", nil); got["today"] != "2026-12-15, a Tuesday" {
			t.Errorf("speaking %s: list_collections = %v", version, got)
		}
	}
}

// TestTools checks what a client decides by: the order, which must not
// change between calls, what each tool may do, and the length of it all.
func TestTools(t *testing.T) {
	a := connect(t, localService(t), "")
	tools := must(a.session.ListTools(t.Context(), nil))(t).Tools
	effects := map[string][2]bool{ // read-only, destructive
		"list_collections": {true, false}, "list_views": {true, false}, "list_canvases": {true, false}, "list_trash": {true, false},
		"read_view": {true, false}, "find_tasks": {true, false}, "read_task": {true, false},
		"add_tasks": {false, false}, "copy_tasks": {false, false}, "restore_from_trash": {false, false},
		"edit_tasks": {false, true}, "complete_tasks": {false, true}, "delete_tasks": {false, true},
		"delete_for_good": {false, true}, "empty_trash": {false, true},
		"create_collection": {false, false}, "add_columns": {false, false},
		"edit_collection": {false, true}, "edit_columns": {false, true}, "edit_options": {false, true}, "change_column_type": {false, true},
		"create_views": {false, false}, "duplicate_views": {false, false}, "edit_views": {false, true}, "delete_views": {false, true},
		"create_canvases": {false, false}, "edit_canvases": {false, true}, "delete_canvases": {false, true},
		"delete_collections": {false, true}, "delete_columns": {false, true}, "delete_options": {false, true},
		"list_settings": {true, false}, "edit_settings": {false, true}, "set_locks": {false, true},
	}
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
		want, ok := effects[tool.Name]
		an := tool.Annotations
		if !ok || an.ReadOnlyHint != want[0] || *an.DestructiveHint != want[1] || an.IdempotentHint || *an.OpenWorldHint || an.Title == "" {
			t.Errorf("%s: annotations = %+v, want read-only %v, destructive %v and never idempotent", tool.Name, an, want[0], want[1])
		}
		if len(tool.Description) > 2048 {
			t.Errorf("%s: its description is %d characters long", tool.Name, len(tool.Description))
		}
		props, _ := tool.InputSchema.(object)["properties"].(object)
		for name, p := range props {
			if p := p.(object); p["description"] == nil && p["items"] == nil {
				t.Errorf("%s: argument %s has no description", tool.Name, name)
			}
			if tool.Name == "edit_collection" && name == "default_body" {
				wantJSON(t, "the type of default_body", p.(object)["type"], []string{"string", "null"})
			}
		}
	}
	if len(names) != len(effects) {
		t.Errorf("tools = %q, want %d", names, len(effects))
	}
	var again []string
	for _, tool := range must(a.session.ListTools(t.Context(), nil))(t).Tools {
		again = append(again, tool.Name)
	}
	if !slices.IsSorted(names) || !slices.Equal(names, again) {
		t.Errorf("tools = %q, then %q; want one order", names, again)
	}
	in := a.session.InitializeResult().Instructions
	if first, _, _ := strings.Cut(in, "\n"); len(first) > 512 || len(in) > 4096 {
		t.Errorf("the instructions are %d characters long, their first paragraph %d; want at most 4096 and 512", len(in), len(first))
	}
}
