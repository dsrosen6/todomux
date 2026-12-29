package todo

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A TitleLine is one line of a text that lists tasks: a task's title, without
// the list mark before it.
type TitleLine struct {
	Title string
	// Done is set when the mark was a ticked box, "- [x]": the task is to be
	// added as [ViewResult.Tick] leaves it.
	Done bool
}

// listMark is a list mark at the start of a line without spaces around it:
// "- ", "* " or "1. ", with "[ ]" or "[x]" after it or not. A mark with nothing
// after it is one too.
var listMark = regexp.MustCompile(`^(?:[-*]|[0-9]+\.)(?:[\s\p{Zs}]+(?:\[([ xX])\](?:[\s\p{Zs}]+|$))?|$)`)

// TitleLines reads text as a list of tasks, one a line, as copied from a
// message or a web page. Line breaks may be of any system. Spaces and one list
// mark at the start of a line are taken off, however far it is indented, and a
// line with nothing left is left out. Escape sequences and other control
// characters are taken out as a service does, which would refuse a title of
// nothing else.
func TitleLines(text string) []TitleLine {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	var lines []TitleLine
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(printable(line))
		var l TitleLine
		if mark := listMark.FindStringSubmatch(line); mark != nil {
			line, l.Done = line[len(mark[0]):], strings.EqualFold(mark[1], "x")
		}
		if l.Title = line; line != "" {
			lines = append(lines, l)
		}
	}
	return lines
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
func JoinTitles(lines []TitleLine) string {
	titles := make([]string, len(lines))
	for i, l := range lines {
		titles[i] = l.Title
	}
	return strings.Join(titles, "\n")
}
