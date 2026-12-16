# 15: Filters

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Views can filter (spec: View computation → Filters; [Filter and sort operators per column type](../../todomux-mvp/issues/05-filter-sort-operators.md)). A flat condition list with one AND/OR toggle, stored in a shape that can hold nested groups later without migrating saved views. Every operator per type: Text (Title included), Number, Checkbox (Done included), Date by day with fixed dates, Select and Multi-select by option label. Matching uses Unicode case folding with no trim; negative operators match empty values; a column missing from a source matches nothing, not even *is empty*. View settings gains a Filter editor (add, edit, remove conditions; AND/OR toggle). The empty state "No tasks match this view's filter" appears when a filter hides every task.

**Blocked by:** 09, 11

**Status:** ready-for-agent

- [ ] Exhaustive table-driven view-compute tests per type and operator, including empty values, missing columns and labels across collections
- [ ] The stored filter format round-trips through the Service, and a test documents that it accepts a nested group shape
- [ ] Model test: adding a condition in the editor updates the widget; golden snapshot of the filtered empty state
