package cli_test

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
)

// inApp runs the app at a terminal with fn as what is done in it.
func (h *harness) inApp(fn func(c *cli.Connections), args ...string) result {
	h.t.Helper()
	h.host = &daemon.Host{Terminal: true}
	h.tuiRan = false
	h.inTUI = func(opts cli.TUIOptions) { fn(opts.Connections) }
	r := h.run(args...)
	if !h.tuiRan {
		h.t.Fatalf("the app didn't run: %+v", r)
	}
	return r
}

// wantCollection fails the test unless the app's tasks are those with a
// collection called name.
func wantCollection(t *testing.T, c *cli.Connections, name string) {
	t.Helper()
	if _, ok := taskCounts(t, c.Current().Service)[name]; !ok {
		t.Errorf("the tasks in use are %v, want those of %s", taskCounts(t, c.Current().Service), name)
	}
}

// wantProblem fails the test unless err explains itself with problem, and
// holds nothing of a connection code.
func wantProblem(t *testing.T, err error, problem string, atAddress bool) {
	t.Helper()
	e, ok := errors.AsType[*cli.ConnectionError](err)
	if !ok {
		t.Fatalf("error = %v, want a ConnectionError", err)
	}
	if !strings.Contains(e.Problem(), problem) || e.AtAddress() != atAddress {
		t.Errorf("problem = %q (at the address: %v), want %q (%v)", e.Problem(), e.AtAddress(), problem, atAddress)
	}
	wantNoSecret(t, e.Problem()+e.Advice()+e.Error())
}

func wantNoSecret(t *testing.T, s string) {
	t.Helper()
	for _, secret := range []string{token, "hunter2", "todomux_A"} {
		if strings.Contains(s, secret) {
			t.Errorf("%q holds a secret", s)
		}
	}
}

