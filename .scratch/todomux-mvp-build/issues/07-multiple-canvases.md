# 07: Multiple canvases

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Several named canvases (spec: Canvas and widgets): `ctrl+w c` creates; `ctrl+w n`/`p` switch; clicking a tab switches; `ctrl+w r` renames; the `ctrl+w s` picker switches and deletes with `d` (`Delete canvas "Main"? Views are kept. y/n`). At least one canvas always exists: deleting the last leaves a fresh empty `Main`. The last-used canvas is stored in the state file (XDG state path) and reopened at launch. `todomux --canvas <name>` (matched ignoring case) opens a specific canvas; an unknown name errors with the list of canvases.

**Blocked by:** 06

**Status:** ready-for-agent

- [ ] Model tests for create, switch, rename, picker delete and the last-canvas rule
- [ ] The state file records and restores the last-used canvas
- [ ] A CLI test for `--canvas` passes the chosen canvas to the injected TUI runner, and unknown names error
