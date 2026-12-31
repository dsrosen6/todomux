package cli_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/wire"
)

// machine is a pretend Linux machine, or a Mac (see newMac). Its systemd has only todomux's unit,
// in the harness's home, and starting that runs the `todomux serve` in it
// for real, with the environment a service would have.
type machine struct {
	*harness
	t *testing.T
	// calls are the commands run that could change something.
	calls []string

	linger    bool
	lingerErr error
	// startErr is why starting fails, and slow how long the server takes
	// to come up after systemd says it has.
	startErr error
	slow     time.Duration
	log      string
	// instead, if set, starts another server in place of todomux serve.
	instead func() (stop func())
	busErr  error

	enabled bool
	pid     int
	stop    func()
	running string // the file the service runs

	// published are the releases of todomux that the machine finds.
	published *fakeReleases
	// processes are what ps lists besides the service, as it prints them.
	processes []string
	// apis are the API versions that the releases downloaded speak. One
	// that isn't here can't say.
	apis map[string]int
	// mac is its launchd, or nil for a Linux machine.
	mac *launchd
	// restarted, if set, runs once systemd has restarted the service.
	restarted func()
}

func newMachine(t *testing.T) *machine {
	m := &machine{harness: newHarness(t), t: t, linger: true, log: "a line of its log\n"}
	m.harness.host = &daemon.Host{
		OS: "linux", Arch: "amd64", UID: 1000, User: "me", Name: "nas",
		Invoked:    m.binary(),
		Executable: m.binary(),
		TempDirs:   []string{filepath.Join(m.home, "tmp")},
		Run:        m.command,
		Addrs: func() ([]daemon.Addr, error) {
			var out []daemon.Addr
			for _, a := range [][2]string{
				{"lo", "127.0.0.1"}, {"eth0", "192.168.1.5"}, {"eth0", "fe80::1"}, {"eth1", "203.0.113.9"},
				{"docker0", "172.17.0.1"}, {"tailscale0", "100.101.102.103"}, {"wg0", "10.9.0.1"},
			} {
				out = append(out, daemon.Addr{Interface: a[0], IP: netip.MustParseAddr(a[1])})
			}
			return out, nil
		},
		ExePath: func(int) string { return m.running },
	}
	m.build("build 1")
	return m
}

func (m *machine) binary() string { return filepath.Join(m.home, "bin", "todomux") }
func (m *machine) unit() string {
	if m.mac != nil {
		return filepath.Join(m.home, "Library", "LaunchAgents", "com.github.dsrosen6.todomux.plist")
	}
	return filepath.Join(m.home, ".config", "systemd", "user", "todomux.service")
}
func (m *machine) configFile() string {
	return filepath.Join(m.home, ".config", "todomux", "config.json")
}

// build installs a todomux binary.
func (m *machine) build(content string) {
	m.t.Helper()
	m.writeConfig(m.binary(), content)
	if err := os.Chmod(m.binary(), 0o755); err != nil {
		m.t.Fatal(err)
	}
}

// types gives the machine a terminal where the lines are typed.
func (m *machine) types(lines ...string) {
	m.harness.host.Terminal = true
	m.stdin = strings.NewReader(strings.Join(append(lines, ""), "\n"))
}

func (m *machine) halt() {
	if m.stop != nil {
		m.stop()
	}
	m.stop, m.pid = nil, 0
}

func (m *machine) command(_ context.Context, c daemon.Command) ([]byte, error) {
	line := strings.Join(append([]string{c.Name}, c.Args...), " ")
	_, err := os.Stat(m.unit())
	loaded := err == nil
	switch {
	case strings.HasPrefix(filepath.Base(c.Name), ".todomux-update-") && slices.Equal(c.Args, []string{"version", "--json"}):
		// Another todomux, downloaded to be asked this.
		version := strings.TrimPrefix(readFile(m.t, c.Name), "build of ")
		if info, err := os.Stat(c.Name); err != nil || info.Mode().Perm()&0o100 == 0 {
			m.t.Errorf("%s can't be run: %v", c.Name, err)
		}
		if api := m.apis[version]; api != 0 {
			return fmt.Appendf(nil, `{"api":%d,"app":%q,"more":true}`, api, version), nil
		}
		return nil, errors.New("unknown flag: --json")
	case m.mac != nil && line != "ps -axww -o pid=,uid=,args=":
		return m.launchd(c, line)
	case c.Name == "systemctl" && m.busErr != nil:
		return nil, m.busErr
	case line == "systemctl --user show --property=Version":
		return []byte("Version=259\n"), nil
	case line == "systemctl --user show --property=UnitPath --value":
		return fmt.Appendf(nil, "/run/user/1000/systemd/transient %s /etc/systemd/user\n", filepath.Dir(m.unit())), nil
	case strings.HasPrefix(line, "systemctl --user show todomux.service "):
		active, state, path := "inactive", "", ""
		if m.pid != 0 {
			active = "active"
		}
		if loaded {
			path = m.unit()
		}
		if m.enabled {
			state = "enabled"
		}
		return fmt.Appendf(nil, "ActiveState=%s\nSubState=x\nMainPID=%d\nUnitFileState=%s\nFragmentPath=%s\n", active, m.pid, state, path), nil
	case line == "loginctl show-user 1000 --property=Linger --value":
		if m.linger {
			return []byte("yes\n"), nil
		}
		return []byte("no\n"), nil
	case c.Name == "journalctl":
		return []byte(m.log), nil
	case line == "ps -axww -o pid=,uid=,args=":
		out := strings.Join(m.processes, "\n")
		if m.pid != 0 {
			out = fmt.Sprintf("%d 1000 %s serve --listen x\n%s", m.pid, m.binary(), out)
		}
		return []byte(out), nil
	}

	m.calls = append(m.calls, line)
	switch line {
	case "systemctl --user daemon-reload", "systemctl --user reset-failed todomux.service":
		return nil, nil
	case "systemctl --user enable todomux.service":
		m.enabled = true
		return nil, nil
	case "systemctl --user disable --now todomux.service":
		m.halt()
		m.enabled = false
		return nil, nil
	case "loginctl enable-linger", "loginctl --no-ask-password enable-linger":
		m.linger = m.lingerErr == nil
		return nil, m.lingerErr
	case "systemctl --user restart todomux.service":
		m.halt()
		if m.startErr != nil {
			return nil, m.startErr
		}
		m.start()
		if m.restarted != nil {
			m.restarted()
		}
		return nil, nil
	}
	m.t.Errorf("unexpected command: %s", line)
	return nil, errors.New("no such command")
}

