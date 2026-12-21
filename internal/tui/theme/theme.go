// Package theme holds the color themes todomux can be drawn in, and works
// out which one its settings ask for. What each color is used for is up to
// the widget package, which makes the styles.
package theme

import (
	"image/color"
	"regexp"
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// A Theme is the colors the app is drawn in. A nil one is the terminal's
// own: its default text color for Text, reverse video for Selection, no
// shade for Stripe and no background for Cell.
type Theme struct {
	// Background is the palette's own background, which the terminal's is
	// meant to be. The app paints it only when asked: see [Choice.Paint].
	Background color.Color
	// Accent marks keys, what is active and what a search matched.
	Accent color.Color
	// Border is the frame of a widget that isn't focused, and the lines
	// in a Table.
	Border color.Color
	// Text is for whatever has no other color, Muted for secondary text
	// and Faint for what matters least, such as done tasks.
	Text, Muted, Faint color.Color
	// Done is for ticked boxes and good news, Warning for errors.
	Done, Warning color.Color
	// Gray to Pink are the colors options and statuses have: see
	// [Theme.Option].
	Gray, Red, Orange, Yellow, Green, Blue, Purple, Pink color.Color
	// Selection is the background of the row under the cursor, and Stripe
	// that of every other row of a striped Table.
	Selection, Stripe color.Color

	// Cell is the background of the cell under a Table's cursor, lighter
	// than Selection, which the row around it has. It is the one color
	// that the user's own colors can't change.
	Cell color.Color
}

// A slot is a color of a theme that the user can change, by its name in the
// config file.
type slot struct {
	name string
	of   func(*Theme) *color.Color
}

// roles are the colors of the app's parts, and options those that options and
// statuses have.
var roles = []slot{
	{"background", func(t *Theme) *color.Color { return &t.Background }},
	{"accent", func(t *Theme) *color.Color { return &t.Accent }},
	{"border", func(t *Theme) *color.Color { return &t.Border }},
	{"text", func(t *Theme) *color.Color { return &t.Text }},
	{"muted", func(t *Theme) *color.Color { return &t.Muted }},
	{"faint", func(t *Theme) *color.Color { return &t.Faint }},
	{"done", func(t *Theme) *color.Color { return &t.Done }},
	{"warning", func(t *Theme) *color.Color { return &t.Warning }},
	{"selection", func(t *Theme) *color.Color { return &t.Selection }},
	{"stripe", func(t *Theme) *color.Color { return &t.Stripe }},
}

var options = []slot{
	{"gray", func(t *Theme) *color.Color { return &t.Gray }},
	{"red", func(t *Theme) *color.Color { return &t.Red }},
	{"orange", func(t *Theme) *color.Color { return &t.Orange }},
	{"yellow", func(t *Theme) *color.Color { return &t.Yellow }},
	{"green", func(t *Theme) *color.Color { return &t.Green }},
	{"blue", func(t *Theme) *color.Color { return &t.Blue }},
	{"purple", func(t *Theme) *color.Color { return &t.Purple }},
	{"pink", func(t *Theme) *color.Color { return &t.Pink }},
}

// slots are all of them.
var slots = slices.Concat(roles, options)

// Option is the theme's shade of the color an option or status has, such as
// "red", or nil for any other name, such as "none".
func (t Theme) Option(name string) color.Color {
	i := slices.IndexFunc(options, func(s slot) bool { return s.name == name })
	if i < 0 {
		return nil
	}
	return *options[i].of(&t)
}

// ColorNames lists the names of the colors that can be changed one by one.
func ColorNames() []string {
	names := make([]string, len(slots))
	for i, s := range slots {
		names[i] = s.name
	}
	return names
}

var hexColor = regexp.MustCompile(`^#([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6})$`)

// ParseColor reads a color as the config file has it: a hex color such as
// "#FF9E64", or the number of one of the terminal's colors, from 0 to 255.
func ParseColor(s string) (color.Color, bool) {
	if hexColor.MatchString(s) {
		return lipgloss.Color(s), true
	}
	n, err := strconv.ParseUint(s, 10, 8)
	if err != nil {
		return nil, false
	}
	return lipgloss.Color(strconv.FormatUint(n, 10)), true
}

// Mode is which theme is used: the "theme" setting.
type Mode string

const (
	// Auto uses the dark or the light theme, whichever suits the
	// terminal's background.
	Auto Mode = "auto"
	// Dark and Light always use that theme.
	Dark  Mode = "dark"
	Light Mode = "light"
	// Terminal uses the terminal's own colors, and neither theme.
	Terminal Mode = "terminal"
)

// Modes lists the modes, the default first.
func Modes() []string {
	return []string{string(Auto), string(Dark), string(Light), string(Terminal)}
}

// A Choice is what the settings say about colors. The zero Choice is the
// default one.
type Choice struct {
	Mode Mode
	// Dark and Light name a theme of [DarkNames] and [LightNames]. Any
	// other name is the first of them.
	Dark, Light string
	// Colors are the user's own, by their names in [ColorNames] and as
	// [ParseColor] reads them, in place of the theme's, whichever it is.
	// What can't be read is left out.
	Colors map[string]string
	// Paint is set when the app gives the terminal the theme's background
	// while it runs (the paint_background setting), and not only while a
	// list of themes shows each on the app.
	Paint bool
}

// FollowsBackground reports whether the theme depends on whether the
// terminal's background is light.
func (c Choice) FollowsBackground() bool { return c.Mode == Auto || c.Mode == "" }

// FollowsTerminal reports whether the app's colors depend on the terminal's
// own: on whether its background is light, or in terminal mode, where the
// selection is a shade of it, on its background and text colors.
func (c Choice) FollowsTerminal() bool { return c.FollowsBackground() || c.Mode == Terminal }

// OnTerminal returns the terminal theme with the user's own colors, for a
// terminal whose background and text colors are bg and fg. The selection,
// stripes and the cell under a Table's cursor are shades between those two,
// so that they are as quiet as other themes' on any background. Where the
// terminal hasn't said either, the selection is its gray, bright black, and
// there are no stripes, and no background in the cell.
func (c Choice) OnTerminal(bg, fg color.Color) Theme {
	t := terminal
	if bg == nil || fg == nil {
		t.Selection = lipgloss.BrightBlack
	} else {
		t.Selection, t.Stripe, t.Cell = mix(bg, fg, 0.14), mix(bg, fg, 0.05), mix(bg, fg, 0.26)
	}
	return c.own(t)
}

// mix is the color f of the way from a to b.
func mix(a, b color.Color, f float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	at := func(x, y uint32) uint8 { return uint8((float64(x)*(1-f) + float64(y)*f) / 257) }
	return color.RGBA{R: at(ar, br), G: at(ag, bg), B: at(ab, bb), A: 255}
}

// Theme returns the colors to use, on a light terminal background or a dark
// one.
func (c Choice) Theme(light bool) Theme {
	switch c.Mode {
	case Terminal:
		return c.OnTerminal(nil, nil)
	case Dark:
		light = false
	case Light:
		light = true
	}
	if light {
		return c.Named(true, c.Light)
	}
	return c.Named(false, c.Dark)
}

// Named returns the light or dark theme called name with the user's own
// colors, whatever the mode.
func (c Choice) Named(light bool, name string) Theme {
	list := darkThemes
	if light {
		list = lightThemes
	}
	i := slices.IndexFunc(list, func(n named) bool { return n.name == name })
	return c.own(list[max(i, 0)].Theme)
}

// own is t with the user's own colors.
func (c Choice) own(t Theme) Theme {
	for _, s := range slots {
		if own, ok := ParseColor(c.Colors[s.name]); ok {
			*s.of(&t) = own
		}
	}
	return t
}

// DarkNames lists the themes for dark backgrounds, the default first.
func DarkNames() []string { return names(darkThemes) }

// LightNames lists the themes for light backgrounds, the default first.
func LightNames() []string { return names(lightThemes) }

func names(list []named) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = n.name
	}
	return out
}

