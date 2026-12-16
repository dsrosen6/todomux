package local

import (
	"context"
	"sync"
	"time"

	"github.com/dsrosen6/todomux/internal/todo"
)

// defaultPollInterval is how often the service checks for other processes'
// writes.
const defaultPollInterval = time.Second

// WithPollInterval sets how often the service checks the store for writes
// made by other connections or processes. The default is one second.
func WithPollInterval(d time.Duration) Option {
	return func(s *Service) { s.poller.interval = d }
}

// poller reports other processes' writes. While the service has at least
// one subscriber, one goroutine polls the store's [Store.DataVersion] and
// publishes a Resync when it changes. With no subscribers nothing runs, so
// a one-shot command such as `todomux add` starts no goroutine.
type poller struct {
	interval time.Duration

	mu       sync.Mutex
	watchers int
	closed   bool
	stop     context.CancelFunc // stops the running poller; nil if none
	running  sync.WaitGroup     // every poller goroutine, including stopping ones
}

// watch counts a subscriber until ctx is cancelled, starting the poller for
// the first one and stopping it after the last.
func (s *Service) watch(ctx context.Context) {
	p := &s.poller
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.watchers++
	if p.watchers == 1 {
		// Read the baseline before Subscribe returns, so a write made just
		// after it is still seen. If it fails, -1 matches no real version
		// and the first successful poll resyncs.
		last, err := s.store.DataVersion(ctx)
		if err != nil {
			last = -1
		}
		pollCtx, stop := context.WithCancel(context.Background())
		p.stop = stop
		p.running.Go(func() { s.poll(pollCtx, p.interval, last) })
	}
	context.AfterFunc(ctx, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed {
			return
		}
		p.watchers--
		if p.watchers == 0 {
			p.stop()
			p.stop = nil
		}
	})
}

// poll publishes a Resync each time the store's data version moves away
// from last, checking every interval until ctx is cancelled.
func (s *Service) poll(ctx context.Context, interval time.Duration, last int64) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		v, err := s.store.DataVersion(ctx)
		if err != nil || v == last {
			// An error (a busy or closing database) is retried next tick.
			continue
		}
		last = v
		s.events.publish(todo.Event{Kind: todo.Resync})
	}
}

// Close stops watching for other processes' writes and waits until the
// poller has stopped. Call it before closing the store. Subscriptions keep
// receiving the service's own events; it does not close the store.
func (s *Service) Close() {
	p := &s.poller
	p.mu.Lock()
	p.closed = true
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	p.mu.Unlock()
	p.running.Wait()
}
