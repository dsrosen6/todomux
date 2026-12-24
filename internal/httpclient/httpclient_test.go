package httpclient_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/local/localtest"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/todo/todotest"
	"github.com/dsrosen6/todomux/internal/wire"
)

const token = "s3cret-token"

// TestContract runs the contract suite through a real server, over
// loopback.
func TestContract(t *testing.T) {
	connect := func(t *testing.T, opts ...local.Option) todo.Service {
		h := newHandler(t, localtest.New(t, opts...))
		s := httptest.NewTLSServer(h)
		t.Cleanup(s.Close)
		t.Cleanup(h.CloseStreams) // Close waits for them
		c, err := httpclient.Connect(t.Context(), codeFor(s, s.Listener.Addr().String()), httpclient.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	todotest.Run(t, func(t *testing.T) todo.Service { return connect(t) })
	todotest.RunClocked(t, func(t *testing.T, now func() time.Time) todo.Service {
		return connect(t, local.WithClock(now))
	})
}

// codeFor is the connection code of s at the given addresses.
func codeFor(s *httptest.Server, addrs ...string) wire.ConnectionCode {
	return wire.ConnectionCode{Name: "nas", Addresses: addrs, Fingerprint: wire.FingerprintOf(s.Certificate()), Token: token}
}

func newHandler(t *testing.T, svc todo.Service) *httpserver.Handler {
	t.Helper()
	h, err := httpserver.New(svc, httpserver.Options{Token: token, Version: "v-server"})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// network is an in-memory network with one server on it, whose handler can
// be replaced and which can be cut off.
type network struct {
	dial    func(ctx context.Context, network, addr string) (net.Conn, error)
	handler atomic.Pointer[http.Handler]
	down    atomic.Bool
	code    wire.ConnectionCode

	mu    sync.Mutex
	dials []time.Time
	addrs []string
}

func newNetwork(t *testing.T, h http.Handler) *network {
	n := &network{}
	n.serve(h)
	s := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		(*n.handler.Load()).ServeHTTP(w, r)
	}))
	dialTLS := s.Client().Transport.(*http.Transport).DialTLSContext
	n.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dialTLS(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return c.(*tls.Conn).NetConn(), nil // the client under test encrypts
	}
	n.code = codeFor(s, serverAddr)
	return n
}

func (n *network) serve(h http.Handler) { n.handler.Store(&h) }

func (n *network) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	n.mu.Lock()
	n.dials = append(n.dials, time.Now())
	n.addrs = append(n.addrs, addr)
	n.mu.Unlock()
	if n.down.Load() {
		return nil, errors.New("connection refused")
	}
	return n.dial(ctx, network, addr)
}

const serverAddr = "192.168.1.5:8636"

func (n *network) connect(t *testing.T, opts httpclient.Options) (*httpclient.Client, error) {
	t.Helper()
	opts.Dial, opts.Version = n.Dial, "v-client"
	c, err := httpclient.Connect(t.Context(), n.code, opts)
	if err == nil {
		t.Cleanup(c.Close)
	}
	return c, err
}

func (n *network) mustConnect(t *testing.T, opts httpclient.Options) *httpclient.Client {
	t.Helper()
	c, err := n.connect(t, opts)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return c
}

// server is a todomux server in a synctest bubble, which fails the test if
// a goroutine is left behind.
type server struct {
	*network
	svc *local.Service
	h   *httpserver.Handler
}

func inBubble(t *testing.T, fn func(t *testing.T, s *server)) {
	synctest.Test(t, func(t *testing.T) {
		svc := localtest.New(t, local.WithPollInterval(1000*time.Hour))
		h := newHandler(t, svc)
		s := &server{newNetwork(t, h), svc, h}
		t.Cleanup(func() { s.h.CloseStreams() })
		fn(t, s)
	})
}

// stop stops the server and start brings up another over the same database.
func (s *server) stop() {
	s.down.Store(true)
	s.h.CloseStreams()
}

func (s *server) start(t *testing.T) {
	s.h = newHandler(t, s.svc)
	s.serve(s.h)
	s.down.Store(false)
}

