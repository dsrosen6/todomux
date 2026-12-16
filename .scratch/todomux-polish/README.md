# todomux polish round 1

Follows the MVP build. Decided with Danny on 2026-12-16 in conversation, from a throwaway prototype on branch `prototype/rounded-chrome` (deleted 2026-12-16, last commit 95bdfdb) (run: `go run ./prototype/chrome 2` from that branch; never merge it).

Decisions:
- todomux is not meant to look like tmux. Looking good comes first. The green tmux-style title and status bars go.
- Every pane gets a rounded border by default (an option to turn borders off can come later with customisation).
- First launch must not make the user think "this checklist IS the collection". A view is visibly a way of showing a collection.
- A collection gets its own settings page: name and columns.

Tickets are in `issues/`. Judgment calls go in `../todomux-mvp-build/questions.md` under "Polish round 1". Conventions from the MVP build are in `../todomux-mvp-build/notes.md`.
