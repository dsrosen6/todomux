# 14: Number view

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** The Number view type (spec: Number widgets). Count of matching tasks, or sum/avg/min/max over one Number column; optional title and prefix/suffix; empty results show `0` for count and sum and `–` for avg/min/max. Big 3-row block digits when the widget has room, otherwise plain bold; the `number_style` setting (`big`|`plain`, default `big`) is added to config with strict validation. The aggregate is computed in the service (`ViewResult`). View settings gains the Number section. Number widgets are read-only for tasks.

**Blocked by:** 09

**Status:** ready-for-agent

- [ ] Pure view-compute tests for each aggregate, including empty results and missing values
- [ ] Golden snapshots: big digits, plain, a tiny widget falling back to plain, prefix/suffix
- [ ] Config test for `number_style`
