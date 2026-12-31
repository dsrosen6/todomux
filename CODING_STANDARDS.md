# Coding standards

The judgement calls todomux's code is held to, and the few pointers that save real time. Read this
before the first change in a session, alongside `GLOSSARY.md` and the ADRs in `docs/adr/` for the
area you touch. A rule a test already enforces is named here only to say which test; anything an
agent can find with grep is left to the code's doc comments. History is in `git log`.

**Where a lesson goes.** A test first, a doc comment beside the code second, a rule here only when
it is a judgement call no check can make and no one file can explain. A change that breaks a rule
here updates the rule in the same commit, or doesn't break it.

## Repo and dependencies

- **No new dependency without the maintainer's approval.** Allowed: Charm (`charm.land/*`,
  `github.com/charmbracelet/*`), cobra, viper, sqlc (a tool, not a module), goose and the SQLite
  driver (`modernc.org/sqlite`, pure Go, no cgo), and the MCP SDK
  (`github.com/modelcontextprotocol/go-sdk`) with the `github.com/google/jsonschema-go` its tools'
  schemas are made of. Turned down so far: bubbles components,
  bubblezone, bubble-table, teatest, testify, go-cmp, clock libraries, staticcheck via the `tool`
  directive. Don't import `pflag` directly (it would become a direct dependency); pass
  `*cobra.Command`.
- **Package boundaries are fixed** and `deps_test.go` enforces them: `internal/todo` imports no
  other todomux package, `internal/tui` imports only `todo` (never `local` or `sqlite`),
  `internal/wire` imports only `todo`, `internal/httpserver` and `internal/httpclient` only `todo`
  and `wire` (the CLI hands the server the `local` service), `internal/mcpserver`
  only `todo` and the app's date format (`internal/tui/datefmt`, so that both read the same words),
  `internal/daemon` and `internal/browser` no todomux package. Only `internal/cli` imports cobra or
  viper, and only `internal/mcpserver` the MCP SDK. `internal/tui/keymap` and `internal/tui/layout`
  stay stdlib-only.
- **An interface belongs to its consumer.** `local.Store` is defined in `local`; `sqlite` imports
  `local` only because `InTx`'s signature names it. Don't move it into a package of its own.
- **Later seams stay open, not built:** Postgres is a second `local.Store` adapter with its own
  goose migration set. Don't add code for it until it is the task.
- **Version tags are allowed from 0.1.0, and the maintainer tags.** The version comes from the build info
  (`go install …@v0.1.0` reports `v0.1.0`), with the ldflags `cli.version` as an override; a
  build from no tag (`(devel)`, empty, or a pseudo-version from a commit), or with local changes
  (`+dirty`, even at a tag), reports `dev`. A release's binaries are built with the override.
- **Pushing a version tag publishes a GitHub release** (`.github/workflows/release.yml`) with
  binaries for Linux and macOS (`.goreleaser.yaml`). The names of its files are a contract, with no
  version in them, so that a link to the latest release's always works. Its notes
  (`scripts/release-notes.sh`) are the highlights, then the subjects of the commits since the last
  tag: those marked `!`, then `feat`, then `fix`, `perf` and `revert`. A subject is read there by
  people who use todomux.
- **The highlights of a release are the message of its tag**, in Markdown: a few plain paragraphs on
  what is new. Each paragraph starts with what changed: no taglines, slogans or bold lead-ins. Keys,
  commands and settings are in backticks. Agents draft them, but never tag. `git tag` drops the
  message's lines that start with `#`, so it has no headings.
- **Before a pull request opens, `go vet ./...` and
  `go test -race -timeout 40m ./...` (`make vet test`) pass on its code**, once: not again for code that
  has passed. `internal/tui` alone can take longer than Go's default limit of 10 minutes. No CI
  runs the tests. A `let-him-cook` branch takes each issue's commit on vet and the tests without
  `-race`, and passes the race run once, on the last of its commits that is to land, before their
  pull requests open (`gate` and `final` in `.claude/cook/config.sh`): under `-race` `internal/tui` takes twenty minutes, ten times as long as
  without, and a cook would pay that for every issue. A commit that changes only Markdown files skips both; if it touches `docs/keys.md`,
  run the tests that read it: `go test ./internal/tui ./internal/cli -run TestKeysPage`.

## Domain and service contract

- **`todo.Service`'s doc comments are the contract.** A behaviour change updates the comment and
  the contract suite (`internal/todo/todotest`) in the same commit. `todotest.Run` runs on the real
  clock and `todotest.RunClocked` on a settable one (timestamps, clients in other
  zones); any `todo.Service` implementation must pass both, and a new method gets contract tests there.
- **The rules live in `local`, not the Store,** so every adapter behaves the same. Errors wrap
  `todo.ErrNotFound`, `ErrInvalid`, `ErrConflict` or `ErrLocked`, and are made with `todo.NotFoundf`,
  `Invalidf`, `Conflictf` or `Lockedf`, whose message is all the user reads: a whole sentence that
  says what is wrong ("there is no task 100"), never the kind (`TestErrorsDontNameTheirKind`). An ID that a client gave
  and that isn't found goes through `Service.missing`, which says when the thing is in the Trash.
  A client that looks a thing up by name asks `todo.FindTrashed` when nothing has it.
  Over the network each has its own code and HTTP status (`wire.ErrorOf`), and an error wrapping
  none of them reaches the client as a bare 500, so one the user should read must wrap one.
- **A lock is changed only by `LockCanvas` and `LockView`.** Saving never writes it, as a client may
  save an old copy; `SaveCanvas`, `SaveView` and their deletes refuse what is locked, and a save that
  changes nothing succeeds. What `local` does to views and canvases itself, because a column, an option, a
  collection or a view was changed, deleted or restored, isn't refused. A new method that
  changes a canvas or a view checks `canvasLocked` or `viewLocked`.
- **Names are unique ignoring case and trimmed spaces** (collections, views, and a collection's
  columns including its built-in names). `local` checks with `strings.EqualFold` under
  `Service.mu`; the schema's `UNIQUE COLLATE NOCASE` is a backstop mapped to `ErrConflict`.
- **No control character reaches a terminal from stored text**: the service takes them out of
  everything it stores, with `oneLine` for what shows on one line (names, titles, labels, a Number view's texts, a
  filter's text, a widget's title) and `lines` for Text values, bodies and their defaults, which
  keep line breaks and tabs (`local/clean.go`). The app draws what it is given, so a new text
  field of a `todo` type goes through one of them, and `todotest/control.go`.
- **The service reads time only from its clock** (`local.WithClock`); timestamps are stored as RFC
  3339 UTC text. What day it is belongs to the client: "now" for relative dates and defaults, and
  how Created and Updated read, is that instant in the call's `todo.QueryOptions.Zone` (the clock's
  own zone when nil), through `local.nowFor`. Never use `s.now()` for anything a client sees as a
  date. Only `DayChanged` follows the clock's own zone: a client in another works it out itself.
- **Client settings stay with the client.** `db` is the only service setting (`server` is a
  client's, and `token` is for `todomux serve` alone, so a machine can be both and neither setting
  affects the other); `week_start` and the client's time zone travel in `todo.QueryOptions` with
  every call that reads dates (queries, and creating, updating and reading a task), so server mode
  needs no settings API.
- **A delete is a mark; references stay stored and are hidden as they are read**
  ([ADR 0010](docs/adr/0010-what-is-in-the-trash-stays-stored.md)). The Store returns views and
  canvases as they are stored, so every read goes through `local`'s `view`, `hideColumns` and
  `hideViews` before it leaves the service, and a name or ID check sees only what isn't deleted. A
  new `todo.Service` method is tested with something in the Trash (`todotest/trash.go`).
- **A cascade is one `InTx` and leaves no dangling reference.** Retyping a column, or removing one
  for good, cleans every view, those in the Trash too (`eachView`), with `todo.View.DropRefs`: filter
  conditions, sorts, column entries, the pin, the Number column and the check. A new view field that
  names a column must be added to `DropRefs`, or it silently points at nothing.
- **A collection's "Done when" (`Collection.Check`) changes by itself only where todomux made what it
  names**, and only while there is none: a new collection's Done column, and the Complete category of
  a Status column the service filled in with `todo.DefaultCategories`, by the IDs just made. The
  comment on `Service.SetCheck` has the whole rule. Never find a check by a column's or category's name.
  It is one more reference to a column: a changed column drops it with `dropCheck`, the Store's
  `DeleteColumn` with the column, and the Store hides one that names a column in the Trash.
- **An option's color is one of eight names or `none`, never a color value** (`todo.Color`): each
  theme has its own shade. The empty `Color` means "not given", and only a caller sends it: for a
  new option the service then picks (the least used, in the order of `autoColors`; a status takes
  its category's), and for one that is there it keeps what that has, plain included. The service
  always answers with a color or `none`. What is stored without a color, or with one this version
  doesn't know, reads as `none`. The comment on `Service.UpdateColumn` has the whole rule, and
  `todotest/colors.go` tests it.
- **A client sends an emptied widget's link back** (`todo.WidgetNode.Trashed`), or the widget stays
  empty when its view is restored.
- **Only a real task edit bumps Updated.** A cascade that rewrites task values (a column
  retyped, an option removed, time of day turned off) writes with the Store's `SetValues` or
  `ClearValues`, never `UpdateTask`, which stamps `updated_at`. Deleting and restoring don't either.

## Server

- **`internal/wire` is the one definition of the network format** (paths, requests, replies, JSON,
  errors, the event stream), for the server and the client alike
  ([ADR 0008](docs/adr/0008-server-mode-http-with-one-token.md)), and of the connection code
  (`wire.ConnectionCode`). A new `todo.Service` method gets
  a `wire.Method` and a line in `httpserver/methods.go`; a new field on a `todo` type gets a json
  tag; a new `todo.Value` or `todo.Node` gets a form in `wire/json.go`. Tests fail for a missing
  route, and for a missing tag or a field that doesn't survive the trip.
- **The format keeps nil and empty apart** (a nil value in CreateTask means "start empty", an unset
  `TaskPatch` field "leave alone"). Give optional fields `omitzero`, which drops only the zero
  value, unless the type has an `IsZero` method that calls more than that zero (`Filter`,
  `DateOperand`): those take `omitempty`.
- **Raise `wire.APIVersion` for any change an older client or server couldn't work with**, a new
  request field or method included: the server refuses request members it doesn't know. The version
  route and how the token is sent never change.
- **Every connection is TLS 1.3, and there is no plain HTTP mode**, on loopback
  either ([ADR 0009](docs/adr/0009-the-server-encrypts-and-clients-pin-its-key.md)). A client
  trusts one key, by its fingerprint. The server's `server.pem` is made once and never replaced,
  even when damaged: that would cut every client off.
- **Plain HTTP gets one answer**, from under TLS (`httpserver.upgradeConn`): the API version, or an
  error, so that a todomux from before encryption says it needs updating. It never reaches the
  service.
- **Every route needs the token**, the version's and unknown ones included, and nothing prints it
  or the connection code that holds it: not the log, an error, `config show` or the Settings menu.
  The exceptions are the end of a successful `todomux serve install` and `todomux serve code`,
  whose purpose is to print the code. A config value that must not be shown is `secret` in
  `settings`, and a `Secret` in `Config`; a `ConnectionCode` formats as the server's name and
  addresses.
- **The log says who was turned away, in plain words**: a refused token with the address it came from,
  at most once a minute for each, and a failed handshake as what it means (`handshakeFailure`), not as
  Go puts it. A client that only hung up isn't mentioned.
- **"Every private network" listens everywhere and filters**: `httpserver.PrivateOnly` closes a
  connection unless both its ends are private, before reading from it. Addresses aren't chosen at
  the start, as networks come and go.
- **No network or VPN is favoured.** Tailscale is named only beside an address that is Tailscale's.
- **A config file with a secret in it is its owner's alone** (0600), from before the secret is in
  it: `setConfigKey` sees to that for whichever key is written.
- **A request runs to its end once read**, whether or not its client is still there, and stopping
  the server waits for it; event streams end at once.

## Running as a service

- **`internal/daemon` knows the operating system's service manager** (systemd's user services on
  Linux, a launchd agent on macOS), and the CLI uses it through its own `serviceManager` interface,
  which another system's goes behind too. `userServices` alone chooses one.
- **Everything asked of the machine goes through `daemon.Host`**: systemctl, loginctl, journalctl,
  launchctl, lsof, ps, the address list, the terminal and the running binary. Only `main.go` makes the real one,
  the service commands and `todomux update` refuse to work without one, and the real one runs
  nothing in a test binary (`testing.Testing`), so no test can reach the real service manager. Only
  `main.go` gives the address of the real releases either (`cli.Releases`), without which there is no
  updating, so no test can reach GitHub.
- **The service must use the config and database that todomux run the same way uses**, though its
  environment isn't the shell's: what came from a flag or a variable goes into the unit or plist as an
  argument, a `db` in the file stays the file's to change, and `service.plan` reads the result back
  as the service will, refusing if it differs. The token never goes in the unit or plist, its arguments or
  its environment. systemd unsets `TODOMUX_DB` and `TODOMUX_TOKEN`; launchd can't, so the plist sets
  `TODOMUX_SERVICE`, for which `todomux serve` ignores them (`daemon.WithoutSession`).
- **The unit is `Type=notify`**, so systemd calls the service up only once it listens
  (`daemon.Ready`): that the installed service is the one answering follows from it. It retries
  for ever, every 5 seconds, since an address it is to listen on can come up long after boot.
