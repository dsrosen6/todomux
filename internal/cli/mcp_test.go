package cli_test

import (
	"bytes"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/wire"
)

// assistantHost is a machine whose todomux is at the returned path.
func assistantHost(t *testing.T, dir string) (*daemon.Host, string) {
	t.Helper()
	binary := filepath.Join(dir, "my apps", "todomux")
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return &daemon.Host{OS: "linux", Invoked: binary, Executable: binary}, binary
}

// TestMCP checks how it starts and ends; what it says in between is tested
// on the real binary, at the root of the module.
func TestMCP(t *testing.T) {
	h := newHarness(t)
	h.stdin = strings.NewReader("")
	if r := h.run("mcp"); r != (result{}) {
		t.Errorf("with its input at an end: %+v, want nothing said and success", r)
	}
	h.stdin = nil
	wantFailure(t, h.run("mcp"), "there is no standard input")
}

// startMCP starts `todomux mcp` with args for an assistant. call calls a tool
// of it, and stop ends it and returns what it did, but for its replies.
func (h *harness) startMCP(args ...string) (call func(tool string) (reply string, isError bool), stop func() result) {
	h.t.Helper()
	stdin, toServer := io.Pipe()
	fromServer, stdout := io.Pipe()
	var stderr bytes.Buffer
	code := make(chan int, 1)
	go func() {
		defer stdout.Close()
		code <- cli.Execute(h.t.Context(), cli.Environment{
			Args:      append([]string{"mcp"}, args...),
			LookupEnv: func(k string) (string, bool) { v, ok := h.env[k]; return v, ok },
			Stdin:     stdin,
			Stdout:    stdout,
			Stderr:    &stderr,
		}, nil)
	}()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).
		Connect(h.t.Context(), &mcp.IOTransport{Reader: fromServer, Writer: toServer}, nil)
	if err != nil {
		h.t.Fatalf("initialize: %v", err)
	}
	if tools, err := session.ListTools(h.t.Context(), nil); err != nil || len(tools.Tools) == 0 {
		h.t.Fatalf("ListTools = %v, %v", tools, err)
	}
	call = func(tool string) (string, bool) {
		h.t.Helper()
		r, err := session.CallTool(h.t.Context(), &mcp.CallToolParams{Name: tool})
		if err != nil {
			h.t.Fatal(err)
		}
		return r.Content[0].(*mcp.TextContent).Text, r.IsError
	}
	return call, func() result {
		h.t.Helper()
		if err := session.Close(); err != nil {
			h.t.Error(err)
		}
		return result{code: <-code, stderr: stderr.String()}
	}
}

