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
- `.githooks/commit-msg` enforces the subject format, the scope and the no-body rule.

### Pull requests

- **Every change lands on `main` through a pull request**, one for each issue, also in an unattended run. It is squash-merged, so each is one commit in a straight line, and one line of the release notes. Nothing is pushed to `main` directly.
- **The title becomes the commit's subject**, so it follows the rules for commit messages above. GitHub allows it 256 characters. GitHub adds the pull request's number, `(#N)`, to the subject when it merges: never type it in a title. `.github/workflows/pull-request-title.yml` checks the title with the `commit-msg` hook, as that hook doesn't run on GitHub's commit.
- **The tests run locally, before the pull request opens** and again before changed code is pushed to it, as `CODING_STANDARDS.md` says; GitHub doesn't run them. The description says what passed.
- The description has `Closes #N`, which closes the issue on the merge, and the choices made that the issue left open.
- **Only the maintainer merges, never an agent**, not even with every check passed.

### Git hooks

`.githooks/commit-msg` checks the Conventional Commits subject. `.githooks/post-merge` runs when `git pull` updates `main`, and deletes the branches whose pull requests were merged, with their worktrees. It asks `gh` which those are, and without it deletes nothing. `prototype/*` branches, branches with commits that were not in the pull request, and worktrees that are locked or have uncommitted changes are kept. Enable it once per clone with `git config core.hooksPath .githooks`.