// In256 is the theme for a terminal with 256 colors: its selection, stripes
// and the cell under a Table's cursor as the nearest of those colors. Left to
// the terminal library, which matches hues first, shades this close to the
// background turn navy or teal (the dark todomux theme's stripes, Tokyo
// Night's selection), where the nearest color is a gray that is as quiet as
// the theme's own. The first 16 are left out, as every terminal has its own.
func (t Theme) In256() Theme {
	for _, c := range []*color.Color{&t.Selection, &t.Stripe, &t.Cell} {
		if _, numbered := (*c).(ansi.IndexedColor); *c != nil && !numbered {
			if _, basic := (*c).(ansi.BasicColor); !basic {
				*c = nearest256(*c)
			}
		}
	}
	return t
}

// nearest256 is the color of the 256, past the first 16, that is nearest to
// c in red, green and blue.
func nearest256(c color.Color) color.Color {
	r, g, b, _ := c.RGBA()
	best, least := 16, -1
	for i := 16; i < 256; i++ {
		pr, pg, pb, _ := ansi.IndexedColor(i).RGBA()
		d := func(x, y uint32) int { return (int(x>>8) - int(y>>8)) * (int(x>>8) - int(y>>8)) }
		if dist := d(r, pr) + d(g, pg) + d(b, pb); least < 0 || dist < least {
			best, least = i, dist
		}
	}
	return ansi.IndexedColor(best)
}
