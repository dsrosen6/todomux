// Package cli is todomux's command line and its composition root: it loads
// the configuration, connects to the server or opens the store, builds the
// service and hands it to the TUI or a subcommand. It is the only package that imports cobra and
// viper.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/widget"
	"github.com/dsrosen6/todomux/internal/wire"
)

// version, when a build sets it with
// -ldflags "-X github.com/dsrosen6/todomux/internal/cli.version=…",
// overrides the version Go records in the build info.
var version string

// appVersion is the version todomux reports: see [versionFrom].
func appVersion() string {
	info, ok := debug.ReadBuildInfo()
	return versionFrom(version, info, ok)
}

// pseudoVersion matches the end of a Go pseudo-version, which Go records
// for a build from a commit no tag names: "-<14-digit time>-<12-hex commit>",
// or ".<time>-<commit>" after a tag, maybe with "+dirty" for local changes.
var pseudoVersion = regexp.MustCompile(`[-.][0-9]{14}-[0-9a-f]{12}(\+[0-9A-Za-z.-]+)?$`)

// versionFrom is the version a build reports: override if the build set
// one, else the module version in info (as `go install …@v0.1.0` records
// it), else "dev". A build from no tag is "dev" too: one without version
// control says "(devel)", and one from a commit gets a pseudo-version. So
// is one with local changes, "+dirty" even at a tag, which no release is.
func versionFrom(override string, info *debug.BuildInfo, ok bool) string {
	if override != "" {
		return override
	}
	if !ok || info == nil {
		return "dev"
	}
	v := info.Main.Version
	if v == "" || v == "(devel)" || pseudoVersion.MatchString(v) || strings.HasSuffix(v, "+dirty") {
		return "dev"
	}
	return v
}

// Environment is what the command line receives from the process. Tests
// supply their own.
type Environment struct {
	Args      []string
	LookupEnv func(key string) (string, bool)
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	// StdinTerminal says that Stdin is a terminal, and not a pipe or a file.
	StdinTerminal bool
	// Terminal describes the terminal that Stdout is, or is nil (as its
	// result may be) when Stdout isn't one, but a pipe or a file.
	Terminal func() *Terminal
	// Host is the machine, for the commands that install a service. They
	// refuse to work without one, so that no test reaches the real one
	// by forgetting it.
	Host *daemon.Host
	// Releases is the address todomux's releases are at, laid out as
	// [Releases] is. Without it todomux can't update itself, so that no
	// test reaches GitHub by forgetting it.
	Releases string
}

// A TUIRunner runs the interactive app over svc until the user quits.
// cfg in opts carries the client settings, such as the date format. svc is
// nil when opts has a Problem.
type TUIRunner func(ctx context.Context, svc todo.Service, opts TUIOptions) error

// TUIOptions are what the command line tells the interactive app.
type TUIOptions struct {
	// Canvas is the name of the canvas to open: the one --canvas names,
	// or else the last one used. Empty, or a name no canvas has, opens
	// the first canvas.
	Canvas string
	// RememberCanvas records name in the state file as the last-used
	// canvas, for the next launch.
	RememberCanvas func(name string) error
	// Config is the loaded configuration, for client settings.
	Config Config
	// Settings lists and changes client settings, for the Settings menu.
	Settings *Settings
	// Connections says where the tasks come from, and changes that. It
	// closes each service in its time, svc too.
	Connections *Connections
	// Assistant says how to connect an AI assistant to the tasks the app
	// shows now, or why that can't be told.
	Assistant func() (AssistantSetup, error)
	// About says which todomux this is, and where its settings and the
	// tasks the app shows now are.
	About func() About
	// Backup copies the local database to a dated file beside it, and
	// returns that file's path.
	Backup func(ctx context.Context) (string, error)
	// Update updates todomux on this machine, or is nil when it can't
	// here.
	Update *Updater
	// Problem is why the configured server can't be used, for the app to
	// ask what to do instead. If it isn't settled, the app returns it.
	Problem error
}

