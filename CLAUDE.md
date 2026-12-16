## Agent skills

### Issue tracker

Issues live as local markdown files under `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Git hooks

`.githooks/post-merge` deletes branches (and their worktrees) right after they are merged into `main`; `prototype/*` branches and worktrees with uncommitted changes are kept. Enable it once per clone with `git config core.hooksPath .githooks`.