func (m *machine) start() {
	if m.mac != nil {
		m.startAgent()
		return
	}
	unit := readFile(m.t, m.unit())
	// A client's settings in the environment are none of its business.
	env := map[string]string{"HOME": m.home, "TODOMUX_SERVER": "http://127.0.0.1:1"}
	var args []string
	for line := range strings.Lines(unit) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch k {
		case "ExecStart":
			args = strings.Fields(v)
		case "Environment":
			k, v, _ := strings.Cut(v, "=")
			env[k] = v
		}
	}
	m.runs(args, env)
}

// runs has the service run args with the environment env.
func (m *machine) runs(args []string, env map[string]string) {
	m.pid = 100 + len(m.calls)
	m.running = filepath.Join(m.home, fmt.Sprintf("running-%d", m.pid))
	if err := os.Link(args[0], m.running); err != nil {
		m.t.Error(err)
	}
	if m.instead != nil {
		m.stop = m.instead()
		return
	}
	service := &harness{t: m.t, home: m.home, env: env}
	if m.slow == 0 {
		s := service.serve(args[2:]...)
		m.stop = func() { s.stop() }
		return
	}
	started := make(chan serving, 1)
	time.AfterFunc(m.slow, func() { started <- service.serve(args[2:]...) })
	m.stop = func() { (<-started).stop() }
}

// token is the token in the config file, which must be private.
func (m *machine) token() string {
	m.t.Helper()
	info, err := os.Stat(m.configFile())
	if err != nil {
		m.t.Fatal(err)
	}
	if p := info.Mode().Perm(); p != 0o600 {
		m.t.Errorf("the config file's permissions = %v, want 0600", p)
	}
	var c struct{ Token string }
	if err := json.Unmarshal([]byte(readFile(m.t, m.configFile())), &c); err != nil {
		m.t.Fatal(err)
	}
	return c.Token
}

// answersAt fails the test unless the service answers on port with token.
func (m *machine) answersAt(port, token string) {
	m.t.Helper()
	s := serving{t: m.t, addr: "127.0.0.1:" + port}
	if status, body := s.do("GET", wire.VersionPath, "", token); status != http.StatusOK {
		m.t.Errorf("the service answers %d %s", status, body)
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

func wantIn(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("got %q\nwant %q in it", got, w)
		}
	}
}

// wantCode reads a connection code that was printed, and shows that it
// connects. Its addresses are the pretend machine's, so the test swaps in
// the real one.
func (m *machine) wantCode(text, port string, addrs ...string) {
	m.t.Helper()
	code, err := wire.ParseConnectionCode(text)
	if err != nil {
		m.t.Fatalf("the code %q: %v", text, err)
	}
	for i := range addrs {
		addrs[i] += ":" + port
	}
	if code.Name != "nas" || !slices.Equal(code.Addresses, addrs) || code.Token != m.token() {
		m.t.Errorf("the code is for %v with the token %q, want nas at %v with %q", code, code.Token, addrs, m.token())
	}
	code.Addresses = []string{"127.0.0.1:" + port}
	client := newHarness(m.t)
	client.env["TODOMUX_SERVER"] = code.Encode()
	wantSuccess(m.t, client.run())
	client.wantNoDatabase()
}

func TestInstallAsks(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	m.types("9", "nas", "private:"+port)
	r := m.run("serve", "install")
	wantSuccess(t, r)
	token := m.token()
	if len(token) < 26 {
		t.Errorf("token %q is short", token)
	}
	code := regexp.MustCompile(`(?m)^todomux_\S+$`).FindString(r.stdout)
	want := `Where can other machines reach this server?

  1   every private network   recommended: those it joins later too
  2   192.168.1.5:8636        the network on eth0
  3   100.101.102.103:8636    Tailscale
  4   10.9.0.1:8636           the network on wg0
  5   127.0.0.1:8636          this machine only

A number, or another host:port [1]: Choose from 1 to 5.
A number, or another host:port [1]: "nas": want host:port, such as private:8636.
A number, or another host:port [1]: 
Service:  ` + m.unit() + `
Database: ` + m.defaultDB() + `
Token:    created, in ` + m.configFile() + `

The server is running, and starts by itself with this machine.

To connect another machine, open todomux there, press : for the command
palette and choose "Connect to a server". Then paste this connection code:

` + code + `

Whoever has the code can read and change all your tasks. To see it again, run
'todomux serve code'.
`
	if r.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", r.stdout, want)
	}
	if strings.Contains(r.stdout, token) {
		t.Error("the token is printed by itself")
	}
	m.answersAt(port, token)
	m.wantCode(code, port, "192.168.1.5", "100.101.102.103", "10.9.0.1")
	if unit := readFile(t, m.unit()); strings.Contains(unit, token) || strings.Contains(unit, code) {
		t.Error("the token is in the unit file")
	}
	if slices.ContainsFunc(m.calls, func(c string) bool { return strings.Contains(c, "linger") }) {
		t.Errorf("lingering was on already, but: %v", m.calls)
	}

	// The choice made is the next default, and nothing the code says
	// changes.
	m.types("")
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "recommended: those it joins later too, as now", "[1]", "\n"+code+"\n")
	m.types("2")
	m.startErr = errors.New("the pretend machine has no such address")
	m.run("serve", "install")
	wantIn(t, readFile(t, m.unit()), "--listen 192.168.1.5:"+port)
	m.types("")
	wantIn(t, m.run("serve", "install").stdout, "the network on eth0, as now", "[2]")
}

