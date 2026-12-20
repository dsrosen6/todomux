package picker

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// Color is the list of the colors option o can have, and none, each drawn in
// itself, with the cursor on o's. chosen is called with the one chosen.
func Color(o todo.Option, chosen func(todo.Color) tea.Cmd) *Picker {
	colors := append(todo.Colors(), todo.ColorNone)
	p := &Picker{
		Title:  fmt.Sprintf("Color of %q", o.Label),
		Cursor: max(0, slices.Index(colors, o.Color)),
		Chosen: func(i int) tea.Cmd { return chosen(colors[i]) },
	}
	for _, c := range colors {
		name := string(c)
		p.Choices = append(p.Choices, strings.ToUpper(name[:1])+name[1:])
		p.Looks = append(p.Looks, widget.OptionLook(c))
	}
	return p
}

// Recolor returns opts with option id in color c, and the option's index. It
// reports false if that changes nothing.
func Recolor(opts []todo.Option, id todo.OptionID, c todo.Color) (out []todo.Option, i int, ok bool) {
	i = slices.IndexFunc(opts, func(o todo.Option) bool { return o.ID == id })
	if i < 0 || opts[i].Color == c {
		return nil, 0, false
	}
	out = slices.Clone(opts)
	out[i].Color = c
	return out, i, true
}
