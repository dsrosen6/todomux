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
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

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
		if got := b.log.String(); !strings.Contains(got, "TLS handshake error") {
			t.Errorf("log after nonsense = %q, want it there", got)
		}
	})
}