// TestInstallAsksAgainForAnotherAddress is about answers that are addresses,
// but not ones the server can have.
func TestInstallAsksAgainForAnotherAddress(t *testing.T) {
	m, port, other := newMachine(t), freePort(t), freePort(t)
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	go http.Serve(taken, http.NotFoundHandler())
	m.types("203.0.113.77:"+port, taken.Addr().String(), "127.0.0.1:"+port)
	r := m.run("serve", "install")
	wantSuccess(t, r)
	const question = "A number, or another host:port [1]: "
	wantIn(t, r.stdout, question+"This machine doesn't have the address 203.0.113.77:"+port+" now: choose another, or connect the network it belongs to.\n"+
		question+"Another program is already using "+taken.Addr().String()+": choose another port, or stop it if it is a 'todomux serve'.\n"+
		question+"\n")
	m.answersAt(port, m.token())

	// So it is for an address that is on the list, such as the one it has.
	m.halt()
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.NotFoundHandler())
	m.types("", "127.0.0.1:"+other)
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "[5]: Another program is already using 127.0.0.1:"+port)
	m.answersAt(other, m.token())

	// Without another answer nothing changes.
	unit := readFile(t, m.unit())
	m.calls = nil
	m.types("203.0.113.77:" + port)
	wantFailure(t, m.run("serve", "install"), "no answer, so nothing was changed")
	if readFile(t, m.unit()) != unit || len(m.calls) > 0 {
		t.Errorf("the service was changed: %v", m.calls)
	}
}

// TestNoVPNIsFavoured shows that Tailscale isn't named on a machine that
// doesn't have it.
func TestNoVPNIsFavoured(t *testing.T) {
	m := newMachine(t)
	m.harness.host.Addrs = func() ([]daemon.Addr, error) {
		return []daemon.Addr{{Interface: "wg0", IP: netip.MustParseAddr("100.64.0.5")}}, nil
	}
	m.types("1")
	r := m.run("serve", "install", "--listen", "private:"+freePort(t))
	wantSuccess(t, r)
	for _, out := range []string{r.stdout, m.run("serve", "--help").stdout, m.run("serve", "install", "--help").stdout, m.run("serve", "code").stderr} {
		if strings.Contains(out, "Tailscale") {
			t.Errorf("Tailscale is named in %s", out)
		}
	}
}

func TestInstallWithNoNetwork(t *testing.T) {
	m := newMachine(t)
	m.harness.host.Addrs = func() ([]daemon.Addr, error) {
		return []daemon.Addr{{Interface: "docker0", IP: netip.MustParseAddr("172.17.0.1")}}, nil
	}
	r := m.run("serve", "install", "--listen", "private:"+freePort(t))
	wantSuccess(t, r)
	wantIn(t, r.stdout, "on no private network now")
	wantFailure(t, m.run("serve", "code"), "on no private network now")
}

func TestServeCode(t *testing.T) {
	m, port, other := newMachine(t), freePort(t), freePort(t)
	const keepSecret = "Whoever has this code can read and change all your tasks."

	// With no service, for a server started by hand.
	wantFailure(t, m.run("serve", "code"), "the server has no token yet")
	m.env["TODOMUX_TOKEN"] = token
	wantFailure(t, m.run("serve", "code"), "the server has made no certificate yet")
	byHand := m.serve("--listen", "private:"+other)
	if want := "every private network, port " + other; byHand.addr != want {
		t.Errorf("serving on %q, want %q", byHand.addr, want)
	}
	r := m.run("serve", "code", "--listen", "private:"+other)
	if r.code != 0 || r.stderr != "For nas (192.168.1.5:"+other+", 100.101.102.103:"+other+", 10.9.0.1:"+other+"). "+keepSecret+"\n" {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	connects := func(text, addr string) {
		t.Helper()
		code, err := wire.ParseConnectionCode(text)
		if err != nil {
			t.Fatal(err)
		}
		code.Addresses = []string{addr}
		client := newHarness(t)
		client.env["TODOMUX_SERVER"] = code.Encode()
		wantSuccess(t, client.run())
	}
	connects(r.stdout, "127.0.0.1:"+other)
	r = m.run("serve", "code")
	wantIn(t, r.stderr, "There is no todomux service here, so this is for a server started with\n'todomux serve --listen private:8636'.", keepSecret)
	r = m.run("serve", "code", "--listen", "nas.lan:8636")
	if code, err := wire.ParseConnectionCode(r.stdout); err != nil || !slices.Equal(code.Addresses, []string{"nas.lan:8636"}) {
		t.Errorf("for a name, the code is for %v, %v", code, err)
	}
	wantFailure(t, m.run("serve", "code", "--listen", "127.0.0.1:8636"), "only this machine can reach the server")
	wantFailure(t, m.run("serve", "code", "--listen", "nas"), `--listen "nas": want host:port`)
	wantFailure(t, m.run("serve", "code", "--db", "x.db"), "takes no --db")
	delete(m.env, "TODOMUX_TOKEN")

	// With one, for that, whatever this shell's environment says.
	wantSuccess(t, m.run("serve", "install", "--listen", "private:"+port))
	m.env["TODOMUX_TOKEN"] = "another"
	r = m.run("serve", "code")
	if r.code != 0 || strings.Contains(r.stderr, "no todomux service") || strings.Contains(r.stderr, "todomux_") {
		t.Errorf("exit %d, stderr %q", r.code, r.stderr)
	}
	if strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("stdout = %q, want the code alone", r.stdout)
	}
	m.wantCode(r.stdout, port, "192.168.1.5", "100.101.102.103", "10.9.0.1")
	wantFailure(t, m.run("serve", "code", "--config", "x.json"), "the installed service has a config file of its own")
}

