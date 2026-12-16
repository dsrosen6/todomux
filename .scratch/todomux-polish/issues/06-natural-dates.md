# 06: Natural-language dates in cells (in-house)

Context: [README](../README.md). Decided by Danny on 2026-12-16: small in-house additions only, no library. A library (`olebedev/when`, `markusmobius/go-dateparser`) may come later if this proves too limited.

**What to build:** Typing a date into a Date cell (Table edit, Table draft, CLI if it ever takes dates) accepts words as well as the current formats, resolved against the service's clock at the moment of entry and stored as a fixed date.
- Everything `todo.ParseRelative` already reads that names a single day: `today`, `tomorrow`, `yesterday`, `N days ago`, `N days from now`.
- New: `in N days` / `in N weeks`; weekday names and short forms (`fri`, `friday`) meaning the next such day (today counts if it is that day? choose and record); `next fri`; `this fri`; `next week` / `next month` as a cell value meaning the start of that period (choose and record); month-day forms `dec 20`, `20 dec`, `december 20` (next occurrence, this year if still ahead) with an optional year.
- An optional time after any of these, in the formats cells already take (`14:30`, `2pm`, `2:30pm`), only for columns with a time of day; a time on a date-only column stays an error.
- Case and extra spaces ignored. Anything unrecognised gives the existing error, with examples of what works.
- While editing a Date cell, show a faint preview of the resolved date (in the configured date format) beside the text, so the user sees what `fri` means before saving.
- Filters keep storing relative operands as relative; this ticket is about cell values only. Share parsing code with `ParseRelative` where it fits rather than duplicating it.

**Blocked by:** None (can start immediately)

**Status:** in-progress

- [ ] Each form above parses to the right date relative to an injected clock (table-driven tests, including month/year rollover and weekday edge cases)
- [ ] Table date cells accept them, with a live preview while editing
- [ ] Times work on timed columns only
- [ ] `go vet ./...` and `go test -race ./...` pass
