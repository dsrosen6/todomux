# Change events are invalidations, with Resync on overflow

`todo.Service.Subscribe` delivers events that say *what changed* (kind plus collection, task, view, or canvas IDs), never the new data. Every subscriber gets every event, and a widget re-runs `QueryView` when an event touches its view or one of its source collections. We chose this over pushing updated tasks because a pushed task can't tell a widget whether it now matches a filter, or how it changes a sum. The client would have to re-evaluate view logic that [0001](0001-service-computes-view-results.md) keeps in the service.

Each subscriber has a buffered channel. When one falls behind, its pending events collapse into a single `Resync` event ("re-query everything") instead of blocking writers or dropping changes silently. A slow widget costs one extra query, never a stale screen or a stuck write.

## Consequences

- Don't add task payloads to events to "save a query"; that splits view logic across the seam.
- Every client must handle `Resync`.
- Per-collection or per-view subscription scoping can be added later as an optimisation without changing event meaning.

Decided in [Go package layout and service interface](../../.scratch/todomux-mvp/issues/03-package-layout-service-interface.md).
