package layout_test

import (
	"reflect"
	"testing"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/layout"
)

func TestTile(t *testing.T) {
	area := layout.Rect{X: 0, Y: 0, W: 81, H: 23}
	tests := []struct {
		name   string
		root   layout.Node
		gutter int
		leaves map[layout.LeafID]layout.Rect
		divs   []layout.Rect
	}{
		{
			name:   "empty",
			root:   nil,
			gutter: 1,
			leaves: map[layout.LeafID]layout.Rect{},
		},
		{
			name:   "single leaf fills the area",
			root:   layout.Leaf{ID: 1},
			gutter: 1,
			leaves: map[layout.LeafID]layout.Rect{1: area},
		},
		{
			name:   "left-right halves share a one-cell divider",
			root:   layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 2}},
			gutter: 1,
			leaves: map[layout.LeafID]layout.Rect{
				1: {X: 0, Y: 0, W: 40, H: 23},
				2: {X: 41, Y: 0, W: 40, H: 23},
			},
			divs: []layout.Rect{{X: 40, Y: 0, W: 1, H: 23}},
		},
		{
			name: "nested top-bottom in the right half",
			root: layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1},
				B: layout.Split{Dir: todo.TopBottom, Ratio: 0.25, A: layout.Leaf{ID: 2}, B: layout.Leaf{ID: 3}}},
			gutter: 1,
			leaves: map[layout.LeafID]layout.Rect{
				1: {X: 0, Y: 0, W: 40, H: 23},
				2: {X: 41, Y: 0, W: 40, H: 6},
				3: {X: 41, Y: 7, W: 40, H: 16},
			},
			divs: []layout.Rect{{X: 40, Y: 0, W: 1, H: 23}, {X: 41, Y: 6, W: 40, H: 1}},
		},
		{
			name:   "extreme ratio keeps one cell per half",
			root:   layout.Split{Dir: todo.LeftRight, Ratio: 0.001, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 2}},
			gutter: 1,
			leaves: map[layout.LeafID]layout.Rect{
				1: {X: 0, Y: 0, W: 1, H: 23},
				2: {X: 2, Y: 0, W: 79, H: 23},
			},
			divs: []layout.Rect{{X: 1, Y: 0, W: 1, H: 23}},
		},
		{
			name:   "no gutter",
			root:   layout.Split{Dir: todo.TopBottom, Ratio: 0.5, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 2}},
			gutter: 0,
			leaves: map[layout.LeafID]layout.Rect{
				1: {X: 0, Y: 0, W: 81, H: 12},
				2: {X: 0, Y: 12, W: 81, H: 11},
			},
			divs: []layout.Rect{{X: 0, Y: 12, W: 81, H: 0}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := layout.Tile(tt.root, area, tt.gutter)
			if !reflect.DeepEqual(got.Leaves, tt.leaves) {
				t.Errorf("leaves = %v, want %v", got.Leaves, tt.leaves)
			}
			var divs []layout.Rect
			for _, d := range got.Dividers {
				divs = append(divs, d.Rect)
			}
			if !reflect.DeepEqual(divs, tt.divs) {
				t.Errorf("dividers = %v, want %v", divs, tt.divs)
			}
		})
	}
}

func TestTileDividerPaths(t *testing.T) {
	root := layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1},
		B: layout.Split{Dir: todo.TopBottom, Ratio: 0.5, A: layout.Leaf{ID: 2}, B: layout.Leaf{ID: 3}}}
	got := layout.Tile(root, layout.Rect{W: 80, H: 20}, 1)
	var paths []layout.Path
	for _, d := range got.Dividers {
		paths = append(paths, d.Split)
	}
	if want := []layout.Path{"", "b"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("divider paths = %q, want %q", paths, want)
	}
}

func TestLeafAt(t *testing.T) {
	root := layout.Split{Dir: todo.LeftRight, Ratio: 0.5, A: layout.Leaf{ID: 1}, B: layout.Leaf{ID: 2}}
	tiling := layout.Tile(root, layout.Rect{W: 81, H: 10}, 1)
	for _, tt := range []struct {
		x, y int
		id   layout.LeafID
		ok   bool
	}{
		{0, 0, 1, true},
		{39, 9, 1, true},
		{40, 5, 0, false}, // the divider
		{41, 0, 2, true},
		{81, 0, 0, false},
	} {
		id, ok := tiling.LeafAt(tt.x, tt.y)
		if id != tt.id || ok != tt.ok {
			t.Errorf("LeafAt(%d, %d) = %d, %v; want %d, %v", tt.x, tt.y, id, ok, tt.id, tt.ok)
		}
	}
}

func TestLeaves(t *testing.T) {
	root := layout.Split{Dir: todo.LeftRight, Ratio: 0.5,
		A: layout.Split{Dir: todo.TopBottom, Ratio: 0.5, A: layout.Leaf{ID: 3}, B: layout.Leaf{ID: 1}},
		B: layout.Leaf{ID: 2}}
	if got, want := layout.Leaves(root), []layout.LeafID{3, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("Leaves = %v, want %v", got, want)
	}
	if got := layout.Leaves(nil); got != nil {
		t.Errorf("Leaves(nil) = %v, want nil", got)
	}
}
