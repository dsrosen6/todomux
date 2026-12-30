package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/mcpserver"
	"github.com/dsrosen6/todomux/internal/todo"
)

// parity is how an assistant gets at one thing todomux has. TestParity
// fails for anything without an entry, so that whoever adds a feature
// decides about assistants then.
type parity struct {
	// tools are the MCP tools it is read or changed with.
	tools []string
	// later is the issue that brings what is still missing.
	later int
	// out is why an assistant doesn't get it, or not by itself.
	out string
}

func tools(names ...string) parity { return parity{tools: names} }
func out(why string) parity        { return parity{out: why} }
func later(issue int) parity       { return parity{later: issue} }

// then says that issue brings the rest.
func (p parity) then(issue int) parity {
	p.later = issue
	return p
}

// Reasons for what an assistant never gets. What is none of a method, a
// field or a setting is never listed here, and never a tool either: running
// the server, connecting to one, driving an open app, updating todomux
// (`todomux update`), which replaces todomux's binary and restarts its
// server, and backing up the database (`todomux backup`), which is about the
// machine and not the tasks. See "Assistants" in CODING_STANDARDS.md.
const (
	byName   = "an assistant names things; IDs are for programs"
	internal = "it serves the app's own screen"
)

// methodParity has the methods of [todo.Service].
var methodParity = map[string]parity{
	"CreateCollection": tools("create_collection"),
	"ListCollections":  tools("list_collections"),
	"MoveCollection":   tools("edit_collection"),
	"RenameCollection": tools("edit_collection"),
	"RenameBuiltIn":    tools("edit_collection", "create_collection"),
	"DeleteCollection": tools("delete_collections"),
	"SetDefault":       tools("edit_columns", "add_columns", "create_collection"),
	"SetBodyDefault":   tools("edit_collection", "create_collection"),
	"SetCheck":         tools("edit_collection", "create_collection"),
	"ListColumns":      tools("list_collections"),
	"AddColumn":        tools("add_columns", "create_collection"),
	"UpdateColumn":     tools("edit_columns", "edit_options", "delete_options", "change_column_type"),
	"DeleteColumn":     tools("delete_columns"),
	"ChangeColumnType": tools("change_column_type"),

	"CreateTask":      tools("add_tasks"),
	"UpdateTask":      tools("edit_tasks", "complete_tasks"),
	"GetTask":         tools("read_task"),
	"MoveTasks":       tools("edit_tasks"),
	"CopyTasks":       tools("copy_tasks"),
	"DeleteTask":      tools("delete_tasks"),
	"QueryView":       tools("read_view"),
	"QueryCollection": out("find_tasks reads a whole collection with FindTasks"),
	"FindTasks":       tools("find_tasks"),
	"MatchingViews":   tools("read_task"),

	"SaveView":      tools("create_views", "edit_views"),
	"GetView":       tools("edit_views"),
	"ListViews":     tools("list_views"),
	"MoveView":      tools("edit_views"),
	"DuplicateView": tools("duplicate_views"),
	"DeleteView":    tools("delete_views"),
	"LockView":      tools("set_locks"),

	"SaveCanvas":   tools("create_canvases", "edit_canvases"),
	"GetCanvas":    tools("edit_canvases"),
	"ListCanvases": tools("list_canvases"),
	"MoveCanvas":   tools("edit_canvases"),
	"DeleteCanvas": tools("delete_canvases"),
	"LockCanvas":   tools("set_locks"),

	"ListTrash":     tools("list_trash"),
	"Restore":       tools("restore_from_trash"),
	"DeleteForGood": tools("delete_for_good", "empty_trash"),
	"EmptyTrash":    out("empty_trash deletes what it described one by one, so nothing that came since goes with it"),

	"Subscribe": out("an assistant reads when it needs to"),
}

