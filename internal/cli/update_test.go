package cli_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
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

// fakeReleases stands in for GitHub: it publishes one release of todomux,
// the latest, laid out as the real ones are, with archives for Linux and
// macOS on amd64.
type fakeReleases struct {
	latest string
	// checksums, if set, is served as checksums.txt, and archive as every
	// archive, in place of the right ones.
	checksums, archive []byte
	// asked counts the times it was asked for the latest release, and
	// downloads are the archives it was asked for.
	asked     int
	downloads []string
}

func (f *fakeReleases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	files := map[string][]byte{}
	var sums bytes.Buffer
	for _, name := range []string{"todomux_linux_amd64.tar.gz", "todomux_darwin_amd64.tar.gz"} {
		files[name] = archiveOf("todomux", "build of "+f.latest)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(files[name]), name)
		if f.archive != nil {
			files[name] = f.archive
		}
	}
	files["checksums.txt"] = sums.Bytes()
	if f.checksums != nil {
		files["checksums.txt"] = f.checksums
	}

	dir, name := path.Split(r.URL.Path)
	switch {
	case r.URL.Path == "/releases/latest":
		f.asked++
		http.Redirect(w, r, "/releases/tag/"+f.latest, http.StatusFound)
	case r.URL.Path == "/releases/tag/"+f.latest:
	case dir == "/releases/download/"+f.latest+"/" && files[name] != nil:
		if name != "checksums.txt" {
			f.downloads = append(f.downloads, name)
		}
		w.Write(files[name])
	default:
		http.NotFound(w, r)
	}
}

// archiveOf is a release's archive, with content as the file name.
func archiveOf(name, content string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	for _, f := range [][2]string{{"README.md", "read me"}, {name, content}} {
		t.WriteHeader(&tar.Header{Name: f[0], Mode: 0o755, Size: int64(len(f[1]))})
		t.Write([]byte(f[1]))
	}
	t.Close()
	z.Close()
	return b.Bytes()
}

// newUpdatable is a machine on which todomux is at version, and the latest
// release is latest. It has no Go: running it fails the test.
func newUpdatable(t *testing.T, version, latest string) *machine {
	cli.SetVersion(t, version)
	m := newMachine(t)
	m.published = &fakeReleases{latest: latest}
	s := httptest.NewServer(m.published)
	t.Cleanup(s.Close)
	m.releases = s.URL + "/releases"
	return m
}

// wantBinary fails the test unless the file at path holds content, can be
// run, and has nothing left beside it.
func (m *machine) wantBinary(path, content string) {
	m.t.Helper()
	if got := readFile(m.t, path); got != content {
		m.t.Errorf("%s holds %q, want %q", path, got, content)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o100 == 0 {
		m.t.Errorf("%s can't be run: %v, %v", path, info.Mode(), err)
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 1 {
		m.t.Errorf("beside %s: %v, %v", path, files, err)
	}
}

// wantNotUpdated is wantUntouched, for the binary too.
func (m *machine) wantNotUpdated() {
	m.t.Helper()
	m.wantUntouched()
	m.wantBinary(m.binary(), "build 1")
	if len(m.published.downloads) > 0 {
		m.t.Errorf("downloaded %v", m.published.downloads)
	}
}

func TestUpdateUpToDate(t *testing.T) {
	m := newUpdatable(t, "v0.1.1", "v0.1.1")
	r := m.run("update")
	wantSuccess(t, r)
	if r.stdout != "already up to date (v0.1.1)\n" {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantNotUpdated()

	m = newUpdatable(t, "v0.2.0", "v0.1.1")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "this todomux, v0.2.0, is newer than the latest release, v0.1.1")
	m.wantNotUpdated()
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
	if got := m.published.downloads; !slices.Equal(got, []string{"todomux_linux_amd64.tar.gz"}) {
		t.Errorf("downloaded %v", got)
	}
	m.wantBinary(m.binary(), "build of v0.1.1")
	if m.pid == pid {
		t.Error("the service wasn't restarted")
	}
	if got := readFile(t, m.running); got != "build of v0.1.1" {
		t.Errorf("the service runs %q", got)
	}
	wantIn(t, m.run("serve", "status").stdout, "Version:    same as the installed "+m.binary())
}

// TestUpdateThroughALink restarts a service whose unit names a link to the
// file the update replaces.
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
	// This todomux is another, elsewhere.
	other := filepath.Join(m.home, "src", "todomux")
	m.writeConfig(other, "build 2")
	if err := os.Chmod(other, 0o700); err != nil {
		t.Fatal(err)
	}
	m.harness.host.Executable = other

	r := m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Installed "+other+".\n",
		"The service runs "+m.binary()+", but the update went to "+other+", so the service is still on the old version: run '"+other+" serve install' to switch it.\n")
	m.wantBinary(other, "build of v0.1.1")
	if info, err := os.Stat(other); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("its permissions are %v, %v; want them kept", info.Mode(), err)
	}
	m.wantBinary(m.binary(), "build 1")
	if m.pid != pid {
		t.Error("the service was restarted")
	}

	// One that isn't running is left so.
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

