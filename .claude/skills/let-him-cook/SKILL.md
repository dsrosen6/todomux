---
name: let-him-cook
description: Build every ready issue unattended on one branch, holding what needs the maintainer for the end.
disable-model-invocation: true
argument-hint: "[issue numbers; default: every ready-for-agent issue]"
---

The maintainer is away for hours. Build the issues below **unattended**: every choice is yours until the report, and everything that needs the maintainer goes on the **review list**.

Issues: $ARGUMENTS (when empty, every open issue labelled `ready-for-agent`).

## Unattended

- **Decide, then log.** Where you would ask, make the smallest reasonable choice and put it on the review list. An issue that can't go on without the maintainer is skipped, with everything it blocks.
- **The cook branch is where work lands.** `main`, the remote and the issues stay as they are until the maintainer is back. An issue that says to commit only once the maintainer has approved is committed to the cook branch and goes on the review list: approval is what lands it on `main`.
- **Demos and tests run on throwaway data**: their own `DEMO_DIR`, and a copy of the config without `server`, `token` and `db`. The real config, database and todomux service on this machine are in daily use.

## Steps

1. **Plan.** Read each issue in full, with its native blockers (`gh api repos/{owner}/{repo}/issues/<n>/dependencies/blocked_by`) and any order its body gives. An issue is ready when it is labelled `ready-for-agent` and each blocker is closed or already on the cook branch. Among ready issues, those that need nothing from the maintainer go first, so a rejected one has less built on it. Done when every issue has a place in the order or a reason to be skipped.

2. **Branch.** Create the cook branch, `let-him-cook-<date>`, from `main` in its own worktree under `.claude/worktrees/`. If an earlier one hasn't landed, start from that one and say so in the report.

3. **Build.** Build an issue that takes a handful of edits yourself, in its own worktree based on the cook branch. Give a sizeable one, or several that can be built side by side, to background subagents, each in such a worktree, at most 4 at once, and only together when they touch different code. Brief a subagent with the issue number, `CLAUDE.md`, `CODING_STANDARDS.md` and the Unattended rules above, to build test-first where it can, run `go vet ./...` and the tests of the packages it touched without `-race` (the full race run is step 4's), make one conventional commit, and report its choices and what the maintainer should try by hand.

4. **Land on the cook branch.** Rebase the finished branch, check it against the issue point by point, and have whoever built it fix what falls short. It lands by fast-forward once `go vet ./...` and one full race run, `go test -race -timeout 40m ./...` in the background (`internal/tui` alone can pass Go's 10-minute default), pass on the rebased commit. Don't repeat a race run on code that already passed one, and skip vet and the race run for a commit that changes only Markdown files, as `CODING_STANDARDS.md` says. Two issues that both raised `wire.APIVersion` or added a migration need new numbers, which git may not report as a conflict. Then remove its worktree and go back to step 3 for what is now ready. An issue that still fails after three attempts is skipped, its branch kept. Done when every issue has landed here or is skipped.

5. **Review.** Run the `mattpocock-skills:code-review` skill on the cook branch since `main`, with the issues built as its spec. Fold each fix into the commit it belongs to, and run the vet and race tests again on the result if any code changed.

6. **Report.** Open one Rex tab per item the maintainer must try, each built from the cook branch with its own demo data, labelled by what it shows. Then send one message: what was built, the review list in the order to go through it (tab, what to try, what to decide), the choices made, and what was skipped and why.

## When the maintainer is back

Work through the review list one item at a time. Land approved commits on `main` as `CLAUDE.md` says, from the bottom of the branch up, push, and close their issues with a summary. A rejected commit is fixed in place, or moved above those that don't depend on it.
