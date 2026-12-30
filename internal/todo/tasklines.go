package todo

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A TaskLine is one line of a list of tasks written as text.
type TaskLine struct {
	// Number is the line's in the text, from 1, blank lines counted.
	Number int
	// Title is the line without its list mark and the spaces around it. It is
	// never empty, and has no control characters.
	Title string
	// Done is set when the mark is a ticked box, "- [x]": the task is to be
	// added as [ViewResult.Tick] leaves it.
	Done bool
}

// listMark matches a list mark at the start of a line, indented or not:
// "- ", "* " or "1. ", with an empty or a ticked box after it or without. A
// mark with nothing after it is one too.
var listMark = regexp.MustCompile(`^[\s\p{Z}]*(?:[-*]|[0-9]+\.)(?:[\s\p{Z}]+\[([ xX])\])?(?:[\s\p{Z}]+|$)`)

// TaskLines reads text as a list of tasks, one on each line, whichever line
// breaks it has. One list mark is taken off a line, and lines with nothing
// else on them are left out. Escape sequences and other control characters are
// taken out first, as a service does, which would refuse a title of nothing
// else.
func TaskLines(text string) []TaskLine {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	var out []TaskLine
	for i, line := range strings.Split(text, "\n") {
		line = printable(line)
		l := TaskLine{Number: i + 1}
		if m := listMark.FindStringSubmatch(line); m != nil {
			line = line[len(m[0]):]
			l.Done = strings.EqualFold(m[1], "x")
		}
		if l.Title = strings.TrimSpace(line); l.Title != "" {
			out = append(out, l)
		}
	}
	return out
}

// controls are characters that a title can't have.
var controls = regexp.MustCompile(`\p{Cc}+`)

// printable returns line without escape sequences, and with one space for every
// run of other control characters.
func printable(line string) string {
	if !controls.MatchString(line) {
		return line
	}
	return controls.ReplaceAllLiteralString(ansi.Strip(line), " ")
}

// JoinTitles returns the titles of lines, one a line.
func JoinTitles(lines []TaskLine) string {
	titles := make([]string, len(lines))
	for i, l := range lines {
		titles[i] = l.Title
	}
	return strings.Join(titles, "\n")
}
