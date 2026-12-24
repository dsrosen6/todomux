# The dev lab

The machine todomux is developed on also runs the maintainer's real todomux server, so nothing that installs,
restarts or serves todomux is tried there (see "The machine todomux is developed on" in
`CODING_STANDARDS.md`). The lab is where it is tried instead: two LXD system containers on LXD's
bridge, each with its own IP, standing in for a server and a client.

- `todomux-dev-server` and `todomux-dev-client`, Ubuntu 26.04 (`LAB_IMAGE` to change it).
- In each, the image's own `ubuntu` user (uid 1000) does everything, with lingering on, so its
  services run without a login and `todomux serve install` behaves as on the real machine.
- todomux goes in `~/go/bin/todomux`, where `go install` puts it, and `~/go/bin` is on that user's
  `PATH` in a login shell (`/etc/profile.d/todomux-lab.sh`).

LXD rather than Docker because the containers run systemd. Inside them anything goes: install,
restart, uninstall, wipe.

## Targets

| Target             | Does                                                                                   |
| ------------------ | -------------------------------------------------------------------------------------- |
| `make lab-up`      | Creates and starts both containers unless they are, and sets the user up. Running it again changes nothing. Runs `lxd init --auto` first if LXD has no storage pool. |
| `make lab-push`    | Builds the working tree without version control info (`-buildvcs=false`), so it reports `dev` even at a tag, and puts it in both containers. Replaces the file, so a running service keeps going on the old one until restarted. |
| `make lab-connect` | Puts the server's connection code in the client's config file, as **Connect to a server** in the app would, without showing it. |
| `make lab-client`  | Opens the TUI in the client container.                                                 |
| `make lab-sh`      | Runs `CMD` as the lab user in the server, or the client with `ON=client`; a shell without `CMD`. `CMD` can't hold a `'`. |
| `make lab-down`    | Deletes both containers and everything in them.                                       |

## The usual loop

```sh
make lab-up
make lab-push
make lab-sh CMD='todomux serve install --listen private:8636'
make lab-connect
make lab-client
```

`serve install` prints the connection code; `make lab-sh CMD='todomux serve code'` prints it again.
To connect by hand instead of `lab-connect`, open the client with `make lab-client`, press `:`,
choose **Connect to a server** and paste it.

After a change, `make lab-push`, then `make lab-sh CMD='todomux serve restart'` for the server to
run it. To check on the service:

```sh
make lab-sh CMD='todomux serve status'
make lab-sh CMD='systemctl --user status todomux'
make lab-sh CMD='journalctl --user -u todomux'
```

The CLI goes through the server too, which is a quick check that the client reaches it:
`make lab-sh ON=client CMD='todomux add "a task"'`, then `todomux show <view>` on either side. The
client has no database of its own.

`make lab-down` then `make lab-up` starts from nothing.

## Containers can't reach the internet

On this machine Docker is installed too, and its firewall drops traffic forwarded between other
interfaces, `lxdbr0`'s included: the containers reach each other and the host, but not the internet,
so `apt`, `go install`, `todomux update` and `install.sh` in them fail. Nothing above needs the internet. When something does, LXD's
documented fix lets the bridge's traffic through Docker's chain (root, so the maintainer runs it):

```sh
sudo iptables -I DOCKER-USER -i lxdbr0 -j ACCEPT
sudo iptables -I DOCKER-USER -o lxdbr0 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
```

It lasts until the next reboot, or Docker's restart. Check with
`make lab-sh CMD='curl -sI https://proxy.golang.org'`.
