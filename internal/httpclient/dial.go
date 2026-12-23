package httpclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"syscall"

	"github.com/dsrosen6/todomux/internal/wire"
)

// ErrDifferentServer means that what answered at one of the server's
// addresses isn't that server: its key isn't the one in the connection
// code. Nothing was sent to it. An error that doesn't wrap it, but does
// wrap [todo.ErrUnreachable], means that nothing answered at all.
var ErrDifferentServer = errors.New("a different server answered")

// errUnencrypted is a server of API version 1, or some other web server.
var errUnencrypted = errors.New("it doesn't encrypt")

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// dialAny connects to all of the server's addresses at once, and returns
// the first connection on which the server has shown that it holds the
// code's key. Whatever else answers doesn't get the token, or even the
// server's name. The other connections are closed.
func dialAny(ctx context.Context, dial dialFunc, code wire.ConnectionCode) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel() // which also ends the attempts still going on
	type result struct {
		i    int
		conn net.Conn
		err  error
	}
	results := make(chan result)
	for i, addr := range code.Addresses {
		go func() {
			conn, err := dialTLS(ctx, dial, addr, code.Fingerprint)
			results <- result{i, conn, err}
		}()
	}
	failed := &DialError{addrs: code.Addresses, errs: make([]error, len(code.Addresses))}
	for n := range code.Addresses {
		r := <-results
		if r.err != nil {
			failed.errs[r.i] = r.err
			continue
		}
		go func() {
			for range len(code.Addresses) - n - 1 {
				if late := <-results; late.conn != nil {
					late.conn.Close()
				}
			}
		}()
		return r.conn, nil
	}
	return nil, failed
}

// dialTLS connects to the server at addr if it has the key that want is
// the fingerprint of.
func dialTLS(ctx context.Context, dial dialFunc, addr string, want wire.Fingerprint) (net.Conn, error) {
	conn, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	tc := tls.Client(conn, &tls.Config{
		MinVersion: tls.VersionTLS13,
		// The key is all there is to check, and VerifyConnection, which
		// runs in every handshake, checks it.
		InsecureSkipVerify: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 || wire.FingerprintOf(s.PeerCertificates[0]) != want {
				return ErrDifferentServer
			}
			return nil
		},
	})
	if err := tc.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, handshakeError(err)
	}
	return tc, nil
}

// handshakeError tells something that answers, but isn't the server, from
// a connection that came to nothing.
func handshakeError(err error) error {
	if e, ok := errors.AsType[tls.RecordHeaderError](err); ok && bytes.HasPrefix(e.RecordHeader[:], []byte("HTTP/")) {
		return errUnencrypted
	}
	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
		return err
	}
	for _, gone := range []error{io.EOF, io.ErrUnexpectedEOF, io.ErrClosedPipe, net.ErrClosed, syscall.ECONNRESET, syscall.EPIPE, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, gone) {
			return err
		}
	}
	return ErrDifferentServer
}

// A DialError is why none of the server's addresses would do: what
// connecting came to at each.
type DialError struct {
	addrs []string
	errs  []error // one for each of addrs
}

// Error tells the addresses apart by what went wrong there, the ones that
// the user can do something about first.
func (e *DialError) Error() string {
	var old, different, silent []string
	for i, addr := range e.addrs {
		switch err := e.errs[i]; {
		case errors.Is(err, errUnencrypted):
			old = append(old, addr)
		case errors.Is(err, ErrDifferentServer):
			different = append(different, addr)
		default:
			silent = append(silent, addr+" ("+reason(err)+")")
		}
	}
	var parts []string
	if old != nil {
		parts = append(parts, "what answers at "+strings.Join(old, " and ")+" doesn't encrypt, so nothing was sent to it: if it is todomux, update it there and run `todomux serve restart`")
	}
	if different != nil {
		parts = append(parts, ErrDifferentServer.Error()+" at "+strings.Join(different, " and ")+", so nothing was sent to it")
	}
	if silent != nil {
		parts = append(parts, "no answer from "+strings.Join(silent, " or "))
	}
	return strings.Join(parts, "; ")
}

// Answered reports whether anything answered at one of the addresses.
func (e *DialError) Answered() bool {
	return slices.ContainsFunc(e.errs, func(err error) bool {
		return errors.Is(err, errUnencrypted) || errors.Is(err, ErrDifferentServer)
	})
}

// Refused reports whether a machine at one of the addresses refused the
// connection, as one does that is there with nothing listening.
func (e *DialError) Refused() bool {
	return slices.ContainsFunc(e.errs, func(err error) bool {
		return errors.Is(err, syscall.ECONNREFUSED)
	})
}

func (e *DialError) Unwrap() []error { return e.errs }
