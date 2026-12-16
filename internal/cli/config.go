package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

const envPrefix = "TODOMUX_"

// keyDelimiter separates nested config keys in viper. It isn't viper's
// default "." because action names in `keys` contain dots ("task.add").
const keyDelimiter = "::"

// Config is the effective configuration after merging, highest first:
// flags, TODOMUX_ environment variables, the config file, defaults.
type Config struct {
	// DB is the database file. It is the only setting the service owns.
	DB string `mapstructure:"db"`
	// WeekStart is the first day of the week for relative dates such as
	// "this week": monday or sunday. See [Config.Weekday].
	WeekStart string `mapstructure:"week_start"`
	// DateFormat is how dates are shown and typed: iso, us or eu.
	DateFormat string `mapstructure:"date_format"`
	// TimeFormat is how times of day are shown and typed: 24h or 12h.
	TimeFormat string `mapstructure:"time_format"`
	// NumberStyle is how Number widgets draw their number: big block
	// digits or plain bold text.
	NumberStyle string `mapstructure:"number_style"`
	// Keymap names the keymap preset, e.g. "standard".
	Keymap string `mapstructure:"keymap"`
	// Keys overrides the preset's bindings: action name → key sequences.
	Keys map[string][]string `mapstructure:"keys"`

	// Bindings is the active keymap: the preset with Keys applied.
	Bindings keymap.Keymap `mapstructure:"-"`
}

// Weekday returns WeekStart as a [time.Weekday].
func (c Config) Weekday() time.Weekday {
	if c.WeekStart == "sunday" {
		return time.Sunday
	}
	return time.Monday
}

// Paths are the files todomux reads and writes.
type Paths struct {
	Config string
	DB     string
	State  string
}

// A setting is one key the config accepts. Adding a key means adding an
// entry here and a field to Config.
type setting struct {
	key string
	// def is the default value; nil means loadConfig sets one itself.
	def any
	// flag is the command-line flag that sets the key, if any.
	flag string
	// noEnv is set for a key no environment variable sets: one that
	// isn't a single value.
	noEnv bool
	// want describes the allowed values, for error messages.
	want  string
	valid func(v any) bool
}

var settings = []setting{
	{key: "db", flag: "db", want: "a file path", valid: isNonEmptyString},
	oneOf("week_start", "monday", "sunday"),
	oneOf("keymap", keymap.Presets()...),
	{key: "keys", def: map[string]any{}, noEnv: true, want: `an object mapping action names to lists of keys, e.g. {"task.add": ["a", "n"]}`, valid: isKeyLists},
	oneOf("date_format", "iso", "us", "eu"),
	oneOf("time_format", "24h", "12h"),
	oneOf("number_style", "big", "plain"),
}

// oneOf is a setting whose value is one of the given strings, the first
// being the default.
func oneOf(key string, values ...string) setting {
	return setting{
		key:  key,
		def:  values[0],
		want: "one of " + strings.Join(values, ", "),
		valid: func(v any) bool {
			s, ok := v.(string)
			return ok && slices.Contains(values, s)
		},
	}
}

func isNonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}

// isKeyLists reports whether v is a JSON object of string lists. Whether
// the action names and keys are valid is checked when the keymap is built.
func isKeyLists(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	for _, keys := range m {
		list, ok := keys.([]any)
		if !ok {
			return false
		}
		for _, k := range list {
			if _, ok := k.(string); !ok {
				return false
			}
		}
	}
	return true
}

// loadConfig resolves the file locations and the effective configuration.
// An unknown key or a bad value is an error naming where it came from, the
// key and the allowed values. A missing config file is fine.
func loadConfig(env Environment, cmd *cobra.Command) (Config, Paths, error) {
	dirs, err := xdgDirs(env.LookupEnv)
	if err != nil {
		return Config{}, Paths{}, err
	}
	paths := Paths{
		Config: filepath.Join(dirs.config, "todomux", "config.json"),
		DB:     filepath.Join(dirs.data, "todomux", "todomux.db"),
		State:  filepath.Join(dirs.state, "todomux", "state.json"),
	}
	if f := cmd.Flags().Lookup("config"); f != nil && f.Changed {
		paths.Config = f.Value.String()
	}

	v := viper.NewWithOptions(viper.KeyDelimiter(keyDelimiter))
	// Every key needs a default so that a value set only by env or flag is
	// still seen by Unmarshal.
	v.SetDefault("db", paths.DB)
	for _, s := range settings {
		if s.def != nil {
			v.SetDefault(s.key, s.def)
		}
	}

	v.SetConfigFile(paths.Config)
	v.SetConfigType("json")
	if err := v.ReadInConfig(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, Paths{}, fmt.Errorf("config file %s: %w", paths.Config, err)
	}
	if err := checkKeys(v, paths.Config); err != nil {
		return Config{}, Paths{}, err
	}

	// Viper only reads the process environment, so env vars are applied
	// here from the injected lookup. Set outranks flags in viper, so an env
	// value is applied only when its flag wasn't given.
	for _, s := range settings {
		f := cmd.Flags().Lookup(s.flag)
		if f != nil {
			if err := v.BindPFlag(s.key, f); err != nil {
				return Config{}, Paths{}, err
			}
		}
		if s.noEnv {
			continue
		}
		if val, ok := env.LookupEnv(envName(s.key)); ok && (f == nil || !f.Changed) {
			v.Set(s.key, val)
		}
	}

	for _, s := range settings {
		if val := v.Get(s.key); !s.valid(val) {
			return Config{}, Paths{}, fmt.Errorf("%s: key %q: got %#v, want %s",
				source(s, env, cmd, paths.Config), s.key, val, s.want)
		}
	}

	var cfg Config
	if err := v.UnmarshalExact(&cfg); err != nil {
		return Config{}, Paths{}, fmt.Errorf("config file %s: %w", paths.Config, err)
	}
	paths.DB = cfg.DB

	preset, err := keymap.Preset(cfg.Keymap) // already validated
	if err != nil {
		return Config{}, Paths{}, err
	}
	if cfg.Bindings, err = preset.WithOverrides(cfg.Keys); err != nil {
		// Only the file sets keys. Several problems are joined on one
		// line, so the error is still printed as one.
		return Config{}, Paths{}, fmt.Errorf("config file %s: %s", paths.Config, strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	return cfg, paths, nil
}

// checkKeys rejects keys the config doesn't know. Defaults and flags only
// register known keys, so an unknown one came from the file.
func checkKeys(v *viper.Viper, file string) error {
	var known []string
	for _, s := range settings {
		known = append(known, s.key)
	}
	for _, k := range v.AllKeys() {
		top, _, _ := strings.Cut(k, keyDelimiter)
		if !slices.Contains(known, top) {
			return fmt.Errorf("config file %s: unknown key %q (known keys: %s)",
				file, top, strings.Join(known, ", "))
		}
	}
	return nil
}

// source names where a setting's effective value came from.
func source(s setting, env Environment, cmd *cobra.Command, file string) string {
	if f := cmd.Flags().Lookup(s.flag); f != nil && f.Changed {
		return "flag --" + s.flag
	}
	if _, ok := env.LookupEnv(envName(s.key)); ok && !s.noEnv {
		return "environment variable " + envName(s.key)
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
