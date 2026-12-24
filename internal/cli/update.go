package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/todo"
)

func newUpdateCmd(env Environment) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Install the latest release of todomux, and restart the service on it",
		Long: `Download the latest release of todomux from GitHub, put it in place of the
file this todomux runs from, and restart the service that 'todomux serve
install' set up, if it runs that file.

The download is checked against the release's checksums first, and if anything
goes wrong before the file is replaced, it stays as it was. A todomux that a
package manager installed is best updated by that; one built from source, by
building it again.

It says where it installed todomux, and what became of the servers on this
machine: a service that runs another todomux, and a 'todomux serve' started by
hand, are left for you to restart. On a client it updates only this machine,
never the server, and asks first if the server runs an older todomux than
the one it installs, as this machine may not reach the server until that is
updated too. A development build is replaced only once you say so.`,
		Example: `  todomux update
  todomux update --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			u, err := NewUpdater(env, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			u.server = func(ctx context.Context) string { return configuredServer(ctx, env, cmd) }
			return u.run(cmd, yes)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "update without asking, even a development build or ahead of the server")
	return cmd
}

// An Updater installs the latest release of todomux on this machine, as
// `todomux update` and the app's Update todomux do. It never touches
// another machine, the server of a client included.
type Updater struct {
	env     Environment
	host    *daemon.Host
	current string
	// out and errOut are where what the service commands print goes.
	out, errOut io.Writer
	// server, if set, is the todomux version of the server this machine
	// is a client of, or empty when there is none or it can't be told.
	server func(context.Context) string
	// state is the state file, which [Updater.Newer] keeps the time of its
	// last check in.
	state string
}

// NewUpdater returns the Updater of env's machine. What restarting the
// service prints goes to out and errOut. Without a [daemon.Host] there is
// none, so that no test reaches the real service manager, nor without
// [Environment.Releases], so that none reaches GitHub.
func NewUpdater(env Environment, out, errOut io.Writer) (*Updater, error) {
	if env.Host == nil || env.Host.Run == nil || env.Releases == "" {
		return nil, errors.New("todomux can't update itself here")
	}
	return &Updater{env: env, host: env.Host, current: appVersion(), out: out, errOut: errOut}, nil
}

// An UpdateCheck compares this todomux with the latest release.
type UpdateCheck struct {
	Current, Latest string
	// Dev says that this todomux is a development build, which has no
	// version to compare: replacing it is a choice.
	Dev bool
	// Due says that Latest is newer than Current, or that Current is a
	// development build.
	Due bool
	// ServerBehind is the version of the server this machine is a client
	// of, when it is older than Latest: once updated, this machine may not
	// reach it until it is updated too. Empty when there is no server, it
	// can't be reached, it is a development build or it isn't older.
	ServerBehind string
}

// Check asks for the latest release. When that is due, it also makes sure
// that this todomux can be replaced: see [Updater.replaced].
func (u *Updater) Check(ctx context.Context) (UpdateCheck, error) {
	c, err := u.compare(ctx)
	if err == nil && c.Due && u.server != nil {
		if v := u.server(ctx); behind(v, c.Latest) {
			c.ServerBehind = v
		}
	}
	return c, err
}

// Newer is the latest release if it is newer than this todomux, for the app
// to say so unasked, and otherwise empty. It looks once a day at most on
// this machine, by its calendar, and a check that fails, or that the app
// quits during, was that day's. It never looks for a development build, and
// asks the server nothing.
func (u *Updater) Newer(ctx context.Context) (string, error) {
	if u.current == "dev" {
		return "", nil
	}
	now := time.Now()
	if sameDay(readState(u.state).LastReleaseCheck, now) {
		return "", nil
	}
	// Written first: where it can't be, every start would check.
	if err := updateState(u.state, func(s *state) { s.LastReleaseCheck = now }); err != nil {
		return "", err
	}
	c, err := u.compare(ctx)
	if err != nil || !c.Due {
		return "", err
	}
	return c.Latest, nil
}

// sameDay reports whether a and b are on one day here.
func sameDay(a, b time.Time) bool {
	return a.Local().Format(time.DateOnly) == b.Local().Format(time.DateOnly)
}

// compare is [Updater.Check] without a word about the server.
func (u *Updater) compare(ctx context.Context) (UpdateCheck, error) {
	latest, err := releases(u.env.Releases).latest(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return UpdateCheck{}, err
		}
		return UpdateCheck{}, fmt.Errorf("asking GitHub for the latest todomux: %w", err)
	}
	c := UpdateCheck{Current: u.current, Latest: latest, Dev: u.current == "dev"}
	c.Due = c.Dev || compareVersions(c.Latest, c.Current) > 0
	if c.Due {
		if _, err := u.replaced(); err != nil {
			return UpdateCheck{}, err
		}
	}
	return c, nil
}

// behind reports whether server, the version a server says it runs, is
// older than version. A development build's can't be compared, so it
// isn't, and nor is no version at all.
func behind(server, version string) bool {
	return strings.HasPrefix(server, "v") && compareVersions(server, version) < 0
}

// serverVersion is the todomux version of svc's server, or empty if it
// isn't a server's or that can't be told now.
func serverVersion(svc todo.Service) string {
	if c, ok := svc.(*httpclient.Client); ok {
		return c.ServerVersion()
	}
	return ""
}

// configuredServer is the todomux version of the server the configuration
// chooses, as it says when connected to, or empty if there is none or it
// doesn't answer.
func configuredServer(ctx context.Context, env Environment, cmd *cobra.Command) string {
	l, err := loadForApp(env, cmd)
	if err != nil || l.badServer != nil || l.cfg.Server == "" {
		return ""
	}
	code, err := l.cfg.ServerCode()
	if err != nil {
		return ""
	}
	o, err := openServer(ctx, code)
	if err != nil {
		return ""
	}
	defer o.close()
	return serverVersion(o.Service)
}

// An UpdateResult says what [Updater.Install] did.
type UpdateResult struct {
	Version string
	// Path is the file installed.
	Path string
	// Notes say what became of the servers on this machine, in sentences.
	Notes []string
}

// Install downloads version, puts it in place of the file this todomux runs
// from, and restarts the service if it runs that file. An error after that
// says that it is installed; after any other the file is as it was.
func (u *Updater) Install(ctx context.Context, version string) (UpdateResult, error) {
	r := UpdateResult{Version: version}
	target, err := u.replaced()
	if err != nil {
		return r, err
	}
	archive, err := releases(u.env.Releases).archive(ctx, version, u.host.OS, u.host.Arch)
	if err != nil {
		return r, err
	}
	if err := replace(target, archive); err != nil {
		return r, fmt.Errorf("putting todomux %s in place of %s: %w", version, target, err)
	}
	r.Path = target
	r.Notes, err = u.servers(ctx, target, version)
	return r, err
}

// replaced is the file an update replaces: the one this todomux runs from,
// with symlinks followed, wherever that is. It is an error if it can't be
// replaced. A file that can't be written counts as such even in a directory
// that can, as package managers leave theirs so.
func (u *Updater) replaced() (string, error) {
	if u.host.Executable == "" {
		return "", errors.New("which file this todomux runs from can't be told, so it can't be replaced")
	}
	target, err := filepath.EvalSymlinks(u.host.Executable)
	if err == nil {
		target, err = filepath.Abs(target)
	}
	if err != nil {
		return "", fmt.Errorf("the file this todomux runs from can't be found: %w", err)
	}
	// Opening it changes nothing. That it is running is no obstacle, as it
	// is never written into.
	f, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err == nil {
		f.Close()
	} else if errors.Is(err, syscall.ETXTBSY) {
		err = nil
	}
	if err == nil {
		if f, err = beside(target); err == nil {
			f.Close()
			os.Remove(f.Name())
		}
	}
	if err != nil {
		if e, ok := errors.AsType[*fs.PathError](err); ok {
			err = e.Err // without the path, which may be the new file's
		}
		return "", fmt.Errorf("todomux can't replace %s, the file it runs from (%w): update it with whatever installed it", target, err)
	}
	return target, nil
}

// beside makes a file in target's directory, to take its place.
func beside(target string) (*os.File, error) {
	return os.CreateTemp(filepath.Dir(target), ".todomux-update-*")
}

// replace puts the todomux in archive in target's place, with the same
// permissions. It never writes into target, which a running service has
// open.
func replace(target string, archive []byte) (err error) {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	f, err := beside(target)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if err := unpack(archive, f); err != nil {
		return err
	}
	if err := f.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	// On the disk before it takes the old one's place, should the power fail.
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}

// servers restarts the service if it runs target, and says what became of
// it and of any todomux serve started by hand.
func (u *Updater) servers(ctx context.Context, target, version string) ([]string, error) {
	var notes []string
	service := 0 // the service's process, or -1 when it runs but can't be told
	if u.host.OS == "linux" {
		cmd := &cobra.Command{}
		cmd.SetOut(u.out)
		cmd.SetErr(u.errOut)
		cmd.SetContext(ctx)
		s, err := findService(ctx, cmd, u.env)
		switch {
		case errors.Is(err, daemon.ErrUnsupported):
			// No service manager, so no service.
		case err != nil:
			notes = append(notes, fmt.Sprintf("Whether a service runs it can't be told: %v.", err))
		default:
			note, pid, err := u.restart(ctx, s, target, version)
			if err != nil {
				return notes, err
			}
			service = pid
			if note != "" {
				notes = append(notes, note)
			}
		}
	}
	for _, p := range u.byHand(ctx, service, target) {
		notes = append(notes, fmt.Sprintf("A todomux server started from a terminal (process %d) is still running the old version: stop it and start it again.", p.pid))
	}
	return notes, nil
}

// restart restarts the service if it runs target. It returns what it did,
// and the service's process, if it runs: -1 if it was restarted but its
// process can't be told.
func (u *Updater) restart(ctx context.Context, s *service, target, version string) (note string, pid int, err error) {
	st, err := s.State(ctx)
	switch {
	case err != nil:
		return fmt.Sprintf("Whether the service runs it can't be told: %v.", err), 0, nil
	case !st.Installed:
		return "", 0, nil
	case st.SpecErr != nil:
		return fmt.Sprintf("The service's %s can't be read (%v), so it wasn't restarted: run `todomux serve install` again.", st.File, st.SpecErr), st.PID, nil
	case !samePath(st.Spec.Binary, target):
		return fmt.Sprintf("The service runs %s, but the update went to %s, so the service is still on the old version: run `%s serve install` to switch it.", st.Spec.Binary, target, target), st.PID, nil
	case !st.Running:
		return "The service isn't running: `todomux serve restart` starts it.", 0, nil
	}
	listen, err := s.reload(ctx, st, version)
	if err != nil {
		return "", 0, fmt.Errorf("%s is installed, but restarting the service failed: %w", version, err)
	}
	// It runs as another process now.
	pid = -1
	if st, err = s.State(ctx); err == nil && st.PID != 0 {
		pid = st.PID
	}
	return fmt.Sprintf("Restarted the service on it: the server answers at %s.", localAddress(listen)), pid, nil
}

// samePath reports whether a and b lead to the same file, by name: an
// update puts a new file in the old one's place.
func samePath(a, b string) bool {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		return filepath.Clean(p)
	}
	return resolve(a) == resolve(b)
}

// A process is a todomux serve that runs on this machine.
type process struct {
	pid    int
	binary string
}

// byHand lists the user's todomux serve processes but the service's, which
// must be one started by hand. Where they can't be listed there are none.
// When the service's process can't be told (service is -1), any running
// target is taken for the service's.
func (u *Updater) byHand(ctx context.Context, service int, target string) []process {
	out, err := u.host.Run(ctx, daemon.Command{Name: "ps", Args: []string{"-axww", "-o", "pid=,uid=,args="}})
	if err != nil {
		return nil
	}
	var found []process
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		uid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil || uid != u.host.UID || pid == service || !servesItself(f[2:]) {
			continue
		}
		if service == -1 && samePath(f[2], target) {
			continue
		}
		found = append(found, process{pid, f[2]})
	}
	return found
}

// servesItself reports whether args are those of a todomux serve, rather
// than of one of its subcommands.
func servesItself(args []string) bool {
	if filepath.Base(args[0]) != "todomux" {
		return false
	}
	for i, a := range args[1:] {
		if a != "serve" {
			continue
		}
		if rest := args[i+2:]; len(rest) > 0 {
			switch rest[0] {
			case "install", "code", "status", "restart", "uninstall", "help", "--help", "-h":
				return false
			}
		}
		return true
	}
	return false
}

// run is `todomux update`.
func (u *Updater) run(cmd *cobra.Command, yes bool) error {
	ctx := cmd.Context()
	print := func(format string, args ...any) { fmt.Fprint(cmd.OutOrStdout(), quoted(fmt.Sprintf(format, args...))) }
	c, err := u.Check(ctx)
	if err != nil {
		return err
	}
	switch {
	case !c.Due && c.Current == c.Latest:
		print("already up to date (%s)\n", c.Latest)
		return nil
	case !c.Due:
		print("this todomux, %s, is newer than the latest release, %s: nothing to do\n", c.Current, c.Latest)
		return nil
	case (c.Dev || c.ServerBehind != "") && !yes:
		if !u.host.Terminal || u.env.Stdin == nil {
			return unasked(c)
		}
		asker := &service{cmd: cmd, in: bufio.NewReader(u.env.Stdin)}
		ok, err := asker.confirm(ctx, updateQuestion(c))
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("nothing was changed")
		}
	default:
		print("%s → %s\n", c.Current, c.Latest)
	}
	print("Installing %s, which may take a minute.\n", c.Latest)
	r, err := u.Install(ctx, c.Latest)
	if r.Path != "" {
		print("Installed %s.\n", r.Path)
	}
	for _, n := range r.Notes {
		print("%s\n", n)
	}
	return err
}

// updateQuestion asks whether to install c's latest release when that is a
// choice: over a development build, or ahead of the server.
func updateQuestion(c UpdateCheck) string {
	switch {
	case c.ServerBehind == "":
		return fmt.Sprintf("This replaces a development build of todomux with %s, the latest release. Go on?", c.Latest)
	case c.Dev:
		return fmt.Sprintf("This replaces a development build of todomux with %s, the latest release, and the server runs %s. Update the server first, or this machine may not be able to reach it until you do. Update anyway?", c.Latest, c.ServerBehind)
	}
	return fmt.Sprintf("The server runs %s, and this installs %s. Update the server first, or this machine may not be able to reach it until you do. Update anyway?", c.ServerBehind, c.Latest)
}

// unasked is why `todomux update` stops when it has the question of
// [updateQuestion] and no one to ask.
func unasked(c UpdateCheck) error {
	switch {
	case c.ServerBehind == "":
		return fmt.Errorf("this todomux is a development build: to replace it with %s, the latest release, run `todomux update --yes`", c.Latest)
	case c.Dev:
		return fmt.Errorf("this todomux is a development build, and the server runs %s: update the server first, or this machine may not be able to reach it until you do; to replace this build with %s anyway, run `todomux update --yes`", c.ServerBehind, c.Latest)
	}
	return fmt.Errorf("the server runs %s, and this installs %s: update the server first, or this machine may not be able to reach it until you do; to update this machine anyway, run `todomux update --yes`", c.ServerBehind, c.Latest)
}

// compareVersions orders two semantic versions ("v1.2.3-rc.1+meta"): it is
// negative when a comes before b, positive after and 0 for the same.
func compareVersions(a, b string) int {
	type parsed struct {
		core [3]int
		pre  []string
	}
	parse := func(v string) parsed {
		v = strings.TrimPrefix(v, "v")
		v, _, _ = strings.Cut(v, "+")
		core, pre, hasPre := strings.Cut(v, "-")
		var p parsed
		for i, n := range strings.SplitN(core, ".", 3) {
			p.core[i], _ = strconv.Atoi(n)
		}
		if hasPre {
			p.pre = strings.Split(pre, ".")
		}
		return p
	}
	x, y := parse(a), parse(b)
	for i := range x.core {
		if c := x.core[i] - y.core[i]; c != 0 {
			return sign(c)
		}
	}
	switch { // a pre-release comes before its release
	case len(x.pre) == 0 && len(y.pre) == 0:
		return 0
	case len(x.pre) == 0:
		return 1
	case len(y.pre) == 0:
		return -1
	}
	for i := 0; i < len(x.pre) && i < len(y.pre); i++ {
		m, errM := strconv.Atoi(x.pre[i])
		n, errN := strconv.Atoi(y.pre[i])
		switch {
		case errM == nil && errN == nil:
			if m != n {
				return sign(m - n)
			}
		case errM == nil: // numbers come before words
			return -1
		case errN == nil:
			return 1
		default:
			if c := strings.Compare(x.pre[i], y.pre[i]); c != 0 {
				return c
			}
		}
	}
	return sign(len(x.pre) - len(y.pre))
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
