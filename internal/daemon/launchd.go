package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// agentLabel is the service's name to launchd. A service installed under
	// another would no longer be found, so it never changes.
	agentLabel = "com.github.dsrosen6.todomux"

	// maxLog is the size over which a log is started anew, as launchd
	// never does that itself.
	maxLog = 10 << 20
	// logTail is how much of the log's end is read to show its last lines.
	logTail = 64 << 10

	// agentExit is how long launchd gives the server to stop before it
	// kills it, which is longer than the server takes, and agentStop how long
	// to wait for that. agentLoad is how long launchd may go on refusing the
	// service, and agentPoll how often it is asked.
	agentExit = 30 * time.Second
	agentStop = agentExit + 10*time.Second
	agentLoad = 5 * time.Second
	agentPoll = 100 * time.Millisecond

	// lsof is macOS's own, which not every PATH has.
	lsof = "/usr/sbin/lsof"
)

var (
	// ErrOnlyAtLogin means that services here start when their user logs in,
	// never before. That is how they are, not a failure.
	ErrOnlyAtLogin = errors.New("services here start at login")
	// ErrNoLogin means that the user has no login session to run a service
	// in now. It comes with [ErrUnsupported].
	ErrNoLogin = errors.New("no graphical login session")
	// ErrNotLoaded means that launchd didn't take the service, so nothing
	// tries to start it.
	ErrNotLoaded = errors.New("launchd didn't take the service, which is stopped until `todomux serve restart` or your next login")
)

// Launchd keeps todomux's service as a launchd agent of the user's own,
// which runs while they are logged in and needs no root. See
// launchd.plist(5) and launchctl(1).
type Launchd struct {
	host *Host
	home string
	// logFrom is where the log of what [Launchd.Restart] last started
	// begins.
	logFrom int64
}

// NewLaunchd returns the launchd of h, for the user whose home directory is
// home.
func NewLaunchd(h *Host, home string) *Launchd { return &Launchd{host: h, home: home} }

func (l *Launchd) file() string {
	return filepath.Join(l.home, "Library", "LaunchAgents", agentLabel+".plist")
}

func (l *Launchd) logFile() string { return filepath.Join(l.home, "Library", "Logs", "todomux.log") }

// domain is where launchd keeps the agents of the user's graphical login
// session, and there is one only during that.
func (l *Launchd) domain() string { return "gui/" + strconv.Itoa(l.host.UID) }
func (l *Launchd) target() string { return l.domain() + "/" + agentLabel }

func (l *Launchd) launchctl(ctx context.Context, args ...string) ([]byte, error) {
	return l.host.Run(ctx, Command{Name: "launchctl", Args: args})
}

// Defined reports whether there is an agent with todomux's name. It asks
// launchd nothing, for when that can't be reached.
func (l *Launchd) Defined() bool {
	_, err := os.Lstat(l.file())
	return err == nil
}

// Check fails, saying why, unless the user has a login session to run
// agents in.
func (l *Launchd) Check(ctx context.Context) error {
	_, err := l.launchctl(ctx, "print", l.domain())
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("%w: launchctl isn't there", ErrUnsupported)
	case err != nil:
		return fmt.Errorf("%w: there is %w of %s on this Mac, and the service runs only in one (log in at its screen first): %v",
			ErrUnsupported, ErrNoLogin, l.host.User, err)
	}
	return nil
}

// loaded is what launchd knows of the service, by the names it prints, or
// nil when it doesn't have it. The man page calls the output no interface, so
// only what there is no other way to learn is taken from it.
func (l *Launchd) loaded(ctx context.Context) (map[string]string, error) {
	out, err := l.launchctl(ctx, "print", l.target())
	if err != nil {
		// Either it has no such service, or it can't be asked.
		if _, err := l.launchctl(ctx, "print", l.domain()); err != nil {
			return nil, fmt.Errorf("asking launchd about %s: %w", agentLabel, err)
		}
		return nil, nil
	}
	props := map[string]string{}
	for line := range strings.Lines(string(out)) {
		// One tab in are the service's own, and further in those of its parts.
		line, own := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "\t")
		if k, v, ok := strings.Cut(line, " = "); own && ok && !strings.HasPrefix(k, "\t") {
			props[k] = v
		}
	}
	return props, nil
}

