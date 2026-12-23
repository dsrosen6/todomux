---
name: let-him-cook
description: Plan an unattended build of ready issues and start the runner that builds them, one fresh session an issue.
disable-model-invocation: true
argument-hint: "[issue numbers, and a model; default: every ready-for-agent issue]"
---

The maintainer is about to leave for hours. Plan a **cook** of the issues below and start it. This session only plans: `.claude/cook/cook` does the building, each issue in a fresh `claude -p` session, and ends in a session of its own that waits with the results (`.claude/cook/back.md`). Its header comment and `config.sh` say what it does and never does.

Issues: $ARGUMENTS (when empty, every open issue labelled `ready-for-agent`).

## Steps

1. **Read.** Read each issue in full, with its native blockers (`gh api repos/{owner}/{repo}/issues/<n>/dependencies/blocked_by`) and any order its body gives.

2. **Order.** The runner builds in the order it is given and skips an issue whose blocker is open and not earlier in the list, so the order is yours to get right:
   - A blocker goes before what it blocks. An open blocker that is itself ready joins the list, and you say that you added it.
   - Among issues free to go, those that need nothing from the maintainer go first, so a rejected one has less built on it.
   - Two issues that both raise `wire.APIVersion` or add a migration go next to each other, with a line in the later issue's place in the list saying so: the second must take the next number.

3. **Leave out** what an unattended session would build badly, and say why for each:
   - an issue without the `ready-for-agent` label, or with an open question in its body or comments;
   - an issue that turns on a new look or a feel, which is better built with the maintainer there (`CODING_STANDARDS.md` says what needs their say-so);
   - what doesn't fit: each issue costs a build and a run of the tests, about a quarter of an hour together, with one full race run of twenty minutes after the last, and the maintainer's usage limit ends the cook early. When the list is long, say where you would cut it.

4. **Dry run.** Run `.claude/cook/cook --dry-run <issues in order>` and fix the order until it would build every issue you mean it to.

5. **Show the plan** in one message: the order with a line an issue, what you left out and why, and the command. Add `--model <name>` when the maintainer named a model. Ask for the go-ahead once.

6. **Start it.** On the go-ahead, open a new Rex tab labelled `cook` in the repo's root, running an interactive shell, and send it the command (the `rex` skill has the commands). The runner must not run inside this session: it outlives it, and its last step takes the tab over. Read the tab once to see the first issue is building, tell the maintainer which tab the results will be waiting in, and stop. Don't watch the cook.
