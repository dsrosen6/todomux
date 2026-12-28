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

// fakeReleases stands in for GitHub: it publishes releases of todomux, laid
// out as the real ones are, with archives for Linux and macOS on amd64.
type fakeReleases struct {
	latest string
	// older are those before the latest, the newest first, and breaking are
	// the ones with breaking changes. noFeed has the list of them fail.
	older    []string
	breaking []string
	noFeed   bool
	// checksums, if set, is served as checksums.txt, and archive as every
	// archive, in place of the right ones.
	checksums, archive []byte
	// asked counts the times it was asked for the latest release, and
	// downloads are the archives it was asked for.
	asked     int
	downloads []string
	// downloading, if set, runs before an archive is sent.
	downloading func(r *http.Request)
}

// feed is the list of releases, two at a time.
func (f *fakeReleases) feed(after string) string {
	all := append([]string{f.latest}, f.older...)
	all = all[slices.Index(all, after)+1:]
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><feed xmlns="http://www.w3.org/2005/Atom"><title>Releases</title>`)
	for _, v := range all[:min(2, len(all))] {
		notes := "&lt;h2&gt;Highlights&lt;/h2&gt;&lt;p&gt;No Breaking changes here&lt;/p&gt;"
		if slices.Contains(f.breaking, v) {
			notes += "\n&lt;h2&gt;Breaking changes&lt;/h2&gt;"
		}
		fmt.Fprintf(&b, `<entry><link rel="alternate" type="text/html" href="https://github.com/dsrosen6/todomux/releases/tag/%s"/><content type="html">%s</content></entry>`, v, notes)
	}
	b.WriteString("</feed>")
	return b.String()
}

func (f *fakeReleases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dir, name := path.Split(r.URL.Path)
	version := path.Base(dir)
	files := map[string][]byte{}
	var sums bytes.Buffer
	for _, name := range []string{"todomux_linux_amd64.tar.gz", "todomux_darwin_amd64.tar.gz"} {
		files[name] = archiveOf("todomux", "build of "+version)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(files[name]), name)
		if f.archive != nil {
			files[name] = f.archive
		}
	}
	files["checksums.txt"] = sums.Bytes()
	if f.checksums != nil {
		files["checksums.txt"] = f.checksums
	}

	switch {
	case r.URL.Path == "/releases.atom" && !f.noFeed:
		fmt.Fprint(w, f.feed(r.URL.Query().Get("after")))
	case r.URL.Path == "/releases/latest":
		f.asked++
		http.Redirect(w, r, "/releases/tag/"+f.latest, http.StatusFound)
	case r.URL.Path == "/releases/tag/"+f.latest:
	case dir == "/releases/download/"+version+"/" && (version == f.latest || slices.Contains(f.older, version)) && files[name] != nil:
		if name != "checksums.txt" {
			f.downloads = append(f.downloads, name)
			if f.downloading != nil {
				f.downloading(r)
			}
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
	want := "v0.1.0 → v0.1.1\nDownloading v0.1.1, which may take a minute.\nInstalled " + m.binary() + ".\nRestarted the service on it: the server answers at 127.0.0.1:" + port + ".\n"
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
			// doesn't tell of a release it can't install, unless it was to
			// install that by itself.
			m.withUpdater(func(u *cli.Updater) {
				if _, err := u.Check(t.Context(), nil); err == nil || err.Error() != want {
					t.Errorf("Check: %v, want %q", err, want)
				}
				if _, err := u.Install(t.Context(), "v0.1.1"); err == nil || err.Error() != want {
					t.Errorf("Install: %v, want %q", err, want)
				}
			})
			if got := m.look(false); got != (cli.UpdateNews{}) {
				t.Errorf("Look = %+v, want nothing", got)
			}
			m.forgetLook()
			if got := m.look(true); got.Failed == nil || got.Failed.Error() != "couldn't update todomux to v0.1.1: "+want {
				t.Errorf("Look = %+v, want %q", got, want)
			}
			m.wantNotUpdated()

			// Nor of the server's version.
			m.onServer("v0.1.1", newerAPI)
			if got := m.follow(false); got != (cli.UpdateNews{}) {
				t.Errorf("Follow = %+v, want nothing", got)
			}
			if got := m.follow(true); got.Failed == nil || got.Failed.Error() != "couldn't update todomux to v0.1.1: "+want {
				t.Errorf("Follow = %+v, want %q", got, want)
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
	if r.stdout != "v0.1.0 → v0.1.1\nDownloading v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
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
	wantFailure(t, m.run("update"), "this replaces a development build of todomux with v0.1.1, the latest release; to install v0.1.1 anyway, run 'todomux update --yes'")
	m.wantNotUpdated()

	m.types("n")
	r := m.run("update")
	wantFailure(t, r, "nothing was changed")
	if r.stdout != "This replaces a development build of todomux with v0.1.1, the latest release. Update anyway? [y/N] " {
		t.Errorf("stdout = %q", r.stdout)
	}
	m.wantNotUpdated()

	m.types("y")
	r = m.run("update")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Update anyway? [y/N] dev → v0.1.1\nDownloading v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n")
	m.wantBinary(m.binary(), "build of v0.1.1")

	m.harness.host.Terminal = false
	r = m.run("update", "--yes")
	wantSuccess(t, r)
	if r.stdout != "dev → v0.1.1\nDownloading v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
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
			if said := strings.Contains(r.stdout, "Downloading v0.1.1, which may take a minute.\n"); said != installing {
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
	m.withUpdater(func(u *cli.Updater) {
		c, err := u.Check(t.Context(), nil)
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
	})
	if m.pid == pid {
		t.Error("the service wasn't restarted")
	}
}

// withUpdater calls fn with the app's Updater while the app runs.
func (m *machine) withUpdater(fn func(*cli.Updater)) {
	m.t.Helper()
	m.inTUI = func(opts cli.TUIOptions) { fn(opts.Update) }
	defer func() { m.inTUI = nil }()
	// Where it can ask, the app opens without the server.
	m.harness.host.Terminal = true
	wantSuccess(m.t, m.run())
}

// checkInApp is what the app's Update todomux finds.
func (m *machine) checkInApp() (c cli.UpdateCheck, err error) {
	m.t.Helper()
	m.withUpdater(func(u *cli.Updater) { c, err = u.Check(m.t.Context(), nil) })
	return c, err
}

// onServer makes m a client of a server that runs todomux at version, speaks
// API version api, and answers nothing but that.
func (m *machine) onServer(version string, api int) {
	m.t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wire.VersionPath {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"api": %d, "app": %q}`, api, version)
	}))
	m.t.Cleanup(s.Close)
	code := wire.ConnectionCode{Name: "nas", Addresses: []string{s.Listener.Addr().String()}, Fingerprint: wire.FingerprintOf(s.Certificate()), Token: token}
	m.writeConfig(m.configFile(), fmt.Sprintf(`{"server": %q}`, code.Encode()))
}

