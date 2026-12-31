package cli

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

const (
	// answerTimeout is how long a service just started has to answer,
	// statusTimeout one that has been up, and answerRetry how often it is
	// asked.
	answerTimeout = 15 * time.Second
	statusTimeout = 2 * time.Second
	answerRetry   = 200 * time.Millisecond
)

// A serviceManager is what runs `todomux serve` as a service: systemd on
// Linux, and launchd on macOS. Another system's goes behind it too, chosen in
// [userServices].
type serviceManager interface {
	// Defined reports whether there is a definition with the service's name,
	// todomux's or not, without asking anything of a manager that may be out
	// of reach.
	Defined() bool
	// Check fails, saying why, when there can be no service here.
	Check(context.Context) error
	State(context.Context) (daemon.State, error)
	// Install writes the service's definition, without starting it.
	Install(context.Context, daemon.Spec) error
	// Restart starts the service anew, returning once it is up or has
	// failed, where the manager can tell.
	Restart(context.Context) error
	// Serves fails unless the service itself is what answers at an address
	// of this machine where a server does.
	Serves(ctx context.Context, addr string) error
	// Remove stops the service and deletes its definition. The note says
	// what it left as it was.
	Remove(context.Context) (note string, err error)
	// StartAtBoot has the service start with the machine. If it can't,
	// the error is a [daemon.BootError], or [daemon.ErrOnlyAtLogin] where no
	// service can.
	StartAtBoot(context.Context) error
	// Log returns the last lines the service logged, up to n.
	Log(ctx context.Context, since time.Time, n int) []string
	// LogCommand is the command that shows the whole log.
	LogCommand() string
}

// A service is the installed, or to be installed, `todomux serve`.
type service struct {
	serviceManager
	env  Environment
	host *daemon.Host
	cmd  *cobra.Command
	in   *bufio.Reader
}

// newService finds the machine's service manager for a subcommand of
// serve.
func newService(cmd *cobra.Command, env Environment) (*service, error) {
	return findService(cmd.Context(), cmd, env)
}

// findService is [newService] with the context of its own to check in.
func findService(ctx context.Context, cmd *cobra.Command, env Environment) (*service, error) {
	const instead = "run `todomux serve` yourself instead"
	manager, err := userServices(env)
	if errors.Is(err, daemon.ErrUnsupported) {
		return nil, fmt.Errorf("%w; %s", err, instead)
	}
	h := env.Host
	if h.UID == 0 {
		return nil, errors.New("run this as yourself, without sudo: the service runs as the user who installs it, on that user's tasks (to serve root's own, run `todomux serve` instead)")
	}
	if err != nil {
		return nil, err
	}
	s := &service{serviceManager: manager, env: env, host: h, cmd: cmd}
	if env.Stdin != nil {
		s.in = bufio.NewReader(env.Stdin)
	}
	if err := s.Check(ctx); err != nil {
		if errors.Is(err, daemon.ErrUnsupported) {
			return nil, fmt.Errorf("%w; %s", err, instead)
		}
		return nil, err
	}
	return s, nil
}

// userServices is the service manager of env's user on this operating
// system, which may not be there: see its Check. It is the one place that
// chooses.
func userServices(env Environment) (serviceManager, error) {
	system := ""
	if env.Host != nil {
		system = env.Host.OS
	}
	home, _ := env.LookupEnv("HOME")
	switch system {
	case "linux":
		dirs, err := xdgDirs(env.LookupEnv)
		if err != nil {
			return nil, err
		}
		homes := []string{dirs.config}
		if home != "" {
			homes = append(homes, filepath.Join(home, ".config"))
		}
		return daemon.NewSystemd(env.Host, homes...), nil
	case "darwin":
		if home == "" {
			return nil, errors.New("finding your services: $HOME isn't set")
		}
		return daemon.NewLaunchd(env.Host, home), nil
	}
	return nil, fmt.Errorf("%w: so far it knows only systemd, on Linux, and launchd, on macOS", daemon.ErrUnsupported)
}

// printf prints a message on standard output, its commands quoted.
func (s *service) printf(format string, args ...any) {
	fmt.Fprint(s.cmd.OutOrStdout(), quoted(fmt.Sprintf(format, args...)))
}

