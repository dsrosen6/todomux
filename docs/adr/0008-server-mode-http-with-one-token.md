# The server is plain HTTP with one token, and clients are online-only

> [0009](0009-the-server-encrypts-and-clients-pin-its-key.md) supersedes the plain HTTP: the server now encrypts its own traffic, and a client gets its token in a connection code. The rest stands.

`todomux serve` lets one person's machines share one set of collections. It serves `todo.Service` over HTTP and JSON, with change events as server-sent events, on a private network: Tailscale, WireGuard or a trusted LAN. Three choices follow from that audience.

**One token, no accounts, no TLS.** Every request, the version's included, carries one shared token that gives full access. The private network already decides who can reach the server and (except on a plain LAN) encrypts the traffic, so accounts, permissions and certificates would be work with nobody to serve. The server listens only on its own machine until told otherwise, refuses to start without a token, and never prints it (only `todomux serve install` shows it, once set up, to copy to the other machines). It must not be put on the internet.

**HTTP and JSON with server-sent events, from the standard library.** Each `todo.Service` method is one POST named after it, holding its arguments, such as `POST /api/update-task`. We chose that over REST resources because the one client is another todomux, which wants the interface as it is: the mapping is mechanical, every argument (the client's time zone and week start included) is in one place, and no HTTP library retries a POST on its own, which could make a change twice. Change notices only go one way, so server-sent events do what a WebSocket would without a dependency. They are the same invalidations as in process ([0002](0002-invalidation-events.md)).

**Online-only clients.** A client holds no copy of the data and can't work without the server. Working offline would need a local copy, a sync protocol and an answer to conflicting edits, for a server that is always on and a tailnet away.

## Consequences

- `internal/wire` is the one definition of the format, used by both sides. Field names are the json tags on `todo`'s types; values, layouts and dates have explicit forms there. A test fails when a field has no tag or doesn't survive the trip.
- The API has a version number of its own, in `wire.APIVersion`. It goes up when an older client and a newer server (or the reverse) couldn't work together, and they then refuse each other. How the token is sent and what `GET /api/version` answers never change, or they couldn't find that out.
- Errors travel as a code and a message. Each `todo` sentinel has its own code and status, so `errors.Is` works on the client; anything unexpected is a bare 500, with the cause only in the server's log.
- A client never repeats a request by itself, since a lost reply may mean the change was made. It tells the user when it can't know. Only the event stream reconnects, and a `Resync` then covers what it missed.
- The server reads each client's dates with the zone and week start in its request, never its own.