// fieldParity has the exported fields of the structs of package todo.
var fieldParity = map[string]parity{
	"Collection.ID":          out(byName),
	"Collection.Name":        tools("list_collections", "create_collection", "edit_collection"),
	"Collection.TitleName":   tools("list_collections", "edit_collection"),
	"Collection.CreatedName": tools("list_collections", "edit_collection"),
	"Collection.UpdatedName": tools("list_collections", "edit_collection"),
	"Collection.BodyName":    tools("list_collections", "edit_collection"),
	"Collection.TaskCount":   tools("list_collections"),
	"Collection.Defaults":    tools("list_collections", "add_tasks", "edit_columns"),
	"Collection.BodyDefault": tools("list_collections", "add_tasks", "edit_collection"),
	"Collection.Check":       tools("list_collections", "complete_tasks", "create_collection", "edit_collection"),

	"Column.ID":           out(byName),
	"Column.CollectionID": out("list_collections gives columns with their collection"),
	"Column.Name":         tools("list_collections", "add_columns", "edit_columns"),
	"Column.Type":         tools("list_collections", "add_columns", "change_column_type"),
	"Column.HasTime":      tools("list_collections", "add_columns", "change_column_type"),
	"Column.Overdue":      tools("list_collections", "add_columns", "edit_columns"),
	"Column.Options":      tools("list_collections", "add_columns", "edit_options", "delete_options"),
	"Column.Categories":   tools("list_collections", "add_columns", "edit_options", "delete_options"),
	"Option.ID":           out(byName),
	"Option.Label":        tools("list_collections", "add_columns", "edit_options"),
	"Option.Color":        tools("list_collections", "add_columns", "create_collection", "edit_options", "change_column_type"),
	"Category.ID":         out(byName),
	"Category.Name":       tools("list_collections", "add_columns", "edit_options"),
	"Category.Statuses":   tools("list_collections", "add_columns", "edit_options", "delete_options"),
	"Default.Value":       tools("list_collections", "add_columns", "edit_columns"),
	"Default.Day":         tools("list_collections", "add_columns", "edit_columns"),

	"Task.ID":           tools("read_view", "find_tasks", "read_task"),
	"Task.CollectionID": tools("read_task"),
	"Task.Title":        tools("read_view", "find_tasks", "read_task", "add_tasks", "edit_tasks"),
	"Task.Body":         tools("read_task", "add_tasks", "edit_tasks"),
	"Task.Values":       tools("read_view", "find_tasks", "read_task", "add_tasks", "edit_tasks"),
	"Task.Created":      tools("read_task"),
	"Task.Updated":      tools("read_task"),
	"TitleLine.Title":   out("the app reads pasted lines with it; an assistant gives add_tasks each title"),
	"TitleLine.Done":    out("the app reads pasted lines with it; an assistant ticks tasks with complete_tasks"),
	"TaskRun.IDs":       out("the app undoes a put with it; an assistant puts a task elsewhere with before"),
	"TaskRun.Next":      out("the app undoes a put with it; an assistant puts a task elsewhere with before"),
	"TaskPatch.Title":   tools("edit_tasks"),
	"TaskPatch.Body":    tools("edit_tasks"),
	"TaskPatch.Set":     tools("edit_tasks", "complete_tasks"),
	"TaskPatch.Clear":   tools("edit_tasks"),
	"TaskPatch.If":      out("the app undoes an edit with it; an assistant sets an old value again with edit_tasks"),
	"Date.Time":         tools("read_task", "add_tasks", "edit_tasks"),
	"Date.HasTime":      tools("read_task", "add_tasks", "edit_tasks"),

	"View.ID":         out(byName),
	"View.Name":       tools("list_views", "read_view", "create_views", "edit_views"),
	"View.Type":       tools("list_views", "create_views", "edit_views"),
	"View.Collection": tools("list_views", "create_views", "edit_views"),
	"View.Sorts":      tools("list_views", "read_view", "create_views", "edit_views"),
	"View.Columns":    tools("list_views", "read_view", "create_views", "edit_views"),
	"View.Pin":        tools("list_views", "create_views", "edit_views"),
	"View.Number":     tools("list_views", "read_view", "create_views", "edit_views"),
	"View.Filter":     tools("list_views", "read_view", "create_views", "edit_views"),
	"View.Check":      tools("list_views", "read_view", "complete_tasks", "create_views", "edit_views"),
	"View.Locked":     tools("list_views", "set_locks"),

	"ColumnEntry.Column": tools("list_views", "create_views", "edit_views"),
	"ColumnEntry.Hidden": tools("list_views", "create_views", "edit_views"),
	"ColumnEntry.Width":  tools("list_views", "create_views", "edit_views"),
	"ColumnEntry.Wrap":   tools("list_views", "create_views", "edit_views"),

	"NumberSettings.Aggregate": tools("list_views", "read_view", "create_views", "edit_views"),
	"NumberSettings.Column":    tools("list_views", "read_view", "create_views", "edit_views"),
	"NumberSettings.Title":     tools("list_views", "create_views", "edit_views"),
	"NumberSettings.Prefix":    tools("list_views", "create_views", "edit_views"),
	"NumberSettings.Suffix":    tools("list_views", "create_views", "edit_views"),
	"NumberSettings.Style":     tools("list_views", "create_views", "edit_views"),

	"Check.Column":         tools("list_collections", "list_views", "complete_tasks", "create_collection", "edit_collection", "create_views", "edit_views"),
	"Check.Status":         tools("list_collections", "list_views", "complete_tasks", "create_collection", "edit_collection", "create_views", "edit_views"),
	"Check.Category":       tools("list_collections", "list_views", "complete_tasks", "create_collection", "edit_collection", "create_views", "edit_views"),
	"Filter.Join":          tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Filter.Conditions":    tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Column":     tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Op":         tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Text":       tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Number":     tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Date":       tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Labels":     tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Condition.Group":      tools("find_tasks", "list_views", "create_views", "edit_views"),
	"DateOperand.Day":      tools("find_tasks", "list_views", "create_views", "edit_views"),
	"DateOperand.Relative": tools("find_tasks", "list_views", "create_views", "edit_views"),
	"DateOperand.Offset":   tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Sort.Column":          tools("find_tasks", "list_views", "create_views", "edit_views"),
	"Sort.Desc":            tools("find_tasks", "list_views", "create_views", "edit_views"),

	"TaskQuery.Filter": tools("find_tasks"),
	"TaskQuery.Sorts":  tools("find_tasks"),
	"TaskQuery.Search": tools("find_tasks"),

	"ViewResult.View":       tools("read_view"),
	"ViewResult.Collection": tools("read_view"),
	"ViewResult.Columns":    tools("read_view"),
	"ViewResult.Tasks":      tools("read_view", "find_tasks"),
	"ViewResult.Hidden":     tools("read_view", "find_tasks"),
	"ViewResult.Number":     tools("read_view"),
	"ViewColumn.Column":     tools("read_view"),
	"ViewColumn.Hidden":     out("read_view leaves hidden columns out, as the widget does"),

	"QueryOptions.Zone":      out("it is the zone of the machine todomux runs on"),
	"QueryOptions.WeekStart": out("it is the machine's own setting"),

	"Canvas.ID":                out(byName),
	"Canvas.Name":              tools("list_canvases", "create_canvases", "edit_canvases"),
	"Canvas.Root":              tools("list_canvases", "create_canvases", "edit_canvases"),
	"Canvas.Locked":            tools("list_canvases", "set_locks"),
	"Split.Dir":                tools("list_canvases", "create_canvases", "edit_canvases"),
	"Split.Ratio":              tools("list_canvases", "create_canvases", "edit_canvases"),
	"Split.A":                  tools("list_canvases", "create_canvases", "edit_canvases"),
	"Split.B":                  tools("list_canvases", "create_canvases", "edit_canvases"),
	"WidgetNode.ViewID":        tools("list_canvases", "create_canvases", "edit_canvases"),
	"WidgetNode.TitleOverride": tools("list_canvases", "create_canvases", "edit_canvases"),
	"WidgetNode.Trashed":       tools("list_canvases", "create_canvases", "edit_canvases"),

	"TrashRef.Kind":             tools("list_trash", "restore_from_trash", "delete_for_good"),
	"TrashRef.ID":               tools("list_trash", "restore_from_trash", "delete_for_good"),
	"TrashEntry.TrashRef":       tools("list_trash"),
	"TrashEntry.Name":           tools("list_trash"),
	"TrashEntry.Collection":     out("list_trash names it: CollectionName"),
	"TrashEntry.CollectionName": tools("list_trash"),
	"TrashEntry.Deleted":        tools("list_trash"),
	"TrashEntry.DaysLeft":       tools("list_trash"),
	"TrashEntry.Tasks":          tools("list_trash", "delete_for_good", "empty_trash"),
	"TrashEntry.Views":          tools("list_trash", "delete_for_good", "empty_trash"),
	"TrashEntry.ViewNames":      out("a tool given the name of one of them says where it is and how to bring it back"),
	"Trashed.TrashRef":          out("it is the store's record of what list_trash shows"),
	"Trashed.Name":              out("it is the store's record of what list_trash shows"),
	"Trashed.Collection":        out("it is the store's record of what list_trash shows"),
	"Trashed.Deleted":           out("it is the store's record of what list_trash shows"),
	"Trashed.Tasks":             out("it is the store's record of what list_trash shows"),
	"Trashed.WithCollection":    out("it is the store's record of what list_trash shows"),

	"TaskLine.Number": out("add_tasks takes a list of tasks, not text to split into lines"),
	"TaskLine.Title":  out("add_tasks takes a list of tasks, not text to split into lines"),
	"TaskLine.Done":   out("add_tasks takes a list of tasks, not text to split into lines"),

	"Event.Kind":         out(internal),
	"Event.CollectionID": out(internal),
	"Event.TaskIDs":      out(internal),
	"Event.ViewID":       out(internal),
	"Event.CanvasID":     out(internal),
}

