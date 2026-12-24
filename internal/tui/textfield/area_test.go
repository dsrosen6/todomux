package textfield_test

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

func TestWrap(t *testing.T) {
	tests := []struct {
		s     string
		width int
		want  []string
	}{
		{"", 10, []string{""}},
		{"short", 10, []string{"short"}},
		{"one\ntwo\n\nfour", 10, []string{"one", "two", "", "four"}},
		{"line\r\nbreaks", 10, []string{"line", "breaks"}},
		{"the quick brown fox", 10, []string{"the quick ", "brown fox"}},
		{"the quick brown fox", 9, []string{"the quick ", "brown fox"}},
		{"abcdefghijkl", 5, []string{"abcde", "fghij", "kl"}},
		{"a abcdefghij", 5, []string{"a ", "abcde", "fghij"}},
		{"no wrap at all", 0, []string{"no wrap at all"}},
		{"日本語の文章", 4, []string{"日本", "語の", "文章"}},
	}
	for _, tt := range tests {
		if got := textfield.Wrap(tt.s, tt.width); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Wrap(%q, %d) = %q, want %q", tt.s, tt.width, got, tt.want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	tests := map[string]string{
		"":              "",
		"one":           "one",
		"one\ntwo":      "one …",
		"one\n":         "one",
		"one\n  \n":     "one",
		"one\r\ntwo":    "one …",
		"\nafter blank": " …",
	}
	for s, want := range tests {
		if got := textfield.FirstLine(s); got != want {
			t.Errorf("FirstLine(%q) = %q, want %q", s, got, want)
		}
	}
}

func TestAreaKeys(t *testing.T) {
	tests := []struct {
		start string
		keys  []string
		want  string
	}{
		{"", []string{"a", "enter", "b"}, "a\nb"},
		{"ab\ncd", []string{"backspace", "backspace", "backspace"}, "ab"},
		{"ab\ncd", []string{"home", "x"}, "ab\nxcd"},
		{"ab\ncd", []string{"up", "end", "x"}, "abx\ncd"},
		{"ab\ncd", []string{"up", "home", "down", "x"}, "ab\nxcd"},
		{"abcd\nx", []string{"up", "y"}, "aybcd\nx"},
		{"ab", []string{"up", "down", "c"}, "abc"},
		{"ab", []string{"left", "left", "delete", "x"}, "xb"},
		{"ab", []string{"ctrl+a"}, "ab"},
	}
	for _, tt := range tests {
		a := textfield.NewArea(tt.start)
		a.View(20)
		for _, k := range tt.keys {
			a.Key(tuitest.Key(t, k))
		}
		if got := a.Value(); got != tt.want {
			t.Errorf("%q then %q = %q, want %q", tt.start, tt.keys, got, tt.want)
		}
	}
}

func TestAreaMovesThroughWrappedRows(t *testing.T) {
	// "the quick " and "brown fox" at width 10: up from the end of the
	// second row lands in the first, at the same column.
	a := textfield.NewArea("the quick brown fox")
	a.View(10)
	if got := a.CursorRow(); got != 1 {
		t.Fatalf("CursorRow = %d, want 1", got)
	}
	a.Key(tuitest.Key(t, "up"))
	a.Key(tuitest.Key(t, "x"))
	if got, want := a.Value(), "the quickx brown fox"; got != want {
		t.Errorf("after up and x, value = %q, want %q", got, want)
	}
}

func TestAreaPasteKeepsLineBreaks(t *testing.T) {
	a := textfield.NewArea("a")
	a.Paste("b\r\nc\rd")
	if got, want := a.Value(), "ab\nc\nd"; got != want {
		t.Errorf("after paste, value = %q, want %q", got, want)
	}
}

func TestAreaDeleteWord(t *testing.T) {
	tests := []struct{ start, want string }{
		{"big shop", "big "},
		{"one\ntwo", "one\n"},
		{"one\n", "one"},
		{"one\n  ", "one\n"},
	}
	for _, tt := range tests {
		a := textfield.NewArea(tt.start)
		a.Delete(keymap.DeleteWord)
		if got := a.Value(); got != tt.want {
			t.Errorf("DeleteWord on %q = %q, want %q", tt.start, got, tt.want)
		}
	}
}

func TestAreaDeleteToStart(t *testing.T) {
	tests := []struct {
		start string
		left  int
		want  string
	}{
		{"big shop", 0, ""},
		{"one\ntwo three", 0, "one\n"},
		{"one\ntwo three", 5, "one\nthree"},
		{"one\n", 0, "one\n"}, // the line has nothing before the cursor
		{"one\ntwo", 4, "\ntwo"},
	}
	for _, tt := range tests {
		a := textfield.NewArea(tt.start)
		a.View(4) // wrapping makes no other line
		for range tt.left {
			a.Key(tuitest.Key(t, "left"))
		}
		a.Delete(keymap.DeleteToStart)
		if got := a.Value(); got != tt.want {
			t.Errorf("%q, %d from the end = %q, want %q", tt.start, tt.left, got, tt.want)
		}
	}
}

func TestAreaView(t *testing.T) {
	tests := []struct {
		start string
		keys  []string
		width int
		want  []string
	}{
		{"ab\ncd", nil, 5, []string{"ab", "cd "}},
		{"ab\ncd", []string{"up"}, 5, []string{"ab ", "cd"}},
		// The cursor after a full row starts a line of its own.
		{"abcde", nil, 5, []string{"abcde", " "}},
		{"", nil, 5, []string{" "}},
		// The space a row breaks at hangs past the width and isn't drawn,
		// on the cursor's row either.
		{"the quick brown fox", nil, 9, []string{"the quick", "brown fox", " "}},
		{"the quick brown fox", []string{"up", "up", "home"}, 9, []string{"the quick", "brown fox"}},
	}
	for _, tt := range tests {
		a := textfield.NewArea(tt.start)
		a.View(tt.width)
		for _, k := range tt.keys {
			a.Key(tuitest.Key(t, k))
		}
		lines := a.View(tt.width)
		for i, l := range lines {
			lines[i] = ansi.Strip(l)
		}
		if !reflect.DeepEqual(lines, tt.want) {
			t.Errorf("%q then %q at %d: View = %q, want %q", tt.start, tt.keys, tt.width, lines, tt.want)
		}
		if r := a.CursorRow(); r < 0 || r >= len(lines) {
			t.Errorf("%q: CursorRow = %d, outside the %d lines drawn", tt.start, r, len(lines))
		}
	}
}