// oldUnit is the unit that todomux wrote before it encrypted connections.
const oldUnit = `# Written by todomux serve install, which overwrites changes made here.
# To keep your own, use: systemctl --user edit todomux
[Unit]
Description=todomux server
Documentation=https://github.com/dsrosen6/todomux
StartLimitIntervalSec=0

[Service]
Type=notify
ExecStart=BINARY serve --listen ADDRESS --config CONFIG
Environment=XDG_DATA_HOME=HOME/.local/share
UnsetEnvironment=TODOMUX_DB TODOMUX_TOKEN
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`

// TestServiceFromBeforeEncryption brings a service installed by an older
// todomux up to date with nothing but a restart.
func TestServiceFromBeforeEncryption(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	unit := strings.NewReplacer("BINARY", m.binary(), "ADDRESS", "private:"+port, "CONFIG", m.configFile(), "HOME", m.home).Replace(oldUnit)
	m.writeConfig(m.unit(), unit)
	// This machine was its own server's client too, the old way.
	config := `{"token": "` + token + `", "server": "http://127.0.0.1:` + port + `"}`
	m.writeConfig(m.configFile(), config)
	if err := os.Chmod(m.configFile(), 0o600); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	m.instead = func() func() {
		ln, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("the old server was asked for %s", r.URL)
		}), ErrorLog: log.New(io.Discard, "", 0)}
		go srv.Serve(ln)
		return func() { srv.Close() }
	}
	m.start()
	t.Cleanup(m.halt)

	r := m.run("serve", "status")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Address:    every private network, port "+port, "Answering:  only to older todomuxes", "run 'todomux serve restart'")
	wantFailure(t, m.run("serve", "code"), "run 'todomux serve restart'")

	m.instead = nil
	r = m.run("serve", "restart")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "'todomux serve code'")
	wantIn(t, m.run("serve", "status").stdout, "Answering:  yes\n")
	if readFile(t, m.unit()) != unit || readFile(t, m.configFile()) != config {
		t.Error("restarting changed the service or the config file")
	}
	r = m.run("serve", "code")
	if r.code != 0 {
		t.Fatalf("serve code exits %d: %s", r.code, r.stderr)
	}
	m.wantCode(r.stdout, port, "192.168.1.5", "100.101.102.103", "10.9.0.1")

	// The certificate stays through it all.
	cert := readFile(t, certFile(m.home))
	wantSuccess(t, m.run("serve", "restart"))
	wantSuccess(t, m.run("serve", "install"))
	wantSuccess(t, m.run("serve", "uninstall"))
	if readFile(t, certFile(m.home)) != cert {
		t.Error("the certificate was replaced")
	}
}

func TestInstallLeavesDamagedCertificate(t *testing.T) {
	m := newMachine(t)
	m.writeConfig(certFile(m.home), "damaged")
	wantFailure(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)), certFile(m.home)+" is damaged")
	m.wantUntouched()
	if got := readFile(t, certFile(m.home)); got != "damaged" {
		t.Errorf("the certificate was replaced with %q", got)
	}
}

func TestInstallAgain(t *testing.T) {
	m, port, other := newMachine(t), freePort(t), freePort(t)
	r := m.run("serve", "install", "--listen", "127.0.0.1:"+port)
	wantSuccess(t, r)
	token := m.token()
	wantIn(t, r.stdout, "Only this machine can reach it")
	if strings.Contains(r.stdout, token) || strings.Contains(r.stdout, "todomux_") {
		t.Error("a secret is printed with no other machine to use it on")
	}

	// With nobody to ask, the address stays.
	pid := m.pid
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Token:    kept, in "+m.configFile())
	if m.token() != token || m.pid == pid {
		t.Errorf("token %q, was %q; process %d, was %d: want the token kept and the service restarted", m.token(), token, m.pid, pid)
	}
	m.answersAt(port, token)

	// It is also the default answer.
	m.types("")
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "127.0.0.1:"+port+"         ", "this machine only, as now", "[5]")
	m.answersAt(port, token)

	// An address the machine doesn't have is refused, on the service's own
	// port too, and the service goes on as it was.
	m.types()
	pid, unit := m.pid, readFile(t, m.unit())
	r = m.run("serve", "install", "--listen", "203.0.113.77:"+port)
	wantFailure(t, r, "doesn't have the address 203.0.113.77:"+port)
	if m.pid != pid || readFile(t, m.unit()) != unit {
		t.Error("the service was changed for an address the machine doesn't have")
	}
	m.answersAt(port, token)

	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+other, "--db", filepath.Join(m.home, "new.db")))
	m.answersAt(other, token)
	wantIn(t, readFile(t, m.unit()), "--db "+filepath.Join(m.home, "new.db"))
}