// newerDatabase has the database at path, which it makes if there is none,
// record a migration this todomux doesn't have, or no longer do so.
func (h *harness) newerDatabase(path string, newer bool) {
	h.t.Helper()
	change := "DELETE FROM goose_db_version WHERE version_id = 999"
	if newer {
		h.service(path)
		change = "INSERT INTO goose_db_version (version_id, is_applied) VALUES (999, 1)"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		h.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(change); err != nil {
		h.t.Fatal(err)
	}
}

// TestMCPWithoutTasks shows that an assistant is told why the tasks can't be
// opened and what to do about it, and gets them once that is done, from the
// same process.
func TestMCPWithoutTasks(t *testing.T) {
	s, _ := served(t)
	good := s.code()
	nobody := nowhere(t)
	config := func(format string, args ...any) func(h *harness) {
		return func(h *harness) { h.writeConfig(h.configFile(), fmt.Sprintf(format, args...)) }
	}
	remove := func(h *harness) {
		if err := os.Remove(h.configFile()); err != nil {
			h.t.Fatal(err)
		}
	}
	const asks = "opens it on this machine with `todomux`, which asks for one."
	for _, tt := range []struct {
		name       string
		args       []string
		spoil, fix func(h *harness)
		// want is what a call says, ~ being the home directory, and
		// stderr what the first line there starts with.
		want   []string
		stderr string
		// has is a collection there is once it is fixed, if any.
		has string
	}{
		{name: "config file that isn't JSON", spoil: config(`{"token": "hunter2" "server": %q}`, good), fix: config(`{"server": %q}`, good),
			want: []string{"Config file ~/.config/todomux/config.json: it isn't valid JSON", "The user has to correct that file."}, stderr: "config file ~/.config", has: "Work"},
		{name: "token that isn't quoted", spoil: config(`{"token": hunter2}`), fix: remove,
			want: []string{"it isn't valid JSON"}, stderr: "config file ~"},
		{name: "code that isn't quoted", spoil: config(`{"server": %s}`, good), fix: remove,
			want: []string{"it isn't valid JSON"}, stderr: "config file ~"},
		{name: "code cut short", spoil: config(`{"server": %q}`, good[:len(good)-5]), fix: config(`{"server": %q}`, good),
			want: []string{"the connection code isn't complete", "Get one on the server with `todomux serve code`", asks}, stderr: "config file ~", has: "Work"},
		{name: "refused token", spoil: config(`{"server": %q}`, codeFor(t, s.home, s.addr, "hunter2")), fix: config(`{"server": %q}`, good),
			want: []string{"The todomux server on nas refused the token in the connection code from config file ~", "Get a new code with `todomux serve code`.", asks}, stderr: "the todomux server on nas refused the token", has: "Work"},
		{name: "unreachable server", spoil: config(`{"server": %q}`, codeFor(t, s.home, nobody, token)), fix: config(`{"server": %q}`, good),
			want: []string{"Can't reach the todomux server on nas", nobody, "Check with `todomux serve status` on the server.", asks}, stderr: "can't reach the todomux server on nas", has: "Work"},
		{name: "server from the environment", spoil: func(h *harness) { h.env["TODOMUX_SERVER"] = codeFor(t, s.home, s.addr, "hunter2") },
			want: []string{"refused the token", "The code comes from the environment variable TODOMUX_SERVER, so a new one has to go there."}, stderr: "the todomux server on nas refused the token"},
		{name: "bad variable", spoil: func(h *harness) { h.env["TODOMUX_SERVER"] = "hunter2" },
			want: []string{"Environment variable TODOMUX_SERVER", "where the assistant is told how to start todomux."}, stderr: "environment variable TODOMUX_SERVER"},
		{name: "file that isn't a database",
			spoil: func(h *harness) { h.writeConfig(h.defaultDB(), strings.Repeat("not a database ", 100)) },
			fix: func(h *harness) {
				if err := os.Rename(h.defaultDB(), h.defaultDB()+".old"); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"~/.local/share/todomux/todomux.db isn't a todomux database.", "move it rather than delete it"}, stderr: "~/.local/share/todomux/todomux.db isn't"},
		{name: "chosen file that isn't a database",
			spoil: func(h *harness) {
				config(`{"db": "~/notes.txt"}`)(h)
				h.writeConfig(filepath.Join(h.home, "notes.txt"), strings.Repeat("not a database ", 100))
			},
			fix:  remove,
			want: []string{"~/notes.txt isn't a todomux database. The path comes from the config file ~/.config/todomux/config.json"}, stderr: "~/notes.txt isn't"},
		{name: "database from a newer todomux", spoil: func(h *harness) { h.newerDatabase(h.defaultDB(), true) },
			fix:  func(h *harness) { h.newerDatabase(h.defaultDB(), false) },
			want: []string{"Database ~/.local/share/todomux/todomux.db was made by a pre-release or newer todomux", "to start a new one.\n\n"}, stderr: "database ~/.local/share"},
		{name: "chosen database from a newer todomux", args: []string{"--db", "~/new.db"}, spoil: func(h *harness) { h.newerDatabase(filepath.Join(h.home, "new.db"), true) },
			fix:  func(h *harness) { h.newerDatabase(filepath.Join(h.home, "new.db"), false) },
			want: []string{"Database ~/new.db was made by a pre-release or newer todomux", "to start a new one.\n\n"}, stderr: "database ~/new.db"},
		{name: "refused token in a chosen config file", args: []string{"--config", "~/my todomux.json"},
			spoil: func(h *harness) {
				h.writeConfig(filepath.Join(h.home, "my todomux.json"), fmt.Sprintf(`{"server": %q}`, codeFor(t, s.home, s.addr, "hunter2")))
			},
			fix: func(h *harness) {
				h.writeConfig(filepath.Join(h.home, "my todomux.json"), fmt.Sprintf(`{"server": %q}`, good))
			},
			want: []string{"refused the token", "opens it on this machine with `todomux --config '~/my todomux.json'`, which asks for one."}, stderr: "the todomux server on nas refused the token", has: "Work"},
		{name: "database path with a question mark", args: []string{"--db", "~/a?b.db"}, spoil: func(h *harness) { h.writeConfig(filepath.Join(h.home, "a"), "") },
			want: []string{"The database path ~/a?b.db has a \"?\" in it", "Your tasks may be in ~/a: set the path to that file", "The path comes from the flag --db, so it has to be changed there."}, stderr: "the database path ~/a?b.db"},
		{name: "default database path with a question mark", spoil: func(h *harness) { h.env["XDG_DATA_HOME"] = filepath.Join(h.home, "a?b") },
			want: []string{"The database path ~/a?b/todomux/todomux.db has a \"?\" in it", "choose a path without a \"?\".\n\n"}, stderr: "the database path ~/a?b"},
		{name: "missing database", args: []string{"--db", "~/a b.db"}, spoil: func(*harness) {}, fix: func(h *harness) { h.service(filepath.Join(h.home, "a b.db")) },
			want: []string{"No database at ~/a b.db. The path comes from the flag --db.", "`todomux --db '~/a b.db'` makes a database there."}, stderr: "no database at ~/a b.db"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			at := func(s string) string { return strings.ReplaceAll(s, "~", h.home) }
			tt.spoil(h)
			var args []string
			for _, a := range tt.args {
				args = append(args, at(a))
			}
			call, stop := h.startMCP(args...)
			var said []string
			for _, tool := range []string{"list_collections", "list_settings", "list_collections"} {
				reply, isError := call(tool)
				if !isError {
					t.Errorf("%s = %s, want it to fail", tool, reply)
				}
				for _, want := range tt.want {
					if !strings.Contains(reply, at(want)) {
						t.Errorf("%s says %q, want %q in it", tool, reply, at(want))
					}
				}
				said = append(said, reply)
			}
			if tt.fix != nil {
				tt.fix(h)
				reply, isError := call("list_collections")
				if isError || !strings.Contains(reply, tt.has) {
					t.Errorf("once fixed, list_collections = %s, want %q", reply, tt.has)
				}
				said = append(said, reply)
			}
			if tt.fix == nil || tt.has != "" {
				h.wantNoDatabase() // in place of the server's
			}
			r := stop()
			if r.code != 0 || !strings.HasPrefix(r.stderr, at(tt.stderr)) || strings.Count(r.stderr, "\n") > 2 {
				t.Errorf("it ended with %+v, want the reason told once on stderr", r)
			}
			all := strings.Join(said, "\n") + r.stderr
			wantNoSecret(t, all)
			if strings.Contains(all, good[10:30]) {
				t.Errorf("%q holds part of the connection code", all)
			}
		})
	}
}

