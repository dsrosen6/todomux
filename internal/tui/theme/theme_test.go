package theme_test

import (
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/theme"
)

// floors are the contrast ratios every theme keeps, by what is drawn on
// what. (WCAG asks for 4.5 for body text and 3 for what is large or less
// important.) Faint text is meant to recede, so it has the lowest.
var floors = map[string]float64{
	"text on background": 4.5, "text on selection": 4.5, "text on stripe": 4.5,
	"muted on background": 3.4, "muted on selection": 2.6, "muted on stripe": 3.1,
	"faint on background": 2.3, "faint on selection": 1.6, "faint on stripe": 2.1,
	"accent on background": 3, "accent on selection": 2.9, "accent on stripe": 3, "accent on cell": 3,
	"done on background": 2.9, "warning on background": 3, "warning on selection": 2.5, "warning on stripe": 2.9,
	"selection on accent":  2.9, // a search's current match
	"border on background": 1.4, "selection on background": 1.15, "stripe on background": 1.04, "cell on selection": 1.1,
	"border on selection": 1.25, // a Table's dividers on the cursor's row
}

// standOut is how far the selection is from a stripe, as distance measures
// it, for the cursor's row to stand out among striped ones. A contrast ratio
// can't say: between shades this dark or light it is about the same for the
// themes where the row stands out and those where it doesn't. lessOut are the
// floors of the themes whose official palette has no better pair.
const standOut = 4.5

var lessOut = map[string]float64{
	// Its next darker shade is that of the dividers, and the only lighter
	// one can hardly be told from the background.
	"light gruvbox-light": 2.7,
	// Nord has three light shades: the background, stripes and selection.
	"light nord-light": 3.3,
	// A darker selection makes the text on it, which is below its floor
	// already, harder to read.
	"light tokyo-night-day": 3.8,
}

// optionFloors are the floors of the colors of options and statuses, which
// are text but short and beside what names them.
var optionFloors = map[string]float64{"background": 3, "selection": 2.5, "stripe": 2.9}

// weaker are the floors of a theme whose official palette has nothing
// better, and ownFloors those of todomux's own light one, which is free to
// do better.
var (
	weaker = map[string]float64{
		"light tokyo-night-day: text on selection": 3.5, "light tokyo-night-day: text on stripe": 3.9,
		"dark tokyo-night-storm: muted on selection": 2.5,

		"dark nord: red on selection": 2.1, "dark nord: red on stripe": 2.4, "dark nord: warning on selection": 2.1,
		"light catppuccin-latte: orange on background": 2.6, "light catppuccin-latte: orange on selection": 1.9, "light catppuccin-latte: orange on stripe": 2.4,
		"light catppuccin-latte: yellow on background": 2.2, "light catppuccin-latte: yellow on selection": 1.6, "light catppuccin-latte: yellow on stripe": 2.1,
		"light catppuccin-latte: green on background": 2.9, "light catppuccin-latte: green on selection": 2.1, "light catppuccin-latte: green on stripe": 2.6,
		"light catppuccin-latte: pink on background": 2.2, "light catppuccin-latte: pink on selection": 1.6, "light catppuccin-latte: pink on stripe": 2.1,
		"light tokyo-night-day: blue on selection": 2.3, "light tokyo-night-day: blue on stripe": 2.6,
	}
	ownFloors = map[string]float64{
		"text on background": 7, "text on selection": 7, "text on stripe": 7,
		"muted on background": 4.5, "muted on selection": 3.8, "muted on stripe": 4.5,
		"faint on background": 2.8, "accent on background": 4.5, "accent on selection": 4.5,
		"accent on stripe": 4.5, "accent on cell": 4.5, "done on background": 4.5, "warning on background": 4.5, "warning on selection": 3.8, "warning on stripe": 4.5,
	}
	ownOptionFloors = map[string]float64{"background": 5, "selection": 3.8, "stripe": 4.5}
)

// optionColors are th's colors of options, by name.
func optionColors(th theme.Theme) map[string]color.Color {
	out := map[string]color.Color{}
	for _, c := range todo.Colors() {
		out[string(c)] = th.Option(string(c))
	}
	return out
}

