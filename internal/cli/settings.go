package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"sync"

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

// Settings is the in-app Settings menu's access to the configuration: the
// client settings' values and where they come from, and a way to change
// one in the config file. It is safe for concurrent use.
type Settings struct {
	mu sync.Mutex
	l  *loaded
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
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := lookupSetting(key)
	if !ok || !slices.Contains(menuKeys(), key) {
		return Config{}, fmt.Errorf("%s can't be changed in the Settings menu", key)
	}
	if !slices.Contains(st.values, value) {
		return Config{}, fmt.Errorf("%s: got %q, want %s", key, value, st.want)
	}
	if o := s.l.origins[key]; o.overridden() {
		return Config{}, fmt.Errorf("%s is set by %s", key, o.name)
	}
	var typed any = value
	switch {
	case st.boolean:
		typed, _ = strconv.ParseBool(value) // one of st.values
	case st.integer:
		typed, _ = strconv.Atoi(value)
	}
	if err := setConfigKey(s.l.paths.Config, key, typed); err != nil {
		return Config{}, err
	}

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
