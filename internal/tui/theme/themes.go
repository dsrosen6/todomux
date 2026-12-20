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
			Accent: hex("#8AADF4"), Border: hex("#45475A"),
			Text: hex("#CDD6F4"), Muted: hex("#7F849C"), Faint: hex("#585B70"),
			Done: hex("#A6DA95"), Warning: hex("#ED8796"),
			Selection: hex("#313244"), Stripe: hex("#262637"), Cell: hex("#45475A"),
		}},
		{"catppuccin-frappe", Theme{
			Accent: hex("#8CAAEE"), Border: hex("#51576D"), // blue, surface1
			Text: hex("#C6D0F5"), Muted: hex("#949CBB"), Faint: hex("#737994"), // text, overlay2, overlay0
			Done: hex("#A6D189"), Warning: hex("#E78284"), // green, red
			Selection: hex("#414559"), Stripe: hex("#292C3C"), Cell: hex("#51576D"), // surface0, mantle, surface1
		}},
		{"catppuccin-macchiato", Theme{
			Accent: hex("#8AADF4"), Border: hex("#494D64"),
			Text: hex("#CAD3F5"), Muted: hex("#939AB7"), Faint: hex("#6E738D"),
			Done: hex("#A6DA95"), Warning: hex("#ED8796"),
			Selection: hex("#363A4F"), Stripe: hex("#1E2030"), Cell: hex("#494D64"),
		}},
		{"catppuccin-mocha", Theme{
			Accent: hex("#89B4FA"), Border: hex("#45475A"),
			Text: hex("#CDD6F4"), Muted: hex("#9399B2"), Faint: hex("#6C7086"),
			Done: hex("#A6E3A1"), Warning: hex("#F38BA8"),
			Selection: hex("#313244"), Stripe: hex("#181825"), Cell: hex("#45475A"),
		}},
		{"tokyo-night", Theme{
			Accent: hex("#7AA2F7"), Border: hex("#3B4261"), // blue, fg_gutter
			Text: hex("#C0CAF5"), Muted: hex("#737AA2"), Faint: hex("#565F89"), // fg, dark5, comment
			Done: hex("#9ECE6A"), Warning: hex("#F7768E"), // green, red
			Selection: hex("#292E42"), Stripe: hex("#16161E"), Cell: hex("#3B4261"), // bg_highlight, bg_dark, fg_gutter
		}},
		{"tokyo-night-storm", Theme{
			Accent: hex("#7AA2F7"), Border: hex("#3B4261"),
			Text: hex("#C0CAF5"), Muted: hex("#737AA2"), Faint: hex("#565F89"),
			Done: hex("#9ECE6A"), Warning: hex("#F7768E"),
			// Its bg_highlight can hardly be told from its background.
			Selection: hex("#2E3C64"), Stripe: hex("#1F2335"), Cell: hex("#394B70"), // bg_visual, bg_dark, blue7
		}},
		{"tokyo-night-moon", Theme{
			Accent: hex("#82AAFF"), Border: hex("#3B4261"),
			Text: hex("#C8D3F5"), Muted: hex("#828BB8"), Faint: hex("#636DA6"), // fg, fg_dark, comment
			Done: hex("#C3E88D"), Warning: hex("#FF757F"),
			Selection: hex("#2F334D"), Stripe: hex("#1E2030"), Cell: hex("#3B4261"),
		}},
		{"gruvbox-dark", Theme{
			Accent: hex("#83A598"), Border: hex("#504945"), // bright_blue, dark2
			Text: hex("#EBDBB2"), Muted: hex("#A89984"), Faint: hex("#7C6F64"), // light1, light4, dark4
			Done: hex("#B8BB26"), Warning: hex("#FB4934"), // bright_green, bright_red
			Selection: hex("#3C3836"), Stripe: hex("#32302F"), Cell: hex("#504945"), // dark1, dark0_soft, dark2
		}},
		{"nord", Theme{
			Accent: hex("#88C0D0"), Border: hex("#4C566A"), // nord8, nord3
			// Faint is what nord-vim (github.com/nordtheme/vim) has for
			// comments, nord3_gui_bright, as nord3 itself is too dark.
			Text: hex("#ECEFF4"), Muted: hex("#81A1C1"), Faint: hex("#616E88"), // nord6, nord9
			Done: hex("#A3BE8C"), Warning: hex("#BF616A"), // nord14, nord11
			Selection: hex("#434C5E"), Stripe: hex("#3B4252"), Cell: hex("#4C566A"), // nord2, nord1, nord3
		}},
	}

	// Light themes have Cell the color of their background, which is the
	// one lighter than their selection that the accent color is readable on.
	lightThemes = []named{
		{"todomux", Theme{
			Accent: hex("#2F5FC4"), Border: hex("#BCC0CC"),
			Text: hex("#3A3C50"), Muted: hex("#6A6D82"), Faint: hex("#9599AB"),
			Done: hex("#2F7D32"), Warning: hex("#C2283F"),
			Selection: hex("#DDE1EC"), Stripe: hex("#F1F2F6"), Cell: hex("#FFFFFF"),
		}},
		{"catppuccin-latte", Theme{
			Accent: hex("#1E66F5"), Border: hex("#BCC0CC"), // blue, surface1
			Text: hex("#4C4F69"), Muted: hex("#6C6F85"), Faint: hex("#9CA0B0"), // text, subtext0, overlay0
			Done: hex("#40A02B"), Warning: hex("#D20F39"), // green, red
			Selection: hex("#CCD0DA"), Stripe: hex("#E6E9EF"), Cell: hex("#EFF1F5"), // surface0, mantle, base
		}},
		{"tokyo-night-day", Theme{
			// Its text is blue, which its blue wouldn't stand out from.
			Accent: hex("#7847BD"), Border: hex("#A8AECB"), // purple, fg_gutter
			Text: hex("#3760BF"), Muted: hex("#68709A"), Faint: hex("#8990B3"), // fg, dark5, dark3
			Done: hex("#587539"), Warning: hex("#C64343"), // green, error
			Selection: hex("#C4C8DA"), Stripe: hex("#D0D5E3"), Cell: hex("#E1E2E7"), // bg_highlight, bg_dark, bg
		}},
		{"gruvbox-light", Theme{
			Accent: hex("#076678"), Border: hex("#D5C4A1"), // faded_blue, light2
			Text: hex("#3C3836"), Muted: hex("#7C6F64"), Faint: hex("#A89984"), // dark1, dark4, light4
			Done: hex("#79740E"), Warning: hex("#9D0006"), // faded_green, faded_red
			Selection: hex("#EBDBB2"), Stripe: hex("#F2E5BC"), Cell: hex("#FBF1C7"), // light1, light0_soft, light0
		}},
		{"nord-light", Theme{
			// Nord is made for dark backgrounds. Its green can't be read
			// on a light one, so Done is the accent color too.
			Accent: hex("#5E81AC"), Border: hex("#88C0D0"), // nord10, nord8
			Text: hex("#2E3440"), Muted: hex("#4C566A"), Faint: hex("#81A1C1"), // nord0, nord3, nord9
			Done: hex("#5E81AC"), Warning: hex("#BF616A"), // nord10, nord11
			Selection: hex("#D8DEE9"), Stripe: hex("#E5E9F0"), Cell: hex("#ECEFF4"), // nord4, nord5, nord6
		}},
	}

	// terminal is the terminal's own colors. Whether its background is
	// light or dark isn't known, so it has only those that show on either:
	// cyan, as many terminals' blue is too dark to read on black, and
	// reverse video for the selection, as no color goes with both.
	terminal = Theme{
		Accent: lipgloss.Cyan, Border: lipgloss.BrightBlack,
		Muted: lipgloss.BrightBlack, Faint: lipgloss.BrightBlack,
		Done: lipgloss.Green, Warning: lipgloss.Red,
	}
)
