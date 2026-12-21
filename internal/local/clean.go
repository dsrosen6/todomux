package local

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// oneLine returns s as it can be shown on one line: terminal escape
// sequences are taken out, and each run of other control characters, such as
// a line break or a tab, is one space. A client draws names, titles and
// labels as they are, so everything of the kind goes through this before it
// is stored: a terminal would obey an escape sequence, and a line break
// would break a frame. Spaces at the ends stay.
func oneLine(s string) string {
	if strings.IndexFunc(s, unicode.IsControl) < 0 {
		return s
	}
	var b strings.Builder
	run := false
	for _, r := range ansi.Strip(s) {
		if unicode.IsControl(r) {
			if !run {
				b.WriteByte(' ')
			}
			run = true
			continue
		}
		run = false
		b.WriteRune(r)
	}
	return b.String()
}

// lines returns s as text of several lines: its line breaks, each as "\n",
// and its tabs stay, and escape sequences and every other control character
// go. Text values, bodies and their defaults are stored this way.
func lines(s string) string {
	other := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
	if strings.IndexFunc(s, other) < 0 {
		return s
	}
	s = strings.ReplaceAll(ansi.Strip(s), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if other(r) {
			return -1
		}
		return r
	}, s)
}
