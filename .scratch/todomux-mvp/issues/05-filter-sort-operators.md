# Filter and sort operators per column type

Type: grilling
Status: resolved

## Question

For each MVP column type (Text, Number, Checkbox, Date with optional time, Select, Multi-select), which filter operators exist, how does sorting behave (including empty values and dates with/without time), and how are relative dates (today, this week) expressed?

## Comments

- From [Storage model for custom columns](04-custom-column-storage.md): filters and sorts run in Go inside `local`, not in SQL, so any operator is free to implement. An empty value is an absent key; an unchecked Checkbox counts as empty. Dates are floating ISO strings, some with a time and some without. Select filters that span collections match by option label.

## Answer

**General rules**
- Text and option-label matching ignores case (Unicode case folding) and doesn't trim spaces.
- When a task has the column but no value, negative operators (*is not*, *does not contain*, `≠`, *is none of*, *has none of*) match it.
- A task from a source collection that doesn't have the column matches no condition on that column, not even *is empty* (unchanged from charting).

**Filter operators**

| Type | Operators |
|---|---|
| Text (Title included) | is, is not, contains, does not contain, is empty, is not empty |
| Number | `=`, `≠`, `<`, `≤`, `>`, `≥`, is empty, is not empty (compared as float64; no *between*, use two conditions with AND) |
| Checkbox (Done included) | is checked, is unchecked (unchecked = empty, so there's no *is empty*) |
| Date | is, is before, is after, is on or before, is on or after, is within, is empty, is not empty |
| Select | is any of, is none of, is empty, is not empty |
| Multi-select | has any of, has all of, has none of, is empty, is not empty |

Select and Multi-select operands are option labels, so one filter works across collections.

**Dates**
- The comparison value is always a date with no time. Comparisons work by day: `2026-12-15T14:30` *is* `2026-12-15`, and it isn't *before* it. Comparing by time comes later.
- The comparison value is either a fixed date or a **relative date**, saved as relative (e.g. `{"relative":"today","offset":0}`) and worked out from local wall-clock time each time the view is queried.
  - Single-day relatives (is / before / after / on-or-before / on-or-after): today, tomorrow, yesterday, N days ago, N days from now.
  - Ranges (only *is within*): this week, last week, next week, this month, last month, next month, past N days, next N days (both counted from today).
- Weeks start on the `week_start` setting (default Monday), which goes to [Config surface](07-config-surface.md).
- At local midnight the service emits one day-changed invalidation event through `Subscribe`. Widgets whose view uses a relative date re-query. This adds one event kind to [ADR 0002](../../../docs/adr/0002-invalidation-events.md), whose meaning stays the same: it says *what changed* and carries no data.

**Sorting** (ascending; descending reverses it)
- Text: ignoring case. Number: numeric order. Checkbox: unchecked first.
- Date: as text, so a date-only value comes before timed values on the same day.
- Select: by the option's position in the column's option list; across collections, ties fall back to label order.
- Multi-select: can't be sorted in the MVP.
- Empty values and missing columns go last in **both** directions.
- With several sort keys, each key breaks ties for the one before it. When all keys tie, tasks fall back to creation order (by ID).
