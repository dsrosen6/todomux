// Command todomux is a terminal app for keeping tasks in collections and
// laying out live views of them side by side on a canvas.
package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/dsrosen6/todomux/internal/browser"
	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	env := cli.Environment{
		Args:      os.Args[1:],
		LookupEnv: os.LookupEnv,
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		Terminal:  func() *cli.Terminal { return cli.TerminalOf(os.Stdout, os.Environ()) },
		Host:      daemon.ThisMachine(),
		Releases:  cli.Releases,

		StdinTerminal: term.IsTerminal(os.Stdin.Fd()),
	}
	code := cli.Execute(ctx, env, runTUI)
	stop()
	os.Exit(code)
}

// runTUI runs the interactive app.
func runTUI(ctx context.Context, svc todo.Service, opts cli.TUIOptions) error {
	tuiOpts := append(clientOptions(opts.Config),
		tui.WithCanvas(opts.Canvas),
		tui.WithCanvasOpened(opts.RememberCanvas),
		tui.WithLinkOpener(browser.Opener(runtime.GOOS, os.LookupEnv, exec.LookPath)))
	if opts.Connections != nil {
		tuiOpts = append(tuiOpts, tui.WithConnections(connections{opts.Connections}), tui.WithProblem(opts.Problem))
	}
	if opts.Assistant != nil {
		tuiOpts = append(tuiOpts, tui.WithAssistant(func() (tui.AssistantSetup, error) {
			s, err := opts.Assistant()
			out := tui.AssistantSetup{Intro: s.Intro}
			for _, p := range s.Parts {
				out.Parts = append(out.Parts, tui.SetupPart(p))
			}
			return out, err
		}))
	}
	if opts.About != nil {
		tuiOpts = append(tuiOpts, tui.WithAbout(func() tui.About { return tui.About(opts.About()) }))
	}
	if opts.Backup != nil {
		tuiOpts = append(tuiOpts, tui.WithBackup(opts.Backup))
	}
	if opts.Settings != nil {
		tuiOpts = append(tuiOpts, tui.WithSettings(settings{opts.Settings}))
	}
	if opts.Update != nil {
		tuiOpts = append(tuiOpts, tui.WithUpdater(updater{opts.Update}))
	}
	return tui.Run(ctx, svc, tuiOpts...)
}

// clientOptions are the app options for the client settings, which can
// change while the app runs: in the Settings menu or in the config file.
func clientOptions(cfg cli.Config) []tui.Option {
	return []tui.Option{
		tui.WithKeymap(cfg.Bindings),
		tui.WithDateFormat(cfg.Dates()),
		tui.WithNumberStyle(todo.NumberStyle(cfg.NumberStyle)),
		tui.WithQueryOptions(cfg.QueryOptions()),
		tui.WithVimModes(cfg.VimModes),
		tui.WithMouse(cfg.Mouse),
		tui.WithTheme(cfg.Theme()),
		tui.WithDimUnfocused(cfg.DimUnfocused),
		tui.WithScrollbarSize(tui.ScrollbarSize(cfg.ScrollbarSize)),
		tui.WithScrollIndicator(tui.ScrollIndicator(cfg.ScrollIndicator)),
		tui.WithColumnMarkers(cfg.ColumnMarkers),
		tui.WithTableDividers(widget.Dividers(cfg.TableDividers)),
		tui.WithTableLines(widget.Lines(cfg.TableLines)),
		tui.WithDoneLinger(time.Duration(cfg.DoneLinger) * time.Second),
		tui.WithTaskPageSize(tui.TaskPageSize(cfg.TaskPageSize)),
		tui.WithBrowserSize(tui.BrowserSize(cfg.BrowserSize)),
		tui.WithUpdates(tui.Updates(cfg.Updates)),
	}
}

// connections gives the app the command line's way to change where the
// tasks come from.
type connections struct {
	*cli.Connections
}

func (c connections) Current() tui.Source { return tui.Source(c.Connections.Current()) }

// updater gives the app the command line's way to update todomux.
type updater struct {
	u *cli.Updater
}

func (u updater) Check(ctx context.Context, downloading func(version string)) (tui.UpdateCheck, error) {
	c, err := u.u.Check(ctx, downloading)
	return tui.UpdateCheck(c), err
}

func (u updater) Look(ctx context.Context, auto bool) tui.UpdateNews {
	return tui.UpdateNews(u.u.Look(ctx, auto))
}

func (u updater) Follow(ctx context.Context, auto bool) tui.UpdateNews {
	return tui.UpdateNews(u.u.Follow(ctx, auto))
}

func (u updater) Install(ctx context.Context, version string) (tui.UpdateResult, error) {
	r, err := u.u.Install(ctx, version)
	return tui.UpdateResult(r), err
}

// settings gives the app's Settings menu the command line's settings.
type settings struct {
	s *cli.Settings
}

func (s settings) List() []tui.Setting {
	infos := s.s.List()
	themes := map[string]tui.ThemeKind{"dark_theme": tui.DarkThemes, "light_theme": tui.LightThemes}
	out := make([]tui.Setting, len(infos))
	for i, in := range infos {
		out[i] = tui.Setting{Key: in.Key, Label: in.Label, Themes: themes[in.Key], Value: in.Value, Values: in.Values, SetBy: in.SetBy}
	}
	return out
}

func (s settings) Options() []tui.Option { return clientOptions(s.s.Config()) }

func (s settings) Set(key, value string) error {
	_, err := s.s.Set(key, value)
	return err
}

func (s settings) Problems() tui.ConfigProblems {
	p := s.s.Problems()
	out := tui.ConfigProblems{File: p.File, Path: p.Path}
	for _, c := range p.List {
		out.List = append(out.List, tui.ConfigProblem{Name: c.Name, Wrong: c.Wrong, Allowed: c.Allowed, Using: c.Using, Line: c.Line, Variable: c.Variable, Warning: c.Warning})
	}
	return out
}

func (s settings) RemoveLines(lines []string) error { return s.s.RemoveLines(lines) }

func (s settings) Changed(ctx context.Context) error { return s.s.Changed(ctx) }
