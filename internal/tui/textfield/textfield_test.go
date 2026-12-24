package textfield_test

import (
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

func TestKeys(t *testing.T) {
	tests := []struct {
		start string
		keys  []string
		want  string
	}{
		{"", []string{"a", "space", "B"}, "a B"},
		{"abc", []string{"backspace"}, "ab"},
		{"abc", []string{"left", "backspace"}, "ac"},
		{"abc", []string{"home", "delete", "x"}, "xbc"},
		{"abc", []string{"home", "end", "d"}, "abcd"},
		{"abc", []string{"right", "right", "d"}, "abcd"},
		{"", []string{"backspace", "delete", "left"}, ""},
		{"ab", []string{"ctrl+a", "alt+b"}, "ab"},
	}
	for _, tt := range tests {
		f := textfield.New(tt.start)
		for _, k := range tt.keys {
			f.Key(tuitest.Key(t, k))
		}
		if got := f.Value(); got != tt.want {
			t.Errorf("%q then %q = %q, want %q", tt.start, tt.keys, got, tt.want)
		}
	}
}

func TestDeleteWord(t *testing.T) {
	tests := []struct{ start, want string }{
		{"big shop", "big "},
		{"big shop  ", "big "},
		{"one", ""},
		{"", ""},
	}
	for _, tt := range tests {
		f := textfield.New(tt.start)
		f.Delete(keymap.DeleteWord)
		if got := f.Value(); got != tt.want {
			t.Errorf("DeleteWord on %q = %q, want %q", tt.start, got, tt.want)
		}
	}
}

func TestDeleteToStart(t *testing.T) {
	tests := []struct {
		start string
		left  int
		want  string
	}{
		{"big shop", 0, ""},
		{"big shop", 4, "shop"},
		{"big shop", 8, "big shop"},
		{"", 0, ""},
	}
	for _, tt := range tests {
		f := textfield.New(tt.start)
		for range tt.left {
			f.Key(tuitest.Key(t, "left"))
		}
		f.Delete(keymap.DeleteToStart)
		if got := f.Value(); got != tt.want {
			t.Errorf("%q, %d from the end = %q, want %q", tt.start, tt.left, got, tt.want)
		}
		f.Paste("_") // the cursor is at the start
		if got := f.Value(); got != "_"+tt.want {
			t.Errorf("typing then gives %q, want %q", got, "_"+tt.want)
		}
	}
}

func TestPaste(t *testing.T) {
	f := textfield.New("a")
	f.Paste("b\nc")
	if got := f.Value(); got != "ab c" {
		t.Errorf("after paste, value = %q, want %q", got, "ab c")
	}
}

func TestViewScrollsToCursor(t *testing.T) {
	f := textfield.New("Groceries")
	if got := tuitest.Plain(f.View(5)); got != "ries\n" {
		t.Errorf("View(5) = %q, want the end of the text and room for the cursor", got)
	}
	f.Key(tuitest.Key(t, "home"))
	if got := tuitest.Plain(f.View(5)); got != "Groc…\n" {
		t.Errorf("View(5) at home = %q, want the start", got)
	}
}

// The cursor's character is always on screen, with some of what follows it.
func TestViewShowsWhatFollowsTheCursor(t *testing.T) {
	const text = "Call the dentist to move 木曜日's appointment to Friday"
	runes := []rune(text)
	for _, width := range []int{4, 10, 20} {
		f := textfield.New(text)
		for p := len(runes) - 1; p >= 0; p-- {
			f.Key(tuitest.Key(t, "left"))
			next := string(runes[p : p+1])
			if width >= 10 {
				next = string(runes[p:min(p+2, len(runes))])
			}
			if got := tuitest.Plain(f.View(width)); !strings.Contains(got, next) {
				t.Errorf("View(%d) at %d = %q, which lacks %q", width, p, got, next)
			}
		}
	}
}
