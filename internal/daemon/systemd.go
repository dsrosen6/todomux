package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const unitName = "todomux.service"

// Systemd keeps todomux's service as a systemd user service: one of the
// user's own, needing no root.
type Systemd struct {
	host *Host
	// configHomes are where the user's configuration may be. Which of
	// them systemd reads is for systemd to say: its XDG_CONFIG_HOME need
	// not be the shell's.
	configHomes []string
}

// NewSystemd returns the systemd of h, whose units are under one of
// configHomes.
func NewSystemd(h *Host, configHomes ...string) *Systemd {
	return &Systemd{h, configHomes}
}

// Defined reports whether there is a unit with todomux's name where the
// user's configuration may be. It asks systemd nothing, for when that can't
// be reached.
func (s *Systemd) Defined() bool {
	for _, home := range s.configHomes {
		if _, err := os.Lstat(filepath.Join(home, "systemd", "user", unitName)); err == nil {
			return true
		}
	}
	return false
}

// Check fails, saying why, unless the user has a systemd to run services.
func (s *Systemd) Check(ctx context.Context) error {
	_, err := s.systemctl(ctx, "show", "--property=Version")
	switch {
	case errors.Is(err, exec.ErrNotFound), err != nil && strings.Contains(err.Error(), "not been booted with systemd"):
		return fmt.Errorf("%w: this machine doesn't run systemd", ErrUnsupported)
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return fmt.Errorf("%w: can't reach your systemd user session, which a login through sudo or su doesn't have (log in as %s directly): %v",
			ErrUnsupported, s.host.User, err)
	}
	return nil
}

// State says how the service is.
func (s *Systemd) State(ctx context.Context) (State, error) {
	st := State{}
	dir, err := s.unitDir(ctx)
	if err != nil {
		return st, err
	}
	st.File = filepath.Join(dir, unitName)
	b, err := os.ReadFile(st.File)
	switch {
	case err == nil && strings.HasPrefix(string(b), unitMark):
		st.Installed = true
		st.Spec, st.SpecErr = parseUnit(string(b))
	case err == nil:
		st.Foreign = st.File
	case !errors.Is(err, fs.ErrNotExist):
		return st, err
	}

	out, err := s.systemctl(ctx, "show", unitName, "--property=ActiveState,SubState,MainPID,UnitFileState,FragmentPath")
	if err != nil {
		return st, fmt.Errorf("asking systemd about %s: %w", unitName, err)
	}
	props := map[string]string{}
	for line := range strings.Lines(string(out)) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		props[k] = v
	}
	st.Running = props["ActiveState"] == "active"
	st.PID, _ = strconv.Atoi(props["MainPID"])
	st.Activity = props["ActiveState"]
	if sub := props["SubState"]; sub == "auto-restart" {
		st.Activity = "failing, and started again every few seconds"
	}
	if f := props["FragmentPath"]; f != "" && f != st.File && !st.Installed {
		if _, err := os.Stat(f); err == nil {
			st.Foreign = f
		}
	}
	st.AtBoot = st.Installed && props["UnitFileState"] == "enabled" && s.lingers(ctx)
	return st, nil
}

// unitDir is the directory for the user's own units.
func (s *Systemd) unitDir(ctx context.Context) (string, error) {
	out, err := s.systemctl(ctx, "show", "--property=UnitPath", "--value")
	if err != nil {
		return "", fmt.Errorf("asking systemd where its units are: %w", err)
	}
	read := " " + strings.TrimSpace(string(out)) + " "
	for _, home := range s.configHomes {
		if dir := filepath.Join(home, "systemd", "user"); strings.Contains(read, " "+dir+" ") {
			return dir, nil
		}
	}
	return "", fmt.Errorf("systemd reads no units from %s, only from:%s",
		filepath.Join(s.configHomes[0], "systemd", "user"), strings.TrimRight(read, " "))
}

