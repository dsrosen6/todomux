## Agent skills

### Issue tracker

Issues live as local markdown files under `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Commits

- **Commit messages are one-line [Conventional Commits](https://www.conventionalcommits.org) with a scope** (`feat(table): …`), no body but the trailer lines, **and say what changed**, never the process that produced it: no ticket numbers, "polish round", "start ticket", "mark done", "review fixes" or "record answers". A reader who has never seen `.scratch/` must learn something from every subject.
- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`; `!` for a breaking change. The scope names the area (`tui`, `table`, `checklist`, `sqlite`, `local`, `todo`, `cli`, `keymap`, `repo`, …).
- **Bookkeeping rides with the work.** Ticket status lines, `questions.md` and `notes.md` updates go in the commit of the change they describe, never in a commit of their own.
- Merge commits say what the merged branch changed (`Merge: one collection per view`), not which ticket it was.
- `.githooks/commit-msg` enforces the subject format, the scope and the no-body rule.

### Git hooks

`.githooks/commit-msg` checks the Conventional Commits subject. `.githooks/post-merge` deletes branches (and their worktrees) right after they are merged into `main`; `prototype/*` branches and worktrees with uncommitted changes are kept. Enable it once per clone with `git config core.hooksPath .githooks`.
