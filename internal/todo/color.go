package todo

import "slices"

// A Color is the color of an [Option]: one of [Colors], or [ColorNone] for
// an option drawn as plain text. Each client's theme has its own shade of
// each.
//
// The zero Color isn't a color but says that none was given, so that the
// service decides: see [Service.AddColumn] and [Service.UpdateColumn]. No
// option the service returns has it.
type Color string

// The colors, and none.
const (
	ColorNone   Color = "none"
	ColorGray   Color = "gray"
	ColorRed    Color = "red"
	ColorOrange Color = "orange"
	ColorYellow Color = "yellow"
	ColorGreen  Color = "green"
	ColorBlue   Color = "blue"
	ColorPurple Color = "purple"
	ColorPink   Color = "pink"
)

// Colors lists the colors in the order they are offered, without
// [ColorNone].
func Colors() []Color {
	return []Color{ColorGray, ColorRed, ColorOrange, ColorYellow, ColorGreen, ColorBlue, ColorPurple, ColorPink}
}

// autoColors are the colors in the order new options take them.
var autoColors = []Color{ColorBlue, ColorGreen, ColorOrange, ColorPurple, ColorPink, ColorYellow, ColorRed, ColorGray}

// Valid reports whether c is one of [Colors] or [ColorNone].
func (c Color) Valid() bool { return c == ColorNone || slices.Contains(autoColors, c) }

// OrNone is c, or [ColorNone] if it isn't valid: how a stored color is
// read, as it is missing from options older than colors and may be one that
// only a newer todomux knows.
func (c Color) OrNone() Color {
	if c.Valid() {
		return c
	}
	return ColorNone
}

// LeastUsedColor is the color the fewest of opts have, the first of equals
// in the order blue, green, orange, purple, pink, yellow, red, gray.
func LeastUsedColor(opts []Option) Color {
	used := map[Color]int{}
	for _, o := range opts {
		used[o.Color]++
	}
	return slices.MinFunc(autoColors, func(a, b Color) int { return used[a] - used[b] })
}
