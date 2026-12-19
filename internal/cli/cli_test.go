package cli_test

import (
	"bytes"
	"context"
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

		Terminal: func() *cli.Terminal { return h.terminal },
	}
	runTUI := func(_ context.Context, _ todo.Service, opts cli.TUIOptions) error {
		h.tuiRan, h.tuiOpts = true, opts
		if h.inTUI != nil {
			h.inTUI(opts)
		}
		return nil
	}
	code := cli.Execute(h.t.Context(), env, runTUI)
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
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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

func TestAddErrors(t *testing.T) {
	tests := []struct {
		name        string
		collections []string
		args        []string
		want        string
	}{
		{"no collections", nil, []string{"add", "Milk"}, "no collections yet: run todomux to create one"},
		{"several without -c", []string{"Groceries", "Work"}, []string{"add", "Milk"}, "choose one with -c: Groceries, Work"},
		{"unknown -c", []string{"Groceries"}, []string{"add", "Milk", "-c", "Home"}, `no collection named "Home"; collections: Groceries`},
		{"empty title", []string{"Groceries"}, []string{"add", "  "}, "task title is empty"},
		{"no title", []string{"Groceries"}, []string{"add"}, "accepts 1 arg(s), received 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			createCollections(t, h.service(h.defaultDB()), tt.collections...)

			wantFailure(t, h.run(tt.args...), tt.want)

			for name, n := range taskCounts(t, h.service(h.defaultDB())) {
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
			args: []string{"--config", "/etc/todomux.json", "--db", "/data/my.db"},
			want: func(home string) string {
				return "config:   /etc/todomux.json\n" +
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
			r := h.run(append([]string{"config", "path"}, tt.args...)...)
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
}

func TestStrictConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		content string
		env     map[string]string
		want    []string
	}{
		{
			name:    "unknown key",
			content: `{"db": "/x.db", "colour": "red"}`,
			want:    []string{"config file ", `unknown key "colour"`, "known keys: db"},
		},
		{
			name:    "bad value type",
			content: `{"db": 5}`,
			want:    []string{"config file ", `key "db"`, "want a file path"},
		},
		{
			name:    "empty value",
			content: `{"db": ""}`,
			want:    []string{"config file ", `key "db"`, "want a file path"},
		},
		{
			name:    "empty env value",
			content: `{}`,
			env:     map[string]string{"TODOMUX_DB": ""},
			want:    []string{"environment variable TODOMUX_DB", `key "db"`, "want a file path"},
		},
		{
			name:    "unknown keymap",
			content: `{"keymap": "emacs"}`,
			want:    []string{"config file ", `key "keymap"`, `"emacs"`, "want one of standard"},
		},
		{
			name:    "unknown keymap from env",
			content: `{}`,
			env:     map[string]string{"TODOMUX_KEYMAP": "emacs"},
			want:    []string{"environment variable TODOMUX_KEYMAP", `key "keymap"`, "want one of standard"},
		},
		{
			name:    "keys not an object",
			content: `{"keys": ["a"]}`,
			want:    []string{"config file ", `key "keys"`, "want an object mapping action names to lists of keys"},
		},
		{
			name:    "keys value not a list",
			content: `{"keys": {"task.add": "n"}}`,
			want:    []string{"config file ", `key "keys"`, "want an object mapping action names to lists of keys"},
		},
		{
			name:    "unknown action",
			content: `{"keys": {"task.add": ["n"], "task.frobnicate": ["f"]}}`,
			want:    []string{"config file ", `unknown action "task.frobnicate"`},
		},
		{
			name:    "bad key",
			content: `{"keys": {"task.add": ["hyperspace+n"]}}`,
			want:    []string{"config file ", "task.add", `unknown key "hyperspace+n"`},
		},
		{
			name:    "conflicting keys",
			content: `{"keys": {"task.add": ["space"]}}`,
			want:    []string{"config file ", `"space" in checklist is already bound`, `"space" in table is already bound`},
		},
		{
			name:    "bad date format",
			content: `{"date_format": "ISO"}`,
			want:    []string{"config file ", `key "date_format"`, "want one of iso, us, eu"},
		},
		{
			name:    "bad date format type",
			content: `{"date_format": 1}`,
			want:    []string{"config file ", `key "date_format"`, "want one of iso, us, eu"},
		},
		{
			name:    "bad time format",
			content: `{"time_format": "am/pm"}`,
			want:    []string{"config file ", `key "time_format"`, "want one of 24h, 12h"},
		},
		{
			name:    "bad time format env",
			content: `{}`,
			env:     map[string]string{"TODOMUX_TIME_FORMAT": "12"},
			want:    []string{"environment variable TODOMUX_TIME_FORMAT", `key "time_format"`, "want one of 24h, 12h"},
		},
		{
			name:    "bad week_start",
			content: `{"week_start": "Monday"}`,
			want:    []string{"config file ", `key "week_start"`, `got "Monday"`, "want one of monday, sunday"},
		},
		{
			name:    "bad week_start env value",
			content: `{}`,
			env:     map[string]string{"TODOMUX_WEEK_START": "saturday"},
			want:    []string{"environment variable TODOMUX_WEEK_START", `key "week_start"`, "want one of monday, sunday"},
		},
		{
			name:    "bad number_style",
			content: `{"number_style": "huge"}`,
			want:    []string{"config file ", `key "number_style"`, `got "huge"`, "want one of solid, thin, plain"},
		},
		{
			name:    "bad number_style env value",
			content: `{}`,
			env:     map[string]string{"TODOMUX_NUMBER_STYLE": "Big"},
			want:    []string{"environment variable TODOMUX_NUMBER_STYLE", `key "number_style"`, "want one of solid, thin, plain"},
		},
		{
			name:    "malformed JSON",
			content: `{"db": `,
			want:    []string{"config file "},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			for k, v := range tt.env {
				h.env[k] = v
			}
			cfg := filepath.Join(h.home, ".config", "todomux", "config.json")
			h.writeConfig(cfg, tt.content)

			for _, args := range [][]string{{"config", "path"}, {"add", "Milk"}, {}} {
				r := h.run(args...)
				for _, w := range append(tt.want, cfg) {
					if tt.env != nil && w == cfg {
						continue // an env error names the variable, not the file
					}
					wantFailure(t, r, w)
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
	checklist := []keymap.Context{keymap.Checklist, keymap.List, keymap.Widget, keymap.Canvas, keymap.Global}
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
	wantSuccess(t, h.run("config", "path", "--config", filepath.Join(h.home, "nope.json")))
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
	r := newHarness(t).run("--version")
	wantSuccess(t, r)
	if r.stdout != "todomux version dev\n" {
		t.Errorf("stdout = %q, want %q", r.stdout, "todomux version dev\n")
	}
}

func TestCompletion(t *testing.T) {
	r := newHarness(t).run("completion", "zsh")
	wantSuccess(t, r)
	if !strings.Contains(r.stdout, "compdef") {
		t.Errorf("completion zsh output doesn't look like a zsh completion script")
	}
}

func TestUnknownCommand(t *testing.T) {
	wantFailure(t, newHarness(t).run("frobnicate"), `unknown command "frobnicate"`)
}
