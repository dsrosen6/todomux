package mcpserver

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/dsrosen6/todomux/internal/todo"
)

// This file turns a canvas's layout into the form assistants read and
// write, and back. The service has a binary tree of splits, each with a
// ratio. Assistants get rows of any number of parts, each with its share
// of the row: that is how a user says it, and three widgets of the same
// width are three parts, not a third beside two halves of the rest.

// A layoutPart is a widget, or parts side by side or one above another, as
// tools give it and take it.
type layoutPart struct {
	// Widget numbers the widgets of a canvas from 1, in order.
	Widget int `json:"widget,omitzero"`
	// View is null for an empty widget, and not set for parts.
	View  part[string] `json:"view,omitzero"`
	Title string       `json:"title,omitzero"`
	// Trashed is the widget's link to a deleted view (see
	// [todo.WidgetNode.Trashed]).
	Trashed   todo.ViewID  `json:"trashed_view,omitzero"`
	LeftRight []layoutPart `json:"left_to_right,omitzero"`
	TopBottom []layoutPart `json:"top_to_bottom,omitzero"`
	// Share is the part's share of those it is among.
	Share *float64 `json:"share,omitzero"`
}

// A layoutArg is a layout not yet read: null for no widgets.
type layoutArg struct {
	set bool
	raw jsontext.Value
}

// UnmarshalJSON is called for null too.
func (l *layoutArg) UnmarshalJSON(b []byte) error {
	*l = layoutArg{set: true, raw: slices.Clone(b)}
	return nil
}

// tile returns the layout l, whose widgets show views, with old's links to
// deleted views where l numbers a widget of old's and leaves it empty.
func (l layoutArg) tile(views []todo.View, old *tile) (*tile, error) {
	if l.raw.Kind() == jsontext.KindNull {
		return nil, nil
	}
	var p layoutPart
	if err := json.Unmarshal(l.raw, &p, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("layout can't be read: %s. Each part of it is a widget, %s, or parts in left_to_right or top_to_bottom", misread(err), widgetForms)
	}
	if p.Share != nil {
		return nil, errors.New("share is for the parts in left_to_right or top_to_bottom: the layout itself takes the whole canvas")
	}
	return p.tile(views, old)
}

// widgetForms says how a widget is written in a layout.
const widgetForms = `such as {"view":"Today"}, or {"view":null} for an empty one`

// partKeys are the keys of a [layoutPart] and what each must be.
var partKeys = []struct{ key, want string }{
	{"view", "text, the name of a view, or null for an empty widget"},
	{"left_to_right", "a list of parts"},
	{"top_to_bottom", "a list of parts"},
	{"share", "a number, such as 0.5"},
	{"title", "text"},
	{"widget", "a whole number"},
	{"trashed_view", "a whole number"},
}

// misread says where in a layout err, from reading it as a [layoutPart],
// arose, and what belongs there. The error's own text names Go's types.
func misread(err error) string {
	var at jsontext.Pointer
	if e, ok := errors.AsType[*json.SemanticError](err); ok {
		at = e.JSONPointer
	}
	// A key and the number of a part take turns, down to where it is. A
	// key at the end is what is wrong in that part.
	part, key := "the layout", ""
	for tok := range at.Tokens() {
		if key == "" {
			key = tok
			continue
		}
		i, err := strconv.Atoi(tok)
		if err != nil {
			break // unreachable: only lists of parts have anything in them
		}
		in := ""
		if part != "the layout" {
			in = " in " + part
		}
		part, key = fmt.Sprintf("part %d of %s%s", i+1, key, in), ""
	}
	switch {
	case errors.Is(err, json.ErrUnknownName):
		var keys []string
		for _, k := range partKeys {
			keys = append(keys, k.key)
		}
		return fmt.Sprintf("%s has %q, which isn't a key it can have. Those are %s", part, key, strings.Join(keys, ", "))
	case key == "":
		return part + " must be an object"
	}
	for _, k := range partKeys {
		if k.key == key {
			return fmt.Sprintf("%s of %s must be %s", key, part, k.want)
		}
	}
	return part + " has something wrong in it" // unreachable: every key is in partKeys
}

func (p layoutPart) tile(views []todo.View, old *tile) (*tile, error) {
	dir, parts := todo.LeftRight, p.LeftRight
	if p.TopBottom != nil {
		dir, parts = todo.TopBottom, p.TopBottom
	}
	switch {
	case parts == nil:
		return p.widget(views, old)
	case p.LeftRight != nil && p.TopBottom != nil:
		return nil, errors.New("a part has both left_to_right and top_to_bottom: put one inside a part of the other")
	case p.View.set || p.Title != "" || p.Trashed != 0:
		return nil, errors.New("a part has both a widget and parts of its own: put the widget among the parts")
	case len(parts) == 0:
		return nil, fmt.Errorf("left_to_right and top_to_bottom take two or more parts. One that is a widget is written %s", widgetForms)
	}
	var kids []*tile
	var given []*float64
	for _, k := range parts {
		t, err := k.tile(views, old)
		if err != nil {
			return nil, err
		}
		kids, given = append(kids, t), append(given, k.Share)
	}
	shares, err := fill(given)
	if err != nil {
		return nil, err
	}
	return join(dir, kids, shares), nil
}

