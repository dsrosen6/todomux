package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// result is what one CLI run produced.
type result struct {
	code           int
	stdout, stderr string
}

// harness runs the CLI in-process with an environment rooted in a temp dir.
type harness struct {
	t    *testing.T
	home string
	env  map[string]string
	// tuiRan reports whether the TUI runner was called, and tuiOpts
	// what it was given.
	tuiRan  bool
	tuiOpts cli.TUIOptions
	// inTUI, if set, runs as the TUI.
	inTUI func(cli.TUIOptions)
	// stdin is what is typed, and host the machine, for the commands
	// that need them.
	stdin io.Reader
	host  *daemon.Host
	// stdinTerminal says that stdin is a terminal.
	stdinTerminal bool
	// ctx is what a signal ends, or nil for the test's.
	ctx context.Context
	// releases is the address of the releases, or empty for none.
	releases string
	// terminal is the one stdout is, or nil for a pipe.
	terminal *cli.Terminal
}

func newHarness(t *testing.T) *harness {
	home := t.TempDir()
	return &harness{t: t, home: home, env: map[string]string{"HOME": home}}
}

func (h *harness) run(args ...string) result {
	h.t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Environment{
		Args: args,
		LookupEnv: func(k string) (string, bool) {
			v, ok := h.env[k]
			return v, ok
		},
		Stdin:  h.stdin,
		Stdout: &stdout,
		Stderr: &stderr,
		Host:   h.host,

		Releases: h.releases,

		StdinTerminal: h.stdinTerminal,

		Terminal: func() *cli.Terminal { return h.terminal },
	}
	runTUI := func(_ context.Context, _ todo.Service, opts cli.TUIOptions) error {
		h.tuiRan, h.tuiOpts = true, opts
		if h.inTUI != nil {
			h.inTUI(opts)
		}
		return nil
	}
	ctx := h.ctx
	if ctx == nil {
		ctx = h.t.Context()
	}
	code := cli.Execute(ctx, env, runTUI)
	return result{code, stdout.String(), stderr.String()}
}

// defaultDB is the database path when no XDG variable, env var or flag
// overrides it.
func (h *harness) defaultDB() string {
	return filepath.Join(h.home, ".local", "share", "todomux", "todomux.db")
}

// service opens the database at path directly, for arranging and checking
// data around a CLI run.
func (h *harness) service(path string) todo.Service {
	h.t.Helper()
	store, err := sqlite.Open(h.t.Context(), path)
	if err != nil {
		h.t.Fatalf("sqlite.Open: %v", err)
	}
	h.t.Cleanup(func() { store.Close() })
	return local.New(store)
}

func (h *harness) writeConfig(path, content string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func taskCounts(t *testing.T, svc todo.Service) map[string]int {
	t.Helper()
	cs, err := svc.ListCollections(t.Context())
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	counts := map[string]int{}
	for _, c := range cs {
		counts[c.Name] = c.TaskCount
	}
	return counts
}

func createCollections(t *testing.T, svc todo.Service, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := svc.CreateCollection(t.Context(), n); err != nil {
			t.Fatalf("CreateCollection(%q): %v", n, err)
		}
	}
}

func wantSuccess(t *testing.T, r result) {
	t.Helper()
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q; want success", r.code, r.stderr)
	}
}

func wantFailure(t *testing.T, r result, msg string) {
	t.Helper()
	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, msg) {
		t.Errorf("stderr = %q, want it to contain %q", r.stderr, msg)
	}
	if n := strings.Count(r.stderr, "\n"); n != 1 {
		t.Errorf("stderr has %d lines, want the error printed once: %q", n, r.stderr)
	}
}

func TestAddToOnlyCollection(t *testing.T) {
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Groceries")

	r := h.run("add", "Buy milk")
	wantSuccess(t, r)
	if r.stdout != "" {
		t.Errorf("stdout = %q, want nothing", r.stdout)
	}
	if got := taskCounts(t, h.service(h.defaultDB())); got["Groceries"] != 1 {
		t.Errorf("task counts = %v, want Groceries: 1", got)
	}
}