func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// nowhere returns an address that nothing answers at.
func nowhere(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func TestConnections(t *testing.T) {
	s, _ := served(t)
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Home")
	const before = `{"week_start": "sunday", "mouse": true}`
	h.writeConfig(h.configFile(), before)
	nobody := nowhere(t)

	wantSuccess(t, h.inApp(func(c *cli.Connections) {
		wantCollection(t, c, "Home")
		home := c.Current()
		if home.Server != "" || home.SetBy != "" {
			t.Errorf("source = %+v, want this machine's", home)
		}
		code := codeFor(t, s.home, nobody, token) // printed before it moved
		address, err := c.Read(" " + code + "\n")
		if err != nil || address != nobody {
			t.Errorf("Read = %q, %v, want %s", address, err, nobody)
		}
		if err := c.Connect(t.Context(), code, nobody+", "+s.addr); err != nil {
			t.Fatal(err)
		}
		wantCollection(t, c, "Work")
		if got := c.Current(); got.Server != "nas" || got.Address != nobody+", "+s.addr {
			t.Errorf("source = %+v, want nas at both addresses", got)
		}
		file := readFile(t, h.configFile())
		if !strings.HasPrefix(file, "{\n  \"week_start\": \"sunday\",\n  \"mouse\": true,\n  \"server\": \"todomux_") {
			t.Errorf("config file = %s, want the code after what was there", file)
		}
		if mode := fileMode(t, h.configFile()); mode != 0o600 {
			t.Errorf("config file mode = %v, want it private", mode)
		}

		// The one before stays open until the app has finished with it.
		if _, err := home.Service.ListCollections(t.Context()); err != nil {
			t.Errorf("the local database was closed early: %v", err)
		}
		if err := c.Release(); err != nil {
			t.Error(err)
		}
		if _, err := home.Service.ListCollections(t.Context()); err == nil {
			t.Error("the local database is still open")
		}
		if err := c.Release(); err != nil {
			t.Error(err)
		}
		wantCollection(t, c, "Work")

		// The saved code, at another address.
		if err := c.Connect(t.Context(), "", s.addr); err != nil {
			t.Fatal(err)
		}
		if got := c.Current().Address; got != s.addr {
			t.Errorf("address = %q, want %s", got, s.addr)
		}
	}))

	// The next launch finds it there.
	wantSuccess(t, h.inApp(func(c *cli.Connections) {
		wantCollection(t, c, "Work")
		if err := c.Disconnect(t.Context()); err != nil {
			t.Fatal(err)
		}
		wantCollection(t, c, "Home")
		if got := c.Current(); got.Server != "" || got.Address != "" {
			t.Errorf("source = %+v, want this machine's", got)
		}
	}))
	if got, want := readFile(t, h.configFile()), "{\n  \"week_start\": \"sunday\",\n  \"mouse\": true\n}\n"; got != want {
		t.Errorf("config file = %s, want %s", got, want)
	}
	wantSuccess(t, h.inApp(func(c *cli.Connections) { wantCollection(t, c, "Home") }))
}

// Each failure leaves the source and the config file as they were.
func TestConnectionsFail(t *testing.T) {
	s, _ := served(t)
	other, _ := served(t)
	nobody := nowhere(t)
	code := s.code()
	tests := []struct {
		name, code, address, problem string
		atAddress                    bool
	}{
		{"part of a code", code[:40], s.addr, "That isn't a whole connection code.", false},
		{"no answer", code, nobody, "No answer from " + nobody + " (", true},
		{"another server", code, other.addr, "A different server answered at " + other.addr + ", so nothing was sent to it.", true},
		{"token", codeFor(t, s.home, s.addr, "hunter2"), s.addr, "nas refused the token in the code.", false},
		{"no address", code, " , ", "An address is missing", true},
		{"bad address", code, "nas:port", `"nas:port" isn't an address`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			createCollections(t, h.service(h.defaultDB()), "Home")
			const before = `{"mouse":true}`
			h.writeConfig(h.configFile(), before)
			wantSuccess(t, h.inApp(func(c *cli.Connections) {
				wantProblem(t, c.Connect(t.Context(), tt.code, tt.address), tt.problem, tt.atAddress)
				wantCollection(t, c, "Home")
				if got := c.Current().Server; got != "" {
					t.Errorf("server = %q, want none", got)
				}
			}))
			if got := readFile(t, h.configFile()); got != before {
				t.Errorf("config file = %q, want it left alone", got)
			}
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		h := newHarness(t)
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if err := c.Connect(ctx, code, s.addr); err == nil {
				t.Error("a cancelled attempt succeeded")
			}
			if err := c.Disconnect(ctx); err == nil {
				t.Error("a cancelled attempt succeeded")
			}
		}))
	})
	t.Run("quitting meanwhile", func(t *testing.T) {
		// Something that takes connections and never says a word.
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		h := newHarness(t)
		const before = `{"mouse":true}`
		h.writeConfig(h.configFile(), before)
		result := make(chan error, 1)
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			go func() { result <- c.Connect(context.Background(), code, ln.Addr().String()) }()
			conn, err := ln.Accept() // it is under way
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { conn.Close() })
		}))
		if err := <-result; err == nil {
			t.Error("the attempt succeeded")
		}
		if got := readFile(t, h.configFile()); got != before {
			t.Errorf("config file = %q, want it left alone", got)
		}
	})
	t.Run("saving", func(t *testing.T) {
		h := newHarness(t)
		createCollections(t, h.service(h.defaultDB()), "Home")
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			h.writeConfig(h.configFile(), `{"mouse":`) // damaged since
			wantProblem(t, c.Connect(t.Context(), code, s.addr), "The change can't be saved: ", false)
			wantCollection(t, c, "Home")
		}))
	})
	t.Run("opening the local database", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig(h.configFile(), `{"server": "`+code+`"}`)
		before := readFile(t, h.configFile())
		h.writeConfig(h.defaultDB(), strings.Repeat("not a database ", 100))
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			wantProblem(t, c.Disconnect(t.Context()), "The tasks on this machine can't be opened: ", false)
			wantCollection(t, c, "Work")
		}))
		if got := readFile(t, h.configFile()); got != before {
			t.Error("the code was removed")
		}
	})
	t.Run("saving a disconnection", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig(h.configFile(), `{"server": "`+code+`"}`)
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			h.writeConfig(h.configFile(), `{"server":`)
			wantProblem(t, c.Disconnect(t.Context()), "The change can't be saved: ", false)
			wantCollection(t, c, "Work")
		}))
	})
}

// A host gets the usual port, and an address is kept once.
func TestConnectAddresses(t *testing.T) {
	s, _ := served(t)
	h := newHarness(t)
	wantSuccess(t, h.inApp(func(c *cli.Connections) {
		if err := c.Connect(t.Context(), s.code(), "127.0.0.1, ::1,[::1], "+s.addr+" ,127.0.0.1:8636"); err != nil {
			t.Fatal(err)
		}
		if got, want := c.Current().Address, "127.0.0.1:8636, [::1]:8636, "+s.addr; got != want {
			t.Errorf("addresses = %q, want %q", got, want)
		}
	}))
}

