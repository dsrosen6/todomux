# 03: Keymap engine and standard keymap

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** The input model every TUI ticket builds on (spec: Keymap). Named actions; bindings as data (key or key sequence → action in a context); keymaps as named sets of bindings; lookup through a context stack (text-editing → view type → widget → canvas → global); a pending-sequence buffer that the status line can display; count prefixes; the prefix waits indefinitely while other sequences time out after 1s. Ships the full `standard` keymap as data (spec lists every binding), and the override hook that a later ticket fills from the `keys` config. Pure Go, with no Bubble Tea rendering; it takes key strings and returns resolved actions.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Table-driven resolver tests: context stack + key sequence (with counts) → action, including prefix, timeouts and text-editing priority (`ctrl+w` deletes a word while editing)
- [ ] Static checks over `standard`: every binding names a defined action, no two bindings conflict within a context, no function keys, no keys needing the Kitty protocol
- [ ] Overrides: an action → keys override replaces the preset binding; an unknown action name returns a validation error
- [ ] The pending sequence is exposed for display