func TestAddChoosesCollectionIgnoringCase(t *testing.T) {
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Groceries", "Work")

	wantSuccess(t, h.run("add", "Report", "-c", "work"))
	wantSuccess(t, h.run("add", "Milk", "--collection", "GROCERIES"))

	got := taskCounts(t, h.service(h.defaultDB()))
	if got["Work"] != 1 || got["Groceries"] != 1 {
		t.Errorf("task counts = %v, want one task in each", got)
	}
}

// TestAddAppliesDefaults shows that a task added from the command line
// starts with its collection's defaults, relative days resolved with the
// configured week start.
func TestAddAppliesDefaults(t *testing.T) {
	h := newHarness(t)
	h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), `{"week_start": "sunday"}`)
	svc := h.service(h.defaultDB())
	ctx := t.Context()
	c, err := svc.CreateCollection(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	notes, err := svc.AddColumn(ctx, todo.Column{CollectionID: c.ID, Name: "Memo", Type: todo.TypeText})
	if err != nil {
		t.Fatal(err)
	}
	review, err := svc.AddColumn(ctx, todo.Column{CollectionID: c.ID, Name: "Review", Type: todo.TypeDate})
	if err != nil {
		t.Fatal(err)
	}
	for id, d := range map[todo.ColumnID]todo.Default{notes.ID: {Value: todo.Text("from the CLI")}, review.ID: {Day: "this week"}} {
		if _, err := svc.SetDefault(ctx, id, d); err != nil {
			t.Fatal(err)
		}
	}

	wantSuccess(t, h.run("add", "Report"))

	v, err := svc.SaveView(ctx, todo.View{Name: "Work", Type: todo.ViewTable, Collection: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	r, err := svc.QueryView(ctx, v.ID, todo.QueryOptions{})
	if err != nil || len(r.Tasks) != 1 {
		t.Fatalf("QueryView = %+v, %v; want one task", r.Tasks, err)
	}
	sunday, _ := todo.ParseDay("this week", time.Now(), time.Sunday)
	got := r.Tasks[0].Values
	if got[notes.ID] != todo.Text("from the CLI") || got[review.ID] != sunday {
		t.Errorf("added task values = %v, want Memo %q and Review %v (the week starting Sunday)", got, "from the CLI", sunday)
	}
}

// wantFirstStart checks that svc holds what the app's first launch makes,
// with the titles in Inbox, and nothing else.
func wantFirstStart(t *testing.T, svc todo.Service, titles ...string) {
	t.Helper()
	if got, want := taskCounts(t, svc), map[string]int{"Inbox": len(titles)}; !maps.Equal(got, want) {
		t.Fatalf("task counts = %v, want %v", got, want)
	}
	views := must[[]todo.View](t)(svc.ListViews(t.Context()))
	if len(views) != 1 || views[0].Name != "Inbox" || views[0].Type != todo.ViewChecklist {
		t.Fatalf("views = %+v, want only a Checklist called Inbox", views)
	}
	canvases := must[[]todo.Canvas](t)(svc.ListCanvases(t.Context()))
	if len(canvases) != 1 || canvases[0].Name != "Main" || canvases[0].Root != todo.Node(todo.WidgetNode{ViewID: views[0].ID}) {
		t.Fatalf("canvases = %+v, want only Main showing Inbox", canvases)
	}
	shown := must[todo.ViewResult](t)(svc.QueryView(t.Context(), views[0].ID, todo.QueryOptions{}))
	var got []string
	for _, task := range shown.Tasks {
		got = append(got, task.Title)
	}
	if !reflect.DeepEqual(got, titles) {
		t.Errorf("Inbox shows %q, want %q", got, titles)
	}
}

func TestFirstAddMakesInbox(t *testing.T) {
	for _, args := range [][]string{nil, {"-c", "inbox"}, {"-c", " INBOX "}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			h := newHarness(t)
			wantSuccess(t, h.run(append([]string{"add", "Buy milk"}, args...)...))
			wantFirstStart(t, h.service(h.defaultDB()), "Buy milk")

			wantSuccess(t, h.run(append([]string{"add", "Buy eggs"}, args...)...))
			wantFirstStart(t, h.service(h.defaultDB()), "Buy milk", "Buy eggs")
		})
	}
}