// widget returns the widget p describes.
func (p layoutPart) widget(views []todo.View, old *tile) (*tile, error) {
	w := todo.WidgetNode{TitleOverride: p.Title, Trashed: p.Trashed}
	switch {
	case p.View.value != "":
		v, err := byName("view", "", p.View.value, views, viewName)
		if err != nil {
			return nil, err
		}
		w.ViewID, w.Trashed = v.ID, 0
	case !p.View.set && p.Trashed == 0:
		return nil, fmt.Errorf("a part of the layout has no view and no parts. A widget is written %s", widgetForms)
	case p.Trashed == 0:
		if was := old.find(p.Widget); was != nil && was.w.Trashed != 0 {
			w.Trashed = was.w.Trashed
			if w.TitleOverride == "" {
				w.TitleOverride = was.w.TitleOverride
			}
		}
	}
	return &tile{w: w}, nil
}

func viewName(v todo.View) string { return v.Name }

// fill returns the shares of parts given some of them, adding up to 1: the
// others divide what is left equally.
func fill(given []*float64) ([]float64, error) {
	sum, without := 0.0, 0
	for _, s := range given {
		switch {
		case s == nil:
			without++
		case *s <= 0:
			return nil, fmt.Errorf("a share is more than 0, not %v", *s)
		default:
			sum += *s
		}
	}
	if without > 0 && sum >= 1 {
		return nil, fmt.Errorf("the shares given add up to %v, which leaves nothing for the parts without one: give them as parts of 1, such as 0.67, or give every part one", sum)
	}
	out := make([]float64, len(given))
	for i, s := range given {
		switch {
		case s == nil:
			out[i] = (1 - sum) / float64(without)
		case without > 0 || math.Abs(sum-1) < 1e-9:
			out[i] = *s
		default:
			out[i] = *s / sum
		}
	}
	return out, nil
}

// A tile is a node of a layout being read or changed: two tiles with a
// divider between, or the widget w.
type tile struct {
	dir   todo.Dir
	ratio float64
	a, b  *tile // nil for a widget

	w todo.WidgetNode
	// n is the widget's number when the canvas was read, 0 for a new one.
	n int
}

// tileOf returns n as tiles, its widgets numbered in order.
func tileOf(n todo.Node) *tile {
	last := 0
	var of func(todo.Node) *tile
	of = func(n todo.Node) *tile {
		switch n := n.(type) {
		case todo.Split:
			a := of(n.A)
			return &tile{dir: n.Dir, ratio: n.Ratio, a: a, b: of(n.B)}
		case todo.WidgetNode:
			last++
			return &tile{w: n, n: last}
		}
		return nil
	}
	return of(n)
}

// node returns t as the service takes it.
func (t *tile) node() todo.Node {
	switch {
	case t == nil:
		return nil
	case t.a == nil:
		return t.w
	}
	return todo.Split{Dir: t.dir, Ratio: t.ratio, A: t.a.node(), B: t.b.node()}
}

// widgets returns t's widgets in order.
func (t *tile) widgets() []*tile {
	switch {
	case t == nil:
		return nil
	case t.a == nil:
		return []*tile{t}
	}
	return append(t.a.widgets(), t.b.widgets()...)
}

// find returns the widget of t numbered n, or nil.
func (t *tile) find(n int) *tile {
	for _, w := range t.widgets() {
		if w.n == n && n != 0 {
			return w
		}
	}
	return nil
}

// without returns t less its widget numbered n, whose neighbour takes its
// place, as when the app closes one.
func (t *tile) without(n int) *tile {
	switch {
	case t.a == nil:
		if t.n == n {
			return nil
		}
		return t
	}
	a, b := t.a.without(n), t.b.without(n)
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return &tile{dir: t.dir, ratio: t.ratio, a: a, b: b}
}