func newInstallCmd(env Environment) *cobra.Command {
	var listen string
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Set the server up as a service that starts by itself (Linux, macOS)",
		Long: `Set 'todomux serve' up as a service of your own user, which starts by itself
and again after a crash. On Linux it is a systemd service and starts with the
machine. On macOS it is a launchd agent, which starts when you log in and stops
when you log out.

It asks where other machines can reach the server, makes a token if there is
none, starts the service, checks that it answers, and prints the connection
code for your other machines, which is a secret. It serves the same config
file and database as todomux run the same way, --config, --db and environment
variables included.

Run it again to change the address or the database, or after moving todomux:
it keeps the token, and the address unless you give another, so your other
machines stay connected.`,
		Example: `  todomux serve install
  todomux serve install --listen ` + privateListen,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := newService(cmd, env)
			if err != nil {
				return err
			}
			return s.install(cmd.Context(), listen, force)
		},
	}
	cmd.Flags().StringVar(&listen, "listen", "", listenUsage+", instead of asking")
	cmd.Flags().BoolVar(&force, "force", false, "replace a service of the same name that todomux didn't write, without asking")
	return cmd
}

func newServiceCmd(env Environment, use, short, long string, run func(*service, context.Context) error) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, f := range []string{"config", "db"} {
				if cmd.Flags().Changed(f) {
					return fmt.Errorf("`todomux serve %s` takes no --%s: it is about the installed service, which has its own (`todomux serve install` changes them)", use, f)
				}
			}
			s, err := newService(cmd, env)
			if err != nil {
				return err
			}
			return run(s, cmd.Context())
		},
	}
}

func newStatusCmd(env Environment) *cobra.Command {
	return newServiceCmd(env, "status", "Say whether the installed service is running and answering",
		`Say whether the service that 'todomux serve install' set up is running and
answering, where, and whether todomux has been updated since it started.

The exit code is 0 while the service is running, even if it doesn't answer or
refuses the token, and 1 if it isn't running or none is installed.`,
		(*service).status)
}

func newRestartCmd(env Environment) *cobra.Command {
	return newServiceCmd(env, "restart", "Restart the installed service, such as after updating todomux",
		`Restart the service that 'todomux serve install' set up, and wait until it
answers. Do this after updating todomux or editing its config file: the
service never restarts for either by itself.`,
		(*service).restart)
}

func newUninstallCmd(env Environment) *cobra.Command {
	return newServiceCmd(env, "uninstall", "Stop and remove the installed service, keeping your tasks",
		`Stop and remove the service that 'todomux serve install' set up. The database
and the config file, with its token, stay as they are.`,
		(*service).uninstall)
}

