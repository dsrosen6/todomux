package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/wire"
)

const envPrefix = "TODOMUX_"

// keyDelimiter separates nested config keys in viper. It isn't viper's
// default "." because action names in `keys` contain dots ("task.add").
const keyDelimiter = "::"

// Config is the effective configuration after merging, highest first:
// flags, TODOMUX_ environment variables, the config file, defaults.
type Config struct {
	// DB is the local database file. It is the only setting the service
	// owns, and is unused while there is a Server, except by `todomux
	// serve`.
	DB string `mapstructure:"db"`
	// Server is the connection code of the todomux server to use instead
	// of DB: see [Config.ServerCode]. Empty for the local database.
	Server Secret `mapstructure:"server"`
	// Token is what `todomux serve` on this machine wants from its
	// clients. It has nothing to do with Server, whose code holds that
	// server's own. Empty when none is set.
	Token Secret `mapstructure:"token"`
	// WeekStart is the first day of the week for relative dates such as
	// "this week": monday or sunday. See [Config.Weekday].
	WeekStart string `mapstructure:"week_start"`
	// DateFormat is how dates are shown and typed: iso, us or eu.
	DateFormat string `mapstructure:"date_format"`
	// TimeFormat is how times of day are shown and typed: 24h or 12h.
	TimeFormat string `mapstructure:"time_format"`
	// NumberStyle is how Number widgets draw their number when their
	// view doesn't say: in solid or thin big digits, or as plain text.
	NumberStyle string `mapstructure:"number_style"`
	// Keymap names the keymap preset, e.g. "standard".
	Keymap string `mapstructure:"keymap"`
	// Keys overrides the preset's bindings: action name → key sequences.
	Keys map[string][]string `mapstructure:"keys"`
	// VimModes gives text fields Vim's insert, normal and visual modes, in
	// the vim keymap only.
	VimModes bool `mapstructure:"vim_modes"`
	// Mouse turns mouse support on. Off leaves the mouse to the terminal,
	// for its own text selection.
	Mouse bool `mapstructure:"mouse"`
	// PaintBackground gives the terminal the theme's background while the
	// app runs.
	PaintBackground bool `mapstructure:"paint_background"`
	// DimUnfocused dims the content of every widget but the focused one.
	DimUnfocused bool `mapstructure:"dim_unfocused"`
	// ScrollbarSize is how thick every scrollbar's thumb is: thin or
	// large.
	ScrollbarSize string `mapstructure:"scrollbar_size"`
	// ScrollIndicator is what shows that a list is longer than its space:
	// both (the scrollbar and the position), scrollbar or position.
	ScrollIndicator string `mapstructure:"scroll_indicator"`
	// ColumnMarkers shows ‹N and N› at the ends of a Table's header,
	// counting the columns scrolled out of view on each side.
	ColumnMarkers bool `mapstructure:"column_markers"`
	// TableDividers is how a Table divides its cells: full, header, grid,
	// underline or stripes.
	TableDividers string `mapstructure:"table_dividers"`
	// TableLines is what a Table draws its lines with: fitted, or plain for
	// terminals that can't draw those.
	TableLines string `mapstructure:"table_lines"`
	// DoneLinger is how many seconds a task whose check was just toggled
	// stays on screen after its view's filter drops it: 0 drops it at
	// once.
	DoneLinger int `mapstructure:"done_linger"`
	// TaskPageSize is the size the task page opens at: centered,
	// side (a panel docked right) or full (screen).
	TaskPageSize string `mapstructure:"task_page_size"`
	// BrowserSize is the size the collection browser opens at: large or
	// full (screen).
	BrowserSize string `mapstructure:"browser_size"`
	// Updates is what the app does about new releases by itself: nothing
	// (manual), say that there is one (notify), or install it (auto).
	Updates string `mapstructure:"updates"`

	// ThemeMode is which theme colors the app: auto, dark, light or
	// terminal. DarkTheme and LightTheme name the two, and Colors are the
	// user's own colors on top: name → color. See [Config.Theme].
	ThemeMode  string            `mapstructure:"theme"`
	DarkTheme  string            `mapstructure:"dark_theme"`
	LightTheme string            `mapstructure:"light_theme"`
	Colors     map[string]string `mapstructure:"colors"`

	// Bindings is the active keymap: the preset with Keys applied.
	Bindings keymap.Keymap `mapstructure:"-"`
}

