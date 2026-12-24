package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestReleaseNotes checks what scripts/release-notes.sh makes of the commits
// and the tag of a release. HASH stands for the hash of its last commit.
func TestReleaseNotes(t *testing.T) {
	const signature = "-----BEGIN PGP SIGNATURE-----\n\niQEzBAABCAAdFiEE\n=abcd\n-----END PGP SIGNATURE-----\n"
	const fix = "fix(cli): add says why"
	const fixNotes = "## Fixes\n\n- **cli:** add says why (HASH)\n\n"
	tests := []struct {
		name     string
		subjects []string
		tag      []string // the arguments of git tag, before the tag's name
		want     string
	}{
		{"a hash", []string{fix}, nil, fixNotes},
		{"a pull request", []string{"fix(cli): add says why (#12)"}, nil, "## Fixes\n\n- **cli:** add says why (#12)\n\n"},
		{"numbers that are no pull request", []string{"fix(cli): a #3 b (#4) c"}, nil, "## Fixes\n\n- **cli:** a \\#3 b (\\#4) c (HASH)\n\n"},
		{"a number beside the pull request", []string{"fix(cli): a #3 b_c @d (#12)"}, nil, "## Fixes\n\n- **cli:** a \\#3 b\\_c @<!-- -->d (#12)\n\n"},
		{
			"sections",
			[]string{"feat(tui): one (#1)", "docs(readme): two (#2)", "perf(tui): three (#3)", "feat(cli)!: four (#4)"},
			nil,
			"## Breaking changes\n\n- **cli:** four (#4)\n\n## Features\n\n- **tui:** one (#1)\n\n## Fixes\n\n- **tui:** three (#3)\n\n",
		},
		{"highlights", []string{fix}, []string{"-a", "-m", "Tasks have **colors**.\n\n- one\n- two (#5)"}, "## Highlights\n\nTasks have **colors**.\n\n- one\n- two (#5)\n\n" + fixNotes},
		{"a list first", []string{fix}, []string{"-a", "-m", "- one\n- two"}, "## Highlights\n\n- one\n- two\n\n" + fixNotes},
		{"a signature", []string{fix}, []string{"-a", "-m", "Signed.\n\n" + signature}, "## Highlights\n\nSigned.\n\n" + fixNotes},
		{"only a signature", []string{fix}, []string{"-a", "-m", signature}, fixNotes},
		{"an empty message", []string{fix}, []string{"-a", "-m", ""}, fixNotes},
	}
	script, err := filepath.Abs("scripts/release-notes.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			run := func(name string, args ...string) string {
				t.Helper()
				cmd := exec.Command(name, args...)
				cmd.Dir = dir
				// Nobody's own git settings, such as signing every tag.
				cmd.Env = []string{
					"PATH=" + os.Getenv("PATH"), "HOME=" + dir,
					"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
					"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com",
					"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com",
					"REPO_URL=https://example.com/r",
				}
				var stderr strings.Builder
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("%s %q: %v\n%s", name, args, err, stderr.String())
				}
				return string(out)
			}
			run("git", "init", "-q")
			run("git", "commit", "-q", "--allow-empty", "-m", "feat(cli): in the last release")
			run("git", "tag", "v0.1.0")
			for _, subject := range tt.subjects {
				run("git", "commit", "-q", "--allow-empty", "-m", subject)
			}
			run("git", append(append([]string{"tag"}, tt.tag...), "v0.2.0")...)

			hash := strings.TrimSpace(run("git", "log", "-1", "--format=%h"))
			want := strings.ReplaceAll(tt.want, "HASH", hash) +
				"**Full Changelog**: https://example.com/r/compare/v0.1.0...v0.2.0\n"
			if got := run("bash", script, "v0.2.0"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
