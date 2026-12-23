# shellcheck shell=bash disable=SC2034,SC2016
# What `cook` needs to know about this repo. Bash sources it, in the main
# checkout, each time a cook starts. /cook:setup wrote it; edit it freely.

# Work lands on a `<prefix><date>` branch made from the base; an earlier one
# that hasn't landed on the base yet is carried on with.
BASE=main
COOK_PREFIX=let-him-cook-

# Only issues with this label are built. Empty builds any open issue.
READY_LABEL=ready-for-agent

# Limits of one session: its cost as Claude Code counts it, and its time.
BUDGET_USD=40
TIMEOUT=4h
# The longest either check below may take.
GATE_TIMEOUT=90m
# How often the session that built an issue is asked to fix a failed check.
RETRIES=2
# The model of every session, or empty for the default; `cook --model` goes
# over it.
MODEL=
# 1 to end with a review of what landed, written to review.md.
REVIEW=1
# 1 to end by starting a session that gets the results ready and waits for
# the maintainer, when started from a terminal.
BACK=1

# Commands no session may run, as an extended regular expression matched
# against each shell command's text. Every cook refuses `git push` and any
# `gh` command that writes without being told; this adds what would replace,
# change or restart the maintainer's real todomux service, which runs on this
# machine (CODING_STANDARDS.md, "The machine todomux is developed on").
GUARD='go[[:space:]]+install|go/bin/todomux|todomux[[:space:]]+(update|serve[[:space:]]+(install|restart|uninstall))|systemctl'

# The check a commit must pass to land on the cook branch: the fast one. It
# runs in the issue's worktree, in a shell of its own that has COOK_BRANCH and
# BASE and nothing else from this file. GATE_DOES says what it runs, in a few
# words, to the sessions.
#
# The tests run without -race, which takes internal/tui about ten times as
# long. A commit of Markdown only skips both, but for the tests that read
# docs/keys.md.
GATE_DOES='`go vet ./...` and every test, without `-race`'
gate() {
	local changed
	changed=$(git diff --name-only "$COOK_BRANCH...HEAD")
	if ! grep -qv '\.md$' <<<"$changed"; then
		if grep -qx 'docs/keys.md' <<<"$changed"; then
			go test ./internal/tui ./internal/cli -run TestKeysPage
		fi
		return
	fi
	go vet ./... && go test ./...
}

# The check the cook branch must pass before any of it lands on the base: the
# slow, whole one, run once in the cook branch's worktree after the last
# issue, in a shell of its own as above. FINAL_DOES says what it runs.
#
# It is what CODING_STANDARDS.md asks of a commit before it lands on main. The
# 40 minutes are for internal/tui, which can pass Go's default limit of 10. A
# branch of Markdown only skips it, as above.
FINAL_DOES='`go vet ./...` and every test with `-race`'
final() {
	local changed
	changed=$(git diff --name-only "$BASE...HEAD")
	if ! grep -qv '\.md$' <<<"$changed"; then
		if grep -qx 'docs/keys.md' <<<"$changed"; then
			go test ./internal/tui ./internal/cli -run TestKeysPage
		fi
		return
	fi
	go vet ./... && go test -race -timeout 40m ./...
}

# The issue tracker, which is GitHub through `gh`. How a session reads issue
# <id> with its comments, and how the planning session lists the issues that
# are ready, both in words:
READ_ISSUE='run `gh issue view <id> --json title,body,comments`'
LIST_READY='run `gh issue list --state open --label ready-for-agent --json number,title`'