// A Secret is a setting that is never printed: formatting one gives
// whether it is set. Convert it to a string to use it.
type Secret string

func (s Secret) String() string {
	if s == "" {
		return "not set"
	}
	return "set, not shown"
}

// GoString is String, for %#v.
func (s Secret) GoString() string { return s.String() }

// ServerCode is what Server says. It is an error if there is no server.
func (c Config) ServerCode() (wire.ConnectionCode, error) {
	return wire.ParseConnectionCode(string(c.Server))
}

// Weekday returns WeekStart as a [time.Weekday].
func (c Config) Weekday() time.Weekday {
	if c.WeekStart == "sunday" {
		return time.Sunday
	}
	return time.Monday
}

// QueryOptions are what this client sends the service with each call that
// reads dates: its week start and this machine's time zone.
func (c Config) QueryOptions() todo.QueryOptions {
	return todo.QueryOptions{WeekStart: c.Weekday(), Zone: time.Local}
}

// Dates is how DateFormat and TimeFormat show and read dates.
func (c Config) Dates() datefmt.Format {
	return datefmt.Format{Order: datefmt.Order(c.DateFormat), Clock: datefmt.Clock(c.TimeFormat)}
}

// Theme is what the settings say about colors.
func (c Config) Theme() theme.Choice {
	return theme.Choice{Mode: theme.Mode(c.ThemeMode), Dark: c.DarkTheme, Light: c.LightTheme, Colors: c.Colors, Paint: c.PaintBackground}
}

// Paths are the files todomux reads and writes.
type Paths struct {
	Config string
	DB     string
	State  string
	// Certificate is `todomux serve`'s own key and certificate.
	Certificate string
}

// A setting is one key the config accepts. Adding a key means adding an
// entry here and a field to Config.
type setting struct {
	key string
	// label is the setting's name in the Settings menu, such as "Week
	// starts on" for week_start: see [setting.named]. Every setting the
	// menu shows has one.
	label string
	// def is the default value; nil means loadConfig sets one itself.
	def any
	// flag is the command-line flag that sets the key, if any.
	flag string
	// noEnv is set for a key no environment variable sets: one that
	// isn't a single value.
	noEnv bool
	// want describes the allowed values, for messages.
	want  string
	valid func(v any) bool
	// problem says what is wrong with a value that isn't valid, in place
	// of printing it and want.
	problem func(v any) string
	// values are the allowed values, in the order the Settings menu
	// cycles through them; nil for a setting the menu can't cycle.
	values []string
	// boolean is set for a true/false setting, and integer for a whole
	// number.
	boolean, integer bool
	// secret is set for a value that is never printed, in an error or by
	// `config show`: see [Secret]. Its problem mustn't repeat it either.
	// secretIs says what kind of thing it is, such as "a token".
	secret   bool
	secretIs string
	// display is what `config show` prints in place of a secret that is
	// set, if there is more to say than that it is.
	display func(v string) string
}

