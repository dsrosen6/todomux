// Package cli is todomux's command line and its composition root: it loads
// the configuration, opens the store, builds the service and hands it to
// the TUI or a subcommand. It is the only package that imports cobra and
// viper.
package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
)

// version is set at build time with
// -ldflags "-X github.com/dsrosen6/todomux/internal/cli.version=…".
var version = "dev"

// Environment is what the command line receives from the process. Tests
// supply their own.
type Environment struct {
	Args      []string
	LookupEnv func(key string) (string, bool)
	Stdout    io.Writer
	Stderr    io.Writer
}

// A TUIRunner runs the interactive app over svc until the user quits.
type TUIRunner func(ctx context.Context, svc todo.Service) error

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
			return withService(cmd, env, func(svc todo.Service) error {
				return runTUI(cmd.Context(), svc)
			})
		},
	}
	root.PersistentFlags().String("config", "", "config file (default $XDG_CONFIG_HOME/todomux/config.json)")
	root.PersistentFlags().String("db", "", "database file (default $XDG_DATA_HOME/todomux/todomux.db)")

	root.AddCommand(newAddCmd(env), newConfigCmd(env))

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

// withService loads the configuration, opens the database and calls fn with
// a service over it, closing the database afterwards.
func withService(cmd *cobra.Command, env Environment, fn func(todo.Service) error) (err error) {
	cfg, _, err := loadConfig(env, cmd)
	if err != nil {
		return err
	}
	store, err := sqlite.Open(cmd.Context(), cfg.DB)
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
