package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

const (
	// eventBuffer is how many events a subscriber can fall behind by
	// before they collapse into one Resync.
	eventBuffer = 64

	// silence is how long a stream may say nothing, keep-alives included,
	// before its connection is taken for dead.
	silence = 3 * wire.KeepAlive

	// checkInterval is how often a subscription looks at the clock: for a
	// dead stream, a reconnection that is due, and a new day.
	checkInterval = time.Second

	// After losing the server, the first attempt to reconnect comes after
	// minRetry, and each wait is twice the last one, up to maxRetry.
	minRetry = time.Second
	maxRetry = 30 * time.Second
)

// Subscribe implements [todo.Service].
//
// It returns once the server's event stream is open, or can't be opened.
// When the stream can't be opened or drops, the subscription reconnects by
// itself and then sends a Resync, which covers everything missed. If the
// server refuses this client, it stops trying. See [Client.Connection].
func (c *Client) Subscribe(ctx context.Context) <-chan todo.Event {
	s := &subscription{
		c:       c,
		events:  make(chan todo.Event, eventBuffer),
		recheck: make(chan struct{}, 1),
		day:     todo.DateOf(c.now(), false),
	}
	if st, err := c.open(ctx); err != nil {
		s.lost(err)
	} else {
		s.up(st)
	}
	go s.run(ctx)
	return s.events
}

// recheckStreams makes every subscription replace its stream, because a
// request just failed to get an answer.
func (c *Client) recheckStreams() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for s := range c.subs {
		select {
		case s.recheck <- struct{}{}:
		default: // already asked
		}
	}
}

// A subscription is one Subscribe. Its goroutine alone uses the fields and
// sends on events.
type subscription struct {
	c       *Client
	events  chan todo.Event
	recheck chan struct{}

	stream *stream // nil while disconnected
	day    todo.Date

	// While disconnected, the next attempt comes wait after lostAt. A wait
	// of 0 is none: the server refused this client.
	lostAt time.Time
	wait   time.Duration
}

var (
	errRecheck = errors.New("a request got no answer")
	errSilent  = errors.New("it has gone silent")
	errTimeout = errors.New("it didn't answer in time")
)

func (s *subscription) run(ctx context.Context) {
	tick := time.NewTicker(checkInterval)
	defer tick.Stop()
	defer close(s.events)
	defer s.c.update(func() { delete(s.c.subs, s) })
	defer func() {
		if s.stream != nil {
			s.stream.close()
		}
	}()
	for {
		var received <-chan todo.Event
		if s.stream != nil {
			received = s.stream.events
		}
		select {
		case <-ctx.Done():
			return
		case e, ok := <-received:
			if !ok {
				if ctx.Err() != nil {
					return // which is why it ended
				}
				s.drop(s.stream.err)
			} else if e.Kind != todo.DayChanged { // the server's midnight, not this client's
				s.send(e)
			}
		case <-s.recheck:
			if s.stream != nil {
				s.drop(errRecheck)
			}
		case <-tick.C:
			s.check(ctx)
		}
	}
}

// check does what the time calls for.
func (s *subscription) check(ctx context.Context) {
	now := s.c.now()
	// Comparing dates, rather than waiting for midnight, also notices one
	// that passed while the computer slept.
	if today := todo.DateOf(now, false); today != s.day {
		s.day = today
		s.send(todo.Event{Kind: todo.DayChanged})
	}
	switch {
	case s.stream != nil:
		if elapsed(*s.stream.heard.Load(), now) > silence {
			s.drop(errSilent)
		}
	case ctx.Err() == nil && s.wait > 0 && elapsed(s.lostAt, now) >= s.wait:
		next := min(2*s.wait, maxRetry)
		st, err := s.c.open(ctx)
		if err != nil {
			if s.lost(err); s.wait > 0 {
				s.wait = next
			}
			return
		}
		s.up(st)
		s.send(todo.Event{Kind: todo.Resync})
	}
}

// up starts using a stream just opened.
func (s *subscription) up(st *stream) {
	s.stream = st
	select {
	case <-s.recheck: // it was about the stream before
	default:
	}
	s.c.update(func() { s.c.subs[s] = true })
}

// drop gives up the open stream.
func (s *subscription) drop(why error) {
	s.stream.close()
	s.stream = nil
	s.lost(s.c.unreachable(why, false))
}

// lost notes that there is no stream, because of err.
func (s *subscription) lost(err error) {
	s.lostAt, s.wait = s.c.now(), minRetry
	if errors.Is(err, todo.ErrRefused) {
		s.wait = 0
	}
	s.c.update(func() {
		s.c.subs[s] = false
		s.c.lostErr = err
		s.c.verified = false
	})
	s.c.transport.CloseIdleConnections() // likely as dead as the stream
}

// send passes e on, never blocking: a subscriber whose buffer is full has
// its pending events replaced by a single Resync.
func (s *subscription) send(e todo.Event) {
	select {
	case s.events <- e:
		return
	default:
	}
	for {
		select {
		case <-s.events:
			continue
		default:
		}
		break
	}
	s.events <- todo.Event{Kind: todo.Resync} // there is room: only this goroutine sends
}

// A stream is an open event stream.
type stream struct {
	// events are what the server sends, closed when the stream ends, and
	// err is then why.
	events chan todo.Event
	err    error
	// heard is when the server last sent anything.
	heard  atomic.Pointer[time.Time]
	cancel context.CancelFunc
}

// open opens an event stream, which lasts until it fails, is closed or ctx
// is cancelled.
func (c *Client) open(ctx context.Context) (*stream, error) {
	if err := c.ready(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	// Only starting the stream has a time limit.
	limit := time.AfterFunc(checkTimeout, cancel)
	fail := func(err error) (*stream, error) {
		cancel()
		return nil, err
	}
	req, err := c.request(ctx, http.MethodGet, wire.EventsPath, nil)
	if err != nil {
		return fail(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if !limit.Stop() {
			return fail(c.unreachable(errTimeout, false))
		}
		return fail(c.unreachable(err, false))
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return fail(c.unreachable(err, false))
		}
		return fail(c.replyError(resp.StatusCode, b, false))
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		resp.Body.Close()
		return fail(c.notTodomux("it sends no events", false))
	}
	limit.Stop() // if it is too late, reading fails at once

	st := &stream{events: make(chan todo.Event), cancel: cancel}
	hear := func() { st.heard.Store(new(c.now())) }
	hear()
	go func() {
		defer close(st.events)
		defer resp.Body.Close()
		r := wire.NewEventReader(listener{resp.Body, hear})
		for {
			e, err := r.Next()
			if err != nil {
				st.err = err
				return
			}
			select {
			case st.events <- e:
			case <-ctx.Done():
				st.err = ctx.Err()
				return
			}
		}
	}()
	return st, nil
}

// close ends the stream and waits until nothing reads it any more.
func (s *stream) close() {
	s.cancel()
	for range s.events {
	}
}

// A listener calls hear whenever something is read from r.
type listener struct {
	r    io.Reader
	hear func()
}

func (l listener) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if n > 0 {
		l.hear()
	}
	return n, err
}
