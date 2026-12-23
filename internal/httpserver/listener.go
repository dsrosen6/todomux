package httpserver

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/dsrosen6/todomux/internal/wire"
)

// cgnat is the shared address space that VPNs such as Tailscale give their
// machines addresses from.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// IsPrivate reports whether ip is an IPv4 address of a private network, or
// of this machine alone.
func IsPrivate(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.Is4() && (ip.IsLoopback() || ip.IsPrivate() || cgnat.Contains(ip))
}

// PrivateOnly returns a listener that accepts from ln only connections
// between two private addresses (see [IsPrivate]). It closes any other
// without reading from it. With an ln on every address of the machine, it
// serves whatever private networks the machine is on at the time.
func PrivateOnly(ln net.Listener) net.Listener { return privateListener{ln} }

type privateListener struct{ net.Listener }

func (l privateListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || private(c.LocalAddr()) && private(c.RemoteAddr()) {
			return c, err
		}
		c.Close()
	}
}

func private(a net.Addr) bool {
	tcp, ok := a.(*net.TCPAddr)
	return ok && IsPrivate(tcp.AddrPort().Addr())
}

// An upgradeListener tells clients too old to encrypt to update.
type upgradeListener struct {
	net.Listener
	version wire.Version
}

func (l upgradeListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &upgradeConn{Conn: c, version: l.version}, nil
}

// An upgradeConn is a connection under TLS. If what first arrives on it is
// not TLS but a plain request, as todomux sent them up to API version 1, it
// answers that as such a client understands, and gives the server only an
// error. It goes by nothing in the request but the method and path.
type upgradeConn struct {
	net.Conn
	version wire.Version
	begun   bool
}

var errPlainHTTP = errors.New("the client doesn't encrypt")

func (c *upgradeConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if c.begun || n == 0 {
		return n, err
	}
	c.begun = true
	if p[0] < 'A' || p[0] > 'Z' { // a TLS handshake starts with 22
		return n, err
	}
	// The server's deadline for the handshake still holds.
	r, err := http.ReadRequest(bufio.NewReader(io.MultiReader(bytes.NewReader(p[:n]), c.Conn)))
	if err == nil {
		// Closing with the body unread could cost the client the answer.
		io.Copy(io.Discard, io.LimitReader(r.Body, maxBody))
		c.answer(r)
	}
	return 0, errPlainHTTP
}

func (c *upgradeConn) answer(r *http.Request) {
	status := http.StatusOK
	body, err := wire.Marshal(c.version)
	if r.Method != http.MethodGet || r.URL.Path != wire.VersionPath {
		// A client that knew the server before its update may first try
		// something else.
		e := &wire.Error{Code: wire.CodeUnavailable, Message: "the server now encrypts its connections: update todomux on this machine"}
		status = e.Status()
		body, err = wire.MarshalError(e)
	}
	if err != nil { // can't happen: they are plain strings
		return
	}
	resp := http.Response{
		StatusCode: status, ProtoMajor: 1, ProtoMinor: 1, Close: true, Request: r,
		Header:        http.Header{"Content-Type": {"application/json"}},
		ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body)),
	}
	resp.Write(c.Conn) // fails only when the client has gone
}

// errorLog is the log for [http.Server]'s own messages. It leaves out
// clients that hang up during the handshake: every client with several
// addresses for this server does, on all but the one that answers first.
func errorLog(l *slog.Logger) *log.Logger {
	return log.New(errorWriter{l}, "", 0)
}

type errorWriter struct{ log *slog.Logger }

func (w errorWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	failed, ok := strings.CutPrefix(msg, "http: TLS handshake error from ")
	addr, reason, found := strings.Cut(failed, ": ")
	if !ok || !found {
		w.log.Warn(msg)
		return len(p), nil
	}
	if said := handshakeFailure(reason); said != "" {
		w.log.Warn(said, "from", hostOf(addr))
	}
	return len(p), nil
}

// handshakeFailure says in plain words what became of a connection whose
// handshake failed for reason, which is Go's text. It is empty for a client
// that just hung up.
func handshakeFailure(reason string) string {
	switch {
	case strings.HasSuffix(reason, "EOF"), strings.HasSuffix(reason, ": connection reset by peer"), strings.HasSuffix(reason, ": broken pipe"):
		return ""
	case reason == errPlainHTTP.Error():
		return "a connection wasn't encrypted: if it was todomux, update it there"
	case strings.HasPrefix(reason, "remote error: tls: ") && strings.Contains(reason, "certificate"):
		// A todomux whose code is for another server does this too.
		return "a client expected another server and hung up: if it was todomux, it needs this server's connection code"
	case strings.HasSuffix(reason, "i/o timeout"):
		return "a connection said nothing: it wasn't a todomux client's, or its network failed"
	}
	return "a connection wasn't a todomux client's"
}