func (s *service) install(ctx context.Context, listen string, force bool) error {
	// Everything that can be found wrong is, before anything changes.
	l, err := load(s.env, s.cmd)
	if err != nil {
		return err
	}
	l.used.shared = false // installing sees to that itself
	l.warn(s.cmd.ErrOrStderr())
	if err := sqlite.CheckPath(l.cfg.DB); err != nil {
		return err
	}
	binary, err := s.host.Binary()
	if err != nil {
		return err
	}
	old, err := s.State(ctx)
	if err != nil {
		return err
	}
	if listen != "" {
		if err := checkListen(listen); err != nil {
			return fmt.Errorf("--listen %w", err)
		}
	}
	if _, err := httpserver.LoadCertificate(l.paths.Certificate); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var current string // the address it already has
	if old.Installed {
		if _, addr, err := s.config(old); err == nil {
			current = addr
		}
	}
	refused := refuseEverywhere(current)
	if !s.host.Terminal || s.in == nil {
		if listen == "" && refused != nil {
			return fmt.Errorf("the service's address: %w; give one with --listen", refused)
		}
		var missing []string
		if listen == "" && current == "" {
			missing = append(missing, "--listen with the address to listen on, such as "+privateListen)
		}
		if old.Foreign != "" && !force {
			missing = append(missing, "--force to replace "+old.Foreign+", which todomux didn't write")
		}
		if missing != nil {
			return fmt.Errorf("there is no terminal to ask questions on: give %s", strings.Join(missing, ", and "))
		}
	}
	if old.Foreign != "" && !force {
		yes, err := s.confirm(ctx, fmt.Sprintf("%s is there already, and todomux didn't write it. Replace it?", old.Foreign))
		if err != nil {
			return err
		}
		if !yes {
			return errors.New("nothing was changed")
		}
	}

	addrs, err := s.host.Addrs()
	if err != nil {
		return fmt.Errorf("listing this machine's addresses: %w", err)
	}
	spec, saved, err := s.plan(l, binary)
	if err != nil {
		return err
	}
	token := cmp.Or(saved, l.cfg.Token)
	usable := func(addr string) error {
		return s.checkFree(ctx, addr, old, current, l.paths.Certificate, string(token))
	}
	if listen == "" && s.host.Terminal && s.in != nil {
		if listen, err = s.askListen(ctx, current, addrs, usable); err != nil {
			return err
		}
	} else {
		listen = cmp.Or(listen, current)
		if err := usable(listen); err != nil {
			return err
		}
	}
	spec.Args = append(spec.Args, "--listen", listen)

	if note := publicNote(listen); note != "" {
		fmt.Fprintf(s.cmd.ErrOrStderr(), "Warning: %s is %s.\n\n", listen, note)
	}

	tokenNote := "kept, in"
	switch {
	case saved != "":
		err = makePrivate(l.paths.Config)
	case token != "":
		tokenNote = "saved from " + envName("token") + " to"
		err = setConfigKey(l.paths.Config, "token", string(token))
	default:
		tokenNote = "created, in"
		token = Secret(rand.Text())
		err = setConfigKey(l.paths.Config, "token", string(token))
	}
	if err != nil {
		return err
	}
	if _, err := httpserver.EnsureCertificate(l.paths.Certificate); err != nil {
		return err
	}
	if err := s.Install(ctx, spec); err != nil {
		return err
	}
	s.printf("Service:  %s\nDatabase: %s\nToken:    %s %s\n", old.File, l.cfg.DB, tokenNote, l.paths.Config)

	err = s.StartAtBoot(ctx)
	noBoot, _ := errors.AsType[*daemon.BootError](err)
	atLogin := errors.Is(err, daemon.ErrOnlyAtLogin)
	if err != nil && noBoot == nil && !atLogin {
		return err
	}
	if err := s.start(ctx, listen, l.paths.Certificate, string(token), ""); err != nil {
		if errors.Is(err, todo.ErrRefused) || errors.Is(err, daemon.ErrNotLoaded) {
			return err // it runs, and won't change its mind, or nothing tries
		}
		return fmt.Errorf("%w; it is installed and keeps trying: put that right, or remove it with `todomux serve uninstall`", err)
	}
	switch {
	case atLogin:
		s.printf("\nThe server is running. It starts by itself when you log in to this Mac, and\nstops when you log out.\n")
	case noBoot == nil:
		s.printf("\nThe server is running, and starts by itself with this machine.\n")
	default:
		s.printf("\nThe server is running.\n")
		fmt.Fprint(s.cmd.ErrOrStderr(), quoted(fmt.Sprintf("\nIt will NOT start at boot, and stops when you log out, until you run:\n\n  %s\n\n(Doing that for you failed: %v.)\n", noBoot.Fix, noBoot.Err)))
	}
	if l.cfg.Server != "" {
		s.printf("\ntodomux on this machine doesn't use that database: \"server\" is set to %s.\n", serverDisplay(string(l.cfg.Server)))
	}

	if onlyHere(listen) {
		s.printf("\nOnly this machine can reach it, at %s. To use it from others, run\n`todomux serve install` again and choose another address.\n", listen)
		return nil
	}
	code, err := connectionCode(s.host, listen, l.paths.Certificate, string(token))
	if errors.Is(err, errNoAddress) {
		s.printf("\nThis machine is on no private network now. Once it is, `todomux serve code`\nprints the code that connects your other machines.\n")
		return nil
	}
	if err != nil {
		return err
	}
	s.printf("\nTo connect another machine, open todomux there, press : for the command\n"+
		"palette and choose \"Connect to a server\". Then paste this connection code:\n\n%s\n\n"+
		"Whoever has the code can read and change all your tasks. To see it again, run\n"+
		"`todomux serve code`.\n", code.Encode())
	return nil
}