func TestFirstAddOnAServer(t *testing.T) {
	far := newHarness(t)
	far.env["TODOMUX_TOKEN"] = token
	server := far.serve("--listen", "127.0.0.1:0")
	h := newHarness(t)
	h.env["TODOMUX_SERVER"] = server.code()
	if got := taskCounts(t, far.service(far.defaultDB())); len(got) != 0 {
		t.Fatalf("serve made collections: %v", got)
	}

	wantFailure(t, h.run("add", "Report", "-c", "Work"), "no collections yet")
	wantSuccess(t, h.run("add", "Buy milk"))
	wantFirstStart(t, far.service(far.defaultDB()), "Buy milk")
	h.wantNoDatabase()
}

// TestAddWithCollectionsInTrash shows that only what isn't in the Trash
// counts, and that a canvas left from before stays as it is.
func TestAddWithCollectionsInTrash(t *testing.T) {
	h := newHarness(t)
	wantSuccess(t, h.run("add", "Old"))
	svc := h.service(h.defaultDB())
	old := must[[]todo.Collection](t)(svc.ListCollections(t.Context()))[0]
	if err := svc.DeleteCollection(t.Context(), old.ID); err != nil {
		t.Fatal(err)
	}
	before := must[[]todo.Canvas](t)(svc.ListCanvases(t.Context()))

	work := must[todo.Collection](t)(svc.CreateCollection(t.Context(), "Work"))
	if err := svc.DeleteCollection(t.Context(), work.ID); err != nil {
		t.Fatal(err)
	}
	const inTrash = `collection "Work" is in the Trash and can be restored from there`
	wantFailure(t, h.run("add", "New", "-c", "work"), inTrash)
	wantSuccess(t, h.run("add", "New"))
	wantFailure(t, h.run("add", "Newer", "-c", "Work"), inTrash)
	wantFailure(t, h.run("show", "-c", "Work"), inTrash)
	if got, want := taskCounts(t, svc), map[string]int{"Inbox": 1}; !maps.Equal(got, want) {
		t.Errorf("task counts = %v, want %v", got, want)
	}
	if views := must[[]todo.View](t)(svc.ListViews(t.Context())); len(views) != 1 || views[0].Name != "Inbox" {
		t.Errorf("views = %+v, want only Inbox", views)
	}
	if after := must[[]todo.Canvas](t)(svc.ListCanvases(t.Context())); !reflect.DeepEqual(after, before) {
		t.Errorf("canvases = %+v, want them as they were: %+v", after, before)
	}
}

func TestAddErrors(t *testing.T) {
	tests := []struct {
		name        string
		collections []string
		args        []string
		want        string
	}{
		{"no collections, -c", nil, []string{"add", "Milk", "-c", "Work"}, "no collections yet: 'todomux add' without -c creates one called Inbox"},
		{"no collections, empty title", nil, []string{"add", "  "}, "task title is empty"},
		{"several without -c", []string{"Groceries", "Work"}, []string{"add", "Milk"}, "choose one with -c: Groceries, Work"},
		{"unknown -c", []string{"Groceries"}, []string{"add", "Milk", "-c", "Home"}, `no collection named "Home"; collections: Groceries`},
		{"empty title", []string{"Groceries"}, []string{"add", "  "}, "task title is empty"},
		{"no title", []string{"Groceries"}, []string{"add"}, `give the task's title, as in 'todomux add "Buy milk"'`},
		{"title not quoted", []string{"Groceries"}, []string{"add", "Buy", "milk"}, `give the task's title as one argument, in quotes, as in 'todomux add "Buy milk"': got 2`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			createCollections(t, h.service(h.defaultDB()), tt.collections...)

			wantFailure(t, h.run(tt.args...), tt.want)

			counts := taskCounts(t, h.service(h.defaultDB()))
			if len(counts) != len(tt.collections) {
				t.Errorf("collections after a failed add = %v, want only %q", counts, tt.collections)
			}
			for name, n := range counts {
				if n != 0 {
					t.Errorf("collection %s has %d tasks after a failed add, want 0", name, n)
				}
			}
		})
	}
}