// offServer makes m a client of a server that doesn't answer.
func (m *machine) offServer() {
	m.t.Helper()
	code := wire.ConnectionCode{Addresses: []string{"127.0.0.1:1"}, Token: token}
	m.writeConfig(m.configFile(), fmt.Sprintf(`{"server": %q}`, code.Encode()))
}

const (
	sameAPI  = wire.APIVersion
	newerAPI = wire.APIVersion + 1
	olderAPI = wire.APIVersion - 1
)

// TestUpdateApartFromTheServer asks before a client gets a release that its
// server can't talk to, whether or not it can talk to the server now.
func TestUpdateApartFromTheServer(t *testing.T) {
	for _, tt := range []struct {
		name            string
		current, server string
		serverAPI, api  int // api is the latest release's, 0 when it can't say
		reason          string
	}{
		{"older server", "v0.1.0", "v0.1.0", sameAPI, newerAPI,
			"The server runs v0.1.0, which v0.3.0 can't talk to: this machine won't reach the server until that is updated."},
		{"server of a development build", "v0.1.0", "dev", sameAPI, newerAPI,
			"The server runs a development build, which v0.3.0 can't talk to: this machine won't reach the server until that is updated."},
		{"release that can't say", "v0.1.0", "v0.1.0", sameAPI, 0,
			"The server runs v0.1.0, which v0.3.0 may not be able to talk to: this machine may not reach the server until that is updated."},
		{"server that refuses this one", "v0.2.0", "v0.1.0", olderAPI, sameAPI,
			"The server runs v0.1.0, which v0.3.0 can't talk to: this machine won't reach the server until that is updated."},
		{"server ahead of every release", "v0.1.0", "dev", newerAPI, sameAPI,
			"The server runs a development build, which v0.3.0 is too old to talk to: this machine won't reach the server with it."},
		{"development build", "dev", "v0.1.0", sameAPI, newerAPI,
			"This replaces a development build of todomux with v0.3.0, the latest release. The server runs v0.1.0, which v0.3.0 can't talk to: this machine won't reach the server until that is updated."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, tt.current, "v0.3.0")
			m.apis = map[string]int{"v0.3.0": tt.api}
			m.onServer(tt.server, tt.serverAPI)
			downloading := tt.current + " → v0.3.0\nDownloading v0.3.0, which may take a minute.\n"

			wantFailure(t, m.run("update"), strings.ToLower(tt.reason[:1])+strings.TrimSuffix(tt.reason[1:], ".")+"; to install v0.3.0 anyway, run 'todomux update --yes'")
			m.wantUntouched()
			m.wantBinary(m.binary(), "build 1")

			m.types("n")
			r := m.run("update")
			wantFailure(t, r, "nothing was changed")
			if want := downloading + tt.reason + " Update anyway? [y/N] "; r.stdout != want {
				t.Errorf("stdout = %q, want %q", r.stdout, want)
			}
			m.wantBinary(m.binary(), "build 1")

			// The app asks it too.
			want := cli.UpdateCheck{Current: tt.current, Latest: "v0.3.0", Due: true, Reason: tt.reason}
			if c, err := m.checkInApp(); err != nil || c != want {
				t.Errorf("Check = %+v, %v, want %+v", c, err, want)
			}

			m.published.downloads = nil
			m.types("y")
			r = m.run("update")
			wantSuccess(t, r)
			wantIn(t, r.stdout, "Update anyway? [y/N] Installed "+m.binary()+".\n")
			m.wantBinary(m.binary(), "build of v0.3.0")
			if len(m.published.downloads) != 1 {
				t.Errorf("downloaded %v, want it once", m.published.downloads)
			}

			m.build("build 1")
			m.harness.host.Terminal = false
			r = m.run("update", "--yes")
			wantSuccess(t, r)
			if r.stdout != downloading+"Installed "+m.binary()+".\n" {
				t.Errorf("stdout = %q", r.stdout)
			}
		})
	}
}