// plan is the service that serves what l does, but for the address it is to
// listen on, and the token it would find in the config file, if there is
// one. A service has an environment of its own, so what l got from this one
// is given to it in other ways, and the result is checked by reading the
// configuration as the service will.
func (s *service) plan(l *loaded, binary string) (daemon.Spec, Secret, error) {
	none := daemon.Spec{}
	configFile, err := filepath.Abs(l.paths.Config)
	if err != nil {
		return none, "", err
	}
	l.paths.Config = configFile
	if l.cfg.DB, err = s.absoluteDB(l); err != nil {
		return none, "", err
	}
	dirs, err := xdgDirs(s.env.LookupEnv)
	if err != nil {
		return none, "", err
	}
	spec := daemon.Spec{Binary: binary, Args: []string{"serve", "--config", configFile}, DataHome: dirs.data}
	// A database from the file or the default is left to the service to
	// find, so that it goes on following the file.
	if l.origins["db"].overridden() {
		spec.Args = append(spec.Args, "--db", l.cfg.DB)
	}

	theirs, _, err := s.config(daemon.State{Spec: spec})
	if err != nil {
		return none, "", err
	}
	if theirs.cfg.DB != l.cfg.DB {
		return none, "", fmt.Errorf("the service would serve %s, but todomux here uses %s", theirs.cfg.DB, l.cfg.DB)
	}
	token := theirs.cfg.Token
	if l.cfg.Token != "" && token != "" && l.cfg.Token != token {
		return none, "", fmt.Errorf("%s differs from the token in %s, which is the one the service would use: unset one of them", envName("token"), configFile)
	}
	return spec, token, nil
}

// absoluteDB is the path of l's database wherever todomux runs.
func (s *service) absoluteDB(l *loaded) (string, error) {
	if !filepath.IsAbs(l.cfg.DB) && !l.origins["db"].overridden() {
		return "", fmt.Errorf(`"db" in %s is %s, which depends on the directory todomux runs in, so a service can't find it: make it an absolute path`, l.paths.Config, l.cfg.DB)
	}
	return filepath.Abs(l.cfg.DB)
}

// config reads the configuration as the service does, with the address it
// listens on.
func (s *service) config(st daemon.State) (*loaded, string, error) {
	if st.SpecErr != nil {
		return nil, "", fmt.Errorf("%s can't be read (%w): run `todomux serve install` again", st.File, st.SpecErr)
	}
	env := Environment{Args: st.Spec.Args, LookupEnv: func(k string) (string, bool) {
		switch k {
		case "HOME":
			return s.env.LookupEnv(k)
		case "XDG_DATA_HOME":
			return st.Spec.DataHome, st.Spec.DataHome != ""
		}
		return "", false
	}}
	cmd, flags, err := NewRootCmd(env, nil).Find(st.Spec.Args)
	if err == nil {
		err = cmd.ParseFlags(flags)
	}
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", st.File, err)
	}
	l, err := load(env, cmd)
	if err != nil {
		return nil, "", err
	}
	listen, err := cmd.Flags().GetString("listen")
	return l, listen, err
}

// checkFree fails if the service couldn't listen on addr, because
// something else does or the machine doesn't have that address. old is the
// service as it is now, listening on current.
func (s *service) checkFree(ctx context.Context, addr string, old daemon.State, current, certFile, token string) error {
	host, port, _ := strings.CutLast(addr, ":")
	if _, oldPort, _ := strings.CutLast(current, ":"); old.Running && old.Installed && port == oldPort {
		// It would be in its own way on that port, which is free for it:
		// only the address is looked for, among the machine's.
		ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
		if err != nil || ip.IsUnspecified() || ip.IsLoopback() {
			return nil
		}
		addrs, err := s.host.Addrs()
		if err != nil || slices.ContainsFunc(addrs, func(a daemon.Addr) bool { return a.IP.Unmap() == ip.Unmap() }) {
			return nil
		}
		return fmt.Errorf("this machine doesn't have the address %s now: choose another, or connect the network it belongs to", addr)
	}
	ln, err := listen(ctx, addr)
	switch {
	case err == nil:
		return ln.Close()
	case errors.Is(err, syscall.EADDRINUSE):
		// Only one with this machine's certificate can be told.
		if err := answers(ctx, addr, certFile, token, statusTimeout); err == nil || errors.Is(err, todo.ErrRefused) {
			return fmt.Errorf("a `todomux serve` that isn't the service is already running on %s: stop it first, or choose another address", showListen(addr))
		}
		return fmt.Errorf("another program is already using %s: choose another port, or stop it if it is a `todomux serve`", showListen(addr))
	case errors.Is(err, syscall.EADDRNOTAVAIL):
		return fmt.Errorf("this machine doesn't have the address %s now: choose another, or connect the network it belongs to", addr)
	}
	return fmt.Errorf("can't listen on %s: %w", addr, err)
}

