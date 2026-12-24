package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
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
never the server, and asks first if the latest release can't talk to the
todomux the server runs, as this machine won't reach the server until that is
updated too. If the server runs a newer todomux than this one, you can choose
that version instead. A development build is replaced only once you say so.

The app can also install releases by itself: set Updates in its settings to
auto.`,
		Example: `  todomux update
  todomux update --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			u, err := NewUpdater(env, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			u.server = func(ctx context.Context) wire.Version { return configuredServer(ctx, env, cmd) }
			return u.run(cmd, yes)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "update without asking, even a development build or ahead of the server")
	return cmd
}

// An Updater installs releases of todomux on this machine, as
// `todomux update` and the app's Update todomux do, and the app by itself
// (see autoupdate.go). It never touches another machine, the server of a
// client included. It is safe for concurrent use.
type Updater struct {
	env     Environment
	host    *daemon.Host
	current string
	// out and errOut are where what the service commands print goes.
	out, errOut io.Writer
	// server, if set, is what the server this machine is a client of says
	// of itself, or zero when there is none or it can't be told.
	server func(context.Context) wire.Version
	// client, for the app, reports whether a server is configured, whether
	// or not the tasks come from it now.
	client func() bool
	// state is the state file, which [Updater.Look] keeps the time of its
	// last look in.
	state string
	// downloading, if set, is told of the download of [Updater.Install]
	// before it starts.
	downloading func(version string)

	// started is the file this todomux runs from, as it was when it
	// started, or nil if that can't be told.
	started os.FileInfo

	// open is done once the Updater is closed.
	open  context.Context
	close context.CancelFunc
	// files is held while anything is written where that file is.
	files sync.Mutex
	// alone is held while the app installs something by itself.
	alone sync.Mutex

	mu sync.Mutex
	// got is the archive downloaded last, until it is installed.
	got download
	// gaveUp is set once installing something by itself has failed, and
	// told is the server's version that the app has been told is newer.
	gaveUp bool
	told   string
}

// A download is a release's archive, which has the right checksum.
type download struct {
	version string
	archive []byte
}

// NewUpdater returns the Updater of env's machine. What restarting the
// service prints goes to out and errOut. Without a [daemon.Host] there is
// none, so that no test reaches the real service manager, nor without
// [Environment.Releases], so that none reaches GitHub.
func NewUpdater(env Environment, out, errOut io.Writer) (*Updater, error) {
	if env.Host == nil || env.Host.Run == nil || env.Releases == "" {
		return nil, errors.New("todomux can't update itself here")
	}
	u := &Updater{env: env, host: env.Host, current: appVersion(), out: out, errOut: errOut}
	u.started, _ = os.Stat(env.Host.Executable)
	u.open, u.close = context.WithCancel(context.Background())
	return u, nil
}

// Close stops what is still being done, for a program about to end. It
// waits for no download, only for a file being written, so that none is left
// in pieces.
func (u *Updater) Close() {
	u.close()
	u.files.Lock()
	defer u.files.Unlock()
}

// during is ctx, which is done too once the Updater is closed. Call the
// function returned when finished with it.
func (u *Updater) during(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(u.open, cancel)
	return ctx, func() { stop(); cancel() }
}

// An UpdateCheck compares this todomux with the latest release.
type UpdateCheck struct {
	Current, Latest string
	// Due says that Latest is newer than Current, or that Current is a
	// development build, which has no version to compare.
	Due bool
	// Reason is why installing Latest is a choice, in whole sentences:
	// Current is a development build, or Latest speaks another API version
	// than the server this machine is a client of. Empty when it is none.
	Reason string
	// Instead is the version the server runs, when Latest can't talk to it
	// and it is newer than Current: to be offered in place of Latest.
	Instead string
}

// Check asks for the latest release. When that is due, it also makes sure
// that this todomux can be replaced (see [Updater.replaced]), and on a client
// whose server is known, downloads the release to ask it which API version
// it speaks. downloading, if set, is told of that download before it starts.
func (u *Updater) Check(ctx context.Context, downloading func(version string)) (UpdateCheck, error) {
	ctx, done := u.during(ctx)
	defer done()
	c, err := u.compare(ctx)
	if err == nil && c.Due {
		err = u.weigh(ctx, &c, downloading)
	}
	return c, err
}

// compare is [Updater.Check] without a word about whether to go on.
func (u *Updater) compare(ctx context.Context) (UpdateCheck, error) {
	latest, err := releases(u.env.Releases).latest(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return UpdateCheck{}, err
		}
		return UpdateCheck{}, fmt.Errorf("asking GitHub for the latest todomux: %w", err)
	}
	c := UpdateCheck{Current: u.current, Latest: latest}
	c.Due = u.current == "dev" || compareVersions(c.Latest, c.Current) > 0
	if c.Due {
		if _, err := u.replaced(); err != nil {
			return UpdateCheck{}, err
		}
	}
	return c, nil
}