// TestInstallServesTheSameTasks shows that the service gets what todomux
// here takes from its environment and flags.
func TestInstallServesTheSameTasks(t *testing.T) {
	t.Chdir(t.TempDir())
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		setup func(m *machine)
		args  []string
		want  func(m *machine) string
	}{
		{"defaults", func(*machine) {}, nil, (*machine).defaultDB},
		{"db in the file", func(m *machine) { m.writeConfig(m.configFile(), `{"db": "`+m.home+`/file.db"}`) }, nil,
			func(m *machine) string { return m.home + "/file.db" }},
		{"TODOMUX_DB", func(m *machine) { m.env["TODOMUX_DB"] = "env.db" }, nil, func(*machine) string { return here + "/env.db" }},
		{"--db", func(m *machine) { m.env["TODOMUX_DB"] = "env.db" }, []string{"--db", "flag.db"}, func(*machine) string { return here + "/flag.db" }},
		{"XDG_DATA_HOME", func(m *machine) { m.env["XDG_DATA_HOME"] = m.home + "/data" }, nil,
			func(m *machine) string { return m.home + "/data/todomux/todomux.db" }},
		{"--config", func(m *machine) { m.writeConfig("my.json", `{"db": "`+m.home+`/my.db"}`) }, []string{"--config", "my.json"},
			func(m *machine) string { return m.home + "/my.db" }},
		{"XDG_CONFIG_HOME", func(m *machine) {
			m.env["XDG_CONFIG_HOME"] = m.home + "/conf"
			m.writeConfig(m.home+"/conf/todomux/config.json", `{"db": "`+m.home+`/conf.db"}`)
		}, nil, func(m *machine) string { return m.home + "/conf.db" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMachine(t)
			tt.setup(m)
			r := m.run(append([]string{"serve", "install", "--listen", "127.0.0.1:" + freePort(t)}, tt.args...)...)
			wantSuccess(t, r)
			db := tt.want(m)
			wantIn(t, r.stdout, "Database: "+db+"\n")
			if _, err := os.Stat(db); err != nil {
				t.Errorf("the service didn't open it: %v", err)
			}
			r = m.run("serve", "status")
			wantSuccess(t, r)
			wantIn(t, r.stdout, "Database:   "+db+"\n", "Answering:  yes\n")
		})
	}
}

func TestInstallTokens(t *testing.T) {
	t.Run("from the environment", func(t *testing.T) {
		m, port := newMachine(t), freePort(t)
		m.env["TODOMUX_TOKEN"] = token
		r := m.run("serve", "install", "--listen", "127.0.0.1:"+port)
		wantSuccess(t, r)
		wantIn(t, r.stdout, "Token:    saved from TODOMUX_TOKEN to "+m.configFile())
		if got := m.token(); got != token {
			t.Errorf("token in the file = %q, want %q", got, token)
		}
		m.answersAt(port, token)
	})
	t.Run("two different ones", func(t *testing.T) {
		m := newMachine(t)
		m.writeConfig(m.configFile(), `{"token": "another"}`)
		m.env["TODOMUX_TOKEN"] = token
		r := m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t))
		wantFailure(t, r, "TODOMUX_TOKEN differs from the token in "+m.configFile())
		if strings.Contains(r.stderr, token) || strings.Contains(r.stderr, "another") {
			t.Errorf("stderr has a token: %s", r.stderr)
		}
		m.wantUntouched()
	})
	t.Run("in a file others can read", func(t *testing.T) {
		m := newMachine(t)
		m.writeConfig(m.configFile(), `{"token": "`+token+`"}`)
		if err := os.Chmod(m.configFile(), 0o644); err != nil {
			t.Fatal(err)
		}
		// It puts that right, so it doesn't warn.
		wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
		if got := m.token(); got != token { // checks the permissions too
			t.Errorf("token = %q, want it kept", got)
		}
	})
}

// wantUntouched fails the test if anything was installed or started.
func (m *machine) wantUntouched() {
	m.t.Helper()
	if _, err := os.Stat(m.unit()); err == nil {
		m.t.Error("a unit was written")
	}
	if len(m.calls) > 0 {
		m.t.Errorf("commands were run: %v", m.calls)
	}
}

func TestInstallRefusals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(m *machine)
		args  []string
		want  string
	}{
		{"nobody to ask", func(*machine) {}, nil, "there is no terminal to ask questions on: give --listen"},
		{"no answer", func(m *machine) { m.harness.host.Terminal, m.stdin = true, strings.NewReader("") }, nil, "no answer, so nothing was changed"},
		{"--server", func(*machine) {}, []string{"--server", "http://nas:8636"}, "unknown flag: --server"},
		{"no port", func(*machine) {}, []string{"--listen", "nas"}, `--listen "nas": want host:port`},
		{"every address", func(*machine) {}, []string{"--listen", ":8637"}, `--listen ":8637" would listen on every network, public ones included: use private:8637 `},
		{"every IPv4 address", func(*machine) {}, []string{"--listen", "0.0.0.0:8637"}, "use private:8637 "},
		{"every IPv6 address", func(*machine) {}, []string{"--listen", "[::]:8637"}, "use private:8637 "},
		{"any port", func(*machine) {}, []string{"--listen", "127.0.0.1:0"}, "want a port from 1 to 65535"},
		{"not our address", func(*machine) {}, []string{"--listen", "203.0.113.77:8636"}, "doesn't have the address 203.0.113.77:8636"},
		{"relative db in the file", func(m *machine) { m.writeConfig(m.configFile(), `{"db": "my.db"}`) }, []string{"--listen", "127.0.0.1:8637"}, "make it an absolute path"},
		{"db with a question mark", func(*machine) {}, []string{"--listen", "127.0.0.1:8637", "--db", "/tmp/a?b.db"}, `/tmp/a?b.db has a "?" in it`},
		{"bad config", func(m *machine) { m.writeConfig(m.configFile(), `{"db": ""}`) }, []string{"--listen", "127.0.0.1:8637"}, `key "db": got ""`},
		{"temporary binary", func(m *machine) { m.harness.host.TempDirs = []string{m.home} }, []string{"--listen", "127.0.0.1:8637"}, "a temporary file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMachine(t)
			tt.setup(m)
			wantFailure(t, m.run(append([]string{"serve", "install"}, tt.args...)...), tt.want)
			m.wantUntouched()
			if b, err := os.ReadFile(m.configFile()); err == nil && strings.Contains(string(b), "token") {
				t.Errorf("a token was made: %s", b)
			}
		})
	}
}

