package cli_test

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/wire"
)

// served starts a server with one collection, Work, on a machine of its
// own, returning it and its database.
func served(t *testing.T) (serving, string) {
	t.Helper()
	h := newHarness(t)
	h.env["TODOMUX_TOKEN"] = token
	createCollections(t, h.service(h.defaultDB()), "Work")
	return h.serve("--listen", "127.0.0.1:0"), h.defaultDB()
}

func (h *harness) configFile() string {
	return filepath.Join(h.home, ".config", "todomux", "config.json")
}

func (h *harness) wantNoDatabase() {
	h.t.Helper()
	if _, err := os.Stat(filepath.Dir(h.defaultDB())); err == nil {
		h.t.Error("a database, or a directory for one, was made")
	}
}

// TestSourceOfTasks shows which of the server and the local database a
// launch uses, for a command and the app alike.
func TestSourceOfTasks(t *testing.T) {
	const here, there = "local", "server"
	tests := []struct {
		name string
		// file, env and args may hold SERVER and DB.
		file   string
		env    map[string]string
		args   []string
		source string
	}{
		{"nothing set", `{}`, nil, nil, here},
		{"file", `{"server": "SERVER"}`, nil, nil, there},
		{"env", `{}`, map[string]string{"TODOMUX_SERVER": "SERVER"}, nil, there},
		{"flag", `{}`, nil, []string{"--server", "SERVER"}, there},
		{"flag beats env and file", `{"server": "http://127.0.0.1:1"}`, map[string]string{"TODOMUX_SERVER": "http://127.0.0.1:2"}, []string{"--server", "SERVER"}, there},
		{"env beats file", `{"server": "http://127.0.0.1:1"}`, map[string]string{"TODOMUX_SERVER": "SERVER"}, nil, there},
		{"empty env turns the file's off", `{"server": "SERVER"}`, map[string]string{"TODOMUX_SERVER": ""}, nil, here},
		{"--server beats a configured db", `{"db": "DB"}`, map[string]string{"TODOMUX_DB": "DB"}, []string{"--server", "SERVER"}, there},
		{"a configured server beats a configured db", `{"server": "SERVER"}`, map[string]string{"TODOMUX_DB": "DB"}, nil, there},
		{"--db beats the file's server", `{"server": "SERVER"}`, nil, []string{"--db", "DB"}, here},
		{"--db beats env's server", `{}`, map[string]string{"TODOMUX_SERVER": "SERVER"}, []string{"--db", "DB"}, here},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, serverDB := served(t)
			h := newHarness(t)
			fill := strings.NewReplacer("SERVER", s.url, "DB", h.defaultDB()).Replace
			h.env["TODOMUX_TOKEN"] = token
			for k, v := range tt.env {
				h.env[k] = fill(v)
			}
			h.writeConfig(h.configFile(), fill(tt.file))
			var args []string
			for _, a := range tt.args {
				args = append(args, fill(a))
			}
			if tt.source == here {
				createCollections(t, h.service(h.defaultDB()), "Home")
			}

			wantSuccess(t, h.run(append([]string{"add", "Task"}, args...)...))
			if tt.source == there {
				if got := taskCounts(t, h.service(serverDB)); got["Work"] != 1 {
					t.Errorf("the server's tasks = %v, want the one added", got)
				}
				h.wantNoDatabase()
			} else if got := taskCounts(t, h.service(h.defaultDB())); got["Home"] != 1 {
				t.Errorf("the local tasks = %v, want the one added", got)
			}

			wantSuccess(t, h.run(args...))
			if !h.tuiRan {
				t.Error("the app didn't run")
			}
			if tt.source == there {
				h.wantNoDatabase()
			}
		})
	}
}

