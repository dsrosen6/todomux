# 05: Checklist editing

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Checklist widgets become fully usable (spec: Checklist widgets, Tasks): `a` adds a task below the cursor and starts editing its title; `space` toggles Done; `enter`/`e` edits the title (`enter` saves, `esc` cancels, `ctrl+w` deletes a word); a new task with an empty title is discarded; `d`/`delete` deletes after a y/n confirm; cursor movement with arrows, `j`/`k`, `home`/`end`, `pgup`/`pgdn` and scrolling; done tasks faint and struck through; mouse click selects a row and clicking `[ ]` toggles. Service: task update (patch) and delete.

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] Each key and mouse behaviour above has a model-level `Update` test
- [ ] Golden snapshot of a Checklist with open, done and cursor rows
- [ ] `todotest` covers task update (patch semantics: nil means unchanged) and delete, with sentinel errors for missing tasks
