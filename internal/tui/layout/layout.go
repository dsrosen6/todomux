// Package layout is the canvas's split tree as geometry: a tree of splits
// with widget leaves, tiled into screen rectangles that are used both to
// draw widgets and to hit-test the mouse. It knows nothing about what the
// leaves show or how chrome is drawn.
package layout

import (
	"math"

	"github.com/dsrosen6/todomux/internal/todo"
)

// A Rect is an area of the screen in cells.
type Rect struct {
	X, Y, W, H int
}

// Contains reports whether the cell (x, y) is inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// LeafID identifies a leaf within one tree. The TUI assigns them and maps
// each to the widget it shows.
type LeafID int

// A Node is a [Split] or a [Leaf].
type Node interface {
	isNode()
}

// A Leaf is a widget's place in the tree.
type Leaf struct {
	ID LeafID
}

// A Split divides its area between A and B. Dir and Ratio mean the same as
// in [todo.Split].
type Split struct {
	Dir   todo.Dir
	Ratio float64
	A, B  Node
}

func (Leaf) isNode()  {}
func (Split) isNode() {}

// A Path locates a node from the root: one byte per step, 'a' or 'b'. The
// root's path is "".
type Path string

// A Divider is the gutter between the two halves of a split.
type Divider struct {
	Rect Rect
	// Dir is the split's direction: a LeftRight split has a vertical
	// divider line.
	Dir todo.Dir
	// Split is the path of the split the divider belongs to.
	Split Path
	// Area is the whole area the split divides, for turning a drag into a
	// ratio.
	Area Rect
}

// A Tiling is a tree laid out in an area.
type Tiling struct {
	// Leaves maps each leaf to its rectangle.
	Leaves map[LeafID]Rect
	// Dividers lists the split gutters, parents before children.
	Dividers []Divider
}

// LeafAt returns the leaf whose rectangle contains (x, y).
func (t Tiling) LeafAt(x, y int) (LeafID, bool) {
	for id, r := range t.Leaves {
		if r.Contains(x, y) {
			return id, true
		}
	}
	return 0, false
}

// Tile lays root out in area. Splits leave a gutter cells wide between
// their halves for a divider (0 for chrome styles without shared
// dividers). Each half keeps at least one cell where the area allows. A
// nil root tiles to nothing.
func Tile(root Node, area Rect, gutter int) Tiling {
	t := Tiling{Leaves: map[LeafID]Rect{}}
	t.tile(root, area, gutter, "")
	return t
}

func (t *Tiling) tile(n Node, area Rect, gutter int, path Path) {
	switch n := n.(type) {
	case Leaf:
		t.Leaves[n.ID] = area
	case Split:
		a, div, b := divide(area, n.Dir, n.Ratio, gutter)
		t.Dividers = append(t.Dividers, Divider{Rect: div, Dir: n.Dir, Split: path, Area: area})
		t.tile(n.A, a, gutter, path+"a")
		t.tile(n.B, b, gutter, path+"b")
	}
}

// divide cuts area into A, the gutter and B.
func divide(area Rect, dir todo.Dir, ratio float64, gutter int) (a, div, b Rect) {
	size := area.W
	if dir == todo.TopBottom {
		size = area.H
	}
	avail := max(0, size-gutter)
	n := int(math.Round(float64(avail) * ratio))
	if avail >= 2 {
		n = min(max(n, 1), avail-1)
	} else {
		n = min(max(n, 0), avail)
	}
	g := min(gutter, size-n)
	if dir == todo.TopBottom {
		a = Rect{area.X, area.Y, area.W, n}
		div = Rect{area.X, area.Y + n, area.W, g}
		b = Rect{area.X, area.Y + n + g, area.W, size - n - g}
		return a, div, b
	}
	a = Rect{area.X, area.Y, n, area.H}
	div = Rect{area.X + n, area.Y, g, area.H}
	b = Rect{area.X + n + g, area.Y, size - n - g, area.H}
	return a, div, b
}

// Leaves returns the tree's leaves in order: A before B, depth first. This
// is the tab focus order.
func Leaves(root Node) []LeafID {
	var out []LeafID
	var walk func(Node)
	walk = func(n Node) {
		switch n := n.(type) {
		case Leaf:
			out = append(out, n.ID)
		case Split:
			walk(n.A)
			walk(n.B)
		}
	}
	walk(root)
	return out
}