// State says how the service is.
func (l *Launchd) State(ctx context.Context) (State, error) {
	st := State{File: l.file()}
	b, err := os.ReadFile(st.File)
	switch {
	case err == nil && strings.HasPrefix(string(b), plistMark):
		st.Installed = true
		st.Spec, st.SpecErr = parsePlist(b)
	case err == nil:
		st.Foreign = st.File
	case !errors.Is(err, fs.ErrNotExist):
		return st, err
	}

	props, err := l.loaded(ctx)
	if err != nil {
		return st, err
	}
	st.PID, _ = strconv.Atoi(props["pid"])
	st.Running = st.PID != 0
	exit := props["last exit code"]
	switch {
	case st.Running:
		st.Activity = "running"
	case props == nil:
		st.Activity = "stopped"
	case props["state"] == "spawn scheduled", exit != "" && exit != "0" && exit != "(never exited)":
		st.Activity = "failing, and started again every few seconds"
	default:
		st.Activity = "stopped"
	}
	// launchd may have the name from a file elsewhere.
	if path := props["path"]; path != "" && path != st.File {
		if theirs, err := os.Stat(path); err == nil {
			if ours, err := os.Stat(st.File); err != nil || !os.SameFile(ours, theirs) {
				st.Installed, st.Foreign = false, path
			}
		}
	}
	if st.Installed {
		st.TurnedOff = l.turnedOff(ctx)
		st.AtLogin = !st.TurnedOff
	}
	return st, nil
}

// turnedOff reports whether the user had launchd leave the service out at
// login, as `launchctl disable` does.
func (l *Launchd) turnedOff(ctx context.Context) bool {
	out, err := l.launchctl(ctx, "print-disabled", l.domain())
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(out)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), `"`+agentLabel+`" => `); ok {
			return v == "disabled" || v == "true" // the word depends on the macOS
		}
	}
	return false
}

// Install writes the service's agent, replacing any there is, which has it
// start at login. It doesn't start it now.
func (l *Launchd) Install(_ context.Context, spec Spec) error {
	plist, err := formatPlist(spec, l.logFile())
	if err != nil {
		return err
	}
	for _, f := range []string{l.file(), l.logFile()} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
	}
	return replaceFile(l.file(), plist)
}

// Restart has launchd read the service's agent and start it, stopping the
// service first if it is up. launchd isn't told when it listens, so this
// doesn't wait for that. A log that has grown too long is started anew.
func (l *Launchd) Restart(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Once stopped, it isn't left so for an interruption.
	ctx = context.WithoutCancel(ctx)
	if err := l.stop(ctx); err != nil {
		return err
	}
	l.logFrom = 0
	if info, err := os.Stat(l.logFile()); err == nil {
		l.logFrom = info.Size()
		// Where it can't be removed the service matters more.
		if info.Size() > maxLog && os.Remove(l.logFile()) == nil {
			l.logFrom = 0
		}
	}
	// launchd refuses a service that is turned off.
	if _, err := l.launchctl(ctx, "enable", l.target()); err != nil {
		return fmt.Errorf("%w: %w", ErrNotLoaded, err)
	}
	for deadline := time.Now().Add(agentLoad); ; time.Sleep(agentPoll) {
		// Just after the old one went, launchd may still refuse the new one.
		_, err := l.launchctl(ctx, "bootstrap", l.domain(), l.file())
		if err == nil {
			return nil
		}
		if props, e := l.loaded(ctx); e == nil && props != nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: %w", ErrNotLoaded, err)
		}
	}
}

