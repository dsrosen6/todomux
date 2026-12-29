package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/number"
	"github.com/dsrosen6/todomux/internal/tui/textfield"
	"github.com/dsrosen6/todomux/internal/tui/theme"
	"github.com/dsrosen6/todomux/internal/tui/values"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Columns are cut no narrower than these before the last ones are left out.
const (
	minTitleWidth  = 20
	minColumnWidth = 10
	// maxWholeWidth is the widest a number or date may be and still never
	// be cut: a date with a 12-hour clock fits.
	maxWholeWidth = 20
	// columnGap is the space between two columns.
	columnGap = "  "
)

// looks are the styles `todomux show` prints in, the app's own. Every color
// it uses is one of these.
type looks struct {
	collection, viewType, header, note lipgloss.Style
	// text is whatever has no other look.
	text lipgloss.Style
	// done is a done task's values, doneTitle its title and doneBox its
	// box in a checklist.
	done, doneTitle, doneBox lipgloss.Style
	// option is the color of an option's or status's label, or text.
	option func(todo.Color) lipgloss.Style
	// overdue is an overdue date.
	overdue lipgloss.Style
}

func appLooks(t theme.Theme) looks {
	s := widget.StylesOf(t)
	return looks{
		collection: s.Primary.Bold(true),
		viewType:   s.Faint,
		header:     s.Faint,
		note:       s.Faint,
		text:       s.Primary,
		done:       s.Faint,
		doneTitle:  s.Done,
		doneBox:    s.Good,
		overdue:    s.Warning,
		option: func(c todo.Color) lipgloss.Style {
			if c == todo.ColorNone {
				return s.Primary
			}
			return s.Option(c)
		},
	}
}

// styled is s in style. Lipgloss strikes text through a character at a
// time, which in a terminal would take apart an emoji made of several, so
// that is done here.
func styled(style lipgloss.Style, s string) string {
	if !style.GetStrikethrough() {
		return style.Render(s)
	}
	return "\x1b[9m" + style.UnsetStrikethrough().Render(s)
}

// A printer lays tasks and views out as text.
type printer struct {
	out    strings.Builder
	looks  looks
	colors colorprofile.Profile
	// width is how many cells a line may take, or 0 for any number.
	width int
}

// newPrinter returns a printer for env's output: as wide as a terminal and
// in the colors chosen, as far as it has them, or plain and as wide as need
// be when it isn't one. The terminal is asked for its background only if the
// colors depend on that.
func newPrinter(env Environment, choice theme.Choice) *printer {
	p := &printer{colors: colorprofile.NoTTY}
	light := false
	if env.Terminal != nil {
		if t := env.Terminal(); t != nil {
			p.width = t.Width
			if v, _ := env.LookupEnv("NO_COLOR"); v == "" {
				p.colors = t.Colors
			}
			if p.colors >= colorprofile.ANSI && choice.FollowsBackground() && t.Light != nil {
				light = t.Light()
			}
		}
	}
	p.looks = appLooks(choice.Theme(light))
	return p
}

// line prints s, which may be styled, cut to the width.
func (p *printer) line(s string) {
	if p.width > 0 {
		s = ansi.Truncate(s, p.width, "…")
	}
	p.out.WriteString(s + "\n")
}

// writeTo prints what p holds, in the colors its terminal has.
func (p *printer) writeTo(w io.Writer) error {
	_, err := io.WriteString(&colorprofile.Writer{Forward: w, Profile: p.colors}, p.out.String())
	return err
}

// result prints what a view shows on the day today.
func (p *printer) result(r todo.ViewResult, dates datefmt.Format, today todo.Date) {
	switch r.View.Type {
	case todo.ViewNumber:
		p.line(p.looks.text.Render(clean(number.Text(r.View.Number, r.Number))))
	case todo.ViewChecklist:
		p.checklist(r)
	default:
		p.table(r, dates, today)
	}
}

func (p *printer) checklist(r todo.ViewResult) {
	_, boxed := r.CheckColumn()
	for _, t := range r.Tasks {
		title, box := oneLine(t.Title), ""
		done := r.Checked(t)
		if boxed {
			box = values.Box(done)
		}
		if done {
			title, box = styled(p.looks.doneTitle, title), styled(p.looks.doneBox, box)
		}
		if boxed {
			box += " "
		}
		line := box + title
		if !done {
			line = styled(p.looks.text, line)
		}
		p.line(line)
	}
}

// oneLine is text of the user's as it prints on one line.
func oneLine(s string) string {
	return strings.TrimRight(clean(textfield.FirstLine(s)), " ")
}

// A textColumn is a column of a table, as text.
type textColumn struct {
	name  string
	cells []string
	right bool
	title bool
	// paint draws task i's cell, cut to what fits, in its labels' colors or as
	// an overdue date.
	paint func(i int, cut string) string
	// natural is the width that fits the name and every cell, and least
	// the width below which the column isn't cut.
	natural, least int
}

func newTextColumn(c todo.Column, tasks []todo.Task, text func(todo.Task) string) textColumn {
	tc := textColumn{name: oneLine(c.Name), right: c.Type == todo.TypeNumber, title: c.ID == todo.TitleColumnID}
	widest := 0
	for _, t := range tasks {
		s := oneLine(text(t))
		tc.cells = append(tc.cells, s)
		widest = max(widest, ansi.StringWidth(s))
	}
	tc.natural = max(widest, ansi.StringWidth(tc.name))
	tc.least = min(tc.natural, minColumnWidth)
	switch {
	case tc.title:
		tc.least = min(tc.natural, minTitleWidth)
	case c.Type == todo.TypeNumber, c.Type == todo.TypeDate:
		// Part of a number or a date would mislead.
		tc.least = max(tc.least, min(widest, maxWholeWidth))
	}
	return tc
}

