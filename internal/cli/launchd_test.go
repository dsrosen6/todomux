package cli_test

import (
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
)

const agent = "gui/1000/com.github.dsrosen6.todomux"

// launchd is what a pretend Mac has in place of systemd. It has todomux's
// agent at most, and starting that runs its `todomux serve` for real.
type launchd struct {
	loggedOut bool
	// path is the file of the agent that is loaded, or empty for none.
	path     string
	disabled bool
	// lingers is how many more times the service is there after a bootout,
	// and refusals how many more times one is refused after that.
	lingers, refusals int
	leaving           bool
	// failing says that the service keeps exiting.
	failing bool
	started time.Time
	// listeners are what lsof prints of other processes that listen.
	listeners string
}

// newMac is a pretend Mac whose user is logged in. The login session's
// environment has variables that would change what the service serves.
func newMac(t *testing.T) *machine {
	m := newMachine(t)
	m.becomeMac()
	return m
}

func (m *machine) becomeMac() {
	m.mac = &launchd{}
	m.harness.host.OS = "darwin"
	m.harness.host.ExePath = func(int) string {
		m.t.Error("a Mac has no /proc")
		return ""
	}
}

func (m *machine) logFile() string { return filepath.Join(m.home, "Library", "Logs", "todomux.log") }

func (m *machine) launchd(c daemon.Command, line string) ([]byte, error) {
	l := m.mac
	if c.Name == "launchctl" && l.loggedOut {
		return nil, errors.New("Domain does not support specified action")
	}
	switch {
	case line == "launchctl print gui/1000":
		return []byte("gui/1000 = {\n\ttype = login\n}\n"), nil
	case line == "launchctl print "+agent:
		if l.leaving {
			if l.lingers--; l.lingers < 0 {
				l.leaving, l.path = false, ""
			}
		}
		if l.path == "" {
			return nil, errors.New("Could not find service")
		}
		state := "state = not running\n\n\tlast exit code = 0"
		switch {
		case l.failing:
			state = "state = spawn scheduled\n\n\tlast exit code = 1"
		case m.pid != 0:
			state = fmt.Sprintf("state = running\n\n\tpid = %d\n\tlast exit code = (never exited)", m.pid)
		}
		return fmt.Appendf(nil, "%s = {\n\tactive count = 1\n\tpath = %s\n\ttype = LaunchAgent\n\t%s\n\tendpoints = {\n\t\tpid = 1\n\t\tstate = active\n\t}\n}\n", agent, l.path, state), nil
	case line == "launchctl print-disabled gui/1000":
		word := "enabled"
		if l.disabled {
			word = "disabled"
		}
		return fmt.Appendf(nil, "\tdisabled services = {\n\t\t\"com.example.other\" => disabled\n\t\t\"com.github.dsrosen6.todomux\" => %s\n\t}\n", word), nil
	case c.Name == "/usr/sbin/lsof" && strings.Contains(line, "-iTCP:"):
		out := l.listeners
		if m.pid != 0 && m.instead == nil {
			spec := readFile(m.t, m.unit())
			at := regexp.MustCompile(`<string>--listen</string>\s*<string>(.*?)</string>`).FindStringSubmatch(spec)[1]
			out += fmt.Sprintf("p%d\nf7\nn%s\n", m.pid, strings.Replace(at, "private:", "*:", 1))
		}
		if out == "" {
			return nil, errors.New("exit status 1")
		}
		return []byte(out), nil
	case line == fmt.Sprintf("/usr/sbin/lsof -w -a -p %d -d txt -Fi", m.pid):
		return fmt.Appendf(nil, "p%d\nftxt\ni%s\nftxt\ni1152921500312\n", m.pid, m.inode(m.running)), nil
	case line == "/usr/bin/stat -L -f %i "+m.binary():
		return []byte(m.inode(m.binary()) + "\n"), nil
	case line == fmt.Sprintf("ps -o etime= -p %d", m.pid):
		up := time.Since(l.started)
		return fmt.Appendf(nil, "   %02d:%02d\n", int(up.Minutes()), int(up.Seconds())%60), nil
	}

	m.calls = append(m.calls, line)
	switch line {
	case "launchctl enable " + agent:
		l.disabled = false
		return nil, nil
	case "launchctl bootout " + agent:
		if l.path == "" {
			return nil, errors.New("Boot-out failed: 3: No such process")
		}
		m.halt()
		l.leaving, l.failing = true, false
		if l.lingers > 0 {
			return nil, errors.New("Boot-out failed: 36: Operation now in progress")
		}
		return nil, nil
	case "launchctl bootstrap gui/1000 " + m.unit():
		if l.refusals--; l.path != "" || l.disabled || l.refusals >= 0 || m.startErr != nil {
			return nil, errors.New("Bootstrap failed: 5: Input/output error")
		}
		l.path = m.unit()
		m.start()
		return nil, nil
	}
	m.t.Errorf("unexpected command: %s", line)
	return nil, errors.New("no such command")
}

