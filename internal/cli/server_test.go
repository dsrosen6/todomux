package cli_test

import (
	"errors"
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
	elsewhere := wire.ConnectionCode{Addresses: []string{"127.0.0.1:1"}, Token: token}.Encode()
	tests := []struct {
		name string
		// file, env and args may hold DB and the codes SERVER and
		// ELSEWHERE, where nothing answers.
		file   string
		env    map[string]string
		args   []string
		source string
	}{
		{"nothing set", `{}`, nil, nil, here},
		{"file", `{"server": "SERVER"}`, nil, nil, there},
		{"env", `{}`, map[string]string{"TODOMUX_SERVER": "SERVER"}, nil, there},
		{"env beats file", `{"server": "ELSEWHERE"}`, map[string]string{"TODOMUX_SERVER": "SERVER"}, nil, there},
		{"empty env turns the file's off", `{"server": "SERVER"}`, map[string]string{"TODOMUX_SERVER": ""}, nil, here},
		{"the token here is another server's", `{"server": "SERVER", "token": "a-token-of-my-own"}`, nil, nil, there},
		{"a configured server beats a configured db", `{"server": "SERVER"}`, map[string]string{"TODOMUX_DB": "DB"}, nil, there},
		{"--db beats the file's server", `{"server": "SERVER"}`, nil, []string{"--db", "DB"}, here},
		{"--db beats env's server", `{}`, map[string]string{"TODOMUX_SERVER": "SERVER"}, []string{"--db", "DB"}, here},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, serverDB := served(t)
			h := newHarness(t)
			fill := strings.NewReplacer("SERVER", s.code(), "ELSEWHERE", elsewhere, "DB", h.defaultDB()).Replace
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
// one of advice where there is some, without falling back to a local database.
func TestServerErrors(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := ln.Addr().String()
	ln.Close()
	real, _ := served(t)
	other, _ := served(t)
	code := func(s *httptest.Server) string {
		return wire.ConnectionCode{Name: "nas", Addresses: []string{s.Listener.Addr().String()}, Fingerprint: wire.FingerprintOf(s.Certificate()), Token: token}.Encode()
	}
	api := func(version int) string {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, `{"api": %d, "app": "1.2.3"}`, version)
		}))
		t.Cleanup(s.Close)
		return code(s)
	}

	tests := []struct {
		name, code string
		want       []string
		advice     string
	}{
		{"unreachable", codeFor(t, real.home, nobody, token), []string{"can't reach the todomux server on nas: no answer from " + nobody, "connection refused"},
			"Connection refused means that a machine answered there, but no todomux server is running on it. Check with 'todomux serve status' on the server."},
		{"another server there", codeFor(t, real.home, other.addr, token), []string{"can't reach the todomux server on nas: a different server answered at " + other.addr + ", so nothing was sent to it"},
			"If yours was set up again, get a new code from it. Otherwise, check the address."},
		{"token changed", codeFor(t, real.home, real.addr, "hunter2"), []string{"the todomux server on nas refused the token in the connection code from SOURCE"},
			"It has changed there since. Get a new code with 'todomux serve code'."},
		{"newer server", api(wire.APIVersion + 1), []string{"1.2.3", "update this todomux"}, ""},
		{"older server", api(-1), []string{"1.2.3", "update todomux on the server"}, ""},
		{"something else", api(0), []string{"something else seems to answer there"}, ""},
	}
	for _, tt := range tests {
		for _, source := range []string{"file", "env"} {
			t.Run(tt.name+" from "+source, func(t *testing.T) {
				for _, args := range [][]string{{}, {"add", "Task"}, {"show", "Today"}} {
					h := newHarness(t)
					from := "config file " + h.configFile()
					if source == "file" {
						h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q}`, tt.code))
					} else {
						h.env["TODOMUX_SERVER"] = tt.code
						from = "environment variable TODOMUX_SERVER"
					}
					r := h.run(args...)
					for _, secret := range []string{token, "hunter2", tt.code[10:30]} {
						if strings.Contains(r.stdout+r.stderr, secret) {
							t.Errorf("the output holds a secret: %q", r.stderr)
						}
					}
					if tt.advice != "" {
						r = wantAdvice(t, r, tt.advice)
					}
					for _, want := range tt.want {
						wantFailure(t, r, strings.ReplaceAll(want, "SOURCE", from))
					}
					if h.tuiRan {
						t.Error("the app ran")
					}
					h.wantNoDatabase()
				}
			})
		}
	}
}

// wantAdvice fails the test unless the last line of stderr is advice, and
// returns r without it.
func wantAdvice(t *testing.T, r result, advice string) result {
	t.Helper()
	rest, ok := strings.CutSuffix(r.stderr, "\n"+advice+"\n")
	if !ok {
		t.Errorf("stderr = %q, want it to end with the advice %q", r.stderr, advice)
		return r
	}
	r.stderr = rest + "\n"
	return r
}

// TestNoServerAdvice shows what is advised when no address leads to a
// server: it depends on whether a machine is there at all.
func TestNoServerAdvice(t *testing.T) {
	const notRunning = "Connection refused means that a machine answered there, but no todomux server is running on it. Check with `todomux serve status` on the server."
	const network = "Is this machine on the same network or VPN as the server? If the server's address changed, "
	s, _ := served(t)
	other, _ := served(t)
	refused, refused2, silent, silent2 := nowhere(t), nowhere(t), hangsUp(t), hangsUp(t)
	for _, tt := range []struct {
		name            string
		addresses       []string
		inApp, commands string
	}{
		{"all refused", []string{refused, refused2}, notRunning, notRunning},
		{"all silent", []string{silent, silent2}, network + "change it here.", network + "get a new code with `todomux serve code` on the server."},
		{"one refused", []string{silent, refused, silent2}, notRunning, notRunning},
		{"a different server too", []string{refused, other.addr},
			"If yours was set up again, get a new code from it. Otherwise, check the address.",
			"If yours was set up again, get a new code from it. Otherwise, check the address."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, err := wire.ParseConnectionCode(s.code())
			if err != nil {
				t.Fatal(err)
			}
			code.Addresses = tt.addresses
			h := newHarness(t)
			h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q}`, code.Encode()))
			h.inApp(func(c *cli.Connections) {
				e, ok := errors.AsType[*cli.ConnectionError](c.Retry(t.Context()))
				if !ok || e.Advice() != tt.inApp || !e.AtAddress() {
					t.Errorf("Retry = %+v, want the advice %q", e, tt.inApp)
				}
			})
			r := h.run("show", "Today")
			wantNoSecret(t, r.stdout+r.stderr)
			wantFailure(t, wantAdvice(t, r, strings.ReplaceAll(tt.commands, "`", "'")), "can't reach the todomux server on nas: ")
		})
	}
}

