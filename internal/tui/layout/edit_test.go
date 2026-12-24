package layout_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/layout"
)

// threeLeaves is 1 on the left, with 2 above 3 on the right.
var threeLeaves = layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1},
	B: layout.Split{Dir: todo.TopBottom, Ratio: 0.5, A: layout.Leaf{ID: 2}, B: layout.Leaf{ID: 3}}}

func TestSplitLeaf(t *testing.T) {
	got, ok := layout.SplitLeaf(threeLeaves, 3, todo.LeftRight, 4)
	want := layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1},
		B: layout.Split{Dir: todo.TopBottom, Ratio: 0.5, A: layout.Leaf{ID: 2},
			B: layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 3}, B: layout.Leaf{ID: 4}}}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("SplitLeaf = %+v, %v; want %+v", got, ok, want)
	}
	if _, ok := layout.SplitLeaf(threeLeaves, 9, todo.LeftRight, 4); ok {
		t.Error("SplitLeaf of a missing leaf reported ok")
	}
	got, _ = layout.SplitLeaf(layout.Leaf{ID: 1}, 1, todo.TopBottom, 2)
	if want := (layout.Split{Dir: todo.TopBottom, Ratio: 0.5, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 2}}); !reflect.DeepEqual(got, want) {
		t.Errorf("SplitLeaf of the root = %+v, want %+v", got, want)
	}
}

func TestRemove(t *testing.T) {
	tests := []struct {
		name string
		root layout.Node
		id   layout.LeafID
		want layout.Node
		ok   bool
	}{
		{"sibling leaf takes the split's place", threeLeaves, 2,
			layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 3}}, true},
		{"sibling subtree takes the root's place", threeLeaves, 1, threeLeaves.B, true},
		{"only leaf", layout.Leaf{ID: 1}, 1, nil, true},
		{"missing", threeLeaves, 9, threeLeaves, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := layout.Remove(tt.root, tt.id)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Remove = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestResize(t *testing.T) {
	ratios := func(n layout.Node) (outer, inner float64) {
		s := n.(layout.Split)
		return s.Ratio, s.B.(layout.Split).Ratio
	}
	tests := []struct {
		name         string
		id           layout.LeafID
		side         layout.Side
		outer, inner float64
		ok           bool
	}{
		{"right moves the nearest left-right divider right", 3, layout.Right, 0.55, 0.5, true},
		{"left from the left leaf", 1, layout.Left, 0.45, 0.5, true},
		{"down finds the inner top-bottom split", 2, layout.Down, 0.5, 0.55, true},
		{"up from the lower leaf", 3, layout.Up, 0.5, 0.45, true},
		{"no top-bottom split above the left leaf", 1, layout.Down, 0.5, 0.5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := layout.Resize(threeLeaves, tt.id, tt.side, 0.05)
			outer, inner := ratios(got)
			if ok != tt.ok || outer != tt.outer || inner != tt.inner {
				t.Errorf("Resize = ratios %v, %v, ok %v; want %v, %v, %v", outer, inner, ok, tt.outer, tt.inner, tt.ok)
			}
		})
	}

	t.Run("clamped", func(t *testing.T) {
		var root layout.Node = threeLeaves
		for range 30 {
			root, _ = layout.Resize(root, 1, layout.Right, 0.05)
		}
		if outer, _ := ratios(root); outer != layout.MaxRatio {
			t.Errorf("after many resizes the ratio is %v, want %v", outer, layout.MaxRatio)
		}
		if _, ok := layout.Resize(root, 1, layout.Right, 0.05); ok {
			t.Error("a resize past the limit reported ok")
		}
	})
}

func TestSetRatioAndRatioAt(t *testing.T) {
	tiling := layout.Tile(threeLeaves, layout.Rect{W: 81, H: 21}, 1)
	outer, inner := tiling.Dividers[0], tiling.Dividers[1]

	// Dragging the outer divider to column 60 of 80 usable columns.
	if got := outer.RatioAt(60, 3); got != 0.75 {
		t.Errorf("outer RatioAt(60, 3) = %v, want 0.75", got)
	}
	// The inner divider's area is the right half: 20 usable rows from
	// row 0.
	if got := inner.RatioAt(70, 5); got != 0.25 {
		t.Errorf("inner RatioAt(70, 5) = %v, want 0.25", got)
	}
	if got := outer.RatioAt(0, 0); got != layout.MinRatio {
		t.Errorf("RatioAt the edge = %v, want %v", got, layout.MinRatio)
	}

	got, ok := layout.SetRatio(threeLeaves, inner.Split, 0.25)
	if !ok || got.(layout.Split).B.(layout.Split).Ratio != 0.25 {
		t.Errorf("SetRatio(%q, 0.25) = %+v, %v", inner.Split, got, ok)
	}
	if _, ok := layout.SetRatio(threeLeaves, "a", 0.25); ok {
		t.Error("SetRatio on a leaf reported ok")
	}

	// After the drag, the divider is where the mouse left it.
	moved, _ := layout.SetRatio(threeLeaves, outer.Split, outer.RatioAt(60, 3))
	if d := layout.Tile(moved, layout.Rect{W: 81, H: 21}, 1).Dividers[0]; d.Rect.X != 60 {
		t.Errorf("after the drag the divider is at column %d, want 60", d.Rect.X)
	}
}