// parts returns the parts of t, two tiles divided, and their shares: all of
// a row that the app builds by splitting its last part again. [join] makes
// exactly t of them.
func (t *tile) parts() ([]*tile, []float64) {
	kids, ratios := []*tile{t.a}, []float64{t.ratio}
	last := t.b
	for last.a != nil && last.dir == t.dir {
		kids, ratios = append(kids, last.a), append(ratios, last.ratio)
		last = last.b
	}
	kids = append(kids, last)

	equal, _ := fill(make([]*float64, len(kids))) // of none given
	if slices.Equal(ratiosOf(equal), ratios) {
		return kids, equal
	}
	shares, rest := []float64{t.ratio}, 1-t.ratio
	for _, r := range ratios[1:] {
		shares, rest = append(shares, tidy(rest*r)), rest*(1-r)
	}
	shares = append(shares, tidy(rest))
	if !slices.Equal(ratiosOf(shares), ratios) {
		// No shares give these very ratios back, so they stay a part
		// within a part. The app makes no such ratios.
		return []*tile{t.a, t.b}, []float64{t.ratio, tidy(1 - t.ratio)}
	}
	return kids, shares
}

// tidy returns share x, more than 0, without what calculating with it has
// left in its last digits.
func tidy(x float64) float64 {
	if r := math.Round(x*1e12) / 1e12; r > 0 {
		return r
	}
	return x
}

// join returns kids in a row with the given shares, which add up to 1.
func join(dir todo.Dir, kids []*tile, shares []float64) *tile {
	last := len(kids) - 1
	t := kids[last]
	for i, r := range slices.Backward(ratiosOf(shares)) {
		t = &tile{dir: dir, ratio: r, a: kids[i], b: t}
	}
	return t
}

// ratiosOf returns each share, less the last, as the ratio of a split
// between it and all that follow.
func ratiosOf(shares []float64) []float64 {
	var out []float64
	rest := 1.0
	for i, s := range shares[:len(shares)-1] {
		if i == 0 {
			out = append(out, s) // to the last digit
		} else {
			out = append(out, fraction(s/rest))
		}
		rest = 0
		for _, later := range shares[i+1:] {
			rest += later
		}
	}
	return out
}

// fraction returns the simple fraction that x is all but exactly, or x.
// Ratios are such fractions, as the app sets them in hundredths and in
// cells of the screen, and dividing one share by others misses by a little.
func fraction(x float64) float64 {
	for d := 1.0; d <= 10_000; d++ {
		if f := math.Round(x*d) / d; math.Abs(f-x) < 1e-10 && f > 0 && f < 1 {
			return f
		}
	}
	return x
}

// layout returns t in the form tools give, nil for no widgets. names are
// the views'.
func (t *tile) layout(names map[todo.ViewID]string) *layoutPart {
	if t == nil {
		return nil
	}
	last := 0
	p := t.part(names, &last)
	return &p
}

func (t *tile) part(names map[todo.ViewID]string, last *int) layoutPart {
	if t.a == nil {
		*last++
		p := layoutPart{Widget: *last, Title: t.w.TitleOverride, Trashed: t.w.Trashed}
		p.View = part[string]{set: true, value: names[t.w.ViewID]}
		if p.View.value == "" && t.w.ViewID != 0 {
			p.Trashed = t.w.ViewID // deleted since the canvas was read
		}
		return p
	}
	kids, shares := t.parts()
	equal, _ := fill(make([]*float64, len(kids)))
	var out []layoutPart
	for i, k := range kids {
		p := k.part(names, last)
		if !slices.Equal(shares, equal) {
			p.Share = &shares[i]
		}
		out = append(out, p)
	}
	if t.dir == todo.LeftRight {
		return layoutPart{LeftRight: out}
	}
	return layoutPart{TopBottom: out}
}

// resized returns t with share for the part that widget n is in of the
// innermost row in dir around it. The row's other parts keep their
// proportions. It returns nil when there is no such row.
func (t *tile) resized(n int, dir todo.Dir, share float64) *tile {
	if t.a == nil {
		return nil
	}
	kids, shares := t.parts()
	i := slices.IndexFunc(kids, func(k *tile) bool { return k.find(n) != nil })
	if i < 0 {
		return nil
	}
	if k := kids[i].resized(n, dir, share); k != nil {
		kids[i] = k
		// By the splits there were, whose ratios stay as they are.
		return t.replaced(i, len(kids)-1, k)
	}
	if t.dir != dir {
		return nil
	}
	if old := shares[i]; math.Abs(old-share) > 1e-9 {
		for j := range shares {
			shares[j] = tidy(shares[j] * (1 - share) / (1 - old))
		}
		shares[i] = share
		return join(dir, kids, shares)
	}
	return t
}

// replaced returns t, a row whose last part is number last, with k as part
// number i.
func (t *tile) replaced(i, last int, k *tile) *tile {
	switch {
	case i == 0 && last == 0:
		return k
	case i == 0:
		return &tile{dir: t.dir, ratio: t.ratio, a: k, b: t.b}
	}
	return &tile{dir: t.dir, ratio: t.ratio, a: t.a, b: t.b.replaced(i-1, last-1, k)}
}