func TestContrast(t *testing.T) {
	for _, light := range []bool{false, true} {
		kind, list := "dark ", theme.DarkNames()
		if light {
			kind, list = "light ", theme.LightNames()
		}
		for _, name := range list {
			th, full := (theme.Choice{}).Named(light, name), kind+name
			bg := th.Background
			if bg == nil {
				t.Errorf("%s has no background", full)
				continue
			}
			colors := map[string]color.Color{
				"background": bg, "text": th.Text, "muted": th.Muted, "faint": th.Faint, "accent": th.Accent, "done": th.Done,
				"warning": th.Warning, "border": th.Border, "selection": th.Selection, "stripe": th.Stripe, "cell": th.Cell,
			}
			all, own := maps.Clone(floors), maps.Clone(ownFloors)
			maps.Copy(colors, optionColors(th))
			for name := range optionColors(th) {
				for on, floor := range optionFloors {
					all[name+" on "+on], own[name+" on "+on] = floor, ownOptionFloors[on]
				}
			}
			for pair, floor := range all {
				var a, b string
				if _, err := fmt.Sscanf(pair, "%s on %s", &a, &b); err != nil {
					t.Fatal(err)
				}
				if w, ok := weaker[full+": "+pair]; ok {
					floor = w
				}
				if own := own[pair]; full == "light todomux" && own > 0 {
					floor = own
				}
				got := contrast(colors[a], colors[b])
				t.Logf("%-26s %-24s %5.2f", full, pair, got)
				if got < floor {
					t.Errorf("%s: %s has a contrast of %.2f, want at least %.2f", full, pair, got, floor)
				}
			}
			apart, ok := lessOut[full]
			if !ok {
				apart = standOut
			}
			got := distance(th.Selection, th.Stripe)
			t.Logf("%-26s %-24s %5.1f apart", full, "selection and stripe", got)
			if got < apart {
				t.Errorf("%s: the selection and a stripe are %.1f apart, want at least %.1f", full, got, apart)
			}
		}
	}
}

// distinct is how far apart, as distance measures it, two colors of options
// are in every theme. Around 2 is the least that can be seen side by side,
// and 5 is told apart from memory. closer are the ones whose official palette
// has them nearer.
const distinct = 5.5

var closer = map[string]float64{
	"dark tokyo-night: orange yellow": 5, "dark tokyo-night-storm: orange yellow": 5,
}

// likeAccent are the colors that are the theme's accent color too, or close
// to it: what a search matches is underlined in a label for that (see
// widget.LabelMatch).
var likeAccent = map[string]bool{"blue": true, "gray": true, "purple": true, "green": true}

func TestOptionColorsAreDistinct(t *testing.T) {
	for _, light := range []bool{false, true} {
		kind, list := "dark ", theme.DarkNames()
		if light {
			kind, list = "light ", theme.LightNames()
		}
		for _, name := range list {
			th := (theme.Choice{}).Named(light, name)
			names, colors := todo.Colors(), optionColors(th)
			for i, a := range names {
				for _, b := range names[i+1:] {
					floor := float64(distinct)
					pair := fmt.Sprintf("%s%s: %s %s", kind, name, a, b)
					if f, ok := closer[pair]; ok {
						floor = f
					}
					if d := distance(colors[string(a)], colors[string(b)]); d < floor {
						t.Errorf("%s are %.1f apart, want at least %.1f", pair, d, floor)
					}
				}
				if d := distance(colors[string(a)], th.Accent); d < 10 {
					t.Logf("%s%s: %s is %.1f from the accent", kind, name, a, d)
					if !likeAccent[string(a)] {
						t.Errorf("%s%s: %s is %.1f from the accent, want at least 10", kind, name, a, d)
					}
				}
			}
		}
	}

	seen := map[color.Color]todo.Color{}
	term := (theme.Choice{Mode: theme.Terminal}).Theme(false)
	for _, c := range todo.Colors() {
		shade := term.Option(string(c))
		if _, ok := shade.(ansi.BasicColor); !ok || shade == term.Accent || seen[shade] != "" {
			t.Errorf("terminal has %v for %s, want one of the 16 colors that is neither the accent nor %s", shade, c, seen[shade])
		}
		seen[shade] = c
	}
}

// TestOwnOptionColorsIn256 keeps the own themes' colors apart on a terminal
// with 256 colors, where a red can turn gray.
func TestOwnOptionColorsIn256(t *testing.T) {
	for _, light := range []bool{false, true} {
		th := (theme.Choice{}).Named(light, "todomux")
		seen := map[color.Color]todo.Color{}
		for _, c := range todo.Colors() {
			shade := colorprofile.ANSI256.Convert(th.Option(string(c)))
			if r, g, b, _ := shade.RGBA(); r == g && g == b && c != todo.ColorGray {
				t.Errorf("light %v: %s is gray in 256 colors", light, c)
			}
			if seen[shade] != "" {
				t.Errorf("light %v: %s and %s are the same in 256 colors", light, c, seen[shade])
			}
			seen[shade] = c
		}
	}
}