func (m *machine) inode(path string) string {
	m.t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		m.t.Fatal(err)
	}
	return fmt.Sprint(info.Sys().(*syscall.Stat_t).Ino)
}

// startAgent runs what the agent says, as launchd does.
func (m *machine) startAgent() {
	plist := readFile(m.t, m.unit())
	strs := func(after, until string) (out []string) {
		_, part, _ := strings.Cut(plist, after)
		part, _, _ = strings.Cut(part, until)
		for _, s := range regexp.MustCompile(`<string>(.*?)</string>`).FindAllStringSubmatch(part, -1) {
			out = append(out, html.UnescapeString(s[1]))
		}
		return out
	}
	env := map[string]string{"HOME": m.home, "TODOMUX_DB": m.home + "/session.db", "TODOMUX_TOKEN": "the-token-of-the-session"}
	_, vars, _ := strings.Cut(plist, "<key>EnvironmentVariables</key>")
	vars, _, _ = strings.Cut(vars, "</dict>")
	for _, kv := range regexp.MustCompile(`<key>(.*?)</key>\s*<string>(.*?)</string>`).FindAllStringSubmatch(vars, -1) {
		env[kv[1]] = html.UnescapeString(kv[2])
	}
	for _, key := range []string{"StandardOutPath", "StandardErrorPath"} {
		if got := strs("<key>"+key+"</key>", "<key>"); !slices.Equal(got[:1], []string{m.logFile()}) {
			m.t.Errorf("%s = %v", key, got)
		}
	}
	f, err := os.OpenFile(m.logFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		m.t.Fatal(err) // launchd wouldn't make the directory either
	}
	f.WriteString(m.log)
	f.Close()
	m.mac.started = time.Now()
	m.runs(strs("<key>ProgramArguments</key>", "</array>"), env)
}

func TestMacInstall(t *testing.T) {
	m, port := newMac(t), freePort(t)
	m.types("private:" + port)
	r := m.run("serve", "install")
	wantSuccess(t, r)
	token := m.token()
	wantIn(t, r.stdout, "Service:  "+m.unit()+"\n", "Database: "+m.defaultDB()+"\n", "Token:    created, in "+m.configFile(),
		"The server is running. It starts by itself when you log in to this Mac, and\nstops when you log out.\n")
	if strings.Contains(r.stdout, "with this machine") {
		t.Errorf("it claims to start with the machine: %s", r.stdout)
	}
	m.answersAt(port, token)
	code := regexp.MustCompile(`(?m)^todomux_\S+$`).FindString(r.stdout)
	m.wantCode(code, port, "192.168.1.5", "100.101.102.103", "10.9.0.1")
	if out := m.run("serve", "code").stdout; out != code+"\n" {
		t.Errorf("serve code prints %q, want %q", out, code)
	}
	plist := readFile(t, m.unit())
	for _, secret := range []string{token, code, "TODOMUX_TOKEN"} {
		if strings.Contains(plist, secret) {
			t.Errorf("%q is in the plist", secret)
		}
	}
	if _, err := os.Stat(m.home + "/session.db"); err == nil {
		t.Error("the service opened the session's TODOMUX_DB")
	}

	// Again, with a service slow to go and a launchd slow to take another.
	m.harness.host.Terminal = false
	pid := m.pid
	m.mac.lingers, m.mac.refusals = 3, 2
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Token:    kept, in "+m.configFile())
	if m.token() != token || m.pid == pid || readFile(t, m.unit()) != plist {
		t.Errorf("token %q, was %q; process %d, was %d: want the token and address kept and the service restarted", m.token(), token, m.pid, pid)
	}
	m.answersAt(port, token)
}

