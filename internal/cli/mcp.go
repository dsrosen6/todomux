package cli

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/mcpserver"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
)

func newMCPCmd(env Environment) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Let an AI assistant such as Claude work with your tasks",
		Long: `Let an AI assistant such as Claude read and change your tasks, over the
Model Context Protocol (MCP).

You don't run this yourself: the assistant does, and talks to it on standard
input and output. Run 'todomux mcp setup' for what to tell it. It uses the same
tasks as todomux run the same way: the configured server's, or else the local
database's. A database chosen with --db or the "db" setting must exist already.
While the tasks can't be opened, the assistant is told why, and each time it
asks for something todomux tries again.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			if env.Stdin == nil {
				return errors.New("there is no standard input for an assistant to talk on")
			}
			if env.Host != nil && env.Host.Terminal {
				fmt.Fprintln(cmd.ErrOrStderr(), quoted("This waits for an AI assistant, which starts it by itself: see `todomux mcp setup`. Press ctrl+c to stop."))
			}
			o := &assistantOpener{env: env, cmd: cmd}
			defer func() {
				if cerr := o.close(); err == nil {
					err = cerr
				}
			}()
			return mcpserver.Serve(cmd.Context(), o.open, mcpserver.Options{
				Version: appVersion(),
				Log:     cmd.ErrOrStderr(),
			}, env.Stdin, cmd.OutOrStdout())
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "setup",
		Short: "Print how to connect Claude Desktop or Claude Code",
		Long: `Print how to connect Claude Desktop or Claude Code to your tasks: what to