// TestUpdateToTheServersVersion offers the version that the server runs, when
// that is newer than this one and the latest can't talk to it.
func TestUpdateToTheServersVersion(t *testing.T) {
	const reason = "The server runs v0.2.0, which v0.3.0 can't talk to: this machine won't reach the server until that is updated."
	for _, tt := range []struct {
		name, answer, installed string
	}{
		{"the server's", "3\n1", "v0.2.0"},
		{"the latest", "2", "v0.3.0"},
		{"neither", "", ""},
		{"no", "n", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.3.0")
			m.published.older = []string{"v0.2.0", "v0.1.0"}
			m.apis = map[string]int{"v0.3.0": newerAPI + 1}
			m.onServer("v0.2.0", newerAPI) // which refuses this one
			m.types(tt.answer)
			r := m.run("update")
			wantIn(t, r.stdout, reason+"\n\n  1   v0.2.0, which the server runs\n  2   v0.3.0, the latest release\n\nWhich to install, 1 or 2 [neither]: ")
			if tt.installed == "" {
				wantFailure(t, r, "nothing was changed")
				m.wantBinary(m.binary(), "build 1")
			} else {
				wantSuccess(t, r)
				m.wantBinary(m.binary(), "build of "+tt.installed)
			}

			want := cli.UpdateCheck{Current: "v0.1.0", Latest: "v0.3.0", Due: true, Reason: reason, Instead: "v0.2.0"}
			if c, err := m.checkInApp(); err != nil || c != want {
				t.Errorf("Check = %+v, %v, want %+v", c, err, want)
			}
		})
	}
}

