## Coding standards

Read `CODING_STANDARDS.md` before the first change in a session: the conventions the code is held to, and product behaviour not to change without the maintainer's say-so. Where a skill disagrees with `CODING_STANDARDS.md`, the standards win.

## Agent skills

### Issue tracker

Issues live in GitHub Issues on `dsrosen6/todomux` (via `gh`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Commits

- **Commit messages are one-line [Conventional Commits](https://www.conventionalcommits.org) with a scope** (`feat(table): …`), no body but the trailer lines, **and say what changed**, never the process that produced it: no ticket numbers, "polish round", "start ticket", "mark done", "review fixes" or "record answers". A reader who has never seen the issue tracker must learn something from every subject.
- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`; `!` for a breaking change (below). The scope names the area (`tui`, `table`, `checklist`, `sqlite`, `local`, `todo`, `cli`, `keymap`, `repo`, …).
- **`!` marks a breaking change**: someone who updates has to do something (update the server and its clients together, change a setting), or a command, config file or script that worked before stops working or gives a different result. The release notes list a commit under Breaking changes by its `!` alone, and nothing checks for a forgotten one.
- **Docs ride with the work.** `GLOSSARY.md`, ADR and `CODING_STANDARDS.md` updates go in the commit of the change they describe, never in a commit of their own.
- **`main` has no merge commits.** A branch lands by rebasing onto `main` and fast-forwarding (`git rebase main`, then `git merge --ff-only`), so each change is one conventional commit in a straight line. Once work goes through pull requests, they are squash-merged with the PR title as the conventional commit.
- `.githooks/commit-msg` enforces the subject format, the scope and the no-body rule.

### Git hooks

`.githooks/commit-msg` checks the Conventional Commits subject. `.githooks/post-merge` deletes branches (and their worktrees) right after they are merged into `main`; `prototype/*` branches and worktrees with uncommitted changes are kept. Enable it once per clone with `git config core.hooksPath .githooks`.
