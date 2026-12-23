package httpserver_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/wire"
)

func TestCertificateIsMadeOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todomux", "server.pem")
	if _, err := httpserver.LoadCertificate(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("loading none = %v, want fs.ErrNotExist", err)
	}

	// Several at once all end up with the same one.
	var mu sync.Mutex
	prints := map[wire.Fingerprint]bool{}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			cert, err := httpserver.EnsureCertificate(path)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			prints[wire.FingerprintOf(cert.Leaf)] = true
		})
	}
	wg.Wait()
	if len(prints) != 1 {
		t.Errorf("%d certificates were given out, want 1", len(prints))
	}
	if files, _ := os.ReadDir(filepath.Dir(path)); len(files) != 1 {
		t.Errorf("files = %v, want only the certificate", files)
	}
	wantPerm := func(when string) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("%s: permissions = %v, want 0600", when, got)
		}
	}
	wantPerm("made")

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := httpserver.EnsureCertificate(path); err != nil {
		t.Error(err)
	}
	wantPerm("used again")
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the certificate was replaced")
	}

	// Not even a damaged one is replaced: that would cut every client off.
	if err := os.WriteFile(path, before[:len(before)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := httpserver.EnsureCertificate(path); err == nil || !strings.Contains(err.Error(), path+" is damaged") {
		t.Errorf("a damaged certificate = %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, before[:len(before)/2]) {
		t.Error("a damaged certificate was replaced")
	}
}

func TestIsPrivate(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "127.8.8.8": true, "10.0.0.1": true, "172.16.0.1": true, "172.31.255.255": true,
		"192.168.1.5": true, "100.64.0.0": true, "100.127.255.255": true, "::ffff:192.168.1.5": true,
		"172.32.0.1": false, "100.63.255.255": false, "100.128.0.0": false, "8.8.8.8": false,
		"169.254.1.1": false, "0.0.0.0": false, "::1": false, "fd7a::1": false, "::ffff:8.8.8.8": false,
	} {
		if got := httpserver.IsPrivate(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPrivate(%s) = %v, want %v", addr, got, want)
		}
	}
}

// addressedConn is a connection that is between any two addresses, and
// notes whether it was read from.
type addressedConn struct {
	net.Conn
	local, remote net.Addr
	read, closed  bool
}

func (c *addressedConn) LocalAddr() net.Addr  { return c.local }
func (c *addressedConn) RemoteAddr() net.Addr { return c.remote }
func (c *addressedConn) Read([]byte) (int, error) {
	c.read = true
	return 0, io.EOF
}
func (c *addressedConn) Close() error { c.closed = true; return nil }

type connList struct {
	net.Listener
	conns []net.Conn
}

func (l *connList) Accept() (net.Conn, error) {
	if len(l.conns) == 0 {
		return nil, net.ErrClosed
	}
	c := l.conns[0]
	l.conns = l.conns[1:]
	return c, nil
}

func TestPrivateOnly(t *testing.T) {
	tcp := func(s string) net.Addr { return net.TCPAddrFromAddrPort(netip.MustParseAddrPort(s)) }
	tests := []struct {
		local, remote string
		want          bool
	}{
		{"203.0.113.9:8636", "192.168.1.9:5000", false},
		{"192.168.1.5:8636", "8.8.8.8:5000", false},
		{"203.0.113.9:8636", "8.8.8.8:5000", false},
		{"192.168.1.5:8636", "192.168.1.9:5000", true},
		{"100.101.102.103:8636", "100.64.0.9:5000", true},
		{"127.0.0.1:8636", "127.0.0.1:5000", true},
	}
	l := &connList{}
	for _, tt := range tests {
		l.conns = append(l.conns, &addressedConn{local: tcp(tt.local), remote: tcp(tt.remote)})
	}
	l.conns = append(l.conns, &addressedConn{local: &net.UnixAddr{}, remote: &net.UnixAddr{}})
	all := l.conns

	accepted := map[net.Conn]bool{}
	ln := httpserver.PrivateOnly(l)
	for {
		c, err := ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				t.Errorf("Accept = %v, want the listener's own error", err)
			}
			break
		}
		accepted[c] = true
	}
	for i, c := range all {
		c, want := c.(*addressedConn), i < len(tests) && tests[i].want
		if accepted[c] != want || c.closed == want || c.read {
			t.Errorf("%v to %v: accepted %v, closed %v, read %v; want accepted %v, unread", c.remote, c.local, accepted[c], c.closed, c.read, want)
		}
	}
}