// TestServiceOnEveryAddress is about a service installed when todomux still
// took an address that means every network.
func TestServiceOnEveryAddress(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	unit := strings.NewReplacer("BINARY", m.binary(), "ADDRESS", ":"+port, "CONFIG", m.configFile(), "HOME", m.home).Replace(oldUnit)
	m.writeConfig(m.unit(), unit)
	m.writeConfig(m.configFile(), `{"token": "`+token+`"}`)
	refusal := fmt.Sprintf("%q would listen on every network, public ones included: use private:%s ", ":"+port, port)

	r := m.run("serve", "status")
	if r.code != 1 {
		t.Errorf("serve status exits %d with the service stopped, want 1", r.code)
	}
	wantIn(t, r.stderr, "the service isn't running: put right what is wrong above, then")
	wantIn(t, r.stdout, "Address:    refused, "+refusal, "'todomux serve install'")
	wantFailure(t, m.run("serve", "restart"), refusal)
	wantFailure(t, m.run("serve", "code"), refusal)
	wantFailure(t, m.run("serve", "install"), refusal)
	if readFile(t, m.unit()) != unit || len(m.calls) > 0 {
		t.Errorf("the service was changed: %v", m.calls)
	}

	// Asked, install offers every private network instead, on that port.
	m.types("")
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, refusal, "[1]")
	if strings.Contains(r.stdout, "as now") {
		t.Errorf("the refused address is offered: %s", r.stdout)
	}
	wantIn(t, readFile(t, m.unit()), "--listen private:"+port)
	m.answersAt(port, token)

	// Nor does a refused address touch a service that runs.
	pid, unit := m.pid, readFile(t, m.unit())
	for _, host := range []string{"", "0.0.0.0", "[::]"} {
		wantFailure(t, m.run("serve", "install", "--listen", host+":"+port), "use private:"+port)
	}
	if m.pid != pid || readFile(t, m.unit()) != unit {
		t.Error("the running service was changed")
	}
}

// TestServiceWithQuestionMarkInDatabasePath is a service from before such a
// path was refused: it can't start again, so what runs is left running.
func TestServiceWithQuestionMarkInDatabasePath(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	db, tasks := filepath.Join(m.home, "a?b.db"), filepath.Join(m.home, "a")
	m.writeConfig(tasks, "")
	m.writeConfig(m.configFile(), fmt.Sprintf(`{"token": %q, "db": %q}`, token, db))
	refusal := "the database path " + db + ` has a "?" in it`

	pid := m.pid
	r := m.run("serve", "restart")
	wantFailure(t, r, "the service wasn't restarted, as it couldn't start again: "+refusal)
	wantIn(t, r.stderr, "Your tasks may be in "+tasks)
	if m.pid != pid {
		t.Error("the running service was restarted")
	}
	r = m.run("serve", "status")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Database:   refused, "+refusal)

	m.halt()
	r = m.run("serve", "status")
	if r.code != 1 {
		t.Errorf("serve status exits %d with the service stopped, want 1", r.code)
	}
	wantIn(t, r.stdout, "Database:   refused, "+refusal)
	wantIn(t, r.stderr, "the service isn't running: put right what is wrong above, then")
	wantFailure(t, m.run("serve", "restart"), refusal)
	if m.pid != 0 {
		t.Error("the service was started")
	}

	m.writeConfig(m.configFile(), fmt.Sprintf(`{"token": %q}`, token))
	wantSuccess(t, m.run("serve", "restart"))
}

func TestPublicAddress(t *testing.T) {
	const public = "a public address: the server can be reached from the internet there"
	tests := []struct {
		host   string
		public bool
	}{
		{"203.0.113.9", true},
		{"[2001:db8::9]", true},
		{"192.168.1.5", false},
		{"100.101.102.103", false},
		{"[fd00::9]", false},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			m, port := newMachine(t), freePort(t)
			addrs := m.harness.host.Addrs
			m.harness.host.Addrs = func() ([]daemon.Addr, error) {
				out, err := addrs()
				for _, ip := range []string{"2001:db8::9", "fd00::9"} {
					out = append(out, daemon.Addr{Interface: "eth1", IP: netip.MustParseAddr(ip)})
				}
				return out, err
			}
			r := m.run("serve", "install", "--listen", "private:"+port)
			wantSuccess(t, r)
			if out := r.stdout + r.stderr + m.run("serve", "status").stdout; strings.Contains(out, "internet") {
				t.Errorf("every private network is called public: %s", out)
			}

			// The address is only the pretend machine's, so nothing can
			// listen on it.
			m.startErr = errors.New("the pretend machine has no such address")
			addr := tt.host + ":" + port
			installed := m.run("serve", "install", "--listen", addr).stderr
			status := m.run("serve", "status").stdout
			if !tt.public {
				wantIn(t, status, "Address:    "+addr+"\n")
				if strings.Contains(installed+status, "internet") {
					t.Errorf("it is called public: %s%s", installed, status)
				}
				return
			}
			wantIn(t, installed, "Warning: "+addr+" is "+public)
			wantIn(t, status, "Address:    "+addr+", "+public+"\n")
		})
	}
}

func TestInstallAddressTaken(t *testing.T) {
	t.Run("by todomux serve", func(t *testing.T) {
		m := newMachine(t)
		m.env["TODOMUX_TOKEN"] = token
		addr := m.serve("--listen", "127.0.0.1:0").addr
		wantFailure(t, m.run("serve", "install", "--listen", addr), "a 'todomux serve' that isn't the service is already running on "+addr)
		m.wantUntouched()
	})
	t.Run("by another program", func(t *testing.T) {
		m := newMachine(t)
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go http.Serve(ln, http.NotFoundHandler())
		defer ln.Close()
		wantFailure(t, m.run("serve", "install", "--listen", ln.Addr().String()), "another program is already using "+ln.Addr().String())
		m.wantUntouched()
	})
}