func create(t *testing.T, svc todo.Service, name string) todo.Collection {
	t.Helper()
	c, err := svc.CreateCollection(t.Context(), name)
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	return c
}

// wantEvents waits for everything to settle and checks which kinds of event
// have arrived.
func wantEvents(t *testing.T, when string, events <-chan todo.Event, want ...todo.EventKind) {
	t.Helper()
	synctest.Wait()
	var got []todo.EventKind
	for len(events) > 0 {
		got = append(got, (<-events).Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: events = %v, want %v", when, got, want)
	}
}

func wantConnection(t *testing.T, when string, c *httpclient.Client, want error) {
	t.Helper()
	if _, err := c.Connection(); !errors.Is(err, want) || (want == nil && err != nil) {
		t.Errorf("%s: Connection = %v, want %v", when, err, want)
	}
}

func wantServerVersion(t *testing.T, when string, c *httpclient.Client, want string) {
	t.Helper()
	if got := c.ServerVersion(); got != want {
		t.Errorf("%s: ServerVersion = %q, want %q", when, got, want)
	}
}

func TestReconnects(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		events := c.Subscribe(t.Context())
		changed, _ := c.Connection()
		create(t, s.svc, "Before")
		wantEvents(t, "connected", events, todo.CollectionCreated)
		wantServerVersion(t, "connected", c, "v-server")

		s.stop()
		select {
		case <-changed:
		case <-time.After(time.Second):
			t.Error("nothing said that the connection was lost")
		}
		wantConnection(t, "stopped", c, todo.ErrUnreachable)
		wantServerVersion(t, "stopped", c, "")
		create(t, s.svc, "Meanwhile")

		s.mu.Lock()
		s.dials = nil
		s.mu.Unlock()
		time.Sleep(5 * time.Minute)
		wantEvents(t, "still stopped", events)
		s.mu.Lock()
		var waits []time.Duration
		for i, at := range s.dials[1:] {
			waits = append(waits, at.Sub(s.dials[i]))
		}
		s.mu.Unlock()
		if want := []time.Duration{2, 4, 8, 16, 30, 30}; len(waits) < len(want) {
			t.Errorf("waits between attempts = %v, want at least %d", waits, len(want))
		} else {
			for i, w := range want {
				if waits[i] != w*time.Second {
					t.Errorf("waits between attempts = %v, want them to start %v seconds", waits, want)
					break
				}
			}
		}

		changed, _ = c.Connection()
		s.start(t)
		select {
		case <-changed:
		case <-time.After(time.Minute):
			t.Error("nothing said that the connection was back")
		}
		wantConnection(t, "back", c, nil)
		wantEvents(t, "back", events, todo.Resync)
		wantServerVersion(t, "back", c, "v-server")
		create(t, s.svc, "After")
		wantEvents(t, "after reconnecting", events, todo.CollectionCreated)
	})
}

// A subscription the server can't start yet makes up for it later.
func TestSubscribeWhileUnreachable(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		s.stop()
		c.Close() // the connection Connect left open
		events := c.Subscribe(t.Context())
		wantConnection(t, "subscribed", c, todo.ErrUnreachable)
		create(t, s.svc, "Missed")
		s.start(t)
		time.Sleep(2 * time.Second)
		wantEvents(t, "back", events, todo.Resync)
		wantConnection(t, "back", c, nil)
	})
}

func TestSubscriptionEnds(t *testing.T) {
	for _, down := range []bool{false, true} {
		t.Run(fmt.Sprintf("down %v", down), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *server) {
				c := s.mustConnect(t, httpclient.Options{})
				ctx, cancel := context.WithCancel(t.Context())
				events := c.Subscribe(ctx)
				if down {
					s.stop()
					time.Sleep(10 * time.Second)
				}
				cancel()
				synctest.Wait()
				if e, ok := <-events; ok {
					t.Errorf("got %+v, want a closed channel", e)
				}
				wantConnection(t, "with no subscription", c, nil)
			})
		})
	}
}

func TestQuietStreamStaysOpen(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		events := c.Subscribe(t.Context())
		time.Sleep(time.Hour)
		wantEvents(t, "after an hour", events)
		if len(s.dials) > 2 {
			t.Errorf("dialled %d times, want no reconnecting", len(s.dials))
		}
	})
}

