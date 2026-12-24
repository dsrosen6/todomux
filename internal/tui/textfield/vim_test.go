package textfield_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/tuitest"
)

// editor is a field with modes, as the app drives one.
type editor interface {
	textfield.Editor
	Key(tea.KeyPressMsg)
	Paste(string)
	Delete(keymap.Action)
	Value() string
}

// keysOf are the keys s is written for: characters, and others in angle
// brackets, such as <esc>. <lt> is <.
func keysOf(t *testing.T, s string) []tea.KeyPressMsg {
	t.Helper()
	var keys []tea.KeyPressMsg
	for s != "" {
		if name, rest, ok := strings.Cut(strings.TrimPrefix(s, "<"), ">"); ok && s[0] == '<' {
			s = rest
			if name == "lt" {
				keys = append(keys, tuitest.Text(t, "<")...)
			} else {
				keys = append(keys, tuitest.Key(t, name))
			}
			continue
		}
		r := []rune(s)[0]
		keys = append(keys, tuitest.Text(t, string(r))...)
		s = s[len(string(r)):]
	}
	return keys
}

func press(t *testing.T, e editor, keys string) {
	t.Helper()
	for _, k := range keysOf(t, keys) {
		e.Key(k)
	}
}

// at is e's text with | before the cursor, found by typing it.
func at(t *testing.T, e editor) string {
	t.Helper()
	if e.Mode() != textfield.Insert {
		press(t, e, "<esc><esc>i")
	}
	press(t, e, "|")
	return e.Value()
}

func field(m *textfield.Memory, text string) editor {
	f := textfield.New(text)
	f.SetModes(m)
	return &f
}

func area(m *textfield.Memory, text string) editor {
	a := textfield.NewArea(text)
	a.SetModes(m)
	return &a
}

// The texts most commands are tried on.
const (
	line   = "one two, three"
	lines  = "one two\n  three\n\nfour"
	blanks = "\n\n\nb c"
)

