//go:build unix

package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/cli"
)

// TestConfigWarnings shows what is warned of though it is in use: by a
// command, which works all the same, and in the app, which can't remove it.
func TestConfigWarnings(t *testing.T) {
	const short = "shorter than 16 characters, so it may be guessed ('openssl rand -hex 32' makes a good one)"
	readable := func(what string) string {
		return "config file FILE: it holds " + what + ", and others on this machine can read it ('chmod 600 ~/.config/todomux/config.json' keeps it to you)"
	}
	long, code := strings.Repeat("k", 16), setupCode(t)
	tests := []struct {
		name string
		// file is the config file, readable by others if open is set.
		file string
		open bool
		env  map[string]string
		args []string
		want []string
	}{
		{name: "a private file", file: `{"token": "` + long + `"}`},
		{name: "no secret in a file for all", file: `{"mouse": false, "token": "", "server": null}`, open: true},
		{name: "a token others can read", file: `{"token": "` + long + `"}`, open: true, want: []string{readable("a token")}},
		{name: "a code others can read", file: `{"server": "` + code + `"}`, open: true, args: []string{"--db", "~/tasks.db"}, want: []string{readable("a connection code")}},
		{name: "both, under another case", file: `{"Token": "` + long + `", "server": "` + code + `"}`, open: true, args: []string{"--db", "~/tasks.db"},
			want: []string{readable("a token and a connection code")}},
		{name: "a short token", file: `{"token": "` + long[1:] + `"}`, want: []string{"config file FILE: token: " + short}},
		{name: "a short token in a variable", file: `{}`, env: map[string]string{"TODOMUX_TOKEN": long[1:]}, want: []string{"environment variable TODOMUX_TOKEN: " + short}},
		{name: "no file at a named path", args: []string{"--config", "~/nope.json"}, want: []string{"config file ~/nope.json: there is no such file, using the defaults"}},
		{name: "no file at the usual path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.service(filepath.Join(h.home, "tasks.db"))
			for k, v := range tt.env {
				h.env[k] = v
			}
			if tt.file != "" {
				h.writeConfig(h.configFile(), tt.file)
			}
			if tt.open {
				if err := os.Chmod(h.configFile(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var flags []string
			for _, a := range tt.args {
				flags = append(flags, strings.Replace(a, "~", h.home, 1))
			}
			var want string
			for _, w := range tt.want {
				w = strings.ReplaceAll(w, "FILE", h.configFile())
				want += "Warning: " + strings.Replace(w, " ~/nope", " "+h.home+"/nope", 1) + "\n"
			}
			noSecret := func(s string) {
				t.Helper()
				if strings.Contains(s, "kkk") || strings.Contains(s, "todomux_") {
					t.Errorf("a secret is shown: %s", s)
				}
			}
			for _, args := range [][]string{{"add", "Milk"}, {"show", "--json"}, {"config", "path"}, {"config", "show"}} {
				r := h.run(append(args, flags...)...)
				if r.code != 0 || r.stderr != want || strings.Contains(r.stdout, "Warning: ") {
					t.Errorf("%v: %+v, want it to work and to warn\n%s", args, r, want)
				}
				noSecret(r.stdout + r.stderr)
			}
			h.stdin = strings.NewReader("")
			if r := h.run(append([]string{"mcp"}, flags...)...); r.code != 0 || r.stdout != "" || r.stderr != want {
				t.Errorf("mcp: %+v, want the warning on stderr alone", r)
			}

			if r := h.run(flags...); r.code != 0 || !h.tuiRan {
				t.Fatalf("the app: %+v, want it to start", r)
			}
			problems := h.tuiOpts.Settings.Problems()
			if len(problems.List) != len(tt.want) || len(linesOf(problems)) != 0 {
				t.Errorf("the app is given %q, want %d warnings and no line to remove", texts(problems), len(tt.want))
			}
			for _, p := range problems.List {
				if !p.Warning || p.Variable != (tt.env != nil) {
					t.Errorf("the app is given %+v, want a warning about the file or the variable", p)
				}
				noSecret(p.String())
			}
			if tt.file != "" {
				if err := h.tuiOpts.Settings.RemoveLines(linesOf(problems)); err != nil {
					t.Error(err)
				}
				if got := readFile(t, h.configFile()); got != tt.file {
					t.Errorf("the file is now %q, want it left alone", got)
				}
				if got := fileMode(t, h.configFile()); tt.open && got != 0o644 {
					t.Errorf("the file's permissions are now %v, want them left alone", got)
				}
			} else if _, err := os.Stat(filepath.Join(h.home, "nope.json")); err == nil {
				t.Error("a file was made at the path named")
			}
		})
	}
}

// TestNamedConfigFileIsMade shows the app making the config file that wasn't
// there when a setting is saved, which ends the warning.
func TestNamedConfigFileIsMade(t *testing.T) {
	h := newHarness(t)
	path := filepath.Join(h.home, "nope.json")
	h.run("--config", path)
	s := h.tuiOpts.Settings
	if got := s.Problems().List; len(got) != 1 {
		t.Fatalf("problems = %v, want the missing file", got)
	}
	if _, err := s.Set("date_format", "us"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path)
	if got := s.Problems().List; len(got) != 0 {
		t.Errorf("problems = %v, want none", got)
	}
	wantSuccess(t, h.run("config", "path", "--config", path))
}

// TestServeWarns shows a server that runs with a short token in a file that
// others can read.
func TestServeWarns(t *testing.T) {
	h := newHarness(t)
	h.writeConfig(h.configFile(), `{"token": "hunter2"}`)
	if err := os.Chmod(h.configFile(), 0o644); err != nil {
		t.Fatal(err)
	}
	r := h.serve("--listen", "127.0.0.1:0").stop()
	if r.code != 0 || strings.Count(r.stderr, "Warning: ") != 2 || strings.Contains(r.stdout+r.stderr, "hunter2") {
		t.Errorf("serve: %+v, want two warnings that show no secret", r)
	}
	wantIn(t, r.stderr, "it holds a token", "shorter than 16 characters")
}

// TestChangedFollowsWarnings shows an open app hearing that a warning came or
// went, so that its window follows, without that being an error.
func TestChangedFollowsWarnings(t *testing.T) {
	h := newHarness(t)
	follow(t, h, `{"token": "a-token-that-is-long"}`, func(f *follower) {
		holds := func(p cli.Problem) bool { return strings.Contains(p.Wrong, "it holds a token") }
		for _, tt := range []struct {
			mode os.FileMode
			want bool
		}{{0o640, true}, {0o600, false}} {
			if err := os.Chmod(h.configFile(), tt.mode); err != nil {
				t.Fatal(err)
			}
			f.wantChange(tt.mode.String())
			if got := f.s.Problems().List; slices.ContainsFunc(got, holds) != tt.want {
				t.Errorf("with %v, problems = %v", tt.mode, got)
			}
		}
	})
}