paste, and where. It changes nothing itself. The assistant gets the same tasks
as this command, with --config, --db and environment variables included.`,
		Example: `  todomux mcp setup
  todomux mcp setup --db ~/work.db`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := loadAndWarn(env, cmd)
			if err != nil {
				return err
			}
			s, err := assistantSetup(env, l)
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), s.text())
			return err
		},
	})
	return cmd
}

// An assistantOpener opens the tasks for an assistant, as [mcpserver.Open]
// says: with the configuration as it is at each try.
type assistantOpener struct {
	env Environment
	cmd *cobra.Command
	// l is the configuration last loaded, or bad why it couldn't be.
	l   *loaded
	bad error
	// tried is set after the first try, and warned once what is ignored of
	// the configuration has been told.
	tried, warned bool
	// conns has the tasks once they are open.
	conns *Connections
}

func (o *assistantOpener) open(ctx context.Context) (mcpserver.Tasks, error) {
	err := o.connect(ctx)
	first := !o.tried
	o.tried = true
	if err != nil {
		// Once the assistant has gone, a try fails for that alone, unless
		// it never got as far as anything that could be stopped.
		if first && (ctx.Err() == nil || o.bad != nil || errors.Is(err, sqlite.ErrNoDatabase)) {
			printError(ctx, o.cmd.ErrOrStderr(), err)
		}
		return mcpserver.Tasks{}, o.explain(err)
	}
	settings := &Settings{l: o.l}
	return mcpserver.Tasks{
		Service: o.conns.service(),
		Query: func() todo.QueryOptions {
			_ = settings.Refresh() // list_settings says what is wrong
			return settings.Config().QueryOptions()
		},
		Settings: assistantSettings{settings},
	}, nil
}

// connect loads the configuration and opens the tasks it chooses.
func (o *assistantOpener) connect(ctx context.Context) error {
	if !o.readOnce() {
		o.l, o.bad = loadForApp(o.env, o.cmd)
	}
	if o.bad != nil {
		return o.bad
	}
	if !o.warned {
		o.l.warn(o.cmd.ErrOrStderr())
		o.warned = true
	}
	conns := o.l.connections(createMissing)
	if err := conns.start(ctx); err != nil {
		return err // and nothing is open
	}
	o.conns = conns
	return nil
}

// readOnce reports whether the configuration was loaded from what can't be
// read again (see the function).
func (o *assistantOpener) readOnce() bool {
	if o.l != nil {
		return readOnce(o.l.paths.Config)
	}
	file, ok := errors.AsType[*fileError](o.bad)
	return ok && readOnce(file.path)
}

// explain words err, from [assistantOpener.connect], for an assistant to
// pass on: the reason, and then what to do about it.
func (o *assistantOpener) explain(err error) error {
	reason := strings.TrimRight(sentence(err), ".") + "."
	say := func(advice string) error { return errors.New(reason + " " + advice) }
	if o.bad != nil {
		if _, ok := errors.AsType[*fileError](err); ok {
			return say("The user has to correct that file.")
		}
		return say("That has to be corrected where the assistant is told how to start todomux.")
	}
	if e, ok := errors.AsType[*ConnectionError](err); ok {
		advice := cmp.Or(e.commandAdvice, e.advice)
		if advice == "" {
			return errors.New(reason) // which says what to do itself
		}
		if from := o.l.origins["server"]; from.overridden() || o.readOnce() {
			return say(advice + " The code comes from the " + describe(from, o.l.paths.Config) + ", so a new one has to go there.")
		}
		app := "todomux"
		if o.cmd.Flags().Changed("config") {
			// The one that the new code is to go in.
			file := o.l.paths.Config
			if abs, err := filepath.Abs(file); err == nil {
				file = abs
			}
			app += " --config " + shellQuote(file)
		}
		return say(advice + " To give todomux a new code or address, the user opens it on this machine with `" + app + "`, which asks for one.")
	}
	if _, ok := errors.AsType[*sqlite.UnknownMigrationError](err); ok {
		return errors.New(reason) // which says what to do itself
	}
	path, from := o.l.cfg.DB, o.l.origins["db"]
	if _, ok := errors.AsType[*sqlite.PathError](err); ok {
		if from.kind == fromDefault {
			return errors.New(reason)
		}
		return say("The path comes from the " + describe(from, o.l.paths.Config) + ", so it has to be changed there.")
	}
	if from.kind == fromDefault {
		return say("todomux keeps the tasks there unless told otherwise. The user should look at what is there, and move it rather than delete it, as it may hold their tasks.")
	}
	where := "the " + describe(from, o.l.paths.Config)
	if errors.Is(err, sqlite.ErrNoDatabase) {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		return say("The path comes from " + where + ". If it is wrong, it has to be corrected there. If it is right, `todomux --db " + shellQuote(path) + "` makes a database there.")
	}
	return say("The path comes from " + where + ": check that it is the right one.")
}

// close closes the tasks, if they were opened.
func (o *assistantOpener) close() error {
	if o.conns == nil {
		return nil
	}
	return o.conns.close()
}

// assistantSettings gives an assistant the Settings menu's settings, as the
// config file has them at each call.
type assistantSettings struct{ s *Settings }

func (a assistantSettings) List() (all []mcpserver.Setting, ignored []string, err error) {
	err = a.s.Refresh()
	problems := a.s.Problems().List
	for _, p := range problems {
		if !p.Warning {
			ignored = append(ignored, p.String())
		}
	}
	for _, in := range a.s.List() {
		st, _ := lookupSetting(in.Key)
		s := mcpserver.Setting{Key: in.Key, Name: in.Label, Value: st.typed(in.Value), SetBy: in.SetBy}
		s.Ignored = slices.ContainsFunc(problems, func(p Problem) bool { return p.key == in.Key })
		for _, v := range in.Values {
			s.Values = append(s.Values, st.typed(v))
		}
		all = append(all, s)
	}
	return all, ignored, err
}

func (a assistantSettings) Set(key, value string) error {
	_, err := a.s.Set(key, value)
	return err
}

// An AssistantSetup says how to connect an AI assistant to the tasks. It
// is what both `todomux mcp setup` and the app show, and never holds a
// secret.
type AssistantSetup struct {
	Intro string
	Parts []SetupPart
}

// A SetupPart is how to connect one assistant.
type SetupPart struct {
	// Name is the assistant's.
	Name string
	// Steps say what to do with Copy, which is to be pasted as it is.
	Steps, Copy string
	// What names Copy, as in "copied the command".
	What string
}

// setupWidth is how wide `todomux mcp setup` prints its sentences. What is
// to be copied is never wrapped.
const setupWidth = 78

func (s AssistantSetup) text() string {
	var b strings.Builder
	fmt.Fprintln(&b, wrapped(s.Intro))
	for _, p := range s.Parts {
		fmt.Fprintf(&b, "\n%s\n\n%s\n\n%s\n", strings.ToUpper(p.Name), wrapped(p.Steps), p.Copy)
	}
	return b.String()
}

// wrapped breaks s into lines at its spaces alone, so that a path stays
// whole.
func wrapped(s string) string {
	var b strings.Builder
	width := 0
	for w := range strings.FieldsSeq(s) {
		n := utf8.RuneCountInString(w)
		switch {
		case width == 0:
		case width+1+n > setupWidth:
			b.WriteByte('\n')
			width = 0
		default:
			b.WriteByte(' ')
			width++
		}
		b.WriteString(w)
		width += n
	}
	return b.String()
}

// assistantSetup returns how to connect an assistant to the tasks l
// chooses.
func assistantSetup(env Environment, l *loaded) (AssistantSetup, error) {
	none := AssistantSetup{}
	if env.Host == nil {
		return none, errors.New("can't tell where the todomux binary is")
	}
	binary, err := env.Host.Binary()
	if err != nil {
		return none, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	start, err := l.assistantCommand(env)
	if err != nil {
		return none, err
	}
	start.Command = binary

	where := "the tasks on this machine, in " + l.cfg.DB
	if code, err := l.cfg.ServerCode(); err == nil {
		where = "the tasks on the server " + code.String()
	}
	config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"todomux": start}}, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return none, err
	}
	return AssistantSetup{
		Intro: "An AI assistant such as Claude can read and change your tasks through todomux. These settings give it " + where + ".",
		Parts: []SetupPart{
			{
				Name: "Claude Desktop",
				Steps: "In Claude Desktop's settings, under Developer, choose Edit Config and paste this into " + desktopConfig(env.Host.OS) +
					`. If the file has an "mcpServers" already, add only the "todomux" part to it. Then quit Claude Desktop and start it again.`,
				Copy: string(config),
				What: "the Claude Desktop settings",
			},
			{
				Name:  "Claude Code",
				Steps: "Run this once in a shell. It adds todomux for all your projects.",
				Copy:  start.claudeCode(),
				What:  "the Claude Code command",
			},
		},
	}, nil
}

// desktopConfig is Claude Desktop's configuration file on an operating
// system, as https://modelcontextprotocol.io/docs/develop/connect-local-servers
// gives it.
func desktopConfig(os string) string {
	const name = "claude_desktop_config.json"
	switch os {
	case "darwin":
		return "~/Library/Application Support/Claude/" + name
	case "windows":
		return `%APPDATA%\Claude\` + name
	}
	return "~/.config/Claude/" + name
}

// A startCommand is how an assistant starts todomux, as Claude Desktop's
// configuration has it.
type startCommand struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
	// Env are the environment variables it needs.
	Env map[string]string `json:"env,omitempty"`
}

// assistantCommand is how to start `todomux mcp` so that it uses what l
// does. An assistant started from a desktop doesn't have the shell's
// environment, nor its directory, so what l got from those goes with the
// command: flags as flags and variables as variables, so that whatever
// beats them here does there too. The result is checked by reading the
// configuration as the assistant's todomux will. Hold l.mu.
func (l *loaded) assistantCommand(env Environment) (startCommand, error) {
	none := startCommand{}
	if o := l.origins["server"]; o.kind == fromEnv && l.cfg.Server != "" {
		return none, fmt.Errorf("the server comes from %s, which an assistant doesn't see and which is secret, so it can't go in these settings: connect to the server in todomux (the command palette's \"Connect to a server\"), which keeps it in the config file, and unset %s", o.name, o.name)
	}
	c := startCommand{Args: []string{"mcp"}, Env: map[string]string{}}
	home, _ := env.LookupEnv("HOME")
	for name, usual := range map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
	} {
		if v, ok := env.LookupEnv(name); ok && v != usual {
			c.Env[name] = v
		}
	}
	// The assistant is to know which settings it can't change.
	for _, key := range menuKeys() {
		if o := l.origins[key]; o.kind == fromEnv {
			c.Env[o.name], _ = env.LookupEnv(o.name)
		}
	}
	configFile, err := filepath.Abs(l.paths.Config)
	if err != nil {
		return none, err
	}
	bare, err := xdgDirs(env.LookupEnv)
	if err != nil {
		return none, err
	}
	if configFile != filepath.Join(bare.config, "todomux", "config.json") {
		c.Args = append(c.Args, "--config", configFile)
	}
	db := l.cfg.DB
	if l.cfg.Server == "" {
		if err := sqlite.CheckPath(db); err != nil {
			return none, err
		}
		origin := l.origins["db"]
		if !filepath.IsAbs(db) && !origin.overridden() {
			return none, fmt.Errorf(`"db" in %s is %s, which depends on the directory todomux runs in, so an assistant's todomux wouldn't find it: make it an absolute path`, l.paths.Config, db)
		}
		if db, err = filepath.Abs(db); err != nil {
			return none, err
		}
		switch origin.kind {
		case fromFlag:
			c.Args = append(c.Args, "--db", db)
		case fromEnv:
			c.Env[origin.name] = db
		}
	}

	theirEnv := Environment{Args: c.Args, LookupEnv: func(k string) (string, bool) {
		if k == "HOME" {
			return env.LookupEnv(k)
		}
		v, ok := c.Env[k]
		return v, ok
	}}
	cmd, flags, err := NewRootCmd(theirEnv, nil).Find(c.Args)
	if err == nil {
		err = cmd.ParseFlags(flags)
	}
	if err != nil {
		return none, err
	}
	theirs, err := load(theirEnv, cmd)
	if err != nil {
		return none, fmt.Errorf("an assistant's todomux couldn't start: %w", err)
	}
	if theirs.cfg.Server != l.cfg.Server || l.cfg.Server == "" && theirs.cfg.DB != db {
		return none, errors.New("an assistant's todomux would use other tasks than this one: start todomux with the config file or database that it should use")
	}
	return c, nil
}

// claudeCode is the shell command that adds c to Claude Code, as
// https://code.claude.com/docs/en/mcp gives it.
func (c startCommand) claudeCode() string {
	words := []string{"claude", "mcp", "add", "--scope", "user"}
	for _, name := range slices.Sorted(maps.Keys(c.Env)) {
		words = append(words, "--env", shellQuote(name+"="+c.Env[name]))
	}
	// An --env takes every word up to the next option, so that comes
	// before the name.
	words = append(words, "--transport", "stdio", "todomux", "--", shellQuote(c.Command))
	for _, a := range c.Args {
		words = append(words, shellQuote(a))
	}
	return strings.Join(words, " ")
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellQuote quotes s for a POSIX shell, if it needs it.
func shellQuote(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
