Review what an unattended run built, and change nothing: you write one file of findings.

You are on the branch `{{COOK_BRANCH}}`. The commits `{{BASE}}..HEAD` each build one GitHub issue; this run built issues {{ISSUES}}, and the others were reviewed before.

1. Read `CLAUDE.md` and `CODING_STANDARDS.md`.
2. For each issue of this run, read it (`gh issue view <n> --json title,body,comments`), the notes its builder left in the `notes/` folder beside the findings file, and its commit (`git log {{BASE}}..HEAD` names the issue's subject; `git show <commit>`).
3. Review each commit two ways: against the issue, point by point (what is missing, what is there that wasn't asked for), and against `CODING_STANDARDS.md` (a rule broken, a rule the change should have updated, a test the standards call for that isn't there).

Write `{{FINDINGS}}`: for each issue its number and commit, then its findings, most serious first, each with the file and line, what is wrong and what would put it right; or "Nothing found." Leave out praise and summaries. Edit no other file, make no commit, run no `gh` command that writes, and no `git push`.
