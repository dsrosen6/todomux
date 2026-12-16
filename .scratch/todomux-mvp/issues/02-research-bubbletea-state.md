# Research: current Bubble Tea ecosystem

Type: research
Status: resolved

## Question

What is the current major version of Bubble Tea, Lip Gloss, and Bubbles, and their Go version requirements? What does mouse support cover today (click, drag, scroll, motion, cell-level hit testing)? What are the established ways to build tmux-style split layouts and focus management? Is there an editable table component in Bubbles or a reputable third-party one, and what would inline cell editing cost to build ourselves?

## Answer

Full findings with sources: [../research/bubbletea-state.md](../research/bubbletea-state.md)

- **Versions:** v2 is current for all three libraries.
  - Bubble Tea v2.3.0 (`charm.land/bubbletea/v2`)
  - Lip Gloss v2.1.1 (`charm.land/lipgloss/v2`)
  - Bubbles v2.2.2 (`charm.land/bubbles/v2`)
  - All three require Go ≥ 1.26, so Go 1.27.5 is fine.
  - In v2, `View()` returns a `tea.View` struct, and terminal modes (alt screen, mouse) are fields on it.
- **Mouse:**
  - `View.MouseMode = MouseModeCellMotion` gives click, release, wheel and drag (motion while a button is held). `MouseModeAllMotion` adds hover.
  - There are separate typed messages (`MouseClickMsg`, `MouseReleaseMsg`, `MouseMotionMsg`, `MouseWheelMsg`) with 0-based cell X/Y, the button and modifier keys.
  - Drag is something we compose from click, motion and release.
  - Hit-testing is first-party: Lip Gloss `Compositor.Hit(x, y)` over ID'd layers, plus `View.OnMouse`, which the official `clickable` example uses. Among Bubbles components, only `viewport` handles the mouse, and only the wheel.
- **Split layout and focus:**
  - Nothing off the shelf. The established pattern is a root model that composes child models: it routes input to the focused child and calls `Focus()`/`Blur()`, as in the `split-editors` example.
  - **Recommendation:** write our own split tree (split nodes with ratios, widget leaves) that computes pane rectangles, renders panes with Lip Gloss layers or Canvas, and uses those same rectangles for mouse hit-testing and dragging dividers.
- **Editable table:**
  - Bubbles `table` is a read-only row picker: it has no cell cursor, no editing and no mouse.
  - evertras/bubble-table (v0.24, MIT, v2-compatible) is the reputable third-party option, but it has no cell editing or mouse support either.
  - **Recommendation:** build our own grid on `lipgloss/table` (its `StyleFunc(row, col)` handles cell highlighting) with a `bubbles/textinput` overlaid on the cell being edited. Rough estimate: a few hundred lines plus tests, with most of the risk in width and scroll handling.
- **Owner approval needed only if we opt in later; none is recommended now:**
  - `github.com/lrstanley/bubblezone/v2` (its author now points Bubble Tea v2 users to its successor)
  - `github.com/lrstanley/bloom` (v0.0.0-alpha, 6 weeks old)
  - `github.com/evertras/bubble-table` (doesn't solve editing or the mouse)
