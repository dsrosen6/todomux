# 12: Table overflow and column layout

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Wide tables work on narrow screens (spec: Table widgets). Horizontal scrolling one column at a time following the cursor, with `‹N`/`+N›` header markers; Done then Title pinned on the left (Title truncated first when even those don't fit); automatic widths measured over the whole result (Checkbox 3, Date 10/16, Number ≤12, Select ≤16, Text/Multi-select ≤30 with `…`, Title the rest, at least 20). The View gains ordered column entries (column ID + `hidden`, `Width` reserved): unlisted columns go at the end, visible; hidden columns still filter and sort; Title can't be hidden or moved; Done can be hidden (then `space` does nothing) and stays first when shown. The `m` menu gains move left, move right and hide (greyed out where not allowed); View settings gains a Columns section (show/hide, reorder; the only way to unhide).

**Blocked by:** 09, 10

**Status:** ready-for-agent

- [ ] View-compute tests: widths over the full result, ordering from entries, hidden-column rules
- [ ] Model tests: horizontal scroll follows the cursor, pinning, move/hide via `m`, unhide via the Columns section
- [ ] Golden snapshots of a narrow table showing scroll markers