func TestInstallOverForeignUnit(t *testing.T) {
	const theirs = "[Service]\nExecStart=/bin/true\n"
	listen := "127.0.0.1:" + freePort(t)
	m := newMachine(t)
	m.writeConfig(m.unit(), theirs)

	wantFailure(t, m.run("serve", "install"), "give --listen with the address to listen on, such as private:8636, and --force to replace "+m.unit())
	m.types("n")
	wantFailure(t, m.run("serve", "install", "--listen", listen), "nothing was changed")
	for _, sub := range []string{"status", "restart", "uninstall"} {
		wantFailure(t, m.run("serve", sub), "todomux didn't write the service at "+m.unit())
	}
	if got := readFile(t, m.unit()); got != theirs || len(m.calls) > 0 {
		t.Errorf("unit = %q after %v, want it left alone", got, m.calls)
	}

	m.types("y")
	wantSuccess(t, m.run("serve", "install", "--listen", listen))
	m.writeConfig(m.unit(), theirs)
	m.harness.host.Terminal = false
	m.halt()
	wantSuccess(t, m.run("serve", "install", "--listen", listen, "--force"))
}

func TestInstallWithoutLingering(t *testing.T) {
	m := newMachine(t)
	m.linger, m.lingerErr = false, errors.New("access denied")
	r := m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t))
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	wantIn(t, r.stderr, "It will NOT start at boot", "\n  sudo loginctl enable-linger me\n", "access denied")
	if strings.Contains(r.stdout, "starts by itself") {
		t.Errorf("stdout claims it starts at boot: %s", r.stdout)
	}
	if !slices.Contains(m.calls, "loginctl --no-ask-password enable-linger") {
		t.Errorf("calls = %v, want one that can't wait for a password", m.calls)
	}
	wantIn(t, m.run("serve", "status").stdout, "doesn't start until you log in")

	m.lingerErr = nil
	r = m.run("serve", "install")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "starts by itself with this machine")
	wantIn(t, m.run("serve", "status").stdout, "At boot:    starts by itself")
}

func TestInstallDoesNotStart(t *testing.T) {
	m := newMachine(t)
	m.startErr = errors.New("job failed")
	m.log = "cannot open the database\nMain process exited\n"
	r := m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t))
	if r.code != 1 {
		t.Errorf("exit %d, want 1", r.code)
	}
	wantIn(t, r.stderr, "  cannot open the database\n  Main process exited\n", "the service didn't start; it is installed and keeps trying", "journalctl --user -u todomux")
	if strings.Contains(r.stdout, "is running") || strings.Contains(r.stdout+r.stderr, m.token()) {
		t.Errorf("output claims too much: %s%s", r.stdout, r.stderr)
	}
}

func TestInstallWaitsForAnswer(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	m.slow = 500 * time.Millisecond
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	m.answersAt(port, m.token())
	wantSuccess(t, m.run("serve", "restart"))
	m.answersAt(port, m.token())
}

func TestInstallInterrupted(t *testing.T) {
	m := newMachine(t)
	m.harness.host.Terminal = true
	typing, w := io.Pipe() // nobody types
	defer w.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	var stderr strings.Builder
	code := cli.Execute(ctx, cli.Environment{
		Args:      []string{"serve", "install"},
		LookupEnv: func(k string) (string, bool) { v, ok := m.env[k]; return v, ok },
		Stdin:     typing, Stdout: io.Discard, Stderr: &stderr,
		Host: m.harness.host,
	}, nil)
	if code != 1 || !strings.Contains(stderr.String(), "interrupted, so nothing was changed") {
		t.Errorf("exit %d, %q", code, stderr.String())
	}
	m.wantUntouched()
}

func TestServiceStatusAndRestart(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	for _, sub := range []string{"status", "restart", "uninstall"} {
		wantFailure(t, m.run("serve", sub), "there is no todomux service: 'todomux serve install' sets one up")
	}
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))

	status := func(wants ...string) {
		t.Helper()
		r := m.run("serve", "status")
		if r.code != 0 {
			t.Errorf("status exits %d: %s", r.code, r.stderr)
		}
		wantIn(t, r.stdout, wants...)
		if strings.Contains(r.stdout+r.stderr, m.token()) {
			t.Error("status prints the token")
		}
	}
	status("Installed:  yes, "+m.unit(), fmt.Sprintf("Running:    yes, process %d\n", m.pid), "Address:    127.0.0.1:"+port,
		"Answering:  yes\n", "Version:    same as the installed "+m.binary())

	// A new binary takes the old one's place, as an update does it.
	if err := os.Remove(m.binary()); err != nil {
		t.Fatal(err)
	}
	status(m.binary() + " is gone: run 'todomux serve install' again")
	wantFailure(t, m.run("serve", "restart"), "the service's todomux is gone")
	m.build("build 2")
	status("Version:    older than the installed " + m.binary() + ": run 'todomux serve restart'")
	r := m.run("serve", "restart")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "The server answers at 127.0.0.1:"+port)
	status("Version:    same as the installed")

	// A changed token is the old server's until it restarts.
	m.writeConfig(m.configFile(), `{"token": "another-token-of-the-server"}`)
	status("refused the token")
	wantSuccess(t, m.run("serve", "restart"))
	status("Answering:  yes\n")

	// A config the server can't start with doesn't cost the running one.
	m.writeConfig(m.configFile(), `{"token": " "}`)
	pid := m.pid
	wantFailure(t, m.run("serve", "restart"), `key "token": want`)
	m.writeConfig(m.configFile(), `{}`)
	wantFailure(t, m.run("serve", "restart"), "has no token any more")
	if m.pid != pid {
		t.Error("the service was restarted")
	}
	m.writeConfig(m.configFile(), `{"token": "another-token-of-the-server"}`)
	m.halt()
	stopped := func(want string) {
		t.Helper()
		r := m.run("serve", "status")
		if r.code != 1 || !strings.HasSuffix(r.stderr, "\nthe service isn't running: "+want+"\n") {
			t.Errorf("status of a stopped service exits %d, stderr %q; want 1 and %q", r.code, r.stderr, want)
		}
		wantIn(t, r.stdout, "Running:    no, inactive")
	}
	stopped("'todomux serve restart' starts it")
	wantIn(t, m.run("serve", "status").stderr, "a line of its log")

	// Restarting alone wouldn't help here.
	const first = "put right what is wrong above, then 'todomux serve restart' starts it"
	m.writeConfig(m.configFile(), `{`)
	r = m.run("serve", "status")
	if r.code != 1 || r.stderr != "the service isn't running: "+first+"\n" {
		t.Errorf("status with a damaged config exits %d, stderr %q", r.code, r.stderr)
	}
	m.writeConfig(m.configFile(), `{"token": "another-token-of-the-server"}`)
	if err := os.Remove(m.binary()); err != nil {
		t.Fatal(err)
	}
	stopped(first)
	m.build("build 3")
	wantSuccess(t, m.run("serve", "restart"))
	status("Answering:  yes\n")
}