// TestUpdateWithTheServer doesn't ask when the latest release speaks the
// server's API version, whatever the server's release and even if this one
// doesn't, nor when the server can't be reached.
func TestUpdateWithTheServer(t *testing.T) {
	for _, tt := range []struct {
		name      string
		server    string
		serverAPI int
		api       int
	}{
		{"older server", "v0.1.0", sameAPI, sameAPI},
		{"newer server", "v0.2.0", sameAPI, sameAPI},
		{"development build", "dev", sameAPI, sameAPI},
		{"server that refuses this one", "v0.1.5", newerAPI, newerAPI},
		{"the server's own release", "v0.1.1", newerAPI, 0},
		{"development build and a release that can't say", "dev", sameAPI, 0},
		{"unreachable", "", 0, newerAPI},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.1.1")
			m.apis = map[string]int{"v0.1.1": tt.api}
			if tt.serverAPI == 0 {
				m.offServer()
			} else {
				m.onServer(tt.server, tt.serverAPI)
			}
			if c, err := m.checkInApp(); err != nil || c.Reason != "" || c.Instead != "" {
				t.Errorf("Check = %+v, %v", c, err)
			}
			r := m.run("update")
			wantSuccess(t, r)
			if r.stdout != "v0.1.0 → v0.1.1\nDownloading v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
				t.Errorf("stdout = %q", r.stdout)
			}
			m.wantBinary(m.binary(), "build of v0.1.1")
		})
	}

	// Nor with --db, which leaves the server alone.
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	m.apis = map[string]int{"v0.1.1": newerAPI}
	m.onServer("v0.1.0", sameAPI)
	wantSuccess(t, m.run("update", "--db", filepath.Join(m.home, "other.db")))
}

// TestVersionJSON is the answer that every older todomux relies on.
func TestVersionJSON(t *testing.T) {
	cli.SetVersion(t, "v0.4.0")
	r := newHarness(t).run("version", "--json")
	wantSuccess(t, r)
	if want := fmt.Sprintf(`{"api":%d,"app":"v0.4.0"}`+"\n", wire.APIVersion); r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
}

// look is what an app opened now does or finds by itself about new releases.
func (m *machine) look(auto bool, args ...string) (news cli.UpdateNews) {
	m.t.Helper()
	m.inTUI = func(opts cli.TUIOptions) { news = opts.Update.Look(m.t.Context(), auto) }
	defer func() { m.inTUI = nil }()
	m.harness.host.Terminal = true
	wantSuccess(m.t, m.run(args...))
	return news
}

// follow is what it does or finds about its server's.
func (m *machine) follow(auto bool, args ...string) (news cli.UpdateNews) {
	m.t.Helper()
	m.inTUI = func(opts cli.TUIOptions) { news = opts.Update.Follow(m.t.Context(), auto) }
	defer func() { m.inTUI = nil }()
	m.harness.host.Terminal = true
	wantSuccess(m.t, m.run(args...))
	return news
}

// forgetLook has the next app look as on another day.
func (m *machine) forgetLook() {
	m.t.Helper()
	if err := os.RemoveAll(filepath.Join(m.home, ".local", "state", "todomux")); err != nil {
		m.t.Fatal(err)
	}
}

