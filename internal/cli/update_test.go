package cli_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/wire"
)

// fakeGo is a pretend Go: it knows the latest tag of todomux and installs
// it, as another build, where the real one would.
type fakeGo struct {
	latest string
	// bin is GOBIN, empty for GOPATH's bin.
	bin               string
	listErr, buildErr error
	// asked counts the times it was asked for the latest tag.
	asked int
}

func (m *machine) goesLatest() string {
	if m.goes == nil {
		return ""
	}
	return m.goes.latest
}

// target is where go install puts todomux.
func (g *fakeGo) target(m *machine) string {
	if g.bin != "" {
		return filepath.Join(g.bin, "todomux")
	}
	return filepath.Join(m.home, "bin", "todomux")
}

// install puts a new file in the target's place, as go install does,
// leaving the old one to whatever runs it.
func (g *fakeGo) install(m *machine) error {
	if g.buildErr != nil {
		return g.buildErr
	}
	path := g.target(m)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	m.writeConfig(path, "build of "+g.latest)
	return os.Chmod(path, 0o755)
}

// newUpdatable is a machine with Go, on which todomux is at version and
// the latest tag is latest.
func newUpdatable(t *testing.T, version, latest string) *machine {
	cli.SetVersion(t, version)
	m := newMachine(t)
	m.goes = &fakeGo{latest: latest}
	return m
}

func (m *machine) installs() []string {
	var out []string
	for _, c := range m.calls {
		if strings.HasPrefix(c, "go install") {
			out = append(out, c)
		}
	}
	return out
}

func TestUpdateUpToDate(t *testing.T) {
	m := newUpdatable(t, "v0.1.1", "v0.1.1")
	r := m.run("update")
	wantSuccess(t, r)
	if r.stdout != "already up to date (v0.1.1)\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantUntouched()

	m = newUpdatable(t, "v0.2.0", "v0.1.1")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "this todomux, v0.2.0, is newer than the latest release, v0.1.1")
	m.wantUntouched()
}

func TestUpdateRestartsTheService(t *testing.T) {
	m, port := newUpdatable(t, "v0.1.0", "v0.1.1"), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	pid := m.pid
	m.calls = nil

	r := m.run("update")
	wantSuccess(t, r)
	want := "v0.1.0 → v0.1.1\nInstalling v0.1.1, which may take a minute.\nInstalled " + m.binary() + ".\nRestarted the service on it: the server answers at 127.0.0.1:" + port + ".\n"
	if r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
	if got := m.installs(); !slices.Equal(got, []string{"go install github.com/dsrosen6/todomux@v0.1.1"}) {
		t.Errorf("installed with %v", got)
	}
	if m.pid == pid {
		t.Error("the service wasn't restarted")
	}
	if got := readFile(t, m.running); got != "build of v0.1.1" {
		t.Errorf("the service runs %q", got)
	}
	wantIn(t, m.run("serve", "status").stdout, "Version:    same as the installed "+m.binary())
}

// TestUpdateThroughALink restarts a service whose unit names a link to the
// file go install replaces.
func TestUpdateThroughALink(t *testing.T) {
	m, port := newUpdatable(t, "v0.1.0", "v0.1.1"), freePort(t)
	link := filepath.Join(m.home, "links", "todomux")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(m.binary(), link); err != nil {
		t.Fatal(err)
	}
	m.harness.host.Invoked = link
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	wantIn(t, readFile(t, m.unit()), "ExecStart="+link+" serve")
	pid := m.pid
	r := m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Restarted the service on it")
	if m.pid == pid {
		t.Error("the service wasn't restarted")
	}
}