// TestPlainClientIsToldToUpdate sends what todomux sent before connections
// were encrypted.
func TestPlainClientIsToldToUpdate(t *testing.T) {
	tests := []struct{ name, method, path, want string }{
		{"version", "GET", wire.VersionPath, fmt.Sprintf(`{"api":%d,"app":"test"}`, wire.APIVersion)},
		{"a change", "POST", wire.CreateCollection.Path(), `"code":"unavailable","message":"the server now encrypts its connections: update todomux on this machine"`},
		{"events", "GET", wire.EventsPath, `"code":"unavailable"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, b bubble) {
				plain := &http.Transport{DialContext: b.dial}
				defer plain.CloseIdleConnections()
				s := server{"http://todomux.test", &http.Client{Transport: plain}}
				_, body := s.send(t, tt.method, tt.path, `{"name":"Work"}`)
				if !strings.Contains(string(body), tt.want) {
					t.Errorf("reply = %s, want %s in it", body, tt.want)
				}
				if cs, err := b.svc.ListCollections(t.Context()); err != nil || len(cs) != 0 {
					t.Errorf("collections = %v, %v; want nothing done", cs, err)
				}
			})
		})
	}
}

// TestServeSpeaksOnlyTLS13 tries what else a client could ask for.
func TestServeSpeaksOnlyTLS13(t *testing.T) {
	inBubble(t, func(t *testing.T, b bubble) {
		dial := func(cfg *tls.Config) (tls.ConnectionState, error) {
			c, err := b.dial(t.Context(), "", "")
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			cfg.InsecureSkipVerify = true
			tc := tls.Client(c, cfg)
			err = tc.HandshakeContext(t.Context())
			return tc.ConnectionState(), err
		}
		if _, err := dial(&tls.Config{MaxVersion: tls.VersionTLS12}); err == nil {
			t.Error("the server speaks TLS 1.2")
		}
		if s, err := dial(&tls.Config{}); err != nil || s.Version != tls.VersionTLS13 {
			t.Errorf("TLS 1.3 = version %x, %v", s.Version, err)
		}
	})
}

func TestServeNeedsCertificate(t *testing.T) {
	h := newHandler(t, nil, io.Discard)
	if err := h.Serve(context.Background(), newPipeListener()); err == nil || !strings.Contains(err.Error(), "needs a certificate") {
		t.Errorf("Serve = %v, want it to refuse", err)
	}
}

// TestHandshakeLog shows that clients that hang up, as those trying several
// addresses do, leave no trace in the log, while other trouble does.
func TestHandshakeLog(t *testing.T) {
	inBubble(t, func(t *testing.T, b bubble) {
		for _, first := range []string{"", "\x16\x03\x01"} {
			c, err := b.dial(t.Context(), "", "")
			if err != nil {
				t.Fatal(err)
			}
			io.WriteString(c, first)
			c.Close()
			synctest.Wait()
		}
		if got := b.log.String(); got != "" {
			t.Errorf("log after hanging up: %s", got)
		}
		c, err := b.dial(t.Context(), "", "")
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(c, "\x00\x00\x00\x00\x00\x00\x00\x00")
		go io.Copy(io.Discard, c)
		synctest.Wait()
		c.Close()
		b.wantLogged(t, "a connection wasn't a todomux client's")

		// A client that wants another server's key.
		if c, err = b.dial(t.Context(), "", ""); err != nil {
			t.Fatal(err)
		}
		tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, VerifyConnection: func(tls.ConnectionState) error { return errors.New("another key") }})
		if err := tc.HandshakeContext(t.Context()); err == nil {
			t.Error("the handshake succeeded")
		}
		c.Close()
		synctest.Wait()
		b.wantLogged(t, "a client expected another server and hung up: if it was todomux, it needs this server's connection code")

		// One from before connections were encrypted.
		if c, err = b.dial(t.Context(), "", ""); err != nil {
			t.Fatal(err)
		}
		go io.Copy(io.Discard, c)
		io.WriteString(c, "GET "+wire.VersionPath+" HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer "+token+"\r\n\r\n")
		synctest.Wait()
		c.Close()
		b.wantLogged(t, "a connection wasn't encrypted: if it was todomux, update it there")

		// One that never says anything.
		if c, err = b.dial(t.Context(), "", ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		c.Close()
		b.wantLogged(t, "a connection said nothing: it wasn't a todomux client's, or its network failed")

		if got := b.log.String(); strings.Contains(got, "tls") || strings.Contains(got, "TLS") || strings.Contains(got, token) {
			t.Errorf("the log has Go's words or the token: %s", got)
		}
	})
}

// wantLogged fails the test unless the last line of the log is the warning
// msg, with the address it is about.
func (b bubble) wantLogged(t *testing.T, msg string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(b.log.String()), "\n")
	if want := fmt.Sprintf("level=WARN msg=%q from=pipe", msg); !strings.HasSuffix(lines[len(lines)-1], want) {
		t.Errorf("log = %q, want its last line to end %q", lines, want)
	}
}

// TestHandshakeLogAddress shows whose connection it was, as Go words it for
// a real one.
func TestHandshakeLogAddress(t *testing.T) {
	var log bytes.Buffer
	h := newHandler(t, nil, &log)
	for from, want := range map[string]string{"192.168.1.9:50123": "192.168.1.9", "[2001:db8::9]:50123": "2001:db8::9"} {
		log.Reset()
		httpserver.LogServerError(h, "http: TLS handshake error from "+from+": tls: client offered only unsupported versions: [302 301]\n")
		if got := log.String(); !strings.HasSuffix(got, `msg="a connection wasn't a todomux client's" from=`+want+"\n") {
			t.Errorf("log for %s = %q", from, got)
		}
	}
	// Anything else of Go's isn't lost.
	log.Reset()
	httpserver.LogServerError(h, "http: Accept error: too many open files; retrying in 5ms\n")
	if got := log.String(); !strings.Contains(got, "too many open files") {
		t.Errorf("log = %q", got)
	}
}

// TestRefusedTokensAreLogged is about who is knocking: a line a minute for
// each address, whatever it sends.
func TestRefusedTokensAreLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		h := newHandler(t, nil, &log)
		knock := func(from, sent string) {
			r := httptest.NewRequest(http.MethodGet, wire.VersionPath, nil)
			r.RemoteAddr = from
			if sent != "" {
				wire.SetToken(r.Header, sent)
			}
			h.ServeHTTP(httptest.NewRecorder(), r)
		}
		lines := func(from string) int {
			return strings.Count(log.String(), `level=WARN msg="refused a client whose token is wrong or missing" from=`+from+"\n")
		}
		knock("192.168.1.9:5000", "guess-1")
		knock("192.168.1.9:5001", "guess-2") // another connection of the same
		knock("192.168.1.9:5001", "")
		knock("192.168.1.10:5000", "guess-3")
		knock("192.168.1.11:5000", token)
		if a, b, c := lines("192.168.1.9"), lines("192.168.1.10"), lines("192.168.1.11"); a != 1 || b != 1 || c != 0 {
			t.Errorf("logged %d, %d and %d times, want 1, 1 and 0: %s", a, b, c, log.String())
		}
		time.Sleep(59 * time.Second)
		knock("192.168.1.9:5002", "guess-4")
		if n := lines("192.168.1.9"); n != 1 {
			t.Errorf("logged %d times within a minute", n)
		}
		time.Sleep(time.Second)
		knock("192.168.1.9:5003", "guess-5")
		if n := lines("192.168.1.9"); n != 2 {
			t.Errorf("logged %d times after a minute, want 2", n)
		}
		if got := log.String(); strings.Contains(got, "guess") || strings.Contains(got, token) {
			t.Errorf("the log holds a token: %s", got)
		}
	})
}