// settingParity has the settings of the Settings menu, by key.
var settingParity = map[string]parity{
	"week_start":       tools("list_settings", "edit_settings"),
	"keymap":           tools("list_settings", "edit_settings"),
	"vim_modes":        tools("list_settings", "edit_settings"),
	"mouse":            tools("list_settings", "edit_settings"),
	"date_format":      tools("list_settings", "edit_settings"),
	"time_format":      tools("list_settings", "edit_settings"),
	"theme":            tools("list_settings", "edit_settings"),
	"dark_theme":       tools("list_settings", "edit_settings"),
	"light_theme":      tools("list_settings", "edit_settings"),
	"dim_unfocused":    tools("list_settings", "edit_settings"),
	"number_style":     tools("list_settings", "edit_settings"),
	"scrollbar_size":   tools("list_settings", "edit_settings"),
	"scroll_indicator": tools("list_settings", "edit_settings"),
	"column_markers":   tools("list_settings", "edit_settings"),
	"table_dividers":   tools("list_settings", "edit_settings"),
	"table_lines":      tools("list_settings", "edit_settings"),
	"paint_background": tools("list_settings", "edit_settings"),
	"done_linger":      tools("list_settings", "edit_settings"),
	"task_page_size":   tools("list_settings", "edit_settings"),
	"browser_size":     tools("list_settings", "edit_settings"),
	"updates":          tools("list_settings", "edit_settings"),
}

