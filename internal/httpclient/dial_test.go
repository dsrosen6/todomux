package httpclient_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// hosts are what answers at each address: any other refuses connections.
// It counts the connections that are open.
type hosts struct {
	mu   sync.Mutex
	at   map[string]func(context.Context) (net.Conn, error)
	open map[string]int
}

func newHosts() *hosts {
	return &hosts{at: map[string]func(context.Context) (net.Conn, error){}, open: map[string]int{}}
}

func (h *hosts) set(addr string, dial func(context.Context) (net.Conn, error)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.at[addr] = dial
}

func (h *hosts) dial(ctx context.Context, _, addr string) (net.Conn, error) {
	h.mu.Lock()
	dial := h.at[addr]
	h.mu.Unlock()
	if dial == nil {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	}
	c, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	count := func(n int) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.open[addr] += n
	}
	count(1)
	return &countedConn{Conn: c, closed: sync.OnceFunc(func() { count(-1) })}, nil
}

func (h *hosts) wantOpen(t *testing.T, when string, want map[string]int) {
	t.Helper()
	synctest.Wait()
	h.mu.Lock()
	defer h.mu.Unlock()
	for addr, n := range h.open {
		if n != want[addr] {
			t.Errorf("%s: %d connections to %s are open, want %d", when, n, addr, want[addr])
		}
	}
}

type countedConn struct {
	net.Conn
	closed func()
}

func (c *countedConn) Close() error {
	c.closed()
	return c.Conn.Close()
}

// A wiretap is a server that keeps all it is sent.
type wiretap struct {
	mu sync.Mutex
	// raw is what came over the network, and inside what TLS let through.
	raw, inside bytes.Buffer
}

func (w *wiretap) got() (raw, inside string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.raw.String(), w.inside.String()
}

func (w *wiretap) into(b *bytes.Buffer) io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		return b.Write(p)
	})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

type tappedConn struct {
	net.Conn
	r io.Reader
}

func (c tappedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// impostor is a TLS server with a certificate of its own.
func impostor(t *testing.T, tap *wiretap) func(context.Context) (net.Conn, error) {
	cert, err := httpserver.EnsureCertificate(filepath.Join(t.TempDir(), "server.pem"))
	if err != nil {
		t.Fatal(err)
	}
	return func(context.Context) (net.Conn, error) {
		client, srv := net.Pipe()
		go func() {
			defer srv.Close()
			raw := tappedConn{srv, io.TeeReader(srv, tap.into(&tap.raw))}
			io.Copy(tap.into(&tap.inside), tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{cert}}))
		}()
		return client, nil
	}
}

// says is something that reads what it is sent and answers with reply.
func says(tap *wiretap, reply string) func(context.Context) (net.Conn, error) {
	return func(context.Context) (net.Conn, error) {
		client, srv := net.Pipe()
		go func() {
			defer srv.Close()
			buf := make([]byte, 4096)
			n, _ := srv.Read(buf)
			tap.into(&tap.raw).Write(buf[:n])
			io.WriteString(srv, reply)
		}()
		return client, nil
	}
}

