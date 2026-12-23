// Package httpserver serves a [todo.Service] to todomux clients on other
// machines, as the API that package wire describes.
package httpserver

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

const (
	// maxBody is the largest request accepted. A task's body is the only
	// thing that could come near it.
	maxBody = 16 << 20

	// A request must arrive within readTimeout and its reply be taken
	// within writeTimeout, counted from its headers. An event stream
	// instead has eventTimeout to take each event.
	headerTimeout = 10 * time.Second
	readTimeout   = 30 * time.Second
	writeTimeout  = time.Minute
	idleTimeout   = 2 * time.Minute
	eventTimeout  = 10 * time.Second

	// refusalPause is how long after logging that it refused an address's
	// token the server says nothing of that address's next ones.
	refusalPause = time.Minute

	// shutdownTimeout is how long running requests have to finish when
	// the server stops.
	shutdownTimeout = 10 * time.Second
)

// Options configure a [Handler].
type Options struct {
	// Token is what every request must carry. It is required.
	Token string
	// Version is todomux's version, for [wire.Version].
	Version string
	// Certificate is the server's key and certificate, for
	// [Handler.Serve]. See [EnsureCertificate].
	Certificate tls.Certificate
	// Log receives errors clients aren't told the details of, and who was
	// refused. It never sees the token, nor any other that was sent.
	Log *slog.Logger
}

// A Handler answers the API's requests from a service.
type Handler struct {
	svc   todo.Service
	log   *slog.Logger
	token [sha256.Size]byte // of the token, so that comparing takes as long for any length
	mux   *http.ServeMux

	version wire.Version
	cert    tls.Certificate
	refused refusals

	// closing is done once open event streams must end.
	closing      context.Context
	closeStreams context.CancelFunc
}

// New returns a handler over svc.
func New(svc todo.Service, opts Options) (*Handler, error) {
	if opts.Token == "" {
		return nil, errors.New("a server needs a token")
	}
	h := &Handler{
		svc:     svc,
		log:     opts.Log,
		token:   sha256.Sum256([]byte(opts.Token)),
		mux:     http.NewServeMux(),
		version: wire.Version{API: wire.APIVersion, App: opts.Version},
		cert:    opts.Certificate,
	}
	if h.log == nil {
		h.log = slog.New(slog.DiscardHandler)
	}
	h.closing, h.closeStreams = context.WithCancel(context.Background())
	h.mux.HandleFunc("GET "+wire.VersionPath, func(w http.ResponseWriter, r *http.Request) {
		h.reply(w, r, h.version)
	})
	h.mux.HandleFunc("GET "+wire.EventsPath, h.events)
	h.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, r, &wire.Error{Code: wire.CodeUnknownRoute, Message: fmt.Sprintf("the server has no %s %s", r.Method, r.URL.Path)})
	})
	h.methods()
	return h, nil
}

// ServeHTTP implements [http.Handler].
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	got := sha256.Sum256([]byte(wire.Token(r.Header)))
	if subtle.ConstantTimeCompare(got[:], h.token[:]) != 1 {
		if addr := hostOf(r.RemoteAddr); h.refused.news(addr, time.Now()) {
			h.log.Warn("refused a client whose token is wrong or missing", "from", addr)
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		h.fail(w, r, &wire.Error{Code: wire.CodeUnauthorized, Message: "the server refused the token: " + wire.ErrUnauthorized.Error()})
		return
	}
	h.mux.ServeHTTP(w, r)
}

// refusals are the addresses whose token was refused, with when that was
// last logged.
type refusals struct {
	mu     sync.Mutex
	logged map[string]time.Time
}

// news reports whether a refusal of addr now is to be logged, which it then
// counts as.
func (r *refusals) news(addr string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	// This also keeps the list from growing for ever.
	maps.DeleteFunc(r.logged, func(_ string, at time.Time) bool { return now.Sub(at) >= refusalPause })
	if _, ok := r.logged[addr]; ok {
		return false
	}
	if r.logged == nil {
		r.logged = map[string]time.Time{}
	}
	r.logged[addr] = now
	return true
}