// TestMCPWarnsOnce shows that ignored lines are told once, though the
// configuration is read at each try.
func TestMCPWarnsOnce(t *testing.T) {
	h := newHarness(t)
	db := filepath.Join(h.home, "tasks.db")
	h.writeConfig(h.configFile(), `{"db": "`+db+`", "mouse": "loud"}`)
	call, stop := h.startMCP()
	for range 2 {
		if reply, isError := call("list_collections"); !isError {
			t.Errorf("list_collections = %s, want it to fail", reply)
		}
	}
	h.service(db)
	if reply, isError := call("list_collections"); isError {
		t.Errorf("list_collections = %s", reply)
	}
	if r := stop(); r.code != 0 || strings.Count(r.stderr, "mouse") != 1 || strings.Count(r.stderr, "no database at") != 1 {
		t.Errorf("it ended with %+v, want the warning and the reason once each", r)
	}
}

// TestMCPConfigFromPipe shows that a configuration that can be read only once
// is kept from one try to the next.
func TestMCPConfigFromPipe(t *testing.T) {
	for _, tt := range []struct{ config, want string }{
		{`{"db": "DB"}`, "No database at"},
		{`{"db": `, "it isn't valid JSON"},
	} {
		h := newHarness(t)
		db := filepath.Join(h.home, "tasks.db")
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		if _, err := io.WriteString(w, strings.ReplaceAll(tt.config, "DB", db)); err != nil {
			t.Fatal(err)
		}
		w.Close()
		call, stop := h.startMCP("--config", fmt.Sprintf("/dev/fd/%d", r.Fd()))
		for range 2 {
			if reply, isError := call("list_collections"); !isError || !strings.Contains(reply, tt.want) {
				t.Errorf("with %s, list_collections = %s, want %q", tt.config, reply, tt.want)
			}
		}
		stop()
	}
}