func TestNeighbor(t *testing.T) {
	// 1 | 2 on top, 3 spanning the bottom.
	root := layout.Split{Dir: todo.TopBottom, Ratio: 0.5,
		A: layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 2}},
		B: layout.Leaf{ID: 3}}
	tiling := layout.Tile(root, layout.Rect{W: 81, H: 21}, 1)
	tests := []struct {
		from layout.LeafID
		side layout.Side
		want layout.LeafID
		ok   bool
	}{
		{1, layout.Right, 2, true},
		{2, layout.Left, 1, true},
		{1, layout.Down, 3, true},
		{2, layout.Down, 3, true},
		{3, layout.Up, 1, true}, // a tie goes to the leftmost
		{1, layout.Left, 0, false},
		{3, layout.Down, 0, false},
		{9, layout.Up, 0, false},
	}
	for _, tt := range tests {
		got, ok := tiling.Neighbor(tt.from, tt.side)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Neighbor(%d, %v) = %d, %v; want %d, %v", tt.from, tt.side, got, ok, tt.want, tt.ok)
		}
	}
}

func TestGrow(t *testing.T) {
	tests := []struct {
		name         string
		id           layout.LeafID
		dir          todo.Dir
		step         float64
		outer, inner float64
		ok           bool
	}{
		{"the left leaf wider", 1, todo.LeftRight, 0.05, 0.55, 0.5, true},
		{"the left leaf narrower", 1, todo.LeftRight, -0.05, 0.45, 0.5, true},
		{"a leaf on the right wider", 3, todo.LeftRight, 0.05, 0.45, 0.5, true},
		{"the upper leaf taller", 2, todo.TopBottom, 0.05, 0.5, 0.55, true},
		{"the lower leaf taller", 3, todo.TopBottom, 0.05, 0.5, 0.45, true},
		{"no top-bottom split above the left leaf", 1, todo.TopBottom, 0.05, 0.5, 0.5, false},
		{"as far as it goes", 1, todo.LeftRight, 4, layout.MaxRatio, 0.5, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := layout.Grow(threeLeaves, tt.id, tt.dir, tt.step)
			s := got.(layout.Split)
			if inner := s.B.(layout.Split).Ratio; ok != tt.ok || s.Ratio != tt.outer || inner != tt.inner {
				t.Errorf("Grow = ratios %v, %v, ok %v; want %v, %v, %v", s.Ratio, inner, ok, tt.outer, tt.inner, tt.ok)
			}
		})
	}
}

func TestEvenOut(t *testing.T) {
	// 1 beside (2 above (3 beside 4)), each split divided by one of ratios.
	tree := func(outer, middle, inner float64) layout.Node {
		return layout.Split{Dir: todo.LeftRight, Ratio: outer, A: layout.Leaf{ID: 1},
			B: layout.Split{Dir: todo.TopBottom, Ratio: middle, A: layout.Leaf{ID: 2},
				B: layout.Split{Dir: todo.LeftRight, Ratio: inner, A: layout.Leaf{ID: 3}, B: layout.Leaf{ID: 4}}}}
	}
	even := tree(0.5, 0.5, 0.5)
	tests := []struct {
		name       string
		root, want layout.Node
		ok         bool
	}{
		{"every split", tree(0.7, 0.2, 0.95), even, true},
		{"only the deepest is uneven", tree(0.5, 0.5, 0.3), even, true},
		{"only the outermost is uneven", tree(0.3, 0.5, 0.5), even, true},
		{"even already", even, even, false},
		{"one widget", layout.Leaf{ID: 1}, layout.Leaf{ID: 1}, false},
		{"no widgets", nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := layout.EvenOut(tt.root)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("EvenOut = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
