# State of the Bubble Tea ecosystem (as of 2026-12-15)

Research for ticket `02-research-bubbletea-state`. Sources are the charmbracelet repos themselves (source at the latest tag, go.mod files, upgrade guides, GitHub releases) and the READMEs and go.mod files of the third-party repos. All facts checked on 2026-12-15.

## 1. Versions, module paths, Go requirements

| Library | Latest release | Module path | `go` directive |
|---|---|---|---|
| Bubble Tea | v2.3.0 (2026-12-09) | `charm.land/bubbletea/v2` | `go 1.26.0` |
| Lip Gloss | v2.1.1 (2026-11-15) | `charm.land/lipgloss/v2` | `go 1.26.0` |
| Bubbles | v2.2.2 (2026-11-20) | `charm.land/bubbles/v2` | `go 1.26.0` |

- Sources: [bubbletea releases](https://github.com/charmbracelet/bubbletea/releases), [lipgloss releases](https://github.com/charmbracelet/lipgloss/releases), [bubbles releases](https://github.com/charmbracelet/bubbles/releases), and each repo's `go.mod` on `main`.
- v2 is the current major version of all three. The import paths moved from `github.com/charmbracelet/...` to the vanity domain `charm.land/...` ([Bubble Tea UPGRADE_GUIDE_V2.md, "Import Paths"](https://github.com/charmbracelet/bubbletea/blob/main/UPGRADE_GUIDE_V2.md); [Lip Gloss UPGRADE_GUIDE_V2.md, "Module Path"](https://github.com/charmbracelet/lipgloss/blob/main/UPGRADE_GUIDE_V2.md)).
- Go 1.27.5, the toolchain this project targets, meets the 1.26 minimum.
- The main v2 changes that matter here ([Bubble Tea upgrade guide](https://github.com/charmbracelet/bubbletea/blob/main/UPGRADE_GUIDE_V2.md)):
  - `View()` returns a `tea.View` struct instead of a `string`. Terminal modes are fields on that struct (`AltScreen`, `MouseMode`, `ReportFocus`, `KeyboardEnhancements`, and others), replacing program options and commands.
  - `tea.KeyMsg` and `tea.MouseMsg` are now interfaces. Keys arrive as `KeyPressMsg` and `KeyReleaseMsg`.
  - Lip Gloss v2 has no Renderer. `Color` is a function, and adaptive colors moved to the `compat` package.
  - Bubble Tea v2.3.0 added images in views and WASM/browser support ([v2.3.0 release notes](https://github.com/charmbracelet/bubbletea/releases/tag/v2.3.0)). None of this matters for todomux.
- Indirect dependencies brought in by Bubble Tea v2 include `github.com/charmbracelet/ultraviolet`, which provides the cell and screen types; Bubble Tea's mouse types are aliases of its types (`bubbletea/mouse.go`).

## 2. Mouse support

Source: [`bubbletea/mouse.go`](https://github.com/charmbracelet/bubbletea/blob/main/mouse.go) and [`bubbletea/tea.go`](https://github.com/charmbracelet/bubbletea/blob/main/tea.go) (`View`, `MouseMode`).

- **Enabling it:** set `v.MouseMode` on the returned `tea.View`:
  - `MouseModeCellMotion` reports click, release and wheel events, plus motion only while a button is held (drag). The source describes it as "better supported than all motion mode".
  - `MouseModeAllMotion` adds motion with no button held (hover).
  - Both modes use SGR extended encoding and fall back to X10.
- **Message types:** each event kind has its own message type, `MouseClickMsg`, `MouseReleaseMsg`, `MouseMotionMsg` and `MouseWheelMsg`. All of them satisfy the `MouseMsg` interface.
  - Each carries `Mouse{X, Y, Button, Mod}`. Coordinates are 0-based terminal cells, so hit-testing works at the level of individual cells.
  - Buttons: Left, Middle, Right, WheelUp/Down/Left/Right, Backward, Forward, Button10 and Button11.
  - `Mod` holds the modifier keys (shift, alt, ctrl).
- **Drag:** there is no built-in drag event. The program has to track it: start on `MouseClickMsg`, follow `MouseMotionMsg` while the button is down, and finish on `MouseReleaseMsg`. The official [`examples/clickable`](https://github.com/charmbracelet/bubbletea/tree/main/examples/clickable) does exactly this to drag dialog windows around.
- **Wheel:** `MouseWheelMsg`. In Bubbles, `viewport` handles the wheel itself (`MouseWheelEnabled`, `MouseWheelDelta = 3`; [`bubbles/viewport/viewport.go`](https://github.com/charmbracelet/bubbles/blob/main/viewport/viewport.go)). It is the only Bubbles component that handles mouse messages: no other non-test file in Bubbles references `tea.Mouse*`. That means `table`, `list` and `textinput` have no click support.
- **Hit-testing, first-party options:**
  1. **Lip Gloss layers and the Compositor** ([`lipgloss/layer.go`](https://github.com/charmbracelet/lipgloss/blob/main/layer.go)):
     - `lipgloss.NewLayer(content).ID("x").X(..).Y(..).Z(..)` builds a layer, and `AddLayers` nests layers inside it.
     - `lipgloss.NewCompositor(root)` composites them, and `comp.Hit(x, y)` returns the ID and bounds of the top-most layer at that point that has an ID.
     - `comp.Render()` produces the string for the view.
  2. **`View.OnMouse`** (`tea.go`): an optional `func(tea.MouseMsg) tea.Cmd` attached to the view. It receives mouse events with access to the layout from the last render, without breaking the unidirectional data flow. The `clickable` example pairs it with `comp.Hit` and turns hits into a custom `LayerHitMsg{ID, Mouse}`. This is the officially demonstrated pattern.
  3. **Manual rectangles:** keep the rectangles computed during layout in the model and test them in `Update`. This is trivial when we compute the layout ourselves, as a tmux-style tree would.
- **Hit-testing, third-party options:**
  - **[bubblezone](https://github.com/lrstanley/bubblezone)** (`github.com/lrstanley/bubblezone/v2`, v2.0.1, MIT, about 930 stars, Go 1.26, supports Bubble Tea v2). It wraps regions with zero-width markers (`zone.Mark`), finds them again with `zone.Scan` at the root, and tests events with `InBounds`. Its README now warns that for Bubble Tea v2 its successor is **bloom**.
  - **[bloom](https://github.com/lrstanley/bloom)** ([bloomfx.dev](https://bloomfx.dev)) is a node-tree compositor with layout, hover, drag, focus and dialogs. It is MIT-licensed, but the repo was only created on 2026-11-01, has about 200 stars, and is at v0.0.0-alpha.18. It is too immature to depend on.

## 3. tmux-style split layouts and focus management

- None of the three Charm libraries has a split-pane, tiling or window-manager component (checked against the Bubbles package list and the Bubble Tea examples).
- The patterns that do exist:
  - **Composing child models.** The root model holds child models, sends key and mouse messages to the focused child, and joins their views. Official examples:
    - [`examples/split-editors`](https://github.com/charmbracelet/bubbletea/tree/main/examples/split-editors): several `textarea`s side by side, with a `focus` index and `Focus()`/`Blur()` on tab. Focused and blurred states get different border styles.
    - [`examples/composable-views`](https://github.com/charmbracelet/bubbletea/tree/main/examples/composable-views)
    - [`examples/views`](https://github.com/charmbracelet/bubbletea/tree/main/examples/views)
  - **Static layout:** `lipgloss.JoinHorizontal` and `JoinVertical` with explicit `Width` and `Height` per pane, recomputed on `tea.WindowSizeMsg`. This works for fixed splits.
  - **Absolute placement:** Lip Gloss layers or `lipgloss.Canvas` (`canvas.go`: `NewCanvas(w, h)`, `Compose(drawable)`, `Render()`) can place each pane at a computed rectangle. The Compositor then also handles hit-testing (section 2).
  - **Focus convention:** Bubbles components have `Focus()`, `Blur()` and `Focused()` methods (for example `table.Model`; [`bubbles/table/table.go`](https://github.com/charmbracelet/bubbles/blob/main/table/table.go)). The parent decides which child receives input and calls those methods. Bubble Tea's own `FocusMsg` and `BlurMsg` are about the *terminal window* gaining or losing focus (`ReportFocus`), not about panes.
- **Implication for todomux:** a tmux-like canvas means writing our own layout tree. Each internal node is a split (horizontal or vertical) with a ratio, and each leaf is a widget. The work:
  - Walk the tree to compute each leaf's rectangle on every `WindowSizeMsg` or tree change.
  - Render each leaf at its exact size.
  - Composite the leaves with layers, or with Join for a strict tree.
  - Resolve mouse hits from the stored rectangles. Dividers get their own IDs, so they can be dragged to change ratios.
  - Keep a focused-leaf pointer.

  This is well within plain Bubble Tea and Lip Gloss and needs no extra dependency.

## 4. Editable tables

- **Bubbles `table`** ([`bubbles/table/table.go`](https://github.com/charmbracelet/bubbles/blob/main/table/table.go)) is a read-only row picker:
  - `Row` is `[]string`, and there is a single *row* cursor (`MoveUp`, `MoveDown`, `SetCursor`). It has no column or cell cursor.
  - It has no editing API, no mouse handling and no per-cell styling hooks beyond the Header, Cell and Selected styles.
  - So it cannot do inline cell editing.
- **Lip Gloss `table`** (`charm.land/lipgloss/v2/table`) only renders: it has a `StyleFunc(row, col)` for per-cell styling but holds no state. It is a good base for a custom view, because the per-cell style can highlight the cursor cell and the cell being edited.
- **[evertras/bubble-table](https://github.com/evertras/bubble-table)** (v0.24.0 on 2026-11-26, MIT, about 575 stars, on Bubble Tea, Bubbles and Lip Gloss v2, Go 1.25):
  - It is the most established third-party table, with paging, filtering and fuzzy filtering, search, multi-column sorting, selectable rows, horizontal scrolling and styles.
  - Its README lists **no cell editing and no mouse support**, so it would not remove the custom work.
  - It also adds `github.com/charmbracelet/x/ansi` and `testify` to the dependency graph.
- **No reputable editable-table component exists** in Bubbles or among the well-known third-party packages.
- **Cost of building inline cell editing ourselves** (moderate, no new dependencies):
  1. Model: the data (rows × typed columns), a cursor `(row, col)`, a scroll offset, and an `editing` flag.
  2. Render with `lipgloss/table` or a hand-built grid from column widths, with `StyleFunc` highlighting the cursor cell and the cell being edited.
  3. To edit: on Enter or a double-click, create a `bubbles/textinput` with the cell value, sized to the column width, and render it in place of that cell. Route key messages to it. Enter or Tab commits (validate per column type), Esc cancels.
  4. Mouse: the hit-test maps `(x, y)` to `(row, col)` from the known header height, row height, column widths and scroll offset. Wheel scrolls. Click selects a cell, and a second click (or a double-click timed in the model) edits it.
  5. Edge cases: double-width runes and truncation (use `lipgloss.Width` and `ansi.Truncate`), column resize, adding and deleting rows, and keeping the cursor valid after data changes.

  A rough estimate is a few hundred lines plus tests. Most of the risk is in width handling and scrolling, not in editing itself.
- The Checklist and Number views need no table at all. A checklist can be a custom list (or a `bubbles/list`, though that has no mouse support either) with a click-to-toggle hit-test per row.

## Recommendation (supported by the above)

- **Stack:** Bubble Tea v2.3, Lip Gloss v2.1 and Bubbles v2.2 under the `charm.land/*/v2` paths. This is compatible with Go 1.27.5.
- **Mouse:**
  - Use `MouseModeCellMotion`, which covers click, release, drag and wheel.
  - Use `MouseModeAllMotion` only if hover effects become a requirement.
  - Hit-test with our own layout rectangles and/or the Lip Gloss `Compositor.Hit`, routed through `View.OnMouse`.
  - No bubblezone or bloom.
- **Layout and focus:** write our own split tree that renders panes with Lip Gloss layers or Canvas, and use the Focus/Blur convention on the widget models.
- **Table:** build our own editable grid on `lipgloss/table` and `bubbles/textinput`. Neither Bubbles `table` nor evertras/bubble-table supports cell editing or the mouse.
- **Third-party dependencies that would need the owner's approval if wanted later:**
  - `github.com/lrstanley/bubblezone/v2` (stable, but its author points v2 users to bloom)
  - `github.com/lrstanley/bloom` (alpha, not recommended)
  - `github.com/evertras/bubble-table` (not recommended: no editing, no mouse)