// setup is what `todomux mcp setup` prints, read back.
type setup struct {
	command string
	args    []string
	env     map[string]string
}

func readSetup(t *testing.T, stdout string) setup {
	t.Helper()
	_, rest, _ := strings.Cut(stdout, "\n{")
	config, rest, ok := strings.Cut(rest, "\n}\n")
	var got struct {
		MCPServers map[string]struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte("{"+config+"}"), &got); err != nil || !ok {
		t.Fatalf("no settings to paste (%v) in:\n%s", err, stdout)
	}
	s := got.MCPServers["todomux"]

	// The command for Claude Code must say the same, once a shell has
	// read it.
	_, command, _ := strings.Cut(rest, "\nclaude ")
	out, err := exec.CommandContext(t.Context(), "sh", "-c", `claude() { printf '%s\n' "$@"; }; claude `+command).Output()
	if err != nil {
		t.Fatalf("claude %s: %v", command, err)
	}
	want := []string{"mcp", "add", "--scope", "user"}
	for _, name := range slices.Sorted(maps.Keys(s.Env)) {
		want = append(want, "--env", name+"="+s.Env[name])
	}
	want = append(append(want, "--transport", "stdio", "todomux", "--", s.Command), s.Args...)
	if got := strings.Split(strings.TrimSpace(string(out)), "\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("Claude Code is given %q, want %q", got, want)
	}
	return setup{s.Command, s.Args, s.Env}
}

