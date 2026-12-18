package optionpicker

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// prompt is the filter line with nothing typed.
const prompt = "type to filter"

// FilterLine draws the line above the options, width cells wide: the text
// typed, or a faint prompt with the cursor on it.
func (p *Picker) FilterLine(width int) string {
	switch {
	case p.typed():
		return p.filter.View(width)
	case p.Naming:
		return widget.Fit(widget.Faint.Render(prompt), width) // typing goes to the name
	}
	return widget.Fit(widget.Cursor.Render(prompt[:1])+widget.Faint.Render(prompt[1:]), width)
}

// A Line is one line of the picker's list, for its owner to draw.
type Line struct {
	Kind LineKind
	// Text is the option's label, or the line's words.
	Text string
	// Chosen is set on an option in the choice, and Cursor on the entry
	// under the cursor.
	Chosen, Cursor bool
}

// A LineKind says what a [Line] is.
type LineKind int

const (
	// OptionLine is an option or status.
	OptionLine LineKind = iota
	// AddLine is the entry that adds an option.
	AddLine
	// CategoryLine is the heading over a Status's statuses.
	CategoryLine
	// NoteLine says why there is nothing to choose.
	NoteLine
	// BlankLine fills the list, so that it keeps its height as the filter
	// narrows it.
	BlankLine
)

// Lines lists the options the filter leaves, a Status's under their
// categories, as many lines as with nothing typed. The text of the entry
// that adds an option is cut short to width cells.
func (p *Picker) Lines(width int) []Line {
	var lines []Line
	entry := 0
	add := func(k LineKind, text string, chosen bool) {
		lines = append(lines, Line{Kind: k, Text: text, Chosen: chosen, Cursor: entry == p.cursor})
		entry++
	}
	opts := p.matches()
	full := len(p.Options()) + 1
	if !p.Status() {
		for _, o := range opts {
			add(OptionLine, o.Label, p.Chosen(o.ID))
		}
		if p.hasNew() {
			add(AddLine, p.newLabel(width), false)
		}
	} else {
		full = len(p.Column.Categories) + max(1, len(p.Options()))
		for _, k := range p.Column.Categories {
			heading := len(lines)
			lines = append(lines, Line{Kind: CategoryLine, Text: k.Name})
			for _, s := range k.Statuses {
				if entry < len(opts) && opts[entry].ID == s.ID {
					add(OptionLine, s.Label, p.Chosen(s.ID))
				}
			}
			if p.typed() && len(lines) == heading+1 {
				lines = lines[:heading] // none of its statuses match
			}
		}
		switch {
		case len(p.Options()) == 0:
			lines = append(lines, Line{Kind: NoteLine, Text: "No statuses yet"})
		case len(opts) == 0:
			lines = append(lines, Line{Kind: NoteLine, Text: "No options match"})
		}
	}
	for len(lines) < full {
		lines = append(lines, Line{Kind: BlankLine})
	}
	return lines
}

// newLabel is the entry that adds an option, in width cells: the text
// typed is cut short inside its quotes.
func (p *Picker) newLabel(width int) string {
	if !p.typed() {
		return newOption
	}
	const before, after = `+ New option "`, `"`
	room := max(1, width-len(before)-len(after))
	return before + ansi.Truncate(p.text(), room, "…") + after
}
