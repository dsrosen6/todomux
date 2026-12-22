// Package tuitest holds test helpers for the TUI packages: golden-file
// snapshots of rendered screens and key presses written the way the keymap
// writes them.
package tuitest

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var update = flag.Bool("update", false, "rewrite golden files")

// Golden compares a rendered screen with testdata/<name>.golden. The screen
// is compared as plain text: color and other styling are stripped, and so
// are trailing spaces on each line. Run the tests with -update to rewrite
// the files.
func Golden(t *testing.T, name, screen string) {
	t.Helper()
	File(t, filepath.Join("testdata", name+".golden"), Plain(screen))
}

// File compares got with the whole file at path, or rewrites the file with
// it when the tests run with -update.
func File(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading golden file (run with -update to create it): %v", err)
	}
	if got != string(want) {
		t.Errorf("got differs from %s (run with -update if the change is intended)\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

// Plain strips styling from a rendered screen and trailing spaces from its
// lines.
func Plain(screen string) string {
	lines := strings.Split(ansi.Strip(screen), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

// namedKeys maps the keymap's key names to Bubble Tea key codes.
var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"esc": tea.KeyEscape, "space": tea.KeySpace, "up": tea.KeyUp,
	"down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp,
	"pgdown": tea.KeyPgDown, "delete": tea.KeyDelete, "insert": tea.KeyInsert,
}

var modifiers = map[string]tea.KeyMod{
	"ctrl": tea.ModCtrl, "alt": tea.ModAlt, "shift": tea.ModShift,
}

// Key returns the key press for a key written as the keymap writes it
// ("a", "?", "space", "enter", "ctrl+w", "shift+up"). It fails the test if
// Bubble Tea would print the key differently, so a test can't press a key
// the keymap would never see.
func Key(t testing.TB, key string) tea.KeyPressMsg {
	t.Helper()
	var k tea.Key
	base := key
	if key != "+" {
		parts := strings.Split(key, "+")
		if strings.HasSuffix(key, "++") {
			parts = append(strings.Split(strings.TrimSuffix(key, "++"), "+"), "+")
		}
		base = parts[len(parts)-1]
		for _, m := range parts[:len(parts)-1] {
			mod, ok := modifiers[m]
			if !ok {
				t.Fatalf("tuitest.Key(%q): unknown modifier %q", key, m)
			}
			k.Mod |= mod
		}
	}
	if code, ok := namedKeys[base]; ok {
		k.Code = code
		if code == tea.KeySpace && k.Mod == 0 {
			k.Text = " "
		}
	} else {
		r := []rune(base)
		if len(r) != 1 {
			t.Fatalf("tuitest.Key(%q): unknown key", key)
		}
		k.Code = r[0]
		if k.Mod&^tea.ModShift == 0 {
			k.Text = base
		}
	}
	msg := tea.KeyPressMsg(k)
	if got := msg.String(); got != key {
		t.Fatalf("tuitest.Key(%q) prints as %q", key, got)
	}
	return msg
}

// Text returns the key presses that type s.
func Text(t testing.TB, s string) []tea.KeyPressMsg {
	t.Helper()
	var keys []tea.KeyPressMsg
	for _, r := range s {
		name := string(r)
		if r == ' ' {
			name = "space"
		}
		keys = append(keys, Key(t, name))
	}
	return keys
}