// start starts the service anew and waits until it answers, as [answers]
// does. When it doesn't, its latest log lines are printed and the error says
// why.
//
// version is the todomux the service runs now, if an update has just put it
// in this one's place, or "". A server of that version has started, though it
// may speak an API version that this todomux doesn't.
func (s *service) start(ctx context.Context, listen, certFile, token, version string) error {
	began := time.Now()
	err := s.Restart(ctx)
	if err == nil {
		err = answers(ctx, listen, certFile, token, answerTimeout)
	}
	if e, ok := errors.AsType[*httpclient.VersionError](err); ok && version != "" && e.App == version {
		err = nil
	}
	if err == nil || errors.Is(err, todo.ErrRefused) {
		if e := s.Serves(ctx, localAddress(listen)); e != nil {
			err = e // whatever another server says
		}
	}
	if err != nil && ctx.Err() == nil {
		s.printLog(ctx, began, 15)
	}
	return err
}

func (s *service) printLog(ctx context.Context, since time.Time, n int) {
	w := s.cmd.ErrOrStderr()
	lines := s.Log(ctx, since, n)
	if len(lines) == 0 {
		fmt.Fprint(w, quoted(fmt.Sprintf("\nTo see its log: `%s`\n\n", s.LogCommand())))
		return
	}
	fmt.Fprint(w, quoted(fmt.Sprintf("\nFrom its log (`%s` shows it all):\n\n", s.LogCommand())))
	for _, line := range lines {
		fmt.Fprintf(w, "  %s\n", line)
	}
	fmt.Fprintln(w)
}

// answers waits up to timeout for a server on this machine that listens on
// listen, has the certificate in certFile and takes the token. One that is
// just starting may have yet to make the certificate.
func answers(ctx context.Context, listen, certFile, token string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		fingerprint, err := fingerprint(certFile)
		if err == nil {
			var c *httpclient.Client
			c, err = httpclient.Connect(ctx, wire.ConnectionCode{
				Name:        "this machine",
				Addresses:   []string{localAddress(listen)},
				Fingerprint: fingerprint,
				Token:       token,
			}, httpclient.Options{Version: appVersion()})
			if err == nil {
				c.Close()
				return nil
			}
		}
		if errors.Is(err, todo.ErrRefused) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(answerRetry):
		}
	}
}

// installed is the state of a service there must be, and that todomux must
// have written.
func (s *service) installed(ctx context.Context) (daemon.State, error) {
	st, err := s.State(ctx)
	if err != nil {
		return st, err
	}
	if st.Foreign != "" {
		return st, fmt.Errorf("todomux didn't write the service at %s, so it leaves it alone (`todomux serve install` can replace it)", st.Foreign)
	}
	if !st.Installed {
		return st, errors.New("there is no todomux service: `todomux serve install` sets one up")
	}
	return st, nil
}

func (s *service) restart(ctx context.Context) error {
	st, err := s.installed(ctx)
	if err != nil {
		return err
	}
	listen, err := s.reload(ctx, st, "")
	if err != nil {
		return err
	}
	s.printf("Restarted. The server answers at %s.\n", localAddress(listen))
	if !onlyHere(listen) {
		s.printf("To connect another machine, give it the code from `todomux serve code`.\n")
	}
	return nil
}

// reload restarts the installed service st and waits until it answers on
// the address it listens on, which it returns. version is as in
// [service.start].
func (s *service) reload(ctx context.Context, st daemon.State, version string) (string, error) {
	// Better found now than by a server that stops and can't come back.
	l, listen, err := s.config(st)
	if err != nil {
		return "", err
	}
	if err := refuseEverywhere(listen); err != nil {
		return "", fmt.Errorf("the service wasn't restarted, as it couldn't start again: %w", serviceAddressError(err))
	}
	if err := sqlite.CheckPath(l.cfg.DB); err != nil {
		return "", fmt.Errorf("the service wasn't restarted, as it couldn't start again: %w", err)
	}
	l.warn(s.cmd.ErrOrStderr())
	if l.cfg.Token == "" {
		return "", fmt.Errorf("%s has no token any more: run `todomux serve install` to make one", l.paths.Config)
	}
	if _, err := os.Stat(st.Spec.Binary); err != nil {
		return "", fmt.Errorf("the service's todomux is gone: run `todomux serve install` again (%w)", err)
	}
	if err := s.start(ctx, listen, l.paths.Certificate, string(l.cfg.Token), version); err != nil {
		if errors.Is(err, todo.ErrRefused) || errors.Is(err, daemon.ErrNotLoaded) {
			return "", err // it runs, and won't change its mind, or nothing tries
		}
		return "", fmt.Errorf("%w; the service keeps trying", err)
	}
	return listen, nil
}