func TestMacStatusAndRestart(t *testing.T) {
	m, port := newMac(t), freePort(t)
	for _, sub := range []string{"status", "restart", "uninstall"} {
		wantFailure(t, m.run("serve", sub), "there is no todomux service: 'todomux serve install' sets one up")
	}
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	status := func(code int, wants ...string) {
		t.Helper()
		r := m.run("serve", "status")
		if r.code != code {
			t.Errorf("status exits %d, want %d: %s", r.code, code, r.stderr)
		}
		wantIn(t, r.stdout+r.stderr, wants...)
		if strings.Contains(r.stdout, "boot") {
			t.Errorf("status speaks of booting: %s", r.stdout)
		}
	}
	status(0, "Installed:  yes, "+m.unit(), "At login:   starts by itself, and stops when you log out\n",
		fmt.Sprintf("Running:    yes, process %d\n", m.pid), "Answering:  yes\n", "Version:    same as the installed "+m.binary())

	// Replaced as an update does it, and then written over.
	m.setup(m.binary(), "build 2")
	status(0, "Version:    older than the installed "+m.binary()+": run 'todomux serve restart'")
	wantSuccess(t, m.run("serve", "restart"))
	status(0, "Version:    same as the installed")
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(m.binary(), later, later); err != nil {
		t.Fatal(err)
	}
	status(0, "Version:    older than the installed")
	if err := os.Chtimes(m.binary(), m.mac.started.Add(-time.Minute), m.mac.started.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	m.mac.disabled = true
	status(0, "At login:   doesn't start, as it is turned off in launchd")
	wantSuccess(t, m.run("serve", "restart"))
	status(0, "At login:   starts by itself")

	// Another one answers in its place, which it keeps failing for.
	byHand := func() serving {
		return (&harness{t: t, home: m.home, env: map[string]string{"HOME": m.home}}).serve("--listen", "127.0.0.1:"+port)
	}
	m.halt()
	m.mac.failing = true
	status(1, "Running:    no, failing, and started again every few seconds\n", "From its log ('cat ~/Library/Logs/todomux.log' shows it all)", "a line of its log")
	m.instead = func() func() { return func() {} }
	other := byHand()
	m.mac.listeners = "p4242\nf7\nn127.0.0.1:" + port + "\n"
	r := m.run("serve", "restart")
	if r.code != 1 || strings.Contains(r.stdout, "Restarted") {
		t.Errorf("restart exits %d with another server in the way: %s", r.code, r.stdout)
	}
	wantIn(t, r.stderr, "process 4242 answers at 127.0.0.1:"+port+", and isn't the service")
	other.stop()
	m.mac.listeners, m.instead = "", nil
	wantSuccess(t, m.run("serve", "restart"))

	// Stopped, and not to be started by launchd's own doing.
	m.halt()
	status(1, "Running:    no, stopped\n", "the service isn't running: 'todomux serve restart' starts it")
	wantSuccess(t, m.run("serve", "restart"))
	status(0, "Answering:  yes\n")

	// launchd won't have it.
	m.startErr = errors.New("refused")
	r = m.run("serve", "restart")
	wantIn(t, r.stderr, "launchd didn't take the service, which is stopped until 'todomux serve restart' or your next login: Bootstrap failed: 5")
	if strings.Contains(r.stderr, "keeps trying") {
		t.Errorf("nothing keeps trying: %s", r.stderr)
	}
}

// TestMacAnotherServerOnTheLoopback is about a server that listens on one
// address, beside a service that does on all: a Mac allows both.
func TestMacAnotherServerOnTheLoopback(t *testing.T) {
	m, port := newMac(t), freePort(t)
	m.mac.listeners = "p4242\nf7\nn127.0.0.1:" + port + "\n"
	r := m.run("serve", "install", "--listen", "private:"+port)
	if r.code != 1 || strings.Contains(r.stdout, "is running") {
		t.Errorf("install exits %d: %s", r.code, r.stdout)
	}
	wantIn(t, r.stderr, "process 4242 answers at 127.0.0.1:"+port)
	wantIn(t, m.run("serve", "status").stdout, "Answering:  no, process 4242 answers")
	// One on another address isn't in the way.
	m.mac.listeners = "p4242\nf7\nn192.168.1.5:" + port + "\n"
	wantSuccess(t, m.run("serve", "restart"))
}

func TestMacNeverAnswers(t *testing.T) {
	t.Parallel() // it waits for as long as a server may take
	m := newMac(t)
	m.instead = func() func() { return func() {} }
	m.log = "cannot open the database\n"
	r := m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t))
	if r.code != 1 || strings.Contains(r.stdout, "is running") {
		t.Errorf("exit %d: %s", r.code, r.stdout)
	}
	wantIn(t, r.stderr, "  cannot open the database\n", "it is installed and keeps trying", "cat ~/Library/Logs/todomux.log")
}