// table prints the columns r shows, aligned, under a header.
func (p *printer) table(r todo.ViewResult, dates datefmt.Format, today todo.Date) {
	cols := []textColumn{newTextColumn(r.Collection.Title(), r.Tasks, func(t todo.Task) string { return t.Title })}
	for _, c := range r.Columns {
		if !c.Hidden {
			clean := cleanLabels(c.Column)
			text := func(t todo.Task) string {
				v, _ := c.Value(t)
				return values.Show(clean, v, dates)
			}
			col := newTextColumn(c.Column, r.Tasks, text)
			col.paint = func(i int, cut string) string {
				if r.Overdue(c.Column, r.Tasks[i], today) {
					return styled(p.looks.overdue, cut)
				}
				v, _ := c.Value(r.Tasks[i])
				return values.Paint(clean, v, text(r.Tasks[i]), []string{cut}, p.looks.option)[0]
			}
			cols = append(cols, col)
		}
	}
	widths := columnWidths(cols, p.width)
	left := len(cols) - len(widths)
	cols = cols[:len(widths)]

	in := func(style lipgloss.Style) func(string) string {
		return func(cut string) string { return styled(style, cut) }
	}
	p.row(cols, widths, func(c textColumn) (string, func(string) string) { return c.name, in(p.looks.header) })
	for i, t := range r.Tasks {
		done := r.Checked(t)
		p.row(cols, widths, func(c textColumn) (string, func(string) string) {
			switch {
			case done && c.title:
				return c.cells[i], in(p.looks.doneTitle)
			case done:
				return c.cells[i], in(p.looks.done)
			case c.paint != nil:
				return c.cells[i], func(cut string) string { return c.paint(i, cut) }
			}
			return c.cells[i], in(p.looks.text)
		})
	}
	if left > 0 {
		s := "s"
		if left == 1 {
			s = ""
		}
		p.line(p.looks.note.Render(fmt.Sprintf("+%d column%s not shown", left, s)))
	}
}

// cleanLabels is c with its options' and statuses' labels as they print on
// one line.
func cleanLabels(c todo.Column) todo.Column {
	clean := func(opts []todo.Option) []todo.Option {
		opts = slices.Clone(opts)
		for i := range opts {
			opts[i].Label = oneLine(opts[i].Label)
		}
		return opts
	}
	c.Options = clean(c.Options)
	c.Categories = slices.Clone(c.Categories)
	for i, k := range c.Categories {
		c.Categories[i].Statuses = clean(k.Statuses)
	}
	return c
}

// row prints one line of a table, with no spaces at its end. cell gives a
// column's text, and what draws as much of it as fits.
func (p *printer) row(cols []textColumn, widths []int, cell func(textColumn) (string, func(string) string)) {
	var b strings.Builder
	space := 0 // what goes before the next text
	for i, c := range cols {
		if i > 0 {
			space += len(columnGap)
		}
		text, paint := cell(c)
		text = ansi.Truncate(text, widths[i], "…")
		pad := widths[i] - ansi.StringWidth(text)
		if text == "" {
			space += pad
			continue
		}
		if c.right {
			space, pad = space+pad, 0
		}
		b.WriteString(strings.Repeat(" ", space) + paint(text))
		space = pad
	}
	p.line(b.String())
}

// columnWidths returns how wide to print each of cols within width cells, 0
// being no limit. When they don't fit, the widest are cut first. When that
// isn't enough the last ones are left out, and the result is shorter.
func columnWidths(cols []textColumn, width int) []int {
	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = c.natural
	}
	if width <= 0 {
		return widths
	}
	least := -len(columnGap)
	shown := 0
	for _, c := range cols {
		least += len(columnGap) + c.least
		if least > width && shown > 0 {
			break
		}
		shown++
	}
	widths = widths[:shown]
	over := (shown-1)*len(columnGap) - width
	for i := range widths {
		widths[i] = min(widths[i], max(width, cols[i].least))
		over += widths[i]
	}
	for ; over > 0; over-- {
		widest := -1
		for i, w := range widths {
			if w > cols[i].least && (widest < 0 || w >= widths[widest]) {
				widest = i
			}
		}
		if widest < 0 {
			break // one column, wider than the terminal: the line is cut
		}
		widths[widest]--
	}
	return widths
}

// list prints collections, each above its views and their types.
func (p *printer) list(list []listed) {
	width := 0
	for _, c := range list {
		for _, v := range c.views {
			width = max(width, ansi.StringWidth(oneLine(v.Name)))
		}
	}
	if p.width > 0 {
		// Room for the indent and the longest type.
		width = min(width, max(1, p.width-2*len(columnGap)-len(todo.ViewChecklist)))
	}
	for _, c := range list {
		p.line(p.looks.collection.Render(oneLine(c.Name)))
		for _, v := range c.views {
			p.line(columnGap + p.looks.text.Render(widget.Fit(oneLine(v.Name), width)) + columnGap + p.looks.viewType.Render(string(v.Type)))
		}
	}
}
