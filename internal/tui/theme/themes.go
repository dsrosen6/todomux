package theme

import "charm.land/lipgloss/v2"

type named struct {
	name string
	Theme
}

var hex = lipgloss.Color

// The themes. Beside todomux's own, each takes its colors from its project's
// palette, under the names given here:
//
//   - Catppuccin: github.com/catppuccin/palette, palette.json
//   - Tokyo Night: github.com/folke/tokyonight.nvim, extras/lua
//   - Gruvbox: github.com/morhetz/gruvbox, colors/gruvbox.vim
//   - Nord: github.com/nordtheme/nord, src/nord.css
//
// The tests hold them to a contrast that can be read.
var (
	darkThemes = []named{
		{"todomux", Theme{
			Background: hex("#1E1E2E"), Accent: hex("#8AADF4"), Border: hex("#45475A"),
			Text: hex("#CDD6F4"), Muted: hex("#7F849C"), Faint: hex("#585B70"),
			Done: hex("#A6DA95"), Warning: hex("#ED8796"),
			Gray: hex("#9399B2"), Red: hex("#ED8796"), Orange: hex("#F5A97F"), Yellow: hex("#EED49F"),
			Green: hex("#A6DA95"), Blue: hex("#8AADF4"), Purple: hex("#C6A0F6"), Pink: hex("#F5BDE6"),
			Selection: hex("#313244"), Stripe: hex("#262637"), Cell: hex("#45475A"),
		}},
		{"catppuccin-frappe", Theme{
			Background: hex("#303446"), Accent: hex("#8CAAEE"), Border: hex("#51576D"), // base, blue, surface1
			Text: hex("#C6D0F5"), Muted: hex("#949CBB"), Faint: hex("#737994"), // text, overlay2, overlay0
			Done: hex("#A6D189"), Warning: hex("#E78284"), // green, red
			// overlay2, red, peach, yellow, green, blue, mauve, pink
			Gray: hex("#949CBB"), Red: hex("#E78284"), Orange: hex("#EF9F76"), Yellow: hex("#E5C890"),
			Green: hex("#A6D189"), Blue: hex("#8CAAEE"), Purple: hex("#CA9EE6"), Pink: hex("#F4B8E4"),
			Selection: hex("#414559"), Stripe: hex("#292C3C"), Cell: hex("#51576D"), // surface0, mantle, surface1
		}},
		{"catppuccin-macchiato", Theme{
			Background: hex("#24273A"), Accent: hex("#8AADF4"), Border: hex("#494D64"), // base
			Text: hex("#CAD3F5"), Muted: hex("#939AB7"), Faint: hex("#6E738D"),
			Done: hex("#A6DA95"), Warning: hex("#ED8796"),
			Gray: hex("#939AB7"), Red: hex("#ED8796"), Orange: hex("#F5A97F"), Yellow: hex("#EED49F"),
			Green: hex("#A6DA95"), Blue: hex("#8AADF4"), Purple: hex("#C6A0F6"), Pink: hex("#F5BDE6"),
			Selection: hex("#363A4F"), Stripe: hex("#1E2030"), Cell: hex("#494D64"),
		}},
		{"catppuccin-mocha", Theme{
			Background: hex("#1E1E2E"), Accent: hex("#89B4FA"), Border: hex("#45475A"), // base
			Text: hex("#CDD6F4"), Muted: hex("#9399B2"), Faint: hex("#6C7086"),
			Done: hex("#A6E3A1"), Warning: hex("#F38BA8"),
			Gray: hex("#9399B2"), Red: hex("#F38BA8"), Orange: hex("#FAB387"), Yellow: hex("#F9E2AF"),
			Green: hex("#A6E3A1"), Blue: hex("#89B4FA"), Purple: hex("#CBA6F7"), Pink: hex("#F5C2E7"),
			Selection: hex("#313244"), Stripe: hex("#181825"), Cell: hex("#45475A"),
		}},
		{"tokyo-night", Theme{
			Background: hex("#1A1B26"), Accent: hex("#7AA2F7"), Border: hex("#3B4261"), // bg, blue, fg_gutter
			Text: hex("#C0CAF5"), Muted: hex("#737AA2"), Faint: hex("#565F89"), // fg, dark5, comment
			Done: hex("#9ECE6A"), Warning: hex("#F7768E"), // green, red
			// dark5, red, orange, yellow, green, blue, magenta, magenta2
			Gray: hex("#737AA2"), Red: hex("#F7768E"), Orange: hex("#FF9E64"), Yellow: hex("#E0AF68"),
			Green: hex("#9ECE6A"), Blue: hex("#7AA2F7"), Purple: hex("#BB9AF7"), Pink: hex("#FF007C"),
			Selection: hex("#292E42"), Stripe: hex("#16161E"), Cell: hex("#3B4261"), // bg_highlight, bg_dark, fg_gutter
		}},
		{"tokyo-night-storm", Theme{
			// Its fg_gutter, the borders of the others, is lost on bg_visual.
			Background: hex("#24283B"), Accent: hex("#7AA2F7"), Border: hex("#545C7E"), // bg, blue, dark3
			Text: hex("#C0CAF5"), Muted: hex("#737AA2"), Faint: hex("#565F89"),
			Done: hex("#9ECE6A"), Warning: hex("#F7768E"),
			Gray: hex("#737AA2"), Red: hex("#F7768E"), Orange: hex("#FF9E64"), Yellow: hex("#E0AF68"),
			Green: hex("#9ECE6A"), Blue: hex("#7AA2F7"), Purple: hex("#BB9AF7"), Pink: hex("#FF007C"),
			// Its bg_highlight can hardly be told from its background.
			Selection: hex("#2E3C64"), Stripe: hex("#1F2335"), Cell: hex("#394B70"), // bg_visual, bg_dark, blue7
		}},
		{"tokyo-night-moon", Theme{
			Background: hex("#222436"), Accent: hex("#82AAFF"), Border: hex("#3B4261"), // bg
			Text: hex("#C8D3F5"), Muted: hex("#828BB8"), Faint: hex("#636DA6"), // fg, fg_dark, comment
			Done: hex("#C3E88D"), Warning: hex("#FF757F"),
			// fg_dark for gray, and purple for pink
			Gray: hex("#828BB8"), Red: hex("#FF757F"), Orange: hex("#FF966C"), Yellow: hex("#FFC777"),
			Green: hex("#C3E88D"), Blue: hex("#82AAFF"), Purple: hex("#C099FF"), Pink: hex("#FCA7EA"),
			Selection: hex("#2F334D"), Stripe: hex("#1E2030"), Cell: hex("#3B4261"),
		}},
		{"gruvbox-dark", Theme{
			Background: hex("#282828"), Accent: hex("#83A598"), Border: hex("#504945"), // dark0, bright_blue, dark2
			Text: hex("#EBDBB2"), Muted: hex("#A89984"), Faint: hex("#7C6F64"), // light1, light4, dark4
			Done: hex("#B8BB26"), Warning: hex("#FB4934"), // bright_green, bright_red
			// gray, the bright ones, neutral_purple, bright_purple
			Gray: hex("#928374"), Red: hex("#FB4934"), Orange: hex("#FE8019"), Yellow: hex("#FABD2F"),
			Green: hex("#B8BB26"), Blue: hex("#83A598"), Purple: hex("#B16286"), Pink: hex("#D3869B"),
			Selection: hex("#3C3836"), Stripe: hex("#1D2021"), Cell: hex("#504945"), // dark1, dark0_hard, dark2
		}},
		{"nord", Theme{
			// Border is todomux's own, a lighter nord3, which is lost on the
			// selection.
			Background: hex("#2E3440"), Accent: hex("#88C0D0"), Border: hex("#56627A"), // nord0, nord8
			// Faint is what nord-vim (github.com/nordtheme/vim) has for
			// comments, nord3_gui_bright, as nord3 itself is too dark.
			Text: hex("#ECEFF4"), Muted: hex("#81A1C1"), Faint: hex("#616E88"), // nord6, nord9
			Done: hex("#A3BE8C"), Warning: hex("#BF616A"), // nord14, nord11
			// Nord has no gray that can be read and told from its blues, and
			// no pink: these two are todomux's own. The rest is nord11 to
			// nord14, nord9 and nord15.
			Gray: hex("#ADA9A4"), Red: hex("#BF616A"), Orange: hex("#D08770"), Yellow: hex("#EBCB8B"),
			Green: hex("#A3BE8C"), Blue: hex("#81A1C1"), Purple: hex("#B48EAD"), Pink: hex("#E3AACB"),
			// Stripe is todomux's own too, a darker nord0: on nord1 the
			// selection doesn't stand out and Faint can't be read.
			Selection: hex("#434C5E"), Stripe: hex("#292E39"), Cell: hex("#4C566A"), // nord2, nord3
		}},
	}

	// Light themes have Cell the color of their background, which is the
	// one lighter than their selection that the accent color is readable on.
	lightThemes = []named{
		{"todomux", Theme{
			Background: hex("#FFFFFF"), Accent: hex("#2F5FC4"), Border: hex("#BCC0CC"),
			Text: hex("#3A3C50"), Muted: hex("#6A6D82"), Faint: hex("#9599AB"),
			Done: hex("#2F7D32"), Warning: hex("#C2283F"),
			// Warning's red turns gray where there are only 256 colors.
			Gray: hex("#6A6D82"), Red: hex("#C8102E"), Orange: hex("#B04A00"), Yellow: hex("#7A6A00"),
			Green: hex("#2F7D32"), Blue: hex("#2F5FC4"), Purple: hex("#7A3FC0"), Pink: hex("#BE2F8F"),
			Selection: hex("#DDE1EC"), Stripe: hex("#F1F2F6"), Cell: hex("#FFFFFF"),
		}},
		{"catppuccin-latte", Theme{
			Background: hex("#EFF1F5"), Accent: hex("#1E66F5"), Border: hex("#ACB0BE"), // base, blue, surface2
			Text: hex("#4C4F69"), Muted: hex("#6C6F85"), Faint: hex("#9CA0B0"), // text, subtext0, overlay0
			Done: hex("#40A02B"), Warning: hex("#D20F39"), // green, red
			// overlay2, red, peach, yellow, green, blue, mauve, pink
			Gray: hex("#7C7F93"), Red: hex("#D20F39"), Orange: hex("#FE640B"), Yellow: hex("#DF8E1D"),
			Green: hex("#40A02B"), Blue: hex("#1E66F5"), Purple: hex("#8839EF"), Pink: hex("#EA76CB"),
			Selection: hex("#CCD0DA"), Stripe: hex("#E6E9EF"), Cell: hex("#EFF1F5"), // surface0, mantle, base
		}},
		{"tokyo-night-day", Theme{
			Background: hex("#E1E2E7"), // bg
			// Its text is blue, which its blue wouldn't stand out from.
			Accent: hex("#7847BD"), Border: hex("#A8AECB"), // purple, fg_gutter
			Text: hex("#3760BF"), Muted: hex("#68709A"), Faint: hex("#8990B3"), // fg, dark5, dark3
			Done: hex("#587539"), Warning: hex("#C64343"), // green, error
			// dark5, error, orange, yellow, green, blue, magenta, magenta2
			Gray: hex("#68709A"), Red: hex("#C64343"), Orange: hex("#B15C00"), Yellow: hex("#8C6C3E"),
			Green: hex("#587539"), Blue: hex("#2E7DE9"), Purple: hex("#9854F1"), Pink: hex("#D20065"),
			Selection: hex("#C4C8DA"), Stripe: hex("#D0D5E3"), Cell: hex("#E1E2E7"), // bg_highlight, bg_dark, bg
		}},
		{"gruvbox-light", Theme{
			Background: hex("#FBF1C7"), Accent: hex("#076678"), Border: hex("#D5C4A1"), // light0, faded_blue, light2
			Text: hex("#3C3836"), Muted: hex("#7C6F64"), Faint: hex("#A89984"), // dark1, dark4, light4
			Done: hex("#79740E"), Warning: hex("#9D0006"), // faded_green, faded_red
			// dark4, the faded ones, neutral_purple
			Gray: hex("#7C6F64"), Red: hex("#9D0006"), Orange: hex("#AF3A03"), Yellow: hex("#B57614"),
			Green: hex("#79740E"), Blue: hex("#076678"), Purple: hex("#8F3F71"), Pink: hex("#B16286"),
			Selection: hex("#EBDBB2"), Stripe: hex("#F2E5BC"), Cell: hex("#FBF1C7"), // light1, light0_soft, light0
		}},
		{"nord-light", Theme{
			Background: hex("#ECEFF4"), // nord6
			// Nord is made for dark backgrounds. Its green can't be read
			// on a light one, so Done is the accent color too.
			Accent: hex("#5E81AC"), Border: hex("#88C0D0"), // nord10, nord8
			Text: hex("#2E3440"), Muted: hex("#4C566A"), Faint: hex("#81A1C1"), // nord0, nord3, nord9
			Done: hex("#5E81AC"), Warning: hex("#BF616A"), // nord10, nord11
			// Of these only nord3, nord11 and nord10 are Nord's. The others
			// are its hues, darkened by todomux until they can be read.
			Gray: hex("#4C566A"), Red: hex("#BF616A"), Orange: hex("#9C4A14"), Yellow: hex("#7F6C1C"),
			Green: hex("#4F7F3E"), Blue: hex("#5E81AC"), Purple: hex("#7D56A6"), Pink: hex("#AF3F8A"),
			Selection: hex("#D8DEE9"), Stripe: hex("#E5E9F0"), Cell: hex("#ECEFF4"), // nord4, nord5, nord6
		}},
	}

	// terminal is the terminal's own colors. Whether its background is
	// light or dark isn't known, so it has only those that show on either:
	// cyan, as many terminals' blue is too dark to read on black. Its
	// selection, stripes and cell depend on the terminal: see
	// [Choice.OnTerminal].
	terminal = Theme{
		Accent: lipgloss.Cyan, Border: lipgloss.BrightBlack,
		Muted: lipgloss.BrightBlack, Faint: lipgloss.BrightBlack,
		Done: lipgloss.Green, Warning: lipgloss.Red,
		// There are only six hues. Blue is the bright one for the reason
		// above, and purple and pink are two magentas.
		Gray: lipgloss.BrightBlack, Red: lipgloss.Red, Orange: lipgloss.BrightRed, Yellow: lipgloss.Yellow,
		Green: lipgloss.Green, Blue: lipgloss.BrightBlue, Purple: lipgloss.Magenta, Pink: lipgloss.BrightMagenta,
	}
)
