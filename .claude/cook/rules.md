# Cook rules

What the sessions of a cook must know about this repo, beyond what `CLAUDE.md` and the docs it points to already say. Each session reads one or two headings and nothing else of this file. A heading with nothing under it can be deleted: the repo then adds nothing there.

## Planning

- **Ordering**: two issues that both raise `wire.APIVersion` or add a migration go next to each other, with a line in the later issue's place in the plan saying so: the second must take the next number.
- **Cost**: an issue takes from five to forty minutes to build and check, most about a quarter of an hour. The final check adds about twenty-five minutes, once.
- **Not unattended**: what `CODING_STANDARDS.md` says needs the maintainer's say-so, unless the issue records it.

## Building

- **Testing**: before you commit, run `go vet ./...` and the tests of the packages you touched, without `-race`. Where your change starts a goroutine or shares state between two, run that package's tests with `-race` too, with `-timeout 40m` for `internal/tui`. Don't run every package with `-race`: the final check does.
- **Trials**: `make demo` and `make try` get a `DEMO_DIR` or `TRY_DIR` of their own under `/tmp`, not the default one, which someone may be using.
- **The guard also refuses the lab's service commands**: it matches a command's text, so `make lab-sh CMD='todomux serve install …'` is refused although it is harmless. Where a change needs that trial, put the commands under **Needs the maintainer** in the notes.

## Showing results

- **One Rex tab an item**, labelled by what it shows, running the app built in the cook branch's worktree on data of its own. From the main checkout:

  ```sh
  rex window new <label> --focus=false -c "$PWD/.claude/worktrees/<cook branch>" -- zsh -ic 'make demo DEMO_DIR=/tmp/todomux-<label>; exec zsh'
  ```

  `make demo` opens on the demo data; `make try TRY_DIR=/tmp/todomux-<label>` opens on an empty database, for a first launch.
- Tell the maintainer the tab's label, not its number.
- **Never type into or restart a tab the maintainer may be using**: a restart wipes its data. Show a new build in a new tab, and say which old one it replaces.
- Close each tab you opened once its item is settled, by its id (`rex window close <id>`; `rex window list` has the ids). Leave the others.

## Landing

- **Onto `main`**: in the main checkout, `git merge --ff-only <commit>`, the last approved commit from the bottom of the cook branch. If `main` has moved on, rebase the cook branch onto it first and run the final check again. No pull request.
- **Push** `main` once the commits are on it. Never push the cook branch or a tag.
- When the branch's last commit lands, the post-merge hook removes the cook branch and its worktree: close the tabs running from it first.
- **A landed issue** is closed with a comment that sums up what landed and the choices made (`gh issue close <id> --comment "…"`).
- **A rejected issue** stays open, with a comment on why.
