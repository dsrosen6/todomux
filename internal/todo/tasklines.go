package todo

import (
	"regexp"
	"strings"
)

// A TaskLine is one line of a list of tasks written as text.
type TaskLine struct {
	// Number is the line's in the text, from 1, blank lines counted.
	Number int
	// Title is the line without its list mark and the spaces around it.
	Title string
	// Done is set when the mark is a ticked box, "- [x]".
	Done bool
}

// listMark matches a list mark at the start of a line, indented or not:
// "- ", "* " or "1. ", with an empty or a ticked box after it or without.
var listMark = regexp.MustCompile(`^[\s\p{Z}]*(?:[-*]|[0-9]+\.)(?:[\s\p{Z}]+\[([ xX])\])?(?:[\s\p{Z}]+|$)`)

// TaskLines reads text as a list of tasks, one on each line, whichever line
// breaks it has. List marks are taken off, and lines with nothing else on
// them are left out.
func TaskLines(text string) []TaskLine {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	var out []TaskLine
	for i, line := range strings.Split(text, "\n") {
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
