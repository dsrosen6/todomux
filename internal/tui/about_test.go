package tui_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/connection"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

const aboutTitle = "About todomux"

var (
	localAbout = tui.About{
		Version: "v0.1.0", Config: "/home/me/.config/todomux/config.json",
		Database: "/home/me/.local/share/todomux/todomux.db",
	}
	serverAbout = tui.About{
		Version: "dev", Config: "/home/me/.config/todomux/config.json",
		Server: "nas", Address: "192.168.1.20:8636, nas.my-home.example:8636", ServerVersion: "v0.1.1",
	}
)

func withAbout(a tui.About) tui.Option { return tui.WithAbout(func() tui.About { return a }) }

// about describes the source in use, as the command line does.
func (c *fakeConnections) about() tui.About {
	src := c.Current()
	if src.Server == "" {
		return localAbout
	}
	a := serverAbout
	a.Server, a.Address = src.Server, src.Address
	if _, a.Lost = src.Service.(connection.Source).Connection(); a.Lost != nil {
		a.ServerVersion = ""
	}
	return a
}

// openAbout opens the window from the command palette.
func (h *harness) openAbout() {
	h.t.Helper()
	h.press(":")
	h.typeText("about todomux")
	h.press("enter")
}

func TestGoldenAbout(t *testing.T) {
	goldenWith(t, "about", []tui.Option{withAbout(localAbout)}, nil, (*harness).openAbout)
	goldenWith(t, "about-server", []tui.Option{withAbout(serverAbout)}, nil, (*harness).openAbout)
}

// The window is about the source in use when it opens, whichever way it
// changed before.
func TestAboutFollowsTheSource(t *testing.T) {
	test(t, func(t *testing.T) {
		m := newMachine(t, nil)
		m.start(t, tui.WithAbout(m.c.about))
		m.openAbout()
		m.wantModal(aboutTitle, "Version v0.1.0", localAbout.Config, "Database "+localAbout.Database)
		m.wantFooter("esc close · ? help")
		m.press("esc")
		m.noScreen(aboutTitle)

		m.open()
		m.paste(nasCode)
		m.press("enter")
		m.wantScreen("Report")
		m.openAbout()
		m.wantModal(aboutTitle, "Server nas", "Address "+nasAddress, "Server version v0.1.1")
		m.noScreen("Database", localAbout.Database)
		m.wantNoSecret()
		m.press("enter")
		m.noScreen(aboutTitle)

		m.open()
		m.press("end", "enter")
		m.wantScreen("Milk")
		m.openAbout()
		m.wantModal(aboutTitle, "Database "+localAbout.Database)
		m.noScreen("Server version", nasAddress)
	})
}

func TestAboutWhileDisconnected(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"unreachable", errUnreachable, "The server can't be reached"},
		{"refused", errToken, "refused the token"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				m := newMachine(t, nil)
				m.c.connected("nas")
				m.start(t, tui.WithAbout(m.c.about))
				m.r.drop(tt.err)
				m.settle()
				m.openAbout()
				m.wantModal(aboutTitle, "Server nas", nasAddress, tt.want)
				m.noScreen("v0.1.1")
				m.wantNoSecret()
			})
		})
	}
}

// A path is drawn with all its characters, spaces and backticks included, and
// the whole window can be read on a small terminal.
func TestAboutSmall(t *testing.T) {
	const config = "/home/me/my  settings/`old` ones/with-a-long-name/config.json"
	a := serverAbout
	a.Config = config
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 30, 12, withAbout(a))
		h.openAbout()
		var seen []string
		for range 20 {
			for _, l := range h.modalLines(aboutTitle) {
				if len(seen) == 0 || seen[len(seen)-1] != l {
					seen = append(seen, l)
				}
			}
			h.press("pgdown")
		}
		all := strings.Join(seen, "\n")
		for _, want := range []string{"Version", "dev", "Config file", "nas", "192.168.1.20:8636,", "Server version", "v0.1.1"} {
			if !strings.Contains(all, want) {
				t.Errorf("scrolling never shows %q:\n%s", want, all)
			}
		}

		// Tall enough to show at once, the path reads whole, each line of it
		// as wide as there is room for.
		h = start(t, localtest.New(t), 30, 30, withAbout(a))
		h.openAbout()
		lines := h.modalLines(aboutTitle)
		var path strings.Builder
		for _, l := range lines[slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "Config file" })+1:] {
			if strings.TrimSpace(l) == "Server" {
				break
			}
			path.WriteString(l[len("   ") : len(l)-len(" ")]) // the margins
		}
		if got := strings.TrimRight(path.String(), " "); got != config {
			t.Errorf("the path reads %q, want %q:\n%s", got, config, h.screen())
		}
	})
}

// The window widens for a path, so that it is on one line where the terminal
// has room, and keeps its margins where it doesn't.
func TestAboutWidensForPaths(t *testing.T) {
	a := localAbout
	a.Config = "/home/me/a-directory/with-a-long-name/and-another/todomux/config.json"
	a.Database = "/srv/" + strings.Repeat("deep/", 10) + "todomux.db"
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 100, 24, withAbout(a))
		h.openAbout()
		h.wantModal(aboutTitle, "Config file "+a.Config, "Database "+a.Database)

		h = start(t, localtest.New(t), 80, 24, withAbout(a))
		h.openAbout()
		if got := h.modalLines(aboutTitle); len(got) != 5 {
			t.Errorf("the window has %d lines at 80 columns, want the config file's path on two:\n%s", len(got), h.screen())
		}
	})
}

func TestAboutKey(t *testing.T) {
	k, err := keymap.Standard().WithOverrides(map[string][]string{"app.about": {"I"}})
	if err != nil {
		t.Fatal(err)
	}
	test(t, func(t *testing.T) {
		h := start(t, localtest.New(t), 80, 24, tui.WithKeymap(k), withAbout(localAbout))
		h.press("I")
		h.wantModal(aboutTitle, "Version v0.1.0")
	})
}