// Execute runs the command line and returns the process exit code. An
// error is printed once to env.Stderr, and below it what to do about a
// server that can't be used, unless ctx being done is what stopped it.
func Execute(ctx context.Context, env Environment, runTUI TUIRunner) int {
	if err := NewRootCmd(env, runTUI).ExecuteContext(ctx); err != nil {
		printError(ctx, env.Stderr, err)
		return 1
	}
	return 0
}

// printError prints err, and below it the advice it comes with, unless ctx
// being done is what stopped the command.
func printError(ctx context.Context, w io.Writer, err error) {
	fmt.Fprintln(w, quoted(err.Error()))
	if e, ok := errors.AsType[*ConnectionError](err); ok && e.commandAdvice != "" && ctx.Err() == nil {
		fmt.Fprintln(w, quoted(e.commandAdvice))
	}
}

// quoted is a message as the command line prints it: each command marked
// in it with backticks between single quotes, so that what is between
// them can be copied and run. Help text is the command line's alone, and
// is written with the quotes.
func quoted(s string) string {
	return widget.Commands(s, func(c string) string { return "'" + c + "'" })
}

// quoting writes to w what it is given [quoted], a command at a time: each
// write must hold its commands whole, as a tabwriter's cells do.
type quoting struct{ w io.Writer }

func (q quoting) Write(p []byte) (int, error) {
	if _, err := io.WriteString(q.w, quoted(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// NewRootCmd builds the todomux command tree.
func NewRootCmd(env Environment, runTUI TUIRunner) *cobra.Command {
	root := &cobra.Command{
		Use:           "todomux",
		Short:         "Tasks in collections you design, shown as live views on a canvas",
		Version:       appVersion(),
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runApp(cmd, env, runTUI)
		},
	}
	root.Flags().String("canvas", "", "open the canvas with this name (default: the last one used)")
	err := root.RegisterFlagCompletionFunc("canvas", func(cmd *cobra.Command, _ []string, typed string) ([]string, cobra.ShellCompDirective) {
		return completionsInOrder(cmd, env, typed, canvasNames)
	})
	if err != nil {
		panic(err) // root has no such flag
	}
	root.PersistentFlags().String("config", "", "config file (default $XDG_CONFIG_HOME/todomux/config.json)")
	root.PersistentFlags().String("db", "", "local database file to use, even if a server is configured; only the app and serve create a missing one (default $XDG_DATA_HOME/todomux/todomux.db)")

	root.AddCommand(newAddCmd(env), newShowCmd(env), newBackupCmd(env), newConfigCmd(env), newServeCmd(env), newMCPCmd(env), newUpdateCmd(env), newVersionCmd(), newCompletionCmd())

	// Cobra falls back to os.Args when args are nil.
	args := env.Args
	if args == nil {
		args = []string{}
	}
	root.SetArgs(args)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	return root
}

// newVersionCmd prints what --version does, or with --json the API version
// too. An older todomux asks a downloaded one for that before it installs it
// ([Updater.speaks]), so --json is a contract with the ones already out there:
// it must go on working, and printing a [wire.Version].
func newVersionCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print todomux's version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(wire.Version{API: wire.APIVersion, App: cmd.Root().Version})
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "todomux version %s\n", cmd.Root().Version)
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print it as JSON, with the version of the API that a client and its server must both speak")
	return cmd
}

// showHelp is the RunE of a command that only holds others. With one, and
// with [cobra.NoArgs], a subcommand it doesn't have is an error; without,
// Cobra prints the help for that too, and succeeds.
func showHelp(cmd *cobra.Command, _ []string) error { return cmd.Help() }