// settings lists every key, in the order `config show` prints them.
var settings = []setting{
	{key: "db", label: "Database", flag: "db", want: "a file path", valid: isNonEmptyString},
	{key: "server", label: "Server", def: "", secret: true, secretIs: "a connection code", valid: func(v any) bool { return serverProblem(v) == "" }, problem: serverProblem, display: serverDisplay},
	{key: "token", label: "Server token", def: "", secret: true, secretIs: "a token", want: "a string of printable ASCII characters with no spaces", valid: isToken},
	oneOf("week_start", "monday", "sunday").named("Week starts on"),
	oneOf("keymap", keymap.Presets()...).named("Keymap"),
	{key: "keys", label: "Key bindings", def: map[string]any{}, noEnv: true, want: `action names with lists of keys, such as {"task.add": ["a", "n"]}`, valid: isObject},
	boolean("vim_modes", true).named("Vim modes in text fields"),
	boolean("mouse", true).named("Mouse"),
	oneOf("date_format", "iso", "us", "eu").named("Date format"),
	oneOf("time_format", "24h", "12h").named("Time format"),
	oneOf("theme", theme.Modes()...).named("Theme"),
	oneOf("dark_theme", theme.DarkNames()...).named("Dark theme"),
	oneOf("light_theme", theme.LightNames()...).named("Light theme"),
	{key: "colors", label: "Colors", def: map[string]any{}, noEnv: true, want: `names of colors with colors, such as {"accent": "#FF9E64", "border": "8"}`, valid: isObject},
	boolean("paint_background", false).named("Paint background"),
	boolean("dim_unfocused", false).named("Dim unfocused widgets"),
	oneOf("number_style", "solid", "thin", "plain").named("Number style"),
	oneOf("scrollbar_size", "thin", "large").named("Scrollbar size"),
	oneOf("scroll_indicator", "both", "scrollbar", "position").named("Scroll indicator"),
	boolean("column_markers", true).named("Column markers"),
	oneOf("table_dividers", "full", "header", "grid", "underline", "stripes").named("Table dividers"),
	oneOf("table_lines", "fitted", "plain").named("Table lines"),
	seconds("done_linger", 2, 60, "0", "1", "2", "3", "5", "10").named("Checked tasks linger (seconds)"),
	oneOf("task_page_size", "centered", "side", "full").named("Task page size"),
	oneOf("browser_size", "large", "full").named("Collection browser size"),
	oneOf("updates", "manual", "notify", "auto").named("Updates"),
}

// named gives s its label in the Settings menu: a short, sentence-case
// name such as "Date format", where the key is date_format.
func (s setting) named(label string) setting {
	s.label = label
	return s
}

// lookupSetting returns the setting with key.
func lookupSetting(key string) (setting, bool) {
	i := slices.IndexFunc(settings, func(s setting) bool { return s.key == key })
	if i < 0 {
		return setting{}, false
	}
	return settings[i], true
}

// oneOf is a setting whose value is one of the given strings, the first
// being the default.
func oneOf(key string, values ...string) setting {
	return setting{
		key:    key,
		def:    values[0],
		values: values,
		want:   eitherOf(values),
		valid: func(v any) bool {
			s, ok := v.(string)
			return ok && slices.Contains(values, s)
		},
	}
}

// eitherOf lists values as "solid, thin or plain".
func eitherOf(values []string) string {
	n := len(values) - 1
	if n == 0 {
		return values[0]
	}
	return strings.Join(values[:n], ", ") + " or " + values[n]
}

// boolean is a true/false setting. The file holds a JSON boolean; an
// environment variable may hold anything [strconv.ParseBool] accepts.
func boolean(key string, def bool) setting {
	return setting{
		key:     key,
		def:     def,
		values:  []string{"true", "false"},
		boolean: true,
		want:    "true or false",
		valid: func(v any) bool {
			_, ok := asBool(v)
			return ok
		},
	}
}

// seconds is a whole number of seconds from 0 to most. The file holds a
// JSON number; values are the ones the Settings menu cycles through.
func seconds(key string, def, most int, values ...string) setting {
	return setting{
		key:     key,
		def:     def,
		values:  values,
		integer: true,
		want:    fmt.Sprintf("a whole number of seconds from 0 to %d", most),
		valid: func(v any) bool {
			n, ok := asInt(v)
			return ok && n >= 0 && n <= most
		},
	}
}

