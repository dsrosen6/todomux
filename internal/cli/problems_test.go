package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/dsrosen6/todomux/internal/cli"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
)

// ignored starts the app with file as its config file and env, and returns
// its settings and the problems it was given, a line each.
func ignored(t *testing.T, h *harness, file string) (*cli.Settings, []string) {
	t.Helper()
	s := settingsOf(t, h, file)
	return s, texts(s.Problems())
}

func texts(ps cli.Problems) []string {
	var out []string
	for _, p := range ps.List {
		out = append(out, p.String())
	}
	return out
}

func linesOf(ps cli.Problems) []string {
	var out []string
	for _, p := range ps.List {
		if p.Line != "" {
			out = append(out, p.Line)
		}
	}
	return out
}

// TestBadLinesAreIgnored shows that what is wrong in the file or the
// environment costs only itself, in the app and for a command, which warns.
func TestBadLinesAreIgnored(t *testing.T) {
	tests := []struct {
		name string
		file string
		env  map[string]string
		want []string
		// values are some settings in use.
		values map[string]string
	}{
		{"nothing wrong", `{"mouse": false}`, nil, nil, map[string]string{"mouse": "false"}},
		{
			"a value and a setting", `{"number_style": "big", "date_format": "us", "colour": "red"}`, nil,
			[]string{`number_style: "big" isn't valid (solid, thin or plain), using solid`, "colour: not a setting todomux knows"},
			map[string]string{"number_style": "solid", "date_format": "us"},
		},
		{
			"each kind of value", `{"week_start": "Monday", "done_linger": 1.5, "mouse": "maybe", "keymap": "emacs", "date_format": 1, "time_format": {"a": ["b"]}}`, nil,
			[]string{
				`week_start: "Monday" isn't valid (monday or sunday), using monday`,
				"done_linger: 1.5 isn't valid (a whole number of seconds from 0 to 60), using 2",
				`mouse: "maybe" isn't valid (true or false), using true`,
				`keymap: "emacs" isn't valid (standard or vim), using standard`,
				"date_format: 1 isn't valid (iso, us or eu), using iso",
				`time_format: {"a":["b"]} isn't valid (24h or 12h), using 24h`,
			}, nil,
		},
		{
			"unknown settings of every shape", `{"a": {}, "b": null, "db::x": 1, "keys::task.add": ["n"], "Mouse": false}`, nil,
			[]string{"a: not a setting todomux knows", "b: not a setting todomux knows", "db::x: not a setting todomux knows", "keys::task.add: not a setting todomux knows"},
			map[string]string{"mouse": "false"},
		},
		{
			"a null is no value", `{"number_style": null, "keys": null}`, nil, nil, map[string]string{"number_style": "solid"},
		},
		{
			"the environment", `{"date_format": "us"}`, map[string]string{"TODOMUX_DATE_FORMAT": "long", "TODOMUX_DONE_LINGER": "-1", "TODOMUX_MOUSE": "0"},
			[]string{
				`TODOMUX_DATE_FORMAT: "long" isn't valid (iso, us or eu), using us`,
				`TODOMUX_DONE_LINGER: "-1" isn't valid (a whole number of seconds from 0 to 60), using 2`,
			},
			map[string]string{"date_format": "us", "mouse": "false"},
		},
		{
			"a bad line under a good variable", `{"number_style": "big"}`, map[string]string{"TODOMUX_NUMBER_STYLE": "thin"},
			[]string{`number_style: "big" isn't valid (solid, thin or plain), using thin`}, map[string]string{"number_style": "thin"},
		},
		{
			"twice, good and bad", `{"number_style": "thin", "Number_Style": "big"}`, nil,
			[]string{`Number_Style: "big" isn't valid (solid, thin or plain), using thin`}, map[string]string{"number_style": "thin"},
		},
		{
			"what a terminal would obey", "{\"\\u001b[31mred\": 1, \"mouse\": \"\u009b2J\\u001b[2J\"}", nil,
			[]string{"red: not a setting todomux knows", `mouse: "2J\u001b[2J" isn't valid (true or false), using true`}, nil,
		},
		{
			"keys that aren't", `{"keys": ["a"]}`, nil,
			[]string{`keys: ["a"] isn't valid (action names with lists of keys, such as {"task.add": ["a", "n"]}), using the standard keys`}, nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			maps.Copy(h.env, tt.env)
			s, got := ignored(t, h, tt.file)
			if !slices.Equal(got, tt.want) {
				t.Errorf("ignored:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
			for key, want := range tt.values {
				if got := valueOf(s, key); got != want {
					t.Errorf("%s = %s, want %s", key, got, want)
				}
			}

			var warnings strings.Builder
			for _, w := range tt.want {
				where := "config file " + h.configFile() + ": "
				if strings.HasPrefix(w, "TODOMUX_") {
					where = "environment variable "
				}
				warnings.WriteString("Warning: " + where + w + "\n")
			}
			r := h.run("config", "path")
			if r.code != 0 || r.stderr != warnings.String() || !strings.HasPrefix(r.stdout, "config: ") {
				t.Errorf("a command: %+v, want it to work and to warn\n%s", r, warnings.String())
			}
			if got := readFile(t, h.configFile()); got != tt.file {
				t.Errorf("the file was changed to %s", got)
			}
		})
	}
}

// TestOneBadBinding shows that a bad entry of keys costs only itself.
func TestOneBadBinding(t *testing.T) {
	h := newHarness(t)
	s, got := ignored(t, h, `{"mouse": 3, "keys": {
		"task.add": ["n"], "task.frobnicate": ["f"], "task.open": "O", "Task.Delete": ["hyperspace+d"],
		"task.edit": ["space"], "app.quit": ["Q"], "widget.zoom": null, "column.resize": [1]}, "zzz": 1}`)
	want := []string{
		"mouse: 3 isn't valid (true or false), using true",
		"keys: task.frobnicate: not an action todomux knows (the names are in docs/keys.md at github.com/dsrosen6/todomux)",
		`keys: task.open: "O" isn't valid (a list of keys, such as ["a", "n"]), using o`,
		`keys: Task.Delete: unknown key "hyperspace+d": bad modifier "hyperspace", using d, delete`,
		`keys: task.edit: "space" in checklist is already bound to task.toggle-check, using enter, e`,
		`keys: widget.zoom: null isn't valid (a list of keys, such as ["a", "n"]), using z`,
		`keys: column.resize: [1] isn't valid (a list of keys, such as ["a", "n"]), using no key`,
		"zzz: not a setting todomux knows",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ignored:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := s.Config().Keys, (map[string][]string{"task.add": {"n"}, "app.quit": {"Q"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	stack := []keymap.Context{keymap.Checklist, keymap.List, keymap.Widget, keymap.Canvas, keymap.Global}
	for action, want := range map[keymap.Action][]string{keymap.AddTask: {"n"}, keymap.OpenTask: {"o"}, keymap.DeleteTask: {"d", "delete"}} {
		if got := s.Config().Bindings.KeysFor(action, stack); !slices.Equal(got, want) {
			t.Errorf("keys of %s = %q, want %q", action, got, want)
		}
	}
}

// TestKeysPageExamples shows that what docs/keys.md gives as a config file
// binds its keys, on top of either keymap, and that the page is where an
// unknown action's problem says it is.
func TestKeysPageExamples(t *testing.T) {
	page := readFile(t, "../../docs/keys.md")
	examples := strings.Split(page, "```json\n")[1:]
	if len(examples) == 0 {
		t.Fatal("the page has no example")
	}
	var files []string
	for _, e := range examples {
		file, _, _ := strings.Cut(e, "```")
		files = append(files, file, strings.Replace(file, "{", `{"keymap": "vim",`, 1))
	}
	for _, file := range files {
		var want struct{ Keys map[string][]string }
		if err := json.Unmarshal([]byte(file), &want); err != nil || len(want.Keys) == 0 {
			t.Fatalf("%s\nsets no keys: %v", file, err)
		}
		s, got := ignored(t, newHarness(t), file)
		if len(got) > 0 {
			t.Errorf("%s\nhas problems: %q", file, got)
		}
		for action, keys := range want.Keys {
			var bound []string
			for _, b := range s.Config().Bindings.Bindings() {
				if seq := b.Sequence(); string(b.Action) == action && !slices.Contains(bound, seq) {
					bound = append(bound, seq)
				}
			}
			slices.Sort(bound)
			slices.Sort(keys)
			if !slices.Equal(bound, keys) {
				t.Errorf("%s has the keys %q, want the example's %q", action, bound, keys)
			}
		}
	}

	h := newHarness(t)
	if _, got := ignored(t, h, `{"keys": {"task.ad": ["n"]}}`); len(got) != 1 || !strings.Contains(got[0], "docs/keys.md at github.com/dsrosen6/todomux") {
		t.Errorf("a misspelt action: %q, want it to say where the names are", got)
	}
}

func TestSettingsProblemsNameTheFile(t *testing.T) {
	h := newHarness(t)
	s, _ := ignored(t, h, `{}`)
	if got := s.Problems(); got.File != "config.json" || got.Path != "~/.config/todomux/config.json" || len(got.List) != 0 {
		t.Errorf("problems = %+v", got)
	}
	other := t.TempDir() + "/mine.json"
	h.writeConfig(other, `{}`)
	wantSuccess(t, h.run("--config", other))
	if got := h.tuiOpts.Settings.Problems(); got.File != "mine.json" || got.Path != other {
		t.Errorf("problems = %+v, want the file given", got)
	}
}

func TestRemoveLines(t *testing.T) {
	tests := []struct{ name, file, want string }{
		{
			"only what is bad",
			`{"zoom": {"a": [1, 2]}, "token": "hunter2-and-then-some", "number_style": "big", "Date_Format": "us", "keys": {"task.ad": ["x"], "task.add": ["n"]}, "browser_size": "full", "colour": "red"}`,
			"{\n  \"token\": \"hunter2-and-then-some\",\n  \"Date_Format\": \"us\",\n  \"keys\": {\n    \"task.add\": [\n      \"n\"\n    ]\n  },\n  \"browser_size\": \"full\"\n}\n",
		},
		{"the last of keys", `{"mouse": false, "keys": {"task.ad": ["x"]}}`, "{\n  \"mouse\": false\n}\n"},
		{"all there is", `{"colour": "red"}`, "{}\n"},
		{"a bad one beside a good one of the same name", `{"mouse": false, "mouse": "maybe"}`, "{\n  \"mouse\": false\n}\n"},
		{"nothing bad", `{"mouse":false}`, `{"mouse":false}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.env["TODOMUX_TIME_FORMAT"] = "never"
			s, _ := ignored(t, h, tt.file)
			before := s.Config()
			if err := s.RemoveLines(linesOf(s.Problems())); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, h.configFile()); got != tt.want {
				t.Errorf("file =\n%s\nwant\n%s", got, tt.want)
			}
			// The variable is still there.
			if got := texts(s.Problems()); len(got) != 1 || !strings.HasPrefix(got[0], "TODOMUX_TIME_FORMAT") {
				t.Errorf("still ignored: %q, want the variable", got)
			}
			if !reflect.DeepEqual(s.Config(), before) {
				t.Errorf("the settings in use changed: %+v, were %+v", s.Config(), before)
			}
			if strings.Contains(tt.want, "token") && fileMode(t, h.configFile()) != 0o600 {
				t.Error("others can read the file with the token")
			}
		})
	}
}

// TestRemoveLinesAfterAnEdit shows that a line put right, or made wrong,
// since the user was shown the problems stays.
func TestRemoveLinesAfterAnEdit(t *testing.T) {
	h := newHarness(t)
	s, _ := ignored(t, h, `{"number_style": "big", "mouse": "maybe", "colour": "red", "keys": {"task.open": ["n"], "task.add": ["n"]}}`)
	shown := linesOf(s.Problems())
	if len(shown) != 4 {
		t.Fatalf("problems = %v, want 4", s.Problems())
	}
	h.writeConfig(h.configFile(), `{"number_style": "thin", "mouse":   "maybe", "colour": "blue", "keys": {"task.open": ["n"], "task.add": ["N"]}}`)
	if err := s.RemoveLines(shown); err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	for l := range strings.FieldsSeq(readFile(t, h.configFile())) {
		file.WriteString(l)
	}
	if want := `{"number_style":"thin","colour":"blue","keys":{"task.open":["n"],"task.add":["N"]}}`; file.String() != want {
		t.Errorf("file = %s, want %s", file.String(), want)
	}
	if got := valueOf(s, "number_style"); got != "thin" {
		t.Errorf("number_style = %s, want the file's", got)
	}
	if got := texts(s.Problems()); !slices.Equal(got, []string{"colour: not a setting todomux knows"}) {
		t.Errorf("ignored now: %q, want the new line", got)
	}
}

func TestRemoveLinesFails(t *testing.T) {
	h := newHarness(t)
	s, want := ignored(t, h, `{"number_style": "big"}`)
	for _, broken := range []string{`{"number_style": "big"`, `{"number_style": "big", "token": "hunter2 hunter2"}`} {
		h.writeConfig(h.configFile(), broken)
		err := s.RemoveLines(linesOf(s.Problems()))
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("RemoveLines = %v, want an error without the token", err)
		}
		if got := readFile(t, h.configFile()); got != broken {
			t.Errorf("file = %s, want it left alone", got)
		}
		if got := texts(s.Problems()); !slices.Equal(got, want) {
			t.Errorf("ignored = %q, want %q as before", got, want)
		}
	}
	// A pipe, such as a shell's <(…), would be waited for if read again.
	if err := errors.Join(os.Remove(h.configFile()), syscall.Mkfifo(h.configFile(), 0o600)); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveLines(linesOf(s.Problems())); err == nil {
		t.Error("RemoveLines from a pipe: no error")
	}
	if err := os.Remove(h.configFile()); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() == 0 {
		return
	}
	h.writeConfig(h.configFile(), `{"number_style": "big"}`)
	dir := strings.TrimSuffix(h.configFile(), "/config.json")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if err := s.RemoveLines(linesOf(s.Problems())); err == nil {
		t.Error("RemoveLines in a directory that can't be written: no error")
	}
}

// TestUnknownSettingIsNotQuoted shows that the value of a setting todomux
// doesn't know is never shown: it may be a token with its name mistyped.
func TestUnknownSettingIsNotQuoted(t *testing.T) {
	h := newHarness(t)
	s, _ := ignored(t, h, `{"tokn": "hunter2"}`)
	out := h.run("config", "show").stdout + h.run("config", "path").stderr + strings.Join(texts(s.Problems()), "")
	if strings.Contains(out, "hunter2") || !strings.Contains(out, "tokn") {
		t.Errorf("shown: %s, want the name without the value", out)
	}
}

// TestSetReplacesABadLine shows the Settings menu putting right what is
// ignored.
func TestSetReplacesABadLine(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_DATE_FORMAT"] = "long" // ignored, so the menu isn't bound by it
	s, _ := ignored(t, h, `{"number_style": "big", "mouse": false}`)
	for _, kv := range [][2]string{{"number_style", "solid"}, {"date_format", "eu"}} {
		if _, err := s.Set(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
		if got := valueOf(s, kv[0]); got != kv[1] {
			t.Errorf("%s = %s, want %s", kv[0], got, kv[1])
		}
	}
	if got, want := texts(s.Problems()), []string{`TODOMUX_DATE_FORMAT: "long" isn't valid (iso, us or eu), using eu`}; !slices.Equal(got, want) {
		t.Errorf("ignored = %q, want %q", got, want)
	}
	if got := valueOf(s, "mouse"); got != "false" {
		t.Errorf("mouse = %s, want the file's", got)
	}
}

func TestConfigShowMarksBadLines(t *testing.T) {
	h := newHarness(t)
	h.env["TODOMUX_MOUSE"] = "maybe"
	h.env["TODOMUX_NUMBER_STYLE"] = "huge"
	h.writeConfig(h.configFile(), `{"number_style": "big", "colour": "red", "keys": {"task.ad": ["x"], "task.add": ["n"]}, "date_format": "us"}`)
	r := h.run("config", "show")
	wantSuccess(t, r) // and no warnings beside the marks
	got := squeeze(r.stdout)
	for _, want := range []string{
		`number_style solid (default; ignored in file: "big" isn't valid (solid, thin or plain); ignored in TODOMUX_NUMBER_STYLE: "huge" isn't valid (solid, thin or plain))`,
		`mouse true (default; ignored in TODOMUX_MOUSE: "maybe" isn't valid (true or false))`,
		`keys {"task.add":["n"]} (file)`,
		"date_format us (file)",
		"colour ignored (file: not a setting todomux knows)",
		"keys: task.ad ignored (file: not an action todomux knows (the names are in docs/keys.md at github.com/dsrosen6/todomux))",
	} {
		if !slices.Contains(strings.Split(got, "\n"), want) {
			t.Errorf("config show has no line\n%s\nin\n%s", want, got)
		}
	}
}

// TestCommandsWarnOnStderr shows that commands do their work, with stdout
// as ever, and that completing a name stays silent.
func TestCommandsWarnOnStderr(t *testing.T) {
	h := newHarness(t)
	createCollections(t, h.service(h.defaultDB()), "Work")
	h.writeConfig(h.configFile(), `{"colour": "red"}`)
	warning := "Warning: config file " + h.configFile() + ": colour: not a setting todomux knows\n"
	for _, args := range [][]string{{"add", "Milk"}, {"show", "-c", "Work", "--json"}} {
		r := h.run(args...)
		if r.code != 0 || r.stderr != warning || strings.Contains(r.stdout, "colour") {
			t.Errorf("%v: %+v, want it to work and warn once", args, r)
		}
	}
	h.stdin = strings.NewReader("")
	if r := h.run("mcp"); r.stdout != "" || r.stderr != warning {
		t.Errorf("mcp: %+v, want the warning on stderr alone", r)
	}
	if r := h.run("__complete", "add", "-c", ""); !strings.HasPrefix(r.stdout, "Work\n") || strings.Contains(r.stdout+r.stderr, "colour") {
		t.Errorf("completion: %+v, want Work and no warning", r)
	}
	if h.run(); h.tuiOpts.Settings == nil {
		t.Error("the app didn't start")
	}
}
