# 19: Help, hints and key remapping

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Discoverability and customisation (spec: Keymap). `?` opens a help overlay generated from the active keymap, filtered to the focused context; the one-line footer shows contextual hints (editing, prefix pending, per view type, empty canvas); every hint and empty-state key name comes from the active keymap. The config gains `keymap` (preset name, default `standard`) and `keys` (action → list of keys) with strict validation (unknown action → error naming it); overrides apply at startup.

**Blocked by:** 06

**Status:** ready-for-agent

- [ ] Golden snapshots: help overlay for Checklist, Table and canvas contexts; footer hints in each state
- [ ] A test shows that remapping an action changes both the binding and the help/hint text
- [ ] Config validation tests for `keymap` and `keys`
