package todo

// CanvasID identifies a [Canvas].
type CanvasID int64

// A Canvas is a named, tmux-style tiled arrangement of widgets. Canvases
// are saved and read as whole objects.
type Canvas struct {
	ID   CanvasID `json:"id,omitzero"`
	Name string   `json:"name"`
	// Root is the canvas's layout tree. It is nil for a canvas with no
	// widgets.
	Root Node `json:"root,omitzero"`
}

// A Node is one node of a canvas's layout tree: a [Split] or a
// [WidgetNode]. The interface is sealed.
type Node interface {
	isNode()
}

// Dir is the direction a [Split] divides its area in.
type Dir string

const (
	// LeftRight places A to the left of B.
	LeftRight Dir = "left-right"
	// TopBottom places A above B.
	TopBottom Dir = "top-bottom"
)

// Valid reports whether d is a known direction.
func (d Dir) Valid() bool { return d == LeftRight || d == TopBottom }

// A Split divides its area between two child nodes.
type Split struct {
	Dir Dir
	// Ratio is A's share of the area, strictly between 0 and 1.
	Ratio float64
	A, B  Node
}

// A WidgetNode is a widget: a leaf of the layout tree.
type WidgetNode struct {
	// ViewID is the view the widget shows, or 0 for an empty widget.
	ViewID ViewID
	// TitleOverride replaces the view's name in the widget's title bar
	// when set.
	TitleOverride string
}

func (Split) isNode()      {}
func (WidgetNode) isNode() {}

// Usage counts where the view with the given ID is shown: in how many
// widgets, on how many of canvases.
func Usage(canvases []Canvas, id ViewID) (widgets, onCanvases int) {
	for _, c := range canvases {
		if n := countWidgets(c.Root, id); n > 0 {
			widgets += n
			onCanvases++
		}
	}
	return widgets, onCanvases
}

func countWidgets(n Node, id ViewID) int {
	switch n := n.(type) {
	case Split:
		return countWidgets(n.A, id) + countWidgets(n.B, id)
	case WidgetNode:
		if n.ViewID == id {
			return 1
		}
	}
	return 0
}

// EmptyWidgets returns n with every widget showing the view with the given
// ID made an empty widget (its title override dropped too), and how many
// widgets that changed.
func EmptyWidgets(n Node, id ViewID) (Node, int) {
	switch n := n.(type) {
	case Split:
		a, i := EmptyWidgets(n.A, id)
		b, j := EmptyWidgets(n.B, id)
		n.A, n.B = a, b
		return n, i + j
	case WidgetNode:
		if n.ViewID == id {
			return WidgetNode{}, 1
		}
	}
	return n, 0
}
