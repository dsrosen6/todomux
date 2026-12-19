// Package httpclient is the [todo.Service] of a todomux server on another
// machine, reached through the API that package wire describes.
package httpclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

const (
	// dialTimeout is how long connecting may take, checkTimeout how long
	// the version or an event stream's start may, and requestTimeout any
	// other whole request.
	dialTimeout    = 5 * time.Second
	checkTimeout   = 10 * time.Second
	requestTimeout = time.Minute

	// idleTimeout is how long a connection is kept for the next request:
	// well under the server's own limit (2 minutes), so that a request
	// rarely meets a connection the server is closing.
	idleTimeout = 30 * time.Second
)

// Options configure a [Client].
type Options struct {
	// Token is the server's token.
	Token string
	// Version is this todomux's version, for telling the user which side
	// to update.
	Version string
	// Now is the clock, [time.Now] by default. DayChanged comes at
	// midnight in its location.
	Now func() time.Time
	// Dial makes connections, in place of the network.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Client is a [todo.Service] on a todomux server.
//
// Its errors wrap the todo sentinels as a local service's do. One wrapping
// [todo.ErrUnreachable] or [todo.ErrRefused] is about the server instead.
// Nothing is ever sent twice: whether to try again is the caller's choice.
type Client struct {
	url     string // http://host:port
	token   string
	version string
	now     func() time.Time
	local   *time.Location // time.Local by its name; nil if it has none

	http      *http.Client
	transport *http.Transport

	mu       sync.Mutex
	lastUsed time.Time // when a request was last started
	// verified is set once the server's API version is known to fit, and
	// unset when the connection drops: another server may come back.
	verified bool
	// refused is why the server will never do, once it has said so.
	refused error
	// subs are the open subscriptions, each true while its stream is up.
	subs map[*subscription]bool
	// lostErr is why the last stream to drop did.
	lostErr error
	// changed is closed and replaced when what Connection says changes.
	changed chan struct{}
}

var _ todo.Service = (*Client)(nil)

// ParseURL checks a server's URL, such as "http://nas:8636", and returns it
// in its plainest form. Its error says what is wrong without repeating any
// user name or password in the URL.
func ParseURL(s string) (string, error) {
	const example = "want a URL such as http://nas:8636"
	u, err := url.Parse(s)
	if e, ok := errors.AsType[*url.Error](err); ok {
		return "", fmt.Errorf("%w: %s", e.Err, example)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, example)
	}
	if u.User != nil {
		return "", errors.New("a server's URL has no user name or password, only a token, which is a setting of its own: " + example)
	}
	if u.Scheme == "https" {
		return "", errors.New("a todomux server speaks http, not https: " + example)
	}
	if u.Scheme != "http" || u.Hostname() == "" {
		return "", errors.New(example)
	}
	if u.Port() == "" {
		return "", errors.New("the port is missing: " + example)
	}
	if n, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || n == 0 {
		return "", fmt.Errorf("no port %s: %s", u.Port(), example)
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("nothing may follow the port: " + example)
	}
	return "http://" + u.Host, nil
}