func TestAddUsesDBFromFlagEnvAndFile(t *testing.T) {
	tests := []struct {
		name  string
		setup func(h *harness, db string) []string // returns extra args
	}{
		{"flag", func(h *harness, db string) []string { return []string{"--db", db} }},
		{"env", func(h *harness, db string) []string { h.env["TODOMUX_DB"] = db; return nil }},
		{"file", func(h *harness, db string) []string {
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), `{"db": "`+db+`"}`)
			return nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			db := filepath.Join(t.TempDir(), "other.db")
			createCollections(t, h.service(db), "Groceries")

			wantSuccess(t, h.run(append([]string{"add", "Milk"}, tt.setup(h, db)...)...))

			if got := taskCounts(t, h.service(db)); got["Groceries"] != 1 {
				t.Errorf("task counts in %s = %v, want Groceries: 1", db, got)
			}
		})
	}
}

func TestConfigPath(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string // added to HOME
		args []string
		want func(home string) string
	}{
		{
			name: "defaults",
			want: func(home string) string {
				return "config:   " + home + "/.config/todomux/config.json\n" +
					"database: " + home + "/.local/share/todomux/todomux.db\n" +
					"state:    " + home + "/.local/state/todomux/state.json\n"
			},
		},
		{
			name: "XDG variables",
			env:  map[string]string{"XDG_CONFIG_HOME": "/xdg/config", "XDG_DATA_HOME": "/xdg/data", "XDG_STATE_HOME": "/xdg/state"},
			want: func(string) string {
				return "config:   /xdg/config/todomux/config.json\n" +
					"database: /xdg/data/todomux/todomux.db\n" +
					"state:    /xdg/state/todomux/state.json\n"
			},
		},
		{
			name: "relative XDG variables are ignored",
			env:  map[string]string{"XDG_CONFIG_HOME": "rel/config"},
			want: func(home string) string {
				return "config:   " + home + "/.config/todomux/config.json\n" +
					"database: " + home + "/.local/share/todomux/todomux.db\n" +
					"state:    " + home + "/.local/state/todomux/state.json\n"
			},
		},
		{
			name: "flags",
			args: []string{"--config", "~/other.json", "--db", "/data/my.db"},
			want: func(home string) string {
				return "config:   " + home + "/other.json\n" +
					"database: /data/my.db\n" +
					"state:    " + home + "/.local/state/todomux/state.json\n"
			},
		},
		{
			name: "env db",
			env:  map[string]string{"TODOMUX_DB": "/env/my.db"},
			want: func(home string) string {
				return "config:   " + home + "/.config/todomux/config.json\n" +
					"database: /env/my.db\n" +
					"state:    " + home + "/.local/state/todomux/state.json\n"
			},
		},
		{
			name: "flag beats env",
			env:  map[string]string{"TODOMUX_DB": "/env/my.db"},
			args: []string{"--db", "/flag/my.db"},
			want: func(home string) string {
				return "config:   " + home + "/.config/todomux/config.json\n" +
					"database: /flag/my.db\n" +
					"state:    " + home + "/.local/state/todomux/state.json\n"
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			for k, v := range tt.env {
				h.env[k] = v
			}
			h.writeConfig(filepath.Join(h.home, "other.json"), `{}`)
			args := []string{"config", "path"}
			for _, a := range tt.args {
				args = append(args, strings.Replace(a, "~", h.home, 1))
			}
			r := h.run(args...)
			wantSuccess(t, r)
			if want := tt.want(h.home); r.stdout != want {
				t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
			}
		})
	}
}