// vimCommands are texts, what is pressed in normal mode at their start, and
// what comes of it, with | before the cursor: all as in Neovim (0.13, with
// startofline).
var vimCommands = []struct{ text, keys, want string }{
	// Motions.
	{line, "l", "o|ne two, three"},
	{line, "3lh", "on|e two, three"},
	{line, "99l", "one two, thre|e"},
	{line, "w", "one |two, three"},
	{line, "2w", "one two|, three"},
	{line, "9w", "one two, thre|e"},
	{line, "3wb", "one two|, three"},
	{line, "$2b", "one two|, three"},
	{line, "e", "on|e two, three"},
	{line, "2e", "one tw|o, three"},
	{line, "$", "one two, thre|e"},
	{line, "$0", "|one two, three"},
	{line, "10l0", "|one two, three"},
	{"  one", "$^", "  |one"},
	{line, "fe", "on|e two, three"},
	{line, "2fe", "one two, thr|ee"},
	{line, "te", "o|ne two, three"},
	{line, "$Fo", "one tw|o, three"},
	{line, "$To", "one two|, three"},
	{line, "fe;", "one two, thr|ee"},
	{line, "fe2;", "one two, thre|e"},
	{line, "fe;;,", "one two, thr|ee"},
	{line, "te;", "one two, th|ree"},
	{line, "fz", "|one two, three"},
	{line, "<right><right><left>", "o|ne two, three"},
	{line, "<end><home>", "|one two, three"},
	{lines, "j", "one two\n|  three\n\nfour"},
	{lines, "$jj", "one two\n  three\n|\nfour"},
	{lines, "3lj3jk", "one two\n  three\n|\nfour"},
	{lines, "4ljjj", "one two\n  three\n\nfou|r"},
	{lines, "G", "one two\n  three\n\n|four"},
	{lines, "2G", "one two\n  |three\n\nfour"},
	{lines, "Ggg", "|one two\n  three\n\nfour"},
	{lines, "3gg", "one two\n  three\n|\nfour"},
	{lines, "2w", "one two\n  |three\n\nfour"},
	{lines, "3w", "one two\n  three\n|\nfour"},
	{lines, "4wb", "one two\n  three\n|\nfour"},

	// Into insert mode.
	{line, "wiX<esc>", "one |Xtwo, three"},
	{line, "waX<esc>", "one t|Xwo, three"},
	{"  one", "$IX<esc>", "  |Xone"},
	{line, "AX<esc>", "one two, three|X"},
	{line, "3iab<esc>", "ababa|bone two, three"},
	{lines, "oX<esc>", "one two\n|X\n  three\n\nfour"},
	{lines, "jOX<esc>", "one two\n|X\n  three\n\nfour"},
	{"a", "2oX<esc>", "a\nX\n|X"},

	// Edits.
	{line, "x", "|ne two, three"},
	{line, "3x", "| two, three"},
	{line, "$5x", "one two, thr|e"},
	{line, "rX", "|Xne two, three"},
	{line, "3rX", "XX|X two, three"},
	{"ab", "3rX", "|ab"},
	{lines, "lr<enter>", "o\n|e two\n  three\n\nfour"},
	{"aBc", "3~", "Ab|C"},
	{lines, "J", "one two| three\n\nfour"},
	{lines, "3J", "one two thre|e\nfour"},
	{"a\n)", "J", "a|)"},

	// Operators.
	{line, "dw", "|two, three"},
	{line, "2dw", "|, three"},
	{line, "d2w", "|, three"},
	{line, "wdw", "one |, three"},
	{line, "3wdw", "one two,| "},
	{line, "wdb", "|two, three"},
	{line, "de", "| two, three"},
	{line, "wd$", "one| "},
	{line, "wD", "one| "},
	{line, "wd0", "|two, three"},
	{line, "df,", "| three"},
	{line, "dt,", "|, three"},
	{line, "$dFt", "one two, |e"},
	{line, "cwX<esc>", "|X two, three"},
	{line, "c2wX<esc>", "|X, three"},
	{line, "wCX<esc>", "one |X"},
	{line, "ccX<esc>", "|X"},
	{line, "dd", "|"},
	{line, "dj", "|one two, three"},
	{lines, "dd", "  |three\n\nfour"},
	{lines, "2dd", "|\nfour"},
	{lines, "Gdd", "one two\n  three\n|"},
	{lines, "dj", "|\nfour"},
	{lines, "jdk", "|\nfour"},
	{lines, "jdG", "|one two"},
	{lines, "jdgg", "|\nfour"},
	{lines, "jccX<esc>", "one two\n|X\n\nfour"},
	{lines, "wdw", "one| \n  three\n\nfour"},

	{blanks, "dw", "|\n\nb c"},
	{blanks, "2dw", "|\nb c"},
	{blanks, "d2w", "|\nb c"},
	{blanks, "ywP", "|\n\n\n\nb c"},
	{blanks, "2cwX<esc>", "|X\n\nb c"},
	{lines, "jw2dw", "one two\n|four"},

	// Text objects.
	{blanks, "daw", "|\nb c"},
	{blanks, "diw", "|\n\n\nb c"},
	{blanks, "d2aw", "| c"},
	{blanks, "cawX<esc>", "|X\n\nb c"},
	{lines, "2jdaw", "one two\n  |three"},
	{lines, "wd2aw", "on|e\n\nfour"},
	{line, "wdiw", "one |, three"},
	{line, "wdaw", "one|, three"},
	{line, "$daw", "one two|,"},
	{line, "d2aw", "|, three"},
	{line, "ciwX<esc>", "|X two, three"},
	{`say "hi there" now`, `ldi"`, `say "|" now`},
	{`say "hi there" now`, `7lda"`, `say |now`},
	{"it's 'so'", "$di'", "it's 'so|'"}, // pairs from the line's start
	{"f(a, (b), c)", "3ldi(", "f(|)"},
	{"f(a, (b), c)", "6ldi(", "f(a, (|), c)"},
	{"f(a, (b), c)", "6l2dib", "f(|)"},
	{"f(a, (b), c)", "6lda)", "f(a, |, c)"},
	{"f(a) b", "di(", "f(|) b"},
	{"a[b]{c}<lt>d>", "2ldi]", "a[|]{c}<lt>d>"},
	{"a[b]{c}", "5ldaB", "a[b|]"},
	{"a<b>", "2ldi>", "a<|>"},
	{"f{\n  a\n  b\n}", "jdi{", "f{\n|}"},
	{"none", "di(", "|none"},

	// Putting.
	{line, "dwP", "one| two, three"},
	{line, "dwp", "tone| wo, three"},
	{line, "yiw$p", "one two, threeon|e"},
	{line, "yiw2P", "oneon|eone two, three"},
	{"ab", "xp", "b|a"},
	{lines, "yyp", "one two\n|one two\n  three\n\nfour"},
	{lines, "yyP", "|one two\none two\n  three\n\nfour"},
	{lines, "ddGp", "  three\n\nfour\n|one two"},
	{"ab", "p", "|ab"},
	{"one two", "yyp", "oone tw|one two"}, // a line goes into one as text

	// Undoing.
	{line, "dwdwu", "|two, three"},
	{line, "dwdw2u", "|one two, three"},
	{line, "dwdw9u<ctrl+r>", "|two, three"},
	{line, "dwuxu<ctrl+r>", "|ne two, three"},
	{line, "wcwX Y<esc>u", "one |two, three"},
	{line, "u<ctrl+r>", "|one two, three"},

	// Repeating.
	{line, "dw.", "|, three"},
	{line, "x3.", "|two, three"},
	{line, "cwX<esc>w.", "X |X, three"},
	{line, "iX<esc>$.", "Xone two, thre|Xe"},
	{line, "Aab<backspace>X<esc>.", "one two, threeaXa|X"},
	{lines, "oX<esc>.", "one two\nX\n|X\n  three\n\nfour"},
	{line, "vlld0.", "|o, three"},
	{lines, "Vjd.", "|"},
	{line, "dwu.", "|two, three"},
	{line, "xyiw.", "|e two, three"},
	{line, ".", "|one two, three"},

	// Selecting.
	{line, "vd", "|ne two, three"},
	{line, "ved", "| two, three"},
	{line, "wvhhd", "on|wo, three"},
	{line, "v$d", "|"},
	{line, "wviwcX<esc>", "one |X, three"},
	{line, "viwiwd", "|two, three"},
	{line, "ve~", "|ONE two, three"},
	{line, "verX", "|XXX two, three"},
	{line, "Vd", "|"},
	{line, "vVvd", "|ne two, three"},
	{line, "v<esc>x", "|ne two, three"},
	{line, "vyP", "|oone two, three"},
	{lines, "Vjd", "|\nfour"},
	{lines, "VGcX<esc>", "|X"},
	{lines, "vjd", "| three\n\nfour"},
	{lines, "v$d", "|  three\n\nfour"},
	{lines, "VjJ", "one two| three\n\nfour"},
	{lines, "yyjVp", "one two\n|one two\n\nfour"},
	{lines, "vlD", "  |three\n\nfour"},

	// What is no command does nothing, and is forgotten.
	{line, "dzx", "|ne two, three"},
	{line, "Zx", "|ne two, three"},
	{line, "2<esc>x", "|ne two, three"},
	{line, "f<esc>x", "|ne two, three"},
	{line, "f<left>x", "|ne two, three"},
	{line, "<enter>x", "|ne two, three"},
}