// TestServerErrors are launches that must stop with one clear line, and
// without falling back to a local database.
func TestServerErrors(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := "http://" + ln.Addr().String()
	ln.Close()
	api := func(version int) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, `{"api": %d, "app": "1.2.3"}`, version)
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	real, _ := served(t)

	tests := []struct {
		name, url, file, env string // file and env give the token
		want                 []string
	}{
		{"unreachable", nobody, token, "", []string{"can't reach the todomux server at " + nobody, "connection refused"}},
		{"no token", real.url, "", "", []string{"the todomux server at " + real.url + " needs its token", "CONFIG", "TODOMUX_TOKEN"}},
		{"wrong token in file", real.url, "hunter2", "", []string{"the todomux server at " + real.url + " refused the token from config file CONFIG"}},
		{"wrong token in env", real.url, token, "hunter2", []string{"refused the token from environment variable TODOMUX_TOKEN"}},
		{"newer server", api(wire.APIVersion + 1), token, "", []string{"1.2.3", "update this todomux"}},
		{"older server", api(-1), token, "", []string{"1.2.3", "update todomux on the server"}},
		{"something else", api(0), token, "", []string{"something else seems to answer there"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, args := range [][]string{{}, {"add", "Task"}} {
				h := newHarness(t)
				h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q, "token": %q}`, tt.url, tt.file))
				if tt.env != "" {
					h.env["TODOMUX_TOKEN"] = tt.env
				}
				r := h.run(args...)
				for _, want := range append(tt.want, tt.url) {
					wantFailure(t, r, strings.ReplaceAll(want, "CONFIG", h.configFile()))
				}
				for _, secret := range []string{token, "hunter2"} {
					if strings.Contains(r.stdout+r.stderr, secret) {
						t.Errorf("the output holds a token: %q", r.stderr)
					}
				}
				if h.tuiRan {
					t.Error("the app ran")
				}
				h.wantNoDatabase()
			}
		})
	}
}

func TestServerSettingErrors(t *testing.T) {
	tests := []struct {
		name, file, env string
		args            []string
		want            string
	}{
		{"both flags", `{}`, "", []string{"--server", "http://nas:8636", "--db", "/x.db"}, "--server and --db can't go together"},
		{"empty flag", `{"server": "http://nas:8636"}`, "", []string{"--server", ""}, "--server needs a URL"},
		{"no scheme", `{}`, "", []string{"--server", "nas:8636"}, `flag --server: key "server": want a URL such as http://nas:8636`},
		{"no port", `{"server": "http://nas"}`, "", nil, `key "server": the port is missing`},
		{"https", `{}`, "https://nas:8636", nil, `environment variable TODOMUX_SERVER: key "server": a todomux server speaks http, not https`},
		{"wrong type", `{"server": 8636}`, "", nil, `key "server": want a URL in quotes`},
		{"secret in URL", `{"server": "http://me:hunter2@nas:8636"}`, "", nil, "no user name or password"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(h.configFile(), tt.file)
			if tt.env != "" {
				h.env["TODOMUX_SERVER"] = tt.env
			}
			r := h.run(tt.args...)
			wantFailure(t, r, tt.want)
			if strings.Contains(r.stderr, "hunter2") {
				t.Errorf("stderr holds a password: %q", r.stderr)
			}
			h.wantNoDatabase()
		})
	}
}

// TestServeIsAlwaysLocal shows that a machine set up as a client can still
// serve its own database.
func TestServeIsAlwaysLocal(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_TOKEN"] = token
	h.env["TODOMUX_SERVER"] = "http://127.0.0.1:1"
	s := h.serve("--listen", "127.0.0.1:0")
	if status, body := s.do("POST", wire.CreateCollection.Path(), `{"name":"Work"}`, token); status != http.StatusOK {
		t.Fatalf("creating a collection = %d %s", status, body)
	}
	if got := taskCounts(t, h.service(h.defaultDB())); len(got) != 1 {
		t.Errorf("local collections = %v, want Work", got)
	}

	other := newHarness(t)
	other.env["TODOMUX_TOKEN"] = token
	wantFailure(t, other.run("serve", "--server", "http://nas:8636"), "choose the database with --db")
	other.wantNoDatabase()
}

func TestConfigWithServer(t *testing.T) {
	const url = "http://nas:8636"
	h := newHarness(t)
	h.writeConfig(h.configFile(), `{"server": "`+url+`/", "db": "/my.db"}`)

	show := func(args ...string) string {
		t.Helper()
		r := h.run(append([]string{"config", "show"}, args...)...)
		wantSuccess(t, r)
		lines := strings.SplitN(r.stdout, "\n", 3)
		return strings.Join(strings.Fields(lines[0]+" | "+lines[1]), " ")
	}
	if got, want := show(), "db /my.db (file; not used, as server is set) | server "+url+"/ (file)"; got != want {
		t.Errorf("config show = %s\nwant %s", got, want)
	}
	if got, want := show("--db", "/flag.db"), "db /flag.db (flag --db) | server not set (flag --db)"; got != want {
		t.Errorf("config show --db = %s\nwant %s", got, want)
	}

	r := h.run("config", "path")
	wantSuccess(t, r)
	if want := "server:   " + url + "/ (used instead of the database)\n"; !strings.HasSuffix(r.stdout, want) {
		t.Errorf("config path = %s\nwant it to end %s", r.stdout, want)
	}
}

// TestClientKeepsItsOwnSettings shows that the last canvas and the Settings
// menu's changes stay on this machine.
func TestClientKeepsItsOwnSettings(t *testing.T) {
	s, _ := served(t)
	h := newHarness(t)
	h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q, "token": %q}`, s.url, token))
	h.inTUI = func(o cli.TUIOptions) {
		if err := o.RememberCanvas("Errands"); err != nil {
			t.Error(err)
		}
		if cfg, err := o.Settings.Set("week_start", "sunday"); err != nil || cfg.Server != s.url {
			t.Errorf("Set = server %q, %v; want the server kept", cfg.Server, err)
		}
	}
	wantSuccess(t, h.run())
	h.inTUI = nil
	wantSuccess(t, h.run())
	if h.tuiOpts.Canvas != "Errands" || h.tuiOpts.Config.WeekStart != "sunday" {
		t.Errorf("next launch: canvas %q and week start %q, want Errands and sunday", h.tuiOpts.Canvas, h.tuiOpts.Config.WeekStart)
	}
	h.wantNoDatabase()
}