func TestUpdateLeavesAnotherService(t *testing.T) {
	m, port := newUpdatable(t, "v0.1.0", "v0.1.1"), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	pid := m.pid
	// This todomux is another, where go install puts it.
	m.goes.bin = filepath.Join(m.home, "gobin")
	m.harness.host.Executable = m.goes.target(m)

	r := m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Installed "+filepath.Join(m.goes.bin, "todomux")+".\n",
		"The service runs "+m.binary()+", but the update went to "+filepath.Join(m.goes.bin, "todomux")+", so the service is still on the old version: run '"+filepath.Join(m.goes.bin, "todomux")+" serve install' to switch it.\n")
	if m.pid != pid {
		t.Error("the service was restarted")
	}

	// One that isn't running is left so.
	m.goes.bin = ""
	m.harness.host.Executable = m.binary()
	m.halt()
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "The service isn't running: 'todomux serve restart' starts it.\n")
	if m.pid != 0 {
		t.Error("the service was started")
	}
}

func TestUpdateWithAServerByHand(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	m.processes = []string{
		"  4242  1000 /home/me/go/bin/todomux serve --listen private:8636",
		"  4343  1000 todomux serve status",
		"  4444  1001 /home/you/go/bin/todomux serve",
		"  4545  1000 vim serve",
		"  4646  1000 todomux --config /x serve",
	}
	r := m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "A todomux server started from a terminal (process 4242) is still running the old version: stop it and start it again.\n",
		"started from a terminal (process 4646)")
	for _, pid := range []string{"4343", "4444", "4545"} {
		if strings.Contains(r.stdout, "process "+pid) {
			t.Errorf("process %s is named: %s", pid, r.stdout)
		}
	}
}

// TestUpdateFromAnotherTodomux refuses to replace the installed todomux,
// and restart its service, from another one, such as ./todomux in a
// checkout.
func TestUpdateFromAnotherTodomux(t *testing.T) {
	for _, version := range []string{"v0.1.0", "dev"} {
		t.Run(version, func(t *testing.T) {
			m, port := newUpdatable(t, version, "v0.1.1"), freePort(t)
			wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
			pid := m.pid
			m.calls = nil
			checkout := filepath.Join(m.home, "src", "todomux", "todomux")
			m.harness.host.Executable = checkout
			want := "this todomux runs from " + checkout + "; `todomux update` replaces " + m.binary() + ", so run that one to update it"
			printed := "this todomux runs from " + checkout + "; 'todomux update' replaces " + m.binary() + ", so run that one to update it"

			m.types("y")
			wantFailure(t, m.run("update", "--yes"), printed)
			if len(m.calls) > 0 {
				t.Errorf("commands were run: %v", m.calls)
			}
			if m.pid != pid {
				t.Error("the service was restarted")
			}

			// The app's Update todomux refuses as well, at its check.
			wantSuccess(t, m.run())
			u := m.tuiOpts.Update
			if _, err := u.Check(t.Context()); err == nil || err.Error() != want {
				t.Errorf("Check: %v, want %q", err, want)
			}
			if _, err := u.Install(t.Context(), "v0.1.1"); err == nil || err.Error() != want {
				t.Errorf("Install: %v, want %q", err, want)
			}
			if len(m.calls) > 0 {
				t.Errorf("commands were run: %v", m.calls)
			}

			// Nor can it tell without knowing what runs.
			m.harness.host.Executable = ""
			wantFailure(t, m.run("update", "--yes"), "which file this todomux runs from can't be told; 'todomux update' replaces "+m.binary())
		})
	}
}

// TestUpdateFromALinkToTheTarget updates from a link to the file go
// install replaces, as that is the todomux running.
func TestUpdateFromALinkToTheTarget(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	link := filepath.Join(m.home, "links", "todomux")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(m.binary(), link); err != nil {
		t.Fatal(err)
	}
	m.harness.host.Executable = link
	r := m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Installed "+m.binary()+".\n")
}

