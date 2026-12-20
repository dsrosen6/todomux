package theme_test

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/dsrosen6/todomux/internal/tui/theme"
)

// backgrounds are what each theme's terminal usually has behind it: the
// palette's own background.
var backgrounds = map[string]string{
	"dark todomux": "#1E1E2E", "dark catppuccin-frappe": "#303446", "dark catppuccin-macchiato": "#24273A",
	"dark catppuccin-mocha": "#1E1E2E", "dark tokyo-night": "#1A1B26", "dark tokyo-night-storm": "#24283B",
	"dark tokyo-night-moon": "#222436", "dark gruvbox-dark": "#282828", "dark nord": "#2E3440",
	"light todomux": "#FFFFFF", "light catppuccin-latte": "#EFF1F5", "light tokyo-night-day": "#E1E2E7",
	"light gruvbox-light": "#FBF1C7", "light nord-light": "#ECEFF4",
}

// floors are the contrast ratios every theme keeps, by what is drawn on
// what. (WCAG asks for 4.5 for body text and 3 for what is large or less
// important.) Faint text is meant to recede, so it has the lowest.
var floors = map[string]float64{
	"text on background": 4.5, "text on selection": 4.5, "text on stripe": 4.5,
	"muted on background": 3.4, "muted on selection": 2.6, "muted on stripe": 3.1,
	"faint on background": 2.3, "faint on selection": 1.6, "faint on stripe": 1.9,
	"accent on background": 3, "accent on selection": 2.9, "accent on stripe": 3, "accent on cell": 3,
	"done on background": 2.9, "warning on background": 3,
	"selection on accent":  2.9, // a search's current match
	"border on background": 1.4, "selection on background": 1.15, "stripe on background": 1.04, "cell on selection": 1.1,
}

// weaker are the floors of a theme whose official palette has nothing
// better, and ownFloors those of todomux's own light one, which is free to
// do better.
var (
	weaker = map[string]float64{
		"light tokyo-night-day: text on selection": 3.5, "light tokyo-night-day: text on stripe": 3.9,
		"dark tokyo-night-storm: muted on selection": 2.5,
	}
	ownFloors = map[string]float64{
		"text on background": 7, "text on selection": 7, "text on stripe": 7,
		"muted on background": 4.5, "muted on selection": 3.8, "muted on stripe": 4.5,
		"faint on background": 2.8, "accent on background": 4.5, "accent on selection": 4.5,
		"accent on stripe": 4.5, "accent on cell": 4.5, "done on background": 4.5, "warning on background": 4.5,
	}
)

func TestContrast(t *testing.T) {
	for _, light := range []bool{false, true} {
		kind, list := "dark ", theme.DarkNames()
		if light {
			kind, list = "light ", theme.LightNames()
		}
		for _, name := range list {
			th, full := (theme.Choice{}).Named(light, name), kind+name
			bg, ok := theme.ParseColor(backgrounds[full])
			if !ok {
				t.Errorf("%s: no usual background is given", full)
				continue
			}
			colors := map[string]color.Color{
				"background": bg, "text": th.Text, "muted": th.Muted, "faint": th.Faint, "accent": th.Accent, "done": th.Done,
				"warning": th.Warning, "border": th.Border, "selection": th.Selection, "stripe": th.Stripe, "cell": th.Cell,
			}
			for pair, floor := range floors {
				var a, b string
				if _, err := fmt.Sscanf(pair, "%s on %s", &a, &b); err != nil {
					t.Fatal(err)
				}
				if w, ok := weaker[full+": "+pair]; ok {
					floor = w
				}
				if own := ownFloors[pair]; full == "light todomux" && own > 0 {
					floor = own
				}
				got := contrast(colors[a], colors[b])
				t.Logf("%-26s %-24s %5.2f", full, pair, got)
				if got < floor {
					t.Errorf("%s: %s has a contrast of %.2f, want at least %.2f", full, pair, got, floor)
				}
			}
		}
	}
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

// TestNordLight holds nord-light to Nord's sixteen colors.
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
	if term != choice.Theme(true) || term.Text != nil || term.Selection != nil || term.Stripe != nil || term.Accent != lipgloss.Cyan {
		t.Errorf("terminal is %+v", term)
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