// TestParity checks that everything todomux has is either in a tool or
// left out for a reason, and that every tool is for something.
func TestParity(t *testing.T) {
	have := toolNames(t)
	for _, c := range []struct {
		what    string
		things  []string
		entries map[string]parity
	}{
		{"method of todo.Service", serviceMethods(), methodParity},
		{"field of package todo", todoFields(t, filepath.Join("internal", "todo")), fieldParity},
		{"setting of the Settings menu", menuSettings(t), settingParity},
	} {
		if len(c.things) == 0 {
			t.Errorf("found no %s", c.what)
		}
		for _, problem := range disparity(c.what, c.things, c.entries, have) {
			t.Error(problem)
		}
	}

	// A method's entry must be true: the server calls just those that some
	// tool is for.
	called := methodsCalled(t, filepath.Join("internal", "mcpserver"))
	for _, name := range serviceMethods() {
		if p := methodParity[name]; called[name] != (len(p.tools) > 0) {
			t.Errorf("internal/mcpserver calls todo.Service.%s: %t, but its entry in parity_test.go is %+v", name, called[name], p)
		}
	}

	used := map[string]bool{}
	for _, entries := range []map[string]parity{methodParity, fieldParity, settingParity} {
		for _, p := range entries {
			for _, name := range p.tools {
				used[name] = true
			}
		}
	}
	for _, name := range have {
		if !used[name] {
			t.Errorf("no entry in parity_test.go names the tool %s", name)
		}
	}
}

// disparity says what is wrong with entries as the parity of things, each
// a what, when the MCP server has the tools called have.
func disparity(what string, things []string, entries map[string]parity, have []string) []string {
	var problems []string
	for _, thing := range things {
		p, ok := entries[thing]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s is a new %s: give assistants a tool for it in internal/mcpserver, or say in parity_test.go why they don't get it", thing, what))
		case len(p.tools) == 0 && p.later == 0 && p.out == "":
			problems = append(problems, fmt.Sprintf("the entry of %s says nothing", thing))
		case p.out != "" && (len(p.tools) > 0 || p.later != 0):
			problems = append(problems, fmt.Sprintf("the entry of %s has it both left out and not", thing))
		}
		for _, name := range p.tools {
			if !slices.Contains(have, name) {
				problems = append(problems, fmt.Sprintf("the entry of %s names the tool %s, which there isn't", thing, name))
			}
		}
	}
	for _, thing := range slices.Sorted(maps.Keys(entries)) {
		if !slices.Contains(things, thing) {
			problems = append(problems, fmt.Sprintf("there is an entry for %s, which is no %s", thing, what))
		}
	}
	return problems
}

