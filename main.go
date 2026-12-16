// Command todomux is a terminal app for keeping tasks in collections and
// laying out live views of them side by side on a canvas.
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/todo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	env := cli.Environment{
		Args:      os.Args[1:],
		LookupEnv: os.LookupEnv,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
	}
	code := cli.Execute(ctx, env, runTUI)
	stop()
	os.Exit(code)
}

// runTUI is a stand-in until the TUI exists.
func runTUI(context.Context, todo.Service) error {
	return errors.New("the TUI isn't built yet; use todomux add")
}