// Install writes the service's unit, replacing any there is, and has it
// start with the user's systemd. It doesn't start it now.
func (s *Systemd) Install(ctx context.Context, spec Spec) error {
	unit, err := formatUnit(spec)
	if err != nil {
		return err
	}
	dir, err := s.unitDir(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := replaceFile(filepath.Join(dir, unitName), unit); err != nil {
		return err
	}
	if _, err := s.systemctl(ctx, "daemon-reload"); err != nil {
		return fmt.Errorf("having systemd read the service: %w", err)
	}
	if _, err := s.systemctl(ctx, "enable", unitName); err != nil {
		return fmt.Errorf("enabling the service: %w", err)
	}
	return nil
}

// replaceFile puts a new file in path's place, whether that is a file or a
// symlink, such as a masked unit's to /dev/null.
func replaceFile(path, content string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".todomux-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails harmlessly once renamed
	_, err = f.WriteString(content)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Restart starts the service, stopping it first if it is up, and returns
// once it listens or has failed to.
func (s *Systemd) Restart(ctx context.Context) error {
	if _, err := s.systemctl(ctx, "daemon-reload"); err != nil {
		return fmt.Errorf("having systemd read the service: %w", err)
	}
	if _, err := s.systemctl(ctx, "restart", unitName); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("the service didn't start")
	}
	return nil
}

// Remove stops the service and deletes its unit. note is what it left as
// it was, if the user should know.
func (s *Systemd) Remove(ctx context.Context) (note string, err error) {
	dir, err := s.unitDir(ctx)
	if err != nil {
		return "", err
	}
	if _, err := s.systemctl(ctx, "disable", "--now", unitName); err != nil {
		return "", fmt.Errorf("stopping the service: %w", err)
	}
	if err := os.Remove(filepath.Join(dir, unitName)); err != nil {
		return "", err
	}
	if _, err := s.systemctl(ctx, "daemon-reload"); err != nil {
		return "", fmt.Errorf("having systemd forget the service: %w", err)
	}
	// Drops a failed service from systemd's lists. One that hadn't failed
	// is an error, and fine.
	_, _ = s.systemctl(ctx, "reset-failed", unitName)
	if s.lingers(ctx) {
		note = "Lingering, which starts your services at boot, is still on, as others may\nneed it. To turn it off: `loginctl disable-linger`"
	}
	return note, nil
}

// StartAtBoot has the user's services start with the machine, not at their
// first login, and go on after they log out. That may ask for a password.
// When it can't be done the error is a [BootError].
func (s *Systemd) StartAtBoot(ctx context.Context) error {
	if s.lingers(ctx) {
		return nil
	}
	c := Command{Name: "loginctl", Args: []string{"enable-linger"}, Interactive: s.host.Terminal}
	if !c.Interactive {
		c.Args = []string{"--no-ask-password", "enable-linger"}
	}
	_, err := s.host.Run(ctx, c)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil && !s.lingers(ctx) {
		err = errors.New("lingering is still off")
	}
	if err != nil {
		return &BootError{Fix: "sudo loginctl enable-linger " + s.host.User, Err: err}
	}
	return nil
}

// lingers reports whether the user's services run without a login.
func (s *Systemd) lingers(ctx context.Context) bool {
	// This fails for a user who neither lingers nor is logged in.
	out, err := s.host.Run(ctx, Command{Name: "loginctl", Args: []string{"show-user", strconv.Itoa(s.host.UID), "--property=Linger", "--value"}})
	return err == nil && strings.TrimSpace(string(out)) == "yes"
}

// Serves has nothing to ask: systemd calls the service up only once it
// listens itself (see [Ready]).
func (s *Systemd) Serves(context.Context, string) error { return nil }

// Log returns up to n of the last lines the service logged since then. It
// is empty when they can't be read.
func (s *Systemd) Log(ctx context.Context, since time.Time, n int) []string {
	args := []string{"--user", "--unit=" + unitName, "--no-pager", "--quiet", "--output=cat", "--lines=" + strconv.Itoa(n)}
	if !since.IsZero() {
		args = append(args, "--since=@"+strconv.FormatInt(since.Unix(), 10))
	}
	out, err := s.host.Run(ctx, Command{Name: "journalctl", Args: args})
	text := strings.TrimSpace(string(out))
	if err != nil || text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// LogCommand is the command that shows the service's whole log.
func (s *Systemd) LogCommand() string { return "journalctl --user -u todomux" }

func (s *Systemd) systemctl(ctx context.Context, args ...string) ([]byte, error) {
	return s.host.Run(ctx, Command{Name: "systemctl", Args: append([]string{"--user"}, args...)})
}

// Ready tells systemd, if it started this process as a service, that it is
// ready. Otherwise it does nothing.
func Ready(lookup func(string) (string, bool)) error {
	socket, ok := lookup("NOTIFY_SOCKET")
	if !ok || socket == "" {
		return nil
	}
	conn, err := net.Dial("unixgram", socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte("READY=1"))
	return err
}