// TestUpdateWhatCantBeReplaced changes nothing when the file todomux runs
// from can't be written, nor its directory, as a package manager leaves
// them, or can't be told.
func TestUpdateWhatCantBeReplaced(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write everything")
	}
	for _, tt := range []struct {
		name  string
		setup func(t *testing.T, m *machine)
		want  func(m *machine) string
	}{
		{"the file", func(t *testing.T, m *machine) {
			if err := os.Chmod(m.binary(), 0o555); err != nil {
				t.Fatal(err)
			}
		}, func(m *machine) string {
			return "todomux can't replace " + m.binary() + ", the file it runs from (permission denied): update it with whatever installed it"
		}},
		{"its directory", func(t *testing.T, m *machine) {
			dir := filepath.Dir(m.binary())
			if err := os.Chmod(dir, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(dir, 0o755) })
		}, func(m *machine) string {
			return "todomux can't replace " + m.binary() + ", the file it runs from (permission denied): update it with whatever installed it"
		}},
		{"unknown", func(_ *testing.T, m *machine) { m.harness.host.Executable = "" }, func(*machine) string {
			return "which file this todomux runs from can't be told, so it can't be replaced"
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.1.1")
			tt.setup(t, m)
			want := tt.want(m)
			wantFailure(t, m.run("update"), want)
			m.wantNotUpdated()

			// The app's Update todomux refuses as well, at its check, and it
			// doesn't tell of a release it can't install.
			if _, err := m.checkInApp(); err == nil || err.Error() != want {
				t.Errorf("Check: %v, want %q", err, want)
			}
			if _, err := m.tuiOpts.Update.Install(t.Context(), "v0.1.1"); err == nil || err.Error() != want {
				t.Errorf("Install: %v, want %q", err, want)
			}
			if got, err := m.newerInApp(); err == nil || got != "" {
				t.Errorf("Newer = %q, %v, want an error", got, err)
			}
			m.wantNotUpdated()

			// With nothing newer it makes no difference.
			m.published.latest = "v0.1.0"
			wantSuccess(t, m.run("update"))
		})
	}
}

// TestUpdateFromALinkToTheTarget replaces the file a link leads to, not the
// link.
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
	m.wantBinary(m.binary(), "build of v0.1.1")
	if to, err := os.Readlink(link); err != nil || to != m.binary() {
		t.Errorf("the link leads to %q, %v", to, err)
	}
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
	if got := m.published.downloads; !slices.Equal(got, []string{"todomux_darwin_amd64.tar.gz"}) {
		t.Errorf("downloaded %v", got)
	}
	if slices.ContainsFunc(m.calls, func(c string) bool { return strings.HasPrefix(c, "systemctl") }) {
		t.Errorf("systemd was asked: %v", m.calls)
	}
}