// serviceAddressError is what to do about err, why the installed service's
// address is refused.
func serviceAddressError(err error) error {
	return fmt.Errorf("the service's address: %w (`todomux serve install` changes it)", err)
}

func (s *service) uninstall(ctx context.Context) error {
	st, err := s.installed(ctx)
	if err != nil {
		return err
	}
	l, _, configErr := s.config(st)
	note, err := s.Remove(ctx)
	if err != nil {
		return err
	}
	s.printf("Stopped and removed the service.\n\n")
	if configErr == nil {
		s.printf("Your tasks are still in %s\nand the token in %s.\n", l.cfg.DB, l.paths.Config)
	} else {
		s.printf("Your database and config file are as they were.\n")
	}
	if note != "" {
		s.printf("%s\n", note)
	}
	return nil
}

func (s *service) status(ctx context.Context) error {
	st, err := s.installed(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(quoting{s.cmd.OutOrStdout()}, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "Installed:\tyes, %s\n", st.File)
	switch {
	case st.AtBoot:
		fmt.Fprintf(tw, "At boot:\tstarts by itself\n")
	case st.AtLogin:
		fmt.Fprintf(tw, "At login:\tstarts by itself, and stops when you log out\n")
	case st.TurnedOff:
		fmt.Fprintf(tw, "At login:\tdoesn't start, as it is turned off in launchd (`todomux serve restart` turns it on)\n")
	default:
		fmt.Fprintf(tw, "At boot:\tdoesn't start until you log in (`todomux serve install` sets that up)\n")
	}
	if st.Running {
		fmt.Fprintf(tw, "Running:\tyes, process %d\n", st.PID)
	} else {
		fmt.Fprintf(tw, "Running:\tno, %s\n", st.Activity)
	}

	l, listen, err := s.config(st)
	if err != nil {
		fmt.Fprintf(tw, "Config:\t%v\n", err)
		if err := tw.Flush(); err != nil || st.Running {
			return err
		}
		return notRunning(false)
	}
	address := showListen(listen)
	if note := publicNote(listen); note != "" {
		address += ", " + note
	}
	refused := refuseEverywhere(listen)
	if refused != nil {
		address = fmt.Sprintf("refused, %v: run `todomux serve install` to change it", refused)
	}
	fmt.Fprintf(tw, "Address:\t%s\n", address)
	if st.Running {
		err := answers(ctx, listen, l.paths.Certificate, string(l.cfg.Token), statusTimeout)
		if err == nil || errors.Is(err, todo.ErrRefused) {
			if e := s.Serves(ctx, localAddress(listen)); e != nil {
				err = e
			}
		}
		switch {
		case err == nil:
			fmt.Fprintf(tw, "Answering:\tyes\n")
		case errors.Is(err, fs.ErrNotExist):
			fmt.Fprintf(tw, "Answering:\tonly to older todomuxes, as it has no certificate to encrypt with yet: run `todomux serve restart`\n")
		case errors.Is(err, todo.ErrRefused):
			fmt.Fprintf(tw, "Answering:\tyes, but not to this todomux (%v): if todomux or its config file changed since it started, run `todomux serve restart`\n", err)
		default:
			fmt.Fprintf(tw, "Answering:\tno, %v\n", err)
		}
	}
	fmt.Fprintf(tw, "Version:\t%s\n", s.versionStatus(ctx, st))
	fmt.Fprintf(tw, "Config:\t%s\n", l.paths.Config)
	badPath := sqlite.CheckPath(l.cfg.DB)
	if badPath != nil {
		fmt.Fprintf(tw, "Database:\trefused, %v\n", badPath)
	} else {
		fmt.Fprintf(tw, "Database:\t%s\n", l.cfg.DB)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	l.warn(s.cmd.ErrOrStderr())
	if st.Running {
		return nil
	}
	s.printLog(ctx, time.Time{}, 5)
	_, gone := os.Stat(st.Spec.Binary)
	return notRunning(refused == nil && badPath == nil && gone == nil)
}

// notRunning is the error of a status that finds the service stopped. ready
// says that nothing the status shows would keep it from starting.
func notRunning(ready bool) error {
	if !ready {
		return errors.New("the service isn't running: put right what is wrong above, then `todomux serve restart` starts it")
	}
	return errors.New("the service isn't running: `todomux serve restart` starts it")
}

// versionStatus compares the running server with the installed todomux.
func (s *service) versionStatus(ctx context.Context, st daemon.State) string {
	if _, err := os.Stat(st.Spec.Binary); err != nil {
		return st.Spec.Binary + " is gone: run `todomux serve install` again"
	}
	if !st.Running {
		return "runs " + st.Spec.Binary
	}
	replaced, err := s.host.Replaced(ctx, st.PID, st.Spec.Binary)
	switch {
	case err != nil:
		return fmt.Sprintf("can't tell (%v)", err)
	case replaced:
		return "older than the installed " + st.Spec.Binary + ": run `todomux serve restart`"
	}
	return "same as the installed " + st.Spec.Binary
}

// askListen asks for the address to listen on. The default is current, if
// the service has one that isn't refused, and otherwise every private
// network. It asks again until usable finds nothing wrong with the answer.
func (s *service) askListen(ctx context.Context, current string, addrs []daemon.Addr, usable func(string) error) (string, error) {
	_, port, _ := net.SplitHostPort(defaultListen)
	if current != "" {
		_, port, _ = net.SplitHostPort(current)
	}
	if err := refuseEverywhere(current); err != nil {
		s.printf("The service's address has to change: %v.\n\n", err)
		current = ""
	}
	choices, def := listenChoices(port, addrs), 0
	if current != "" {
		def = slices.IndexFunc(choices, func(c addrChoice) bool { return c.addr == current })
		if def < 0 {
			def = len(choices)
			choices = append(choices, addrChoice{current, "as now"})
		} else {
			choices[def].label += ", as now"
		}
	}
	s.printf("Where can other machines reach this server?\n\n")
	tw := tabwriter.NewWriter(s.cmd.OutOrStdout(), 0, 0, 3, ' ', 0)
	for i, c := range choices {
		fmt.Fprintf(tw, "  %d\t%s\t%s\n", i+1, c.show(), c.label)
	}
	tw.Flush()
	s.printf("\n")
	for {
		answer, err := s.ask(ctx, fmt.Sprintf("A number, or another host:port [%d]: ", def+1))
		if err != nil {
			return "", err
		}
		if answer == "" {
			answer = strconv.Itoa(def + 1)
		}
		if n, err := strconv.Atoi(answer); err == nil {
			if n < 1 || n > len(choices) {
				s.printf("Choose from 1 to %d.\n", len(choices))
				continue
			}
			answer = choices[n-1].addr
		} else if err := checkListen(answer); err != nil {
			s.printf("%v.\n", err)
			continue
		}
		if err := usable(answer); err != nil {
			if ctx.Err() != nil {
				return "", errors.New("interrupted, so nothing was changed")
			}
			s.printf("%s\n", sentence(err))
			continue
		}
		s.printf("\n")
		return answer, nil
	}
}

func (s *service) confirm(ctx context.Context, question string) (bool, error) {
	answer, err := s.ask(ctx, question+" [y/N] ")
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"), err
}

// ask prints a question and reads the line that answers it.
func (s *service) ask(ctx context.Context, question string) (string, error) {
	s.printf("%s", question)
	type reply struct {
		line string
		err  error
	}
	// A read can't be interrupted, so ctrl+c leaves it behind.
	got := make(chan reply, 1)
	go func() {
		line, err := s.in.ReadString('\n')
		got <- reply{line, err}
	}()
	select {
	case r := <-got:
		if r.err == io.EOF {
			return "", errors.New("no answer, so nothing was changed")
		}
		return strings.TrimSpace(r.line), r.err
	case <-ctx.Done():
		s.printf("\n")
		return "", errors.New("interrupted, so nothing was changed")
	}
}
