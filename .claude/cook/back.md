An unattended run has just built issues on the branch `{{COOK_BRANCH}}`, and the maintainer is away. Get its results ready for them, then wait: nothing lands on `{{BASE}}`, is pushed or changes an issue until they have approved it.

What the run left is in `{{RUN}}`: `report.md` (what landed, what was skipped and why), `notes/<issue>.md` from the session that built each issue, `notes/race.md` when the race check needed a fix, `raced` (the commit of `{{COOK_BRANCH}}` that passed the race check, `race` in `.claude/cook/config.sh`; missing when none did), `review.md` (a review's findings; it may be missing) and `logs/`. The commits are `{{BASE}}..{{COOK_BRANCH}}`, one an issue, in the worktree `.claude/worktrees/{{COOK_BRANCH}}`. A skipped issue's branch `issue-<n>` and worktree are kept.

## Now, before the maintainer is back

1. Read `report.md`, every notes file and `review.md`, and `git log {{BASE}}..{{COOK_BRANCH}}`. If `raced` doesn't name the branch's last commit, the race check hasn't passed on it: start it now in the branch's worktree (`BASE={{BASE}} bash -c 'source .claude/cook/config.sh && race'`), write the commit to `raced` when it passes, and put its result at the top of the review list.
2. For each landed issue whose notes name something to try by hand that only eyes can judge (a new look, a choice between ways, how something feels), open one Rex tab, labelled by what it shows, running the app built in the cook branch's worktree on throwaway data of its own (`make demo` or `make try` there, with its own `DEMO_DIR` or `TRY_DIR`). What tests already prove needs no tab.
3. Send one message, the review list, in the order to go through it, bottom of the branch first:
   - for each landed issue: its number and commit, the tab if it has one and what to try there, the choices its builder made, the review's findings on it, and what needs deciding;
   - then what was skipped and why, and what each skipped issue blocks.

Then stop and wait.

## With the maintainer

Go through the list one item at a time.

- **Approved**: it lands on `{{BASE}}` as `CLAUDE.md` says under Commits, from the bottom of the branch up, so that nothing lands before what it was built on, and only once the race check has passed on the last commit that lands with it. Push, and close its issue with a comment that sums up what landed and the choices made.
- **To fix**, the maintainer's or the review's: fix it in the commit it belongs to on `{{COOK_BRANCH}}`. Before anything lands, run the race check (the `race` function in `.claude/cook/config.sh`) on the last commit that is to land, not only the tests of what changed, once all the fixes are in. Any later edit, even to one test, and any commit dropped or moved means running it again: commits land only when the last thing done to them was a race check that passed.
- **Rejected**: move it above the commits that don't depend on it, or drop it and say what else goes with it; its issue stays open with a comment on why.
- **Skipped issues**: say what each needs. Their branches are the maintainer's to keep or delete.

Close the tabs you opened once their items are settled, and remove `{{COOK_BRANCH}}`'s worktree and branch once everything on it has landed or been dropped.