// asInt reads a whole-number setting's value, from the file (a JSON
// number), a default or an environment variable.
func asInt(v any) (int, bool) {
	switch v := v.(type) {
	case int:
		return v, true
	case float64:
		return int(v), v == float64(int(v))
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	}
	return 0, false
}

// asBool reads a boolean setting's value, from the file or an environment
// variable.
func asBool(v any) (bool, bool) {
	switch v := v.(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(v)
		return b, err == nil
	}
	return false, false
}

func isNonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}

// serverProblem says what is wrong with a server's connection code, if
// anything. An empty one is no server.
func serverProblem(v any) string {
	s, ok := v.(string)
	if !ok {
		return "want a server's connection code, in quotes"
	}
	if s == "" {
		return ""
	}
	_, err := wire.ParseConnectionCode(s)
	if err == nil {
		return ""
	}
	if strings.Contains(s, "://") {
		return "this is now the server's connection code, not its URL: on the server, update todomux, then run `todomux serve restart` and `todomux serve code`, and put the code it prints here (this machine then needs no \"token\", unless it is a server too)"
	}
	return err.Error()
}

// serverDisplay is the host name and addresses in a connection code.
func serverDisplay(v string) string {
	code, _ := wire.ParseConnectionCode(v) // already validated
	return code.String()
}

// isToken reports whether v can go in an HTTP header as a bearer token. An
// empty one is no token.
func isToken(v any) bool {
	s, ok := v.(string)
	return ok && wire.ValidToken(s)
}

// isObject reports whether v is a JSON object. What is in keys and colors,
// the settings that are, is checked entry by entry: see [sifted.bind] and
// [sifted.color].
func isObject(v any) bool {
	_, ok := v.(map[string]any)
	return ok
}

// loaded is a loaded configuration and how it was put together. The app
// changes it as it runs, through [Settings] and [Connections], which hold mu.
type loaded struct {
	mu sync.Mutex
	// merge puts a configuration together as this one was, with the same
	// flags and environment, from another state of the config file.
	merge func(configFile) (*loaded, error)
	// file is the config file as last looked at, and problem is why
	// nothing it said then is in use, if so. used is the file as it was
	// when it last could be, with what todomux has changed in it since.
	// ownWrite is set once todomux has itself written to the file since
	// the last look.
	file, used configFile
	problem    error
	ownWrite   bool
	// ignored is what used and the environment hold that can't be used,
	// and told what the user was last told of that in the file.
	ignored []Problem
	told    string

	cfg   Config
	paths Paths
	home  string
	// v holds the merged values, for reading one back by key.
	v *viper.Viper
	// origins says where each key's effective value came from.
	origins map[string]origin
	// badServer is what is wrong with the config file's "server", if
	// anything, and the configuration is then as without one.
	badServer error
	// named is set when the user chose the config file, with --config.
	named bool
}

// An origin is where a setting's effective value came from.
type origin struct {
	kind originKind
	// name is the environment variable or flag ("--db"), for those kinds.
	name string
}

type originKind int

const (
	fromDefault originKind = iota
	fromFile
	fromEnv
	fromFlag
)

// String describes the origin as `config show` prints it, e.g. "default"
// or "env TODOMUX_WEEK_START".
func (o origin) String() string {
	switch o.kind {
	case fromFile:
		return "file"
	case fromEnv:
		return "env " + o.name
	case fromFlag:
		return "flag " + o.name
	}
	return "default"
}

// overridden reports whether the value is set outside the config file,
// by an environment variable or a flag, so that writing the file wouldn't
// change it.
func (o origin) overridden() bool {
	return o.kind == fromEnv || o.kind == fromFlag
}