- **launchd isn't told when the server listens**, so on macOS install and restart ask `lsof` which
  process answers on the address, once one does, and fail unless it is the service's
  (`Launchd.Serves`). A Mac lets one server listen on every address beside another on just one.
- **On macOS a service starts at login, never at boot, and that is no failure** (`ErrOnlyAtLogin`,
  `State.AtLogin`): no message there speaks of the machine starting, or offers a way to change it. Its
  label, `com.github.dsrosen6.todomux`, never changes, or installed services would be lost.
- **`launchctl bootout` returns before the service is gone**, and a `bootstrap` then fails, so
  `Launchd.Restart` waits for the one and tries the other again. `launchctl print` is no interface:
  only the process, state, exit code and file are read from it.
- **"Older than the installed binary" compares the files**, because two builds can share a version:
  every untagged build is `dev`. On Linux it is `/proc/<pid>/exe` with the unit's binary. macOS has
  none, so there it is the inode that `lsof` gives for the running program, and the same build copied
  there again counts as newer (`Host.Replaced`).
- **`todomux update` restarts the service only when its unit's or plist's binary is the file just replaced**,
  the two compared as resolved paths, not files, as the new file isn't the old one. A service running
  another path, and a `todomux serve` started by hand (found with `ps`), are named and left alone. It
  downloads the version that `/releases/latest` named, not the latest again, so it installs what it
  said. The todomux that checks the restarted server is still the old one, so a server that says it is
  the version just installed counts as started, whatever API version it speaks (`service.start`).
- **A client asks before a release that can't talk to its server** (`Updater.weigh`), by the API versions
  and not the releases': two releases that speak the same one work together. What the server speaks
  comes from the version handshake, a refusal included (`httpclient.Client.Speaks`, `VersionError`), not a
  request of its own: the app from the connection it has, `todomux update` by connecting to the configured
  server. What the release speaks is asked of the release: the downloaded program is run as
  `todomux version --json`, after its checksum is verified and before it replaces anything. **That command
  and its answer, a `wire.Version`, are a contract with every todomux already installed: they never
  change.** Only for a release from before it are the release versions compared. A server that
  doesn't answer isn't asked about, nor does `--db` look for one.
- **`todomux update` replaces the file it runs from** (`Host.Executable`, resolved), wherever that is,
  and no other, so `./todomux` under `make try` never replaces the real install. It never runs `go`.
  The new file is made beside the old one and renamed over it, never written into it, once its archive
  has the SHA-256 that `checksums.txt` gives; whatever fails before that leaves the old one as it was.
  A file or directory that can't be written is refused before anything is downloaded, as it belongs to
  whatever installed it.
- **Nothing looks for a release or installs one unasked but the app, with `updates` at `notify` or `auto`**
  (`cli/autoupdate.go`). It looks as it opens, once a calendar day at most on each machine
  (`Updater.Look`): the day is written to the state file before the look, so one that fails or is quit
  during counts, and why it failed is never said. It compares itself with its server each time it
  connects or is refused (`Updater.Follow`). A development build does neither, and neither tells of a version
  that couldn't be put in place of the file todomux runs from.
- **What `auto` may install**: on a client (a machine with a server configured, even under `--db`) only the
  version its server runs, and nothing while that isn't known; with no server, the latest release,
  breaking or not. Never over the file that the machine's own service runs, or may run where that can't be told
  (`Updater.serves`): a server is never updated or restarted unasked. Nor over a file that isn't the one this
  todomux started from, which may be newer. All of it is asked again once the download is there, just
  before the file is replaced. A failure is said, once in a run.
- **Breaking changes are read from the releases' feed** (`releases.breaking`), by the heading that
  `scripts/release-notes.sh` gives them, so that heading never changes. When the feed can't be read the
  message says that there may be some.
- **News about updates waits** until the footer has no message, window, question, typing or key sequence
  to serve (`Model.sayNews`). Quitting waits for no download, only for a file being written
  (`Updater.Close`), so nothing is left beside the binary.
- **A service installed by any older todomux goes on working after `serve restart`** alone, with its
  unit, address and token as they were. The exceptions are an address that means every network, until
  `serve install` changes it, and a database path with a `?`, until the config file has another:
  `serve restart` and `todomux update` refuse both before anything is stopped.
- **`serve status` exits 0 for a running service**, answering or not, and 1 for a stopped one or none.
- **Install changes nothing until everything it can check is right**, asks again after an address that
  can't be used where there is a terminal to ask on, replaces a unit or agent todomux didn't
  write only when told to, and says the service starts at boot only when lingering is on.
  Uninstall leaves the database, the config file and lingering as they are.

## Connecting to a server

- **A launch has one source of tasks, the server or the local database, and never falls back from
  one to the other.** `--db` chooses a local database over whatever is configured; without it, a
  `server` set anywhere beats `db`. There is no flag for the server: its code is a secret. Every
  command that touches tasks gets its service from `withService`, but for `todomux mcp`
  (`assistantOpener`), and the app from `runApp`; all open it with `cli.Connections`, which is where
  that is decided.
  With a server, no database file is opened or made. `todomux serve` is the exception: it always
  serves the local database, and runs whatever is wrong with `server`.
- **The app changes its source only through `tui.Connections`**, which `cli.Connections` implements.
  It owns every service and closes each once. The order is: check the new source, save the config
  file, switch; if a step fails, the source and the file stay as they were. `--db` or
  `TODOMUX_SERVER` forces the source, and the dialog then says so and changes nothing.
