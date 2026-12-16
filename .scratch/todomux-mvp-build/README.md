# todomux MVP build

Implementation tickets for the [todomux MVP spec](../todomux-mvp/spec.md). One file per ticket in `issues/`, numbered in dependency order. Each ticket's `**Status:**` line is `ready-for-agent`, `in-progress` or `done`.

- Judgment calls and open questions: [questions.md](questions.md)
- Run: Claude coordinates; each ticket runs in its own git worktree branch, merged into local `main` one at a time after `go test -race ./...` and `go vet` pass. At most 4 agents at once.