// TestUpdateServiceStateLost doesn't take the restarted service for a
// server started by hand when its process can't be told any more.
func TestUpdateServiceStateLost(t *testing.T) {
	m, port := newUpdatable(t, "v0.1.0", "v0.1.1"), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	m.processes = []string{"  4242  1000 /home/me/elsewhere/todomux serve"}
	m.restarted = func() { m.busErr = errors.New("the bus went away") }
	r := m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Restarted the service on it", "started from a terminal (process 4242)")
	if strings.Count(r.stdout, "started from a terminal") != 1 {
		t.Errorf("the service is named as by hand: %s", r.stdout)
	}
}

func TestUpdateOnMacOS(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	m.harness.host.OS = "darwin"
	r := m.run("update")
	wantSuccess(t, r)
	if r.stdout != "v0.1.0 → v0.1.1\nInstalling v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
	if slices.ContainsFunc(m.calls, func(c string) bool { return strings.HasPrefix(c, "systemctl") }) {
		t.Errorf("systemd was asked: %v", m.calls)
	}
}

func TestUpdateDevelopmentBuild(t *testing.T) {
	m := newUpdatable(t, "dev", "v0.1.1")
	wantFailure(t, m.run("update"), "this todomux is a development build: to replace it with v0.1.1, the latest release, run 'todomux update --yes'")
	m.wantUntouched()

	m.types("n")
	r := m.run("update")
	wantFailure(t, r, "nothing was changed")
	if r.stdout != "This replaces a development build of todomux with v0.1.1, the latest release. Go on? [y/N] " {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantUntouched()

	m.types("y")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Go on? [y/N] Installing v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n")
	if len(m.installs()) != 1 {
		t.Errorf("installed with %v", m.installs())
	}

	m.harness.host.Terminal = false
	r = m.run("update", "--yes")
	wantSuccess(t, r)
	if r.stdout != "dev → v0.1.1\nInstalling v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestUpdateFailures(t *testing.T) {
	tests := []struct {
		name  string
		setup func(m *machine)
		want  string
	}{
		{"no Go", func(m *machine) { m.goes = nil }, "todomux updates itself with Go, and there is no go on the PATH: install Go from https://go.dev/dl/"},
		{"can't fetch", func(m *machine) {
			m.goes.listErr = errors.New("go: module github.com/dsrosen6/todomux: git ls-remote -q origin: exit status 128")
		}, "asking Go for the latest todomux: go: module github.com/dsrosen6/todomux: git ls-remote -q origin: exit status 128; while the repository is private, Go needs the GOPRIVATE setup under Install in the README"},
		{"can't build", func(m *machine) { m.goes.buildErr = errors.New("go: downloading failed") }, "'go install github.com/dsrosen6/todomux@v0.1.1': go: downloading failed; while the repository is private"},
		{"no version", func(m *machine) { m.goes.latest = "" }, "Go gave no version for github.com/dsrosen6/todomux@latest"},
		{"no host", func(m *machine) { m.harness.host = nil }, "todomux can't update itself here"},
		{"an argument", func(*machine) {}, "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.1.1")
			tt.setup(m)
			args := []string{"update"}
			if tt.name == "an argument" {
				args = append(args, "now")
			}
			r := m.run(args...)
			if r.code != 1 || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("exit %d, stderr %q; want %q", r.code, r.stderr, tt.want)
			}
			// It is said before there is anything to show for it.
			if said := strings.Contains(r.stdout, "Installing v0.1.1, which may take a minute.\n"); said != (tt.name == "can't build") {
				t.Errorf("stdout = %q", r.stdout)
			}
			if _, err := os.Stat(m.unit()); err == nil {
				t.Error("a unit was written")
			}
		})
	}
}

// TestUpdateServiceThatWontStart says that the new todomux is installed
// though the service didn't come back on it.
func TestUpdateServiceThatWontStart(t *testing.T) {
	m, port := newUpdatable(t, "v0.1.0", "v0.1.1"), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	m.startErr = errors.New("it fell over")
	r := m.run("update")
	if r.code != 1 {
		t.Errorf("exit %d", r.code)
	}
	wantIn(t, r.stdout, "Installed "+m.binary()+".\n")
	wantIn(t, r.stderr, "v0.1.1 is installed, but restarting the service failed: the service didn't start; the service keeps trying")
}