// runsNewer has the service run a todomux of version from its next start, which
// speaks a newer API version than this one.
func (m *machine) runsNewer(port, version string) {
	m.t.Helper()
	m.instead = func() func() {
		cert, err := httpserver.LoadCertificate(certFile(m.home))
		if err != nil {
			m.t.Fatal(err)
		}
		ln, err := tls.Listen("tcp", "127.0.0.1:"+port, &tls.Config{Certificates: []tls.Certificate{cert}})
		if err != nil {
			m.t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, `{"api": %d, "app": %q}`, wire.APIVersion+1, version)
		})}
		go srv.Serve(ln)
		return func() { srv.Close() }
	}
	m.t.Cleanup(m.halt)
}

// TestServiceOfAnotherVersion shows what the commands say when the service
// runs a todomux too new for this one.
func TestServiceOfAnotherVersion(t *testing.T) {
	m, port := newMachine(t), freePort(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+port))
	m.runsNewer(port, "9.0")
	r := m.run("serve", "restart")
	if r.code != 1 || strings.Contains(r.stderr, "keeps trying") {
		t.Errorf("restart exits %d: %s", r.code, r.stderr)
	}
	wantIn(t, r.stderr, "\nupdate this todomux: the todomux server on this machine speaks")
	r = m.run("serve", "status")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Answering:  yes, but not to this todomux (update this todomux: the todomux server on this machine ", "run 'todomux serve restart'")
}

func TestUninstall(t *testing.T) {
	m := newMachine(t)
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
	before := m.token()
	r := m.run("serve", "uninstall")
	wantSuccess(t, r)
	wantIn(t, r.stdout, "Your tasks are still in "+m.defaultDB(), "the token in "+m.configFile(), "\nLingering, which starts your services at boot, is still on, as others may\nneed it. To turn it off: 'loginctl disable-linger'\n")
	if _, err := os.Stat(m.unit()); err == nil || m.enabled || m.pid != 0 {
		t.Errorf("unit: %v, enabled: %v, process: %d; want it gone", err, m.enabled, m.pid)
	}
	if _, err := os.Stat(m.defaultDB()); err != nil {
		t.Errorf("the database: %v", err)
	}
	if m.token() != before || !m.linger {
		t.Error("the token or lingering changed")
	}

	// Neither a damaged config nor a damaged unit is in its way.
	m.linger = false
	wantSuccess(t, m.run("serve", "install", "--listen", "127.0.0.1:"+freePort(t)))
	m.linger = false
	m.writeConfig(m.unit(), "# Written by todomux serve install\nExecStart=%h/todomux\n")
	m.writeConfig(m.configFile(), `{`)
	r = m.run("serve", "uninstall")
	wantSuccess(t, r)
	if strings.Contains(r.stdout, "Lingering") {
		t.Errorf("lingering is off, but: %s", r.stdout)
	}
}

func TestServiceUnsupported(t *testing.T) {
	tests := []struct {
		name  string
		setup func(m *machine)
		want  string
	}{
		{"no host", func(m *machine) { m.harness.host = nil }, "run 'todomux serve' yourself instead"},
		{"another system", func(m *machine) { m.harness.host.OS = "freebsd" }, "only systemd, on Linux, and launchd, on macOS; run 'todomux serve' yourself instead"},
		{"root", func(m *machine) { m.harness.host.UID = 0 }, "run this as yourself, without sudo"},
		{"no systemctl", func(m *machine) { m.busErr = exec.ErrNotFound }, "this machine doesn't run systemd; run 'todomux serve' yourself instead"},
		{"another init", func(m *machine) {
			m.busErr = errors.New("System has not been booted with systemd as init system (PID 1). Can't operate.")
		}, "this machine doesn't run systemd; run"},
		{"no session", func(m *machine) { m.busErr = errors.New("Failed to connect to bus: No medium found") }, "log in as me directly): Failed to connect to bus: No medium found; run 'todomux serve' yourself"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, sub := range []string{"install", "status", "restart", "uninstall"} {
				m := newMachine(t)
				tt.setup(m)
				wantFailure(t, m.run("serve", sub), tt.want)
				m.wantUntouched()
			}
		})
	}
}

// TestServeFlagsStayItsOwn shows that the subcommands refuse the flags that
// would mean nothing to them, rather than ignore them.
func TestServeFlagsStayItsOwn(t *testing.T) {
	m := newMachine(t)
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"status", "--listen", "127.0.0.1:1"}, "unknown flag: --listen"},
		{[]string{"status", "--db", "x.db"}, "takes no --db"},
		{[]string{"restart", "--config", "x.json"}, "takes no --config"},
		{[]string{"uninstall", "--server", "http://nas:8636"}, "unknown flag: --server"},
		{[]string{"instal"}, `unknown command "instal"`},
	} {
		wantFailure(t, m.run(append([]string{"serve"}, tt.args...)...), tt.want)
	}
	m.wantUntouched()
}