// TestOption has every color of an option in the config file's names and in
// the theme, and nothing else.
func TestOption(t *testing.T) {
	th := (theme.Choice{Colors: map[string]string{"red": "#FF5555", "pink": "13"}}).Theme(false)
	for _, c := range todo.Colors() {
		if !slices.Contains(theme.ColorNames(), string(c)) || th.Option(string(c)) == nil {
			t.Errorf("themes have no %s", c)
		}
	}
	if th.Option("red") != lipgloss.Color("#FF5555") || th.Option("pink") != lipgloss.BrightMagenta {
		t.Errorf("red and pink are %v and %v, want the user's own", th.Option("red"), th.Option("pink"))
	}
	for _, s := range []string{"", "none", "accent", "stripe", "teal"} {
		if got := th.Option(s); got != nil {
			t.Errorf("Option(%q) = %v, want nil", s, got)
		}
	}
}

// distance is how different two colors look: 100 times their distance in the
// OKLab color space.
func distance(a, b color.Color) float64 {
	lab := func(c color.Color) [3]float64 {
		linear := func(v uint32) float64 {
			f := float64(v) / 0xffff
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		ri, gi, bi, _ := c.RGBA()
		r, g, b := linear(ri), linear(gi), linear(bi)
		l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
		m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
		s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
		return [3]float64{
			0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
			1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
			0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
		}
	}
	x, y := lab(a), lab(b)
	return 100 * math.Sqrt((x[0]-y[0])*(x[0]-y[0])+(x[1]-y[1])*(x[1]-y[1])+(x[2]-y[2])*(x[2]-y[2]))
}

// contrast is the WCAG contrast ratio of two colors.
func contrast(a, b color.Color) float64 {
	luminance := func(c color.Color) float64 {
		linear := func(v uint32) float64 {
			f := float64(v) / 0xffff
			if f <= 0.03928 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		r, g, b, _ := c.RGBA()
		return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
	}
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// TestNordLight holds nord-light to Nord's sixteen colors, but for those of
// options, most of which Nord has too light.
func TestNordLight(t *testing.T) {
	nord := []string{
		"#2E3440", "#3B4252", "#434C5E", "#4C566A", "#D8DEE9", "#E5E9F0", "#ECEFF4", "#8FBCBB",
		"#88C0D0", "#81A1C1", "#5E81AC", "#BF616A", "#D08770", "#EBCB8B", "#A3BE8C", "#B48EAD",
	}
	th := (theme.Choice{}).Named(true, "nord-light")
	for _, c := range []color.Color{th.Accent, th.Border, th.Text, th.Muted, th.Faint, th.Done, th.Warning, th.Selection, th.Stripe, th.Cell} {
		if !slices.ContainsFunc(nord, func(s string) bool { return lipgloss.Color(s) == c }) {
			t.Errorf("%v isn't one of Nord's colors", c)
		}
	}
}

func TestChoice(t *testing.T) {
	named := func(light bool, name string) theme.Theme { return theme.Choice{}.Named(light, name) }
	nord, latte := named(false, "nord"), named(true, "catppuccin-latte")
	choice := theme.Choice{Dark: "nord", Light: "catppuccin-latte"}
	for _, tt := range []struct {
		mode        theme.Mode
		light, dark theme.Theme
		follows     bool
	}{
		{"", latte, nord, true},
		{theme.Auto, latte, nord, true},
		{theme.Dark, nord, nord, false},
		{theme.Light, latte, latte, false},
	} {
		choice.Mode = tt.mode
		if choice.Theme(true) != tt.light || choice.Theme(false) != tt.dark || choice.FollowsBackground() != tt.follows {
			t.Errorf("mode %q: wrong theme, or follows the background wrongly", tt.mode)
		}
	}

	choice.Mode = theme.Terminal
	term := choice.Theme(false)
	if term != choice.Theme(true) || term != choice.OnTerminal(nil, lipgloss.Color("#FFFFFF")) || choice.FollowsBackground() || !choice.FollowsTerminal() ||
		term.Text != nil || term.Selection != lipgloss.BrightBlack || term.Stripe != nil || term.Cell != nil || term.Accent != lipgloss.Cyan {
		t.Errorf("terminal is %+v", term)
	}
	// On a terminal that says what its colors are, the selection, stripes
	// and cell are shades between them, on a dark background or a light one.
	for _, tt := range []struct{ bg, fg, stripe, selection, cell string }{
		{"#000000", "#FFFFFF", "#0C0C0C", "#232323", "#424242"},
		{"#FFFFFF", "#000000", "#F2F2F2", "#DBDBDB", "#BCBCBC"},
	} {
		term := choice.OnTerminal(lipgloss.Color(tt.bg), lipgloss.Color(tt.fg))
		hex := func(c color.Color) string {
			r, g, b, _ := c.RGBA()
			return fmt.Sprintf("#%02X%02X%02X", r>>8, g>>8, b>>8)
		}
		if hex(term.Stripe) != tt.stripe || hex(term.Selection) != tt.selection || hex(term.Cell) != tt.cell || term.Text != nil {
			t.Errorf("on %s with %s, terminal has stripe %s, selection %s and cell %s", tt.bg, tt.fg, hex(term.Stripe), hex(term.Selection), hex(term.Cell))
		}
	}
	if own := (theme.Choice{Mode: theme.Terminal, Colors: map[string]string{"selection": "4"}}).OnTerminal(lipgloss.Color("#000000"), lipgloss.Color("#FFFFFF")); own.Selection != lipgloss.Color("4") {
		t.Errorf("the user's own selection is %v, want 4", own.Selection)
	}

	// The user's own colors go on top of any theme, and nothing else does.
	choice.Colors = map[string]string{"accent": "#ff9e64", "border": "8", "selection": "236", "text": "purple", "cell": "1"}
	for _, light := range []bool{false, true} {
		for _, mode := range theme.Modes() {
			choice.Mode = theme.Mode(mode)
			plain := choice
			plain.Colors = nil
			want := plain.Theme(light)
			want.Accent, want.Border, want.Selection = lipgloss.Color("#FF9E64"), lipgloss.BrightBlack, lipgloss.Color("236")
			if got := choice.Theme(light); got != want {
				t.Errorf("%s with colors is %+v, want %+v", mode, got, want)
			}
		}
	}
	if got := (theme.Choice{Dark: "none such"}).Theme(false); got != named(false, "todomux") {
		t.Errorf("an unknown theme is %+v, want the default", got)
	}
}

func TestParseColor(t *testing.T) {
	for _, s := range []string{"#FF9E64", "#ff9e64", "#f96", "0", "8", "255"} {
		if _, ok := theme.ParseColor(s); !ok {
			t.Errorf("%q isn't read as a color", s)
		}
	}
	for _, s := range []string{"", "FF9E64", "#FF9E6", "#GG0000", "256", "-1", "+8", "red", "1.5", " 8"} {
		if c, ok := theme.ParseColor(s); ok {
			t.Errorf("%q is read as %v", s, c)
		}
	}
}

// TestBackgroundsIn256 keeps every theme's selection, stripes and cursor
// cell as quiet on a terminal with 256 colors as they are in full color: a
// shade the terminal has, and no more colorful than the theme's own, where
// the dark todomux theme's stripes used to turn navy. The selection can still
// be told from a stripe there.
func TestBackgroundsIn256(t *testing.T) {
	colorful := func(c color.Color) int {
		r, g, b, _ := c.RGBA()
		return int(max(r, g, b)>>8) - int(min(r, g, b)>>8)
	}
	for _, light := range []bool{false, true} {
		names := theme.DarkNames()
		if light {
			names = theme.LightNames()
		}
		for _, name := range names {
			full := (theme.Choice{}).Named(light, name)
			th := full.In256()
			for _, c := range []struct {
				role     string
				in, full color.Color
			}{{"selection", th.Selection, full.Selection}, {"stripe", th.Stripe, full.Stripe}, {"cell", th.Cell, full.Cell}} {
				if colorprofile.ANSI256.Convert(c.in) != c.in {
					t.Errorf("%s: the %s, %v, isn't one of the 256 colors", name, c.role, c.in)
				}
				if got, was := colorful(c.in), colorful(c.full); got > was+32 {
					t.Errorf("%s: the %s is more colorful in 256 colors (%d between its channels) than in full (%d)", name, c.role, got, was)
				}
			}
			got := distance(th.Selection, th.Stripe)
			t.Logf("%-22s selection and stripe %5.1f apart", name, got)
			if got < 2 {
				t.Errorf("%s: the selection and a stripe are %.1f apart in 256 colors, want at least 2", name, got)
			}
		}
	}
	own := (theme.Choice{Colors: map[string]string{"selection": "4", "stripe": "235"}}).Theme(false).In256()
	if own.Selection != lipgloss.Color("4") || own.Stripe != lipgloss.Color("235") {
		t.Errorf("the user's numbered colors became %v and %v", own.Selection, own.Stripe)
	}
}