func TestConnectionsSetFromOutside(t *testing.T) {
	s, _ := served(t)
	for _, tt := range []struct {
		name, file, env string
		args            []string
		server, setBy   string
	}{
		{"--db", `{"server": "` + s.code() + `"}`, "", []string{"--db", "DB"}, "", "--db"},
		{"TODOMUX_SERVER", `{}`, s.code(), nil, "nas", "TODOMUX_SERVER"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(h.configFile(), tt.file)
			if tt.env != "" {
				h.env["TODOMUX_SERVER"] = tt.env
			}
			for i, a := range tt.args {
				if a == "DB" {
					tt.args[i] = h.defaultDB()
				}
			}
			wantSuccess(t, h.inApp(func(c *cli.Connections) {
				if got := c.Current(); got.SetBy != tt.setBy || got.Server != tt.server {
					t.Errorf("source = %q set by %q, want %q by %q", got.Server, got.SetBy, tt.server, tt.setBy)
				}
				for _, err := range []error{c.Connect(t.Context(), s.code(), s.addr), c.Disconnect(t.Context())} {
					if err == nil || !strings.Contains(err.Error(), tt.setBy) {
						t.Errorf("error = %v, want one naming %s", err, tt.setBy)
					}
				}
			}, tt.args...))
			if got := readFile(t, h.configFile()); got != tt.file {
				t.Error("the config file was changed")
			}
		})
	}
}

// At a terminal, a server that can't be used is for the app to ask about.
func TestLaunchWithoutItsServer(t *testing.T) {
	s, _ := served(t)
	unreachable := codeFor(t, s.home, nowhere(t), token)
	for _, tt := range []struct{ name, file, env, problem string }{
		{"unreachable", `{"server": "` + unreachable + `"}`, "", "No answer from "},
		{"unreachable from the environment", `{}`, unreachable, "No answer from "},
		{"token", `{"server": "` + codeFor(t, s.home, s.addr, "hunter2") + `"}`, "", "nas refused the token"},
		{"old URL", `{"server": "http://me:hunter2@nas:8636"}`, "", `The "server" in the config file isn't a whole connection code.`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.writeConfig(h.configFile(), tt.file)
			if tt.env != "" {
				h.env["TODOMUX_SERVER"] = tt.env
			}
			h.inApp(func(c *cli.Connections) {
				if got := c.Current().Service; got != nil {
					t.Errorf("service = %v, want none", got)
				}
				wantProblem(t, h.tuiOpts.Problem, tt.problem, strings.HasPrefix(tt.problem, "No answer"))
			}, "--canvas", "Work")
			if h.tuiOpts.Canvas != "Work" {
				t.Errorf("canvas = %q, want the one asked for", h.tuiOpts.Canvas)
			}
			h.wantNoDatabase()
			if got := readFile(t, h.configFile()); got != tt.file {
				t.Error("the config file was changed")
			}
			// A command still fails, and so does the app with nobody to ask.
			wantNoSecret(t, h.run("add", "Task").stderr)
			if r := h.run("add", "Task"); r.code != 1 || r.stderr == "" {
				t.Errorf("todomux add: %+v, want an error", r)
			}
			h.host, h.tuiRan = nil, false
			if r := h.run(); r.code != 1 || h.tuiRan {
				t.Errorf("without a terminal: %+v, want an error", r)
			}
		})
	}
	t.Run("retry and leave", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig(h.configFile(), `{"server": "http://nas:8636"}`)
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			if err := c.Connect(t.Context(), s.code(), s.addr); err != nil {
				t.Fatal(err)
			}
			if err := c.Retry(t.Context()); err != nil {
				t.Fatal(err)
			}
			wantCollection(t, c, "Work")
		}))
		h.writeConfig(h.configFile(), `{"server": "`+unreachable+`", "mouse": true}`)
		wantSuccess(t, h.inApp(func(c *cli.Connections) {
			if err := c.Disconnect(t.Context()); err != nil {
				t.Fatal(err)
			}
			taskCounts(t, c.Current().Service) // it opens
		}))
		if got, want := readFile(t, h.configFile()), "{\n  \"mouse\": true\n}\n"; got != want {
			t.Errorf("config file = %s, want %s", got, want)
		}
	})
	t.Run("another setting is wrong too", func(t *testing.T) {
		h := newHarness(t)
		h.host = &daemon.Host{Terminal: true}
		h.writeConfig(h.configFile(), `{"server": "http://nas:8636", "mouse": "maybe"}`)
		wantSuccess(t, h.run())
		if got := h.tuiOpts.Settings.Problems().List; h.tuiOpts.Problem == nil || len(got) != 1 || got[0].Name != "mouse" {
			t.Errorf("the app got the problem %v and %v ignored, want the server's and mouse", h.tuiOpts.Problem, got)
		}
	})
	t.Run("a bad code in the environment", func(t *testing.T) {
		h := newHarness(t)
		h.host = &daemon.Host{Terminal: true}
		h.env["TODOMUX_SERVER"] = "http://nas:8636"
		wantFailure(t, h.run(), "environment variable TODOMUX_SERVER")
	})
}
