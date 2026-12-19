package cli_test

import (
	"encoding/json/v2"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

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
	h.env["TODOMUX_SERVER"] = "nonsense"
	if r := h.run("mcp"); r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "TODOMUX_SERVER") {
		t.Errorf("with a bad server: %+v, want an error and not the local tasks", r)
	}
	h.env["TODOMUX_SERVER"] = setupCode(t)
	if r := h.run("mcp"); r.code != 1 || r.stdout != "" || strings.Contains(r.stderr, "s3cret") {
		t.Errorf("with a server that isn't there: %+v, want an error and not the local tasks", r)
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