func TestMCPSetup(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  map[string]string
		args []string
		// config goes in the config file, where code is a connection code.
		config string
		// want are the arguments and variables, with ~ for the home
		// directory; in is what the text says of the tasks.
		want    []string
		wantEnv map[string]string
		in      string
	}{
		{name: "plain", want: []string{"mcp"}, in: "~/.local/share/todomux/todomux.db"},
		{name: "usual directories", env: map[string]string{"XDG_CONFIG_HOME": "~/.config", "XDG_DATA_HOME": "~/.local/share"},
			want: []string{"mcp"}, in: "~/.local/share/todomux/todomux.db"},
		{name: "settings from the environment", env: map[string]string{"TODOMUX_MOUSE": "false", "TODOMUX_DATE_FORMAT": "us"},
			want: []string{"mcp"}, wantEnv: map[string]string{"TODOMUX_MOUSE": "false", "TODOMUX_DATE_FORMAT": "us"}, in: "~/.local/share/todomux/todomux.db"},
		{name: "--db", args: []string{"--db", "~/a b's.db"}, want: []string{"mcp", "--db", "~/a b's.db"}, in: "a b's.db"},
		{name: "--db over a server", args: []string{"--db", "~/x.db"}, config: `{"server": "code"}`, want: []string{"mcp", "--db", "~/x.db"}, in: "~/x.db"},
		{name: "--config", args: []string{"--config", "~/other.json"}, want: []string{"mcp", "--config", "~/other.json"}, in: "~/.local"},
		{name: "database from the environment", env: map[string]string{"TODOMUX_DB": "~/env.db", "TODOMUX_WEEK_START": "sunday"},
			want: []string{"mcp"}, wantEnv: map[string]string{"TODOMUX_DB": "~/env.db", "TODOMUX_WEEK_START": "sunday"}, in: "~/env.db"},
		{name: "directories", env: map[string]string{"XDG_CONFIG_HOME": "~/conf", "XDG_DATA_HOME": "~/data"},
			want: []string{"mcp"}, wantEnv: map[string]string{"XDG_CONFIG_HOME": "~/conf", "XDG_DATA_HOME": "~/data"}, in: "~/data/todomux/todomux.db"},
		{name: "database in the file", config: `{"db": "~/file.db"}`, want: []string{"mcp"}, in: "~/file.db"},
		{name: "server", config: `{"server": "code"}`, env: map[string]string{"TODOMUX_DB": "~/env.db"}, want: []string{"mcp"}, in: "the server nas (127.0.0.1:8637)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			host, binary := assistantHost(t, h.home)
			h.host = host
			secret := setupCode(t)
			at := func(s string) string {
				return strings.ReplaceAll(strings.ReplaceAll(s, "~", h.home), `"code"`, `"`+secret+`"`)
			}
			for k, v := range tt.env {
				h.env[k] = at(v)
			}
			if tt.config != "" {
				h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), at(tt.config))
			}
			h.writeConfig(filepath.Join(h.home, "other.json"), `{}`)
			args := []string{"mcp", "setup"}
			for _, a := range tt.args {
				args = append(args, at(a))
			}
			r := h.run(args...)
			wantSuccess(t, r)
			got := readSetup(t, r.stdout)
			want := setup{command: binary}
			for _, a := range tt.want {
				want.args = append(want.args, at(a))
			}
			for k, v := range tt.wantEnv {
				if want.env == nil {
					want.env = map[string]string{}
				}
				want.env[k] = at(v)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("setup = %+v, want %+v", got, want)
			}
			if flat := strings.Join(strings.Fields(r.stdout), " "); !strings.Contains(flat, strings.Join(strings.Fields(at(tt.in)), " ")) {
				t.Errorf("setup doesn't say the tasks are %s:\n%s", at(tt.in), r.stdout)
			}
			if strings.Contains(r.stdout, "todomux_") || strings.Contains(r.stdout, "s3cret") {
				t.Errorf("setup prints the connection code:\n%s", r.stdout)
			}
			if _, err := os.Stat(h.defaultDB()); err == nil {
				t.Error("printing the setup made a database")
			}

			// The app shows the same.
			h.tuiOpts = cli.TUIOptions{}
			if tt.name == "server" {
				return // the app would connect to it
			}
			h.inTUI = func(opts cli.TUIOptions) {
				s, err := opts.Assistant()
				if err != nil || len(s.Parts) != 2 || !strings.Contains(r.stdout, s.Parts[0].Copy) || !strings.Contains(r.stdout, s.Parts[1].Copy) {
					t.Errorf("in the app, setup = %+v, %v; want what the command prints", s, err)
				}
			}
			if r := h.run(args[2:]...); r.code != 0 || !h.tuiRan {
				t.Errorf("the app didn't run: %+v", r)
			}
		})
	}
}

func TestMCPSetupErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		do   func(h *harness)
		want string
	}{
		{"server from the environment", func(h *harness) { h.env["TODOMUX_SERVER"] = setupCode(h.t) }, "TODOMUX_SERVER"},
		{"temporary binary", func(h *harness) { h.host.TempDirs = []string{h.home} }, "a temporary file"},
		{"database that moves", func(h *harness) {
			h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), `{"db": "tasks.db"}`)
		}, "absolute path"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.host, _ = assistantHost(t, h.home)
			tt.do(h)
			r := h.run("mcp", "setup")
			if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, tt.want) || strings.Contains(r.stderr, "s3cret") || strings.Contains(r.stderr, "todomux_") {
				t.Errorf("setup: %+v, want an error with %q and no secret", r, tt.want)
			}
		})
	}
}

// setupCode is a server's connection code, with the token s3cret.
func setupCode(t *testing.T) string {
	t.Helper()
	return wire.ConnectionCode{Name: "nas", Addresses: []string{"127.0.0.1:8637"}, Token: "s3cret"}.Encode()
}