// load resolves the file locations and the effective configuration. A file
// that isn't JSON, or a bad value of one of the [atLaunch] settings, is an
// error naming where it came from, the key and what is wanted. Anything else
// wrong is ignored, and listed in the result: see [loaded.warn]. A missing
// config file is fine, but for a warning when the user named it.
func load(env Environment, cmd *cobra.Command) (*loaded, error) {
	l, err := loadForApp(env, cmd)
	if err == nil && l.badServer != nil {
		return nil, l.badServer
	}
	return l, err
}

// loadAndWarn is load for a command that says on stderr what is wrong with
// the configuration.
func loadAndWarn(env Environment, cmd *cobra.Command) (*loaded, error) {
	l, err := load(env, cmd)
	if err == nil {
		l.warn(cmd.ErrOrStderr())
	}
	return l, err
}

// loadForApp is load, but leaves it to the caller to do something about a
// bad "server" in the config file: see [loaded.badServer].
func loadForApp(env Environment, cmd *cobra.Command) (*loaded, error) {
	dirs, err := xdgDirs(env.LookupEnv)
	if err != nil {
		return nil, err
	}
	paths := Paths{
		Config: filepath.Join(dirs.config, "todomux", "config.json"),
		DB:     filepath.Join(dirs.data, "todomux", "todomux.db"),
		State:  filepath.Join(dirs.state, "todomux", "state.json"),

		Certificate: filepath.Join(dirs.data, "todomux", "server.pem"),
	}
	if f := cmd.Flags().Lookup("config"); f != nil && f.Changed {
		paths.Config = f.Value.String()
	}
	return merge(env, cmd, paths, readConfigFile(paths.Config))
}

// A configFile is what was found at the config file's path: what it holds,
// or why it can't be read. Having none is no error.
type configFile struct {
	data    []byte
	missing bool
	// shared is set when the file's group or others can read it.
	shared bool
	err    error
}

func readConfigFile(path string) configFile {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return configFile{missing: true}
	}
	return configFile{data: b, shared: err == nil && readableByOthers(path), err: err}
}

// readableByOthers reports whether path is an ordinary file that its group or
// others can read. Windows has no such permissions, and Go makes some up.
func readableByOthers(path string) bool {
	info, err := os.Stat(path)
	return err == nil && runtime.GOOS != "windows" && info.Mode().IsRegular() && info.Mode().Perm()&0o044 != 0
}

// blank reports whether the file has nothing in it but white space, which
// counts as no settings.
func (f configFile) blank() bool { return len(bytes.TrimSpace(f.data)) == 0 }

// entries are the members of the file's JSON object.
func (f configFile) entries() ([]jsonEntry, error) {
	if f.blank() || isNull(f.data) {
		return nil, nil
	}
	return readObject(f.data)
}

// with is f with key set to value, as [setConfigKey] sets it, which also
// leaves a file holding a secret to its owner.
func (f configFile) with(key string, value any) (configFile, error) {
	entries, err := f.entries()
	if err != nil {
		return f, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return f, err
	}
	data, err := writeObject(setEntry(entries, key, raw))
	return configFile{data: data}, err
}

// same reports whether f and other say the same, to the same readers.
func (f configFile) same(other configFile) bool {
	return f.missing == other.missing && f.shared == other.shared && bytes.Equal(f.data, other.data) && fmt.Sprint(f.err) == fmt.Sprint(other.err)
}

// A fileError is what is wrong with the config file at path.
type fileError struct {
	path string
	err  error
}

func (e *fileError) Error() string { return "config file " + e.path + ": " + e.err.Error() }
func (e *fileError) Unwrap() error { return e.err }

// notJSON words err, Viper's failure to parse the config file's data, for
// the user: what the file should hold, without the library's own words. The
// data isn't blank.
func notJSON(data []byte, err error) error {
	data = bytes.TrimSpace(data)
	if data[0] != '{' {
		return errors.New(`it must be a JSON object, such as {"week_start": "sunday"}`)
	}
	why := strings.TrimPrefix(strings.TrimPrefix(err.Error(), "While parsing config: "), "json: ")
	return fmt.Errorf("it isn't valid JSON (%s)", why)
}