// A connection can die with neither end told.
func TestSilentStreamIsReplaced(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			http.NewResponseController(w).Flush()
			<-r.Context().Done()
		}))
		events := c.Subscribe(t.Context())
		s.serve(s.h)
		time.Sleep(2 * wire.KeepAlive)
		wantEvents(t, "not silent for long", events)
		wantConnection(t, "not silent for long", c, nil)
		time.Sleep(2 * wire.KeepAlive)
		wantEvents(t, "silent for long", events, todo.Resync)
		create(t, s.svc, "Work")
		wantEvents(t, "replaced", events, todo.CollectionCreated)
	})
}

// A request that gets no answer says more about the connection than a
// stream that has only been quiet. Its Resync also shows whether a change
// was made.
func TestFailedRequestReplacesStream(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		events := c.Subscribe(t.Context())
		s.serve(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
		if _, err := c.CreateCollection(t.Context(), "Work"); !errors.Is(err, todo.ErrMaybeSaved) {
			t.Errorf("CreateCollection = %v, want ErrMaybeSaved", err)
		}
		synctest.Wait()
		wantConnection(t, "after the failure", c, todo.ErrUnreachable)
		s.serve(s.h)
		time.Sleep(2 * time.Second)
		wantEvents(t, "back", events, todo.Resync)
	})
}

// The client's midnight is the one that counts, not the server's, even if
// the computer sleeps through it.
func TestDayChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // from midnight UTC
		svc := localtest.New(t, local.WithClock(func() time.Time { return time.Now().UTC() }))
		h := newHandler(t, svc)
		t.Cleanup(h.CloseStreams)
		n := newNetwork(t, h)
		var slept atomic.Int64
		clock := func() time.Time {
			return time.Now().In(time.FixedZone("", 9*60*60)).Add(time.Duration(slept.Load()))
		}
		events := n.mustConnect(t, httpclient.Options{Now: clock}).Subscribe(t.Context())

		time.Sleep(15*time.Hour - time.Second)
		wantEvents(t, "before midnight", events)
		time.Sleep(2 * time.Second)
		wantEvents(t, "at midnight", events, todo.DayChanged)
		time.Sleep(10 * time.Hour)
		wantEvents(t, "at the server's midnight", events)

		// The wall clock moves on, and the timers don't.
		slept.Store(int64(24 * time.Hour))
		time.Sleep(3 * time.Second)
		// The connection won't have survived that.
		wantEvents(t, "on waking", events, todo.DayChanged, todo.Resync)
	})
}

// TestRefusedOnReconnecting shows that a server that comes back unfit is
// left alone.
func TestRefusedOnReconnecting(t *testing.T) {
	tests := []struct {
		name string
		h    http.Handler
		want string
		says wire.Version
	}{
		{"newer API", version(wire.APIVersion + 1), "update this todomux", wire.Version{API: wire.APIVersion + 1, App: "v-server"}},
		{"another token", unauthorized(), "refused the token", wire.Version{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *server) {
				c := s.mustConnect(t, httpclient.Options{})
				events := c.Subscribe(t.Context())
				if got, want := c.Speaks(), (wire.Version{API: wire.APIVersion, App: "v-server"}); got != want {
					t.Errorf("connected: Speaks = %+v, want %+v", got, want)
				}
				s.serve(tt.h)
				s.h.CloseStreams()
				time.Sleep(5 * time.Second)
				wantConnection(t, "back", c, todo.ErrRefused)
				if _, err := c.Connection(); !strings.Contains(fmt.Sprint(err), tt.want) {
					t.Errorf("Connection = %v, want %q in it", err, tt.want)
				}
				if got := c.Speaks(); got != tt.says {
					t.Errorf("refused: Speaks = %+v, want %+v", got, tt.says)
				}
				dials := len(s.dials)
				time.Sleep(time.Hour)
				if _, err := c.CreateCollection(t.Context(), "Work"); !errors.Is(err, todo.ErrRefused) {
					t.Errorf("CreateCollection = %v, want ErrRefused", err)
				}
				if len(s.dials) != dials {
					t.Errorf("dialled %d more times after being refused", len(s.dials)-dials)
				}
				wantEvents(t, "refused", events)
			})
		})
	}
}

