# The service computes view results, not the TUI

A View's results (filtering, sorting, and the Number aggregate) are computed behind `todo.Service.QueryView`, and the TUI only renders what comes back. We chose this over having the TUI fetch raw tasks and compute views itself because server mode will put an HTTP client behind the same interface: if the logic lived in the TUI, every client would re-implement it and pull whole collections over the wire. Keeping it in the service also makes the core logic testable without a terminal.

## Consequences

- Don't move filtering, sorting, or aggregation into `internal/tui`, even when it looks like a quick win for one widget.
- One narrow exception: a Checklist's or Table's search (`/`, `internal/tui/search`) runs in the TUI, on the rows already loaded. It is never saved, it matches the text as displayed (dates and numbers as the client formats them), and it needs no request per keystroke in server mode. A view's filters stay in the service; don't widen the exception to them.
- Live updates re-run `QueryView` rather than patching results on the client (see [0002](0002-invalidation-events.md)).
