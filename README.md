# todomux

todomux is a terminal app for keeping lists of things: to-dos, groceries, projects, whatever you
like. Tasks live in **collections**, whose columns you choose. **Views** show a collection as a
checklist, a table or a single number, each with its own filter and sorting. You lay views out side
by side on a **canvas**, as a terminal multiplexer does with panes, and they all update live.

Everything is saved as you go, in one SQLite file on your machine. If you use several machines, one
of them can [serve](#using-it-from-several-machines) its tasks to the rest.

## Install

You need [Go](https://go.dev/dl/) 1.27.5 or later.

```sh
go install github.com/dsrosen6/todomux@latest
```

This puts `todomux` in `$(go env GOPATH)/bin`, which must be on your `PATH`. From a clone of this
repository, `go install .` does the same.

While this repository is private, Go needs to be told to fetch it with your own GitHub access. With
an SSH key on GitHub, run this once first:

```sh
go env -w GOPRIVATE='github.com/dsrosen6/*'
git config --global url."git@github.com:dsrosen6/".insteadOf "https://github.com/dsrosen6/"
```

## Use

```sh
todomux                       # open the app
todomux --canvas Work         # open it on the canvas named Work
todomux add "Buy milk"        # add a task without opening it
todomux add -c Work "Invoice" # the same, when there are several collections
```

In the app, `?` lists every key, `:` finds any command, view or collection by name, and `,` opens
the settings.

`todomux config path` prints where the config file and the database are, and `todomux config show`
every setting, its value and where it comes from. The config file is JSON:

```json
{
  "week_start": "sunday",
  "date_format": "us"
}
```

A setting can also come from an environment variable: `TODOMUX_WEEK_START` for `week_start`, and so
on.

## Using it from several machines

Run `todomux serve` on a machine that is always on, the server, and point todomux on your other
machines, the clients, at it. They all then show and change the same tasks, views and canvases, and
follow each other's changes live. Settings, such as keys and date formats, stay each machine's own.

### Keep it on a private network

todomux speaks plain HTTP, and whoever has the server's token can read and change everything.

- Over **Tailscale or WireGuard**, the network itself encrypts everything. This is the best way to
  use it.
- On an **ordinary home or office network**, the token and your tasks travel unencrypted, so anyone
  able to watch that network can read both.
- **Never expose it to the internet**, with a forwarded port for example.

### On the server

On Linux with systemd, one command sets the server up and keeps it running:

```sh
todomux serve install
```

It asks which address to listen on, makes a token if there is none, starts the server as a service,
checks that it answers, and prints the settings for your clients. Run it as yourself, without
`sudo`: the service uses your own config file and database, so todomux on the server machine shows
the same tasks as the clients, with no extra settings.

The service starts with the machine, before anyone logs in, and again after a crash. If that needs a
permission install can't get, it prints the command to run.

```sh
todomux serve status     # is it running and answering, where, and is it up to date
todomux serve restart    # after updating todomux or editing the config file
todomux serve uninstall  # stop and remove it, keeping your tasks and the token
```

To change the address, run `todomux serve install` again: the token stays the same. In a script,
answer its question with `--listen 100.101.102.103:8636`. The server's log is in
`journalctl --user -u todomux`.

#### By hand

To try the server out, or on a system without systemd, such as macOS, start it yourself:

1. Make a token, a long random string:

   ```sh
   openssl rand -hex 32
   ```

2. Put it in the config file (`todomux config path` says where that is), and let only yourself read
   the file, with `chmod 600`:

   ```json
   {
     "token": "the string you made"
   }
   ```

   The `TODOMUX_TOKEN` environment variable works too.

3. Start the server, giving the address it has on your private network:

   ```sh
   todomux serve --listen 100.101.102.103:8636
   ```

   Without `--listen`, only the server machine itself can reach it, on `127.0.0.1:8636`.

It runs until you press `ctrl+c`. You can use todomux on the server machine as usual meanwhile:
changes made there reach the clients too.

### On each client

Put the server's URL and its token in the config file. `todomux serve install` prints both, ready to
paste:

```json
{
  "server": "http://100.101.102.103:8636",
  "token": "the server's token"
}
```

`todomux` and `todomux add` now use the server. To use this machine's own database for once, name
its file with `--db`. To try a server without changing the config file:

```sh
TODOMUX_TOKEN="the server's token" todomux --server http://100.101.102.103:8636
```

Keep todomux at the same version everywhere. When a client and the server are too far apart to work
together, the client says which of the two to update. An installed service goes on running the old
version until you run `todomux serve restart`.

### When the connection drops

What you were looking at stays on screen, the footer says `disconnected, retrying`, and todomux
reconnects by itself. You can move around and search meanwhile, but not change anything: there is no
offline editing. Text you were typing stays where it is, to save once you are connected again.

If the connection goes just as something is being saved, the footer may say that it *may not have
been saved*. todomux never sends a change again by itself, so look before you add a new task a
second time.

If the server refuses the token, or the versions don't match, todomux stops trying and says why. Fix
that, then start it again.

### Starting from tasks you already have

The server starts from its own database, so to bring along the tasks on one of your machines, copy
that machine's database to the server before the first `todomux serve install` or `todomux serve`:

1. Close todomux on both machines. If the service is installed already, stop it on the server with
   `systemctl --user stop todomux`.
2. Copy the database file (`todomux config path` on each machine says where it is) to the server's
   place for it. For example, from the machine with the tasks:

   ```sh
   ssh server mkdir -p .local/share/todomux
   scp ~/.local/share/todomux/todomux.db server:.local/share/todomux/todomux.db
   ```

   This replaces any database already there. If there is a `todomux.db-wal` file beside either
   database, todomux is still running, or didn't close properly: open and quit it once first.
3. Set the server up, or if the service was installed already, start it with
   `todomux serve restart`.

Only one machine's tasks can be brought along. Databases aren't merged: those on your other machines
stay as they are, unused while `server` is set.

### Backing up

While todomux or its server is running, don't copy the database file: recent changes may be in
another file beside it, and the copy could be incomplete or damaged. Let SQLite make the copy, with
its `sqlite3` command, which is safe at any time:

```sh
sqlite3 ~/.local/share/todomux/todomux.db ".backup 'todomux-backup.db'"
```

To restore a backup, close todomux and stop the server (`systemctl --user stop todomux` if it is
installed as a service). Delete any `todomux.db-wal` and `todomux.db-shm` beside the database, and
put the backup in its place. Then start the server again, with `todomux serve restart` for the
service.
