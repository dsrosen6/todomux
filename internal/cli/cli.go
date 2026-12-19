// Package cli is todomux's command line and its composition root: it loads
// the configuration, connects to the server or opens the store, builds the
// service and hands it to the TUI or a subcommand. It is the only package that imports cobra and
// viper.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// version is set at build time with
// -ldflags "-X github.com/dsrosen6/todomux/internal/cli.version=…".
var version = "dev"

// Environment is what the command line receives from the process. Tests
// supply their own.
type Environment struct {
	Args      []string
	LookupEnv func(key string) (string, bool)
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	// Host is the machine, for the commands that install a service. They
	// refuse to work without one, so that no test reaches the real one
	// by forgetting it.
	Host *daemon.Host
}

// A TUIRunner runs the interactive app over svc until the user quits.
// cfg in opts carries the client settings, such as the date format.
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
}

// Execute runs the command line and returns the process exit code. An
// error is printed once to env.Stderr.
func Execute(ctx context.Context, env Environment, runTUI TUIRunner) int {
	if err := NewRootCmd(env, runTUI).ExecuteContext(ctx); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return 1
	}
	return 0
}

// NewRootCmd builds the todomux command tree.
func NewRootCmd(env Environment, runTUI TUIRunner) *cobra.Command {
	root := &cobra.Command{
		Use:           "todomux",
		Short:         "Tasks in collections you design, shown as live views on a canvas",
		Version:       version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withService(cmd, env, func(svc todo.Service, l *loaded) error {
				opts := TUIOptions{
					Config:   l.cfg,
					Settings: &Settings{l: l},
					RememberCanvas: func(name string) error {
						return updateState(l.paths.State, func(s *state) { s.LastCanvas = name })
					},
				}
				if cmd.Flags().Changed("canvas") {
					name, _ := cmd.Flags().GetString("canvas")
					c, err := findCanvas(cmd.Context(), svc, name)
					if err != nil {
						return err
					}
					opts.Canvas = c.Name
				} else {
					opts.Canvas = readState(l.paths.State).LastCanvas
				}
				return runTUI(cmd.Context(), svc, opts)
			})
		},
	}
	root.Flags().String("canvas", "", "open the canvas with this name (default: the last one used)")
	root.PersistentFlags().String("config", "", "config file (default $XDG_CONFIG_HOME/todomux/config.json)")
	root.PersistentFlags().String("db", "", "local database file to use, even if a server is configured (default $XDG_DATA_HOME/todomux/todomux.db)")
	root.PersistentFlags().String("server", "", "todomux server to use instead of a local database, such as http://nas:8636")

	root.AddCommand(newAddCmd(env), newConfigCmd(env), newServeCmd(env))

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

// withService loads the configuration and calls fn with it and the service
// it chooses: the server's if one is set, and otherwise one over the local
// database. It never falls back from one to the other.
func withService(cmd *cobra.Command, env Environment, fn func(todo.Service, *loaded) error) error {
	l, err := load(env, cmd)
	if err != nil {
		return err
	}
	with := withDatabase
	if l.cfg.Server != "" {
		with = withServer
	}
	return with(cmd, l, func(svc todo.Service) error { return fn(svc, l) })
}

// withServer connects to the server and calls fn with it.
func withServer(cmd *cobra.Command, l *loaded, fn func(todo.Service) error) error {
	if l.cfg.Token == "" {
		return fmt.Errorf(`the todomux server at %s needs its token: set "token" in %s, or %s`,
			l.cfg.Server, l.paths.Config, envName("token"))
	}
	c, err := httpclient.Connect(cmd.Context(), l.cfg.Server, httpclient.Options{
		Token:   string(l.cfg.Token),
		Version: version,
	})
	if errors.Is(err, wire.ErrUnauthorized) {
		return fmt.Errorf("%w from %s: use the same one as the server", err, describe(l.origins["token"], l.paths.Config))
	}
	if err != nil {
		return err
	}
	defer c.Close()
	return fn(c)
}

// withDatabase opens the local database and calls fn with a service over
// it, closing the database afterwards.
func withDatabase(cmd *cobra.Command, l *loaded, fn func(todo.Service) error) (err error) {
	store, err := sqlite.Open(cmd.Context(), l.cfg.DB)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := store.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("closing database: %w", cerr)
		}
	}()
	svc := local.New(store)
	defer svc.Close() // before the store closes: deferred calls run last-in first-out
	return fn(svc)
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
		names[i] = c.Name
	}
	if len(names) == 0 {
		return todo.Canvas{}, fmt.Errorf("no canvas named %q: there are no canvases yet (run todomux to create one)", name)
	}
	return todo.Canvas{}, fmt.Errorf("no canvas named %q (canvases: %s)", name, strings.Join(names, ", "))
}