func TestUpdateDevelopmentBuild(t *testing.T) {
	m := newUpdatable(t, "dev", "v0.1.1")
	wantFailure(t, m.run("update"), "this todomux is a development build: to replace it with v0.1.1, the latest release, run 'todomux update --yes'")
	m.wantNotUpdated()

	m.types("n")
	r := m.run("update")
	wantFailure(t, r, "nothing was changed")
	if r.stdout != "This replaces a development build of todomux with v0.1.1, the latest release. Go on? [y/N] " {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantNotUpdated()

	m.types("y")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Go on? [y/N] Installing v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n")
	m.wantBinary(m.binary(), "build of v0.1.1")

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
		{"unreachable", func(m *machine) { m.releases = "http://127.0.0.1:1/releases" }, "asking GitHub for the latest todomux: dial tcp 127.0.0.1:1: "},
		{"no releases", func(m *machine) { m.releases += "/none" }, "asking GitHub for the latest todomux: it answered 404 Not Found\n"},
		{"no version", func(m *machine) { m.published.latest = "" }, "asking GitHub for the latest todomux: it named no release\n"},
		{"wrong checksum", func(m *machine) { m.published.archive = archiveOf("todomux", "another") }, "the downloaded todomux_linux_amd64.tar.gz doesn't match the checksum of todomux v0.1.1, so it wasn't installed\n"},
		{"no build", func(m *machine) { m.harness.host.Arch = "riscv64" }, "todomux v0.1.1 has no build for this machine (linux/riscv64)\n"},
		{"no archive", func(m *machine) {
			m.harness.host.Arch = "arm64"
			m.published.checksums = []byte("00  todomux_linux_arm64.tar.gz\n")
		}, "the release of todomux v0.1.1 has no todomux_linux_arm64.tar.gz\n"},
		{"no todomux in the archive", func(m *machine) {
			m.published.archive = archiveOf("other", "x")
			m.published.checksums = fmt.Appendf(nil, "%x  todomux_linux_amd64.tar.gz\n", sha256.Sum256(m.published.archive))
		}, "putting todomux v0.1.1 in place of "},
		{"no release source", func(m *machine) { m.releases = "" }, "todomux can't update itself here"},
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
			installing := slices.Contains([]string{"wrong checksum", "no build", "no archive", "no todomux in the archive"}, tt.name)
			if said := strings.Contains(r.stdout, "Installing v0.1.1, which may take a minute.\n"); said != installing {
				t.Errorf("stdout = %q", r.stdout)
			}
			m.wantUntouched()
			m.wantBinary(m.binary(), "build 1")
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
	m.wantNotUpdated()

	m.types("n")
	r := m.run("update")
	wantFailure(t, r, "nothing was changed")
	if r.stdout != question+" [y/N] " {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantNotUpdated()

	m.types("y")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Update anyway? [y/N] Installing v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n")
	m.wantBinary(m.binary(), "build of v0.1.1")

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
	m.wantNotUpdated()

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
			if m.published.asked != tt.asked {
				t.Errorf("looked %d times, want %d", m.published.asked, tt.asked)
			}
			m.wantNotUpdated()
		})
	}
}

// TestNewerReleaseOnceADay looks once a day, however often the app opens
// and whatever came of it, and remembers the last canvas beside that.
func TestNewerReleaseOnceADay(t *testing.T) {
	// Its server stays outside the bubble, whose time stands still while
	// anything in there waits for the network.
	m := newUpdatable(t, "v0.1.0", "v0.2.0")
	synctest.Test(t, func(t *testing.T) {
		m.t, m.harness.t = t, t
		want := func(when, version string, asked int) {
			t.Helper()
			got, err := m.newerInApp()
			if err != nil || got != version {
				t.Errorf("%s: Newer = %q, %v, want %q", when, got, err, version)
			}
			if m.published.asked != asked {
				t.Errorf("%s: looked %d times in all, want %d", when, m.published.asked, asked)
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
		there := m.releases
		m.releases = "http://127.0.0.1:1/releases"
		if got, err := m.newerInApp(); err == nil || got != "" {
			t.Errorf("Newer without a network = %q, %v, want an error", got, err)
		}
		m.releases = there
		want("the day it failed", "", 2)
		time.Sleep(24 * time.Hour)
		want("the day after", "v0.2.0", 3)
	})
}

// TestNewerReleaseUnrecorded doesn't look when it can't write down that it
// did, as every start would then look.
func TestNewerReleaseUnrecorded(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.2.0")
	m.env["XDG_STATE_HOME"] = filepath.Join(m.home, "state")
	m.writeConfig(filepath.Join(m.home, "state"), "a file, not a directory")
	if got, err := m.newerInApp(); err == nil || got != "" || m.published.asked != 0 {
		t.Errorf("Newer = %q, %v, having looked %d times; want an error, and Go not asked", got, err, m.published.asked)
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
	if m.published.asked != 0 {
		t.Errorf("looked %d times, want never", m.published.asked)
	}
	wantSuccess(t, m.run())
	if m.tuiOpts.Config.Updates != "notify" {
		t.Errorf("the app's updates setting is %q, want notify", m.tuiOpts.Config.Updates)
	}
}