// hangsUp returns an address where connections are taken and closed without
// a word, which counts as no answer, and takes no time to find out.
func hangsUp(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	return ln.Addr().String()
}

func TestServerSettingErrors(t *testing.T) {
	good := wire.ConnectionCode{Name: "nas", Addresses: []string{"192.168.1.5:8636"}, Token: "hunter2"}.Encode()
	tests := []struct {
		name, file, env string
		args            []string
		want            string
	}{
		{"old URL in the file", `{"server": "http://me:hunter2@nas:8636", "token": "hunter2"}`, "", nil, "then run 'todomux serve restart' and 'todomux serve code', and put the code it prints here"},
		{"old URL in the environment", `{}`, "http://nas:8636", nil, `environment variable TODOMUX_SERVER: key "server": this is now the server's connection code, not its URL`},
		{"cut short", `{"server": "` + good[:len(good)-5] + `"}`, "", nil, `key "server": the connection code isn't complete, or has a mistake in it`},
		{"mistyped", `{}`, good[:20] + "BBBB" + good[24:], nil, `environment variable TODOMUX_SERVER: key "server": the connection code isn't complete`},
		{"something else", `{"server": "nas:8636 hunter2"}`, "", nil, `key "server": a connection code starts with todomux_`},
		{"wrong type", `{"server": ["hunter2"]}`, "", nil, `key "server": want a server's connection code, in quotes`},
		{"the flag there was", `{}`, "", []string{"--server", "x"}, "unknown flag: --server"},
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
			for _, secret := range []string{"hunter2", good[10:18]} {
				if strings.Contains(r.stderr, secret) {
					t.Errorf("stderr holds a secret: %q", r.stderr)
				}
			}
			h.wantNoDatabase()
		})
	}
}

