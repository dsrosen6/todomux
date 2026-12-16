# 05: Canvas layouts sync across terminals

Context: [README](../README.md). Decided by Danny on 2026-12-16: two terminals open on the same canvas should stay in step. Today the TUI ignores canvas events entirely (`../todomux-mvp-build/questions.md`, ticket 06: "Does the TUI react to canvas events? No").

**What to build:** When another process (or another canvas of this process) changes, renames or deletes a canvas, every open todomux showing it follows.
- `canvas.updated` for the open canvas: reload its layout (splits, ratios, which view each widget shows). Keep focus on the same widget when it still exists (match by position in the layout tree, or by view where unambiguous); otherwise the first widget. Keep each surviving widget's cursor where practical.
- Don't fight the user: a process must not reload because of its own saves (tag or compare what it last saved), and a resize drag in progress should not be interrupted by a reload.
- `canvas.updated` with a new name: footer tabs and the state file follow. `canvas.created`/`canvas.deleted`: footer tabs follow. If the open canvas is deleted elsewhere, open the one that takes its place (as a local delete does) and say so briefly in the footer.
- Zoom stays local to each process (it isn't saved).
- Cross-process changes already arrive through the `data_version` poller as events; check canvas events come through it.

**Blocked by:** None (can start immediately)

**Status:** in-progress

- [ ] Two TUIs on one database: a split, resize, close or view change in one appears in the other
- [ ] A process doesn't reload from its own saves and keeps its focus
- [ ] Renames, creates and deletes elsewhere update the footer tabs; deleting the open canvas elsewhere moves to another
- [ ] Tests drive two models on one service; `go vet ./...` and `go test -race ./...` pass
