# 18: Manager overlay and collection lifecycle

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Users can find and tidy everything (spec: Collections and columns, Views; [Collection and view management in the TUI](../../todomux-mvp/issues/15-collection-view-management.md)). `ctrl+w m` opens the manager with Views and Collections sections: `r` rename, `d` delete, `enter` assigns a view to the focused widget; view rows show type, sources and usage count (`unused` when none). Collection rename (unique ignoring case; doesn't rename views). `DeleteCollection` in one transaction: deletes tasks and columns, removes the collection from multi-source views, deletes views whose only source it was, empties widgets showing those views on every canvas, emitting events. The confirm lists the consequences with counts; a collection with tasks needs its name typed to confirm, while an empty one gets y/n. Any column removal (column delete, or collection delete) removes the filter conditions, sorts and column entries that reference it in the same transaction (for aligned columns, only when the last member is gone).

**Blocked by:** 13, 15, 17

**Status:** ready-for-agent

- [ ] `todotest`: the full `DeleteCollection` cascade; column-reference cleanup after column delete and after collection delete; collection rename rules
- [ ] Model tests: manager navigation, rename, assign, delete confirms (typed-name confirm for a collection with tasks)
- [ ] Golden snapshot of the manager