// merge puts the effective configuration together from defaults, file,
// environment variables and flags, leaving out what can't be used: where a
// value is bad, the next one that would count does.
func merge(env Environment, cmd *cobra.Command, paths Paths, file configFile) (*loaded, error) {
	again := func(f configFile) (*loaded, error) { return merge(env, cmd, paths, f) }
	v := viper.NewWithOptions(viper.KeyDelimiter(keyDelimiter))
	// Every key needs a default so that a value set only by env or flag is
	// still seen by Unmarshal.
	v.SetDefault("db", paths.DB)
	for _, s := range settings {
		if s.def != nil {
			v.SetDefault(s.key, s.def)
		}
	}

	v.SetConfigType("json")
	if file.err != nil {
		return nil, &fileError{paths.Config, file.err}
	}
	var says sifted
	if !file.missing && !file.blank() {
		// Viper says whether it is JSON, and then gets only what is good.
		if err := v.ReadConfig(bytes.NewReader(file.data)); err != nil {
			return nil, &fileError{paths.Config, notJSON(file.data, err)}
		}
		entries, err := file.entries()
		if err != nil {
			return nil, &fileError{paths.Config, err}
		}
		says = sift(entries)
	}
	use := func() error {
		good, err := writeObject(says.good)
		if err != nil {
			return err
		}
		return v.ReadConfig(bytes.NewReader(good))
	}
	if err := use(); err != nil {
		return nil, &fileError{paths.Config, err}
	}

	// Viper only reads the process environment, so env vars are applied
	// here from the injected lookup. Set outranks flags in viper, so an env
	// value is applied only when its flag wasn't given.
	origins := map[string]origin{}
	var badEnv []Problem
	for _, s := range settings {
		origins[s.key] = origin{kind: fromDefault}
		if v.InConfig(s.key) {
			origins[s.key] = origin{kind: fromFile}
		}
		f := cmd.Flags().Lookup(s.flag)
		if f != nil {
			if err := v.BindPFlag(s.key, f); err != nil {
				return nil, err
			}
			if f.Changed {
				origins[s.key] = origin{kind: fromFlag, name: "--" + s.flag}
				continue
			}
		}
		if s.noEnv {
			continue
		}
		val, ok := env.LookupEnv(envName(s.key))
		switch {
		case !ok:
		case !s.valid(val) && !slices.Contains(atLaunch, s.key):
			badEnv = append(badEnv, Problem{Variable: true, Name: envName(s.key), Wrong: shown(strconv.Quote(val)) + " isn't valid", Allowed: s.want, key: s.key})
		default:
			v.Set(s.key, val)
			origins[s.key] = origin{kind: fromEnv, name: envName(s.key)}
		}
	}
	bindings, err := says.bind(v.GetString("keymap"))
	if err == nil {
		err = says.color()
	}
	if err == nil {
		err = use()
	}
	if err != nil {
		return nil, &fileError{paths.Config, err}
	}

	var badServer error
	for _, key := range atLaunch {
		s, _ := lookupSetting(key)
		if val := v.Get(s.key); !s.valid(val) {
			if s.key == "server" && servesDatabase(cmd) {
				// It is about the server this machine is a client of, so
				// its own server runs whatever is wrong with it.
				v.Set(s.key, "")
				continue
			}
			if s.key == "server" && origins[s.key].kind == fromFile {
				badServer = badValue(origins[s.key], paths.Config, fmt.Errorf("key %q: %s", s.key, s.problem(val)))
				v.Set(s.key, "")
				continue
			}
			err := fmt.Errorf("key %q: got %#v, want %s", s.key, val, s.want)
			switch {
			case s.problem != nil:
				err = fmt.Errorf("key %q: %s", s.key, s.problem(val))
			case s.secret:
				err = fmt.Errorf("key %q: want %s", s.key, s.want)
			}
			return nil, badValue(origins[s.key], paths.Config, err)
		}
	}

	// A launch has one source of tasks, and --db chooses the local database
	// over a configured server.
	if db := origins["db"]; db.kind == fromFlag && v.Get("server") != "" {
		v.Set("server", "")
		origins["server"] = db
	}

	cfg := Config{Bindings: bindings}
	if err := v.UnmarshalExact(&cfg); err != nil {
		return nil, &fileError{paths.Config, err}
	}
	home, _ := env.LookupEnv("HOME")
	if rest, ok := strings.CutPrefix(cfg.DB, "~/"); ok && home != "" {
		cfg.DB = filepath.Join(home, rest)
	}
	paths.DB = cfg.DB
	chosen := cmd.Flags().Lookup("config")
	l := &loaded{
		named: chosen != nil && chosen.Changed,
		merge: again, file: file, used: file, ignored: append(says.all(), badEnv...),
		cfg: cfg, paths: paths, home: home, v: v, origins: origins, badServer: badServer,
	}
	for i, p := range l.ignored {
		switch {
		case p.key == "keys" && p.entry != "":
			l.ignored[i].Using = boundTo(bindings, p.entry)
		case p.key == "keys":
			l.ignored[i].Using = "the " + cfg.Keymap + " keys"
		case p.key == "colors" && (p.entry == "" || slices.Contains(theme.ColorNames(), p.entry)):
			l.ignored[i].Using = "the theme's own"
		case p.key == "colors":
		case p.key != "":
			st, _ := lookupSetting(p.key)
			l.ignored[i].Using = st.show(v.Get(p.key))
		}
	}
	l.told = l.ignoredInFile()
	return l, nil
}