// hostOf is a remote address without its port, which is another for each
// connection.
func hostOf(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

// CloseStreams ends every open event stream and refuses new ones. Other
// requests are still answered.
func (h *Handler) CloseStreams() { h.closeStreams() }

// Serve answers requests on ln, which it closes, until ctx is cancelled. It
// speaks only TLS 1.3, with [Options].Certificate, whatever ln is. It then
// ends the event streams, lets running requests finish and returns nil.
func (h *Handler) Serve(ctx context.Context, ln net.Listener) error {
	if len(h.cert.Certificate) == 0 {
		ln.Close()
		return errors.New("serving: a server needs a certificate")
	}
	ln = tls.NewListener(upgradeListener{ln, h.version}, &tls.Config{
		Certificates: []tls.Certificate{h.cert},
		MinVersion:   tls.VersionTLS13,
	})
	// An event stream has a connection of its own, whose deadlines it sets,
	// so HTTP/2 stays off.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	srv := &http.Server{
		Handler:           h,
		Protocols:         &protocols,
		ReadHeaderTimeout: headerTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          errorLog(h.log),
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		h.CloseStreams()
		return fmt.Errorf("serving: %w", err)
	case <-ctx.Done():
	}

	h.CloseStreams()
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(stopCtx); err != nil {
		srv.Close()
		return fmt.Errorf("stopping the server: requests were still running after %s: %w", shutdownTimeout, err)
	}
	return nil
}

// handle answers requests for m by calling the service.
//
// A request read in full runs to its end even if its client goes away, so
// that a change is never interrupted half way.
func handle[Req, Resp any](h *Handler, m wire.Method[Req, Resp], call func(context.Context, Req) (Resp, error)) {
	h.mux.HandleFunc("POST "+m.Path(), func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := readRequest(w, r, &req); err != nil {
			h.fail(w, r, err)
			return
		}
		resp, err := call(context.WithoutCancel(r.Context()), req)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		h.reply(w, r, resp)
	})
}

// readRequest reads r's body into req. No body at all leaves req as it is,
// for requests that hold nothing.
func readRequest(w http.ResponseWriter, r *http.Request, req any) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return &wire.Error{Code: wire.CodeTooLarge, Message: fmt.Sprintf("the request is over the server's limit of %d MB", maxBody>>20)}
	}
	if err != nil {
		return todo.Invalidf("reading the request: %v", err)
	}
	if len(body) == 0 {
		return nil
	}
	if err := wire.UnmarshalRequest(body, req); err != nil {
		return todo.Invalidf("reading the request: %v", err)
	}
	return nil
}

// reply sends v as JSON.
func (h *Handler) reply(w http.ResponseWriter, r *http.Request, v any) {
	b, err := wire.Marshal(v)
	if err != nil {
		h.fail(w, r, fmt.Errorf("encoding the reply: %w", err))
		return
	}
	send(w, http.StatusOK, b)
}

// fail sends err, logging it when the client isn't told what it is.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	e := wire.ErrorOf(err)
	if e.Code == wire.CodeInternal {
		h.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	b, err := wire.MarshalError(e)
	if err != nil { // can't happen: it is two strings
		h.log.Error("encoding an error", "path", r.URL.Path, "err", err)
	}
	send(w, e.Status(), b)
}

func send(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(append(body, '\n')) // fails only when the client has gone
}

// events streams the service's events until the client goes away, stops
// reading, or the server stops.
//
// The subscription comes before the reply's headers, so a client that has
// those hears of every change made from then on. Writing blocks while the
// client is slow, which leaves events to the subscription's own buffer:
// one that falls too far behind gets a Resync, as any subscriber does.
func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	if h.closing.Err() != nil {
		h.fail(w, r, &wire.Error{Code: wire.CodeUnavailable, Message: "the server is shutting down"})
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(h.closing, cancel)()

	conn := http.NewResponseController(w)
	// The server's timeouts are for requests that end. Reading goes on
	// throughout, to notice the client going away.
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		h.fail(w, r, fmt.Errorf("lifting the read timeout: %w", err))
		return
	}

	events := h.svc.Subscribe(ctx)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	send := func(write func(io.Writer) error) error {
		if err := conn.SetWriteDeadline(time.Now().Add(eventTimeout)); err != nil {
			return err
		}
		if err := write(w); err != nil {
			return err
		}
		return conn.Flush()
	}
	// Nothing to say yet: this sends the headers.
	if err := send(func(io.Writer) error { return nil }); err != nil {
		return
	}

	keepAlive := time.NewTicker(wire.KeepAlive)
	defer keepAlive.Stop()
	for {
		var err error
		select {
		case e, ok := <-events:
			if !ok {
				return
			}
			err = send(func(w io.Writer) error { return wire.WriteEvent(w, e) })
		case <-keepAlive.C:
			err = send(wire.WriteKeepAlive)
		}
		if err != nil {
			return // the client has gone
		}
	}
}