// version is a server of an API version, which answers nothing else.
func version(api int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wire.VersionPath {
			panic("asked " + r.URL.Path + " of a server with another API version")
		}
		fmt.Fprintf(w, `{"api": %d, "app": "v-server", "more": true}`, api)
	})
}

func unauthorized() http.Handler {
	h, _ := httpserver.New(nil, httpserver.Options{Token: "another"})
	return h
}

func status(code int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		io.WriteString(w, body)
	})
}

func TestConnectErrors(t *testing.T) {
	tests := []struct {
		name string
		h    http.Handler // nil: nothing answers
		is   error
		want string
	}{
		{"unreachable", nil, todo.ErrUnreachable, "can't reach the todomux server on nas: no answer from " + serverAddr + " (connection refused)"},
		{"wrong token", unauthorized(), todo.ErrRefused, "the todomux server on nas refused the token"},
		{"newer server", version(wire.APIVersion + 1), todo.ErrRefused, "update this todomux: the todomux server on nas "},
		{"older server", version(-1), todo.ErrRefused, fmt.Sprintf("update todomux on the server: the todomux server on nas speaks API version -1 (it is todomux v-server) and this todomux version %d (v-client)", wire.APIVersion)},
		{"web page", status(200, "<html>"), todo.ErrUnreachable, "something else seems to answer there"},
		{"not found", status(404, "nope"), todo.ErrUnreachable, "unexpected reply: 404 Not Found"},
		{"login page", status(401, "nope"), todo.ErrUnreachable, "unexpected reply: 401 Unauthorized"},
		{"hangs", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }), todo.ErrUnreachable, "it didn't answer in time"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				n := newNetwork(t, tt.h)
				n.down.Store(tt.h == nil)
				start := time.Now()
				_, err := n.connect(t, httpclient.Options{})
				if !errors.Is(err, tt.is) || errors.Is(err, todo.ErrMaybeSaved) {
					t.Fatalf("Connect = %v, want %v and not ErrMaybeSaved", err, tt.is)
				}
				if got, want := errors.Is(err, todo.ErrOtherVersion), strings.HasSuffix(tt.name, "er server"); got != want {
					t.Errorf("Connect = %v, is ErrOtherVersion: %t, want %t", err, got, want)
				}
				msg := err.Error()
				if !strings.Contains(msg, tt.want) || strings.Contains(msg, token) || strings.Contains(msg, "\n") {
					t.Errorf("Connect = %q, want one line with %q and no token", msg, tt.want)
				}
				if took := time.Since(start); took > 15*time.Second {
					t.Errorf("Connect took %s", took)
				}
			})
		})
	}
}

// TestNothingIsSentTwice cuts requests off after the server has read them.
func TestNothingIsSentTwice(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		work := create(t, c, "Work")
		var requests atomic.Int32
		cut := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			requests.Add(1)
			panic(http.ErrAbortHandler)
		})
		calls := map[string]struct {
			call  func() error
			write bool
		}{
			"write": {func() error {
				_, err := c.CreateTask(t.Context(), todo.Task{CollectionID: work.ID, Title: "Once"}, todo.QueryOptions{})
				return err
			}, true},
			"read": {func() error { _, err := c.ListCollections(t.Context()); return err }, false},
		}
		for name, tt := range calls {
			for _, reused := range []bool{true, false} {
				s.serve(s.h)
				create(t, c, fmt.Sprint(name, reused)) // leaves a connection to use again
				if !reused {
					c.Close()
				}
				s.serve(cut)
				requests.Store(0)
				err := tt.call()
				if !errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrMaybeSaved) != tt.write {
					t.Errorf("%s: %v; want ErrUnreachable, and ErrMaybeSaved: %v", name, err, tt.write)
				}
				if n := requests.Load(); n != 1 {
					t.Errorf("%s, reused connection %v: the server got %d requests, want 1", name, reused, n)
				}
			}
		}

		// With no connection at all there is no doubt.
		s.down.Store(true)
		c.Close()
		if err := calls["write"].call(); !errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrMaybeSaved) {
			t.Errorf("a write with no connection = %v, want ErrUnreachable and not ErrMaybeSaved", err)
		}
	})
}

