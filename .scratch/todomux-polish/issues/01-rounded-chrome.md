# 01: Rounded-border chrome

Context: [README](../README.md). Reference look: `prototype/chrome/main.go` on branch `prototype/rounded-chrome` (deleted 2026-12-16, last commit 95bdfdb) (functions `box`, `render`, `highlight`, `overlay`, and the palette at the top).

**What to build:** The canvas looks like the prototype instead of tmux.
- Each widget is drawn in its own rounded border (`╭╮╰╯`), with no gap between neighbours.
- The top edge carries the widget title, then a faint ` · `, then the view type and ` ▾` (for example `╭─ Inbox · checklist ▾ ───╮`). Panes with no view (the empty widget) show just a title.
- The focused widget's border is the accent colour and its title bold and bright. Other borders and titles are muted.
- The green status bar goes. One footer line replaces it: `◆ <canvas name>` on the left, the contextual key hints on the right (`key` in accent, description muted, separated by a faint ` · `), truncated to fit.
- Rows under the cursor get a subtle background across the whole row width. Inner styles must not cut it short (re-apply the background after every reset, as the prototype's `highlight` does).
- Overlays (help, settings, manager, canvas picker, confirm, view settings) are drawn as rounded-border modals with their title in the top edge, and the canvas behind them is dimmed.
- One fixed palette, from the prototype: accent `#8AADF4`, border `#45475A`, text `#CDD6F4`, muted `#7F849C`, faint `#585B70`, done `#A6DA95`, warning `#ED8796`, selection background `#313244`. Lip Gloss downsamples on terminals with fewer colours; check it stays legible at 256 and 16 colours.
- `dim_unfocused` keeps working with the new look.
- Mouse hit-testing (clicks, drag-resize) still lines up with the new borders.

**Blocked by:** None (can start immediately)

**Status:** done

- [ ] No tmux-style title bars or green status bar remain; every widget has a rounded border with title and view-type tag in the top edge
- [ ] Focus is shown by border and title colour; the footer shows the canvas name and key hints
- [ ] Cursor rows are highlighted across the full width, including rows with styled text
- [ ] All overlays are rounded modals over a dimmed canvas
- [ ] Mouse clicks and resizing hit the right widget and divider with the new geometry
- [ ] Golden/render tests updated; `go vet ./...` and `go test -race ./...` pass
