package local

import (
	"context"
	"sync"

	"github.com/dsrosen6/todomux/internal/todo"
)

// eventBuffer is how many events a subscriber can fall behind by before
// they collapse into one Resync.
const eventBuffer = 64

// broker fans events out to subscribers. Publishing never blocks: a
// subscriber whose buffer is full has its pending events replaced by a
// single Resync.
type broker struct {
	mu   sync.Mutex
	subs map[chan todo.Event]struct{}
}

// subscribe returns a new subscriber's channel, closed once ctx is
// cancelled.
func (b *broker) subscribe(ctx context.Context) <-chan todo.Event {
	ch := make(chan todo.Event, eventBuffer)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[chan todo.Event]struct{}{}
	}
	b.subs[ch] = struct{}{}
	b.mu.Unlock()

	context.AfterFunc(ctx, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs, ch)
		close(ch)
	})
	return ch
}

// publish sends e to every subscriber.
func (b *broker) publish(e todo.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- e:
			continue
		default:
		}
		// The subscriber is behind: drop what it hasn't read and tell it
		// to re-read everything. Only publish sends, under mu, so the
		// drained buffer has room.
	drain:
		for {
			select {
			case <-ch:
			default:
				break drain
			}
		}
		ch <- todo.Event{Kind: todo.Resync}
	}
}

// Subscribe implements [todo.Service].
//
// While any subscription is open, the service also checks the store about
// once a second (see [WithPollInterval]) and publishes a Resync when
// another connection or process has written.
func (s *Service) Subscribe(ctx context.Context) <-chan todo.Event {
	ch := s.events.subscribe(ctx)
	s.watch(ctx)
	return ch
}