// runApp opens the interactive app on the tasks the configuration chooses.
// When that is a server that can't be used, the app asks what to do, if
// there is someone to ask. It never falls back to the local database.
func runApp(cmd *cobra.Command, env Environment, runTUI TUIRunner) (err error) {
	ctx := cmd.Context()
	l, err := loadForApp(env, cmd)
	if err != nil {
		return err
	}
	canAsk := env.Host != nil && env.Host.Terminal
	if l.badServer != nil && (!canAsk || l.origins["db"].kind == fromFlag) {
		return l.badServer
	}
	conns := &Connections{l: l}
	defer func() {
		if cerr := conns.close(); err == nil {
			err = cerr
		}
	}()
	opts := TUIOptions{
		Canvas:      readState(l.paths.State).LastCanvas,
		Config:      l.cfg,
		Settings:    &Settings{l: l},
		Connections: conns,
		Assistant:   func() (AssistantSetup, error) { return assistantSetup(env, l) },
		About:       conns.about,
		Backup:      func(ctx context.Context) (string, error) { return conns.backup(ctx, "", false) },
		RememberCanvas: func(name string) error {
			return updateState(l.paths.State, func(s *state) { s.LastCanvas = name })
		},
	}
	// What restarting the service prints would draw over the app: its
	// errors say what the app needs to.
	if u, err := NewUpdater(env, io.Discard, io.Discard); err == nil {
		defer u.Close()
		u.server = func(context.Context) wire.Version { return conns.server() }
		u.client = conns.client
		u.state = l.paths.State
		opts.Update = u
	}
	if err := conns.start(ctx); err != nil {
		_, aboutServer := errors.AsType[*ConnectionError](err)
		if !aboutServer || !canAsk || ctx.Err() != nil {
			return err
		}
		opts.Problem = err
	}
	svc := conns.service()
	if cmd.Flags().Changed("canvas") {
		opts.Canvas, _ = cmd.Flags().GetString("canvas")
		if svc != nil {
			c, err := findCanvas(ctx, svc, opts.Canvas)
			if err != nil {
				return err
			}
			opts.Canvas = c.Name
		}
	}
	return runTUI(ctx, svc, opts)
}

// withService loads the configuration and calls fn with it and the service
// it chooses: the server's if one is set, and otherwise one over the local
// database. It never falls back from one to the other.
//
// atDefault is what to do when there is no database at the default path. At
// a path the user chose, which may be mistyped, that is always an error:
// only the app and `todomux serve` make a database there.
func withService(cmd *cobra.Command, env Environment, atDefault whenMissing, fn func(todo.Service, *loaded) error) error {
	l, err := loadAndWarn(env, cmd)
	if err != nil {
		return err
	}
	return l.withService(cmd.Context(), atDefault, fn)
}

// withService is the function of the same name once the configuration is
// loaded.
func (l *loaded) withService(ctx context.Context, atDefault whenMissing, fn func(todo.Service, *loaded) error) (err error) {
	conns := l.connections(atDefault)
	defer func() {
		if cerr := conns.close(); err == nil {
			err = cerr
		}
	}()
	if err := conns.start(ctx); err != nil {
		return err
	}
	return fn(conns.service(), l)
}

// connections are the ones [withService] opens the tasks with.
func (l *loaded) connections(atDefault whenMissing) *Connections {
	if l.origins["db"].kind != fromDefault {
		return &Connections{l: l, missing: refuseMissing}
	}
	return &Connections{l: l, missing: atDefault}
}

// findCanvas returns the canvas called name, ignoring case. An unknown
// name is an error listing the canvases there are.
func findCanvas(ctx context.Context, svc todo.Service, name string) (todo.Canvas, error) {
	canvases, err := svc.ListCanvases(ctx)
	if err != nil {
		return todo.Canvas{}, err
	}
	names := make([]string, len(canvases))
	for i, c := range canvases {
		if strings.EqualFold(c.Name, strings.TrimSpace(name)) {
			return c, nil
		}
		names[i] = oneLine(c.Name)
	}
	if len(names) == 0 {
		return todo.Canvas{}, fmt.Errorf("no canvas named %q: there are no canvases yet (run `todomux` to create one)", name)
	}
	return todo.Canvas{}, fmt.Errorf("no canvas named %q; canvases: %s", name, strings.Join(names, ", "))
}