// TestUpdateToAnotherAPIVersion restarts the service on a todomux that this one,
// which is still the old one, can't talk to.
func TestUpdateToAnotherAPIVersion(t *testing.T) {
	for _, tt := range []struct{ name, runs, fails string }{
		{"the version installed", "v0.2.0", ""},
		{"another version", "v0.3.0", "v0.2.0 is installed, but restarting the service failed: update this todomux: "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, port := newUpdatable(t, "v0.1.0", "v0.2.0"), freePort(t)
			wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
			m.runsNewer(port, tt.runs)
			r := m.run("update")
			if tt.fails != "" {
				if r.code != 1 {
					t.Errorf("exit %d, want 1", r.code)
				}
				wantIn(t, r.stderr, tt.fails)
				return
			}
			wantSuccess(t, r)
			wantIn(t, r.stdout, "Restarted the service on it: the server answers at 127.0.0.1:"+port+".\n")
			if r.stderr != "" {
				t.Errorf("stderr = %q, want nothing", r.stderr)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "v0.1.0", 0},
		{"v0.1.1", "v0.1.0", 1},
		{"v0.2.0", "v0.10.0", -1},
		{"v1.0.0", "v0.99.99", 1},
		{"v1.0.0-rc.1", "v1.0.0", -1},
		{"v1.0.0-rc.2", "v1.0.0-rc.10", -1},
		{"v1.0.0-alpha", "v1.0.0-1", 1},
		{"v1.0.0-rc.1", "v1.0.0-rc.1.1", -1},
		{"v1.0.0+meta", "v1.0.0", 0},
	} {
		if got := cli.CompareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := cli.CompareVersions(tt.b, tt.a); got != -tt.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tt.b, tt.a, got, -tt.want)
		}
	}
}

// TestUpdateFromTheApp shows that the app updates as todomux update does,
// printing nothing over its screen.
func TestUpdateFromTheApp(t *testing.T) {
	h := newHarness(t)
	wantSuccess(t, h.run())
	if h.tuiOpts.Update != nil {
		t.Error("the app can update without a host")
	}

	m, port := newUpdatable(t, "v0.1.0", "v0.1.1"), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	pid := m.pid
	r := m.run()
	wantSuccess(t, r)
	u := m.tuiOpts.Update
	if u == nil {
		t.Fatal("the app can't update")
	}
	c, err := u.Check(t.Context())
	if err != nil || c != (cli.UpdateCheck{Current: "v0.1.0", Latest: "v0.1.1", Due: true}) {
		t.Fatalf("Check = %+v, %v", c, err)
	}
	res, err := u.Install(t.Context(), c.Latest)
	if err != nil {
		t.Fatal(err)
	}
	want := cli.UpdateResult{Version: "v0.1.1", Path: m.binary(), Notes: []string{"Restarted the service on it: the server answers at 127.0.0.1:" + port + "."}}
	if !reflect.DeepEqual(res, want) {
		t.Errorf("Install = %+v, want %+v", res, want)
	}
	if m.pid == pid {
		t.Error("the service wasn't restarted")
	}
}

