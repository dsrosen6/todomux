# 16: Relative dates and midnight refresh

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Date filters stay correct over time (spec: View computation → Filters, Events). Relative operands stored as relative (e.g. `{"relative":"today","offset":0}`): today, tomorrow, yesterday, N days ago/from now for single-day operators; this/last/next week or month and past/next N days for *is within*. Worked out at query time from local wall-clock time and `QueryOptions.WeekStart`. The `week_start` setting (`monday`|`sunday`, default `monday`) is added to config and sent with each `QueryView`. `local` emits a day-changed event at local midnight; widgets whose view uses a relative date re-query. The filter editor supports relative operands.

**Blocked by:** 15

**Status:** ready-for-agent

- [ ] View-compute tests with a fixed `now` for every relative form and both week starts, including month and year boundaries
- [ ] A `testing/synctest` test of the midnight event
- [ ] Config test for `week_start`; model test showing a relative filter re-queries on the day-changed event