func TestConfigFileBeatsDefaultAndEnvBeatsFile(t *testing.T) {
	h := newHarness(t)
	cfg := filepath.Join(h.home, "custom.json")
	h.writeConfig(cfg, `{"db": "/file/my.db"}`)

	r := h.run("config", "path", "--config", cfg)
	wantSuccess(t, r)
	if !strings.Contains(r.stdout, "database: /file/my.db\n") {
		t.Errorf("stdout = %q, want the database from the file", r.stdout)
	}

	h.env["TODOMUX_DB"] = "/env/my.db"
	r = h.run("config", "path", "--config", cfg)
	wantSuccess(t, r)
	if !strings.Contains(r.stdout, "database: /env/my.db\n") {
		t.Errorf("stdout = %q, want the database from the env var", r.stdout)
	}

	// A ~ that no shell saw is the home directory still, not a directory
	// called ~ in the current one.
	delete(h.env, "TODOMUX_DB")
	h.writeConfig(cfg, `{"db": "~/tasks/my.db"}`)
	r = h.run("config", "path", "--config", cfg)
	wantSuccess(t, r)
	if want := "database: " + filepath.Join(h.home, "tasks", "my.db") + "\n"; !strings.Contains(r.stdout, want) {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
}

// TestConfigThatStopsTodomux is what is too wrong to go on without: which
// tasks there are, the token, and a file that can't be read.
func TestConfigThatStopsTodomux(t *testing.T) {
	tests := []struct {
		name    string
		content string
		env     map[string]string
		want    []string
	}{
		{"bad value type", `{"db": 5, "colour": "red"}`, nil, []string{"config file ", `key "db"`, "want a file path"}},
		{"empty value", `{"db": ""}`, nil, []string{"config file ", `key "db"`, "want a file path"}},
		{"empty env value", `{}`, map[string]string{"TODOMUX_DB": ""}, []string{"environment variable TODOMUX_DB", `key "db"`, "want a file path"}},
		{"bad token", `{"token": "hunter2 hunter2"}`, nil, []string{"config file ", `key "token": want a string of printable ASCII`}},
		{"bad token from env", `{}`, map[string]string{"TODOMUX_TOKEN": "hunter2 hunter2"}, []string{"environment variable TODOMUX_TOKEN", `key "token"`}},
		{"malformed JSON", `{"db": `, nil, []string{"config file ", "config.json: it isn't valid JSON (unexpected end of JSON input)"}},
		{"not an object", `["db"]`, nil, []string{"config file ", `config.json: it must be a JSON object, such as {"week_start": "sunday"}`}},
		{"more after the object", `{"mouse": true} {}`, nil, []string{"config file ", "it isn't valid JSON (invalid character '{' after top-level value)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			maps.Copy(h.env, tt.env)
			h.writeConfig(h.configFile(), tt.content)
			for _, args := range [][]string{{"config", "path"}, {"config", "show"}, {"add", "Milk"}, {}} {
				r := h.run(args...)
				for _, w := range tt.want {
					wantFailure(t, r, w)
				}
				if tt.env == nil {
					wantFailure(t, r, h.configFile())
				}
				if strings.Contains(r.stderr, "hunter2") {
					t.Errorf("stderr holds the token: %q", r.stderr)
				}
			}
			if h.tuiRan {
				t.Error("the TUI ran despite an invalid config")
			}
		})
	}
}

func TestKeymapConfig(t *testing.T) {
	h := newHarness(t)
	h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"),
		`{"keymap": "standard", "keys": {"task.add": ["n", "+"], "widget.zoom": [], "canvas.split-right": ["ctrl+w v"]}}`)
	h.env["TODOMUX_KEYS"] = `{"app.quit": ["x"]}` // env doesn't set keys: ignored
	wantSuccess(t, h.run())

	k := h.tuiOpts.Config.Bindings
	if k.Name() != "standard" {
		t.Errorf("keymap = %q, want standard", k.Name())
	}
	checklist := []keymap.Context{keymap.Checklist, keymap.List, keymap.Widget, keymap.Canvas, keymap.Base, keymap.Global}
	for action, want := range map[keymap.Action][]string{
		keymap.AddTask:    {"n", "+"},
		keymap.SplitRight: {"ctrl+w v"},
		keymap.Quit:       {"q", "ctrl+c"},
		keymap.Zoom:       nil,
	} {
		if got := k.KeysFor(action, checklist); !reflect.DeepEqual(got, want) {
			t.Errorf("KeysFor(%s) = %q, want %q", action, got, want)
		}
	}
}

