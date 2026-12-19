package tui_test

import "testing"

// wantCopied fails the test unless the clipboard holds text and the
// footer says what was copied.
func (h *harness) wantCopied(text, footer string) {
	h.t.Helper()
	if h.clipboard != text {
		h.t.Errorf("clipboard = %q, want %q", h.clipboard, text)
	}
	h.wantFooter(footer)
}

func TestCopyChecklistTitle(t *testing.T) {
	test(t, func(t *testing.T) {
		h, v := checklistApp(t, "Milk", "Bread")
		h.press("y")
		h.wantCopied("Milk", "copied Title")
		h.press("down", "y")
		h.wantCopied("Bread", "copied Title")

		// y still answers a confirm yes, copying nothing.
		h.clipboard = ""
		h.press("ctrl+w", "x", "y")
		h.wantScreen("Empty canvas")
		h.wantTasks(v, "Milk", "Bread")
		if h.clipboard != "" {
			t.Errorf("answering a confirm copied %q", h.clipboard)
		}
	})
}

func TestCopyTableCell(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := pageApp(t)
		h.press("y")
		h.wantCopied("Report", "copied Title")
		h.press("l", "l", "l", "l", "l", "y")
		h.wantCopied("work, urgent", "copied Tags")
		// A Text value goes whole, line breaks included, though its
		// cell shows its first line.
		h.press("l", "y")
		h.wantCopied(notes, "copied Memo")

		// An empty cell copies nothing, and says so.
		h.press("end", "y")
		h.wantCopied(notes, "Memo is empty: nothing copied")
	})
}

func TestCopyTaskPageField(t *testing.T) {
	test(t, func(t *testing.T) {
		h, _ := pageApp(t)
		h.press("o", "y")
		h.wantCopied("Report", "copied Title")
		h.press("end", "y")
		h.wantCopied(body, "copied Notes")
	})
}
