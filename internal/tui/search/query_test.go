package search_test

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/search"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

func TestQueryMatches(t *testing.T) {
	tests := []struct {
		query string
		texts []string
		want  bool
	}{
		{"", []string{"Milk"}, true},
		{"  ", []string{"Milk"}, true},
		{"milk", nil, false},
		// A straight run, anywhere, ignoring case.
		{"fix", []string{"prefix"}, true},
		{"FIX", []string{"Prefix"}, true},
		{"fix", []string{"Pre FIXED"}, true},
		// Letters in order within a word, from its first letter.
		{"appt", []string{"Dentist appointment"}, true},
		{"ten", []string{"patient"}, false},
		{"pnt", []string{"appointment"}, false},
		{"tppa", []string{"appointment"}, false},
		{"dapp", []string{"dentist appointment"}, false}, // across words
		{"appointments", []string{"appointment"}, false},
		{"bkp", []string{"pre-backup"}, true}, // after a hyphen is a word
		// Every word, in any order, each in any text.
		{"dent urgent", []string{"Call the dentist", "Urgent"}, true},
		{"urgent dent", []string{"Call the dentist", "Urgent"}, true},
		{"dent appt", []string{"Dentist appointment"}, true},
		{"dent milk", []string{"Call the dentist", "Urgent"}, false},
		{"dent dent", []string{"dentist"}, true},
		// Punctuation: only a straight run.
		{"12/18", []string{"12/18/2026"}, true},
		{"12/18", []string{"2026-12-18"}, false},
		{"1/8", []string{"12/18"}, false},
		{"v1.2", []string{"Ship v1.2.0"}, true},
		{"v1.2", []string{"v1x.2"}, false},
		{"a.t", []string{"appointment"}, false},
		{"[x]", []string{"Milk", "Tick [x] here"}, true},
		// Text that isn't ASCII.
		{"ÉCL", []string{"éclair"}, true},
		{"ér", []string{"éclair"}, true},
		{"ΟΔΟΣ", []string{"οδος"}, true},
		{"牛乳", []string{"低脂肪牛乳を買う"}, true},
		{"🎂", []string{"Order the 🎂"}, true},
		// Lines below the first count.
		{"second", []string{"first\nsecond"}, true},
	}
	for _, tt := range tests {
		if got := search.NewQuery(tt.query).Matches(tt.texts); got != tt.want {
			t.Errorf("%q matches %q = %v, want %v", tt.query, tt.texts, got, tt.want)
		}
	}
}

// marked returns the lines with the runes a search for query highlights
// in brackets.
func marked(query, value string, lines ...string) string {
	s := search.New(keymap.Standard(), func(t todo.Task) []string { return []string{t.Title} })
	s.Paste(query)
	marks := s.Marks(value, lines)
	var out []string
	for i, l := range lines {
		var b strings.Builder
		for j, r := range []rune(l) {
			if marks != nil && marks[i][j] {
				b.WriteString("[" + string(r) + "]")
			} else {
				b.WriteRune(r)
			}
		}
		out = append(out, b.String())
	}
	return strings.ReplaceAll(strings.Join(out, "|"), "][", "")
}

func TestMarks(t *testing.T) {
	tests := []struct {
		name, query, value string
		lines              []string
		want               string
	}{
		{"no search", "", "Milk", []string{"Milk"}, "Milk"},
		{"elsewhere", "eggs", "Milk", []string{"Milk"}, "Milk"},
		{"run", "fix", "Prefix it", []string{"Prefix it"}, "Pre[fix] it"},
		{"every run", "an", "banana", []string{"banana"}, "b[anan]a"},
		{"skipping", "appt", "An appointment", []string{"An appointment"}, "An [app]oin[t]ment"},
		{"two words", "mi 2%", "Milk 2%", []string{"Milk 2%"}, "[Mi]lk [2%]"},
		{"cut off", "dentist", "Call the dentist", []string{"Call the…"}, "Call the[…]"},
		{"partly cut off", "dentist", "Call the dentist", []string{"Call the den…"}, "Call the [den…]"},
		{"not cut off", "call", "Call the dentist", []string{"Call the…"}, "[Call] the…"},
		{"own ellipsis", "wait", "wait…", []string{"wait…"}, "[wait]…"},
		{"first line", "milk", "Shop\nmilk", []string{"Shop …"}, "Shop […]"},
		{"wrapped", "dentist", "Call the dentist\nnow", []string{"Call the", "den", "tist", "now"}, "Call the|[den]|[tist]|now"},
		{"wrapped and cut", "now", "Call the  dentist\r\nnow", []string{"Call the", "dentist…"}, "Call the|dentist[…]"},
		{"wide", "牛乳", "低脂肪牛乳を買う", []string{"低脂肪牛…"}, "低脂肪[牛…]"},
	}
	for _, tt := range tests {
		want := tt.want
		if got := marked(tt.query, tt.value, tt.lines...); got != want {
			t.Errorf("%s: %q in %q = %q, want %q", tt.name, tt.query, tt.value, got, want)
		}
	}
}

// A character of several runes is highlighted whole, so the line keeps
// its text and width.
func TestPaintKeepsCharactersWhole(t *testing.T) {
	for _, line := range []string{"cafe\u0301 au lait", "the 👩‍🍳 cooks", "牛乳を買う", "plain"} {
		n := len([]rune(line))
		for i := range n {
			marks := make([]bool, n)
			marks[i] = true
			got := search.Paint(line, 0, marks, lipgloss.NewStyle(), widget.Match(lipgloss.NewStyle()))
			if ansi.Strip(got) != line || ansi.StringWidth(got) != ansi.StringWidth(line) {
				t.Errorf("Paint(%q) with rune %d marked = %q", line, i, got)
			}
		}
	}
	marks := []bool{false, false, false, true} // the e, not its accent
	if got := search.Paint("cafe\u0301", 0, marks, lipgloss.NewStyle(), widget.Match(lipgloss.NewStyle())); !strings.Contains(got, "e\u0301") {
		t.Errorf("Paint split an accent from its letter: %q", got)
	}
}

func TestQueryScore(t *testing.T) {
	// Each text matches better than the one after it.
	tests := []struct {
		query string
		texts []string
	}{
		{"in", []string{"In", "In progress", "Check in", "Waiting", "Icon"}},
		{"follow up", []string{"Follow up", "Follow up later", "Up to follow", "Follow the pup"}},
		{"v1.2", []string{"v1.2", "v1.2.0", "Ship v1.2", "rev1.2"}},
	}
	for _, tt := range tests {
		q := search.NewQuery(tt.query)
		last := 0
		for i, text := range tt.texts {
			n, ok := q.Score(text)
			if !ok || !q.Matches([]string{text}) {
				t.Errorf("%q doesn't match %q", tt.query, text)
			}
			if i > 0 && n >= last {
				t.Errorf("%q scores %d on %q, not below %d on %q", tt.query, n, text, last, tt.texts[i-1])
			}
			last = n
		}
	}
	for _, text := range []string{"", "Winter", "Ni"} {
		if _, ok := search.NewQuery("in x").Score(text); ok {
			t.Errorf(`"in x" matches %q`, text)
		}
	}
}