func TestDisparity(t *testing.T) {
	have := []string{"read"}
	for _, tt := range []struct {
		name    string
		things  []string
		entries map[string]parity
		want    string // in the only problem, or "" for none
	}{
		{"covered", []string{"A", "B", "C"}, map[string]parity{"A": tools("read").then(38), "B": later(38), "C": out("why")}, ""},
		{"new", []string{"A", "New"}, map[string]parity{"A": tools("read")}, "New is a new thing"},
		{"gone", nil, map[string]parity{"Old": tools("read")}, "Old, which is no thing"},
		{"no such tool", []string{"A"}, map[string]parity{"A": tools("write")}, "write, which there isn't"},
		{"empty", []string{"A"}, map[string]parity{"A": {}}, "says nothing"},
		{"both", []string{"A"}, map[string]parity{"A": {tools: have, out: "why"}}, "left out and not"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := disparity("thing", tt.things, tt.entries, have)
			if tt.want == "" && len(got) > 0 || tt.want != "" && (len(got) != 1 || !strings.Contains(got[0], tt.want)) {
				t.Errorf("disparity = %q, want one with %q", got, tt.want)
			}
		})
	}
}

// toolNames returns the MCP server's tools.
func toolNames(t *testing.T) []string {
	t.Helper()
	clientEnd, serverEnd := mcp.NewInMemoryTransports()
	open := func(context.Context) (mcpserver.Tasks, error) { return mcpserver.Tasks{Service: localtest.New(t)}, nil }
	server, err := mcpserver.New(t.Context(), open, mcpserver.Options{}).Connect(t.Context(), serverEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var names []string
	for tool, err := range client.Tools(t.Context(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	return names
}

func serviceMethods() []string {
	var names []string
	for m := range reflect.TypeFor[todo.Service]().Methods() {
		names = append(names, m.Name)
	}
	return names
}

// methodsCalled returns the names of the methods called on a field called
// svc in the package in dir.
func methodsCalled(t *testing.T, dir string) map[string]bool {
	t.Helper()
	called := map[string]bool{}
	for _, f := range sources(t, dir) {
		for n := range ast.Preorder(f) {
			method, ok := n.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			if svc, ok := method.X.(*ast.SelectorExpr); ok && svc.Sel.Name == "svc" {
				called[method.Sel.Name] = true
			}
		}
	}
	return called
}

// sources parses the files of the package in dir, less its tests.
func sources(t *testing.T, dir string) []*ast.File {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return files
}

// todoFields returns the exported fields of dir's exported structs, as
// "Task.Title". An embedded struct goes by its name.
func todoFields(t *testing.T, dir string) []string {
	t.Helper()
	var fields []string
	for _, f := range sources(t, dir) {
		for n := range ast.Preorder(f) {
			spec, ok := n.(*ast.TypeSpec)
			if !ok || !spec.Name.IsExported() {
				continue
			}
			s, ok := spec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range s.Fields.List {
				names := field.Names
				if id, ok := field.Type.(*ast.Ident); ok && len(names) == 0 {
					names = []*ast.Ident{id}
				}
				if len(names) == 0 {
					t.Errorf("%s embeds something this test doesn't understand", spec.Name.Name)
				}
				for _, name := range names {
					if name.IsExported() {
						fields = append(fields, spec.Name.Name+"."+name.Name)
					}
				}
			}
		}
	}
	return fields
}

// menuSettings returns the keys of the settings the app's Settings menu
// shows.
func menuSettings(t *testing.T) []string {
	t.Helper()
	home := t.TempDir()
	var keys []string
	var stderr strings.Builder
	code := cli.Execute(t.Context(), cli.Environment{
		Stdout: &stderr, Stderr: &stderr,
		LookupEnv: func(k string) (string, bool) { return home, k == "HOME" },
	}, func(_ context.Context, _ todo.Service, opts cli.TUIOptions) error {
		for _, s := range opts.Settings.List() {
			keys = append(keys, s.Key)
		}
		return nil
	})
	if code != 0 {
		t.Fatalf("todomux exited with %d: %s", code, stderr.String())
	}
	return keys
}
