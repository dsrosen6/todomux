package cli_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsrosen6/todomux/internal/cli"
)

func TestConfigShow(t *testing.T) {
	tests := []struct {
		name string
		file string // config file content; none when empty
		env  map[string]string
		args []string
		want func(home string) string
		// loose compares the output with runs of spaces as one.
		loose bool
	}{
		{
			name: "defaults",
			want: func(home string) string {
				return "" +
					"db             " + home + "/.local/share/todomux/todomux.db  (default)\n" +
					"server         not set  (default)\n" +
					"token          not set  (default)\n" +
					"week_start     monday  (default)\n" +
					"keymap         standard  (default)\n" +
					"keys           {}  (default)\n" +
					"vim_modes      true  (default)\n" +
					"mouse          true  (default)\n" +
					"date_format    iso  (default)\n" +
					"time_format    24h  (default)\n" +
					"theme  auto  (default)\n" +
					"dark_theme  todomux  (default)\n" +
					"light_theme  todomux  (default)\n" +
					"colors  {}  (default)\n" +
					"paint_background  false  (default)\n" +
					"dim_unfocused  false  (default)\n" +
					"number_style   solid  (default)\n" +
					"scrollbar_size  thin  (default)\n" +
					"scroll_indicator  both  (default)\n" +
					"column_markers  true  (default)\n" +
					"table_dividers  full  (default)\n" +
					"table_lines  fitted  (default)\n" +
					"done_linger  2  (default)\n" +
					"task_page_size  centered  (default)\n" +
					"browser_size  large  (default)\n" +
					"updates  manual  (default)\n"
			},
			loose: true,
		},
		{
			name: "file, env and flag",
			file: `{"db": "/file/my.db", "week_start": "sunday", "keys": {"task.add": ["n"]}, "mouse": false, "number_style": "plain", "scroll_indicator": "position", "table_dividers": "grid", "done_linger": 5, "task_page_size": "side", "updates": "notify", "theme": "dark", "colors": {"border": 8}}`,
			env: map[string]string{
				"TODOMUX_DB":             "/env/my.db",
				"TODOMUX_NUMBER_STYLE":   "solid",
				"TODOMUX_DATE_FORMAT":    "eu",
				"TODOMUX_SCROLLBAR_SIZE": "large",
				"TODOMUX_COLUMN_MARKERS": "false",
				"TODOMUX_BROWSER_SIZE":   "full",
				"TODOMUX_DARK_THEME":     "nord",
				"TODOMUX_KEYS":           `{"app.quit": ["x"]}`, // env doesn't set keys
			},
			args: []string{"--db", "/flag/my.db"},
			want: func(string) string {
				return "" +
					"db                /flag/my.db         (flag --db)\n" +
					"server            not set             (default)\n" +
					"token             not set             (default)\n" +
					"week_start        sunday              (file)\n" +
					"keymap            standard            (default)\n" +
					"keys              {\"task.add\":[\"n\"]}  (file)\n" +
					"vim_modes         true                (default)\n" +
					"mouse             false               (file)\n" +
					"date_format       eu                  (env TODOMUX_DATE_FORMAT)\n" +
					"time_format       24h                 (default)\n" +
					"theme             dark                (file)\n" +
					"dark_theme        nord                (env TODOMUX_DARK_THEME)\n" +
					"light_theme       todomux             (default)\n" +
					"colors            {\"border\":\"8\"}      (file)\n" +
					"paint_background  false               (default)\n" +
					"dim_unfocused     false               (default)\n" +
					"number_style      solid               (env TODOMUX_NUMBER_STYLE)\n" +
					"scrollbar_size    large               (env TODOMUX_SCROLLBAR_SIZE)\n" +
					"scroll_indicator  position            (file)\n" +
					"column_markers    false               (env TODOMUX_COLUMN_MARKERS)\n" +
					"table_dividers    grid                (file)\n" +
					"table_lines       fitted              (default)\n" +
					"done_linger       5                   (file)\n" +
					"task_page_size    side                (file)\n" +
					"browser_size      full                (env TODOMUX_BROWSER_SIZE)\n" +
					"updates           notify              (file)\n"
			},
		},
		{
			name: "env db beats file",
			file: `{"db": "/file/my.db", "dim_unfocused": true}`,
			env:  map[string]string{"TODOMUX_DB": "/env/my.db", "TODOMUX_MOUSE": "0", "TODOMUX_DONE_LINGER": "0"},
			want: func(string) string {
				return "" +
					"db                /env/my.db  (env TODOMUX_DB)\n" +
					"server            not set     (default)\n" +
					"token             not set     (default)\n" +
					"week_start        monday      (default)\n" +
					"keymap            standard    (default)\n" +
					"keys              {}          (default)\n" +
					"vim_modes         true        (default)\n" +
					"mouse             false       (env TODOMUX_MOUSE)\n" +
					"date_format       iso         (default)\n" +
					"time_format       24h         (default)\n" +
					"theme             auto        (default)\n" +
					"dark_theme        todomux     (default)\n" +
					"light_theme       todomux     (default)\n" +
					"colors            {}          (default)\n" +
					"paint_background  false       (default)\n" +
					"dim_unfocused     true        (file)\n" +
					"number_style      solid       (default)\n" +
					"scrollbar_size    thin        (default)\n" +
					"scroll_indicator  both        (default)\n" +
					"column_markers    true        (default)\n" +
					"table_dividers    full        (default)\n" +
					"table_lines       fitted      (default)\n" +
					"done_linger       0           (env TODOMUX_DONE_LINGER)\n" +
					"task_page_size    centered    (default)\n" +
					"browser_size      large       (default)\n" +
					"updates           manual      (default)\n"
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			maps.Copy(h.env, tt.env)
			if tt.file != "" {
				h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), tt.file)
			}
			r := h.run(append([]string{"config", "show"}, tt.args...)...)
			wantSuccess(t, r)
			got, want := r.stdout, tt.want(h.home)
			if tt.loose {
				got, want = squeeze(got), squeeze(want)
			}
			if got != want {
				t.Errorf("stdout =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// squeeze turns each run of spaces in s into one.
func squeeze(s string) string {
	var lines []string
	for l := range strings.Lines(s) {
		lines = append(lines, strings.Join(strings.Fields(l), " "))
	}
	return strings.Join(lines, "\n")
}

// settingsOf runs the TUI with the given config file and env, and
// returns what it was given for the Settings menu.
func settingsOf(t *testing.T, h *harness, file string) *cli.Settings {
	t.Helper()
	if file != "" {
		h.writeConfig(filepath.Join(h.home, ".config", "todomux", "config.json"), file)
	}
	wantSuccess(t, h.run())
	if h.tuiOpts.Settings == nil {
		t.Fatal("the TUI got no settings")
	}
	return h.tuiOpts.Settings
}

func TestSettingsList(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_WEEK_START"] = "sunday"
	s := settingsOf(t, h, `{"number_style": "plain"}`)
	want := []cli.SettingInfo{
		{Key: "week_start", Value: "sunday", Values: []string{"monday", "sunday"}, SetBy: "TODOMUX_WEEK_START"},
		{Key: "keymap", Value: "standard", Values: []string{"standard", "vim"}},
		{Key: "vim_modes", Value: "true", Values: []string{"true", "false"}},
		{Key: "mouse", Value: "true", Values: []string{"true", "false"}},
		{Key: "date_format", Value: "iso", Values: []string{"iso", "us", "eu"}},
		{Key: "time_format", Value: "24h", Values: []string{"24h", "12h"}},
		{Key: "theme", Value: "auto", Values: []string{"auto", "dark", "light", "terminal"}},
		{Key: "dark_theme", Value: "todomux", Values: []string{
			"todomux", "catppuccin-frappe", "catppuccin-macchiato", "catppuccin-mocha", "tokyo-night", "tokyo-night-storm", "tokyo-night-moon", "gruvbox-dark", "nord",
		}},
		{Key: "light_theme", Value: "todomux", Values: []string{"todomux", "catppuccin-latte", "tokyo-night-day", "gruvbox-light", "nord-light"}},
		{Key: "paint_background", Value: "false", Values: []string{"true", "false"}},
		{Key: "dim_unfocused", Value: "false", Values: []string{"true", "false"}},
		{Key: "number_style", Value: "plain", Values: []string{"solid", "thin", "plain"}},
		{Key: "scrollbar_size", Value: "thin", Values: []string{"thin", "large"}},
		{Key: "scroll_indicator", Value: "both", Values: []string{"both", "scrollbar", "position"}},
		{Key: "column_markers", Value: "true", Values: []string{"true", "false"}},
		{Key: "table_dividers", Value: "full", Values: []string{"full", "header", "grid", "underline", "stripes"}},
		{Key: "table_lines", Value: "fitted", Values: []string{"fitted", "plain"}},
		{Key: "done_linger", Value: "2", Values: []string{"0", "1", "2", "3", "5", "10"}},
		{Key: "task_page_size", Value: "centered", Values: []string{"centered", "side", "full"}},
		{Key: "browser_size", Value: "large", Values: []string{"large", "full"}},
		{Key: "updates", Value: "manual", Values: []string{"manual", "notify", "auto"}},
	}
	got := s.List()
	if !slices.EqualFunc(got, want, func(a, b cli.SettingInfo) bool {
		return a.Key == b.Key && a.Value == b.Value && a.SetBy == b.SetBy && slices.Equal(a.Values, b.Values)
	}) {
		t.Errorf("List() =\n%+v\nwant\n%+v", got, want)
	}
}

// TestSettingsListLabels checks that every setting the menu shows
// declares its friendly name, so a new one can't show up as its key.
func TestSettingsListLabels(t *testing.T) {
	s := settingsOf(t, newHarness(t), "")
	labels := map[string]bool{}
	for _, info := range s.List() {
		if info.Label == "" || info.Label == info.Key {
			t.Errorf("%s has label %q; give it one with named()", info.Key, info.Label)
		}
		if labels[info.Label] {
			t.Errorf("label %q is used twice", info.Label)
		}
		labels[info.Label] = true
	}
	if got := s.List()[0]; got.Key != "week_start" || got.Label != "Week starts on" {
		t.Errorf("first setting = %s %q, want week_start \"Week starts on\"", got.Key, got.Label)
	}
}

func TestSettingsSetWritesOneKey(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "") // no config file yet
	cfg, err := s.Set("week_start", "sunday")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Weekday() != time.Sunday {
		t.Errorf("the new config's week starts on %s, want Sunday", cfg.Weekday())
	}
	if cfg.NumberStyle != "solid" || !cfg.Mouse || cfg.Bindings.Name() != "standard" {
		t.Errorf("other settings changed: %+v", cfg)
	}
	path := filepath.Join(h.home, ".config", "todomux", "config.json")
	if got, want := readFile(t, path), "{\n  \"week_start\": \"sunday\"\n}\n"; got != want {
		t.Errorf("config file = %q, want only the changed key: %q", got, want)
	}

	cfg, err = s.Set("dim_unfocused", "true")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DimUnfocused || cfg.Weekday() != time.Sunday {
		t.Errorf("config after a second change = %+v", cfg)
	}
	if got, want := readFile(t, path), "{\n  \"week_start\": \"sunday\",\n  \"dim_unfocused\": true\n}\n"; got != want {
		t.Errorf("config file = %q, want %q", got, want)
	}
	if v := valueOf(s, "dim_unfocused"); v != "true" {
		t.Errorf("List shows dim_unfocused %s after the change, want true", v)
	}

	// The next launch reads what the menu wrote.
	h2 := newHarness(t)
	h2.home, h2.env["HOME"] = h.home, h.home
	wantSuccess(t, h2.run())
	if c := h2.tuiOpts.Config; c.WeekStart != "sunday" || !c.DimUnfocused {
		t.Errorf("relaunched with %+v", c)
	}
}

func TestSettingsSetScrolling(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "")
	if cfg := h.tuiOpts.Config; cfg.ScrollbarSize != "thin" || cfg.ScrollIndicator != "both" {
		t.Errorf("started with scrollbar_size %q and scroll_indicator %q, want thin and both", cfg.ScrollbarSize, cfg.ScrollIndicator)
	}
	if _, err := s.Set("scrollbar_size", "large"); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Set("scroll_indicator", "scrollbar")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ScrollbarSize != "large" || cfg.ScrollIndicator != "scrollbar" {
		t.Errorf("config after the changes has scrollbar_size %q and scroll_indicator %q, want large and scrollbar", cfg.ScrollbarSize, cfg.ScrollIndicator)
	}
	want := "{\n  \"scrollbar_size\": \"large\",\n  \"scroll_indicator\": \"scrollbar\"\n}\n"
	if got := readFile(t, filepath.Join(h.home, ".config", "todomux", "config.json")); got != want {
		t.Errorf("config file = %q, want %q", got, want)
	}
}

func TestSettingsSetTableLayout(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "")
	if cfg := h.tuiOpts.Config; !cfg.ColumnMarkers || cfg.TableDividers != "full" {
		t.Errorf("started with column_markers %v and table_dividers %q, want true and full", cfg.ColumnMarkers, cfg.TableDividers)
	}
	if _, err := s.Set("column_markers", "false"); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Set("table_dividers", "stripes")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ColumnMarkers || cfg.TableDividers != "stripes" {
		t.Errorf("config after the changes has column_markers %v and table_dividers %q, want false and stripes", cfg.ColumnMarkers, cfg.TableDividers)
	}
	want := "{\n  \"column_markers\": false,\n  \"table_dividers\": \"stripes\"\n}\n"
	if got := readFile(t, filepath.Join(h.home, ".config", "todomux", "config.json")); got != want {
		t.Errorf("config file = %q, want %q", got, want)
	}
}

func TestSettingsSetDoneLinger(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "")
	if got := h.tuiOpts.Config.DoneLinger; got != 2 {
		t.Errorf("started with done_linger %d, want 2", got)
	}
	cfg, err := s.Set("done_linger", "0")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DoneLinger != 0 {
		t.Errorf("config after the change has done_linger %d, want 0", cfg.DoneLinger)
	}
	want := "{\n  \"done_linger\": 0\n}\n"
	if got := readFile(t, filepath.Join(h.home, ".config", "todomux", "config.json")); got != want {
		t.Errorf("config file = %q, want %q", got, want)
	}
	list := s.List()
	if i := slices.IndexFunc(list, func(s cli.SettingInfo) bool { return s.Key == "done_linger" }); i < 0 || list[i].Value != "0" {
		t.Errorf("List() = %+v, want done_linger 0", list)
	}
}