func TestVimCommands(t *testing.T) {
	for _, tt := range vimCommands {
		text, want := strings.ReplaceAll(tt.text, "<lt>", "<"), strings.ReplaceAll(tt.want, "<lt>", "<")
		fields := map[string]func(*textfield.Memory, string) editor{"Area": area, "Field": field}
		for name, open := range fields {
			if name == "Field" && (strings.Contains(text+want, "\n")) {
				continue
			}
			if name == "Area" && text == "one two" && tt.keys == "yyp" {
				continue
			}
			e := open(new(textfield.Memory), text)
			press(t, e, "<home><esc>")
			if strings.Contains(text, "\n") {
				press(t, e, "gg0")
			}
			press(t, e, tt.keys)
			if got := at(t, e); got != want {
				t.Errorf("%s: %q then %s = %q, want %q", name, text, tt.keys, got, want)
			}
		}
	}
}

// Moving up and down goes over rows of the wrapped text, and operators over
// lines.
func TestVimWrappedRows(t *testing.T) {
	const text = "one two three\nfour"
	for keys, want := range map[string]string{
		"j":     "one two |three\nfour",
		"jj":    "one two three\n|four",
		"$j":    "one two three\nfou|r",
		"jk":    "|one two three\nfour",
		"dd":    "|four",
		"jdj":   "|",
		"jVjkd": "|four",
	} {
		a := textfield.NewArea(text)
		a.SetModes(new(textfield.Memory))
		a.View(8)
		press(t, &a, "<home><esc>gg0"+keys)
		if got := at(t, &a); got != want {
			t.Errorf("%s = %q, want %q", keys, got, want)
		}
	}
}