func TestNewerRelease(t *testing.T) {
	for _, tt := range []struct {
		name, version, latest string
		setup                 func(m *machine)
		want                  cli.UpdateNews
		asked                 int
	}{
		{"newer", "v0.1.0", "v0.2.0", nil, cli.UpdateNews{Latest: "v0.2.0"}, 1},
		{"same", "v0.2.0", "v0.2.0", nil, cli.UpdateNews{}, 1},
		{"older", "v0.3.0", "v0.2.0", nil, cli.UpdateNews{}, 1},
		{"development build", "dev", "v0.2.0", nil, cli.UpdateNews{}, 0},
		{"older server", "v0.1.0", "v0.2.0", func(m *machine) { m.onServer("v0.1.0", sameAPI) }, cli.UpdateNews{Latest: "v0.2.0", Server: "v0.1.0"}, 1},
		{"server that refuses this one", "v0.1.0", "v0.3.0", func(m *machine) { m.onServer("v0.2.0", newerAPI) }, cli.UpdateNews{Latest: "v0.3.0", Server: "v0.2.0"}, 1},
		{"server of a development build", "v0.1.0", "v0.2.0", func(m *machine) { m.onServer("dev", sameAPI) }, cli.UpdateNews{Latest: "v0.2.0"}, 1},
		{"unreachable server", "v0.1.0", "v0.2.0", (*machine).offServer, cli.UpdateNews{Latest: "v0.2.0"}, 1},
		// Which Follow tells of.
		{"the server's own", "v0.1.0", "v0.2.0", func(m *machine) { m.onServer("v0.2.0", sameAPI) }, cli.UpdateNews{}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, tt.version, tt.latest)
			if tt.setup != nil {
				tt.setup(m)
			}
			if got := m.look(false); got != tt.want {
				t.Errorf("Look = %+v, want %+v", got, tt.want)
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
			if got := m.look(false); got != (cli.UpdateNews{Latest: version}) {
				t.Errorf("%s: Look = %+v, want %q", when, got, version)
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
		// Nothing says why it failed, with auto neither.
		if got := m.look(true); got != (cli.UpdateNews{}) {
			t.Errorf("Look without a network = %+v, want nothing", got)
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
	if got := m.look(true); got != (cli.UpdateNews{}) || m.published.asked != 0 {
		t.Errorf("Look = %+v, having looked %d times; want neither", got, m.published.asked)
	}
}

// TestServersNewerRelease tells of the release that the server runs when it
// is newer, once in a run.
func TestServersNewerRelease(t *testing.T) {
	for _, api := range []int{sameAPI, newerAPI} {
		m := newUpdatable(t, "v0.1.0", "v0.3.0")
		m.onServer("v0.2.0", api)
		m.withUpdater(func(u *cli.Updater) {
			if got := u.Follow(t.Context(), false); got != (cli.UpdateNews{Server: "v0.2.0"}) {
				t.Errorf("Follow = %+v, want v0.2.0", got)
			}
			if got := u.Follow(t.Context(), false); got != (cli.UpdateNews{}) {
				t.Errorf("Follow again = %+v, want nothing", got)
			}
		})
		m.wantNotUpdated()
	}
}

// TestAutoFollowsTheServer installs the server's version on a client, not a
// later release, whether the server takes this one or refuses it.
func TestAutoFollowsTheServer(t *testing.T) {
	for _, api := range []int{sameAPI, newerAPI} {
		m := newUpdatable(t, "v0.1.0", "v0.3.0")
		m.published.older = []string{"v0.2.0", "v0.1.0"}
		m.onServer("v0.2.0", api)
		m.withUpdater(func(u *cli.Updater) {
			if got := u.Look(t.Context(), true); got != (cli.UpdateNews{Latest: "v0.3.0", Server: "v0.2.0"}) {
				t.Errorf("Look = %+v, want it to tell of v0.3.0", got)
			}
			m.wantBinary(m.binary(), "build 1")
			if got := u.Follow(t.Context(), true); got != (cli.UpdateNews{Installed: "v0.2.0"}) {
				t.Errorf("Follow = %+v, want v0.2.0 installed", got)
			}
			m.wantBinary(m.binary(), "build of v0.2.0")
			// Once, though this todomux is still the old one.
			if got := u.Follow(t.Context(), true); got != (cli.UpdateNews{}) || len(m.published.downloads) != 1 {
				t.Errorf("Follow again = %+v, having downloaded %v", got, m.published.downloads)
			}
		})
		m.wantUntouched()
	}
}

// TestAutoInstallsNothing is every case in which a client is left as it is.
func TestAutoInstallsNothing(t *testing.T) {
	for _, tt := range []struct {
		name, current string
		setup         func(m *machine)
		args          []string
	}{
		{"older server", "v0.2.0", func(m *machine) { m.onServer("v0.1.0", sameAPI) }, nil},
		{"older server that refuses this one", "v0.2.0", func(m *machine) { m.onServer("v0.1.0", olderAPI) }, nil},
		{"same server", "v0.2.0", func(m *machine) { m.onServer("v0.2.0", sameAPI) }, nil},
		{"server of a development build", "v0.1.0", func(m *machine) { m.onServer("dev", newerAPI) }, nil},
		{"server of no version", "v0.1.0", func(m *machine) { m.onServer("v9.9.9/../../x", newerAPI) }, nil},
		{"unreachable server", "v0.1.0", (*machine).offServer, nil},
		{"bad connection code", "v0.1.0", func(m *machine) { m.writeConfig(m.configFile(), `{"server": "todomux_x"}`) }, nil},
		{"development build", "dev", func(m *machine) { m.onServer("v0.2.0", newerAPI) }, nil},
		{"--db", "v0.1.0", func(m *machine) { m.onServer("v0.2.0", sameAPI) }, []string{"--db", "other.db"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, tt.current, "v0.3.0")
			m.published.older = []string{"v0.2.0", "v0.1.0"}
			tt.setup(m)
			if len(tt.args) > 0 {
				tt.args[1] = filepath.Join(m.home, tt.args[1])
			}
			if got := m.follow(true, tt.args...); got != (cli.UpdateNews{}) {
				t.Errorf("Follow = %+v, want nothing", got)
			}
			// Nor the latest release, which it tells of as notify does.
			news := m.look(true, tt.args...)
			if want := tt.current != "dev"; news.Installed != "" || news.Failed != nil || (news.Latest == "v0.3.0") != want {
				t.Errorf("Look = %+v", news)
			}
			m.wantNotUpdated()
		})
	}
}

// TestAutoOnAServer never replaces the file that this machine's own service
// runs, nor restarts it, but tells of a release as notify does. Where the
// service runs another, that is no obstacle.
func TestAutoOnAServer(t *testing.T) {
	install := func(m *machine) {
		m.t.Helper()
		config := readFile(m.t, m.configFile())
		wantSuccess(m.t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(m.t)))
		m.t.Cleanup(m.halt)
		m.writeConfig(m.configFile(), config)
	}
	for _, tt := range []struct {
		name  string
		setup func(m *machine)
		own   bool
	}{
		{"running", func(*machine) {}, true},
		{"stopped", (*machine).halt, true},
		{"unit todomux didn't write", func(m *machine) { m.writeConfig(m.unit(), "[Service]\nExecStart=x\n") }, true},
		{"unit that can't be read", func(m *machine) {
			mark, _, _ := strings.Cut(readFile(m.t, m.unit()), "\n")
			m.writeConfig(m.unit(), mark+"\n")
		}, true},
		{"out of reach", func(m *machine) { m.busErr = errors.New("no bus") }, true},
		{"another file", func(m *machine) {
			other := filepath.Join(m.home, "other", "todomux")
			m.writeConfig(other, "build 1")
			if err := os.Chmod(other, 0o755); err != nil {
				m.t.Fatal(err)
			}
			m.harness.host.Executable = other
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.3.0")
			m.published.older = []string{"v0.2.0", "v0.1.0"}
			m.writeConfig(m.configFile(), "{}")
			install(m)
			tt.setup(m)
			pid := m.pid

			news := m.look(true)
			if want := (cli.UpdateNews{Latest: "v0.3.0"}); tt.own && news != want {
				t.Errorf("Look = %+v, want %+v", news, want)
			}
			if want := (cli.UpdateNews{Installed: "v0.3.0"}); !tt.own && news != want {
				t.Errorf("Look = %+v, want %+v", news, want)
			}

			// A client too.
			if !tt.own {
				m.setup(m.harness.host.Executable, "build 1")
			}
			m.onServer("v0.2.0", sameAPI)
			news = m.follow(true)
			if want := (cli.UpdateNews{Server: "v0.2.0"}); tt.own && news != want {
				t.Errorf("Follow = %+v, want %+v", news, want)
			}
			if want := (cli.UpdateNews{Installed: "v0.2.0"}); !tt.own && news != want {
				t.Errorf("Follow = %+v, want %+v", news, want)
			}
			m.wantBinary(m.binary(), "build 1")
			if m.pid != pid {
				t.Error("the service was restarted")
			}
		})
	}
}

// setup puts a program that holds content at path.
func (m *machine) setup(path, content string) {
	m.t.Helper()
	// Made beside the old one, as an update does: some file systems, such as
	// ext4, give a file made after a delete the inode of the deleted one.
	made := path + ".new"
	m.writeConfig(made, content)
	if err := os.Chmod(made, 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.Rename(made, path); err != nil {
		m.t.Fatal(err)
	}
}

// TestAutoInstallsTheLatest does so where there is no server, after one look
// a day, breaking changes or not, and says when there are some, also in a
// release skipped on the way.
func TestAutoInstallsTheLatest(t *testing.T) {
	for _, tt := range []struct {
		name     string
		breaking []string
		noFeed   bool
		want     cli.UpdateNews
	}{
		{"nothing breaking", nil, false, cli.UpdateNews{Installed: "v0.5.0"}},
		{"breaking", []string{"v0.5.0"}, false, cli.UpdateNews{Installed: "v0.5.0", Breaking: true, Notes: "NOTES"}},
		{"breaking on the way", []string{"v0.2.0"}, false, cli.UpdateNews{Installed: "v0.5.0", Breaking: true, Notes: "NOTES"}},
		{"breaking before", []string{"v0.1.0", "v0.0.9"}, false, cli.UpdateNews{Installed: "v0.5.0"}},
		{"can't be told", nil, true, cli.UpdateNews{Installed: "v0.5.0", Notes: "NOTES"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatable(t, "v0.1.0", "v0.5.0")
			m.published.older = []string{"v0.4.0", "v0.3.0", "v0.2.0", "v0.1.0", "v0.0.9"}
			m.published.breaking, m.published.noFeed = tt.breaking, tt.noFeed
			if tt.want.Notes != "" {
				tt.want.Notes = m.releases
			}
			if got := m.look(true); got != tt.want {
				t.Errorf("Look = %+v, want %+v", got, tt.want)
			}
			m.wantUntouched()
			m.wantBinary(m.binary(), "build of v0.5.0")
			if got := m.look(true); got != (cli.UpdateNews{}) || m.published.asked != 1 {
				t.Errorf("Look again = %+v, having looked %d times", got, m.published.asked)
			}
		})
	}

	m := newUpdatable(t, "dev", "v0.5.0")
	if got := m.look(true); got != (cli.UpdateNews{}) || m.published.asked != 0 {
		t.Errorf("a development build looked %d times: %+v", m.published.asked, got)
	}
	m.wantNotUpdated()
}

// TestAutoSaysWhatBreaksOnAClient counts only up to the server's version.
func TestAutoSaysWhatBreaksOnAClient(t *testing.T) {
	for _, tt := range []struct {
		breaking string
		want     bool
	}{{"v0.2.0", true}, {"v0.3.0", true}, {"v0.4.0", false}} {
		m := newUpdatable(t, "v0.1.0", "v0.4.0")
		m.published.older = []string{"v0.3.0", "v0.2.0", "v0.1.0"}
		m.published.breaking = []string{tt.breaking}
		m.onServer("v0.3.0", newerAPI)
		if got := m.follow(true); got.Installed != "v0.3.0" || got.Breaking != tt.want || (got.Notes != "") != tt.want {
			t.Errorf("breaking changes in %s: Follow = %+v", tt.breaking, got)
		}
	}
}

// TestAutoFails leaves the file as it was, says why once in a run, and tries
// again at the next start.
func TestAutoFails(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.2.0")
	m.published.archive = archiveOf("todomux", "another")
	m.onServer("v0.2.0", newerAPI)
	const why = "couldn't update todomux to v0.2.0: the downloaded todomux_linux_amd64.tar.gz doesn't match the checksum of todomux v0.2.0, so it wasn't installed"
	m.withUpdater(func(u *cli.Updater) {
		if got := u.Follow(t.Context(), true); got.Failed == nil || got.Failed.Error() != why || got.Installed != "" {
			t.Errorf("Follow = %+v, want %q", got, why)
		}
		if got := u.Follow(t.Context(), true); got != (cli.UpdateNews{}) {
			t.Errorf("Follow again = %+v, want nothing", got)
		}
	})
	m.wantBinary(m.binary(), "build 1")

	m.published.archive = nil
	if got := m.follow(true); got != (cli.UpdateNews{Installed: "v0.2.0"}) {
		t.Errorf("Follow at the next start = %+v", got)
	}

	// Without a server it is said too, and the look was that day's.
	m = newUpdatable(t, "v0.1.0", "v0.2.0")
	m.published.archive = archiveOf("todomux", "another")
	if got := m.look(true); got.Failed == nil || got.Failed.Error() != why {
		t.Errorf("Look = %+v, want %q", got, why)
	}
	m.wantBinary(m.binary(), "build 1")
	m.published.archive = nil
	if got := m.look(true); got != (cli.UpdateNews{}) {
		t.Errorf("Look again that day = %+v", got)
	}
	m.forgetLook()
	if got := m.look(true); got != (cli.UpdateNews{Installed: "v0.2.0"}) {
		t.Errorf("Look the next day = %+v", got)
	}
}

// TestAutoLeavesAnotherUpdate doesn't replace a todomux that has come into
// this one's place since it started, before or during the download: it may be
// newer.
func TestAutoLeavesAnotherUpdate(t *testing.T) {
	for _, during := range []bool{false, true} {
		m := newUpdatable(t, "v0.1.0", "v0.3.0")
		m.published.older = []string{"v0.2.0"}
		m.onServer("v0.2.0", sameAPI)
		m.withUpdater(func(u *cli.Updater) {
			if during {
				m.published.downloading = func(*http.Request) { m.setup(m.binary(), "build 2") }
			} else {
				m.setup(m.binary(), "build 2")
			}
			if got := u.Follow(t.Context(), true); got != (cli.UpdateNews{}) {
				t.Errorf("Follow = %+v, want nothing", got)
			}
		})
		m.wantBinary(m.binary(), "build 2")
	}
}

// TestQuitWhileUpdating ends the app during a download: it doesn't wait for
// it, and leaves the file as it was with nothing beside it.
func TestQuitWhileUpdating(t *testing.T) {
	m := newUpdatable(t, "v0.1.0", "v0.2.0")
	started, held := make(chan struct{}), make(chan struct{})
	m.published.downloading = func(r *http.Request) {
		close(started)
		select {
		case <-held:
		case <-r.Context().Done():
		}
	}
	news := make(chan cli.UpdateNews, 1)
	m.withUpdater(func(u *cli.Updater) {
		go func() { news <- u.Look(t.Context(), true) }()
		<-started
	})
	m.wantBinary(m.binary(), "build 1")
	if got := <-news; got != (cli.UpdateNews{}) {
		t.Errorf("Look = %+v, want nothing", got)
	}
	close(held)
	m.wantBinary(m.binary(), "build 1")

	// Nor does anything start after it.
	if _, err := m.tuiOpts.Update.Install(t.Context(), "v0.2.0"); err == nil {
		t.Error("installed after the app had ended")
	}
	m.wantBinary(m.binary(), "build 1")
}

// TestOnlyTheAppLooksForReleases runs commands with the setting on.
func TestOnlyTheAppLooksForReleases(t *testing.T) {
	for _, updates := range []string{"notify", "auto"} {
		m := newUpdatable(t, "v0.1.0", "v0.2.0")
		m.writeConfig(m.configFile(), fmt.Sprintf(`{"updates": %q}`, updates))
		for _, args := range [][]string{{"add", "Milk"}, {"show", "Inbox"}, {"config", "show"}, {"version"}, {"mcp"}} {
			m.stdin = strings.NewReader("")
			r := m.run(args...)
			wantSuccess(t, r)
			if strings.Contains(r.stdout+r.stderr, "v0.2.0") {
				t.Errorf("%v printed %q, %q", args, r.stdout, r.stderr)
			}
		}
		if m.published.asked != 0 {
			t.Errorf("looked %d times, want never", m.published.asked)
		}
		m.wantNotUpdated()
		wantSuccess(t, m.run())
		if m.tuiOpts.Config.Updates != updates {
			t.Errorf("the app's updates setting is %q, want %s", m.tuiOpts.Config.Updates, updates)
		}
	}
}
