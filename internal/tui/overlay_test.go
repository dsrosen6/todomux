package tui_test

import "testing"

// Popups open at one height, the canvas less 2 lines above and below but
// at most 20 rows, and keep it while what they show grows, shrinks or is
// replaced.
func TestPopupsKeepTheirHeight(t *testing.T) {
	// At 120×40 the canvas is 39 lines tall, so the box takes the 20-row
	// cap; it is 64 wide, centred both ways.
	fixed := rect{28, 9, 64, 20}
	cases := []struct {
		name, title string
		open        []string
		change      func(h *harness)
		changed     string
	}{
		{"view settings picker", "View settings", []string{"v"}, func(h *harness) {
			h.press("down", "down", "down", "down", "enter")
		}, "Sort by"},
		{"palette narrowed to nothing", "Command palette", []string{":"}, func(h *harness) {
			h.typeText("zzzz")
		}, "No commands match"},
		{"manager", "Collections", []string{"M"}, nil, ""},
		{"canvas picker", "Canvases", []string{"ctrl+w", "s"}, nil, ""},
		{"collection settings", "Groceries · collection settings", []string{"C"}, func(h *harness) {
			h.press("down", "down", "down", "down", "enter") // + New view…
		}, "Number"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(t *testing.T) {
				h, _ := startShared(t)
				h.press(c.open...)
				if got := h.box(c.title); got != fixed {
					t.Errorf("%s opens at %+v, want %+v:\n%s", c.title, got, fixed, h.screen())
				}
				if c.change == nil {
					return
				}
				c.change(h)
				h.wantScreen(c.changed)
				if got := h.box(c.title); got != fixed {
					t.Errorf("%s is %+v after a change, want %+v:\n%s", c.title, got, fixed, h.screen())
				}
			})
		})
	}
}
