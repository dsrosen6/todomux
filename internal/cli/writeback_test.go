package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetConfigKeyTouchesOnlyThatKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	before := `{"keys": {"task.add": ["n", "+"]}, "week_start": "monday", "db": "/data/my.db"}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := setConfigKey(path, "week_start", "sunday"); err != nil {
		t.Fatal(err)
	}
	if err := setConfigKey(path, "mouse", false); err != nil {
		t.Fatal(err)
	}
	want := `{
  "keys": {
    "task.add": [
      "n",
      "+"
    ]
  },
  "week_start": "sunday",
  "db": "/data/my.db",
  "mouse": false
}
`
	if got := readFile(t, path); got != want {
		t.Errorf("file =\n%s\nwant (other keys and their order kept)\n%s", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("permissions = %v, want the file's own 0600 kept", perm)
	}
	wantOnlyFile(t, path)
}

// TestSetConfigKeyHidesToken shows that a file with a token in it becomes
// its owner's alone, whichever key is written.
func TestSetConfigKeyHidesToken(t *testing.T) {
	for _, tt := range []struct {
		name, before, key string
		want              os.FileMode
	}{
		{"token added", `{"mouse": true}`, "token", 0o600},
		{"file made", "", "token", 0o600},
		{"code added", `{"mouse": true}`, "server", 0o600},
		{"code there already", `{"server": "todomux_abc"}`, "keymap", 0o600},
		{"token there already", `{"token": "abc"}`, "keymap", 0o600},
		{"token under another case", `{"Token": "abc"}`, "keymap", 0o600},
		{"empty token", `{"token": ""}`, "keymap", 0o644},
		{"no token", `{}`, "keymap", 0o644},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if tt.before != "" {
				if err := os.WriteFile(path, []byte(tt.before), 0o644); err != nil {
					t.Fatal(err)
				}
				// A strict umask, such as 0077, takes some of these away.
				if err := os.Chmod(path, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := setConfigKey(path, tt.key, "standard"); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != tt.want {
				t.Errorf("permissions = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSetConfigKeyCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux", "config.json") // the directory is missing too
	if err := setConfigKey(path, "dim_unfocused", true); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), "{\n  \"dim_unfocused\": true\n}\n"; got != want {
		t.Errorf("file = %q, want only the key set: %q", got, want)
	}
	wantOnlyFile(t, path)
}

func TestSetConfigKeyEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setConfigKey(path, "number_style", "plain"); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), "{\n  \"number_style\": \"plain\"\n}\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestSetConfigKeyFailureLeavesFile(t *testing.T) {
	t.Run("damaged file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		damaged := `{"week_start": "monday",`
		if err := os.WriteFile(path, []byte(damaged), 0o644); err != nil {
			t.Fatal(err)
		}
		err := setConfigKey(path, "week_start", "sunday")
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("error = %v, want one naming %s", err, path)
		}
		if got := readFile(t, path); got != damaged {
			t.Errorf("file = %q, want it untouched", got)
		}
		wantOnlyFile(t, path)
	})
	t.Run("not an object", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(`["week_start"]`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := setConfigKey(path, "week_start", "sunday"); err == nil {
			t.Fatal("no error writing a key into a JSON array")
		}
	})
	t.Run("unwritable directory", func(t *testing.T) {
		dir := t.TempDir()
		blocker := filepath.Join(dir, "todomux")
		if err := os.WriteFile(blocker, nil, 0o644); err != nil { // a file where the directory should be
			t.Fatal(err)
		}
		if err := setConfigKey(filepath.Join(blocker, "config.json"), "mouse", false); err == nil {
			t.Fatal("no error writing under a file")
		}
	})
}

func TestRemoveConfigKey(t *testing.T) {
	for _, tt := range []struct{ name, before, after string }{
		{"one of several", `{"keys": {"b": ["x"], "a": []}, "server": "x", "mouse": true}`, "{\n  \"keys\": {\n    \"b\": [\n      \"x\"\n    ],\n    \"a\": []\n  },\n  \"mouse\": true\n}\n"},
		{"in another case", `{"Server": "x"}`, "{}\n"},
		{"not there", `{"mouse":true}`, `{"mouse":true}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := removeConfigKey(path, "server"); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, path); got != tt.after {
				t.Errorf("file = %q, want %q", got, tt.after)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Errorf("mode = %v, want it kept", got)
			}
			wantOnlyFile(t, path)
		})
	}
	t.Run("no file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := removeConfigKey(path, "server"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Error("a file was made")
		}
	})
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// wantOnlyFile fails the test if anything but path is in its directory,
// such as a temporary file left by the atomic write.
func wantOnlyFile(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(path) {
			t.Errorf("found %s beside the config file", e.Name())
		}
	}
}

// TestEditConfigKeepsOthersChanges shows that what another program writes
// while a key is being set isn't lost.
func TestEditConfigKeepsOthersChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	tries := 0
	err := editConfig(path, func(entries []jsonEntry) ([]jsonEntry, bool) {
		if tries++; tries == 1 {
			if err := os.WriteFile(path, []byte(`{"date_format": "us"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return setEntry(entries, "mouse", []byte("false")), true
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), "{\n  \"date_format\": \"us\",\n  \"mouse\": false\n}\n"; got != want {
		t.Errorf("file = %q, want both changes: %q", got, want)
	}
	wantOnlyFile(t, path)
}

func TestWriteThroughDanglingLink(t *testing.T) {
	dir := t.TempDir()
	path, target := filepath.Join(dir, "link"), filepath.Join(dir, "files", "config.json")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := setConfigKey(path, "mouse", false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, target); !strings.Contains(got, "mouse") {
		t.Errorf("the file the link names = %q, want the key in it", got)
	}
}
