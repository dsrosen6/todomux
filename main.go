// Command todomux is a terminal app for keeping tasks in collections and
// laying out live views of them side by side on a canvas.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/widget"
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

// runTUI runs the interactive app.
func runTUI(ctx context.Context, svc todo.Service, opts cli.TUIOptions) error {
	return tui.Run(ctx, svc,
		tui.WithCanvas(opts.Canvas),
		tui.WithKeymap(opts.Config.Bindings),
		tui.WithCanvasOpened(opts.RememberCanvas),
		tui.WithDateFormat(datefmt.Format{
			Order: datefmt.Order(opts.Config.DateFormat),
			Clock: datefmt.Clock(opts.Config.TimeFormat),
		}),
		tui.WithNumberStyle(widget.NumberStyle(opts.Config.NumberStyle)),
		tui.WithQueryOptions(todo.QueryOptions{WeekStart: opts.Config.Weekday()}))
}
