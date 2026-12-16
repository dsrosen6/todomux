# 13: Multi-collection views and aligned columns

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Views that draw from several collections (spec: View computation → Alignment; Table widgets → Column menu in multi-collection views). Columns align when names match (ignoring case) and types match; Title/Done always align; a missing column shows blank and matches no condition; Checklists show a faint `· Collection` suffix; Tables show a virtual read-only Collection column after Title (hideable, movable; it's never shown for single-source views). In the `m` menu, add asks for a source collection or "All sources" (skipping sources that already have the same name and type; failing and naming the collection on a type clash). Rename and delete on an aligned column apply to every member, all-or-nothing, after a confirm naming the collections. An aligned column takes its position from its first listed member's column entry.

**Blocked by:** 09, 10

**Status:** ready-for-agent

- [ ] Pure view-compute tests for alignment, including same-name-different-type and missing columns
- [ ] `todotest`: all-or-nothing aligned rename (rejecting a name clash and naming the collection) and "All sources" add rules
- [ ] Golden snapshots: multi-source Checklist and Table
