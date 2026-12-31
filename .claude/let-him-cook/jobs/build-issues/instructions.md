This repo's docs also cover work done by hand. In this run, these points differ:

- **Leave the whole race run to the runner.** Don't run `go test -race` on every package or on all of `internal/tui`, which takes about 20 minutes. It isn't a skipped step. If your change starts a goroutine or shares state between two, run the tests that cover it with `-race` and `-run`.
- **`title` becomes the commit on `main`** and a line of the release notes. It follows "Commits" in `CLAUDE.md`: `type(scope): what changed`, with `!` for a breaking change, on one line of at most 240 characters, without an issue number. Check it before you answer: write it to a file outside the repo, then run `.githooks/commit-msg FILE title`.
- **Nobody looks at the screen during the run**, and the lab (`make lab-up`) and the installed todomux are out of reach. Cover what is visible with tests and goldens. Under `how_to_try`, say what to look at and do in `make demo`, mouse and keys included.
