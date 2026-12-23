package widget

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestCommands(t *testing.T) {
	quote := func(c string) string { return "'" + c + "'" }
	for _, c := range []struct{ in, want string }{
		{"no collections yet: run `todomux` to create one", "no collections yet: run 'todomux' to create one"},
		{"run `todomux serve restart` and `todomux serve code`", "run 'todomux serve restart' and 'todomux serve code'"},
		{"`todomux serve code` prints it", "'todomux serve code' prints it"},
		{"nothing marked", "nothing marked"},
		{"one ` alone", "one ` alone"},
		{"`a` and ` alone", "'a' and ` alone"},
		{"", ""},
	} {
		if got := Commands(c.in, quote); got != c.want {
			t.Errorf("Commands(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got, want := Unmarked("run `todomux serve restart` now"), "run todomux serve restart now"; got != want {
		t.Errorf("Unmarked = %q, want %q", got, want)
	}
}

func TestMessageColorsCommandsAndResumesItsOwn(t *testing.T) {
	got := Message(Warning, "run `todomux serve restart` now")
	want := Warning.Render("run ") + Accent.Render("todomux serve restart") + Warning.Render(" now")
	if got != want {
		t.Errorf("Message = %q, want %q", got, want)
	}
	if got, want := Message(nil, "run `todomux`"), "run "+Accent.Render("todomux"); got != want {
		t.Errorf("Message without a look = %q, want %q", got, want)
	}
	if w := ansi.StringWidth(Message(Good, "run `todomux serve restart` now")); w != len("run todomux serve restart now") {
		t.Errorf("width = %d, counting the marks", w)
	}
}

// WholeWordLines never breaks at a hyphen, and breaks a word that is longer
// than a line where it must.
func TestWholeWordLines(t *testing.T) {
	const s = "the file at /my-to-do/list-one.json: run `chmod 600 /my-to-do/list-one.json` now"
	for width, want := range map[int][]string{
		26: {"the file at", "/my-to-do/list-one.json:", "run chmod 600", "/my-to-do/list-one.json", "now"},
		12: {"the file at", "/my-to-do/li", "st-one.json:", "run chmod", "600", "/my-to-do/li", "st-one.json", "now"},
	} {
		lines := WholeWordLines(Faint, s, width)
		for i, l := range lines {
			lines[i] = ansi.Strip(l)
		}
		if !reflect.DeepEqual(lines, want) {
			t.Errorf("width %d: lines %q, want %q", width, lines, want)
		}
	}
	want := []string{Faint.Render("run ") + Accent.Render("chmod"), Accent.Render("a-b-c-d") + Faint.Render(" now")}
	if got := WholeWordLines(Faint, "run `chmod a-b-c-d` now", 11); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestMessageLinesWrapWithoutTheMarks(t *testing.T) {
	s := "on the server, update todomux, then run `todomux serve restart` and `todomux serve code`, and put the code it prints here"
	for _, width := range []int{10, 20, 30, 37, 44, 80} {
		lines := MessageLines(Faint, s, width)
		plain := make([]string, len(lines))
		for i, l := range lines {
			plain[i] = ansi.Strip(l)
			if w := ansi.StringWidth(l); w > width {
				t.Errorf("width %d: line %q is %d wide", width, plain[i], w)
			}
		}
		if want := strings.Split(ansi.Wrap(Unmarked(s), width, ""), "\n"); !reflect.DeepEqual(plain, want) {
			t.Errorf("width %d: lines %q, want %q", width, plain, want)
		}
	}
	// A command broken over two lines is in the accent color on both, and
	// the text after it in the message's own.
	lines := MessageLines(Faint, "then run `todomux serve restart` now", 22)
	want := []string{
		Faint.Render("then run ") + Accent.Render("todomux serve"),
		Accent.Render("restart") + Faint.Render(" now"),
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}