// weigh sets c's Reason and Instead. downloading is as for [Updater.Check].
func (u *Updater) weigh(ctx context.Context, c *UpdateCheck, downloading func(version string)) error {
	dev := u.current == "dev"
	if dev {
		c.Reason = fmt.Sprintf("This replaces a development build of todomux with %s, the latest release.", c.Latest)
	}
	var server wire.Version
	if u.server != nil {
		server = u.server(ctx)
	}
	if server.API == 0 || server.App == c.Latest {
		return nil
	}
	archive, err := u.download(ctx, c.Latest, downloading)
	if err != nil {
		return err
	}
	runs := server.App
	if !isRelease(runs) {
		runs = "a development build"
	}
	var apart string
	switch api, ok := u.speaks(ctx, archive); {
	case ctx.Err() != nil:
		return ctx.Err()
	case !ok && behind(server.App, c.Latest):
		apart = fmt.Sprintf("The server runs %s, which %s may not be able to talk to: this machine may not reach the server until that is updated.", runs, c.Latest)
	case ok && api > server.API:
		apart = fmt.Sprintf("The server runs %s, which %s can't talk to: this machine won't reach the server until that is updated.", runs, c.Latest)
	case ok && api < server.API:
		apart = fmt.Sprintf("The server runs %s, which %s is too old to talk to: this machine won't reach the server with it.", runs, c.Latest)
	default:
		return nil
	}
	c.Reason = strings.TrimSpace(c.Reason + " " + apart)
	if behind(u.current, server.App) && isRelease(server.App) {
		c.Instead = server.App
	}
	return nil
}

// speaksLimit is how long a downloaded todomux may take to say which API
// version it speaks.
const speaksLimit = 10 * time.Second

// speaks asks the todomux in archive which API version it speaks, by running
// it as `todomux version --json`. It is false for one from before that, for
// which --json is a mistake.
func (u *Updater) speaks(ctx context.Context, archive []byte) (int, bool) {
	ctx, cancel := context.WithTimeout(ctx, speaksLimit)
	defer cancel()
	target, err := u.target()
	if err != nil {
		return 0, false
	}
	var v wire.Version
	err = u.writing(func() error {
		// Beside target, where a program can be run: /tmp may not allow it.
		f, err := beside(target)
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		if err := errors.Join(unpack(archive, f), f.Chmod(0o700), f.Close()); err != nil {
			return err
		}
		out, err := u.host.Run(ctx, daemon.Command{Name: f.Name(), Args: []string{"version", "--json"}})
		if err != nil {
			return err
		}
		return json.Unmarshal(out, &v)
	})
	return v.API, err == nil && v.API > 0
}

// writing calls fn, which writes where target is, unless the Updater is
// closed. [Updater.Close] waits for it.
func (u *Updater) writing(fn func() error) error {
	u.files.Lock()
	defer u.files.Unlock()
	if err := u.open.Err(); err != nil {
		return err
	}
	return fn()
}

