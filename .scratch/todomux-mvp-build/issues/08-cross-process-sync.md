# 08: Cross-process sync

Spec: [todomux MVP](../../todomux-mvp/spec.md)

**What to build:** Writes from other processes appear live (spec: Events and live sync). `local` polls `PRAGMA data_version` about once a second and emits `Resync` when another connection or process wrote. A `todomux add` in another shell shows up in an open TUI.

**Blocked by:** 06

**Status:** ready-for-agent

- [ ] A `testing/synctest` test shows a write through a second Store/connection produces one `Resync` within a poll interval, and no spurious events when idle
- [ ] The poller stops when the service is closed or its ctx is cancelled (no goroutine leak)
