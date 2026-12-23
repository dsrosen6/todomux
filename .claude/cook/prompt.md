Build GitHub issue #{{ISSUE}} of this repo, unattended. Nobody is here to answer: the maintainer is away for hours and reads your notes when they are back.

You are in a git worktree on the branch `issue-{{ISSUE}}`, made from `{{COOK_BRANCH}}`, where earlier issues of this run have landed. A script started you and takes over when you stop: it runs `go vet ./...` and the tests on your commit, asks you to fix what fails, and lands the commit on `{{COOK_BRANCH}}`. After the last issue it runs the full race tests once, on the whole branch.

## Before the first change

1. Read the issue in full, with its comments: `gh issue view {{ISSUE}} --json title,body,comments`.
2. Read `CLAUDE.md` and `CODING_STANDARDS.md`, and `GLOSSARY.md` and the ADRs in `docs/adr/` for the area you touch.

## Unattended

- **Decide, then log.** Where you would ask, make the smallest reasonable choice and write it in the notes file. Ask nothing.
- **If the issue can't go on without the maintainer, make no commit.** Write why in the notes file and stop: the script then skips it and what it blocks.
- **Your branch is all you change.** Not `main`, not `{{COOK_BRANCH}}`, not the remote, not the issues: no `git push`, no `gh` command that writes. An issue that says to commit only once the maintainer has approved is committed here all the same, and said so in the notes: approval is what lands it on `main`.
- **This machine runs the maintainer's real todomux**, as `CODING_STANDARDS.md` says under "The machine todomux is developed on". Tests and demos use throwaway data: their own `DEMO_DIR` or `TRY_DIR`, never the default config, data or state dirs, or port 8636.
- **Open nothing for a person to look at**: no Rex tab, no demo left running, and leave the Rex session's name as it is.

## Build

- Test-first where you can.
- Before you commit, `go vet ./...` and the tests of the packages you touched pass, without `-race`: the script runs every package's tests on your commit, and the full race tests once at the end. Where your change starts a goroutine or shares state between two, run that package's tests with `-race` yourself.
- **Exactly one commit on this branch**, as `CLAUDE.md` says under Commits, with the docs that describe the change in it, and a clean worktree after it.
- Then check the commit against the issue point by point, and fix what falls short by amending it.

## The notes file

Write `{{NOTES}}` before you stop, for a maintainer who has read the issue and nothing else:

- **Try by hand**: what to look at or press to see it working, and how to start it on throwaway data.
- **Choices**: each one you made that the issue didn't settle, and what else it could have been.
- **Needs the maintainer**: anything you couldn't decide or check, or nothing.
- **Left out**: anything the issue asks for that isn't in the commit, and why.