func TestSettingsSetRejectsOverriddenValue(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_NUMBER_STYLE"] = "solid"
	s := settingsOf(t, h, `{"number_style": "plain"}`)
	if _, err := s.Set("number_style", "plain"); err == nil || !strings.Contains(err.Error(), "set by TODOMUX_NUMBER_STYLE") {
		t.Errorf("Set on an env-set value: error = %v, want one naming the variable", err)
	}
	if got := readFile(t, filepath.Join(h.home, ".config", "todomux", "config.json")); got != `{"number_style": "plain"}` {
		t.Errorf("config file = %q, want it untouched", got)
	}
}

func TestSettingsSetRejectsOtherKeysAndValues(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "")
	for _, kv := range [][2]string{{"db", "/x.db"}, {"token", "x"}, {"keys", "{}"}, {"keymap", "emacs"}, {"week_start", "friday"}, {"colour", "red"}} {
		if _, err := s.Set(kv[0], kv[1]); err == nil {
			t.Errorf("Set(%q, %q) succeeded", kv[0], kv[1])
		}
	}
	if _, err := os.Stat(filepath.Join(h.home, ".config", "todomux", "config.json")); err == nil {
		t.Error("a rejected change wrote the config file")
	}
}

func TestSettingsSetFailureKeepsOldValue(t *testing.T) {
	h := newHarness(t)
	s := settingsOf(t, h, "")
	// Something that can't be replaced now stands where the file goes.
	if err := os.MkdirAll(filepath.Join(h.home, ".config", "todomux", "config.json", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set("time_format", "12h"); err == nil {
		t.Fatal("Set succeeded without a writable config file")
	}
	if v := valueOf(s, "time_format"); v != "24h" {
		t.Errorf("time_format = %s after a failed write, want 24h kept", v)
	}
}

func valueOf(s *cli.Settings, key string) string {
	for _, st := range s.List() {
		if st.Key == key {
			return st.Value
		}
	}
	return ""
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
