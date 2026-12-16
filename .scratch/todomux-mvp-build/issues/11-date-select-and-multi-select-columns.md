# 11: Date, Select and Multi-select columns

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** The remaining MVP column types (spec: Collections and columns, Storage). Date with an optional time (has-time off by default; turning it off cuts times, turning it on leaves dates date-only), entered as text and displayed with the `date_format` (`iso`/`us`/`eu`) and `time_format` (`24h`/`12h`) settings, which this ticket adds to config with strict validation. Select and Multi-select with ordered options in `columns.config` (labels unique ignoring case, non-empty); option pickers in the Table; option add, rename and reorder; deleting an option removes it from task values. Column types must stay extensible (sealed `Value` interface).

**Blocked by:** 10

**Status:** ready-for-agent

- [ ] `todotest`: value round-trip for Date (with and without time), Select and Multi-select; option rules; has-time toggling; option delete cascade
- [ ] Model tests for date entry (including invalid input) and the option pickers
- [ ] Config tests for `date_format`/`time_format` validation; golden snapshot showing each format