func TestMacForeignAgent(t *testing.T) {
	const theirs = `<?xml version="1.0"?><plist version="1.0"><dict/></plist>`
	listen := "127.0.0.1:" + freePort(t)
	m := newMac(t)
	m.writeConfig(m.unit(), theirs)
	wantFailure(t, m.run("serve", "install", "--listen", listen), "--force to replace "+m.unit())
	m.types("n")
	wantFailure(t, m.run("serve", "install", "--listen", listen), "nothing was changed")
	for _, sub := range []string{"status", "restart", "uninstall"} {
		wantFailure(t, m.run("serve", sub), "todomux didn't write the service at "+m.unit())
	}
	if got := readFile(t, m.unit()); got != theirs || len(m.calls) > 0 {
		t.Errorf("plist = %q after %v, want it left alone", got, m.calls)
	}
	m.types("y")
	wantSuccess(t, m.run("serve", "install", "--listen", listen))
	wantSuccess(t, m.run("serve", "uninstall"))

	// One that launchd has from elsewhere.
	elsewhere := filepath.Join(m.home, "elsewhere.plist")
	m.writeConfig(elsewhere, theirs)
	m.mac.path = elsewhere
	m.harness.host.Terminal = false
	wantFailure(t, m.run("serve", "install", "--listen", listen), "--force to replace "+elsewhere)
	wantSuccess(t, m.run("serve", "install", "--listen", listen, "--force"))
}

func TestMacWithNobodyLoggedIn(t *testing.T) {
	m := newMac(t)
	m.mac.loggedOut = true
	const want = "there is no graphical login session of me on this Mac"
	for _, sub := range []string{"install", "status", "restart", "uninstall"} {
		wantFailure(t, m.run("serve", sub), want)
	}
	m.wantUntouched()
	if _, err := os.Stat(m.configFile()); err == nil {
		t.Error("a config file was made")
	}

	// Nor is an installed one taken for none.
	m.mac.loggedOut = false
	wantSuccess(t, m.run("serve", "install", "--listen", "private:"+freePort(t)))
	m.mac.loggedOut = true
	wantFailure(t, m.run("serve", "code"), want)
	if r := m.run("serve", "code", "--listen", "private:8637"); r.code != 0 {
		t.Errorf("serve code --listen exits %d: %s", r.code, r.stderr)
	}
}