// TestServeIsAlwaysLocal shows that a machine set up as a client can still
// serve its own database, whatever is wrong with its "server".
func TestServeIsAlwaysLocal(t *testing.T) {
	elsewhere, _ := served(t)
	for name, server := range map[string]string{
		"another server": elsewhere.code(),
		"an old URL":     "http://127.0.0.1:1",
		"a damaged code": elsewhere.code()[:30],
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(h.configFile(), fmt.Sprintf(`{"token": "a-token-of-my-own", "server": %q}`, server))
			s := h.serve("--listen", "127.0.0.1:0")
			if status, body := s.do("POST", wire.CreateCollection.Path(), `{"name":"Mine"}`, "a-token-of-my-own"); status != http.StatusOK {
				t.Fatalf("creating a collection = %d %s", status, body)
			}
			if got := taskCounts(t, h.service(h.defaultDB())); len(got) != 1 {
				t.Errorf("local collections = %v, want Mine", got)
			}
		})
	}
}

// TestConfigNeverShowsCode shows what is printed of a server's connection
// code.
func TestConfigNeverShowsCode(t *testing.T) {
	code := wire.ConnectionCode{Name: "nas", Addresses: []string{"192.168.1.5:8636", "100.101.102.103:8636"}, Token: token}.Encode()
	const shown = "nas (192.168.1.5:8636, 100.101.102.103:8636)"
	h := newHarness(t)
	h.writeConfig(h.configFile(), `{"server": " `+code+` ", "db": "/my.db"}`)

	show := func(args ...string) string {
		t.Helper()
		r := h.run(append([]string{"config", "show"}, args...)...)
		wantSuccess(t, r)
		if strings.Contains(r.stdout, token) || strings.Contains(r.stdout, code[:20]) {
			t.Errorf("config show prints the code: %s", r.stdout)
		}
		lines := strings.SplitN(r.stdout, "\n", 3)
		return strings.Join(strings.Fields(lines[0]+" | "+lines[1]), " ")
	}
	if got, want := show(), "db /my.db (file; not used, as server is set) | server "+shown+" (file)"; got != want {
		t.Errorf("config show = %s\nwant %s", got, want)
	}
	if got, want := show("--db", "/flag.db"), "db /flag.db (flag --db) | server not set (flag --db)"; got != want {
		t.Errorf("config show --db = %s\nwant %s", got, want)
	}

	r := h.run("config", "path")
	wantSuccess(t, r)
	if want := "server:   " + shown + ", used instead of the database\n"; !strings.HasSuffix(r.stdout, want) || strings.Contains(r.stdout, code[:20]) {
		t.Errorf("config path = %s\nwant it to end %s", r.stdout, want)
	}
}

// TestClientKeepsItsOwnSettings shows that the last canvas and the Settings
// menu's changes stay on this machine.
func TestClientKeepsItsOwnSettings(t *testing.T) {
	s, _ := served(t)
	h := newHarness(t)
	h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q}`, s.code()))
	h.inTUI = func(o cli.TUIOptions) {
		if err := o.RememberCanvas("Errands"); err != nil {
			t.Error(err)
		}
		cfg, err := o.Settings.Set("week_start", "sunday")
		if err != nil || string(cfg.Server) != s.code() {
			t.Errorf("Set = server %v, %v; want the server kept", cfg.Server, err)
		}
		for _, printed := range []string{fmt.Sprintf("%v %+v %#v", cfg, cfg, cfg), fmt.Sprint(o.Settings.List())} {
			if strings.Contains(printed, s.code()[:20]) || strings.Contains(printed, token) {
				t.Errorf("the app's settings print the code: %s", printed)
			}
		}
	}
	wantSuccess(t, h.run())
	h.inTUI = nil
	wantSuccess(t, h.run())
	if h.tuiOpts.Canvas != "Errands" || h.tuiOpts.Config.WeekStart != "sunday" {
		t.Errorf("next launch: canvas %q and week start %q, want Errands and sunday", h.tuiOpts.Canvas, h.tuiOpts.Config.WeekStart)
	}
	h.wantNoDatabase()
	info, err := os.Stat(h.configFile())
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("the config file's permissions = %v with a code in it, want 0600 once it is written", got)
	}
}
