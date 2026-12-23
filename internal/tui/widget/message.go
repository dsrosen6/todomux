package widget

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A message marks each shell command it names with backticks, as in
// "run `todomux serve restart`", whichever surface shows it: the command
// line prints the command in single quotes, the app in the accent color,
// and an assistant gets the backticks as they are.

// Commands returns s with each command marked in it replaced by what mark
// makes of the command. A backtick without a second one after it stays as
// it is.
func Commands(s string, mark func(command string) string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '`')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i+1:], '`')
		if j < 0 {
			break
		}
		b.WriteString(s[:i])
		b.WriteString(mark(s[i+1 : i+1+j]))
		s = s[i+2+j:]
	}
	b.WriteString(s)
	return b.String()
}

// Unmarked is s as it reads, without its marks: what to measure it by.
func Unmarked(s string) string {
	return Commands(s, func(c string) string { return c })
}

// Message draws s in look (nil for the text's own color), with the
// commands marked in it in the accent color.
func Message(look Look, s string) string {
	out, _ := paintCommands(look, Commands(s, between), false)
	return out
}

// MessageLines wraps s, as [ansi.Wrap] does, to width cells measured
// without its marks, and draws each line as [Message] does, a command
// broken over two lines keeping its color on both.
func MessageLines(look Look, s string, width int) []string {
	return paintLines(look, ansi.Wrap(Commands(s, between), width, ""))
}

// WholeWordLines is MessageLines for text that names paths or commands: it
// breaks lines at spaces only, never at a hyphen, and a word longer than a
// line wherever it must.
func WholeWordLines(look Look, s string, width int) []string {
	s = strings.ReplaceAll(s, "-", hyphen)
	return paintLines(look, strings.ReplaceAll(ansi.Wrap(Commands(s, between), width, ""), hyphen, "-"))
}

// hyphen stands in for a hyphen while [ansi.Wrap] wraps, which always breaks
// after one. It is as wide, and a code point no text may have.
const hyphen = "\uFDD0"

// paintLines draws each line of wrapped, whose commands are marked as
// [between] does.
func paintLines(look Look, wrapped string) []string {
	lines := strings.Split(wrapped, "\n")
	in := false
	for i, l := range lines {
		lines[i], in = paintCommands(look, l, in)
	}
	return lines
}

// While a message is wrapped, a command is between these, which take no
// room: they are escape sequences that nothing gets to see.
const (
	commandStart = "\x1b_todomux-command\x1b\\"
	commandEnd   = "\x1b_todomux-command-end\x1b\\"
)

func between(c string) string { return commandStart + c + commandEnd }

// paintCommands draws s, whose commands are between commandStart and
// commandEnd, starting inside one when in is set, and says whether it ends
// inside one.
func paintCommands(look Look, s string, in bool) (string, bool) {
	var b strings.Builder
	for {
		end := commandStart
		if in {
			end = commandEnd
		}
		part, rest, found := strings.Cut(s, end)
		switch {
		case part == "":
		case in:
			b.WriteString(Accent.Render(part))
		case look != nil:
			b.WriteString(look.Render(part))
		default:
			b.WriteString(part)
		}
		if !found {
			return b.String(), in
		}
		s, in = rest, !in
	}
}
