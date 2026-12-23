package cli_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
)

// aboutInApp runs the app at a terminal, and fn in it.
func (h *harness) aboutInApp(fn func(opts cli.TUIOptions), args ...string) {
	h.t.Helper()
	h.host = &daemon.Host{Terminal: true}
	h.tuiRan, h.inTUI = false, fn
	wantSuccess(h.t, h.run(args...))
	if !h.tuiRan {
		h.t.Fatal("the app didn't run")
	}
}

func wantAbout(t *testing.T, when string, got, want cli.About) {
	t.Helper()
	wantNoSecret(t, fmt.Sprintf("%+v %#v", got, got))
	if got != want {
		t.Errorf("%s: about = %+v, want %+v", when, got, want)
	}
}

// What the app shows about itself is about the tasks it uses then.
func TestAbout(t *testing.T) {
	cli.SetVersion(t, "v0.1.0")
	s, _ := served(t)
	h := newHarness(t)
	here := cli.About{Version: "v0.1.0", Config: h.configFile(), Database: h.defaultDB()}
	nas := cli.About{Version: "v0.1.0", Config: h.configFile(), Server: "nas", Address: s.addr, ServerVersion: "v0.1.0"}

	h.aboutInApp(func(opts cli.TUIOptions) {
		wantAbout(t, "on this machine", opts.About(), here)
		if err := opts.Connections.Connect(t.Context(), s.code(), s.addr); err != nil {
			t.Fatal(err)
		}
		wantAbout(t, "connected", opts.About(), nas)
		if err := opts.Connections.Disconnect(t.Context()); err != nil {
			t.Fatal(err)
		}
		wantAbout(t, "disconnected", opts.About(), here)
	})

	h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q}`, s.code()))
	h.aboutInApp(func(opts cli.TUIOptions) { wantAbout(t, "launched with a server", opts.About(), nas) })

	// --db goes before the server, and a path is shown in full.
	t.Chdir(h.home)
	here.Database = filepath.Join(h.home, "other.db")
	h.aboutInApp(func(opts cli.TUIOptions) { wantAbout(t, "with --db", opts.About(), here) }, "--db", "other.db")
}

// A server that stops answering, or never did, is still named.
func TestAboutWithoutItsServer(t *testing.T) {
	cli.SetVersion(t, "v0.1.0")
	s, _ := served(t)
	h := newHarness(t)
	h.writeConfig(h.configFile(), fmt.Sprintf(`{"server": %q}`, s.code()))
	want := cli.About{Version: "v0.1.0", Config: h.configFile(), Server: "nas", Address: s.addr}
	h.aboutInApp(func(opts cli.TUIOptions) {
		// The connection is watched while there is a subscription.
		svc := opts.Connections.Current().Service
		svc.Subscribe(t.Context())
		s.stop()
		for {
			changed, err := svc.(connection.Source).Connection()
			if err != nil {
				break
			}
			select {
			case <-changed:
			case <-time.After(10 * time.Second):
				t.Fatal("the lost connection wasn't noticed")
			}
		}
		got := opts.About()
		if !errors.Is(got.Lost, todo.ErrUnreachable) {
			t.Errorf("lost = %v, want it unreachable", got.Lost)
		}
		wantNoSecret(t, fmt.Sprintf("%+v %v", got, got.Lost))
		got.Lost = nil
		wantAbout(t, "after the server stopped", got, want)
	})
	h.aboutInApp(func(opts cli.TUIOptions) {
		got := opts.About()
		if !errors.Is(got.Lost, todo.ErrUnreachable) {
			t.Errorf("lost = %v, want it unreachable", got.Lost)
		}
		got.Lost = nil
		wantAbout(t, "launched without it", got, want)
	})
}
