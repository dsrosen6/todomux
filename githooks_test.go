package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommitMsgHook checks what .githooks/commit-msg lets through as a commit
// message, and as the title of a pull request.
func TestCommitMsgHook(t *testing.T) {
	tests := []struct {
		text          string
		commit, title bool
	}{
		{"feat(table): columns can be pinned", true, true},
		{"fix(cli)!: add needs a title", true, true},
		{"fix(cli): \"a\" 'b' `touch ran` $(touch ran) ; touch ran", true, true},
		{"Fix table bug", false, false},
		{"feat: pinned columns", false, false},
		{"$(touch ran)", false, false},
		{"# fix(cli): add needs a title", false, false},
		{"fixup! feat(table): x", true, false},
		{"squash! feat(table): x", true, false},
		{"amend! feat(table): x", true, false},
		{"Merge x", true, false},
		{`Revert "x"`, true, false},
	}
	hook, err := filepath.Abs(".githooks/commit-msg")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "msg"), []byte(tt.text+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			check := func(want bool, args ...string) {
				t.Helper()
				cmd := exec.Command(hook, args...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if (err == nil) != want {
					t.Errorf("commit-msg %q: passes = %t, want %t\n%s", args, err == nil, want, out)
				}
				if err != nil && !strings.Contains(string(out), "want:  <type>(<scope>)") {
					t.Errorf("commit-msg %q doesn't say what it wants:\n%s", args, out)
				}
			}
			check(tt.commit, "msg")
			check(tt.title, "msg", "title")
			if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
				t.Error("the hook ran a command from the text")
			}
		})
	}
}

// TestPostMergeHook checks which branches .githooks/post-merge deletes once
// git pull has brought a squash merge to main. A gh of the test's own stands
// in for GitHub: the file pr-<branch> has what it says of a branch.
func TestPostMergeHook(t *testing.T) {
	hooks, err := filepath.Abs(".githooks")
	if err != nil {
		t.Fatal(err)
	}
	const merged = "echo \"12 $sha $sha\" >\"$prs/pr-$b\"\n"
	const worktree = "git worktree add -q ../wt \"$b\"\n"
	tests := []struct {
		name   string
		branch string
		setup  string // run on main, with b, sha and prs set
		kept   bool
		says   string
	}{
		{"merged", "topic", merged, false, "deleted branch topic"},
		{"merged, with a worktree", "topic", merged + worktree, false, "removed worktree"},
		{"behind its pull request", "topic", "echo \"12 0000 $sha 0000\" >\"$prs/pr-$b\"\n", false, "deleted branch topic"},
		{"merged twice under one name", "topic", "printf '13 0000 0000\\n12 %s %s\\n' $sha $sha >\"$prs/pr-$b\"\n", false, "deleted branch topic"},
		{"not merged", "topic", worktree, true, ""},
		{"no commits yet", "topic", "git branch -f \"$b\" main\necho '12 0000 0000' >\"$prs/pr-$b\"\n", true, ""},
		{"more commits", "topic", merged + worktree + "git -C ../wt commit -q --allow-empty -m 'fix(cli): more'\n", true, "commits that were not in #12"},
		{"uncommitted changes", "topic", merged + worktree + "echo x >../wt/new\n", true, "uncommitted changes"},
		{"locked worktree", "topic", merged + worktree + "git worktree lock ../wt\n", true, "locked or in use"},
		{"prototype", "prototype/x", "mkdir \"$prs/pr-prototype\"\n" + merged, true, ""},
		{"gh fails", "topic", merged + "touch \"$prs/offline\"\n", true, "gh can't list the pull requests"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			sh := func(script string) string {
				t.Helper()
				cmd := exec.Command("sh", "-euc", script)
				cmd.Dir = dir
				cmd.Env = []string{
					"PATH=" + filepath.Join(dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + dir,
					"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
					"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com",
					"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com",
					"b=" + tt.branch, "prs=" + filepath.Join(dir, "prs"), "hooks=" + hooks,
				}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v\n%s\n%s", err, script, out)
				}
				return string(out)
			}
			sh(`mkdir bin prs
cat >bin/gh <<'GH'
#!/bin/sh
[ ! -e "$prs/offline" ] || exit 1
while [ "$1" != --head ]; do shift; done
[ ! -f "$prs/pr-$2" ] || cat "$prs/pr-$2"
GH
chmod +x bin/gh
git init -q -b main origin
git -C origin commit -q --allow-empty -m first
git clone -q origin repo
git -C origin commit -q --allow-empty -m 'squashed (#12)'
cd repo
git config pull.rebase true
git switch -q -c "$b"
git commit -q --allow-empty -m work
git switch -q main
git config core.hooksPath "$hooks"`)
			sh("cd repo\nsha=$(git rev-parse \"$b\")\n" + tt.setup)
			out := sh("cd repo && git pull -q")

			if got := sh("git -C repo log -1 --format=%s"); got != "squashed (#12)\n" {
				t.Errorf("main is at %q after the pull", got)
			}
			if kept := sh(`git -C repo branch --list "$b"`) != ""; kept != tt.kept {
				t.Errorf("branch kept = %t, want %t\n%s", kept, tt.kept, out)
			}
			if strings.Contains(tt.setup, worktree) {
				if _, err := os.Stat(filepath.Join(dir, "wt")); (err == nil) != tt.kept {
					t.Errorf("worktree kept = %t, want %t\n%s", err == nil, tt.kept, out)
				}
			}
			if !strings.Contains(out, tt.says) || tt.says == "" && strings.Contains(out, "post-merge:") {
				t.Errorf("the hook says %q, want %q in it", out, tt.says)
			}
		})
	}
}