// Connect returns a client of the server at the given URL, after checking
// that it answers, takes the token and speaks this build's API version. Its
// error names the server. Call [Client.Close] when done with it.
func Connect(ctx context.Context, server string, opts Options) (*Client, error) {
	base, err := ParseURL(server)
	if err != nil {
		return nil, err
	}
	c := &Client{
		url:     base,
		token:   opts.Token,
		version: opts.Version,
		now:     opts.Now,
		local:   localZone(),
		subs:    map[*subscription]bool{},
		changed: make(chan struct{}),
	}
	if c.now == nil {
		c.now = time.Now
	}
	dial := opts.Dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: dialTimeout}).DialContext
	}
	c.transport = &http.Transport{
		// No proxy, whatever the environment says: it would be given the
		// token.
		Proxy:               nil,
		DialContext:         dial,
		IdleConnTimeout:     idleTimeout,
		MaxIdleConnsPerHost: 8, // a canvas's widgets query side by side
	}
	c.http = &http.Client{
		Transport: c.transport,
		// Nor does the token follow a redirect; no todomux server sends one.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if err := c.ready(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// Close closes the connections no request is using. Subscriptions end with
// their contexts.
func (c *Client) Close() { c.transport.CloseIdleConnections() }

// Connection says whether the server can be reached: the error is nil
// while it can, and otherwise why not, wrapping [todo.ErrUnreachable] while
// the client keeps trying to reconnect, or [todo.ErrRefused] once it has
// stopped for good. The channel is closed when that changes.
//
// It follows the event stream, so it notices a lost connection only while
// there is a subscription. The Resync that follows reconnecting comes
// after the error is nil again.
func (c *Client) Connection() (changed <-chan struct{}, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changed, c.connection()
}

// connection is the error Connection returns. Hold mu.
func (c *Client) connection() error {
	if c.refused != nil {
		return c.refused
	}
	for _, up := range c.subs {
		if !up {
			return c.lostErr
		}
	}
	return nil
}

// update changes the connection's state with fn, telling those watching if
// it now reads differently.
func (c *Client) update(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	before := c.connection()
	fn()
	after := c.connection()
	if (before == nil) != (after == nil) || (before != nil && before.Error() != after.Error()) {
		close(c.changed)
		c.changed = make(chan struct{})
	}
}

// ready checks the server's version unless it is known to fit.
func (c *Client) ready(ctx context.Context) error {
	c.mu.Lock()
	verified, refused := c.verified, c.refused
	c.mu.Unlock()
	if refused != nil {
		return refused
	}
	if verified {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	b, err := c.do(ctx, http.MethodGet, wire.VersionPath, nil, false)
	if err == nil {
		var v wire.Version
		if uerr := wire.Unmarshal(b, &v); uerr != nil || v.API == 0 {
			err = c.notTodomux("it doesn't say which API version it speaks", false)
		} else {
			err = c.checkVersion(v)
		}
	}
	c.update(func() {
		if errors.Is(err, todo.ErrRefused) {
			c.refused = err
		}
		c.verified = err == nil
	})
	return err
}

// checkVersion fails unless v is the version this build speaks.
func (c *Client) checkVersion(v wire.Version) error {
	if v.API == wire.APIVersion {
		return nil
	}
	older := "todomux on the server"
	if v.API > wire.APIVersion {
		older = "this todomux"
	}
	return &serverError{
		// What to do comes first: a footer may cut the rest short.
		msg: fmt.Sprintf("update %s: the todomux server at %s speaks API version %d (it is todomux %s) and this todomux version %d (%s)",
			older, c.url, v.API, v.App, wire.APIVersion, c.version),
		is: []error{todo.ErrRefused},
	}
}

// read calls a method that changes nothing.
func (c *Client) read[Req, Resp any](ctx context.Context, m wire.Method[Req, Resp], req Req) (Resp, error) {
	return c.call(ctx, m, req, false)
}

// write calls a method that makes a change.
func (c *Client) write[Req, Resp any](ctx context.Context, m wire.Method[Req, Resp], req Req) (Resp, error) {
	return c.call(ctx, m, req, true)
}

func (c *Client) call[Req, Resp any](ctx context.Context, m wire.Method[Req, Resp], req Req, write bool) (Resp, error) {
	var resp, none Resp
	body, err := wire.Marshal(req)
	if err != nil {
		return none, fmt.Errorf("encoding the request: %w", err)
	}
	if err := c.ready(ctx); err != nil {
		return none, err
	}
	b, err := c.do(ctx, http.MethodPost, m.Path(), body, write)
	if err != nil {
		return none, err
	}
	if err := wire.Unmarshal(b, &resp); err != nil {
		return none, c.notTodomux("its reply can't be read", write)
	}
	return resp, nil
}

// do makes a request, once, and returns the body of a successful reply.
// write says that it makes a change, whose fate a failure may leave
// unknown.
func (c *Client) do(ctx context.Context, method, path string, body []byte, write bool) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// Until there is a connection, nothing can have reached the server.
	var sent atomic.Bool
	reqCtx = httptrace.WithClientTrace(reqCtx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { sent.Store(true) },
	})
	req, err := c.request(reqCtx, method, path, body)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	var b []byte
	if err == nil {
		b, err = io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	if err != nil {
		if ctx.Err() == context.Canceled {
			return nil, fmt.Errorf("asking the todomux server: %w", ctx.Err())
		}
		// The event stream may not have noticed yet.
		c.recheckStreams()
		return nil, c.unreachable(reason(err), write && sent.Load())
	}
	if resp.StatusCode != http.StatusOK {
		return nil, c.replyError(resp.StatusCode, b, write)
	}
	return b, nil
}

// request returns a request with the token.
func (c *Client) request(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	// Timers stand still while the computer sleeps, so the transport may
	// still hold connections the server closed long ago.
	c.mu.Lock()
	now := c.now()
	stale := elapsed(c.lastUsed, now) > idleTimeout
	c.lastUsed = now
	c.mu.Unlock()
	if stale {
		c.transport.CloseIdleConnections()
	}

	req, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// With no way to read the body again, the transport can't send it
	// again.
	req.GetBody = nil
	if body == nil {
		req.Body = nil
	} else {
		req.Header.Set("Content-Type", "application/json")
	}
	wire.SetToken(req.Header, c.token)
	return req, nil
}

// elapsed is how long it is from then to now, counting time the computer
// spent asleep, which Go's timers and [time.Time.Sub] leave out.
func elapsed(then, now time.Time) time.Duration {
	return max(now.Sub(then), now.Round(0).Sub(then.Round(0)))
}

// A serverError is about the server, not the data.
type serverError struct {
	msg string
	is  []error
}

func (e *serverError) Error() string   { return e.msg }
func (e *serverError) Unwrap() []error { return e.is }

// unreachable is a failure to get an answer. maybeSaved says that a change
// may have reached the server all the same.
func (c *Client) unreachable(why string, maybeSaved bool) error {
	e := &serverError{
		msg: fmt.Sprintf("%v at %s: %s", todo.ErrUnreachable, c.url, why),
		is:  []error{todo.ErrUnreachable},
	}
	if maybeSaved {
		e.msg += "; " + todo.ErrMaybeSaved.Error()
		e.is = append(e.is, todo.ErrMaybeSaved)
	}
	return e
}

// notTodomux is an answer no todomux server gives.
func (c *Client) notTodomux(what string, maybeSaved bool) error {
	return c.unreachable("something else seems to answer there ("+what+")", maybeSaved)
}

// replyError is the error in a failed request's reply.
func (c *Client) replyError(status int, body []byte, write bool) error {
	e := wire.UnmarshalError(status, body)
	switch e.Code {
	case "":
		// Something between here and the server, such as a proxy that
		// gave up on it: only a 5xx leaves open what the server did.
		return c.notTodomux(e.Message, write && status >= 500)
	case wire.CodeUnavailable:
		return c.unreachable(e.Message, false)
	case wire.CodeUnauthorized:
		return &serverError{
			msg: fmt.Sprintf("the todomux server at %s refused the token", c.url),
			is:  []error{todo.ErrRefused, e},
		}
	}
	return e
}

// reason words a failed request's error, without the URL that
// [http.Client] puts in it.
func reason(err error) string {
	if e, ok := errors.AsType[*url.Error](err); ok {
		err = e.Err
	}
	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
		return "it didn't answer in time"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "it closed the connection"
	}
	if e, ok := errors.AsType[*net.OpError](err); ok && e.Op == "dial" {
		return e.Err.Error() // the rest only repeats the address
	}
	return err.Error()
}
