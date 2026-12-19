# The server encrypts its own traffic, and one code tells a client whom to trust

This supersedes the "no TLS" part of [0008](0008-server-mode-http-with-one-token.md), which left encryption to the network. That made todomux safe only with a VPN, and so told everybody else to install another program first.

**Always TLS 1.3, with a certificate of the server's own.** The server makes a key and a self-signed certificate that never expires, once, in `server.pem` under the data directory, readable only by its owner. There is no plain HTTP, not even on loopback: one way to connect is less to get wrong than two. The names, dates and authorities of ordinary certificates need a domain and a renewal, which a machine at home has neither of, so they play no part.

**A client pins the key.** It trusts the one server whose public key has the SHA-256 it was given, as SSH does after its first connection, but with nothing taken on faith the first time. It checks during the handshake, before it sends anything, so whatever else answers at the address never sees the token.

**One connection code carries it all.** `todomux_` and base64url hold a version, the server's name, its addresses, the fingerprint, the token and a checksum. The client's `server` setting is the code. Separate settings would be several things to copy, and a fingerprint is what people leave out. Since the code holds the token it is a secret too, so there is no `--server` flag, and `token` is the server's setting alone.

**Several addresses.** A machine can be on a home network and a VPN at once, and a laptop reaches it by one or the other. The client tries every address in the code together, on each new connection, and uses the first that shows the right key. The server can listen on "every private network" (`private:PORT`): it listens on all addresses but accepts a connection only if both ends are private, so a network joined later needs no restart and a public address still serves nobody. No network or VPN is preferred.

## Consequences

- Losing or replacing `server.pem` cuts every client off until it is given a new code, so todomux never replaces it, even when it is damaged.
- A changed token or address needs a new code on the clients, unless another address in the code still works.
- The key isn't protected from whoever can read the owner's files, who could read the database as well.
- The API went to version 2, though its messages are the same. A client of version 1 sends plain HTTP, and the server answers only that, with its version or an error, so that the old client says it needs updating. It has sent its token unencrypted by then, as it always did.
- HTTP/1.1 stays: an event stream needs a connection and deadlines of its own, and HTTP/2 would share one.
- The server still doesn't belong on the internet: one token gives full access, and nothing slows down guessing it.