func TestVimModes(t *testing.T) {
	e := field(new(textfield.Memory), "one")
	if e.Mode() != textfield.Insert {
		t.Errorf("a field opens in %s", e.Mode())
	}
	takes := func(key string, want bool) {
		t.Helper()
		if got := e.Takes(tuitest.Key(t, key)); got != want {
			t.Errorf("in %s, whether it takes %s is %v", e.Mode(), key, got)
		}
	}
	takes("esc", true)
	takes("a", false)
	takes("ctrl+r", false)
	press(t, e, "<esc>")
	takes("esc", false) // leaves the field
	takes("a", true)
	takes("ctrl+r", true)
	takes("enter", false)
	takes("ctrl+c", false)
	press(t, e, "2d")
	if e.Pending() != "2d" {
		t.Errorf("2d waits as %q", e.Pending())
	}
	takes("esc", true)
	press(t, e, "<esc>v")
	takes("esc", true)

	e.SetModes(nil)
	takes("esc", false)
	press(t, e, "v")
	if e.Value() != "onve" {
		t.Errorf("without modes, v gives %q", e.Value())
	}
}

// Text typed when a field opens is a change like any other, and moving the
// cursor while typing begins another.
func TestVimTypingUndoes(t *testing.T) {
	e := field(new(textfield.Memory), "one")
	press(t, e, " two<left><left>X<esc>")
	for _, want := range []string{"one tXwo", "one two", "one", "one"} {
		if e.Value() != want {
			t.Errorf("got %q, want %q", e.Value(), want)
		}
		press(t, e, "u")
	}
	e = field(new(textfield.Memory), "one two")
	e.Delete(keymap.DeleteWord)
	press(t, e, "<esc>")
	e.Delete(keymap.DeleteWord) // nothing, in normal mode
	if e.Value() != "one " {
		t.Errorf("got %q", e.Value())
	}
	if press(t, e, "u"); e.Value() != "one two" {
		t.Errorf("undone, got %q", e.Value())
	}
}

// What is yanked, the last change and the last f go from field to field.
func TestVimMemory(t *testing.T) {
	m := new(textfield.Memory)
	e := area(m, "one two\nthree")
	press(t, e, "<esc>ggyy")
	if s, ok := m.TakeCopied(); !ok || s != "one two" {
		t.Errorf("copied %q, %v", s, ok)
	}
	if _, ok := m.TakeCopied(); ok {
		t.Error("it is copied twice")
	}
	press(t, e, "0dwft")
	if _, ok := m.TakeCopied(); ok {
		t.Error("what is deleted is copied")
	}
	f := field(m, "a cat")
	press(t, f, "<esc>0.;P")
	if got := at(t, f); got != "caa| t" {
		t.Errorf("got %q", got)
	}
	// Lines go into a single one as text, with spaces.
	press(t, e, "ggVGy")
	f = field(m, "")
	press(t, f, "<esc>p")
	if f.Value() != "two three" {
		t.Errorf("got %q", f.Value())
	}
}

func TestVimPastes(t *testing.T) {
	for _, tt := range []struct{ keys, want string }{
		{"", "one twoX Y"},
		{"<esc>", "one twoX Y"},
		{"<esc>0", "X Yone two"},
		{"<esc>viw", "one X Y"},
	} {
		e := field(new(textfield.Memory), "one two")
		press(t, e, tt.keys)
		e.Paste("X\nY")
		if e.Value() != tt.want {
			t.Errorf("after %s, got %q, want %q", tt.keys, e.Value(), tt.want)
		}
		press(t, e, "<esc>u")
		if e.Value() != "one two" {
			t.Errorf("after %s, undone it is %q", tt.keys, e.Value())
		}
	}
}

// A count can't make a text without end.
func TestVimHugeCounts(t *testing.T) {
	e := field(new(textfield.Memory), strings.Repeat("a", 1000))
	press(t, e, "<esc>yy99999p99999ihello<esc>99999a<delete>x<esc>99999w99999b99999e")
	if n := len(e.Value()); n > 1<<18 {
		t.Errorf("it is %d long", n)
	}
}

// Drawing shows the text as it is, whatever is selected, no wider than the
// field, and copies of a field don't change with it.
func TestVimDraws(t *testing.T) {
	a := textfield.NewArea("one two three\n\nfour")
	a.SetModes(new(textfield.Memory))
	plain := func() []string {
		lines := a.View(8)
		for i, l := range lines {
			if lines[i] = strings.TrimRight(ansi.Strip(l), " "); ansi.StringWidth(l) > 8 {
				t.Errorf("%q is too wide", l)
			}
		}
		return lines
	}
	want := []string{"one two", "three", "", "four"}
	press(t, &a, "<esc>ggv")
	before := a.View(8)[1]
	press(t, &a, "G$")
	if got := plain(); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if a.View(8)[1] == before {
		t.Error("a selected row looks like another")
	}
	was := a
	press(t, &a, "d")
	if was.Value() != "one two three\n\nfour" || a.Value() != "" {
		t.Errorf("got %q and %q", was.Value(), a.Value())
	}
}