func TestDefaultKeymap(t *testing.T) {
	h := newHarness(t)
	wantSuccess(t, h.run())
	if !reflect.DeepEqual(h.tuiOpts.Config.Bindings.Bindings(), keymap.Standard().Bindings()) {
		t.Error("with no config, the TUI didn't get the standard keymap")
	}
}

func TestDateAndTimeFormats(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		env        map[string]string
		date, time string
	}{
		{name: "defaults", content: `{}`, date: "iso", time: "24h"},
		{name: "file", content: `{"date_format": "us", "time_format": "12h"}`, date: "us", time: "12h"},
		{name: "eu", content: `{"date_format": "eu"}`, date: "eu", time: "24h"},
		{
			name:    "env over file",
			content: `{"date_format": "us", "time_format": "12h"}`,
			env:     map[string]string{"TODOMUX_DATE_FORMAT": "eu", "TODOMUX_TIME_FORMAT": "24h"},
			date:    "eu", time: "24h",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			maps.Copy(h.env, tt.env)
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), tt.content)
			wantSuccess(t, h.run())
			if h.tuiOpts.Config.DateFormat != tt.date || h.tuiOpts.Config.TimeFormat != tt.time {
				t.Errorf("the TUI got date_format %q and time_format %q, want %q and %q",
					h.tuiOpts.Config.DateFormat, h.tuiOpts.Config.TimeFormat, tt.date, tt.time)
			}
		})
	}
}

func TestNumberStyle(t *testing.T) {
	tests := []struct {
		name    string
		content string
		env     string
		want    string
	}{
		{"Default", `{}`, "", "solid"},
		{"File", `{"number_style": "plain"}`, "", "plain"},
		{"EnvBeatsFile", `{"number_style": "plain"}`, "solid", "solid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), tt.content)
			if tt.env != "" {
				h.env["TODOMUX_NUMBER_STYLE"] = tt.env
			}
			wantSuccess(t, h.run())
			if got := h.tuiOpts.Config.NumberStyle; got != tt.want {
				t.Errorf("the TUI got number_style %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWeekStart(t *testing.T) {
	tests := []struct {
		name    string
		content string
		env     string
		want    string
		day     time.Weekday
	}{
		{"Default", `{}`, "", "monday", time.Monday},
		{"File", `{"week_start": "sunday"}`, "", "sunday", time.Sunday},
		{"EnvBeatsFile", `{"week_start": "sunday"}`, "monday", "monday", time.Monday},
		{"Env", `{}`, "sunday", "sunday", time.Sunday},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), tt.content)
			if tt.env != "" {
				h.env["TODOMUX_WEEK_START"] = tt.env
			}
			wantSuccess(t, h.run())
			cfg := h.tuiOpts.Config
			if cfg.WeekStart != tt.want || cfg.Weekday() != tt.day {
				t.Errorf("the TUI got week_start %q (%s), want %q (%s)", cfg.WeekStart, cfg.Weekday(), tt.want, tt.day)
			}
		})
	}
}

