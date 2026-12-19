package number

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		in   *float64
		want string
	}{
		{nil, "–"},
		{new(0.0), "0"},
		{new(math.Copysign(0, -1)), "0"},
		{new(-0.001), "0"},
		{new(12.0), "12"},
		{new(1234567.0), "1234567"},
		{new(2.5), "2.5"},
		{new(1.0 / 3), "0.33"},
		{new(2.999), "3"},
		{new(-4.25), "-4.25"},
	}
	for _, tt := range tests {
		got := Format(tt.in)
		if got != tt.want {
			t.Errorf("Format(%v) = %q, want %q", tt.in, got, tt.want)
		}
		// The font draws everything Format produces.
		if bigText(todo.NumberSolid, "", got, "", 1000, 5) == nil {
			t.Errorf("bigText(%q) has a character the font lacks", got)
		}
	}
}

func TestBigTextSize(t *testing.T) {
	large := []string{
		"  ██  ██  ██████      ██████  ",
		"  ██  ██      ██      ██      ",
		"$ ██████  ██████      ██████ h",
		"      ██  ██              ██  ",
		"      ██  ██████  ██  ██████  ",
	}
	small := []string{
		"  █ █ ▀▀█   █▀▀  ",
		"$ ▀▀█ █▀▀   ▀▀█ h",
		"    ▀ ▀▀▀ ▀ ▀▀▀  ",
	}
	thinLarge := []string{
		"  ╷   ╷  ╶───╮     ╭───╴  ",
		"  │   │      │     │      ",
		"$ ╰───┤  ╭───╯     ╰───╮ h",
		"      │  │             │  ",
		"      ╵  ╰───╴  •  ╶───╯  ",
	}
	thinSmall := []string{
		"  ╷ ╷ ╶─╮   ╭─╴  ",
		"$ ╰─┤ ╭─╯   ╰─╮ h",
		"    ╵ ╰─╴ • ╶─╯  ",
	}
	tests := []struct {
		name          string
		style         todo.NumberStyle
		width, height int
		want          []string
	}{
		{"Large", todo.NumberSolid, 30, 5, large},
		{"TooNarrowForLarge", todo.NumberSolid, 29, 5, small},
		{"TooShortForLarge", todo.NumberSolid, 30, 4, small},
		{"TooNarrow", todo.NumberSolid, 16, 5, nil},
		{"TooShort", todo.NumberSolid, 30, 2, nil},
		{"ThinLarge", todo.NumberThin, 26, 5, thinLarge},
		{"ThinSmall", todo.NumberThin, 25, 5, thinSmall},
		{"Plain", todo.NumberPlain, 30, 5, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := bigText(tt.style, "$ ", "42.5", " h", tt.width, tt.height); !slices.Equal(got, tt.want) {
				t.Errorf("bigText in %d×%d =\n%s\nwant\n%s", tt.width, tt.height, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}
