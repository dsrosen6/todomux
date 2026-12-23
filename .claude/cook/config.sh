# What `cook` needs to know about this repo. It is sourced by bash.

# Work lands on a `let-him-cook-<date>` branch made from main; an earlier one
# that hasn't landed on main yet is carried on with.
BASE=main
COOK_PREFIX=let-him-cook-

# Only issues with this label are built.
READY_LABEL=ready-for-agent

# Limits of one session: its cost as Claude Code counts it, and its time.
BUDGET_USD=40
TIMEOUT=4h
# How often the session that built an issue is asked to fix a failed check.
RETRIES=2
# The model of every session, or empty for the default; `cook --model` goes
# over it.
MODEL=
# 1 to end with a review of what landed, written to review.md.
REVIEW=1
# 1 to end by starting a session that gets the results ready and waits for
# the maintainer (back.md), when started from a terminal.
BACK=1

# Commands no session may run, as an extended regular expression matched
# against each shell command's text. This machine runs the maintainer's real
# todomux service (CODING_STANDARDS.md, "The machine todomux is developed
# on"), and a cook changes neither the remote nor the issues.
GUARD='go[[:space:]]+install|go/bin/todomux|todomux[[:space:]]+(update|serve[[:space:]]+(install|restart|uninstall))|systemctl|git[[:space:]]+push|gh[[:space:]]+(issue|pr|release|label)[[:space:]]+(close|reopen|edit|comment|create|delete|lock|transfer|merge)'

# The check a commit must pass to land on the cook branch, run in the issue's
# worktree with COOK_BRANCH set: vet and the tests without -race, which take
# a couple of minutes where the race run takes twenty. A commit of Markdown
# only skips both, but for the tests that read docs/keys.md.
GATE_TIMEOUT=90m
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

# The check the cook branch must pass before any of it lands on the base, run
# once in its worktree with BASE set, after the last issue: CODING_STANDARDS.md's
# vet and full race run, which internal/tui alone can take past Go's default
# limit with. A branch of Markdown only skips it, as above.
race() {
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