func TestMacUninstall(t *testing.T) {
	m := newMac(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
	config := readFile(t, m.configFile())
	m.mac.lingers = 2
	r := m.run("serve", "uninstall")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Your tasks are still in "+m.defaultDB(), "the token in "+m.configFile(), "Its log is still in "+m.logFile())
	if _, err := os.Stat(m.unit()); err == nil || m.mac.path != "" || m.pid != 0 {
		t.Errorf("plist: %v, loaded: %q, process: %d; want it gone", err, m.mac.path, m.pid)
	}
	if _, err := os.Stat(m.defaultDB()); err != nil {
		t.Errorf("the database: %v", err)
	}
	if got := readFile(t, m.configFile()); got != config {
		t.Errorf("the config file = %q, was %q", got, config)
	}
}

func TestMacLogOverLimit(t *testing.T) {
	for _, sub := range []string{"install", "restart"} {
		t.Run(sub, func(t *testing.T) {
			m := newMac(t)
			wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
			size := func(before int64) int64 {
				t.Helper()
				if err := os.Truncate(m.logFile(), before); err != nil {
					t.Fatal(err)
				}
				wantSuccess(t, m.run("serve", sub))
				info, err := os.Stat(m.logFile())
				if err != nil {
					t.Fatal(err)
				}
				return info.Size()
			}
			added := int64(len(m.log))
			if got := size(10 << 20); got != 10<<20+added {
				t.Errorf("a log of 10 MB is %d bytes after, want it kept", got)
			}
			if got := size(10<<20 + 1); got != added {
				t.Errorf("a longer one is %d bytes after, want %d", got, added)
			}
		})
	}
}

// newUpdatableMac is newUpdatable, for a Mac.
func newUpdatableMac(t *testing.T) *machine {
	m := newUpdatable(t, "v0.1.0", "v0.1.1")
	m.becomeMac()
	return m
}

func TestMacUpdate(t *testing.T) {
	t.Run("no service", func(t *testing.T) {
		m := newUpdatableMac(t)
		r := m.run("update")
		wantSuccess(t, r)
		if r.stdout != "v0.1.0 → v0.1.1\nDownloading v0.1.1, which may take a minute.\nInstalled "+m.binary()+".\n" {
			t.Errorf("stdout = %q", r.stdout)
		}
		if got := m.published.downloads; !slices.Equal(got, []string{"todomux_darwin_amd64.tar.gz"}) {
			t.Errorf("downloaded %v", got)
		}
		if len(m.calls) > 0 {
			t.Errorf("launchd was changed: %v", m.calls)
		}
	})
	t.Run("the service's file", func(t *testing.T) {
		m, port := newUpdatableMac(t), freePort(t)
		wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
		r := m.run("update")
		wantSuccess(t, r)
		wantIn(t, r.stdout, "Restarted the service on it: the server answers at 127.0.0.1:"+port+".\n")
		if got := readFile(t, m.running); got != "build of v0.1.1" {
			t.Errorf("the service runs %q", got)
		}
	})
	t.Run("another file", func(t *testing.T) {
		m := newUpdatableMac(t)
		wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
		pid, other := m.pid, filepath.Join(m.home, "src", "todomux")
		m.setupDir(other)
		m.harness.host.Executable = other
		r := m.run("update")
		wantSuccess(t, r)
		wantIn(t, r.stdout, "The service runs "+m.binary()+", but the update went to "+other)
		if m.pid != pid {
			t.Error("the service was restarted")
		}
	})
}

// setupDir is setup for a directory that may not be there yet.
func (m *machine) setupDir(path string) {
	m.t.Helper()
	m.writeConfig(path, "build 1")
	m.setup(path, "build 1")
}

func TestMacAutoLeavesTheServicesFile(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(m *machine)
		own   bool
	}{
		{"running", func(*machine) {}, true},
		{"stopped", (*machine).halt, true},
		{"nobody logged in", func(m *machine) { m.mac.loggedOut = true }, true},
		{"agent todomux didn't write", func(m *machine) { m.writeConfig(m.unit(), "<plist/>") }, true},
		{"another file", func(m *machine) {
			m.harness.host.Executable = filepath.Join(m.home, "other", "todomux")
			m.setupDir(m.harness.host.Executable)
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newUpdatableMac(t)
			m.published.older = []string{"v0.1.0"}
			wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
			t.Cleanup(m.halt)
			tt.setup(m)
			want := cli.UpdateNews{Installed: "v0.1.1"}
			if tt.own {
				want = cli.UpdateNews{Latest: "v0.1.1"}
			}
			if news := m.look(true); news != want {
				t.Errorf("Look = %+v, want %+v", news, want)
			}
			m.wantBinary(m.binary(), "build 1")
		})
	}
}
