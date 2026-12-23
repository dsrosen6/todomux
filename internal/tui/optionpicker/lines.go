package optionpicker

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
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
	// Color is the option's, or [todo.ColorNone].
	Color todo.Color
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
	add := func(l Line) {
		l.Cursor = entry == p.cursor
		lines = append(lines, l)
		entry++
	}
	option := func(o todo.Option) {
		add(Line{Kind: OptionLine, Text: o.Label, Color: o.Color, Chosen: p.Chosen(o.ID)})
	}
	opts := p.matches()
	full := len(p.Options()) + 1
	if !p.Status() {
		for _, o := range opts {
			option(o)
		}
		if p.hasNew() {
			add(Line{Kind: AddLine, Text: p.newLabel(width), Color: todo.ColorNone})
		}
	} else {
		full = len(p.Column.Categories) + max(1, len(p.Options()))
		for _, k := range p.Column.Categories {
			heading := len(lines)
			lines = append(lines, Line{Kind: CategoryLine, Text: k.Name})
			for _, s := range k.Statuses {
				if entry < len(opts) && opts[entry].ID == s.ID {
					option(s)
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

// Stops lists the positions in lines the cursor can be on: its entries, not
// the headings, notes and blank lines among them.
func Stops(lines []Line) []int {
	stops := []int{}
	for i, l := range lines {
		if l.Kind == OptionLine || l.Kind == AddLine {
			stops = append(stops, i)
		}
	}
	return stops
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
