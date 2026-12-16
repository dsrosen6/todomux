# Keymap design

Type: grilling
Status: resolved

## Question

What are the MVP's standard (non-vim) bindings for canvas, widget, and in-view actions, and how is the keymap modelled so vim motions can later be a first-class alternative rather than a bolt-on (modes, remapping, discoverability/help)?

## Answer

### Model

- **Actions**: every user-facing operation is a named action (`canvas.split-right`, `widget.focus-left`, `task.toggle-done`, `cell.edit`, ...). Keys, mouse clicks, the help overlay and any later command palette refer to actions by name; keys never call code directly.
- **Bindings are data**: a keymap is a named set of bindings (key or key sequence → action, per context). The MVP ships the `standard` keymap; vim is a later preset of the same shape.
- **Layered contexts**: bindings are looked up through a context stack, most specific first: text-editing → view type (Checklist/Table/Number) → widget → canvas → global. First context with a binding wins. Vim modes (normal/insert/visual) later become contexts a keymap pushes and pops; nothing is special-cased.
- **Sequences and counts in the engine from day one**: a pending-sequence buffer with a "pending keys" indicator in the status line, plus count prefixes (`5j`). The standard keymap only uses prefix+key. The prefix waits indefinitely (tmux-style); other sequences (vim, later) time out after 1s, with a configurable timeout arriving alongside the vim keymap.
- **Remapping in the MVP** via config: `keymap: standard` selects the preset; a `keys` section maps action → list of keys to override it. No in-TUI binding editor.
- **Discoverability**: `?` opens a help overlay generated from the active keymap and filtered to the focused context; a one-line footer shows contextual hints (`bubbles/help` style).
- **Legacy-terminal rule**: every default binding must work without the Kitty keyboard protocol and inside tmux (no `shift+enter`, no `ctrl+i`≠`tab`, no `ctrl+m`≠`enter`). Users may remap to enhanced keys.

### Standard keymap

**Canvas (prefix `ctrl+w`, then):** `|` split right · `-` split below (a new split prompts to pick or create a view) · arrows focus in that direction · shift+arrows resize · `x` close widget (confirm) · `z` zoom toggle · `c` new canvas · `n`/`p` next/previous canvas · `s` canvas picker · `r` rename canvas. In a text field, `ctrl+w` is delete-word (text-editing context wins); `esc` first.

**Global:** `tab`/`shift+tab` cycle widget focus · `?` help · `q` / `ctrl+c` quit immediately, no confirm (everything is saved as it happens) · `esc` cancels an edit, closes an overlay or clears pending keys, and never quits.

**Moving through rows (Checklist, Table):** arrows, `j`/`k` aliases, `home`/`end`, `pgup`/`pgdn`. Table also uses left/right to move between cells.

**Checklist:** `space` toggle Done · `enter`/`e` edit Title · `a` add a task below the cursor and start editing it · `delete`/`d` delete the task (confirm). While editing: `enter` commits, `esc` cancels.

**Table:** `enter`/`e` edit the cell (Select/Multi-select open an option picker; Date opens a text field) · `space` toggle a Checkbox cell (Done included) · `a` add a task · `delete`/`d` delete the task (confirm) · `m` column menu (add/rename/delete a column, set its sort). While editing: `enter` commits, `tab` commits and moves right, `esc` cancels.

**Every view type:** `v` opens the focused widget's View settings overlay (name, sources, filters, sorts, Number's aggregate). "Duplicate view" lives inside that overlay. For Number, `v` is the only key besides the global ones.

### Scope

- **Task deletion is in the MVP** (Checklist and Table). This adds to the editing scope settled while charting.
- **Undo is out of scope**: destructive actions use y/n confirms instead. Named actions plus service change events are where undo plugs in later.
- **Command palette is out of scope**: it plugs in later as a fuzzy search over named actions.
- Glossary: added **Action**, **Binding** and **Keymap**.

## Comments

- Amended by [Prototype: canvas and widgets](09-prototype-canvas-widgets.md): (1) no function keys (F1–F12) in default bindings, because macOS takes them first; (2) `ctrl+w |` / `ctrl+w -` create an empty widget with an inline view list instead of prompting before the split.
- Amended by [Collection and view management in the TUI](15-collection-view-management.md): `ctrl+w m` opens the manager overlay (views and collections: `r` rename, `d` delete, `enter` assign); the `ctrl+w s` canvas picker gains `d` delete canvas (confirm); View settings (`v`) gains "Delete view…".
