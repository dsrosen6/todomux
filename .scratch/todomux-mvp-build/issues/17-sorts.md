# 17: Sorts

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Views can sort (spec: View computation → Sorts). Multiple keys, ascending or descending, each breaking ties for the previous; empty values and missing columns last in both directions; final tie-break by creation order. Text ignores case; Number numeric; Checkbox unchecked first; Date as text; Select by option position (label order across collections); Multi-select not sortable (rejected by the service, absent from editors). View settings gains a Sort editor; the Table `m` menu gains "sort ascending / descending" for the column under the cursor.

**Blocked by:** 09, 11

**Status:** ready-for-agent

- [ ] Table-driven view-compute tests for each type, multi-key ties, empty-last both directions and the creation-order fallback
- [ ] `todotest`: a Multi-select sort key is rejected with `ErrInvalid`
- [ ] Model tests for the sort editor and the `m` sort