// stop has launchd stop the service and forget it until the next login, and
// waits until it has: launchctl may return, even with an error, while the
// server is still finishing.
func (l *Launchd) stop(ctx context.Context) error {
	props, err := l.loaded(ctx)
	if err != nil || props == nil {
		return err
	}
	_, said := l.launchctl(ctx, "bootout", l.target())
	for deadline := time.Now().Add(agentStop); ; {
		if props, err = l.loaded(ctx); err != nil || props == nil {
			return err
		}
		if time.Now().After(deadline) {
			if said == nil {
				said = errors.New("it is still there")
			}
			return fmt.Errorf("stopping the service: %w", said)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(agentPoll):
		}
	}
}

// Remove stops the service and deletes its agent. note is what it left as
// it was, if the user should know.
func (l *Launchd) Remove(ctx context.Context) (note string, err error) {
	if err := l.stop(ctx); err != nil {
		return "", err
	}
	if err := os.Remove(l.file()); err != nil {
		return "", err
	}
	if _, err := os.Stat(l.logFile()); err == nil {
		note = "Its log is still in " + l.logFile()
	}
	return note, nil
}

// StartAtBoot is always [ErrOnlyAtLogin], as agents are a login session's.
func (l *Launchd) StartAtBoot(context.Context) error { return ErrOnlyAtLogin }

// Serves fails unless the process that launchd runs for the service is the
// one that answers at addr, an address of this machine: another todomux
// serve may, while the service keeps failing for it.
func (l *Launchd) Serves(ctx context.Context, addr string) error {
	st, err := l.State(ctx)
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	out, err := l.host.Run(ctx, Command{Name: lsof, Args: []string{"-w", "-nP", "-iTCP:" + port, "-sTCP:LISTEN", "-Fpn"}})
	switch pid := listener(string(out), addr, st.PID); {
	case ctx.Err() != nil:
		return ctx.Err()
	case pid == 0 && err != nil:
		return fmt.Errorf("can't tell whether the service is what answers at %s: %v", addr, err)
	case pid == 0:
		return fmt.Errorf("can't tell whether the service is what answers at %s", addr)
	case pid != st.PID:
		return fmt.Errorf("process %d answers at %s, and isn't the service: stop it, as it is in the service's place", pid, addr)
	}
	return nil
}

// listener finds in what lsof printed the process that answers at addr. A
// Mac can have one listening on every address and another on just one of them,
// which then gets what is sent there. Of several that may be it, own is
// taken.
func listener(out, addr string, own int) int {
	want, err := netip.ParseAddrPort(addr)
	exact, other, pid := 0, 0, 0
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if p, ok := strings.CutPrefix(line, "p"); ok {
			pid, _ = strconv.Atoi(p)
			continue
		}
		name, ok := strings.CutPrefix(line, "n")
		if !ok {
			continue
		}
		at, e := netip.ParseAddrPort(name)
		switch {
		case err == nil && e == nil && at == want:
			if exact == 0 || pid == own {
				exact = pid
			}
		case err == nil && e == nil: // on another address
		case other == 0 || pid == own: // on all, or addr is a name
			other = pid
		}
	}
	if exact != 0 {
		return exact
	}
	return other
}

// Log returns up to n of the last lines of the service's log, and if since
// is set, only of those since [Launchd.Restart], as they have no times of
// their own. It is empty when they can't be read.
func (l *Launchd) Log(_ context.Context, since time.Time, n int) []string {
	f, err := os.Open(l.logFile())
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	var from int64
	if !since.IsZero() {
		from = l.logFrom
	}
	cut := info.Size()-from > logTail
	if cut {
		from = info.Size() - logTail
	}
	b, err := io.ReadAll(io.NewSectionReader(f, from, logTail))
	if err != nil {
		return nil
	}
	text := string(b)
	if cut { // most likely within a line
		_, text, _ = strings.Cut(text, "\n")
	}
	if text = strings.TrimSpace(text); text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	return lines[max(0, len(lines)-n):]
}

// LogCommand is the command that shows the service's whole log.
func (l *Launchd) LogCommand() string { return "cat ~/Library/Logs/todomux.log" }