// onServer makes m a client of a server that runs todomux at version, and
// answers nothing but its version.
func (m *machine) onServer(version string) {
	m.t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wire.VersionPath {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"api": %d, "app": %q}`, wire.APIVersion, version)
	}))
	m.t.Cleanup(s.Close)
	code := wire.ConnectionCode{Name: "nas", Addresses: []string{s.Listener.Addr().String()}, Fingerprint: wire.FingerprintOf(s.Certificate()), Token: token}
	m.writeConfig(m.configFile(), fmt.Sprintf(`{"server": %q}`, code.Encode()))
}

// TestUpdateAheadOfTheServer asks before updating a client past the
// todomux its server runs.
func TestUpdateAheadOfTheServer(t *testing.T) {
	const question = "The server runs v0.1.0, and this installs v0.1.1. Update the server first, or this machine may not be able to reach it until you do. Update anyway?"
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	m.onServer("v0.1.0")
	wantFailure(t, m.run("update"), "the server runs v0.1.0, and this installs v0.1.1: update the server first, or this machine may not be able to reach it until you do; to update this machine anyway, run 'todomux update --yes'")
	m.wantUntouched()

	m.types("n")
	r := m.run("update")
	wantFailure(t, r, "nothing was changed")
	if r.stdout != question+" [y/N] " {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantUntouched()

	m.types("y")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Update anyway? [y/N] Installing v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n")
	if len(m.installs()) != 1 {
		t.Errorf("installed with %v", m.installs())
	}

	m.harness.host.Terminal = false
	r = m.run("update", "--yes")
	wantSuccess(t, r)
	if r.stdout != "v0.1.0 → v0.1.1\nInstalling v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
		t.Errorf("stdout = %q", r.stdout)
	}

	// A development build asks once, about both.
	m = newUpdatable(t, "dev", "v0.1.1")
	m.onServer("v0.1.0")
	wantFailure(t, m.run("update"), "this todomux is a development build, and the server runs v0.1.0: update the server first, or this machine may not be able to reach it until you do; to replace this build with v0.1.1 anyway, run 'todomux update --yes'")
	m.types("n")
	r = m.run("update")
	if want := "This replaces a development build of todomux with v0.1.1, the latest release, and the server runs v0.1.0. Update the server first, or this machine may not be able to reach it until you do. Update anyway? [y/N] "; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	m.wantUntouched()

	// The app asks it too.
	if c, err := m.checkInApp(); err != nil || c != (cli.UpdateCheck{Current: "dev", Latest: "v0.1.1", Dev: true, Due: true, ServerBehind: "v0.1.0"}) {
		t.Errorf("Check = %+v, %v", c, err)
	}
}

// checkInApp is what the app's Update todomux finds, while it runs.
func (m *machine) checkInApp() (c cli.UpdateCheck, err error) {
	m.t.Helper()
	m.inTUI = func(opts cli.TUIOptions) { c, err = opts.Update.Check(m.t.Context()) }
	defer func() { m.inTUI = nil }()
	// Where it can ask, the app opens without the server.
	m.harness.host.Terminal = true
	wantSuccess(m.t, m.run())
	return c, err
}

// TestUpdateNotAheadOfTheServer doesn't ask when the server runs the same
// todomux or a newer one, can't be reached, or is a development build,
// whose version can't be compared.
func TestUpdateNotAheadOfTheServer(t *testing.T) {
	for _, server := range []string{"v0.1.1", "v0.2.0", "dev", "", "unreachable"} {
		t.Run(server, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.1.1")
			if server == "unreachable" {
				code := wire.ConnectionCode{Addresses: []string{"127.0.0.1:1"}, Token: token}
				m.writeConfig(m.configFile(), fmt.Sprintf(`{"server": %q}`, code.Encode()))
			} else {
				m.onServer(server)
			}
			r := m.run("update")
			wantSuccess(t, r)
			if r.stdout != "v0.1.0 → v0.1.1\nInstalling v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
				t.Errorf("stdout = %q", r.stdout)
			}

			if c, err := m.checkInApp(); err != nil || c.ServerBehind != "" {
				t.Errorf("Check = %+v, %v", c, err)
			}
		})
	}

	// Nor with --db, which leaves the server alone.
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	m.onServer("v0.1.0")
	wantSuccess(t, m.run("update", "--db", filepath.Join(m.home, "other.db")))
}

// newerInApp is the newer release that an app opened now would tell of.
func (m *machine) newerInApp() (version string, err error) {
	m.t.Helper()
	m.inTUI = func(opts cli.TUIOptions) { version, err = opts.Update.Newer(m.t.Context()) }
	defer func() { m.inTUI = nil }()
	wantSuccess(m.t, m.run())
	return version, err
}

func TestNewerRelease(t *testing.T) {
	for _, tt := range []struct {
		name, version, latest string
		want                  string
		asked                 int
	}{
		{"newer", "v0.1.0", "v0.2.0", "v0.2.0", 1},
		{"same", "v0.2.0", "v0.2.0", "", 1},
		{"older", "v0.3.0", "v0.2.0", "", 1},
		{"development build", "dev", "v0.2.0", "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, tt.version, tt.latest)
			got, err := m.newerInApp()
			if err != nil || got != tt.want {
				t.Errorf("Newer = %q, %v, want %q", got, err, tt.want)
			}
			if m.goes.asked != tt.asked {
				t.Errorf("asked Go %d times, want %d", m.goes.asked, tt.asked)
			}
			m.wantUntouched()
		})
	}
}

// TestNewerReleaseOnceADay looks once a day, however often the app opens
// and whatever came of it, and remembers the last canvas beside that.
func TestNewerReleaseOnceADay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newUpdatable(t, "v0.1.0", "v0.2.0")
		want := func(when, version string, asked int) {
			t.Helper()
			got, err := m.newerInApp()
			if err != nil || got != version {
				t.Errorf("%s: Newer = %q, %v, want %q", when, got, err, version)
			}
			if m.goes.asked != asked {
				t.Errorf("%s: asked Go %d times in all, want %d", when, m.goes.asked, asked)
			}
		}
		want("at first", "v0.2.0", 1)
		if err := m.tuiOpts.RememberCanvas("Work"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		want("the same day", "", 1)
		time.Sleep(24 * time.Hour)
		want("a day later", "v0.2.0", 2)
		if m.tuiOpts.Canvas != "Work" {
			t.Errorf("opened %q, want the last canvas, Work", m.tuiOpts.Canvas)
		}

		time.Sleep(24 * time.Hour)
		m.goes.listErr = errors.New("no network")
		if got, err := m.newerInApp(); err == nil || got != "" {
			t.Errorf("Newer without a network = %q, %v, want an error", got, err)
		}
		m.goes.listErr = nil
		want("the day it failed", "", 3)
		time.Sleep(24 * time.Hour)
		want("the day after", "v0.2.0", 4)
	})
}

// TestNewerReleaseUnrecorded doesn't look when it can't write down that it
// did, as every start would then look.
func TestNewerReleaseUnrecorded(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.2.0")
	m.env["XDG_STATE_HOME"] = filepath.Join(m.home, "state")
	m.writeConfig(filepath.Join(m.home, "state"), "a file, not a directory")
	if got, err := m.newerInApp(); err == nil || got != "" || m.goes.asked != 0 {
		t.Errorf("Newer = %q, %v, having asked Go %d times; want an error, and Go not asked", got, err, m.goes.asked)
	}
}

// TestOnlyTheAppLooksForReleases runs commands with the setting on.
func TestOnlyTheAppLooksForReleases(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.2.0")
	m.writeConfig(m.configFile(), `{"updates": "notify"}`)
	for _, args := range [][]string{{"add", "Milk"}, {"show", "Inbox"}, {"config", "show"}, {"version"}} {
		r := m.run(args...)
		wantSuccess(t, r)
		if strings.Contains(r.stdout+r.stderr, "v0.2.0") {
			t.Errorf("%v printed %q, %q", args, r.stdout, r.stderr)
		}
	}
	if m.goes.asked != 0 {
		t.Errorf("asked Go %d times, want never", m.goes.asked)
	}
	wantSuccess(t, m.run())
	if m.tuiOpts.Config.Updates != "notify" {
		t.Errorf("the app's updates setting is %q, want notify", m.tuiOpts.Config.Updates)
	}
}