// silent is an address where connecting comes to nothing, however long it
// takes.
func silent(ctx context.Context) (net.Conn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestOnlyTheServerIsTold shows what the addresses that aren't the server's
// do to connecting, and that they learn nothing.
func TestOnlyTheServerIsTold(t *testing.T) {
	const right, a, b = serverAddr, "10.0.0.1:8636", "10.0.0.2:8636"
	http400 := "HTTP/1.1 400 Bad Request\r\nConnection: close\r\n\r\n400 Bad Request"
	tests := []struct {
		name   string
		a, b   string // what is there: other, plain, junk, hangup, silent or nothing
		server bool
		want   string // what the error ends in
	}{
		{"right among wrong", "other", "plain", true, ""},
		{"right among silent", "silent", "nothing", true, ""},
		{"other", "other", "", false, "a different server answered at 10.0.0.1:8636, so nothing was sent to it"},
		{"others", "other", "junk", false, "a different server answered at 10.0.0.1:8636 and 10.0.0.2:8636, so nothing was sent to it"},
		{"nobody", "nothing", "silent", false, "no answer from 10.0.0.1:8636 (connection refused) or 10.0.0.2:8636 (it didn't answer in time)"},
		{"nothing listens", "nothing", "nothing", false, "no answer from 10.0.0.1:8636 (connection refused) or 10.0.0.2:8636 (connection refused)"},
		{"silence", "silent", "silent", false, "no answer from 10.0.0.1:8636 (it didn't answer in time) or 10.0.0.2:8636 (it didn't answer in time)"},
		{"hangs up", "hangup", "", false, "no answer from 10.0.0.1:8636 (it closed the connection)"},
		{"other and nobody", "nothing", "other", false, "a different server answered at 10.0.0.2:8636, so nothing was sent to it; no answer from 10.0.0.1:8636 (connection refused)"},
		{"older todomux", "plain", "", false, "what answers at 10.0.0.1:8636 doesn't encrypt, so nothing was sent to it: if it is todomux, update it there and run `todomux serve restart`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *server) {
				var tap wiretap
				h := newHosts()
				code := s.code
				code.Addresses = nil
				for addr, is := range map[string]string{a: tt.a, b: tt.b} {
					switch is {
					case "other":
						h.set(addr, impostor(t, &tap))
					case "plain":
						h.set(addr, says(&tap, http400))
					case "junk":
						h.set(addr, says(&tap, "SSH-2.0-OpenSSH_9.9\r\n"))
					case "hangup":
						h.set(addr, says(&tap, ""))
					case "silent":
						h.set(addr, silent)
					}
				}
				code.Addresses = append(code.Addresses, a)
				if tt.b != "" {
					code.Addresses = append(code.Addresses, b)
				}
				if tt.server {
					code.Addresses = append(code.Addresses, right)
					h.set(right, func(ctx context.Context) (net.Conn, error) { return s.dial(ctx, "tcp", right) })
				}

				start := time.Now()
				c, err := httpclient.Connect(t.Context(), code, httpclient.Options{Dial: h.dial})
				if took := time.Since(start); took > 6*time.Second || tt.server && took > 0 {
					t.Errorf("it took %s", took)
				}
				if tt.server {
					if err != nil {
						t.Fatalf("Connect = %v, want the server found", err)
					}
					create(t, c, "Work")
					h.wantOpen(t, "connected", map[string]int{right: 1})
					c.Close()
				} else {
					if !errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrMaybeSaved) ||
						errors.Is(err, httpclient.ErrDifferentServer) != strings.Contains(tt.want, "different") {
						t.Errorf("Connect = %v, want ErrUnreachable, and ErrDifferentServer if one answered", err)
					}
					if want := "can't reach the todomux server on nas: " + tt.want; fmt.Sprint(err) != want {
						t.Errorf("Connect = %v\nwant %s", err, want)
					}
					if dial, ok := errors.AsType[*httpclient.DialError](err); !ok || dial.Refused() != (tt.a == "nothing" || tt.b == "nothing") {
						t.Errorf("Connect = %v, want a DialError that knows whether an address refused", err)
					}
				}
				h.wantOpen(t, "afterwards", nil)
				raw, inside := tap.got()
				if inside != "" {
					t.Errorf("a different server was sent %q", inside)
				}
				if strings.Contains(raw, token) || strings.Contains(raw, "nas") || strings.Contains(raw, "HTTP") {
					t.Errorf("a different server was sent %q", raw)
				}
				if tt.a != "nothing" && tt.a != "silent" && raw == "" {
					t.Error("the wiretap heard nothing at all")
				}
			})
		})
	}
}

// TestReconnectsElsewhere moves the server to its other address, with
// something else taking its place at the first.
func TestReconnectsElsewhere(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		const home, away = serverAddr, "100.101.102.103:8636"
		here := func(ctx context.Context) (net.Conn, error) { return s.dial(ctx, "tcp", "") }
		h := newHosts()
		h.set(home, here)
		code := s.code
		code.Addresses = []string{home, away}
		c, err := httpclient.Connect(t.Context(), code, httpclient.Options{Dial: h.dial})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		events := c.Subscribe(t.Context())

		var tap wiretap
		h.set(home, impostor(t, &tap))
		s.h.CloseStreams()
		synctest.Wait()
		wantConnection(t, "moved", c, todo.ErrUnreachable)
		time.Sleep(5 * time.Second)
		_, err = c.Connection()
		if !errors.Is(err, httpclient.ErrDifferentServer) || errors.Is(err, todo.ErrRefused) {
			t.Errorf("Connection = %v, want ErrDifferentServer, and still trying", err)
		}
		// A change made now has gone nowhere, and that is certain.
		if _, err := c.CreateCollection(t.Context(), "Lost"); !errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrMaybeSaved) {
			t.Errorf("CreateCollection = %v, want ErrUnreachable and not ErrMaybeSaved", err)
		}

		s.start(t)
		h.set(away, here)
		time.Sleep(time.Minute)
		wantConnection(t, "back", c, nil)
		wantEvents(t, "back", events, todo.Resync)
		create(t, c, "Found")
		wantEvents(t, "back", events, todo.CollectionCreated)
		if _, inside := tap.got(); inside != "" {
			t.Errorf("what took the server's place was sent %q", inside)
		}
	})
}

// TestEveryConnectionIsChecked shows that the server being replaced between
// two requests gets the second nowhere.
func TestEveryConnectionIsChecked(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		h := newHosts()
		h.set(serverAddr, func(ctx context.Context) (net.Conn, error) { return s.dial(ctx, "tcp", "") })
		c, err := httpclient.Connect(t.Context(), s.code, httpclient.Options{Dial: h.dial})
		if err != nil {
			t.Fatal(err)
		}
		c.Close() // the connection
		var tap wiretap
		h.set(serverAddr, impostor(t, &tap))
		_, err = c.CreateCollection(t.Context(), "Secret plans")
		if !errors.Is(err, httpclient.ErrDifferentServer) || errors.Is(err, todo.ErrMaybeSaved) {
			t.Errorf("CreateCollection = %v, want ErrDifferentServer and not ErrMaybeSaved", err)
		}
		if _, inside := tap.got(); inside != "" {
			t.Errorf("a different server was sent %q", inside)
		}
	})
}

func TestConnectNeedsAddress(t *testing.T) {
	if _, err := httpclient.Connect(t.Context(), wire.ConnectionCode{Token: token}, httpclient.Options{}); err == nil {
		t.Error("Connect succeeded with nowhere to connect to")
	}
}
