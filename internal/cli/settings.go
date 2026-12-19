package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// menuKeys are the settings the in-app Settings menu shows, in order.
// keymap is left out while there is only one preset to choose.
func menuKeys() []string {
	keys := []string{"week_start", "keymap", "mouse", "date_format", "time_format", "dim_unfocused", "number_style", "scrollbar_size", "scroll_indicator", "column_markers", "table_dividers", "done_linger", "task_page_size", "browser_size"}
	if len(keymap.Presets()) < 2 {
		keys = slices.DeleteFunc(keys, func(k string) bool { return k == "keymap" })
	}
	return keys
}

// Settings is the access to the configuration that the in-app Settings menu
// and assistants share: the client settings' values and where they come
// from, a way to change one in the config file, and what others change
// there. It is safe for concurrent use.
type Settings struct {
	l *loaded
}

// SettingInfo is one setting as the Settings menu shows it.
type SettingInfo struct {
	Key string
	// Label is the setting's name in the menu, such as "Date format".
	Label string
	// Value is the effective value, as the config file spells it.
	Value string
	// Values are the allowed values, in the order the menu cycles them.
	Values []string
	// SetBy names the environment variable or flag that sets the value,
	// e.g. "TODOMUX_WEEK_START" or "--db". The menu can't change such a
	// value. Empty when the config file or the default sets it.
	SetBy string
}

// List returns the settings the menu shows, in order.
func (s *Settings) List() []SettingInfo {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	var out []SettingInfo
	for _, key := range menuKeys() {
		st, _ := lookupSetting(key)
		info := SettingInfo{Key: key, Label: st.label, Value: st.show(s.l.v.Get(key)), Values: st.values}
		if o := s.l.origins[key]; o.overridden() {
			info.SetBy = o.name
		}
		out = append(out, info)
	}
	return out
}

// Set writes key = value to the config file, touching no other key, and
// returns the new effective configuration. The value changes only if the
// write succeeds; on error the old value stays. A value set by an
// environment variable or a flag can't be changed here.
func (s *Settings) Set(key, value string) (Config, error) {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	st, ok := lookupSetting(key)
	if !ok || !slices.Contains(menuKeys(), key) {
		return Config{}, fmt.Errorf("%s can't be changed in the Settings menu", key)
	}
	if !slices.Contains(st.values, value) {
		return Config{}, fmt.Errorf("%s: got %q, want one of %s", key, value, strings.Join(st.values, ", "))
	}
	if o := s.l.origins[key]; o.overridden() {
		return Config{}, fmt.Errorf("%s is set by %s", key, o.name)
	}
	typed := st.typed(value)
	if err := setConfigKey(s.l.paths.Config, key, typed); err != nil {
		return Config{}, err
	}
	s.l.ownWrite = true

	// Nothing outranks the file for this key, so the file's new value is
	// the effective one.
	s.l.v.Set(key, typed)
	s.l.origins[key] = origin{kind: fromFile}
	cfg, err := decode(s.l.v, s.l.paths.Config)
	if err != nil {
		return Config{}, err
	}
	s.l.cfg = cfg
	return cfg, nil
}

// Config returns the configuration in use.
func (s *Settings) Config() Config {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	return s.l.cfg
}

// lookEvery is how often [Settings.Changed] looks at the config file. What
// it finds counts once two looks in a row have found the same, so that a
// file still being written, or replaced by way of none, isn't taken for a
// whole one.
const lookEvery = 500 * time.Millisecond

// Changed waits until someone else has changed the config file, an editor
// or another todomux, and returns nil once what it says now is in use (see
// [Settings.Config]). A file that can't be used is an error saying why, and
// everything stays as it was. When ctx is done it returns ctx's error. What
// [Settings.Set] writes is no change of someone else's.
func (s *Settings) Changed(ctx context.Context) error {
	ticks := time.NewTicker(lookEvery)
	defer ticks.Stop()
	var found *configFile // what the look before this one found, if it was new
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticks.C:
		}
		s.l.mu.Lock()
		file, ok := s.l.look()
		settled := ok && found != nil && file.same(*found)
		var news bool
		if settled {
			news = s.l.take(file)
		}
		problem := s.l.problem
		s.l.mu.Unlock()
		found = nil
		if ok && !settled {
			found = &file
		}
		if news {
			return inApp(problem)
		}
	}
}

// Refresh takes over what the config file says now, for a program that
// doesn't wait for [Settings.Changed]. If the file can't be used, the error
// says why and everything stays as it was.
func (s *Settings) Refresh() error {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	if file, ok := s.l.look(); ok {
		s.l.take(file)
	}
	return s.l.problem
}

// inApp words a problem with the config file for the app's one line, which
// has no room for the path.
func inApp(problem error) error {
	if e, ok := errors.AsType[*fileError](problem); ok {
		return fmt.Errorf("config.json not used: %w", e.err)
	}
	return problem
}

// look reads the config file, reporting whether it says anything else than
// when it was last looked at. One that isn't an ordinary file, such as the
// pipe a shell gives for <(…), can be read only once and never changes.
// Hold l.mu.
func (l *loaded) look() (configFile, bool) {
	if info, err := os.Stat(l.paths.Config); err == nil && !info.Mode().IsRegular() && !info.IsDir() {
		return l.file, false
	}
	file := readConfigFile(l.paths.Config)
	return file, !file.same(l.file)
}

// atLaunch are the settings a running todomux keeps as they were when it
// started, whatever the config file says later: where the tasks come from,
// which the app changes only with [Connections], and the server's token.
var atLaunch = []string{"db", "server", "token"}

// take makes what file says the configuration in use, or notes the problem
// with it and leaves everything as it was. It reports whether there is
// something to tell the user: other settings, or a problem that came or
// went. Hold l.mu.
func (l *loaded) take(file configFile) (news bool) {
	before, own := l.problem, l.ownWrite
	l.file, l.ownWrite = file, false
	next, err := l.merge(file)
	if l.problem = err; err != nil {
		// A menu change to a file known to be bad is no news.
		return !own || before == nil || before.Error() != err.Error()
	}
	for _, key := range atLaunch {
		next.v.Set(key, l.v.Get(key))
		next.origins[key] = l.origins[key]
	}
	was := l.cfg
	l.cfg, l.v, l.origins = next.cfg, next.v, next.origins
	l.cfg.DB, l.cfg.Server, l.cfg.Token = was.DB, was.Server, was.Token
	return before != nil || !reflect.DeepEqual(was, l.cfg)
}

// typed returns value, spelled as in st.values, as the config file holds it.
func (s setting) typed(value string) any {
	switch {
	case s.boolean:
		if b, err := strconv.ParseBool(value); err == nil {
			return b
		}
	case s.integer:
		if n, err := strconv.Atoi(value); err == nil {
			return n
		}
	}
	return value
}

// show spells a setting's value as the config file would, or says of a
// secret whether it is set, or what may be shown of it.
func (s setting) show(v any) string {
	if s.secret {
		str, _ := v.(string) // already validated
		if str != "" && s.display != nil {
			return s.display(str)
		}
		return Secret(str).String()
	}
	if s.boolean {
		b, _ := asBool(v) // already validated
		return strconv.FormatBool(b)
	}
	if s.integer {
		n, _ := asInt(v) // already validated
		return strconv.Itoa(n)
	}
	if str, ok := v.(string); ok {
		if str == "" {
			return "not set"
		}
		return str
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