// servesDatabase reports whether cmd is `todomux serve` or one of its
// subcommands.
func servesDatabase(cmd *cobra.Command) bool {
	for ; cmd != nil; cmd = cmd.Parent() {
		if cmd.Name() == "serve" {
			return true
		}
	}
	return false
}

// badValue says that err is wrong with a value from o.
func badValue(o origin, file string, err error) error {
	if o.overridden() {
		return fmt.Errorf("%s: %w", describe(o, file), err)
	}
	return &fileError{file, err}
}

// describe names where a bad value came from, for an error message. A
// bad default can't happen, so anything else came from the file.
func describe(o origin, file string) string {
	switch o.kind {
	case fromFlag:
		return "flag " + o.name
	case fromEnv:
		return "environment variable " + o.name
	}
	return "config file " + file
}

func envName(key string) string {
	return envPrefix + strings.ToUpper(key)
}

type baseDirs struct {
	config, data, state string
}

// xdgDirs returns the XDG base directories, also on macOS. An XDG variable
// that is unset or not absolute is ignored, as the XDG spec requires.
func xdgDirs(lookup func(string) (string, bool)) (baseDirs, error) {
	if runtime.GOOS == "windows" {
		// Untested: everything goes under the roaming app data folder.
		d, err := os.UserConfigDir()
		return baseDirs{d, d, d}, err
	}

	home, _ := lookup("HOME")
	dir := func(xdgVar string, fallback ...string) (string, error) {
		if d, ok := lookup(xdgVar); ok && filepath.IsAbs(d) {
			return d, nil
		}
		if home == "" {
			return "", fmt.Errorf("finding %s: neither it nor $HOME is set", xdgVar)
		}
		return filepath.Join(append([]string{home}, fallback...)...), nil
	}

	var d baseDirs
	var err error
	if d.config, err = dir("XDG_CONFIG_HOME", ".config"); err != nil {
		return d, err
	}
	if d.data, err = dir("XDG_DATA_HOME", ".local", "share"); err != nil {
		return d, err
	}
	if d.state, err = dir("XDG_STATE_HOME", ".local", "state"); err != nil {
		return d, err
	}
	return d, nil
}