- **Switching starts a fresh `Model`** (`tui/source.go`), so nothing of the old source stays in
  memory. Every command is counted and its result tagged with its `session`, but for what is about
  updating todomux and not the tasks (`Model.aside`). The app waits for the old
  session's commands (5s at most, then cancels them and says a change may not have been saved)
  before it switches, and drops anything later. So a command that only waits (a timer, the next
  event) is bound to `Env.Waits`, never `Env.Ctx`, or the switch hangs until the limit; timers use
  `widget.After`, not `tea.Tick`. Only state that outlives a source (the options, the screen's size)
  is carried over, in `arrive`.
- **A connection code is never shown**, not even in part: dots in its field, and errors name the
  server and addresses only. An error with advice is a `cli.ConnectionError` (`tui.Explained`):
  the dialog shows its advice, and `cli.Execute` prints it on a second line, worded for a shell
  (`commandAdvice`) where the dialog's wording only makes sense there.
- **`internal/httpclient` never sends a write twice**, and neither may anything above it: a lost
  reply may mean the change was made. Its errors say which it is: `todo.ErrUnreachable` alone
  means nothing was changed, `ErrMaybeSaved` with it means nobody knows, and `ErrRefused` (the
  token, or the API version) that trying again won't help.
- **The token goes only to the server with the code's key**: no redirects, no proxy from the
  environment. `httpclient.dialAny` is the one place that connects. It tries every address in the
  code at once, each time, and the handshake and the key's check are part of the race, so a request
  only ever meets a connection that has passed. `ErrDifferentServer` tells something else answering
  from no answer; both are tried again, as the server may only have moved.
- **A dropped event stream reconnects by itself** (after 1s, doubling to 30s), checks the API
  version again and then sends a `Resync`. `Client.Connection` says whether it is up. Anything
  that waits for a time there compares clocks each second (`elapsed`), because Go's timers stand
  still while a laptop sleeps.
- **The client sends its zone by IANA name**, found in `TZ` or the `/etc/localtime` link, since
  `time.Local` is only called "Local".
- **The TUI knows a server only as `connection.Source`**, which the service it is given may
  implement; a local one doesn't, and then nothing below happens. `connection.Guard` is the one
  gate on changes: it refuses them all while there is no connection, and words what became of one
  it was lost under. A new `todo.Service` method that changes something gets a guarded version there
  (a test fails without it). An action that starts a change also joins `changes` in
  `tui/offline.go`, so that nothing opens that couldn't be saved.
- **Losing the connection never ends the app or blanks anything.** A command that fails with
  `connection.Lost` keeps what is on screen, and the `Resync` after reconnecting reads it again;
  so anything still loading must load on a `Resync`. `fatalMsg` is for other errors only.
- **A change shown before it is saved keeps what the service last gave** (`last`, a canvas's
  `saved`) and goes back to it when the save is lost: during an outage there is nothing to re-read.
- **A save that closes a field carries the field with it**, and its result implements
  `widget.LostText`: if the save is lost, the field opens again as it was, after whatever else is
  open by then. An overlay closed meanwhile gets the result all the same and opens again.

## Assistants

`internal/mcpserver` serves an AI assistant ([ADR 0011](docs/adr/0011-assistants-work-by-name-over-the-service.md)).

- **A feature isn't done until assistants have it.** `parity_test.go` fails for a `todo.Service`
  method, a field of a `todo` type or a Settings menu setting without an entry: name the tool, or
  the reason there is none. `later(…)` is only for what an open issue brings. Never open to an
  assistant: running the server, connecting to one or disconnecting, driving an open app, and two
  deliberate exceptions to parity. One is updating todomux (`todomux update`, the app's Update todomux):
  an assistant doesn't replace todomux's binary or restart its server. The other is backing up the
  database (`todomux backup`, the app's Back up database), which is about the machine, not the tasks.
- **A tool speaks in names** and takes back the values it gives. Look names up through `names.go`,
  whose errors list what would be valid, and put values through `values.go`. A wrong argument is
  an error that says what to send instead. `todomux add --set` shares both (`ColumnNamed`,
  `ReadValue`), without the advice that only an assistant can follow.
- **`todomux mcp` starts without the tasks when they can't be opened** (`mcpserver.Open`,
  `cli.assistantOpener`), and each tool call then loads the configuration and tries again, calls at
  the same time sharing one try. Every reason comes with what to do about it, in sentences the
  assistant can pass on (`assistantOpener.explain`), and is printed on stderr once, at the start. A
  new way for opening to fail gets its advice there and a case in `TestMCPWithoutTasks`.
- **Few tools, each described for a reader who has only that text**, with a short example, enums
  for fixed choices, and what to use instead where two are easily confused. The server's
  `instructions` are all an assistant sees before it looks for a tool: keep what they are for in
  the first 512 characters, and all of it under 4,096.
- **Say truthfully what a tool does** with its `effect`. No write is ever marked idempotent, since
  an app may then send it twice, and nothing is retried here: `todo.ErrMaybeSaved` is reported as
  "may have been saved".
- **Adding, editing and deleting take several things a call** (`each`). One that fails is reported
  with its reason and the rest are still done; when the server can't be reached, the rest isn't
  tried.
- **What can't be undone takes two calls** (`confirmations`): the first gives the counts and a
  code, and what is passed to `ask` must hold everything the description depends on.
- **An edit names only what changes, and never deletes**: what is left out stays, null clears, and
  deleting is a tool of its own, so that an assistant's app can ask about it apart. The service takes
  columns and views whole, so each is read, changed and saved under `server.saving`: a column through
  `saveColumn`, which tells what it can of another client's change in between, and a view through
  `editView`, which reads it last and saves nothing when nothing has changed, so that it keeps what it
  has of columns in the Trash. A canvas goes through `editCanvas`, which also refuses what depends on
  a layout the user has changed since the assistant saw it (`seenLayouts`). A code is for what is
  lost, counted as the app's own question counts it.
- **Only `set_locks` locks and unlocks**, so that no call both unlocks a thing and changes it. An edit
  that would change `locked` is refused, and the refusal of a locked thing says to unlock it first
  (`advised`).
- **What a list tool gives can be sent back** to the tools that make and change such a thing: a column
  from `list_collections` to `add_columns`, a view from `list_views` to `create_views`, and to
  `edit_views`, which it then leaves unchanged. (Only a Number view that needs a column and has none can't be made
  anew.) So a list shows a setting that follows something else
  as such (a Number view's style `default`), and what would otherwise be filled in as null. A canvas's
  layout comes back to the last digit (`layout.go`), links of emptied widgets included. A column's
  `colors` name every option, `none` included, or a plain one would be given a color in the copy. A
  new view setting joins `viewResult`, `viewSettings` and `fullViews` in the tests.
- **Settings are the Settings menu's, by its rules**: `list_settings` and `edit_settings` go through
  `cli.Settings` as the menu does, so a setting added to `menuKeys` reaches both. They read the
  config file at each call. A variable that sets one in the user's shell goes into
  `todomux mcp setup`, or the assistant would change a setting to no effect.
- **A list gives 50 at a time** (`paged`) with the total, and both the reply and the tool's
  description tell the assistant to fetch the rest itself when it needs them. Long text is left
  out of lists and said to be.
- **Only MCP messages reach standard output** under `todomux mcp`; anything else goes to stderr.
- **Tests run against the local service and one behind a server**, through the SDK's client
  (`everywhere`), and `mcp_test.go` at the root runs the real binary.

## Built-in columns

- **Title (-2), Created (-4), Updated (-5) and the body (-6) are the built-ins; -1 and -3 are
  never reused** ([ADR 0005](docs/adr/0005-only-title-is-built-in.md),
  [ADR 0006](docs/adr/0006-created-and-updated-are-built-in.md),
  [ADR 0007](docs/adr/0007-the-task-body-is-built-in.md)). Column IDs ≤ 0 are reserved. Test
  with `todo.IsBuiltIn` / `todo.IsStamp` / `todo.IsCustom` and reach them through
  `Collection.BuiltIns`, `BuiltIn`, `Created`, `Updated`, `Stamps`, `Body`, `Placed`
  (`internal/todo/stamps.go`, `body.go`); never compare against literals.
- **Title's column entry carries only a `Width` and a `Wrap`**: it can't be hidden and its place
  in the list means nothing; it goes when it sets neither. Set widths and wraps with
  `View.WithWidth` / `View.WithWrap` after `View.Arrange`, so an unlisted column's new entry
  doesn't move it. A Checklist's title wrap is Title's entry's `Wrap`, so switching the view to a
  Table keeps it.
- **Built-ins are renamed through `Service.RenameBuiltIn`** (Store `RenameBuiltIns`), never deleted
  or retyped. Their names live on the collection.
- **Created and Updated are read-only Date-with-time values**, to the minute, with no defaults;
  filters and sorts treat them as timed dates, no "Done when" check fits them, and a Table hides
  them until a column entry shows them.
- **The body is a task field, not a custom value**: `Task.Body`, `TaskPatch.Body` and
  `Collection.BodyDefault` (set with `Service.SetBodyDefault`). Edit it through `values.Patch`, which
  turns the body's column ID into a `TaskPatch.Body`. It filters as Text but isn't sortable: ask
  `Column.Sortable()`, not the type's. Like Created and Updated, a Table hides it until a column
  entry shows it (`todo.HiddenByDefault`).
- **Read any column's value with `ViewColumn.Value(t)`**: it answers for Title, the body, Created and
  Updated too, and filter and sort code rely on it. A loop over `ViewResult.Columns` meaning
  "custom columns" must skip `!todo.IsCustom`.
- **User-facing names follow `GLOSSARY.md`; Go identifiers may keep older names.** The check is
  "Done when" on screen and `todo.Check` / `task.toggle-check` in code.

## Storage and migrations

- **The database has one open connection.** Inside `Store.InTx` use only the transaction's Store:
  a call on the outer Store waits forever. WAL and `busy_timeout` let a CLI `add` write beside an
  open TUI.
- **A database is its owner's alone**: a new one and every backup are 0600 from before anything is in
  them (`sqlite.Open`; SQLite's side files follow), and a directory made for one is 0700. One that is
  there is tightened as it is opened only at the default path, and failing at that stops nothing: one
  at a path the user chose may be shared on purpose (`openDatabase`). Never open and close a database
  file outside SQLite, not even to look: that drops the process's locks on it.
- **A database path with a `?` is refused, never escaped** (`sqlite.CheckPath`): the driver takes what
  follows it for options, and older versions kept the tasks under the cut-off name, which the error
  gives when a file is there. `sqlite.Open` and `OpenExisting` check it themselves. A command that
  makes something else first, or tells another program the path, calls `CheckPath` before that.
- **The Store is plain CRUD plus "load one collection's tasks"**
  ([ADR 0003](docs/adr/0003-view-logic-in-go-not-sql.md)). No filter or sort parameters.
- **sqlc output (`internal/sqlite/sqlcgen`) is generated, never hand-edited**: run `sqlc generate`
  from the repo root. sqlc's SQLite engine silently drops some params, leaving `@name` in the SQL
  to bind NULL: in `ORDER BY`, on the left of `IN`, and in `->> @p IN (…)`. It also can't alias
  `json_each`, and types numeric params as strings unless `CAST(@x AS REAL)`. Check generated SQL
  for a leftover `@`. Queries sqlc can't generate (PRAGMAs such as `data_version`) are hand-written.
- **Custom values are one JSON object per task, keyed by column ID**; an empty value is an absent
  key, never `""` or `[]`. A view's settings live in its `definition` JSON and a canvas's layout
  in JSON, so a new view field needs no migration.
- **Migrations are goose SQL files in `internal/sqlite/migrations`, which are also sqlc's schema.**
  `00001` is the schema of the first release, and a migration that has been in a release is never
  edited: a change to the schema is a new migration, with a `TestMigrate…` test that puts data in at the
  version before it. Databases from before `00001` was the whole schema are refused, not upgraded.
- **An order of the user's own is a `position` column, changed only by a move**
  (`Service.MoveCanvas`, `MoveCollection`, `MoveView`, `MoveTasks`: just before another, or to the end). Saving a thing
  whole never writes it, as a client may save an old copy; only a view saved with another collection goes
  last there. Views' positions are counted over all collections, but only their order within one means
  anything. What is in the Trash keeps its position, so a move orders
  all of them, through `local`'s `Service.move`. Tasks are positioned within their collection, and
  `Store.PlaceTasks` moves several at once by shifting those after them. `MoveTasks` returns where they
  were, counting tasks in the Trash, so that undoing a put has them back exactly there. An assistant moves one with `before`, in the tool that edits it.
- **`sqlite.Open` is the data-safety gate** (`OpenExisting`, which makes no database, goes through it
  too): before writing anything it refuses a database that
  records a migration the binary doesn't have (made by a newer todomux, or by a pre-release one
  whose migrations were squashed), and before upgrading one that has data writes `<db>.bak-v<old>`
  with `VACUUM INTO`, keeping only the latest. Restoring that file is the rollback. A test needing another schema uses
  `sqlite.OpenWithMigrations` (`export_test.go`); close a Store before reopening its file.
- **`todomux backup` and the app's Back up database go through `sqlite.Copy`**, which opens the database
  without `Open`'s upgrade and changes nothing in it. It never writes over the database or a file SQLite
  keeps beside it, `--force` or not, and refuses the names that `Open` cleans up (`<db>.bak-v…`), and
  a file with a `-wal`, `-shm` or `-journal` beside it, which SQLite would apply to the copy. On a
  client both refuse, and say to do it on the server.

## Events and sync

- **Events are invalidations** ([ADR 0002](docs/adr/0002-invalidation-events.md)). Every mutation
  publishes after it succeeds, while holding `Service.mu`, so events arrive in write order. A
  cascade publishes one event per affected thing, or a `Resync`. Kinds are stable strings; a new
  kind is covered in `todotest/events.go`.
- **Every widget and overlay showing service data handles `case todo.Event:`** and asks
  `Event.Affects` whether to re-query. Another process's deletions arrive only as `Resync`, so
  "my view is gone" is checked after a `Resync` too.
- **The `data_version` poller runs only while the service has subscribers**, so one-shot commands
  never start a goroutine. So does the hourly removal of what has been in the Trash for 30 days
  (`TendTrash`), which `todomux serve` also runs itself. Call `(*local.Service).Close()` before
  closing the Store.
- **Every local layout change goes through `Model.saveCanvas`** (or bumps `canvas.edits`), or the
  canvas re-read after a save or `Resync` overwrites it. Wait with `m.whenSaved` before reading or
  deleting a canvas.

## TUI structure

- **A view type is a `widget.Widget`** wired in `Model.viewWidget`. `Contexts()` leaves out Canvas,
  Base and Global (`widget.Stack` adds them, Base only while no menu of the widget's is open) and
  puts a text context first while a text field is open; keys it leaves unbound go to `Text`. `keymap.Editing` is for one line that holds something's value, which a keymap may save on
  `esc` (`LeaveEdit`: blank text is dropped and no next field opens); `keymap.Prompt` for one that
  asks for something, such as the name of a new column, which only `enter` takes;
  `keymap.EditingLines` for several lines; and `keymap.Searching` for a search. An option picker's is `keymap.OptionFilter`, with `keymap.Picker` in front
  of it while nothing is typed: that is how `space` (or what `item.toggle` is remapped to, a
  letter included) toggles only then.
- **Searching a widget's tasks is `internal/tui/search`**, shared by the Checklist and the Table (and
  so the browser). `search.Search` holds every task loaded; the widget's own `tasks` are only the
  rows shown, so its cursor can't act on a hidden task. Anything that changes the tasks or the
  search (a load, an edit shown before it is saved, a linger ending) goes through it and takes back
  the rows and cursor. Whether it narrows the rows or searches in place is its own business
  (`Follow`); after `Narrow`, `Moved` says whether the search moved the cursor, for a Table to pick
  the cell. It draws the search line above the body, so a searchable widget offsets
  clicks and hovering by `Top` and its `Scroll` with `Search.Scroll`. A widget rebuilt for the same
  view, or with its canvas, gets its search back through `search.Searcher`. Filters never go there
  ([ADR 0001](docs/adr/0001-service-computes-view-results.md)).
- **Input precedence is confirm > help > overlay > widget > root.** A resolved action goes to the
  focused widget's `Action` first; the root handles what it declines.
- **Widgets and overlays ask the root for things with `widget` messages** (`ErrorMsg`, `Confirm`,
  `AssignViewMsg`, `Close`, `CollectionSettingsMsg`, `BrowseMsg`, `OpenTaskMsg`, `CopyMsg`,
  `TrashMsg`), never by reaching into it. Their commands never use `tea.Sequence`: results are
  wrapped to route back, and only plain messages and `tea.BatchMsg` survive.
- **Everything the app deletes goes through `widget.Delete`**, never straight to the service, so that
  the root can say so and undo it (`undo.go`). What is deleted leaves its list at once, so that a key
  pressed again is for the next thing, and comes back if the delete fails. Tasks deleted by one key
  (`3dd`, `d3j`) go in one `Env.DeleteTasks`, which one `u` undoes.
- **Every edit of a task and every task typed goes through `Env.Edit` and `Env.Add`** likewise
  (`edit.go`), one message for each saved field or toggle, with the task as it was shown before; several
  tasks toggled by one key go in one `Env.EditAll`, and the lines of one paste in one `Env.AddAll`,
  which one `u` undoes. An undo
  or redo writes the one value back with `TaskPatch.If`, so that the service checks in one step that
  nobody has changed it since. What can't be undone any more is forgotten and the footer says why
  (`cantError`); what only failed can be tried again.
- **Every change is made through `Env.Saving`**, and a command that asks the root for one through
  `Env.Asking`, or quitting doesn't wait for it (`quit.go`). Both count from then on, so a command that may
  never run isn't one of them: what a question runs on yes is an `Env.SavingLater`. A change returns why it
  couldn't be made in the end, which keeps the app open, and not a refusal it dealt with itself, such as a
  name that was taken. The test harness fails a test that makes a change while none is counted, or that
  leaves one counted.
- **What was last copied or deleted is put by the root** (`put.go`), which alone remembers it
  (`Model.register`): a list of tasks asks with `Env.Put`, and shows what came of it on a
  `widget.PutShownMsg`. Which rows `d` and `y` cover is `widget.Covered`'s to say.
- **Undoing and redoing use `Model.quietly`'s service, and everything else `Env.Service`**, whose guard
  counts the changes, from when each starts: when there are more, there is nothing left to redo. A change in
  progress makes the next undo, redo or put wait (`Model.occupied`). While a text field is open neither
  action does anything, whatever its key (`Model.action`): it is the text that is being changed.
- **A command that blocks must return when its ctx is cancelled**, or the synctest bubble in TUI
  tests deadlocks.
- **A widget with something to drag implements `widget.Dragger`**, and so does an overlay (the
  browser, through its Table): after a left click in its body the canvas sends it the mouse's moves until
  release, and the widget decides from the click whether a drag began. Save on release, as a divider drag does. What opens over it ends the drag
  (`Model.dropCovered`), so that it never acts behind that. A drag over rows is part of the
  `widget.Selection` (`widget/rowdrag.go`), so that whatever ends the selection ends it too.
  One that shows what is under the mouse implements `widget.Hoverer`; the app asks the terminal for all motion
  (`MouseModeAllMotion`) for it, and a move with no button held is a hover, never a drag.
- **A change that key repeat can fire saves one at a time** (the Table's widths,
  `table/resize.go`; the moves of canvases, `Model.moveCanvas`, and those in an overlay's list, such as the
  manager's, `reorder.Moves`): commands run side by side, so saves sent together can land out of order.
  Show the change at once, send the latest when the running save ends, and keep the local value
  over results until then.
- **An overlay implements `overlay` and opens with `m.openOverlay`**; an unhandled Cancel closes it,
  and while it is open the mouse works in it alone: the wheel and the scrollbar scroll it, and an
  overlay with a list is a `clicker`, whose rows take clicks. A click outside it does nothing, and
  doesn't close it. One opened over another
  (`m.openOver`, as Collection settings over the manager) brings it back, re-`Init`ed, when it
  closes, and `widget.CloseAll` closes them all (a view put in its widget from Collection
  settings); an overlay implementing `assigner` is told as it opens whether there is a widget
  for its `AssignViewMsg`; an overlay's `CollectionSettingsMsg`, `BrowseMsg` and `OpenTaskMsg`
  open over it. Any other overlay's box is as tall as the canvas less 2 lines above and below,
  capped at 20 rows (`overlayMaxHeight`), whatever it shows (`overlayBox`), and its content
  scrolls; only help and a `shortOverlay` (a
  small prompt such as the canvas name prompt, which never changes height, the About todomux window,
  which doesn't either, and the Config problems window, which does only when the file changes) are as
  tall as their content. A `largeOverlay` (the collection browser) fills the canvas less a margin (or all
  of it, per `browser_size`), framed like a focused widget, and scrolls
  sideways as a widget does, and takes drags (no hovering). A new keymap context needs entries
  in `keymap/context.go` (`contexts`) and `help.go` (`contextTitles`).
- **Opening one thing from another never hides what it was opened from.** An overlay opened over
  another draws over it with the one beneath still drawn, dimmed, as the canvas is behind any
  modal (`overlayLayers`): the task page over the browser, Collection settings over the manager,
  the browser over Collection settings. A new way to open an overlay from an overlay goes through
  `m.openOver`, never `m.openOverlay`, which drops what is open.
- **Key hints live only in the footer.** An overlay lists them in `Hints` and words them in its
  own terms with `widget.HintLabeler`, as a widget does; nothing prints keys inside its box, a
  confirm's answers included. The one exception is the search line of a window's list, which names the
  key that searches it (`search.List.Line`).
- **Every scrolling list uses the shared scrolling.** A widget or overlay whose list can be longer
  than its space implements `widget.Scroller` with a `widget.Viewport`: `Place` as it draws,
  `Follow` when it handles an action, and `Click` for a click. It never draws its own
  scrollbar, position or scroll offset: the chrome draws both from its `widget.Scroll`, and the
  canvas scrolls it with the wheel and the scrollbar without moving the cursor. A list inside a
  list (a picker in an overlay) reports the open one's `Scroll`; one in a
  bordered box over a widget's body (a Table's picker, or any list of its column menu) keeps the box
  inside the body and is reported apart, by
  `widget.PopupScroller`, and the chrome draws its scrollbar and position in that box. A list whose rows can take more
  than a line (wrapped cells and titles, a grid Table's rules) places them with
  `Viewport.PlaceRows`: it scrolls and follows the cursor a row at a time while its `Scroll`
  counts lines for the scrollbar and rows (`Scroll.Rows`) for the position, and the widget maps
  clicks to rows by the lines it drew, not with `Viewport.Click`.
- **A list open under a row of a page places itself with `Viewport.PlaceOpen`**, so that the page
  scrolls to show the whole list with its row, or as much as fits, however low on the page it opens.
- **In a list to choose one entry from, `space` chooses as `enter` does** (`keymap.Choosing`);
  `keymap.Picker` is for options that `space` toggles. A context binds only what works in its place, as
  help lists all of it (`TestHelpListsOnlyKeysThatWork`), never another context's keys as a loan.
- **Content wider than its body implements `widget.SideScroller`**, reporting its `Scroll` across
  in cells: the chrome draws the bar in the frame's bottom edge with the same `Scroll.Thumb`,
  `FirstAt` and `scrollbar_size` glyphs, and the canvas scrolls it with sideways (or shifted)
  wheel and that bar, the widget snapping to where it stops (a Table's column starts).
- **Client settings are copied into `widget.Env` when widgets are built** (dates, number style,
  query options, a Table's `column_markers`, `table_dividers` and `table_lines`, `done_linger`), so a Settings change rebuilds
  every widget (`settings.go`), or hands it the new `Env` in place (`widget.Reconfigurer`) while a
  server can't be reached. A new client setting joins that path, unless only the chrome draws
  it (`scrollbar_size`, `scroll_indicator`): those live in the chrome, rebuilt by `reconfigure`
  without touching widgets.
- **A change of the settings from outside can come at any moment** (`Model.followSettings`), so it
  is handed to widgets and open overlays in place, keeping cursors and menus, and waits while
  anything is being typed, a key sequence is under way or something is dragged. An overlay that
  keeps an `Env` implements `widget.Reconfigurer`. Options are asked for when they are applied
  (`Settings.Options`), never carried in a message, as two changes can arrive out of order.
- **Text entry uses `internal/tui/textfield`**, not bubbles: no blinking cursor keeps goldens
  stable. `Field` is one line; `Area` is several, for a Text value on the task page, and wraps
  as `textfield.Wrap` does, so text keeps its shape when it opens. Status columns are edited
  through the shared `statusedit.Editor`.
- **Vim's modes live in `textfield`** (`vim.go`, `command.go`), for `Field` and `Area` alike, and know
  nothing of the screen or the keymap: `vimCommands` in `vim_test.go` has a line for every command. The root
  turns them on for the open field (`internal/tui/modes.go`) and offers it each key before the keymap
  (`Editor.Takes`), so what a field takes needs no binding. Every widget and overlay with a field in the
  `Editing` or `EditingLines` context implements `textfield.Owner`, and a new one gets a line in
  `TestVimModesInEveryField`. The bar cursor of insert mode is the terminal's own: the field marks its cell with
  `widget.BarCursor`, and the root takes the mark out (`widget.TakeBar`).
- **A value is shown and typed through `internal/tui/values`** (`Show`, `Parse`, `Patch`), so a
  Table cell and the task page read and write it the same way. A Text value may hold line
  breaks: anything that draws a value on one line draws `textfield.FirstLine`, never the raw
  string, and only the task page edits several lines.

## A new list or window

- **Cursor movement in a list goes through `widget.MoveCursor`**: a count multiplies, a page is the
  rows shown less one. No list writes its own `CursorUp` case. A new list gets a line in
  `listPlaces` (`internal/tui/list_test.go`). The rows shown are `Viewport.RowsShown`: a list with
  lines the cursor skips, such as a form's headings, says which it stops on with
  `Viewport.SetStops`, or `SetRowStops` when those take several lines.
- **A click on a list's row moves the cursor there and a double click is its `enter`, in every
  list.** Both go through `Viewport.Click`, which finds the row and doesn't scroll the list, and
  `Click` returns the action `enter` has there for the app to carry out as if its key had been pressed.
  Rows the cursor skips take no click, and while a text field is open none does, unless what is typed
  only searches the list. The rows of tasks in a Checklist or Table are the exception: a double click
  on the title opens the task page, whatever `enter` does. `TestListsTakeClicks` clicks in every one
  of `listPlaces` that has rows to pick.
- **A list of things the user made offers what every other one does**: see "Lists of things the user
  made" under Behaviour decisions. Its line in `listPlaces` says which of add, rename, delete and
  reorder it has (`made`), and `TestListsOfThingsTheUserMade` presses each of their keys; what it
  leaves out, its doc comment gives the reason for.
- **A list whose length follows the user's data can be searched with `item.filter`**, by the task rule,
  with `keymap.Searching` while typing. Lists of fixed choices are exempt, but for Settings, which grows with
  each release. Typing at once is only for
  the palette and the option picker. It narrows in every keymap; only a widget's tasks are searched in
  place. A window always draws its search line, with the key from the keymap, the one hint allowed inside a
  box, and so does the column menu's box for options and statuses; a widget draws it only while there is a
  search. A list open on a page that is searched, as a column's options in Collection settings, has its own
  search on the page's line. All of it is `search.List`, which keeps the
  cursor on a row that shows: the list says what a search reads of each row (`search.Row`), nothing for
  one that isn't data, such as `+ New view…`, which then stays, and which row it is under, as a status is
  under its category. A list without a context of its own puts
  `keymap.Searchable` on its stack, and one in place of a page is a `picker.Picker` with `Searched` set.
  Its line in `listPlaces` has a `search`, and `TestListsSearch` tries it. Not searched so far: the
  list of what becomes of a deleted category's statuses, and View settings' own page.
- **The same thing is worded and drawn the same way in every list and window.** An add row reads
  `+ New <thing>…`, in the text's own color, and hints `list.select`, worded for the row ("new column");
  `TestAddRowsNameTheThing` has them all. A search with no result reads `No <things> match`
  (`search.NoneMatch`), with what didn't match after it where two could be meant ("No tasks match your
  search"); the Trash, whose things have no one name, says "Nothing in the Trash matches". A list with
  rows that every search leaves, such as the manager's, says nothing. An empty value of a setting is a
  faint `None`; an empty value of a task, or a new task's default, is a faint `empty`. A window is called
  what its title says in help and the palette too.
- **A list's cursor row in a window is drawn by `widget.ListRow`**: `›` and the highlight. Not so far: a
  Table's column menu and the option picker of its cells, which are boxes over the table and only
  highlight it, but for the menu's statuses and colors. The empty widget draws its own, as its `›` stays
  while another widget has the focus.
- **A footer message of the app's own starts with a capital**, unless it starts with "todomux" or with a
  name: what happened, and why a key does nothing here. An error keeps its lower case: what
  failed (all that the lost connection stops included), and what is wrong with what was typed.

## Rendering and chrome

- **Every color and style comes from `widget/render.go`, which takes the colors from the theme.**
  The themes are values in `internal/tui/theme`, one color for each role (accent, text, muted, ...);
  never a literal color elsewhere, nor a color picked because it is light or dark.
- **A style is a `widget.Look`, asked for its colors when it is drawn**, never kept as a
  `lipgloss.Style`: `Model.View` sets the theme of each frame (`widget.SetTheme`), and what keeps a
  style, or text already styled, keeps the colors of an old one. Which theme that is is worked out
  for each frame (`Model.theme`), so a preview has nothing to put back.
- **A theme is colors only.** Bold, strikethrough and the shape of borders are the same in all of
  them, and only the selection, the cell under a Table's cursor and stripes have a background: the
  app never paints cells in the terminal's own. A theme's `Background` goes to the terminal itself
  (`tea.View.BackgroundColor`, which Bubble Tea puts back when the app quits), and only while a list
  of themes is open or with `paint_background`; in auto mode that waits for the terminal to say what
  its own is, and an answer that echoes the painted one is no answer (`Model.paint`). What has no color of its own gets the theme's text color on
  the way to the screen (`widget.PaintText`). A nil color is the terminal's own, and a nil selection
  reverse video, so a style for either can't take a color for granted. A row in reverse video loses
  its colors (`widget.Highlight`), as each would be a block of its own, so it is one even bar: only
  the accent color, which marks a search's matches, stays, and the cell under a Table's cursor, left
  out of the reverse video, keeps them all. The `terminal` theme has no colors of its own for the
  selection, stripes and cell: they are shades between the background and text colors the terminal
  reports (`theme.Choice.OnTerminal`), or its gray for the selection if it reports none.
- **On a terminal with 256 colors the selection, stripes and cursor cell are the nearest of those
  colors in red, green and blue** (`theme.Theme.In256`, which `widget.SetTheme` applies): the
  terminal library matches hues first, which turns shades this close to the background navy or teal.
- **A theme's colors are its project's official ones**, with where they come from beside them, but
  for a shade the palette lacks, which is todomux's own and says so. A new theme or role goes through
  `TestContrast`, which has floors for how readable each role is on the background, the selection and
  a stripe, for a Table's dividers on the selection, and for how far the selection is from a stripe;
  an exception says what the official palette lacks.
- **The colors of options are roles of the theme too** (`Theme.Option`, by `todo.Color`'s names), with
  floors of their own in `TestContrast`. `TestOptionColorsAreDistinct` keeps each theme's eight apart,
  and says which are like its accent. In the app's own themes they must also stay apart on a terminal
  with 256 colors.
- **Draw an option's or status's label through `widget.OptionLabel` or `widget.OptionStyle`**, and a
  whole value through `values.Colors` and `values.Paint`, which color the labels and leave the commas,
  wrap and `…` as the plain text has them. What a search matches in a label with a color is
  `widget.LabelMatch`: in the accent color and underlined, as the label may be that color itself.
- **Whether a date is overdue is `todo.ViewResult.Overdue`'s to say**, on the client's day
  (`todo.QueryOptions.Today`), worked out as it is drawn, so that an open app follows the day. It is drawn in
  `widget.Warning`, the theme's `warning`, which has floors in `TestContrast` for the selection and stripes
  too.
- **The app says "color", never "colour"**: in its text, its settings, its errors and its docs.
- **Highlight rows with `widget.Highlight`, and style segments separately**: styling inside an
  outer lipgloss `Render` cuts backgrounds short. On 16-color terminals `Highlight` falls back to
  reverse video. A whole-row underline or shade is `widget.Underline` or `widget.Stripe`, which
  re-apply themselves after every reset the same way.
- **The cell under a Table's cursor is bold and in the accent color on every row**, done or not, on
  a background of its own (the theme's `Cell`), up to the lines of the dividers and over its full
  height; on 16-color terminals it is the one part of the row not in reverse video.
  `widget.CursorCellText` and `widget.CursorCell` are the only places that say so. The lines beside
  it are `widget.CellDivider`, which still shows where the theme's `Border` would be lost on its
  `Cell`. A cell being edited has the background alone. A done title's strikethrough runs over its
  text only, not the space after it.
- **Chrome drawing and hit-testing sit behind the `chrome` interface** (`roundedChrome`), and
  `internal/tui/layout` is pure geometry, so a new chrome style never touches layout.

## Keymap

- **Every operation is a named action**; keys, mouse clicks and help resolve to actions, never to
  code directly.
- **A widget lists its footer hints most useful first**: hints that don't fit are dropped from
  the end, keeping `? help` (a pending sequence's hints are cut short instead).
- **Key names on screen come from the active keymap** (`Env.KeyFor`, `Keymap.KeysFor`,
  `Keymap.Effective`), never hard-coded, so remapped keys show correctly in hints, empty states and
  help.
- **No function keys in default bindings** (macOS takes F1 to F12), and every default works without
  the Kitty keyboard protocol and inside tmux. `standard_test.go` enforces both; users may still
  remap to such keys.
- **Every action has a standard binding, unless it is listed in `unboundByDefault`**
  (`keymap/actions.go`) with the contexts a `keys` override binds it in: optional modes, such as
  the Table's resize mode, what is rarely opened, such as the Trash and connecting an assistant, and
  what only the vim keymap has a key for, such as half pages.
- **`docs/keys.md` lists every action with its standard keys**, in help's words, for users setting
  `keys`. `TestKeysPage` (`internal/tui`) fails when that table and the keymap differ, and writes it with
  `-update`; `TestKeysPageExamples` (`internal/cli`) loads the page's examples as a config file. The
  rules above the table are written by hand: a change to what `keys` accepts updates them too.
- **The vim keymap is the standard one with changes** (`vimChanges` in `keymap/vim.go`): an entry
  there replaces the action's standard keys in that context. So a new feature needs no work for it,
  unless its key is taken or it deletes something: in vim a single `d` never deletes, anywhere but
  on selected tasks. Tests
  of bindings run over every preset (`keymap.Presets`).
- **A letter means one verb in every list context of a keymap.** A new binding is checked against the
  other list contexts, in both presets: `r` renames and nothing else, `d` deletes (`dd` in vim), and `a`
  adds (`o` in vim, where `a` edits). `TestKeysMeanOneVerbInLists` checks it, and holds the few exceptions
  with their reasons (`sharedKeys`).
- **What differs between keymaps beyond keys follows `Keymap.LikeVim`**, never a comparison of the
  keymap's name: how search works, the palette's Vim commands, the modes of text fields, and which
  actions take a count (`Model.counted`). It is read when it is needed, or followed in `Reconfigure`, as the setting changes
  while the app runs, even in the middle of a search.
- **A digit goes on with a count before it is a key**, so `0` can be bound and `10j` still works.
- **In vim `d` and `y` take a motion on tasks** (`j`, `k`, `G`, `gg`). Each pair is an action of its own,
  such as `task.delete-down`, which `Action.Operated` takes apart: a new motion is an action, its line in
  `operated` and its bindings. A count goes before the operator, the motion or both, which multiplies
  them. A key that starts such a pair waits for the rest however long it takes, and Help lists the pairs
  of an operator as one entry.
- **What is done all the time takes one key; rare layout changes go behind `ctrl+w`.** Focus moves
  (`shift`+arrows, `H`/`J`/`K`/`L`), zoom (`z`), canvas switching (`[`/`]`), the manager (`M`),
  Settings (`,`) and the command palette (`:`) are single keys in the Canvas context, so they reach
  every widget and stop at a text field, as undoing (`u`, Global, so overlays have it too)
  does; split, resize, even out (`=`), close widget, new, rename and move canvas, the canvas picker
  and the server connection (`S`) stay prefixed. Each action has one default. Never `alt`+arrows or
  `ctrl`+`h`/`j`/`k`/`l`: the maintainer's multiplexer owns them. A mode or overlay that binds one of these
  keys keeps it (resize mode's `shift+left`/`right`, View settings' `shift+up`/`down`, the task
  page's and the browser's `z` for their size).
- **The command palette offers every action of the focused widget's stack** (`Keymap.ActionsIn`,
  minus `paletteSkips` in `internal/tui/palette.go`), so a new action shows there with no work;
  one that means nothing once the palette has closed (list movement, cancelling), or is another
  way of doing what is listed already (the vim keymap's ways into a field, of sizing a widget and of deleting or copying several tasks),
  joins `paletteSkips`. An entry runs on the root after the palette closes, exactly as its key would
  (`Model.action`); a new kind of entry is a loop in `palette.entries` with a run function. Its
  search field is the `CommandPalette` text context, which binds its own list keys, so typed
  letters stay text.
- **`h`/`l` act as `left`/`right` wherever a list or table binds them** (a Table's cells, resize
  mode), as `j`/`k` do up and down; `H`/`L` stay focus moves, and a text field types them.
- **No binding may be a prefix of another in the same context** (`g` and `gg`), so nothing
  resolves on a timeout. Keys on screen are written as they are pressed, through `keymap.Label`: `dd`
  for letters, `ctrl+w v` with a named key. The `ctrl+w` prefix waits indefinitely, as does a key that takes a motion; other sequences time out after
  1s. Printable keys are never actions in a text context.

## Tests and goldens

- **Test through the highest seam with real collaborators**: real SQLite files in `t.TempDir()`
  (never `:memory:`), the real `local` service under the TUI and CLI (`localtest.New`/`Open`), no
  fake Store or Service. Assert on what a caller sees, never on private fields or call counts.
- **Stdlib only**: `reflect.DeepEqual` and small in-repo helpers, table-driven cases.
- **Time is fixed, not read**: `WithClock` for the service, `testing/synctest` for timers and the
  poller. TUI tests run in a bubble (`test(t, fn)`, fake time from 2000-01-01 UTC). To see another
  service's write, `synctest.Sleep(time.Second)` then `h.settle()`; a test sleeping hours uses
  `local.WithPollInterval(1000*time.Hour)`.
- **Goldens are plain text at 80×24 and 120×40** (`golden(...)` does both; `tuitest.Golden` with
  `-update` rewrites them). Read every golden diff before accepting it.
- **`make demo` shows everything there is.** A change that adds something user-visible (a column
  type, a view setting, a layout feature, a new kind of value) extends the demo seed
  (`internal/demo`) in the same commit, so `make demo` opens on it. The seed goes only through
  `todo.Service`, keeps dates relative to its `now`, and stays the same on every run;
  `internal/demo`'s tests query every view it saves.
- **CLI tests run `NewRootCmd` in-process** through `newHarness(t)` in `internal/cli/cli_test.go`,
  with a fake TUI runner.

## CLI and config

- **A setting is an entry in `settings` in `internal/cli/config.go`** plus a `Config` field; use the
  `oneOf` and `boolean` helpers, and name it for the Settings menu with `.named("Date format")`
  (`TestSettingsListLabels` fails for a menu setting without one). A client setting is
  also mapped in `main.go`'s `clientOptions`, which is how it changes in an open app.
- **Precedence is flag > env > file > default.** Env vars (`TODOMUX_` prefix) are read through the
  injected `LookupEnv`, never viper's `AutomaticEnv`, so tests stay hermetic and `config show` can
  name each value's source. Non-scalar keys (`keys`, `colors`) are `noEnv`. viper's key delimiter is
  `::` because action names contain dots.
- **Config is forgiving, but never silent**: a bad value, in the file or a variable, and a setting
  todomux doesn't know are ignored and reported (`cli.Problem`), each costing only itself, down to
  one entry of `keys` or `colors`; whatever counts next (the file, then the default) is used
  instead. The app lists them in the Config problems window, commands warn on stderr, `config show`
  marks them, and an assistant hears of them from `list_settings`. Only a bad `db`, `server` or
  `token` (`atLaunch`), where a guess could show the wrong tasks or weaken security, and a file that
  isn't JSON stop startup, naming the file and key (`todomux mcp` starts, and tells the
  assistant). A missing file is fine, and an empty one has no settings. A setting made of entries, as `keys` and `colors` are, checks
  them one by one (`sifted.bind`, `sifted.color`). The value of a setting todomux doesn't know is
  never shown: it may be a mistyped `token`.
- **What works but should be put right is a warning** (`loaded.warnings`): a file named with `--config`
  that isn't there, a short `token`, and a file with a secret in it that others can read. Commands,
  `config show` included, print it on stderr and the Config problems window lists it. It has no line to
  remove, isn't told in the footer or to an assistant, and says of a secret only that there is one.
  Reading the file never changes its permissions.
- **An open app follows the config file** (`Settings.Changed`), by reading it every half second and
  taking what two looks in a row found, through the same `merge` as at startup. Ignored lines are
  told in the footer, once, when they change. A file that would stop startup changes nothing: the
  app says what is wrong and keeps the settings it has. `db`, `server` and `token` stay as they were
  at launch (`atLaunch`), and nothing is said about them. The app's own writes are recognized by
  making no difference, not by skipping a look, which could skip someone else's change too.
- **There is one write path to the config file**: `writeback.go` (`editConfig`) sets or removes one
  key, or removes the lines that are ignored, keeps the others and their order, writes atomically to
  the file a symbolic link leads to, and starts again if another program wrote meanwhile. Never
  viper's `WriteConfig` (it bakes defaults, env and flags into the file), and no `config set`
  command.
- **Commands are built by factories, call only `todo.Service`, and print through the command's
  writers**; errors print once to stderr and exit 1. One that only holds others, such as `config`, takes
  `showHelp` and `cobra.NoArgs`, or Cobra prints its help for a mistyped subcommand and exits 0.
- **`todomux show` only reads, and what it prints follows the app**: dates and numbers through the
  app's own code (`values.Show`, `number.Text`), and colors from `widget/render.go`, in
  the app's theme, all of them chosen in `appLooks`. Whether stdout is a terminal, how wide and in
  what colors, comes from `Environment.Terminal`, so tests pretend any.
- **Asking the terminal for its background holds nothing up.** The app draws its dark theme until
  the answer comes. `show` has to wait, so it asks only when the colors it prints depend on it, with
  a second question that every terminal answers, so that one without an answer to the first costs no
  time, and for a second at most. It takes the answer off the terminal, and never asks from the
  background, which would stop the process.
- **No text of the user's reaches stdout or stderr unclean**: `oneLine` (or `clean`) takes terminal
  control sequences out, and `writeJSON` escapes them.
- **A message marks each shell command it names with backticks** (``run `todomux serve restart` ``),
  whichever surface shows it: shell commands only, never keys, config keys, paths or values, nor
  "todomux" as the app's name. The CLI prints the command in single quotes (`cli.quoted`, where
  errors and notes are printed, piped too); the app draws it in the accent color, the message's
  own color going on after it, in the footer and every dialog (`widget.Message`, and
  `widget.MessageLines`, which wraps and measures without the marks, or `widget.WholeWordLines`, which
  breaks at spaces only, for text with paths in it); MCP passes the backticks through. Help text is the CLI's alone and is written with the single quotes: a raw string can't
  hold backticks, and pflag takes them in a flag's usage to name its value. Messages from Go, goose
  and cobra stay as they are. `TestCommandsInMessagesAreMarked` catches the usual unmarked ones.
- **`show --json` is a format of its own**, documented in the README, never the network format. From
  0.1.0 on it only gains fields, except in a release marked as breaking.
- **Only the app and `todomux serve` make a database at a path the user chose** (`--db`, `db` or
  `TODOMUX_DB`), which may be mistyped. Any other command says `no database at PATH`, exits 1
  (`todomux mcp` goes on, and tells the assistant) and makes nothing, directories included.
  At the default path `add` and `mcp` make it too, and `show` prints what it would for an empty one
  without making it. A command says which with the `whenMissing` it gives `withService`.
- **Completing a name never makes a database, prints an error or takes over 2 seconds**: it then
  offers nothing.
- **`todomux serve` never takes the token as a flag** (it would show in shell history and process
  lists), listens on this machine only (`127.0.0.1:8636`) unless `--listen` says otherwise
  (`serve install` recommends every private network), and takes its address before it opens the
  database. An address that means every network (`:8636`, `0.0.0.0`, `::`) is refused wherever one is
  given or was installed, since it would take in public ones unnoticed (`refuseEverywhere`). One
  public address, named on purpose, is accepted, and `serve`, `serve install` and `serve status` say
  that the internet can reach it.

- **`todomux mcp setup` and the app's dialog show one text**, `cli.assistantSetup`. It changes no
  other program's files, never holds a secret, and carries what an assistant's todomux wouldn't
  have by itself (flags and environment variables), then reads the configuration that way to check
  that it leads to the same tasks. Where it can't, it is an error that says what to do.

## Behaviour decisions

Product rules the maintainer chose or approved. Change one only with their say-so.

- **Nothing asks before quitting.** Everything saves as it happens: `q` and `ctrl+c` quit at once
  from the canvas, and `esc` cancels or closes but never quits. Changes still being saved are the exception
  (`Model.quit`), as they take a while on a server, and those made during a long paste wait for it: quitting
  waits for all of them, undos included, and the footer says so. If one fails the app stays open and says
  why until the next key, whatever finishes meanwhile (`Model.keepReason`). The lines of a paste that
  weren't added are then back in the field, as is what was typed when the connection was lost; a single
  typed task that can't be added for another reason isn't. The app stays open as well to ask a question
  that was still being prepared, such as one that counts what deleting a column loses, and opens the
  window it is from again if that has closed. Quitting again doesn't wait, and the command then says that
  not everything was saved.
- **`q` and `ctrl+c` quit from the canvas only**, in both keymaps. In a window, and in a widget's menu
  such as a Table's column menu or an option picker, they do what `esc` does there: stop an attempt,
  clear a search, go back a step or close. In a text field, on the canvas too, `ctrl+c` cancels
  (`TestCtrlCInTextFields`), dropping what was typed in a text of several lines, and `q` is text. A
  Table's resize mode, a selection of tasks and an empty widget's lists are the canvas's own, so there
  they quit. The Server
  connection dialog of a launch without a canvas has nothing under it, so from its menu they quit.
  Commands that say quit (**Quit** in the palette, `:qa`) do so from anywhere. The keys are bound to
  `app.quit` in the `keymap.Base` context, which only those places have, and to `app.cancel` in Global;
  so a `keys` entry for `app.quit` quits from there only. `TestQuitKeysGoBack` tries every window and
  menu: a new one gets a line in its `quitPlaces`.
- **While the server can't be reached, everything stays on screen and nothing can be changed.** The
  footer's right end says `disconnected, retrying` for as long as it lasts; the rest of the
  footer gives up the room and nothing else moves. Moving, searching, zooming and the Settings menu
  work; an action that would change something, or open what has to be read first, says why it can't.
  Update todomux is the one exception: it changes only this machine, so its question can still be
  answered.
  A field already open stays open and can be typed in, and saved once the server is back; a text
  area with changes doesn't close until then, or `esc` would lose them; only `ctrl+c`,
  which is there to drop them, closes it. A server that refuses todomux (its token or version) shows
  `✕` and the reason instead, and is not retried.
- **What the footer has to say comes before the canvas tabs**: a message in full, a pending
  sequence, a question's answers, or else `? help`. When the tabs would leave no room for it, only
  the open canvas's tab is drawn, its name cut short if it must be, and then none (`fitTabs`).
- **A server that can't be used at launch opens the Server connection dialog** over an empty screen
  with the reason, and the app never falls back to this machine's tasks by itself. Quitting there
  leaves the config alone and exits 1 with the error. Without a terminal, and for commands such as
  `todomux add`, it is an error at once, with what to do about it. A bad `server` in the config file
  counts as one; a bad `db`, `token` or `TODOMUX_SERVER`, and a config file that isn't JSON, stop
  startup.
- **The Config problems window** opens over the canvas at every launch while something in the config
  file or the environment is ignored, after the Server connection dialog if that comes first, and
  never later in a session. It lists every problem with what is allowed and what is used instead.
  `esc` or `enter` closes it and changes nothing. `d` or `delete` (`dd` or `delete` in vim) removes the
  lines it lists from the file, and nothing else ever does; a line put right meanwhile stays. A variable
  is listed by its name and can't be removed, so `d` isn't offered for variables alone. Warnings come
  last, under a heading of their own, and can't be removed either; they too open the window.
- **A change whose fate is unknown "may not have been saved"**, and is never made again by itself.
  A new task's draft stays open, saying to check first, and if the task turns out to have been
  added, the draft moves below it and the footer says so; `u` then takes that task back too.
- **Deleting a task, view, canvas, collection or column moves it to the Trash for 30 days**, and
  the footer offers `u to undo`. Tasks, views and canvases go without a question. Collections and
  columns ask, with counts of what goes with them, in words that don't suggest the loss is final.
  Undoing the delete of the open canvas opens it again.
- **`u` goes back through what this window did, in the order it was done, since it opened**: edits of a
  task's title, body and values, toggles, added tasks, puts, and deletes of anything. It undoes nothing
  else: no change to a column, view, canvas, collection or setting but its delete, and nothing another
  window, machine or assistant did. One saved field or toggle is one step, as is toggling the
  selected tasks, or adding the lines of one paste; what failed or changed nothing is none. It works wherever the task is, shown or not,
  leaves the cursor on its task, and the footer
  names the value and the task (`Undid Status of "Milk"`). Undoing an edit puts back that value alone. If
  it isn't what the edit left there any more, or can't be put back, as its option, column or task has
  gone, nothing changes, the footer says why, and the next `u` goes to the change before. Of several tasks
  toggled together those that can be are put back, and the footer says which weren't. An added task
  goes to the Trash, with what was edited in it since. Redo (`ctrl+r`, in both keymaps) does again what `u`
  last took back, with the same check, until anything else is changed in this window.
- **`p` and `P` in the vim keymap put the tasks last copied or deleted below or above the cursor's**:
  copies, with all their values as they are then, or the deleted tasks themselves, out of the Trash. The
  cursor goes to the first of them. In a view without a sort they go there in the collection's order of
  tasks; a view that sorts places them, and the collection's order is left alone. They go only into their
  own collection. With nothing to put, in another collection, or when all of them have been deleted or
  have left the Trash since, the footer says so and nothing changes; when only some have, the rest are
  put. Undoing a put moves copies to the Trash, and moved tasks back there, to be restored where they
  were first.
- **The Trash is one overlay**, opened from the palette and the manager's last row: everything
  deleted, newest first, with its kind, its collection and the days left. `enter` restores, `d`
  (`dd` in vim) deletes for good and `E` empties it; both of those ask, with counts. What was deleted from a
  collection earlier shows only while the collection isn't there itself.
- **What can't be restored confirms**, stating consequences with counts of what is actually lost:
  retyping a column, turning off its time of day, and deleting an option, status or category count
  the tasks of the whole collection, not only the view's, that lose a value, time or status
  (`widget.ConfirmLoss`, which counts a deleted column's too). Deleting a status or category that a
  Done when names also says that it turns off "Done when", for the collection and for how many views,
  and that alone makes merging a category into another ask. Turning off a time of day no date has
  asks nothing. During a y/n confirm only yes, no and cancel act, and
  the keys that quit cancel.
- **First launch makes an `Inbox` collection, an `Inbox` Checklist view and a `Main` canvas showing
  it**, with no sample tasks. The first `todomux add` makes the same (`todo.CreateFirstCanvas`)
  before it adds its task, unless `-c` names another collection, which fails; `todomux serve` makes
  nothing. If collections exist but no canvas does, `Main` opens with an empty widget. There is
  always at least one canvas in the app. If there are canvases but no collections, those being in the
  Trash, `add` makes only `Inbox` and its view, and leaves the canvases as they are.
- **Lists of things the user made** (collections, canvases, views, columns, options, statuses, a view's
  sorts and conditions) take the same keys on the row under the cursor: `a` (`o` in vim) adds (`item.add`),
  as a last `+ New <thing>…` row does; `r` renames (`item.rename`); `d` and the `delete` key delete
  (`item.delete`; `dd` and `delete` in vim); `shift+up`/`down` (`K`/`J` too in vim) move, where the order is
  the user's to set; and `enter` does the row's main thing, which the footer names. Only a status differs:
  `a` adds one to the cursor's category, and the last row adds a category. What is made keeps to creation
  order where it has no order of the user's own (a collection's columns, whose order is each view's). Tasks
  have actions of their own (`task.add`, `task.delete`), with the same keys for deleting. A list for
  choosing one, such as an empty widget's, only chooses.
- **The canvas picker** lists the canvases, then `+ New canvas…`. `enter` opens the canvas under the
  cursor; `r` renames any canvas, open or not, in its row, and the picker stays. `a` and the last row ask for
  a name in that row and then open the new canvas, closing the picker, as `ctrl+w c` does.
  `shift+up`/`down` move the canvas under the cursor, which stays on it; under a search, past the next
  one that shows.
- **Canvases have the user's order**, the same for every client, and every list of them follows it: the
  tabs, the picker, next and previous, a count before `gt`, the palette, `list_canvases` and the CLI's
  names. `ctrl+w [` and `ctrl+w ]` move the open canvas one place left or right, in both keymaps; at an
  end they do nothing. A new canvas goes last, and one restored from the Trash goes back to its place.
- **Collections have the user's order** likewise, and every list of them follows it: the manager, the empty
  widget, View settings, the palette, `list_collections`, `todomux show` and the CLI's names, which shells
  are told not to sort. `shift+up`/`down` in the manager move the one under the cursor, as in the canvas
  picker. A new collection goes last, and one restored from the Trash goes back to its place.
- **A collection's views have the user's order** likewise, and every list of them follows it: Collection
  settings, the empty widget, the palette, the task page's "Shown in", `list_views`, `todomux show` and the
  CLI's names. `shift+up`/`down` in Collection settings move the one under the cursor, never out of the Views
  section. A new view goes last, a duplicate right after the view it copies, one moved to another collection
  last there, and one restored from the Trash back to its place. A locked view moves too: its place belongs
  to the list.
- **View settings save on every change**, with no Save button, so every widget showing the view
  follows live. Duplicate view switches the widget it was opened from to the copy.
- **A Settings change is written before it applies, and rebuilds every widget** (cursors reset).
  Other open windows follow within a second or two, as they do an edit of the file, and keep their
  cursors. The Settings overlay lists each setting by
  its name ("Week starts on"), not its config key; the cursor row shows the key faint after the
  values, and a value forced from outside the file says what sets it ("set by TODOMUX_…").
- **A row that picks one of several choices steps with `←`/`→` (and `h`/`l`)**, going round at
  the ends, as well as with its `enter`/`space`: every Settings value (a theme's `enter`
  opens a list instead), and in View settings Show as, a Checklist's Wrap (Up to N lines asks for
  N), a Number view's Aggregate, Column and Style, and the filter's AND/OR. A new such row takes
  `keymap.PrevChoice` and `NextChoice`.
- **The list of themes previews**: moving in it draws the whole app in the theme under the cursor,
  the canvas behind it in full color, whichever theme is in use. Nothing is saved before `enter`,
  `esc` goes back to what the config file says, and a change of the file goes on underneath. `▾`
  marks a setting that opens a list.
- **Help aligns** each help column's descriptions in one column across its sections, and lays out
  in as many columns as fit side by side (up to 4) while that makes it shorter and it is taller
  than half the screen. `/` searches it as the command palette does: every word typed matches
  a binding's description, keys or heading fuzzily, its letters in order within that one field,
  best matches first, and `up` and `down` scroll it while typing. The search line is always drawn, so searching never resizes the box.
- **Popups keep one height while open**: Collection settings, View settings (its pickers
  included), Settings, the command palette, the canvas picker and the manager open as tall as
  the centered task page (the canvas less 2 lines above and below) but at most 20 rows, borders
  included, so a short menu doesn't sit in a mostly empty box on a tall screen. They never grow
  or shrink as rows are added, removed or narrowed, and scroll what doesn't fit; width is
  unchanged. Help keeps the height it has unsearched; confirms and the canvas name prompt stay
  as small as their content.
- **Zoom is never saved**; focus moves, splits and closes end it, and resize does nothing while
  zoomed. `ctrl+w =` keeps it, and evens the sizes underneath.
- **`ctrl+w =` divides every split of the canvas in half** (`layout.EvenOut`), whatever is on either
  side: of three widgets side by side, the one split first gets half and the others a quarter each.
- **A click on a row of any list moves the cursor there, and a double click does what `enter` does on
  it**, in a widget and in a window alike, but for tasks, whose title opens the task page. It does
  nothing on a heading, while a name or value is typed, or outside an open window or picker, which
  stays open.
- **Scrolling**: a list that overflows shows a scrollbar in its frame's right edge and its position
  ("11–61 of 120") in the top-right corner, per `scroll_indicator` (default both) and
  `scrollbar_size` (default thin); neither shows while it fits. The wheel scrolls the widget under
  the pointer (or the open overlay or help, wherever the pointer is) a line at a time, without
  focusing it or moving its cursor; keys move the cursor and the list follows it. Dragging the
  thumb or clicking the track scrolls too, without focusing; on a border shared with a neighbour
  the scrollbar wins over the divider, which the neighbour's side still grabs. When the top edge is
  short the name is cut short first, down to 8 cells, so that a long one never hides the task count.
  Then the detail goes, the zoom flag and the position, which ends in the count too. Content
  wider than its body (a Table) has a scrollbar in its bottom edge too, shown when
  `scroll_indicator` shows scrollbars.
- **A widget's title is its view's name only** (or its title override), with the detail (a task
  count) at the right: no view type in it, and nothing in it opens View settings; `v` does.
- **The manager lists collections only** (`M`), in the collections' order, each row
  `Work   48 tasks · 7 views`, then `+ New collection…` and the Trash with how many things are in it.
  `enter` opens the collection's
  Collection settings over the manager (`esc` comes back to it); `r` renames, `d` deletes, `shift+up`/`down`
  move and `a` on any row names a new one. It
  has no tree or folding, and `/` finds collections only: finding a view by name across collections is the command
  palette's job ("Show view: …").
- **Collection settings has the collection's "Done when"**, third after the name and "Browse
  tasks", in View settings' words and with its picker, `picker.DoneWhen`
  (`internal/tui/picker` holds the list both pages choose from). A new view, and one moved to another
  collection, starts with it; changing it changes no view there is.
- **Collection settings lists the collection's views** in a Views section under "Browse
  tasks", in the user's order: each with its type and the canvases showing it, or a faint `unused`
  when no widget does, then `+ New view…`. `enter` on a view puts it in the widget the page (or
  the manager under it) was opened from, when there is one, and closes back to the canvas; `r`
  renames, `d` deletes and `shift+up`/`down` move it. `+ New view…`, or `a` on a view, asks only for
  the type and makes a view named after the collection (plus its type unless a Checklist, a
  number added when taken), which the cursor goes to; it fills no widget. Anywhere else on the page
  `a` adds a column. `enter` on a column renames it, as `r` does, and `o` (`go` in vim) opens its options
  or statuses, or for a Date column how its past dates look.
- **The empty widget picks a collection, then a view.** "Choose a collection" lists every
  collection (those with no views too) with its view count (`Work   7 views`), then
  `+ New collection…`, which asks for a name, makes the collection and goes straight to its
  first view's type. "Choose a view of Work" lists that collection's views with their types,
  then `+ New view…`, which asks only for the type. `esc` goes back a step. View
  settings doesn't say where the view is shown; deleting a collection still
  says how many widgets it empties.
- **The task page** opens with `o` on a Checklist or Table row, or by double-clicking a task's
  title, as an overlay over the canvas; `esc` closes it. `d` (`dd` in vim) or `delete` deletes the task
  and closes the page to what it was opened from; undoing that doesn't open it again. It lists the title, then every custom
  column of the collection in creation order (hidden ones included), values wrapped in full; then
  under a faint "Info" heading, labels and values dimmed and skipped by the cursor, Created,
  Updated and "Shown in"; then the body under a heading of its name, as wide as the page (the last
  field). It edits each field in place with the Table's editors. It has three sizes, each a fixed
  height that scrolls rather than growing with the page: centered (100 wide, centred, the canvas's
  height less 2 lines above and below), side (a panel the canvas's
  height docked to its right third, at least 40 wide) and full (the whole canvas). `z` on the
  page cycles them in that order; the size holds for the session, and `task_page_size` (default
  centered) is where each launch starts and changes it at once from Settings. A Text field edits in a text
  area: `enter` breaks the line, `ctrl+s` or `esc` (from normal mode, where there are modes) saves (it
  never discards what was typed), and
  line breaks left at the end are dropped. A Table cell shows a Text value's first line with ` …`
  after it when more follow, unless its column wraps; editing such a cell, or any cell of the
  body, opens the task page on it, and moving to the next cell skips it. A faint ` ≡` follows a
  task's title in Checklists and Tables when its body isn't empty. Collection settings lists the
  body's default last in "New tasks start with", edited in a text area as on the task page.
  Its option pickers are the Table's, drawn its own way.
  "Shown in" names, comma-separated and wrapped only between names, the collection's
  Checklist and Table views whose filter includes the task now (`Service.MatchingViews`, testing
  the one task, never re-running each view's query), each on no canvas followed by a faint
  ` (not on a canvas)`, or a faint `no view`; Number views are left out (they count tasks but
  never show them). It follows edits, view and canvas changes live.
- **The collection browser** shows every task of a collection (`Service.QueryCollection`) in a
  large overlay: the canvas less 2 cells each side and a line above and below (large), or the
  whole canvas (full), toggled by `z` for the session and started from `browser_size` (default
  large), titled
  `<collection> · all tasks` with the task count at the right, as a Table with no filter, in the
  collection's own order of tasks, every custom column shown (hidden ones too), then Created and Updated, and no
  body column (the faint ` ≡` marks one). It opens from the "Browse tasks" row under the name in
  Collection settings, over it (`esc` goes back), or from the palette ("Browse tasks: Inbox"),
  when `esc` closes it to the canvas; it has no key of its own. Its layout is fixed: `<`, `>`, `=`,
  resize mode and `v` say so, dividers neither light nor drag, and the column menu keeps only the
  collection's items (add, rename, options or time, delete). Cells, `space`, `a`, `d`, `o` (the
  task page over it) and the mouse work as in a Table widget, and it follows changes live; it
  closes when its collection is deleted.
- **`/` searches the tasks of a Checklist, a Table or the collection browser**, narrowing the rows
  as you type, in the view's order; nothing is saved. Every word typed must match, in any order and
  ignoring case, each in any column: as a straight run anywhere, or as letters in order within one
  word from its first letter (`appt` finds "appointment", `ten` not "patient"); a word with
  punctuation only as a straight run. This is deliberately not the palette's `fuzzyScore`. It reads
  the text as displayed of the columns shown (a Checklist's titles only), the whole value however it
  is cut short; never a hidden column, nor a checkbox (`x` would find every ticked task). While
  there is a search, a `/ dent appt` line tops the body and the count reads "2 of 14 tasks"; matched
  letters are in the accent color (underlined too in a Table's cursor cell, which is in that color
  already, and in an option's label with a color), and the `…` is when the match is cut off. Columns
  keep their widths as it narrows. While typing, `up`/`down` move the cursor, `enter` keeps the
  search (closing an empty one) and `esc` clears it, as `esc` on the rows does, before it closes the
  browser; `/` reopens it with its text; the mouse works on the rows throughout. The cursor stays on
  its task while that matches, and else goes to the first match; clearing keeps it on its task. `a`
  clears the search first. A task edited so that it no longer matches stays, not counted, until the
  cursor leaves it or the search changes; a ticked one lingers as without a search. Each widget has
  its own search, which survives focus moves, canvas switches, Settings and View settings changes,
  and ends when cleared, when the widget shows another view, or on restart.
- **In the vim keymap `/` searches in place**: every task stays, the matches are highlighted by the
  same rule, and the count reads "2 matches in 14 tasks". While typing, the cursor goes to the first
  match from its row on, round the end, and `esc` takes it back (to the search before, too). `/`
  opens empty, and `enter` on an empty one goes on with the search before it. Then `n` and `N` go
  from match to match, in a Table to the task's first matching cell, with a count too; `esc` or `:noh`
  clears the search and leaves the cursor. The match under the cursor has its own look
  (`widget.CurrentMatch`). Adding a task keeps the search. Pickers, help, the palette, the Trash and
  the other lists that aren't of tasks still narrow, and have no `n` or `N`.
- **`/` searches the lists of what the user made** too, by the same rule and in both keymaps: the manager,
  the canvas picker, the empty widget's collections and views, Collection settings, the Trash, and View
  settings' lists of collections, of columns, of what can mark tasks done and of a condition's options, the
  editors of a column's options and statuses, wherever they open, and a default's options and statuses.
  It reads names, and types and kinds where the list shows them, never counts. Letters are the list's
  own keys until `/` is pressed. While typing, `up`/`down` move the cursor, `enter` keeps the search and `esc`
  clears it, as `esc` on the rows does, before it closes anything. Rows that aren't data (`+ New
  collection…`, the manager's Trash, "None", Collection settings' name) stay whatever is typed, and the
  defaults of new tasks go with their columns. The cursor stays on its row while that matches, and else goes
  to the first match. Adding something ends the search; what is renamed so that it no longer matches stays
  until the cursor leaves it. In a window the search line is always there, naming the key (`/ search`), so the
  rows never shift as a search opens; the empty widget has it in the blank line under its heading, only
  while there is a search. Settings is searched too, by the settings' names, not their values. Fixed choices
  (themes, colors, types, operators, Wrap) have no search.
- **A category that matches shows with all its statuses, and a status that matches under its category**, in
  the editor of statuses. The cursor goes to what matches, not to a category that only shows for a status. A
  default's statuses are found by their own names alone, as a category can't be chosen there. What is ticked
  for a Multi-select's default stays ticked, and is saved, when a search hides it.
- **Moving an option, a status or a category under a search takes it past the next one that shows.** A status
  keeps to its category for that: past the last that shows there it goes into the neighboring category, shown
  or not, and stays in sight until the cursor leaves it.
- **`enter` on a blank name or title keeps the field open and says that it can't be empty**
  (`widget.EmptyCmd`). A blank value, and a Number view's blank title, clears it, and a new task's blank
  draft ends adding.
- **In the vim keymap text that holds a value opens in insert mode: `esc` goes to normal mode, `esc` there
  saves and closes, and `ctrl+c` drops what was typed from any mode**: a title, a cell, a name, a filter's
  value, a body. Editing what a task has with `e`, or `enter` on its page, opens it in normal mode at its
  start instead, unless it is blank: `i`, `a` and `cc` are there for typing at once, so there is no setting
  for it. `enter` saves one line from either mode. `j` and `k` (and the arrow keys) in normal mode of one
  line save as `esc` does and go on to the row below or above, with a count that many, so that a list and
  its fields read as one; a name asked for with no list around it stays. Search, prompts, the palette and
  the pickers' filters have no modes. The footer's right end names the mode, so nothing moves when it
  changes. With `vim_modes` off the first `esc` saves and closes. A blank name or title leaves the one there
  was, an empty new task isn't added, and text that isn't valid keeps the field open with its error. Fields
  that ask for something new (`keymap.Prompt`) cancel on both. In the standard keymap either key drops what
  was typed, but in a text of several lines `esc` saves there, and `ctrl+c` leaves the text as it was.
- **Vim commands typed in full in the palette come first there** (`vimCommand` in `palette.go`), in
  the vim keymap only: `q`, `wq`, `x`, `qa`, `wqa`, `xa`, `w`, `sp`, `vs`, a row's number, `noh` and
  `h`. Anything else searches. As in Vim, `q`, `wq` and `x` close the focused widget and quit only
  from a canvas's last one, and `qa`, `wqa` and `xa` always quit. Closing a widget asks, unless the
  command ends in `!`.
- **`ctrl+w q` in the vim keymap never quits**: a second one, or `ctrl+w c`, while it asks about closing
  the widget, is a yes, and in any other window it does nothing.
- **`ctrl+w <`, `>`, `-` and `+` in the vim keymap size the focused widget itself**, whichever of its
  sides can move; `ctrl+w shift`+arrows move a divider in their direction, as in the standard one.
- **Typing in an option picker filters its options** (Select, Multi-select and Status values, in a
  Table's and the browser's cells and on the task page: one `optionpicker.Picker`, which each
  draws from its `FilterLine` and `Lines`), with no `/` first: letters are text and the arrow keys,
  `home` and `end` move the cursor. A label matches by the rule `/` searches tasks by
  (`search.Query`). Options keep the column's order and the cursor goes to the best match: the
  whole label, then one starting with what was typed, then words that start with it, then
  straight runs, then skipped letters (`Query.Score`), the first of equals. With nothing typed
  `space` toggles, `enter` chooses and closes (a Multi-select saves) and `esc` closes without
  saving; with text typed `space` is text, `enter` chooses and closes (a Multi-select toggles the
  option and clears the text) and `esc` clears the text, the cursor staying on its option. So
  tagging Urgent and Home is `urg` `enter` `hom` `enter` `enter`; choices the filter hides are
  saved too. The last row, `+ New option…`, turns into a field for the label; with text typed that
  is no option's label, ignoring case, it is `+ New option "follow up"` and adds that at once, the
  cursor going there only when nothing else matches. A Status's picker adds none: it hides a
  category none of whose statuses match, and says "No options match" when none do. The filter
  line, "type to filter" until something is typed, is always drawn under the title (above the
  options on the task page), and the list keeps its height as it narrows. In a Table the picker
  is at most as tall as the table's body: a longer list scrolls under the title and filter line,
  with the scrollbar and position in the picker's own border, the table's staying in the
  widget's frame, and the wheel scrolls the list. Options changed
  elsewhere keep the text, and the cursor on its option while that matches.
- **An option's or status's color is the color of its label's text**, with no background or dot, in Table
  cells, the collection browser, the task page, the option picker, the option and status editors and
  the defaults; filters, Done when, messages and questions stay plain. A Table's done rows are faint
  throughout and its cursor cell keeps the cursor's look. A new option gets the color its column uses
  least, a new status its category's, so that a column is colored without anyone choosing; what was there
  before colors stays plain until someone gives it one.
- **Past dates are shown as overdue only in a Date column set to** (`todo.Column.Overdue`, off for every new
  column), and never in Created or Updated. Overdue goes by the day, with a time of day too, and a done task's
  date never is: by the view's Done when, else the collection's, which also decides in the collection browser;
  with neither every past date is. The task page goes by the view it was opened from. Tables, the browser, the task
  page and `todomux show` color it; the looks of a done row, of the cell under a Table's cursor and of what a
  search matched win over it. Today and coming dates have no color, and defaults and filters stay plain.
- **`c` in the option and status editors opens the list of colors** (`option.color`, on an option or
  status only), in place of the page or menu, on the color it has; `enter` saves and goes back, `esc`
  only goes back. The option picker shows colors and never changes them.
- **The command palette** opens with `:` from any widget or an empty canvas (never inside a
  text field) as a centred overlay: a search field over a list filling the box, which
  narrows as you type: every word, in any order, ignoring case, a word matching when its letters
  appear in the entry's name in order (`browse wrk` finds "Browse tasks: Work"). Better matches
  come first (letters together, at the start of a word, early in the name; `fuzzyScore` in
  `palette.go`), ties in the order below. The matching is written by hand, no library. It lists the focused widget's
  actions (its own first, then the canvas's and global ones; each key faint on the right, as
  rebound), each canvas ("Canvas: Work"), each collection ("Collection settings: Groceries",
  "Browse tasks: Groceries") and,
  when a widget is focused, each view ("Show view: All work", which replaces the focused
  widget's view, empty widgets included). `enter` runs the entry, `esc` closes, `up`/`down`
  (`ctrl+p`/`ctrl+n`) and `pgup`/`pgdown` move; collections and views follow changes made
  elsewhere while it is open.
- **`y` copies what the cursor is on** to the system clipboard over OSC 52 (`tea.SetClipboard`, so
  it works over SSH and through tmux or Rex where they pass OSC 52 on): a Checklist task's title,
  the focused Table cell, or the task page field under the cursor (the whole body on the body),
  as text the way it is typed, line breaks included. The footer says "Copied Title" (the column's
  name), or "Due is empty: nothing copied". Help lists `shift+drag` beside it for selecting text
  while the app captures the mouse (option in iTerm2). Several cells at once aren't copied. In vim
  `yy` does this, and with a count or a motion copies the titles of the tasks covered, one a line
  ("Copied 3 tasks"), as `y` on selected tasks does in both keymaps.
- **`x` (`gx` in vim) opens the first link of the task under the cursor** in the browser, in a Checklist, a
  Table, the collection browser and the task page (`widget.OpenLink`). It looks in this order: the cell or
  field under the cursor, the title, the Text columns in the collection's order, those the view hides too,
  and the body. **Only an address that starts with `http://` or `https://` is ever opened**, whatever the
  case, as an assistant or another machine can write a task's text; `internal/tui/link` says where one
  starts and ends. It goes to the opener (`xdg-open`, or `open` on a Mac) as one argument, never through a
  shell. The machine the app runs on opens it, also when the tasks are on a server or the server can't be
  reached. Over SSH, or with no browser to open (`browser.Opener` is nil), the address is copied over OSC 52
  instead. The footer names the address, or says that the task has no link, or why the opener failed; the
  app never waits for the browser. Only `main.go` gives the app the real opener (`tui.WithLinkOpener`), so
  no test can start a browser.
- **`s` (`V` in vim) selects tasks** in a Checklist, a Table and the collection browser
  (`widget.Selection`): the rows from the one it was pressed on to the cursor's, whichever way the cursor
  goes and with whatever key, count or click. It is what lies between the two, so a task that arrives
  there from elsewhere is in it, and one that leaves the view is out; when the cursor's own task goes, the
  selection shrinks to what is left of it. The mouse starts one too, by dragging from a task to another
  row, with the cursor following the pointer's height alone; moving within the row pressed starts none,
  nor does a drag from a checkbox, which the press ticks. With tasks selected a drag, also from a checkbox,
  extends the selection. Held past the top or bottom edge of the rows the pointer scrolls the list,
  faster the further out it is: 20 rows a second for each line, up to 100. Letting go keeps the
  selection. `shift+click` and `shift+drag` stay the terminal's, for selecting text. In one, `d` (one `d` in vim too)
  deletes the tasks and `y` copies their titles, whatever the column, and both end it; `space` ticks them
  all, or unticks them when all are ticked, and keeps it: the Checkbox column under a Table's cursor, else
  what the view's "Done when" says. `esc` or the key that started it ends it and does nothing else, before
  `esc` clears a search or closes the browser. It ends too when the focus, the canvas, the widget's view or
  that view's settings (a column's width is one) change, when a search starts, and when the task it started
  on goes; help and the command palette leave it, and the palette's delete, copy and toggle act on it.
  Adding, editing, opening and putting tasks, and opening a link (`Action.ForOneTask`), do nothing meanwhile,
  and the footer says which key ends the selection. The selected rows all have the background of the
  cursor's row, which has a `›` in the margin, and the footer's right end counts them ("3 selected").
- **A locked canvas or view is refused, not asked about, before anything opens or a drag starts**, in the
  footer, which names it and says how to unlock it (`Env.Locked`, `Model.refuseLayout`). "Lock canvas"
  and "Lock view" in the command palette, "Unlock …" once locked, act on the open canvas and the focused
  widget's view; both are actions without a key. A locked canvas still allows focus, zoom, search, moving it
  among the canvases, and everything about its tasks and its views' own settings. An empty widget on
  it can't be filled. View settings of a locked view opens to be read, with how to unlock it in its first
  row, and only "Duplicate view" works there: the copy isn't locked, and on a locked canvas the widget keeps
  the view it shows. The column menu refuses what changes the view and does what changes the collection.
- **A padlock marks what is locked** (`widget.LockName`), after the name in the tabs, the canvas picker, widget
  titles and Collection settings; a name cut short keeps it. The app may count
  on a Nerd Font, as this mark does, and the README says so. An icon is written as a `\u` escape in
  code, is one cell wide and has a space after it, as some of these fonts draw it wider. What the
  commands print needs no such font.
- **The last canvas is remembered by name in the state file**, not by ID and not in the database;
  a broken state file is ignored.
- **Two windows on one canvas stay in step**; the last save wins, except that a divider drag in
  progress ignores changes from elsewhere until it is released.
- **Filters**: text and labels match ignoring case without trimming; negative operators ("is not",
  "has none of") match empty values; a relative range such as "past 7 days" includes today, and
  ranges work only with "is within". Storage and compute support nested groups; the UI builds flat
  AND/OR filters.
- **Sorts**: empty values go last in both directions, the final tie-break is the collection's own order of tasks, and a
  Checkbox sorts unchecked first. Sorting from the Table's `m` menu makes that column the first key
  and keeps the rest as tie-breakers.
- **Changing a column's type never converts values**: it clears them and drops filters and sorts
  on the column, after a warning.
- **Column order belongs to each view**, not the collection; the collection settings page lists
  columns in creation order.
- **Table layout**: columns keep their own widths and the last column takes whatever is empty to
  its right in the current view (all the spare space when the table fits, the gap left after
  scrolling to the end when it doesn't); its own width is the least it takes. Title is automatic
  within 20–40 cells. A view may pin a leading run of columns, like a spreadsheet freeze
  (`View.Pin`, the run's last column): pinning a column from the column menu or View settings →
  Columns (`p`) pins it and every column to its left, pinning a pinned one unpins them all, and
  column order never changes for it. New views pin nothing. Deleting the pinned column moves the
  pin to the column before it; the last column shown always scrolls. Pinned columns stay at the
  left edge with a heavier divider after them in every `table_dividers` style, and take at
  most half the pane, so at least half is left to scroll in: beyond that the widest of them is
  cut short with `…` first, a cell at a time, down to 12 cells, and only then are they left out
  from the right (the first one alone is cut to what there is). The other columns scroll sideways a whole column at a time, at most one column per
  80ms each way however many wheel events arrive (a notch or swipe sends a burst); keys and
  resizing bring the cursor's column into view, while the wheel, trackpad, shift+wheel and the
  bottom-edge scrollbar scroll without moving the cursor. The scrollbar and the markers count only
  the scrolling columns: `‹N` before the first scrolling column's name (which is cut short at its
  end, not hidden; with nothing pinned it takes the margin too), and `N›` at the header's right
  end count those out of view on each side, per `column_markers` (default on). `table_dividers`
  is `full` (default: bars the full height, a line under the header only), `header`, `grid`,
  `underline` or `stripes`. `table_lines` is `fitted` (default) or `plain`, below.
- **A Table's lines are at the edges of their cells** (`lineSet` in `table/view.go`): dividers at
  the left edge, the rule at the bottom edge, so that the highlight of the cell under the cursor ends
  at them without covering them. Where they cross they are Symbols for Legacy Computing, which some
  terminals can't draw: for those, `table_lines` `plain` has ordinary box-drawing lines, which the
  highlight runs past by half a cell. The `grid` style always has those, as a rule at the edge is too
  heavy between every two rows.
- **Wrapping**: a Title, Text or Multi-select column can wrap its long values, per view (its
  column entry's `Wrap`, `todo.ColumnType.Wraps`): Off (the default, cut short with `…`), Full,
  or Up to N lines (N typed, 2–20, the last line cut short with `…`). It is chosen from the
  column menu's Wrap item and View settings → Columns (`w`), both a list of Off, Full and "Up to N
  lines…" whose cursor starts on Full while wrapping is off, so turning it on picks Full; a
  Checklist's View settings has one Wrap row for its titles. A wrapped Text value shows its line
  breaks. Words break at spaces as the task page's text area breaks them, mid-word only when a
  word is longer than the line. A row is as tall as its tallest wrapped cell, counting columns
  scrolled out of view, so scrolling sideways never changes row heights; a Table cell being
  edited keeps the row's height, and a Checklist title being edited takes one line. Rows still
  scroll and move the cursor one at a time, and a click on any line of a row picks it. The
  position counts rows ("34 tasks · 1–28 of 34": every row at least partly shown, of all rows),
  so it doesn't change with the width; the scrollbar's thumb measures lines. Divider styles are
  unchanged: the underline style underlines a row's last line, stripes shade all of a row's
  lines. Retyping a column to a type that doesn't wrap turns its wrap off in every view.
- **Column widths belong to each view** and save as they change. Every way of resizing moves the
  column's right border, and the columns after it shift: `<` and `>` change the cursor's column
  by one cell from its own width and `=` makes it automatic; dragging a divider (lit while hovered
  or dragged, from the header or any row, the header only in the `header` style) follows the
  mouse exactly, the table not scrolling meanwhile; double-clicking one makes its column
  automatic. The last column has no divider. A pinned column resizes from the width it is drawn
  at; widening it past half the pane takes the room from the widest other pinned column (down
  to 12 cells, saving that one's width too), and when there is none left the footer says
  "Pinned columns are at half the width". Dragging a pinned border at the half widens the
  column by as much as the mouse moves, the border before it moving instead. Resize mode, an action unbound in the standard
  keymap, resizes the cursor's column with `←`/`→` (`shift` for 5), `tab`/`shift+tab` for the
  next or previous column, `=` automatic and `enter`/`esc` to leave, naming the column in the
  frame. A width set by hand is at least 3 cells, with no upper limit (the table scrolls).
  Automatic columns keep their per-type ranges.
- **A toggled task lingers**: when toggling a check (or any Checkbox cell) drops a task from its
  Checklist or Table view, the row stays, ticked and styled as done, for `done_linger` seconds
  (default 2; 0 drops it at once) or until the cursor leaves the row, then drops out with the
  cursor staying on its row. `space` while it lingers unticks it, and it stays. The title's count
  leaves it out. A failed save ends the linger. Selected tasks toggled together linger together:
  wherever the cursor goes while they are selected, and afterwards until it leaves all of them.
- **Collection defaults are applied by the service**, so every client (Checklist, Table,
  `todomux add`) gets them. Relative date defaults are date-only.
- **A task added in a Checklist or Table view starts with what the view's filter plainly asks for**
  (`todo.Filter.NewTaskValues`, whose comment has the rules, and `newtask_test.go` every operator):
  a checkbox's state, "is" one value, "has all of" some options, a category's first status, and today
  for a range of days that has it. Only an AND filter's own conditions count, never an OR filter's or
  a nested group's, and two that want different values for a column give it neither. These values beat
  the collection's defaults. A Table's draft shows them, to change or clear; a Checklist applies them
  unseen. If the filter still leaves the saved task out, the footer says
  `Added "X" · not shown: this view's filter leaves it out`; it says nothing about a task that only a
  search hides. `todomux add`, assistants and the collection browser add to a collection, not a view,
  so no filter has a say there.
- **Pasting several lines in the title of a new task adds a task for each**, in a Checklist, a Table and the
  collection browser, in every Vim mode, and closes the field (`todo.TaskLines` reads the lines, as
  for `todomux add -`). The first goes in at the text cursor, as any paste does, and the
  cursor ends on the last. Blank lines are skipped, and one list mark at the start of a line, indented or
  not, is taken off: `- `, `* ` or `1. `, with `[ ]` or `[x]` after it or not. A ticked line's task is
  ticked as `space` would (`todo.ViewResult.Tick`), where the view has a Done when. A paste with a single
  line that isn't blank goes in the field as it is, as does every paste in another field, and with no field
  open a paste does nothing. More than 20 tasks (`widget.PasteLimit`) ask first, and no leaves the field
  as it was. The first line that can't be added keeps the rest from being added: the footer says how many
  were, and a draft opens with that line, where `enter` adds it and the rest and `ctrl+c` drops them.
- **Status labels are unique across the whole column.** Filters name statuses by label; checks by
  ID, so a rename or move keeps them.
- **Date words are English**: a bare weekday is the next one, today included, and "next fri" is 7
  days after "fri". A time typed into a date-only column is rejected, not cut.
- **A task's own number shows exactly as typed; a calculated one, a Number view's, is rounded to at
  most 2 decimals.** Rounding a cell would hide what was typed, and `0.004` would show as `0`. Both
  have trailing zeros trimmed and no thousands separators, and `-0` is `0`, in a filter's condition
  too. A Number view's number goes through `todo.ShowCalculated` wherever it is shown, `shown` in
  `read_view` included; `number` there and in `show --json` is exact. A Number view's prefix and
  suffix are kept exactly as typed.
- **A Sum, Average, Minimum or Maximum with no Number column has no value and draws `–`**; a Sum of no
  tasks over a column is `0`. The app can save a view so, but an assistant is told to choose a column.
- **View settings has no Sort section for a Number view**, whose number no order changes. The view
  keeps its sorts for when it is another type again.
- **A Number view's Style is `default` (the machine's `number_style`), `solid`, `thin` or `plain`.**
  Solid and thin digits come in two sizes, drawn from one font: the larger when it fits with the
  view's title, else the smaller, else plain text.
- **`todomux show` prints every task, each on one line**, with no limit, pager or heading, and a
  view's saved widths and wraps don't count. In a terminal the widest columns are cut with `…`, never
  a number or a date (but for one wider than 20 cells), and once Title is down to 20 cells and the
  others to 10, the last columns are left out with a note. Piped, nothing is cut or left out.
- **`todomux add` takes exactly one title argument**; `-c` is optional only when at most one
  collection exists. `--set "Column=value"` gives values, read as assistants' are by the same code
  (`mcpserver.ReadValue`), dates in ISO form whatever `date_format` says. It never adds an option, and
  with any mistake, all of them reported at once, no task is added and no Inbox made.
- **`todomux add -` adds a task for each line of standard input**, read by `todo.TaskLines`, the one place
  that knows list marks, blank lines and the control characters to take out: whatever else takes a list
  of tasks as text uses it too, as a paste in the app does. A
  mistake in `--set` or the collection's name is reported before anything is read, and input without a
  title makes nothing, no Inbox either. A line that fails leaves the others be; losing the server ends
  it. A `- [x]` line's Done when beats `--set`. The lines that weren't added are one error, a line for each.

## The machine todomux is developed on

The maintainer's Linux machine, where agents work, is also where their real todomux server runs,
with their real tasks: a systemd user service running `~/go/bin/todomux` on port 8636, with the
default config, data and state dirs. On it, agents never:

- **run `go install`**: it replaces `~/go/bin/todomux`, the binary the real service runs.
- **run `todomux serve install`, `serve restart` or `serve uninstall`, or `todomux update`**: they
  change or restart the real service.
- **use the default config, data or state dirs, or port 8636**: they are the real install's.

Dev testing happens with `./todomux` on throwaway dirs (`make try`, `make demo`), or in the lab
of LXD containers (`make lab-up`, [docs/agents/lab.md](docs/agents/lab.md)), where anything goes.
Only the maintainer installs releases on this machine.
