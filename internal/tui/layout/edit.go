package layout

import (
	"cmp"
	"math"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Ratios are kept within these bounds, so neither half of a split can be
// shrunk to nothing.
const (
	MinRatio = 0.05
	MaxRatio = 0.95
)

// evenRatio divides a split evenly.
const evenRatio = 0.5

// ClampRatio keeps r within [MinRatio, MaxRatio].
func ClampRatio(r float64) float64 {
	return min(max(r, MinRatio), MaxRatio)
}

// A Side is a direction on screen, for moving focus and resizing.
type Side int

const (
	Left Side = iota
	Right
	Up
	Down
)

// axis returns the split direction that divides along s, and whether s
// points towards B (right or down).
func (s Side) axis() (dir todo.Dir, forward bool) {
	switch s {
	case Left:
		return todo.LeftRight, false
	case Right:
		return todo.LeftRight, true
	case Up:
		return todo.TopBottom, false
	}
	return todo.TopBottom, true
}

// The tree operations below return a new tree and leave the one they were
// given unchanged. Each reports false, returning root as it was, when the
// leaf or split it names isn't in the tree or there is nothing to do.

// SplitLeaf replaces the leaf target with a split in dir, half and half,
// holding target in A and a new leaf added in B.
func SplitLeaf(root Node, target LeafID, dir todo.Dir, added LeafID) (Node, bool) {
	p, ok := pathTo(root, target)
	if !ok {
		return root, false
	}
	return replace(root, p, Split{Dir: dir, Ratio: evenRatio, A: Leaf{ID: target}, B: Leaf{ID: added}}), true
}

// Remove takes the leaf id out of the tree: its sibling takes its parent
// split's place. Removing the only leaf leaves a nil tree.
func Remove(root Node, id LeafID) (Node, bool) {
	p, ok := pathTo(root, id)
	switch {
	case !ok:
		return root, false
	case p == "":
		return nil, true
	}
	parent, last := p[:len(p)-1], p[len(p)-1]
	sibling := parent + "a"
	if last == 'a' {
		sibling = parent + "b"
	}
	return replace(root, parent, at(root, sibling)), true
}

// Resize moves the divider of the nearest split above id that divides
// along side, by step (a share of the split's area) towards side.
func Resize(root Node, id LeafID, side Side, step float64) (Node, bool) {
	p, ok := pathTo(root, id)
	if !ok {
		return root, false
	}
	dir, forward := side.axis()
	if !forward {
		step = -step
	}
	return moveDivider(root, p, dir, func(bool) float64 { return step })
}

// Grow makes the leaf id larger along dir by step (a share of the area of the
// nearest split above it that divides that way), or smaller when step is
// negative, whichever side of the split's divider it is on.
func Grow(root Node, id LeafID, dir todo.Dir, step float64) (Node, bool) {
	p, ok := pathTo(root, id)
	if !ok {
		return root, false
	}
	return moveDivider(root, p, dir, func(inA bool) float64 {
		if inA {
			return step
		}
		return -step
	})
}

// moveDivider moves the divider of the nearest split above p that divides
// along dir by what step returns, given whether p is in the split's A.
func moveDivider(root Node, p Path, dir todo.Dir, step func(inA bool) float64) (Node, bool) {
	for len(p) > 0 {
		inA := p[len(p)-1] == 'a'
		p = p[:len(p)-1]
		s := at(root, p).(Split)
		if s.Dir != dir {
			continue
		}
		// Round away float noise so saved ratios stay tidy.
		ratio := ClampRatio(math.Round((s.Ratio+step(inA))*100) / 100)
		if ratio == s.Ratio {
			return root, false
		}
		s.Ratio = ratio
		return replace(root, p, s), true
	}
	return root, false
}

// SetRatio sets the ratio of the split at p, clamped.
func SetRatio(root Node, p Path, ratio float64) (Node, bool) {
	s, ok := at(root, p).(Split)
	if !ok {
		return root, false
	}
	s.Ratio = ClampRatio(ratio)
	return replace(root, p, s), true
}

// EvenOut divides every split of the tree evenly between its halves.
func EvenOut(root Node) (Node, bool) {
	s, ok := root.(Split)
	if !ok {
		return root, false
	}
	a, changedA := EvenOut(s.A)
	b, changedB := EvenOut(s.B)
	if s.Ratio == evenRatio && !changedA && !changedB {
		return root, false
	}
	return Split{Dir: s.Dir, Ratio: evenRatio, A: a, B: b}, true
}

// RatioAt returns the ratio that puts d's divider at the cell (x, y), such
// as where the mouse dragged it, clamped.
func (d Divider) RatioAt(x, y int) float64 {
	pos, start, size, gutter := x, d.Area.X, d.Area.W, d.Rect.W
	if d.Dir == todo.TopBottom {
		pos, start, size, gutter = y, d.Area.Y, d.Area.H, d.Rect.H
	}
	avail := size - gutter
	if avail <= 0 {
		return 0.5
	}
	return ClampRatio(float64(pos-start) / float64(avail))
}

// Neighbor returns the nearest leaf on side of the leaf from that overlaps
// it on the other axis. Ties go to the leaf that overlaps it most, then to
// the topmost or leftmost.
func (t Tiling) Neighbor(from LeafID, side Side) (LeafID, bool) {
	f, ok := t.Leaves[from]
	if !ok {
		return 0, false
	}
	type candidate struct {
		id               LeafID
		gap, overlap, at int
	}
	var best *candidate
	for id, r := range t.Leaves {
		if id == from {
			continue
		}
		c := candidate{id: id, gap: -1}
		switch side {
		case Left:
			c.gap, c.overlap, c.at = f.X-(r.X+r.W), overlap(f.Y, f.H, r.Y, r.H), r.Y
		case Right:
			c.gap, c.overlap, c.at = r.X-(f.X+f.W), overlap(f.Y, f.H, r.Y, r.H), r.Y
		case Up:
			c.gap, c.overlap, c.at = f.Y-(r.Y+r.H), overlap(f.X, f.W, r.X, r.W), r.X
		case Down:
			c.gap, c.overlap, c.at = r.Y-(f.Y+f.H), overlap(f.X, f.W, r.X, r.W), r.X
		}
		if c.gap < 0 || c.overlap <= 0 {
			continue
		}
		if best == nil || cmp.Or(
			cmp.Compare(c.gap, best.gap),
			cmp.Compare(best.overlap, c.overlap),
			cmp.Compare(c.at, best.at),
		) < 0 {
			best = &c
		}
	}
	if best == nil {
		return 0, false
	}
	return best.id, true
}

// overlap returns how many cells the spans [a, a+an) and [b, b+bn) share.
func overlap(a, an, b, bn int) int {
	return max(0, min(a+an, b+bn)-max(a, b))
}

// pathTo returns the path of the leaf id.
func pathTo(n Node, id LeafID) (Path, bool) {
	switch n := n.(type) {
	case Leaf:
		return "", n.ID == id
	case Split:
		if p, ok := pathTo(n.A, id); ok {
			return "a" + p, true
		}
		if p, ok := pathTo(n.B, id); ok {
			return "b" + p, true
		}
	}
	return "", false
}

// at returns the node at p, or nil if there is none.
func at(n Node, p Path) Node {
	for _, step := range []byte(p) {
		s, ok := n.(Split)
		if !ok {
			return nil
		}
		if step == 'a' {
			n = s.A
		} else {
			n = s.B
		}
	}
	return n
}

// replace returns n with the node at p replaced by with. p must exist.
func replace(n Node, p Path, with Node) Node {
	if p == "" {
		return with
	}
	s := n.(Split)
	if p[0] == 'a' {
		s.A = replace(s.A, p[1:], with)
	} else {
		s.B = replace(s.B, p[1:], with)
	}
	return s
}
