package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// script writes a program that runs body, and returns its path.
func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "xdg-open")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenerOnlyWhereThereIsABrowser(t *testing.T) {
	for _, tt := range []struct {
		name, goos string
		env        map[string]string
		has        string // the program that is installed
		want       bool
	}{
		{"X11", "linux", map[string]string{"DISPLAY": ":0"}, "xdg-open", true},
		{"Wayland", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "xdg-open", true},
		{"no display", "linux", nil, "xdg-open", false},
		{"no opener", "linux", map[string]string{"DISPLAY": ":0"}, "", false},
		{"SSH", "linux", map[string]string{"DISPLAY": ":0", "SSH_CONNECTION": "10.0.0.1 1 10.0.0.2 22"}, "xdg-open", false},
		{"SSH terminal", "linux", map[string]string{"DISPLAY": ":0", "SSH_TTY": "/dev/pts/1"}, "xdg-open", false},
		{"Mac", "darwin", nil, "open", true},
		{"Mac over SSH", "darwin", map[string]string{"SSH_CLIENT": "10.0.0.1 1 22"}, "open", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			open := Opener(tt.goos,
				func(k string) (string, bool) { v, ok := tt.env[k]; return v, ok },
				func(name string) (string, error) {
					if name != tt.has {
						return "", exec.ErrNotFound
					}
					return "/bin/" + name, nil
				})
			if got := open != nil; got != tt.want {
				t.Errorf("has an opener: %v, want %v", got, tt.want)
			}
		})
	}
}

// The address reaches the opener whole, as one argument, whatever is in it.
func TestOpenGivesOneArgument(t *testing.T) {
	dir := t.TempDir()
	got := filepath.Join(dir, "got")
	path := script(t, `printf '%s|' "$#" "$@" > '`+got+`'; echo out; echo err >&2`)
	open := Opener("linux", func(k string) (string, bool) { return ":0", k == "DISPLAY" },
		func(string) (string, error) { return path, nil })
	address := `https://example.com/?a="b"&c='d';touch ` + dir + "/ran;$(touch " + dir + "/ran)&touch " + dir + "/ran"
	if err := open(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := "1|" + address + "|"; string(b) != want {
		t.Errorf("the opener got %q, want %q", b, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
		t.Error("something in the address ran")
	}
}

func TestOpenSaysWhatFailed(t *testing.T) {
	err := run(t.Context(), time.Minute, script(t, "exit 3"), "https://example.com")
	if err == nil || !strings.Contains(err.Error(), "xdg-open: exit status 3") {
		t.Errorf("error = %v", err)
	}
	if err := run(t.Context(), time.Minute, filepath.Join(t.TempDir(), "gone"), "https://example.com"); err == nil {
		t.Error("no error for an opener that isn't there")
	}
}

// An opener that stays, as some do while the browser is open, isn't waited for.
func TestOpenDoesntWaitForTheBrowser(t *testing.T) {
	path := script(t, "sleep 5")
	start := time.Now()
	if err := run(t.Context(), 50*time.Millisecond, path, "https://example.com"); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("it took %v", d)
	}
}