// TestUnexpectedReplies are answers to a write that no todomux server gives.
func TestUnexpectedReplies(t *testing.T) {
	tests := []struct {
		status     int
		body       string
		maybeSaved bool
	}{
		{502, "bad gateway", true},
		{200, "<html>", true},
		{404, "not here", false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *server) {
				c := s.mustConnect(t, httpclient.Options{})
				s.serve(status(tt.status, tt.body))
				_, err := c.CreateCollection(t.Context(), "Work")
				if !errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrMaybeSaved) != tt.maybeSaved {
					t.Errorf("%v; want ErrUnreachable, and ErrMaybeSaved: %v", err, tt.maybeSaved)
				}
			})
		})
	}
}

func TestSlowReplyTimesOut(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		c := s.mustConnect(t, httpclient.Options{})
		s.serve(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		}))
		start := time.Now()
		_, err := c.CreateCollection(t.Context(), "Work")
		if !errors.Is(err, todo.ErrMaybeSaved) || time.Since(start) > 2*time.Minute {
			t.Errorf("CreateCollection = %v after %s, want ErrMaybeSaved within 2 minutes", err, time.Since(start))
		}

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		if _, err := c.ListViews(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, todo.ErrUnreachable) {
			t.Errorf("ListViews, cancelled = %v, want context.Canceled alone", err)
		}
	})
}

// TestRedirectsAreNotFollowed shows that the token goes to no other host.
func TestRedirectsAreNotFollowed(t *testing.T) {
	for _, code := range []int{http.StatusFound, http.StatusTemporaryRedirect} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *server) {
				c := s.mustConnect(t, httpclient.Options{})
				var requests atomic.Int32
				s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests.Add(1)
					http.Redirect(w, r, "http://elsewhere.test:8636"+r.URL.Path, code)
				}))
				if _, err := c.CreateCollection(t.Context(), "Work"); !errors.Is(err, todo.ErrUnreachable) || errors.Is(err, todo.ErrMaybeSaved) {
					t.Errorf("CreateCollection = %v, want ErrUnreachable and not ErrMaybeSaved", err)
				}
				if _, err := s.connect(t, httpclient.Options{}); !errors.Is(err, todo.ErrUnreachable) {
					t.Errorf("Connect = %v, want ErrUnreachable", err)
				}
				ctx, cancel := context.WithCancel(t.Context())
				c.Subscribe(ctx)
				cancel()
				if n := requests.Load(); n != 3 {
					t.Errorf("the server got %d requests, want 3", n)
				}
				for _, addr := range s.addrs {
					if addr != serverAddr {
						t.Errorf("connected to %s", addr)
					}
				}
			})
		})
	}
}

// TestLocalZoneGoesByName shows that a server told only [time.Local] still
// follows daylight saving: the reply's times read in the client's zone.
func TestLocalZoneGoesByName(t *testing.T) {
	inBubble(t, func(t *testing.T, s *server) {
		var body []byte
		c := s.mustConnect(t, httpclient.Options{})
		work := create(t, c, "Work")
		s.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
			r.Body = io.NopCloser(strings.NewReader(string(body)))
			s.h.ServeHTTP(w, r)
		}))
		task, err := c.CreateTask(t.Context(), todo.Task{CollectionID: work.ID, Title: "Plan"}, todo.QueryOptions{Zone: time.Local})
		if err != nil {
			t.Fatal(err)
		}
		if task.Created.Location() != time.Local || task.Updated.Location() != time.Local {
			t.Errorf("Created is in %v and Updated in %v, want the client's own zone", task.Created.Location(), task.Updated.Location())
		}
		if !strings.Contains(string(body), `"zone":"`) || strings.Contains(string(body), `"zone":"Local"`) {
			t.Errorf("sent %s, want a zone the server can know", body)
		}
	})
}