// download is version's archive for this machine, downloaded unless it was
// the last one that was. downloading, if set, is told before that starts.
func (u *Updater) download(ctx context.Context, version string, downloading func(version string)) ([]byte, error) {
	u.mu.Lock()
	got := u.got
	u.mu.Unlock()
	if got.version == version {
		return got.archive, nil
	}
	if downloading != nil {
		downloading(version)
	}
	archive, err := releases(u.env.Releases).archive(ctx, version, u.host.OS, u.host.Arch)
	if err != nil {
		return nil, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.got = download{version, archive}
	return archive, nil
}

// releaseVersion matches the version of a release, as its tag names it.
var releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// isRelease reports whether version is a release's, rather than a
// development build's, which can't be compared, or none at all.
func isRelease(version string) bool { return releaseVersion.MatchString(version) }

// behind reports whether version is that of a release older than other.
func behind(version, other string) bool {
	return isRelease(version) && compareVersions(version, other) < 0
}

// serverVersion is the todomux version of svc's server, or empty if it
// isn't a server's or that can't be told now.
func serverVersion(svc todo.Service) string {
	if c, ok := svc.(*httpclient.Client); ok {
		return c.ServerVersion()
	}
	return ""
}

// configuredServer is what the server the configuration chooses says of
// itself when connected to, whether or not it refuses this todomux for its
// API version. It is zero if there is none or it doesn't answer.
func configuredServer(ctx context.Context, env Environment, cmd *cobra.Command) wire.Version {
	l, err := loadForApp(env, cmd)
	if err != nil || l.badServer != nil || l.cfg.Server == "" {
		return wire.Version{}
	}
	conns := l.connections(refuseMissing)
	defer conns.close()
	_ = conns.start(ctx) // why it failed doesn't matter here
	return conns.server()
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
	target, err := u.put(ctx, version, nil)
	if err != nil {
		return r, err
	}
	r.Path = target
	r.Notes, err = u.servers(ctx, target, version)
	return r, err
}

// errUnwanted is the error of an install that is no longer wanted.
var errUnwanted = errors.New("it is no longer to be installed")

// put downloads version and puts it in place of the file this todomux runs
// from, whose path it returns. After an error the file is as it was. wanted,
// if set, is asked last of all whether to go on.
func (u *Updater) put(ctx context.Context, version string, wanted func(context.Context) bool) (string, error) {
	ctx, done := u.during(ctx)
	defer done()
	target, err := u.replaced()
	if err != nil {
		return "", err
	}
	archive, err := u.download(ctx, version, u.downloading)
	if err != nil {
		return "", err
	}
	err = u.writing(func() error {
		if wanted != nil && !wanted(ctx) {
			return errUnwanted
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := replace(target, archive); err != nil {
			return fmt.Errorf("putting todomux %s in place of %s: %w", version, target, err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.got = download{}
	return target, nil
}

// target is the file an update replaces: the one this todomux runs from,
// with symlinks followed, wherever that is.
func (u *Updater) target() (string, error) {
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
	return target, nil
}

// replaced is [Updater.target], or an error if that can't be replaced. A file
// that can't be written counts as such even in a directory that can, as
// package managers leave theirs so.
func (u *Updater) replaced() (string, error) {
	target, err := u.target()
	if err != nil {
		return "", err
	}
	err = u.writing(func() error {
		// Opening it changes nothing. That it is running is no obstacle, as
		// it is never written into.
		f, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err == nil {
			f.Close()
		} else if !errors.Is(err, syscall.ETXTBSY) {
			return err
		}
		if f, err = beside(target); err != nil {
			return err
		}
		f.Close()
		os.Remove(f.Name())
		return nil
	})
	switch e, ok := errors.AsType[*fs.PathError](err); {
	case err == nil:
		return target, nil
	case errors.Is(err, context.Canceled):
		return "", err
	case ok:
		err = e.Err // without the path, which may be the new file's
	}
	return "", fmt.Errorf("todomux can't replace %s, the file it runs from (%w): update it with whatever installed it", target, err)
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
	u.downloading = func(version string) {
		print("%s → %s\nDownloading %s, which may take a minute.\n", u.current, version, version)
	}
	c, err := u.compare(ctx)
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
	}
	version := c.Latest
	if !yes {
		if err := u.weigh(ctx, &c, u.downloading); err != nil {
			return err
		}
		if c.Reason != "" {
			if version, err = u.choose(cmd, c); err != nil {
				return err
			}
		}
	}
	r, err := u.Install(ctx, version)
	if r.Path != "" {
		print("Installed %s.\n", r.Path)
	}
	for _, n := range r.Notes {
		print("%s\n", n)
	}
	return err
}

// choose asks which version to install, for c's Reason. That none is, or
// that there is no one to ask, is an error.
func (u *Updater) choose(cmd *cobra.Command, c UpdateCheck) (string, error) {
	if !u.host.Terminal || u.env.Stdin == nil {
		reason := strings.ToLower(c.Reason[:1]) + strings.TrimSuffix(c.Reason[1:], ".")
		return "", fmt.Errorf("%s; to install %s anyway, run `todomux update --yes`", reason, c.Latest)
	}
	unchanged := errors.New("nothing was changed")
	asker := &service{cmd: cmd, in: bufio.NewReader(u.env.Stdin)}
	if c.Instead == "" {
		ok, err := asker.confirm(cmd.Context(), c.Reason+" Update anyway?")
		if err == nil && !ok {
			err = unchanged
		}
		return c.Latest, err
	}
	asker.printf("%s\n\n  1   %s, which the server runs\n  2   %s, the latest release\n\n", c.Reason, c.Instead, c.Latest)
	for {
		answer, err := asker.ask(cmd.Context(), "Which to install, 1 or 2 [neither]: ")
		if err != nil {
			return "", err
		}
		switch strings.ToLower(answer) {
		case "1":
			return c.Instead, nil
		case "2":
			return c.Latest, nil
		case "", "n", "no", "neither":
			return "", unchanged
		}
	}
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