func TestMissingConfigFileIsFine(t *testing.T) {
	h := newHarness(t)
	wantSuccess(t, h.run("config", "path"))
	wantSuccess(t, h.run("add", "Milk"))
}

// TestBlankConfigFile takes a file with nothing in it for one without
// settings, which the Settings menu can then write to.
func TestBlankConfigFile(t *testing.T) {
	for _, content := range []string{"", " \n\t\n"} {
		h := newHarness(t)
		h.writeConfig(h.configFile(), content)
		wantSuccess(t, h.run("add", "Milk"))
		s := settingsOf(t, h, "") // as it is
		if _, err := s.Set("date_format", "us"); err != nil {
			t.Fatal(err)
		}
		if got, want := readFile(t, h.configFile()), "{\n  \"date_format\": \"us\"\n}\n"; got != want {
			t.Errorf("after %q, the file is %q, want %q", content, got, want)
		}
	}
}

func TestBareLaunchRunsTUI(t *testing.T) {
	h := newHarness(t)
	wantSuccess(t, h.run())
	if !h.tuiRan {
		t.Error("bare todomux didn't run the TUI")
	}
	if _, err := os.Stat(h.defaultDB()); err != nil {
		t.Errorf("first launch didn't create the database: %v", err)
	}
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"--version", "version"} {
		r := newHarness(t).run(arg)
		wantSuccess(t, r)
		if r.stdout != "todomux version dev\n" {
			t.Errorf("%s: stdout = %q, want %q", arg, r.stdout, "todomux version dev\n")
		}
	}
}

// TestCompletion prints a script for each shell that asks todomux in the way
// that the scripts already installed do.
func TestCompletion(t *testing.T) {
	h := newHarness(t)
	for shell, registers := range map[string]string{
		"bash": "complete -o default -F __start_todomux todomux",
		"zsh":  "compdef _todomux todomux",
		"fish": "complete -c todomux",
	} {
		r := h.run("completion", shell)
		wantSuccess(t, r)
		wantIn(t, r.stdout, registers, "__complete ")
		r = h.run("completion", shell, "--no-descriptions")
		wantSuccess(t, r)
		wantIn(t, r.stdout, registers, "__completeNoDesc ")
	}
	for _, ask := range []string{"__complete", "__completeNoDesc"} {
		r := h.run(ask, "completion", "")
		var got []string
		for l := range strings.Lines(r.stdout) {
			name, _, _ := strings.Cut(strings.TrimSpace(l), "\t")
			got = append(got, name)
		}
		if want := []string{"bash", "fish", "zsh", ":4"}; r.code != 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s offers %q, want %q", ask, got, want)
		}
	}
}

func TestCompletionHelp(t *testing.T) {
	h := newHarness(t)
	r := h.run("completion", "--help")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "~/.bashrc", "source <(todomux completion bash)", "~/.zshrc", "source <(todomux completion zsh)",
		"todomux completion fish > ~/.config/fish/completions/todomux.fish")
	if strings.Contains(strings.ToLower(r.stdout), "powershell") {
		t.Errorf("the help offers PowerShell:\n%s", r.stdout)
	}
	r = h.run("completion", "zsh", "--help")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "source <(todomux completion zsh)")
	if strings.Contains(r.stdout, "bash") {
		t.Errorf("the help for zsh is about bash too:\n%s", r.stdout)
	}
}

func TestUnknownCommand(t *testing.T) {
	for _, args := range [][]string{{"bogus"}, {"config", "bogus"}, {"completion", "bogus"}, {"completion", "powershell"}, {"version", "bogus"}} {
		r := newHarness(t).run(args...)
		wantFailure(t, r, fmt.Sprintf("unknown command %q", args[len(args)-1]))
		if r.stdout != "" {
			t.Errorf("%v: stdout = %q, want nothing", args, r.stdout)
		}
	}
	for _, group := range []string{"config", "completion"} {
		r := newHarness(t).run(group)
		wantSuccess(t, r)
		wantIn(t, r.stdout, "Available Commands:")
	}
}
